# Giriş, yetki ve onaya gönderme: API sözleşmesi

Adresler API'ye göredir; tarayıcıda önlerine `/api` gelir. Gerekçeler: [DECISIONS.md](../../DECISIONS.md) #48, #50.

## Kim ne yapabilir

| | Girişsiz | Pazarlamacı (`marketer`) | Onaylayıcı (`approver`) |
|---|---|---|---|
| `POST /session`, `DELETE /session`, `/health/*` | ✓ | ✓ | ✓ |
| Brief, metin, kampanya yazma, düzenleme, izleme | 401 | ✓ | ✓ |
| `POST /campaigns/{id}/request-approval` | 401 | ✓ | ✓ |
| `POST /campaigns/{id}/stop` | 401 | ✓ | ✓ |
| `POST /campaigns/{id}/approve` | 401 | **403** | ✓ Kendi kampanyası veya onaya gönderilmiş olan |

`GET /info` de artık giriş ister.

## Giriş yapmak
`POST /session`

```json
{ "username": "demo-onay", "password": "demo-onay" }
```

`200`, çerezi de yazar:

```json
{
  "user": { "username": "demo-onay", "name": "Demo Onaylayıcı", "role": "approver", "can_approve": true },
  "expires_at": "2027-01-03T10:00:00Z"
}
```

- Kullanıcı adında büyük-küçük harf ve baştaki, sondaki boşluk önemsizdir. Paroladaki önemlidir. İkisi de en fazla 200 bayt.
- Onay düğmesi için `role` yerine `can_approve` kullanılmalı; rol kuralı yalnızca backend'de yaşar.
- Zaten giriş yapılmışken çağrılırsa eski oturum kapanır, yenisi açılır.

## Kim giriş yapmış?
`GET /session` girişin cevabının aynısını döner, yoksa `401 not_signed_in`. Sayfa açılırken çağrılır.

## Çıkış
`DELETE /session` her zaman `204` döner ve çerezi siler. Oturum yokken de çağrılabilir.

## Hatalar
Biçim her uçta aynı: `{ "code", "message", "details"? }`.

| Durum | `code` | Ne zaman | Arayüz ne yapmalı |
|---|---|---|---|
| 401 | `not_signed_in` | Herhangi bir uçta; oturum yok, bitmiş veya kullanıcı kapatılmış | Giriş ekranını göster, yazılanları kaybetme |
| 401 | `wrong_credentials` | Yalnızca `POST /session`. Hangisinin yanlış olduğunu söylemez | Formda hata göster |
| 429 | `too_many_attempts` | Aynı kullanıcı adıyla 5 dakikada 5'ten fazla deneme. Doğru parola da beklemeyi bitirmez | `details.retry_in_seconds` kadar say (`Retry-After` ile aynı) |
| 503 | `sign_in_busy` | Aynı anda çok fazla giriş | "Biraz sonra yeniden deneyin" |
| 403 | `not_allowed` | Pazarlamacı onaylamaya çalıştı | Düğme zaten kapalı olmalı; yine gelirse mesaj göster |
| 403 | `cross_origin` | İstek başka bir siteden geldi | Normal kullanımda görülmez; görülürse aşağıdaki `Host` satırı eksiktir |
| 400 | `invalid_request` | Alan eksik veya çok uzun | |

## Kampanyadaki kişiler
Kampanya döndüren bütün uçlarda üç yeni alan var. `GET /campaigns` listesindeki her satırda yalnızca `created_by` bulunur:

```json
"created_by":  { "username": "demo-pazarlama", "name": "Demo Pazarlamacı" },
"approved_by": { "username": "demo-onay", "name": "Demo Onaylayıcı" },
"stopped_by":  null
```

`null`: henüz olmadı veya kullanıcılar eklenmeden önce oldu. Onay veya durdurma tekrarlanırsa ilk kişi kalır.

## Onaya göndermek
`POST /campaigns/{id}/request-approval`

```json
{ "version": 3 }
```

`200`, kampanyanın tamamını döner. Kampanya döndüren bütün uçlarda **ve listede** iki yeni alan var:

```json
"approval_requested_at": "2027-01-02T10:00:00Z",
"approval_requested_by": { "username": "demo-pazarlama", "name": "Demo Pazarlamacı" }
```

İkisi birlikte dolar, birlikte `null` olur.

- **Ne zaman düşer:** Kural, metin veya A/B yaklaşımı değişince (`PUT /campaigns/{id}`) ikisi de `null` olur ve yeniden göndermek gerekir. Hiçbir şeyi değiştirmeyen `PUT` talebi düşürmez, `version`'ı da artırmaz.
- **Görülmeyen talep düşmez:** `PUT /campaigns/{id}`, kişinin ekranda gördüğü talebin zamanını `approval_requested_at` ile taşır; değer kampanyadan olduğu gibi kopyalanır. Kampanyadaki talep bununla aynı değilse hiçbir şey kaydedilmez ve `409 approval_request_changed` döner. Alan gönderilmezse veya `null` ise "talep görmedim" demektir, yani talep varken kayıt reddedilir. Arayüz kampanyayı yeniden okuyup kişiye sormalıdır.
- **Tekrar göndermek** bir şey değiştirmez; ilk kişi ve zaman kalır.
- **Onaydan sonra** alanlar yerinde kalır, kimin istediği görünür.
- **Kim onaylar:** Onaylayıcı, başkasının kampanyasını ancak onaya gönderilmişse onaylar. Kendi oluşturduğunu doğrudan onaylar. Başkasının kampanyasını düzenlerse talep düşer; kendisi yeniden gönderip onaylayabilir.
- **Onaya göndermek** kampanyanın kendisini denetler: metinler geçerli, güncel ve A/B'de tam olmalı. Kabul isteyen kararlar (eksik koşullar, herkese gönderim, VEYA grupları, eksik diller) ve gönderim zamanı onaylayıcınındır, bu istekte sorulmaz.

| Durum | `code` | Ne zaman |
|---|---|---|
| 409 | `version_conflict` | Kampanya okunduktan sonra değişmiş |
| 409 | `already_approved` | Zaten onaylanmış |
| 422 | `brief_refused`, `unclear_segment`, `missing_variant`, `outdated_texts`, `invalid_content` | Onaydaki hataların aynısı, `details` da aynı |
| 409 | `approval_not_requested` | **Yeni, yalnızca `/approve`:** başkasının kampanyası onaya gönderilmemiş |

**Liste:** Onay bekleyen kampanya: `approval_requested_at !== null && approved_at === null && declined === ''`. `GET /campaigns` en yeni 50 kampanyaya ek olarak, en uzun süredir bekleyen 50 talebi de döner. Eski talepler kaybolmaz, dizi 100 satıra çıkabilir. Sıra değişmedi, en yeni kampanya önce.

## Oturum
- **Çerez:** `campaign_session`; `HttpOnly`, `SameSite=Strict`, `Path=/`. JavaScript okuyamaz, okumasına da gerek yok: aynı adresteki `fetch` ve `EventSource` onu kendiliğinden gönderir. `credentials` veya `Authorization` gerekmez, `localStorage`'a bir şey yazılmaz.
- **Süre:** 1 saat kullanılmazsa, her durumda 12 saat sonra biter. Kişinin yaptığı istekler süreyi uzatır. Açık duran sayfanın kendiliğinden tekrarladıkları uzatmaz: `GET /campaigns` (liste), `/campaigns/search` (arama), `/campaigns/{id}/progress` (canlı panel) ve `GET /session`. Arayüzün bunun için bir şey göndermesi gerekmez. Zamanlayıcıyla tekrarlanan başka bir istek eklenirse backend'de de bu gruba alınmalıdır. Uzatma dakikada en fazla bir kez yazılır, yani `expires_at` bir dakikaya kadar erken görünebilir.
- **Canlı panel** (`/campaigns/{id}/progress`) oturum bitince en geç 30 saniye içinde kapanır. `EventSource` yeniden bağlanır, `401` alınca vazgeçer ve hata kodunu göstermez. Bu yüzden `onerror` içinde `readyState === EventSource.CLOSED` ise `GET /session` sorulmalı.

## `web/` tarafında gerekenler
1. **`nginx.conf`, `/api/` bölümü:** `proxy_set_header Host $http_host;`. CSRF kontrolü, `Sec-Fetch-Site` göndermeyen tarayıcılarda `Origin` ile `Host`'u karşılaştırır; nginx bu satır olmadan `Host: api` gönderir ve o istekler `403 cross_origin` alır. Vite'ın proxy'si `Host`'u zaten korur.
2. **`nginx.conf`, bütün sayfalar:** `add_header Content-Security-Policy "frame-ancestors 'none'" always;`. Başka bir site sayfayı görünmez bir çerçeveye koyup onaya tıklatamasın.
3. Giriş ekranı, üst çubukta ad ve çıkış, `can_approve` yanlışken kapalı onay düğmesi ve nedeni.
4. Liste yenilenirken gelen `401 not_signed_in` de giriş ekranını açmalı; bir saat dokunulmayan liste sayfasında bu olağandır.
5. Her istekte `401 not_signed_in` tek bir yerde yakalanmalı (`api/http.ts`). Onay yanıtında gelirse kampanya kaydedilmiştir; girişten sonra aynı adrese dönmek yeter.
6. "Onaya gönder" düğmesi. Bekleyen kampanyada kimin, ne zaman gönderdiği ve "değiştirirseniz talep düşer" uyarısı. Kayıt kendiliğinden yapıldığı için uyarı ilk tuştan önce görünmeli.
7. `/approve` ve `/request-approval`'dan önce bekleyen kayıt tamamlanmalı ve son `version` gönderilmeli.
8. Listede taslaklardan ayrı bir "Onay bekleyenler" grubu. Liste bugün yalnızca gönderim sürerken yenileniyor; onaylayıcı yeni talepleri görsün diye bu grup için de seyrek bir yenileme gerekir. Oturumu uzatmaz.

## Denemek

```sh
curl -c session.txt http://localhost:18081/session -d '{"username":"demo-onay","password":"demo-onay"}'
curl -b session.txt http://localhost:18081/campaigns
```

Demo hesapları: `demo-pazarlama` ve `demo-onay`, parolaları adlarıyla aynı.
