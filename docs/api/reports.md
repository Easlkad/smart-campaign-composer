# Genel Bakış sözleşmesi

Adresler API'ye göredir; tarayıcıda önlerine `/api` gelir. Hata biçimi ve oturum kuralları: [auth.md](auth.md). Üç uç da giriş yapan herkese açıktır ve kişi bilgisi dönmez.

Rapor, bir dönemde kaç mesajın gönderildiğini, kaçının neden gönderilemediğini ve bunların hangi kampanyalardan geldiğini gösterir. Açılma, tıklama ve satış verisi yoktur; rapor bunları göstermez, A/B testinde kazanan da söylemez.

| Uç | Ne verir | Sayılar ne zamanki |
|---|---|---|
| `GET /reports/now` | Gönderilen, onay bekleyen ve yaklaşan kampanyalar | İstek anı |
| `GET /reports/summary` | Dönemin mesaj sonuçları | `as_of` |
| `GET /reports/campaigns` | Aynı sonuçlar, kampanya kampanya | `as_of` |

**Rapor açıldığında mesajlar sayılmaz.** Worker her kampanyanın sonuçlarını küçük bir özet tabloya yazar: gönderilen kampanyada yaklaşık dakikada bir, bitende son kez. Sayfa yalnızca bu tabloyu okur.

## Ortak kurallar
- **Dönem:** `from` ve `to`, `2026-12-31` biçiminde. İki gün de dahildir, gün Türkiye saatine göredir. İkisi de yoksa bugün dahil son 30 gün. Biri tek başına gelemez. En fazla 366 gün.
- **Bir mesajın günü:** Sonucunun kesinleştiği gündür. Hazırlanamayıp ayrılan alıcılarda ayrıldıkları gündür; `failed` ve `not_prepared` olarak sayılırlar.
- **Sonuçlar** ayrı tutulur: `sent`, `cancelled`, `failed`, `skipped`, `unknown`. `cancelled`, kampanya durdurulduğu için gönderilmeyenlerdir ve `skipped` onları içermez. Bekleyen mesajlar raporda yoktur.
- **Toplamlar tutar:** Aynı dönem ve aynı `as_of` için `totals`, `days` toplamı (gönderilenler) ve kampanya satırlarının toplamı eşittir; `failed`, `skipped` ve `unknown` da `reasons` toplamına eşittir. Arada yeni sayım olursa iki istek farklı olabilir, `as_of` bunu gösterir.
- **Sayı geri gidebilir:** `unknown` bir mesajın sonucu sonradan öğrenilirse başka sütuna geçer.

### `as_of` ve `uncounted_campaigns`
- `as_of`: cevaptaki sayıların en eskisinin anı. Gönderilen kampanya yoksa istek anıdır. Ekranda "11:32 itibarıyla" diye gösterilir.
- `uncounted_campaigns`: sonuçları henüz hiç yazılmamış, başlamış kampanya sayısı. Yeni başlayan kampanyada en fazla bir dakika, bu sürüme ilk geçişte ise eski kampanyalar sayılana kadar 0'dan büyük olur. Arayüz "2 kampanya henüz sayılmadı" diye belirtir, çünkü toplamlar onları içermez.
- Yeniden sayılan kampanyanın eski sayıları, yenileri hazır olana kadar durur. Rapor arada eksik görünmez.

## `GET /reports/now`

```json
{
  "as_of": "2027-01-02T11:32:10Z",
  "sending":  { "total": 2, "campaigns": [ { "id": "…", "brief": "…", "state": "sending", "approved_at": "2027-01-02T09:00:00Z" } ] },
  "awaiting": { "total": 63, "campaigns": [ { "id": "…", "brief": "…", "state": "requested", "approval_requested_at": "2026-12-30T08:00:00Z" } ] },
  "scheduled": { "total": 4, "campaigns": [ { "id": "…", "brief": "…", "state": "scheduled", "scheduled_at": "2027-01-03T06:00:00Z" } ] }
}
```

- `total` **bütün** kampanyaları sayar; listenin 50 kayıt sınırından etkilenmez ve "1000+" gibi kesilmez.
- `campaigns` en fazla 5 tanedir: gönderilenlerde en son başlayan, onay bekleyenlerde en uzun süredir bekleyen, zamanlananlarda en yakın olan önce.
- Mesaj sayısı içermez. Gönderilen kampanyanın ilerlemesi kendi sayfasındaki canlı paneldedir.
- `sending`, durdurulmuş ama iptali süren kampanyayı da içerir. `state` ve `brief` kısaltması [campaign-list.md](campaign-list.md) ile aynıdır.

## `GET /reports/summary?from=2026-12-04&to=2027-01-02`

```json
{
  "from": "2026-12-04",
  "to": "2027-01-02",
  "as_of": "2027-01-02T11:32:00Z",
  "uncounted_campaigns": 0,
  "totals": {
    "campaigns": 8,
    "sms":   { "sent": 42710, "cancelled": 4598, "failed": 280, "skipped": 994, "unknown": 26 },
    "email": { "sent": 66525, "cancelled": 6093, "failed": 304, "skipped": 703, "unknown": 8 }
  },
  "previous": {
    "campaigns": 6,
    "sms":   { "sent": 38100, "cancelled": 0, "failed": 240, "skipped": 810, "unknown": 12 },
    "email": { "sent": 59400, "cancelled": 0, "failed": 290, "skipped": 640, "unknown": 5 }
  },
  "days": [ { "day": "2026-12-04", "sms": 0, "email": 0 } ],
  "reasons": [ { "channel": "sms", "status": "skipped", "reason": "no_consent", "count": 716 } ]
}
```

- `totals.campaigns`: bu dönemde en az bir mesajı sonuçlanmış kampanyalar.
- `previous`: hemen önceki, aynı uzunluktaki dönem. O dönemde hiç mesaj yoksa sayılar 0'dır ve arayüz yüzde göstermez. Dönem bugünü içeriyorsa bugün henüz bitmemiştir; karşılaştırma bunu belirtmelidir.
- `days`: dönemin her günü, mesaj olmayan gün de 0 ile. Yalnızca gönderilenler.
- `reasons`: `failed`, `skipped` ve `unknown` için, yalnızca sıfırdan büyük olanlar, çoktan aza. `cancelled` tek nedenlidir, burada tekrarlanmaz. `reason` değerleri canlı paneldekilerle aynıdır; nedeni olmayan kayıtta `""`.

## `GET /reports/campaigns?from=2026-12-04&to=2027-01-02&cursor=…`

```json
{
  "as_of": "2027-01-02T11:32:00Z",
  "campaigns": [
    {
      "id": "…", "brief": "…", "state": "finished",
      "last_day": "2026-12-31",
      "sms":   { "sent": 4870, "cancelled": 0, "failed": 31, "skipped": 112, "unknown": 3 },
      "email": { "sent": 6935, "cancelled": 0, "failed": 28, "skipped": 77, "unknown": 1 }
    }
  ],
  "previous_cursor": null,
  "next_cursor": null
}
```

- Dönemde en az bir mesajı sonuçlanmış kampanyalar; oluşturulma zamanına göre yeniden eskiye, sayfada en fazla 25.
- Sayılar **yalnızca bu döneme** aittir. Dönemin dışına taşan kampanyada toplam, kampanya sayfasındakinden az olabilir. Gönderilen kampanyada canlı panel daha yenidir.
- `brief` kısaltması, `state` ve cursor kuralları [campaign-list.md](campaign-list.md) ile aynıdır.

## Arayüz
- Sayfa kendini yenilemez, kişi "Yenile"ye basar. Üç istek oturumu normal biçimde uzatır. Dakikada birden sık yenilemek `summary` ve `campaigns` sayılarını değiştirmez.
- **Ulaşılabilen müşteriler** için ayrı uç yoktur: `POST /segments/audience`, koşulsuz kuralla. Bütün müşterileri saydığı için sayfa onu beklemeden görünmeli, "Yenile" onu tekrarlamamalıdır.

## Hatalar

| Durum | `code` | Ne zaman |
|---|---|---|
| 400 | `invalid_filter` | Bozuk tarih, tek tarih, `from` > `to`, 366 günden uzun dönem, bozuk cursor. `details`: parametre adları |
| 401 | `not_signed_in` | Oturum yok |
