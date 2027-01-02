# "Veya"nın okunuşu ve A/B benzerlik uyarısı: sözleşme

Adresler API'ye göredir; tarayıcıda önlerine `/api` gelir. Hata biçimi ve oturum kuralları: [auth.md](auth.md).

## `POST /segments/readings`
İstek `{ "rule": ... }`. Cevap, kuralın kaç türlü anlaşılabileceği:

```json
{
  "readings": [
    { "rule": { "conditions": ["İzmir"], "any_of": ["sipariş", "üyelik"] }, "total": 110, "groups": [110, 10] },
    { "rule": { "conditions": [], "any_of": ["İzmir ve sipariş", "üyelik"] }, "total": 111, "groups": [110, 11] },
    { "rule": { "conditions": [], "any_of": ["İzmir", "sipariş", "üyelik"] }, "total": 1111, "groups": [1110, 110, 11] }
  ]
}
```

Koşullar burada kısaltılmıştır; gerçek cevapta bildiğiniz kural biçimindedir.

| Kural | Kaç okuma |
|---|---|
| "Veya" yok | 0 |
| "Veya" var, ortak koşul yok | 1: kuralın kendisi |
| Ortak koşul ve tek grup | 2 |
| Ortak koşul ve en az iki grup | **3** (önceden 2) |

- **İlk sıradaki** her zaman kuralın bugünkü halidir. Aradaki yeni okuma, ortak koşulu yalnızca ilk gruba bağlar: "(İzmir ve sipariş) veya üyelik".
- **Her okuma bir öncekinin seçtiği herkesi de seçer.** Bir okumada dışarıda kalanlar: `son okumanın total değeri - bu okumanın total değeri`. Ek istek gerekmez.
- `groups`, o okumanın `rule.any_of` listesiyle aynı sıradadır.

### Arayüzde
- Sorunun yanında brief'in tamamı aynen gösterilir. Backend hangi cümlenin "veya"yı içerdiğini bilmez, bu yüzden bir yer işaretlemez.
- Her okumada kişi sayısı ve varsa fark yazar: "4 kişi · en geniş okumaya göre 24 kişi dışarıda kalır".
- Hiçbiri seçili gelmez ve hiçbiri önerilmez.
- Sayısı aynı olan okumalar da gösterilir: bugün aynı kişileri seçseler de onay gününe kadar ayrışabilirler.

## `similar_to_a`: B'nin konusu A'ya çok benziyor
`POST /content/compose` taslağının ve `POST /content/check` cevabının `warnings` listesinde gelir:

```json
{ "path": "email_subject", "code": "similar_to_a", "value": "60", "message": "shares 60% of its words with text a" }
```

- **Ne zaman:** İki konudaki farklı kelimelerin yarısından fazlası ortaksa. `value` ortak kelimelerin yüzdesidir. Büyük/küçük harf ve sayılar sayılmaz.
- **Engellemez:** Kaydetmeyi, onaya göndermeyi ve onayı etkilemez. Kendiliğinden yeni bir Claude çağrısı yapılmaz; pazarlamacı konuyu düzenler, B'yi yeniden yazdırır veya olduğu gibi bırakır.
- **Denetimde `alternative` gerekir:** B için `/content/check` isteğine de `alternative: { "angle", "original" }` eklenmelidir, yazdırırken gönderilenle aynı biçimde. Gönderilmezse uyarı hesaplanmaz ve B elle düzenlenince kaybolur.
- **A'nın konusu değişirse** B yeniden denetlenmelidir, yoksa uyarı eski A'ya göre kalır.
- Doğal dille düzenlemede öneri içindeki `checks` aynı uyarıyı taşır.

Önerilen metin: "Konu A'nınkine çok benziyor (kelimelerin %60'ı ortak). Test iki metnin farkını ölçemeyebilir."
