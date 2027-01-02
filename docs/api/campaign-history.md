# Kampanya geçmişi sözleşmesi

Adresler API'ye göredir; tarayıcıda önlerine `/api` gelir. Hata biçimi ve oturum kuralları: [auth.md](auth.md). Üç uç da giriş yapan herkese açıktır, oturumu uzatır ve kendiliğinden tekrarlanmaz.

- **Sürüm (`version`):** Taslağın bir hali. Her kayıtta bir artar, tamamı saklanır.
- **Olay:** Kampanyanın başına gelen bir şey. Onay gibi olaylar yeni sürüm oluşturmaz, hangi sürüme ait olduğunu söyler.

Geçmiş değiştirilemez ve silinemez.

## Olaylar
`GET /campaigns/{id}/history`

| Parametre | Kural |
|---|---|
| `grouped` | `true` (varsayılan): aynı kişinin arka arkaya kayıtları tek satırdır. `false`: her kayıt ayrı satır |
| `cursor` | Önceki cevabın `next_cursor` değeri. Yoksa en yeniden başlar |

`200`, en yeni önce, en fazla 25 satır:

```json
{
  "events": [
    {
      "number": 17,
      "group_start": 4,
      "kind": "edited",
      "version": 15,
      "previous_version": 1,
      "saves": 14,
      "began_at": "2027-01-02T10:00:00Z",
      "at": "2027-01-02T10:12:00Z",
      "by": { "username": "demo-pazarlama", "name": "Demo Pazarlamacı" },
      "changes": {
        "rule": true,
        "angle_b": false,
        "texts": [ { "language": "tr", "variant": "a", "change": "edited" } ]
      },
      "details": {}
    }
  ],
  "next_cursor": "MTY"
}
```

- `number`: olayın kampanya içindeki sırası. Gruplu satırda son kaydınkidir, yani aynı kişi kaydettikçe büyür.
- `group_start`: gruptaki ilk kaydın numarası; grup olmayan olayda `number` ile aynı. Hiç değişmez. Gruplu listede satırın anahtarı budur, `grouped=false` listesinde anahtar `number`'dır ve `group_start` satırın hangi gruba ait olduğunu söyler.
- `previous_version`: karşılaştırılacak sürüm, gruplu satırda gruptan önceki hal. **`null` olabilir:**
  - Olay yeni sürüm oluşturmadıysa (onay, talep, durdurma gibi) veya ilk sürümse (`created`, `tracking_started`).
  - Önceki sürüm saklanmamışsa.
- `by`: `null` ise bilinmiyor (kullanıcılardan önce oldu veya sistem yazdı).
- `saves`, `began_at`, `at`: gruptaki kayıt sayısı, ilk ve son kaydın zamanı. Tek olayda `saves` 1'dir, iki zaman aynıdır.
- `changes`: satırın `previous_version` ile `version` arasında neyi değiştirdiği. Yalnızca `edited`, `restored` ve `instructed` satırlarında doludur, diğerlerinde ve `previous_version` `null` ise `null`. Aynı kişi yaptığını geri aldıysa hepsi boş olabilir.
  - `change`: `added`, `removed`, `edited` (metin değişti) veya `checked` (metin aynı, pazarlamacı uygun olduğunu onayladı veya yeniden kontrol gerekti).
- `next_cursor`: daha eskisi varsa dolu, yoksa `null`. Yeni olay eklenince eski sayfalar kaymaz.

**Gruplama:** Aynı kişinin aralarında 10 dakikadan az olan `edited` kayıtları bir gruptur. Başka biri kaydederse veya araya başka bir olay girerse yeni grup başlar.

### Olay türleri

| `kind` | Anlamı | `details` |
|---|---|---|
| `created` | Oluşturuldu | |
| `edited` | Taslak değişti | |
| `restored` | Eski bir sürüme dönüldü | `{ "from_version": 5 }` |
| `instructed` | Doğal dille istenen bir öneri kabul edildi ([sözleşme](campaign-edits.md)) | `{ "instruction": "…", "scope": null, "unfulfilled": [] }` |
| `approval_requested` | Onaya gönderildi | |
| `request_ended` | Taslak değiştiği için onay talebi düştü. Hemen ardından `edited`, `restored` veya `instructed` gelir | |
| `approved` | Onaylandı | `{ "gaps_accepted": false, "everyone_accepted": false, "groups_accepted": true, "fallbacks_accepted": ["en"] }` |
| `scheduled` | İleri bir saate kuruldu. `approved` ile birlikte yazılır | `{ "scheduled_at": "2027-01-03T07:00:00Z" }` |
| `cancelled` | Başlama saatinden önce durduruldu | |
| `stopped` | Gönderim başladıktan sonra durduruldu | |
| `declined` | Claude reddetti. `by`, metni isteyen kişidir | `{ "reason": "fraud" }` |
| `tracking_started` | Geçmiş tutulmaya başladı. Önceki sürümler yok | |

Arayüz bilmediği bir `kind` görürse satırı atlamasın, genel bir ifade göstersin.

**Geçmiş özelliğinden eski kampanyalar:** Bilinen olayları (oluşturma, son talep, onay, zamanlama, durdurma) kişisi ve zamanıyla eklenir. Eski metinleri yoktur. Kabul edilen uyarılardan yalnızca bilinenler `details` içindedir. Reddin zamanı bilinmediği için `declined` olayı eklenmez.

## Gönderimin başlangıcı, bitişi ve işlem özeti
Kampanyanın tamamını döndüren bütün uçlara iki alan eklenir:

```json
"sending_started_at": "2027-01-03T07:00:00Z",
"sending_finished_at": "2027-01-03T07:42:10Z"
```

- `sending_started_at`: kampanyanın gönderilmeye hak kazandığı an, yani zamanlandıysa o saat, değilse onay. Başka kampanyalarla sıra paylaşıldığı için ilk mesaj biraz sonra çıkabilir. Saati gelmediyse veya gelmeden iptal edildiyse `null`.
- `sending_finished_at`: son mesajın sonuçlandığı an; durdurulan kampanyada kalan mesajların kapatıldığı an. Gönderim sürerken `null`. Bitişten sonra dolması 10 saniye kadar sürebilir, bu uçta canlı panel bittiğinde hemen gelmeyebilir. Canlı akışın son olayı ise onu hemen taşır (aşağıda).

Bunlar kişilerin işlemi olmadığı için olay listesinde satır değildir.

İşlem özeti için ayrı bir uç yoktur, hepsi `GET /campaigns/{id}` cevabındadır: `created_at`/`created_by`, `approval_requested_at`/`approval_requested_by`, `approved_at`/`approved_by`, `scheduled_at`, `stopped_at`/`stopped_by` ve yukarıdaki iki alan.

## Canlı akışta durdurma ve bitiş
`GET /campaigns/{id}/progress` akışının her `progress` olayına üç alan eklenir. Mevcut alanlar (`started`, `sms`, `email`, `variants`, `finished`, `stopped`) aynen kalır.

```json
{
  "started": true,
  "sms": {}, "email": {}, "variants": null,
  "finished": true,
  "stopped": true,
  "stopped_at": "2027-01-03T07:20:00Z",
  "stopped_by": { "username": "demo-onayci", "name": "Demo Onaycı" },
  "finished_at": "2027-01-03T07:20:03Z"
}
```

- `stopped_at`, `stopped_by`: `stopped` `true` olduğu ilk olaydan itibaren dolu, yoksa `null`. Durdurma `finished`'dan birkaç saniye önce görünebilir, çünkü kalan mesajlar o arada kapatılır. Kimin durdurduğu kaydedilmeden önceki kampanyalarda `stopped_by` `null`'dır.
- `finished_at`: `GET /campaigns/{id}` içindeki `sending_finished_at` ile aynı an. Yalnızca `finished` `true` iken dolar. Gönderim başlamadan iptal edildiyse veya hiç mesaj yoksa `finished` `true` iken de `null`'dır.
- **Son olay** `finished: true` olandır, ardından akış kapanır. Üç alanın son halini taşır; bu bilgiler için kampanyayı yeniden sormak gerekmez.
- Bitmiş kampanyaya bağlanınca tek olay gelir, o da bu alanları taşır.

## Bir sürüm
`GET /campaigns/{id}/revisions/{version}`

```json
{
  "version": 5,
  "at": "2027-01-02T10:03:00Z",
  "by": { "username": "demo-pazarlama", "name": "Demo Pazarlamacı" },
  "rule": { "conditions": [] },
  "texts": [],
  "angle_b": "",
  "unsupported": []
}
```

`rule`, `texts`, `angle_b` ve `unsupported`, `GET /campaigns/{id}` ile aynı biçimdedir. Brief hiç değişmediği için burada yoktur. Karşılaştırmak için arayüz `previous_version` ile `version`'ı ister. Sürümler değişmez, arayüz bellekte tutabilir.

## Eski sürüme dönmek
`POST /campaigns/{id}/restore`

```json
{ "version": 15, "from_version": 5, "approval_requested_at": null }
```

`version` ekranda görülen güncel sürüm, `from_version` dönülecek olandır. `approval_requested_at`, kişinin ekranda gördüğü onay talebinin zamanıdır: kampanyadaki aynı adlı alan olduğu gibi gönderilir, talep yoksa `null`. Üçü de zorunludur. `200`, kampanyanın tamamını yeni sürümüyle (16) döner.

- Hiçbir sürüm silinmez. Dönüş de bir sürümdür, ondan da dönülebilir.
- **Kurallar yeniden çalışır:** Kural bugünkü değerlerle denetlenir; örneğin artık olmayan bir şehir `invalid_rule` verir. Metinlerin uzunluğu, linkleri ve güncelliği, düzenlemede olduğu gibi, onaya gönderirken ve onayda denetlenir.
- Onay talebi varsa düşer. **Kişinin görmediği bir talep düşürülmez:** O arada yeni talep geldiyse hiçbir şey değişmez ve `409 approval_request_changed` döner. Onay talebi `version`'ı artırmadığı için bunu `version_conflict` yakalamaz.
- Bu hatada arayüz kampanyayı yeniden okur, talebi gösterir ve kişiye yeniden sorar. Kendiliğinden tekrar denememelidir.
- Zaman metni değiştirilmeden gönderilmelidir. JavaScript'in `Date`'i mikrosaniyeleri attığı için ondan geçirilen değer eşleşmez.
- Dönülecek sürüm bugünkünün aynısıysa hiçbir şey değişmez ve `version` artmaz.

## Hatalar

| Durum | `code` | Ne zaman |
|---|---|---|
| 400 | `invalid_filter` | Bozuk `grouped` veya `cursor`. `details`: parametre adları |
| 400 | `invalid_request` | Dönüşte `version`, `from_version` veya `approval_requested_at` eksik (talep yoksa `null` yazılmalı) |
| 404 | `campaign_not_found` | Kampanya yok |
| 404 | `revision_not_found` | Bu sürüm yok veya saklanmamış |
| 409 | `version_conflict` | Kampanya okunduktan sonra değişmiş |
| 409 | `approval_request_changed` | Dönüşten önce, kişinin görmediği bir onay talebi gelmiş |
| 409 | `already_approved` | Onaylı kampanyada eski sürüme dönülmez |
| 422 | `invalid_rule`, `invalid_content` | Eski sürüm bugünkü kurallara uymuyor |
