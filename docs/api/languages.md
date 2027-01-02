# Mesaj dilleri sözleşmesi

Adresler API'ye göredir; tarayıcıda önlerine `/api` gelir. Hata biçimi ve oturum kuralları: [auth.md](auth.md).

- **İzinli diller:** Kurulumun ayarıdır (`LANGUAGES=tr,en,de,fr,es,it`). Yeni dil eklemek yalnızca bu ayarı değiştirmektir; backend'de ve arayüzde kod değişmez. Varsayılan `tr,en,de,fr,es,it`, en fazla 10 dil.
- **Ana dil:** Brief'in dili (`campaign.language`). İzinli listede olmasa da kampanyada her zaman vardır, çünkü kendi dilinde metni olmayan herkese o gider.
- **Kampanyanın dilleri (`languages`):** Pazarlamacının bu kampanya için seçtikleri. Seçilmeyen dili konuşanlar ana dildeki metni alır.

Dil kodu iki küçük harftir (`tr`). Arayüz adını `Intl.DisplayNames` ile bulur; dillere özel liste tutmaz. Arapça gibi sağdan sola yazılan diller şimdilik kapsam dışıdır.

## İzinli diller
`GET /info` cevabına eklenir:

```json
"languages": ["tr", "en", "de", "fr", "es", "it"]
```

## Kampanyadaki seçim
`languages` taslağın parçasıdır: sürümle birlikte saklanır, eski sürüme dönünce o da döner, değişmesi onay talebini düşürür.

| Uç | Değişiklik |
|---|---|
| `POST /campaigns`, `PUT /campaigns/{id}` | İstekte isteğe bağlı `languages` |
| `GET /campaigns/{id}` ve kampanyanın tamamını döndüren diğer uçlar | Cevapta `languages`, ana dil önce |
| `GET /campaigns/{id}/revisions/{version}` | Cevapta `languages` |
| `GET /campaigns/{id}/history` | `changes` içinde `languages: true/false` |

- **Gönderilmezse:** `PUT` kampanyanın dillerini korur. `POST` ana dili ve izinli dillerin hepsini seçer. Bugünkü arayüz bu sayede değişmeden çalışır.
- Liste ana dili içermeli, tekrar içermemeli ve izinli dillerden oluşmalıdır.
- `texts` içinde seçilmemiş dilde metin olamaz. Bir dili kaldıran arayüz o dilin metinlerini de göndermez; eski metin geçmişte kalır.
- **Ayardan çıkarılan dil:** Kullanan kampanyada kalır ve onaylanabilir, başka kampanyaya eklenemez. O dili içeren eski bir sürüme dönmek, kampanyanın bugünkü hali onu içermiyorsa reddedilir.
- Bu özellikten önceki kampanyaların dilleri ana dil, `tr` ve `en` olur; davranışları değişmez.

## Kitle
`POST /segments/compose` cevabına öneri eklenir:

```json
"languages": ["tr", "de"]
```

Öneri, ana dil ile kitlede izinli kanalı olan en az bir kişinin konuştuğu izinli dillerdir. Kaydedilmez, arayüz seçimi bununla başlatır.

`POST /segments/audience` ve `POST /segments/edit` isteğe bağlı `languages` alır. Gönderilmezse izinli dillerin hepsi seçilmiş sayılır. Cevaptaki her dil satırına bir alan eklenir:

```json
"languages": [
  { "language": "tr", "text_language": "tr", "available": true, "total": 800, "sms": 500, "email": 700 },
  { "language": "de", "text_language": "tr", "available": true, "total": 40, "sms": 20, "email": 35 },
  { "language": "", "text_language": "tr", "available": false, "total": 3, "sms": 1, "email": 2 }
]
```

- `text_language`: bu kişilerin hangi dilde mesaj alacağı, seçime göre.
- `available`: bu dil izinli mi, yani seçilebilir mi. Yukarıda Almanca izinli ama seçilmemiş.
- Kural değişince kitleye yeni bir dil girebilir. Seçim kendiliğinden değişmez; arayüz `available: true` ve `language != text_language` olan satırı gösterip sormalıdır.

## Metin yazdırmak ve denetlemek
`POST /content/compose` ve `POST /content/check` isteğe bağlı `languages` alır. Önizlemedeki müşteriler buna göre seçilir; ana dilin önizlemesi, seçilmeyen dilleri konuşanları da kapsar. `language` bu listede olmalıdır.

**Kimsenin almayacağı metin yazdırılmaz:** Kitlede izni olan hiç kimse bu metni almayacaksa `POST /content/compose` Claude'a sormadan `no_readers` döner. Arayüz yalnızca `sms + email > 0` olan satırların `text_language` değerleri için istek göndermelidir; kural değiştikten sonra "baştan yaz" da buna dahildir. Var olan metni denetlemek (`/content/check`) serbesttir.

Her dil ve her A/B metni ayrı bir Claude çağrısıdır: 3 dil ve A/B, 6 çağrı demektir. Arayüz seçimde bu sayıyı göstermelidir.

## Onay
Kural aynıdır, yalnızca "gereken dil" artık kampanyanın seçtiği dildir. Seçilmiş ama metni olmayan dil `missing_texts` verir ve `fallbacks_accepted` ister. Seçilmemiş dil ayrıca onay istemez, onay ekranı kaç kişinin ana dilde mesaj alacağını gösterir.

**A/B testinde B metni** yalnızca birinin gerçekten mesaj alacağı dillerde gerekir. Kural değişip bir dilin okuru kalmadıysa o dildeki A metni B'siz de onayı ve onay talebini engellemez. Arayüz aynı hesabı şöyle yapar:
1. Kitlenin `sms + email > 0` olan her satırı için: `language` dilinde A metni varsa o dil, yoksa ana dil.
2. Çıkan dillerden B metni olmayanlar eksiktir (`missing_variant`, `details`: diller).

Ana dili konuşan kimse kalmasa da, metni olmayan bir dili konuşanlar veya dili bilinmeyenler ana dildeki metni alıyorsa ana dilde B gerekir. Onay sırasında kitleye böyle bir dilden biri girerse onay aynı hatayla geri alınır.

## Hatalar

| Durum | `code` | Ne zaman |
|---|---|---|
| 422 | `invalid_language` | Kod iki harf değil, izinli değil veya `languages` içinde yok; ana dil eksik; dil iki kez yazılmış |
| 422 | `no_readers` | Bu metni alacak, izni olan kimse yok |
| 422 | `invalid_content` | `texts` içinde seçilmemiş dilde metin var; dönülen sürümdeki dil artık izinli değil |
