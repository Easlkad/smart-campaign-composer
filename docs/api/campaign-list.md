# Kampanya listesi: arama, filtre ve sayfalama sözleşmesi

Adresler API'ye göredir; tarayıcıda önlerine `/api` gelir. Hata biçimi ve oturum kuralları: [auth.md](auth.md).

Listenin iki görünümü var:
- **Gruplar** (açılış): bugünkü `GET /campaigns`.
- **Sonuçlar** (arama, filtre, sıralama veya "Bütün kampanyalar" seçilince): `GET /campaigns/search`, sayfalı düz liste.

## Her satırda `state`
`GET /campaigns` ve `GET /campaigns/search` satırlarına tek bir alan eklenir, kalanı aynı kalır:

```json
"state": "sending"
```

| `state` | Anlamı |
|---|---|
| `draft` | Onaylanmamış, onay talebi yok |
| `requested` | Geçerli onay talebi var |
| `declined` | Claude reddetti, onaylanamaz |
| `scheduled` | Onaylandı, başlama saati gelmedi |
| `cancelled` | Başlama saatinden önce durduruldu |
| `sending` | Başladı, bekleyen mesaj var |
| `finished` | Başladı, bekleyen mesaj kalmadı |
| `stopping` | Durduruldu, bekleyen mesaj var |
| `stopped` | Durduruldu, bekleyen mesaj kalmadı |

- Bekleyen mesaj, satırdaki `waiting` ile aynı şeydir; henüz hazırlanmamış parçaları da sayar.
- Bugün bu kural arayüzde (`web/src/campaign/summary.ts`, `stateOf`). Backend verince oradan silinir.
- `state` ile aşağıdaki `status` filtresi aynı kuraldan çıkmalıdır. Yoksa "Tamamlandı" filtresinde "Gönderiliyor" yazan bir satır görünür.

## Aramak ve filtrelemek
`GET /campaigns/search?q=indirim&status=draft&status=requested&sort=newest`

| Parametre | Kural |
|---|---|
| `q` | Brief'in **tamamında** geçen ifade. Baştaki ve sondaki boşluk silinir, en fazla 200 karakter. Büyük-küçük harf önemsizdir. `i`, `İ`, `ı` ve `I` aynı harf sayılır, çünkü brief'te Türkçe ve İngilizce kelimeler karışıktır: `instagram` = `Instagram`, `istanbul` = `İSTANBUL`. Diğer harfler ayrıdır, `ş` ile `s` eşleşmez. `%`, `_` ve `\` düz karakterdir |
| `status` | Yukarıdaki `state` değerleri. Tekrarlanabilir, aralarında VEYA |
| `created_by` | Kullanıcı adı |
| `created_from`, `created_to` | `2026-12-31`. İki gün de dahildir, gün Türkiye saatine göredir. Biri tek başına gelebilir |
| `sort` | `newest` (varsayılan) veya `oldest`. Oluşturulma zamanına göre, eşitlikte `id` |
| `cursor` | Önceki cevaptan alınan değer. Yoksa ilk sayfa |

- Hepsi isteğe bağlıdır, farklı parametreler arasında VE vardır. Boş değer, parametre yok demektir.
- Kimin oluşturduğu bilinmeyen eski kampanyalar `created_by` filtresinde çıkmaz.

`200`:

```json
{
  "campaigns": [],
  "total": 137,
  "total_is_minimum": false,
  "previous_cursor": null,
  "next_cursor": "bjowMTk4…"
}
```

- `campaigns`: en fazla 25 satır, biçimi `GET /campaigns` satırıyla aynı.
- `total`: filtrelere uyan kampanyalar, sayfadan bağımsız. En fazla 1.000'e kadar sayılır.
- `total_is_minimum`: 1.000'den fazla varsa `true` olur ve `total` 1.000 kalır; arayüz "1.000+" yazar. Tam 1.000 kampanyada `false`'tur.

### Cursor
- Arayüz cursor'ın içine bakmaz, yalnızca geri gönderir. Konumu (`id`) ve yönü (sonraki veya önceki) taşıması yeter.
- Cursor filtreleri taşımaz. Arayüz filtre veya sıralama değişince onu atar.
- `next_cursor` ve `previous_cursor`, o yönde satır varsa dolu, yoksa `null`.
- Satırlar her iki yönde de `sort` sırasıyla döner.
- **Öncekine dönünce başa varılırsa** 25'ten az satır kalabilir. O durumda ilk sayfa, cursor hiç verilmemiş gibi tam döner.
- Cursor'ın gösterdiği kampanya filtreye artık uymasa da konum geçerlidir.
- Cursor adreste durur ve açık sayfa onunla yenilenir, bu yüzden süresi dolmamalıdır.
- Konumda hiç satır kalmadıysa boş dizi döner ve iki cursor da `null` olur; hata değildir. Arayüz ilk sayfaya gider.

### Hatalar

| Durum | `code` | Ne zaman |
|---|---|---|
| 400 | `invalid_filter` | Bilinmeyen `status` veya `sort`, bozuk tarih ya da cursor, uzun `q`, `created_from` > `created_to`. `details`: parametre adları, örneğin `["cursor"]` |
| 401 | `not_signed_in` | Oturum yok |

**Oturum:** Açık liste kendini 5 saniyede bir (gönderim sürerken) veya dakikada bir yeniler. Bu yüzden `GET /campaigns` gibi oturumu **uzatmaz** (`unattended`).

## Oluşturan kişiler
`GET /campaigns/creators`: en az bir kampanya oluşturmuş kişiler, ada göre Türkçe sıralı. Kapatılmış kullanıcılar da dahildir, çünkü kampanyaları durur.

```json
{ "creators": [ { "username": "demo-pazarlama", "name": "Demo Pazarlamacı" } ] }
```

Liste sayfası açılınca bir kez sorulur, kendiliğinden tekrarlanmaz.

## Backend için notlar
- `/campaigns/search` ve `/campaigns/creators`, `/campaigns/{id}` ile aynı biçimdedir; Go'nun router'ı sabit yolu önce seçer.
- `id` zamana göre sıralı (`uuidv7`), bugünkü liste de ona göre sıralanıyor.
- Çok kampanyayla süreler: [ölçüm](../performance/README.md#kampanya-araması).
