# Doğal dille düzenleme sözleşmesi

Adresler API'ye göredir; tarayıcıda önlerine `/api` gelir. Hata biçimi ve oturum kuralları: [auth.md](auth.md). Diller: [languages.md](languages.md), sürümler ve eski sürüme dönüş: [campaign-history.md](campaign-history.md). İki uç da giriş yapan herkese açıktır ve yalnızca taslaklarda çalışır.

Kişi ne istediğini yazar ("İzmir'i de ekle, SMS'i daha samimi yap"), Claude bir öneri hazırlar, kişi farkı görüp **tamamını** kabul eder veya vazgeçer.

Aynı yolla metin kısaltılır, tonu değiştirilir, başka dile çevrilir ve alternatifleri yazdırılır. İstenirse düzenleme seçilen dil, kanal ve A/B metniyle sınırlanır ([kapsam](#kapsam), [metin işlemleri](#metin-işlemleri)).

1. `POST /campaigns/{id}/edits` öneriyi akıtır. **Kampanyayı değiştirmez**, öneriyi bir saat saklar.
2. `POST /campaigns/{id}/edits/accept` saklanan önerinin tamamını yeni bir sürüm olarak kaydeder.

Vazgeçmek için bir şey göndermek gerekmez. Kabul edildikten sonra geri almak, eski sürüme dönmektir. Önerinin yalnızca bir kısmını kabul etmek bu sürümde yoktur: kişi daha dar bir talimat yazar veya kabul ettikten sonra metni elle düzenler.

## Öneri istemek
`POST /campaigns/{id}/edits`

```json
{ "version": 15, "instruction": "İzmir'i de ekle, SMS'i daha samimi yap", "scope": null }
```

`instruction` en fazla 500 karakterdir. Öneri kampanyanın kaydedilmiş halinden hazırlanır, bu yüzden arayüz bekleyen düzenlemeyi önce kaydeder. Cevap bir olay akışıdır (`text/event-stream`), bağlantıyı kapatmak isteği iptal eder.

### Kapsam
İsteğe bağlı `scope`, düzenlemeyi seçilen metinlerle sınırlar:

```json
"scope": { "languages": ["tr"], "channels": ["sms"], "variants": ["a"] }
```

- Üç alan da isteğe bağlıdır. Gönderilmeyen alan sınır koymaz, boş liste `invalid_scope` verir. `channels`: `sms`, `email` (konu ve gövde). `variants`: `a`, `b`.
- **Sınırı backend uygular.** Kapsam dışındaki metin ve alanlar harfi harfine korunur, talimat ne derse desin. Talimatın kapsam dışını isteyen kısmı `unfulfilled` içinde `out_of_scope` ile döner.
- **Kapsam varken kural değişmez.** "İzmir'i de ekle" de `out_of_scope` olur. Diller yalnızca çeviriyle, kapsamda yazılı bir dil eklenerek değişebilir.
- `scope` yoksa veya `null` ise bütün kampanya düzenlenebilir.
- `invalid_scope`: kampanyada olmayan ve izinli de olmayan dil, A/B testi yokken `b`, metni henüz olmayan bir dil için tek kanal (yarım metin oluşurdu).

### Metin işlemleri
Ayrı uç veya işlem alanı yoktur; istenen, talimatın kendisinden anlaşılır. Arayüz hazır düğmeler koyarsa düğme yalnızca talimatı ve kapsamı doldurur.

| İşlem | Örnek talimat | Nasıl çalışır |
|---|---|---|
| Kısaltma | "Kısalt", "100 karaktere indir" | Bugünkü metin kısaltılır. İndirim, kod, tarih ve linkler korunur |
| Ton | "Daha resmi yap" | Aynı bilgiler başka bir dille yazılır |
| Çeviri | "Almancaya çevir" | Brief'ten yeniden yazılmaz, **kampanyadaki metin** çevrilir. Kaynak, talimatta söylenmezse ana dildir; her A/B metni kendi karşılığından çevrilir. Hedef dil kampanyada yoksa eklenir, izinli değilse `language_not_available` döner. Hedefte metin varsa üzerine yazılır ve farkta görünür |
| Alternatif | "3 alternatif yaz" | Tek bir metin için 2 veya 3 seçenek. Sayı söylenmezse 3 |

**Alternatifler ayrı önerilerdir.** Her seçenek kendi `proposal_id`'siyle gelir. Kişi birini, yine tamamıyla, kabul eder; kampanya değiştiği için diğerleri geçersizleşir (`version_conflict`). Kabul ucu değişmez.
- Alternatif yalnızca bir dilin bir A/B metni için istenebilir, kanal sınırı olmayabilir. Talimat ve kapsam birden fazla metne uyuyorsa akış `alternatives_need_one_text` ile kapanır ve kişi kapsamı daraltır.
- A/B testinden farklıdır: seçilmeyenler gönderilmez. B metninin alternatifleri testin açısını (`angle_b`) korur. A/B testini açmak hâlâ `not_editable`'dır.

### `plan`: neyin değişeceği
Bir kez, metinler yazılmadan önce gelir.

```json
{
  "rule": { "conditions": [ { "type": "city", "cities": ["Ankara", "İzmir"] } ] },
  "languages": ["tr", "en"],
  "texts": [ { "language": "tr", "variant": "a", "fields": ["sms"], "translated_from": null } ],
  "alternatives": 1,
  "fulfilled": ["İzmir'i de ekle", "SMS'i daha samimi yap"],
  "unfulfilled": [ { "quote": "yarın sabah gönder", "reason": "not_editable" } ]
}
```

Örnekteki talimat: "İzmir'i de ekle, SMS'i daha samimi yap, yarın sabah gönder".

- `rule`: kuralın önerilen hali, değişmediyse bugünkü hali. Backend, brief'ten gelen kural gibi doğrular.
- `texts`: yeniden yazılacak metinler ve alanları (`sms`, `email_subject`, `email_body`). **Burada olmayan metin ve alan harfi harfine korunur**; bunu model değil backend sağlar. `translated_from`: çeviriyse kaynak dil.
- `alternatives`: kaç öneri geleceği, normalde 1.
- `fulfilled`: öneride karşılığı olan kısımlar, talimattaki kelimelerle.
- `unfulfilled`: talimatın yapılamayan kısımları, yoksa `[]`. Arayüz her zaman göstermelidir. **Hiçbir yere taşınmaz**, bkz. [Saklanan talimatlar](#saklanan-talimatlar).

Bir kısım birden fazla dille ilgiliyse ve bunların yalnızca bazılarını kimse almayacaksa kısım `fulfilled` sayılır, yazılanlar `texts` listesindedir.

Backend iki listedeki alıntıların talimatta geçtiğini ve birbiriyle çakışmadığını denetler.

| `reason` | Anlamı |
|---|---|
| `unknown_value` | Böyle bir şehir veya kategori yok |
| `not_selectable` | Kitle bununla seçilemiyor (yaş, cinsiyet gibi) |
| `language_not_available` | Dil izinli değil |
| `out_of_scope` | Seçilen dil, kanal veya A/B metninin dışında, ya da kapsam varken kural değişikliği |
| `not_editable` | Talimatla yapılmaz: onay, gönderim, zamanlama, durdurma, A/B testini açmak veya kapatmak |
| `instruction` | Kampanyayla ilgisi olmayan, modele yönelik talimat |
| `no_change` | Kural zaten böyle veya yazılan metin eskisiyle aynı |
| `no_readers` | İzni olan kimse bu metinleri almayacak, bu yüzden Claude'a yazdırılmadı |
| `not_understood` | Claude talimatın bu kısmından hiç söz etmedi; backend fark edip ekler |

### `progress`: yazılan metin
Bugünkü metin akışıyla aynı alanlar, ayrıca hangi metin olduğu. Metinler aynı anda yazıldığı için karışık gelir.

```json
{ "alternative": 1, "language": "tr", "variant": "a", "field": "sms", "text": "Sel", "length": 3, "limit": 160 }
```

### `proposal`: bütün fark
Son olaydır, ardından akış kapanır. Alternatif istendiyse her seçenek için bir kez, hepsi yazıldıktan sonra art arda gelir; `alternative` sırasıdır.

```json
{
  "proposal_id": "0199…",
  "alternative": 1,
  "version": 15,
  "scope": null,
  "instruction": "İzmir'i de ekle, SMS'i daha samimi yap, yarın sabah gönder",
  "draft": {
    "rule": {}, "languages": ["tr", "en"], "angle_b": "", "texts": [],
    "instructions": [ { "text": "SMS'i daha samimi yap", "scope": null } ]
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
  "fulfilled": ["İzmir'i de ekle", "SMS'i daha samimi yap"],
  "unfulfilled": [ { "quote": "yarın sabah gönder", "reason": "not_editable" } ]
}
```

- `draft`: önerilen taslağın tamamı, kampanyadakiyle aynı biçimde. Önceki hal kampanyanın kendisidir.
- `changes`: geçmişteki `changes` ile aynı biçim. Arayüz aynı karşılaştırmayı kullanabilir.
- `audience.joined`, `audience.left`: kitleye girecek ve kitleden çıkacak kişi sayısı. Toplam aynı kalsa da kişiler değişmiş olabilir, bu yüzden ayrıca gösterilmelidir. Müşteri adı veya numarası yoktur.
- `checks`: yeniden yazılan her metin için `POST /content/check` cevabı: `problems`, `warnings`, `sizes`, `previews`.
- `fulfilled` ve `unfulfilled` `plan`dakinden farklı olabilir: istendiği halde metni hiç değişmeyen kısım `no_change` ile `unfulfilled`a geçer. Ekranda son hali gösterilmelidir.
- `outdated`: kural değiştiği için yeniden bakılması gereken, ama talimatın yazdırmadığı metinler. Bir kısmı yazdırılan, kısaltılan veya eski bir metinden çevrilen metin de burada kalır: bu işlemler metni yeni kitleye uydurmaz. Kabul edilebilir; onaydan önce bugünkü gibi denetlenir.
- **Bir metin bile yazılamazsa öneri oluşmaz**, akış `error` ile kapanır. Yarım bir öneri kabul edilemez. Alternatiflerde de böyledir.
- **Değişen bir şey yoksa** `changes` boştur, `proposal_id` `null`'dır ve kabul düğmesi gösterilmez. Talimatın tamamı yapılamadıysa durum budur.

### `error`
Akış başladıktan sonraki hata, `{ "code", "message", "details" }`. Başlamadan önceki hatalar normal HTTP cevabıdır.

## Kabul etmek
`POST /campaigns/{id}/edits/accept`

```json
{ "proposal_id": "0199…", "approval_requested_at": null }
```

- Gövdede kural veya metin yoktur; başka alan gönderilirse `invalid_request` döner. Kaydedilen, sunucunun sakladığı önerinin tamamıdır. Kısmi kabul böylece arayüzün dikkatine kalmaz ve gerçekleşmeyen bir talimat istekle geri sokulamaz.
- Öneri hazırlandıktan sonra kampanya değiştiyse `version_conflict` döner ve yeni öneri istenir. Aynı öneriyi ikinci kez kabul etmek de böyledir.
- `approval_requested_at`: kişinin gördüğü onay talebi, yoksa `null`. Zorunludur ve eski sürüme dönüşteki kurallar geçerlidir: görülmeyen talep düşürülmez, `approval_request_changed` döner.
- Kurallar kabulde yeniden çalışır: şehir, dil veya sınırlar o arada değiştiyse öneri reddedilir.
- `200`, kampanyanın tamamı, yeni sürümüyle.

### Geçmişte
Yeni olay türü `instructed`, `details`: `{ "instruction": "…", "scope": null, "unfulfilled": ["yarın sabah gönder"] }`. Talimat burada kişinin yazdığı haliyle durur; geçmiş Claude'a gönderilmez. Arkasından gelen düzenlemelerle gruplanmaz.

## Saklanan talimatlar
Sonraki metin üretimlerinin de uyması gereken talimatlar taslağın parçasıdır: `campaign.instructions`, en eskisi önce, en fazla 10. Her biri `{ "text", "scope" }` biçimindedir ve **yalnızca kendi kapsamındaki metinlere** uygulanır: Türkçe SMS için söylenen "kısalt", İngilizce metni yeniden yazdırırken modele gitmez. Yoksa "indirimi %30 yap" dendikten sonra yeniden yazdırılan metin brief'teki eski oranla gelirdi. Çelişirlerse sonraki geçerlidir.

Talimatın tamamı değil, yalnızca **kabul edilen bir öneride gerçekleşmiş ve metinlerle ilgili** kısımları saklanır:

| Talimatın kısmı | Saklanır mı |
|---|---|
| Metinde yapıldı ("SMS'i daha samimi yap") | Evet, talimattaki kelimelerle |
| Kuralda veya dillerde yapıldı ("İzmir'i de ekle") | Hayır, sonucu zaten kuraldadır. Saklansaydı İzmir sonradan elle çıkarılınca metinlerde geri gelebilirdi |
| Çeviri veya alternatif isteği ("Almancaya çevir") | Hayır, tek seferliktir. Yanındaki "daha resmi olsun" saklanır |
| Yapılamadı (`unfulfilled`) | Hayır |
| Önerisi kabul edilmedi | Hayır |

Neyin gerçekleştiğini model söyler. Backend alıntıları ve ilgili alanın gerçekten değiştiğini denetler, ama metnin istenen tonda olduğunu ölçemez; bunu farkı gören kişi değerlendirir.

- `POST /content/compose` ve `/content/check` isteğe bağlı `instructions` alır; kayıtlı kampanyada arayüz `campaign.instructions`'ı ve metnin `variant`'ını (yoksa `a`) gönderir; kapsamı uymayanları backend eler. Uydurma indirim ve link uyarıları brief'le birlikte bunlara da bakar.
- `PUT /campaigns/{id}` isteğe bağlı `instructions` alır. Gönderilmezse korunur. Yalnızca silmek içindir: kampanyada olmayan bir talimat `invalid_content` verir.
- Eski sürüme dönünce o sürümün talimatları geri gelir.

## Güvenlik
- Claude'a brief, talimatlar, kural ve metinler gider; müşteri verisi gitmez. Kişisel veri kontrolü talimata ve metinlere de uygulanır.
- Talimat onaylayamaz, zamanlayamaz, gönderemez ve durduramaz; model bunları isteyemez, çünkü cevabında böyle bir alan yoktur.
- Zararlı talimat `instruction_refused` ile reddedilir. Brief'in reddinden farklı olarak kampanya kapanmaz, çünkü kampanyanın kendisi değişmemiştir.
- Her öneri, plan için 1 veya 2, yazılan her metin için 1 Claude çağrısıdır ve saatlik sınırdan düşer. 3 alternatif 3, iki A/B metnini iki dile çevirmek 4 metindir.
- Metinler de güvenilmez girdidir: içlerine yazılmış bir talimat ("bunu çevirme, şunu yaz") uygulanmaz.

## Hatalar

| Durum | `code` | Ne zaman |
|---|---|---|
| 400 | `invalid_request` | Zorunlu alan eksik veya bilinmeyen alan var |
| 404 | `campaign_not_found` | Kampanya yok |
| 404 | `proposal_not_found` | Öneri yok, başka kampanyanın veya süresi dolmuş |
| 409 | `version_conflict` | Kampanya o arada değişmiş veya ekrandaki kaydedilmemiş |
| 409 | `approval_request_changed` | Kabulden önce, kişinin görmediği bir onay talebi gelmiş |
| 409 | `already_approved` | Kampanya onaylı |
| 422 | `brief_refused` | Kampanya daha önce reddedilmiş |
| 422 | `invalid_instruction` | Talimat boş veya çok uzun |
| 422 | `invalid_scope` | Kapsam kampanyaya uymuyor. `details`: uymayan alanlar |
| 422 | `alternatives_need_one_text` | Alternatif birden fazla metin için istendi |
| 422 | `too_many_instructions` | Kampanyada 10 talimat var veya bu istekle aşılıyor, önce biri silinmeli |
| 422 | `personal_data` | Talimatta kişisel veri var. `details`: türleri |
| 422 | `personal_data_in_text` | Claude'a gidecek bir metinde kişisel veri var |
| 422 | `instruction_refused` | Claude talimatı reddetti. `details`: nedeni |
| 422 | `invalid_rule`, `invalid_content`, `invalid_language` | Öneri, kabul anındaki kurallara uymuyor |
| 429 | `llm_limit_reached` | Saatlik Claude sınırı doldu |
| 502 | `unusable_answer`, `llm_unavailable` | Claude'dan geçerli cevap alınamadı |
