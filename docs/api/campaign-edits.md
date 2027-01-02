# Doğal dille düzenleme sözleşmesi

Adresler API'ye göredir; tarayıcıda önlerine `/api` gelir. Hata biçimi ve oturum kuralları: [auth.md](auth.md). Diller: [languages.md](languages.md), sürümler ve eski sürüme dönüş: [campaign-history.md](campaign-history.md). İki uç da giriş yapan herkese açıktır ve yalnızca taslaklarda çalışır.

Kişi ne istediğini yazar ("İzmir'i de ekle, SMS'i daha samimi yap"), Claude bir öneri hazırlar, kişi farkı görüp kabul eder.

1. `POST /campaigns/{id}/edits` öneriyi akıtır. **Hiçbir şey kaydetmez.**
2. `POST /campaigns/{id}/edits/accept` kabul edileni yeni bir sürüm olarak kaydeder.

Vazgeçmek için bir şey göndermek gerekmez. Kabul edildikten sonra geri almak, eski sürüme dönmektir.

## Öneri istemek
`POST /campaigns/{id}/edits`

```json
{ "version": 15, "instruction": "İzmir'i de ekle, SMS'i daha samimi yap" }
```

`instruction` en fazla 500 karakterdir. Öneri kampanyanın kaydedilmiş halinden hazırlanır, bu yüzden arayüz bekleyen düzenlemeyi önce kaydeder. Cevap bir olay akışıdır (`text/event-stream`), bağlantıyı kapatmak isteği iptal eder.

### `plan`: neyin değişeceği
Bir kez, metinler yazılmadan önce gelir.

```json
{
  "rule": { "conditions": [ { "type": "city", "cities": ["Ankara", "İzmir"] } ] },
  "languages": ["tr", "en"],
  "texts": [ { "language": "tr", "variant": "a", "fields": ["sms"] } ],
  "unfulfilled": [ { "quote": "yarın sabah gönder", "reason": "not_editable" } ]
}
```

- `rule`: kuralın önerilen hali, değişmediyse bugünkü hali. Backend, brief'ten gelen kural gibi doğrular.
- `texts`: yeniden yazılacak metinler ve alanları (`sms`, `email_subject`, `email_body`). **Burada olmayan metin ve alan harfi harfine korunur**; bunu model değil backend sağlar.
- `unfulfilled`: talimatın yapılamayan kısımları, yoksa `[]`. Arayüz her zaman göstermelidir.

| `reason` | Anlamı |
|---|---|
| `unknown_value` | Böyle bir şehir veya kategori yok |
| `not_selectable` | Kitle bununla seçilemiyor (yaş, cinsiyet gibi) |
| `language_not_available` | Dil izinli değil |
| `not_editable` | Talimatla yapılmaz: onay, gönderim, zamanlama, durdurma, A/B testini açmak veya kapatmak |
| `instruction` | Kampanyayla ilgisi olmayan, modele yönelik talimat |

### `progress`: yazılan metin
Bugünkü metin akışıyla aynı alanlar, ayrıca hangi metin olduğu. Metinler aynı anda yazıldığı için karışık gelir.

```json
{ "language": "tr", "variant": "a", "field": "sms", "text": "Sel", "length": 3, "limit": 160 }
```

### `proposal`: bütün fark
Son olaydır, ardından akış kapanır.

```json
{
  "version": 15,
  "instruction": "İzmir'i de ekle, SMS'i daha samimi yap",
  "draft": {
    "rule": {}, "languages": ["tr", "en"], "angle_b": "", "texts": [],
    "instructions": ["İzmir'i de ekle, SMS'i daha samimi yap"]
  },
  "unsupported": [],
  "changes": {
    "rule": true, "angle_b": false, "languages": false, "instructions": true,
    "texts": [ { "language": "tr", "variant": "a", "change": "edited" } ]
  },
  "audience": {
    "before": { "total": 800, "sms": 500, "email": 700, "languages": [] },
    "after": { "total": 1100, "sms": 690, "email": 960, "languages": [] },
    "joined": { "total": 300, "sms": 190, "email": 260 },
    "left": { "total": 0, "sms": 0, "email": 0 }
  },
  "checks": [ { "language": "tr", "variant": "a", "draft": {} } ],
  "outdated": ["tr.b"],
  "failed": [],
  "unfulfilled": []
}
```

- `draft`: önerilen taslağın tamamı, kampanyadakiyle aynı biçimde. Önceki hal kampanyanın kendisidir.
- `changes`: geçmişteki `changes` ile aynı biçim. Arayüz aynı karşılaştırmayı kullanabilir.
- `audience.joined`, `audience.left`: kitleye girecek ve kitleden çıkacak kişi sayısı. Toplam aynı kalsa da kişiler değişmiş olabilir, bu yüzden ayrıca gösterilmelidir. Müşteri adı veya numarası yoktur.
- `checks`: yeniden yazılan her metin için `POST /content/check` cevabı: `problems`, `warnings`, `sizes`, `previews`.
- `outdated`: kural değiştiği için yeniden bakılması gereken, ama talimatın yazdırmadığı metinler. Kabul edilebilir; onaydan önce bugünkü gibi denetlenir.
- `failed`: yazılamayan metinler, `{ "language", "variant", "code" }`. `draft` içinde eski halleri durur, öneri yine kabul edilebilir.
- **Değişen bir şey yoksa** `changes` boştur ve kabul düğmesi gösterilmez. Talimatın tamamı yapılamadıysa durum budur.

### `error`
Akış başladıktan sonraki hata, `{ "code", "message", "details" }`. Başlamadan önceki hatalar normal HTTP cevabıdır.

## Kabul etmek
`POST /campaigns/{id}/edits/accept`

```json
{
  "version": 15,
  "approval_requested_at": null,
  "instruction": "İzmir'i de ekle, SMS'i daha samimi yap",
  "rule": {}, "languages": ["tr", "en"], "angle_b": "", "texts": []
}
```

- `version` önerinin hazırlandığı sürümdür. O arada kampanya değiştiyse `version_conflict` döner ve yeni öneri istenir.
- `approval_requested_at`: kişinin gördüğü onay talebi, yoksa `null`. Zorunludur ve eski sürüme dönüşteki kurallar geçerlidir: görülmeyen talep düşürülmez, `approval_request_changed` döner.
- Taslak alanları `proposal.draft`'tan gelir. Kişi yalnızca bir kısmını kabul edebilir (örneğin kural kalsın, metin değişmesin) veya metni düzeltip gönderebilir. Sunucu önerinin kendisini saklamaz; gelen taslağı `PUT` gibi baştan doğrular.
- `200`, kampanyanın tamamı, yeni sürümüyle. Taslak bugünkünün aynısıysa hiçbir şey değişmez, talimat da saklanmaz.

### Geçmişte
Yeni olay türü `instructed`, `details`: `{ "instruction": "…" }`. Arkasından gelen düzenlemelerle gruplanmaz.

## Saklanan talimatlar
Kabul edilen talimatlar taslağın parçasıdır: `campaign.instructions`, en eskisi önce, en fazla 10. Metin sonradan yeniden yazdırılınca da geçerlidirler. Yoksa "indirimi %30 yap" dendikten sonra yeni metin brief'teki eski oranla gelirdi. Çelişirlerse sonraki geçerlidir.

- `POST /content/compose` ve `/content/check` isteğe bağlı `instructions` alır; kayıtlı kampanyada arayüz `campaign.instructions`'ı gönderir. Uydurma indirim ve link uyarıları brief'le birlikte bunlara da bakar.
- `PUT /campaigns/{id}` isteğe bağlı `instructions` alır. Gönderilmezse korunur. Yalnızca silmek içindir: kampanyada olmayan bir talimat `invalid_content` verir.
- Eski sürüme dönünce o sürümün talimatları geri gelir.

## Güvenlik
- Claude'a brief, talimatlar, kural ve metinler gider; müşteri verisi gitmez. Kişisel veri kontrolü talimata ve metinlere de uygulanır.
- Talimat onaylayamaz, zamanlayamaz, gönderemez ve durduramaz; model bunları isteyemez, çünkü cevabında böyle bir alan yoktur.
- Zararlı talimat `instruction_refused` ile reddedilir. Brief'in reddinden farklı olarak kampanya kapanmaz, çünkü kampanyanın kendisi değişmemiştir.
- Her öneri, kural için 1 veya 2, yazılan her metin için 1 Claude çağrısıdır ve saatlik sınırdan düşer.

## Hatalar

| Durum | `code` | Ne zaman |
|---|---|---|
| 400 | `invalid_request` | Zorunlu alan eksik |
| 404 | `campaign_not_found` | Kampanya yok |
| 409 | `version_conflict` | Kampanya o arada değişmiş veya ekrandaki kaydedilmemiş |
| 409 | `approval_request_changed` | Kabulden önce, kişinin görmediği bir onay talebi gelmiş |
| 409 | `already_approved` | Kampanya onaylı |
| 422 | `brief_refused` | Kampanya daha önce reddedilmiş |
| 422 | `invalid_instruction` | Talimat boş veya çok uzun |
| 422 | `too_many_instructions` | Kampanyada 10 talimat var, önce biri silinmeli |
| 422 | `personal_data` | Talimatta kişisel veri var. `details`: türleri |
| 422 | `personal_data_in_text` | Claude'a gidecek bir metinde kişisel veri var |
| 422 | `instruction_refused` | Claude talimatı reddetti. `details`: nedeni |
| 422 | `invalid_rule`, `invalid_content`, `invalid_language` | Kabul edilen taslak kurallara uymuyor |
| 429 | `llm_limit_reached` | Saatlik Claude sınırı doldu |
| 502 | `unusable_answer`, `llm_unavailable` | Claude'dan geçerli cevap alınamadı |
