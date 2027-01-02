# Kararlar

Her kayıt: ne seçildi, neden, neyden vazgeçildi, ne olursa yeniden bakılır.

## 1. Kuyruk: Kafka yerine Postgres

**Karar:** Gönderim kuyruğu bir Postgres tablosudur. Worker'lar işleri `FOR UPDATE SKIP LOCKED` ile alır.

**Neden:**
- Kampanya onayı ile mesajların kuyruğa yazılması tek transaction'da olur. Kafka'da aynı güvence için outbox gerekir.
- Gecikmeli retry bir zaman kolonudur. Kafka'da retry topic'leri gerekir.
- Tekrar engelleme, güncel izin ve ortak hız limiti zaten paylaşılan bir veritabanı ister.
- Üst sınır iki kanalda toplam 200 msg/s; bu hacim Kafka gerektirmez.

**Bedeli:** Kuyruk yükü ana veritabanına biner ve mesaj akışı baştan oynatılamaz.

**Yeniden bakılır:** Hacim Postgres'i zorlarsa, aynı olayları birden çok sistem tüketecekse veya replay gerekirse.

## 2. Migration: ayrı, tek seferlik servis

**Karar:** Şemayı `migrate` servisi günceller ve çıkar. `api` ve worker'lar o başarıyla bitince başlar.

**Neden:** Birden çok kopya aynı anda migration çalıştırmaya kalkmaz, hata tek yerde görünür ve `api` şema değiştirmez.

**Bedeli:** Compose'da bir servis daha olur.

## 3. Go kütüphaneleri

- **HTTP:** `net/http`. Yol parametrelerini ve SSE'yi destekliyor; `chi` ve `gin` az sayıda endpoint için gerekli değil.
- **Postgres:** `pgx`. Kuyruk ve hız limiti sorguları açıkça görünür; GORM bunları gizler, `sqlc` dinamik segment sorgusuna uymaz.
- **Migration:** `goose`. Up ve down tek dosyada durur, dosyalar binary'ye gömülür.
- **Log ve test:** standart kütüphane (`slog`, `testing`).

## 4. ID'ler: her yerde UUIDv7

**Karar:** Bütün birincil anahtarlar `uuid` tipindedir ve varsayılan değerleri Postgres 18'in `uuidv7()` fonksiyonundan gelir.

**Neden:** Tek kural vardır, ID'ler sistemler arasında çakışmaz ve URL'de kayıt sayısını ele vermez. UUIDv7 zaman sıralı olduğu için index'e UUIDv4 gibi dağınık yazılmaz.

**Bedeli:** `bigint`'e göre ID başına 8 byte fazla yer; foreign key ve index'lerde tekrarlanır. ID, oluşturulma zamanını içerir ve erişim kontrolünün yerini tutmaz.

## 5. Kanal izinleri: ayrı tablo

**Karar:** `channel_consents` her kişi ve kanal için bir satır tutar. Satır yoksa izin yok sayılır.

**Neden:** İznin ne zaman değiştiği görünür ve kanal sayısı arttıkça `customers` büyümez.

**Bedeli:** İzin kontrolü bir join ister. Yeni kanal, tablodaki `CHECK` kuralına eklenmelidir.

## 6. Alışveriş geçmişi: normalize tablolar

**Karar:** `products`, `carts`, `cart_items`, `orders` ve `order_items` tabloları kullanılır.

**Neden:** Tek olay tablosuna göre veri bütünlüğü daha güçlüdür; kategori, adet ve harcama tutarıyla da segment kurulabilir. Özet kolonlar yalnızca önceden düşünülmüş soruları yanıtlar.

**Bedeli:** Segment sorguları daha çok join içerir ve seed daha karmaşıktır.

## 7. Segment kuralı: ortak koşullar ve "veya" grupları

**Karar:** Kuralın iki parçası var. Müşteri `conditions` içindeki bütün koşullara uyar; `any_of` varsa ayrıca içindeki gruplardan en az birinin bütün koşullarına da uyar. Bir koşulun içindeki liste yine VEYA anlamına gelir ("İstanbul veya Ankara"). İkisi de boşsa kural tüm müşterilerdir; `conditions` alanının hiç gelmemesi ise hatadır.

**Neden:** İlk sürüm düz listeydi ve "Ankara'da yaşayan veya sepeti dolu olan" yazılamıyordu. Üç yapıyı aynı brief'lerle ölçtük ([ölçüm](docs/claude-api/rule-shapes.md)): "veya" brief'lerinde düz liste 0/42, gruplar son prompt ile 75/78 doğru.

**Alternatifler:**
- **İç içe ağaç:** ölçümde gruplardan belirgin biçimde iyi çıkmadı, ekranda göstermesi ve düzenlemesi daha zor.
- **Düz listede kalmak:** "veya"da sessiz yanlışı yoktu, ama bu brief'lerin hepsini pazarlamacıya bırakıyordu.

**Bedeli:**
- Ölçümden önce koyduğumuz eşik harfiyen geçilmedi: 3 sessiz yanlış var, hepsi iki türlü okunabilen tek bir brief'te. Bu yüzden pazarlamacı "veya"nın nasıl okunduğunu onaydan önce seçer (#36).
- İki ayrı "veya" çarpılarak açılır ("A veya B" ve "C veya D" dört grup olur). Kuralın tamamında en fazla 20 koşul olabilir.

**Eski kampanyalar:** Grupsuz kuralın JSON'u değişmedi, migration gerekmedi. Uygulama önceki sürüme döndürülürse gruplu bir kampanyayı okuyamaz ve hata verir; grupları görmezden gelip yanlış kitleye göndermez.

## 8. LLM: resmi SDK ve varsayılan olarak Haiku

**Karar:** Claude'a resmi `anthropic-sdk-go` ile bağlanırız. Varsayılan model `claude-haiku-5-5` olur ve env ile değiştirilebilir.

**Neden:** SDK; geçici hatalarda retry, streaming ve hata tiplerini hazır sunar, bağımlılığı tek pakette kalır. Haiku en ucuz ve hızlı seçenektir. LLM'e verilen iş dar, çıktısı da backend'de doğrulandığı için başlangıçta yeterli olmasını bekliyoruz.

**Bedeli:** SDK çok sayıda dolaylı bağımlılık getirir. Haiku bileşik cümlelerde daha büyük modellerden zayıf kalabilir.

**Yeniden bakılır:** Eval sonuçları yetersiz kalırsa `claude-sonnet-5-6` veya `claude-opus-5-6`'ya geçeriz.

## 9. LLM çıktısına güven

**Karar:** Mock dahil her modelin cevabı aynı doğrulamadan geçer. Geçmezse model hatayı görerek bir kez daha dener, yine olmazsa istek hata verir.

**Injection'a karşı:** Brief, sistem prompt'una değil JSON olarak ayrı bir alana konur. Modele tool ve müşteri verisi verilmez. Çıktı yalnızca bilinen koşul tiplerini ve veritabanındaki değerleri içerebilir. Kitleyi gönderimden önce insan onaylar.

**Bedeli:** Kötü niyetli bir brief yine de yanlış ama geçerli bir kitle ürettirebilir; bunu yakalayan son adım insan onayıdır.

**Yeniden bakıldı:** Kötü niyetli brief'ler ölçüldü ve iki önlem eklendi (#32).

## 10. Mesaj uzunluğu

**Karar:** SMS 160, email konusu 80 karakterle sınırlıdır. Sınır, değişkenler kitledeki en uzun değerlerle doldurulduktan sonra kontrol edilir; hesabın nasıl hızlandığı #46'da. Türkçe harfler sadeleştirilmez; SMS'in kaç parçaya bölüneceği kullanıcıya gösterilir.

**Neden:** "Can" için sığan metin "Muhammed Abdurrahman" için taşabilir. Bunu gönderim sırasında değil onaydan önce görmek gerekir. `ş`, `ğ`, `ı` gibi harfler SMS başına 160 yerine 70 karakter sığdırır, yani 160 karakterlik bir metin 3 parça ücretlendirilebilir.

**Model sınırı aşarsa:** Sınırlar prompt'ta yazar, ama model karakter sayamadığı için bu garanti değildir; API de şemadaki `maxLength` değerini uygulamaz. Uzunluk akış sırasında canlı sayılır. Aşan metin kesilmez ve yeniden yazdırılmaz: hatasıyla gösterilir, kullanıcı düzeltmeden onaylayamaz. Kesmek; kodu, linki veya son tarihi sessizce kaybettirebilirdi.

**Bedeli:** En uzun değerler farklı kişilerden gelebilir; bu yüzden sınır gerçekte kimsede aşılmayacak bir metni de reddedebilir. Model aşarsa düzeltmek kullanıcıya kalır.

**Önizleme:** Metin, hedef kitleden 3 gerçek müşterinin değerleriyle gösterilir; ilki adı ve şehri en uzun olandır. Değişkenleri backend doldurur, gönderimdeki fonksiyonun aynısıyla. Tarayıcıda doldurmak her tuşta anında yenilenirdi, ama kural iki yerde yaşar ve önizleme giden mesajdan sapabilirdi. Ekrana yalnızca ad, soyad ve şehir gelir; Claude'a hiçbiri gitmez.

## 11. Mesaj dili: şimdilik brief'in dili

> Yerini #30 aldı.

**Karar:** Mesajlar brief'in dilinde, brief başka bir dil isterse o dilde yazılır. Kampanyanın tek dili olur.

**Neden:** Ek veri gerekmez, tek içerik onaylanır.

**Yeniden bakılacak:** Alıcının kendi diline göre içerik bonus bölümünde ele alınacak. Müşteriye dil alanı eklemeyi ve her dil için ayrı içerik onaylatmayı gerektirir.

## 12. İçeriğin akması

**Karar:** Model tek bir JSON yazar (SMS, konu, gövde). Backend yarım JSON'dan alanları okuyup server-sent events ile gönderir: `progress` olayları, sonunda doğrulanmış `draft` veya `error`. İstek `POST`'tur, çünkü brief ve kural URL'ye sığmayabilir.

**Neden:** Veri tek yönde akar. Tek çağrıda SMS ve email birbiriyle tutarlı olur. Akan metin yalnızca önizlemedir; doğrulanan ve kaydedilecek olan `draft`'tır.

**Alternatifler:**
- WebSocket iki yönlüdür, ama üretim sürerken tarayıcının gönderecek bir şeyi yok. Ek kütüphane, kendi mesaj biçimimiz ve bağlantı canlılık kontrolü gerektirirdi.
- Polling'de metin blok blok gelir ve yarım metni veritabanında tutmak gerekir. Karşılığında kopan bağlantı kaldığı yerden devam ederdi. Canlı gönderim paneli için ayrıca değerlendirilecek.

**Bedeli:** Tarayıcının hazır `EventSource`'u yalnızca `GET` yapar; arayüz akışı `fetch` ile okur ve bağlantı koparsa kaldığı yerden devam edemez, baştan üretir.

**Uydurma indirim:** Metinde brief'te geçmeyen bir yüzde varsa uyarı gösterilir, onay engellenmez. Yazıyla verilen oranı ("yüzde otuz") tanımadığı için yanlış uyarı verebilir. Uydurma link için de aynı uyarı vardır (#37); uydurma kod veya tarih kontrol edilmez.

## 13. Arayüzü nginx sunar

**Karar:** Derlenmiş arayüz dosyalarını ayrı bir nginx container'ı sunar ve `/api` isteklerini API'ye iletir.

**Neden:** Dosyaları birinin sunması gerekir; Vite'ın sunucusu yalnızca geliştirme içindir. Arayüz ve API ayrı derlenir, API yalnızca API olarak kalır. Tarayıcı tek adresle konuştuğu için CORS ayarı gerekmez.

**Alternatif:** Dosyaları Go API'ye gömmek bir container eksiltirdi, ama API imajını derlemek Node isterdi.

**Bedeli:** Bir container ve ayar dosyası daha. Canlı akış fazladan bir katmandan geçer; nginx'in olayları biriktirmemesi için API `X-Accel-Buffering: no` gönderir. API container'ı yenilenince adresi değişir; nginx adresi 5 saniyede bir Docker'ın DNS'inden yeniler, yoksa kendisi de yeniden başlatılmalıydı.

## 14. Alıcı listesi: onayda dondurulur, gönderimden önce daraltılır

**Karar:** Alıcılar onay anında tabloya yazılır. Worker, gönderimden hemen önce iznin yanında kişinin kurala hâlâ uyduğunu da kontrol eder; uymuyorsa mesaj gitmez ve nedeni kaydedilir. Sonradan kurala uyanlar eklenmez.

**Neden:** Yalnızca dondurmak, onaydan sonra alışveriş yapan kişiye "sepetini tamamla" mesajı gönderirdi. Yalnızca gönderimde hesaplamak ise onaylanandan farklı kişilere gönderir ve yarıda kalan işe devam etmeyi zorlaştırırdı.

**Dönemler:** "Son 30 gün" onay anından geriye sayılır, onaydan sonraki hareketler de görülür. Böylece kuyruk uzadığında kimse yalnızca zaman geçti diye listeden düşmez.

**Bedeli:** Gönderimden önce ek sorgu çalışır. Kontrol ile gönderim arasındaki kısa anda alışveriş yapan kişiye mesaj yine gidebilir.

## 15. Onay: sunucuda taslak ve sürüm numarası

**Karar:** Kampanya sunucuda taslak olarak durur, her düzenleme sürümünü artırır. Onay isteği hangi sürümü onayladığını söyler. Onay ile alıcı listesinin yazılması tek transaction'dır.

**Çift onay:** Taslak, veritabanında tek koşullu `UPDATE` ile onaylanır. Aynı anda gelen ikinci istek satır kilidinde bekler, taslak kalmadığını görür ve yeni mesaj üretmeden aynı kampanyayı döner. Son güvence, `messages` tablosundaki kampanya + kişi + kanal tekilliğidir.

**Eski metin:** Kampanya bu arada değiştiyse onay `409` ile reddedilir; kimse görmediği metni onaylamaz. Onaylanmış kampanya düzenlenemez.

**Eski brief:** Mesajlar yazıldıktan sonra brief değişirse onay kapanır. Kullanıcı hedef kitleyi yeniden bulur ya da önceki brief'e döner.

**Alternatif:** ID'yi tarayıcının üretip kampanyayı yalnızca onayda kaydetmek de çift tıklamayı çözerdi ve daha az kod isterdi. Ama taslak sayfa yenilenince kaybolur, iki sekmede hazırlanan aynı kampanya iki kez gidebilirdi.

**Bedeli:** Sürüm çakışmasını arayüzün anlatması gerekir. Onaylanmayan taslaklar veritabanında birikir. Onaylayan kişi #48 ile kaydedilmeye başladı.

**Çok büyük kampanya:** Onay yalnızca alıcı listesini yazar, mesajları worker'lar hazırlar (#39).

## 16. Belirsiz gönderim: tekrar anahtarı, yoksa göndermemek

**Sorun:** Provider mesajı kabul etti, ama cevabı bize ulaşmadı ya da worker o anda çöktü. Mesajın gidip gitmediğini bilemeyiz.

**Karar:** Her mesaj kendi ID'siyle (`Idempotency-Key`) gönderilir.
- Provider anahtarı destekliyorsa tekrar deneriz; aynı anahtarı ikinci kez teslim etmez.
- Desteklemiyorsa belirsiz mesajı tekrar göndermeyiz ve "belirsiz" olarak kaydederiz.

Hangisinin geçerli olduğunu `PROVIDER_IDEMPOTENT` ayarı söyler; mock provider iki şekilde de çalışır.

**Neden:** Aynı mesajın iki kez gitmemesi, arada bir mesajın kaybolmasından daha önemli. Provider'ın açıkça "işlemedim" dediği hatalar (429, 503) belirsiz değildir ve iki durumda da tekrar denenir.

**Bedeli:** Anahtar desteklemeyen provider'da bazı mesajlar hiç gitmeyebilir. Mock provider anahtarları bellekte tutar; yeniden başlarsa unutur.

## 17. Ortak hız limiti: Redis

**Karar:** Her kanal için "sıradaki boş an" Redis'te durur. Worker'lar göndermeden önce oradan yer ayırır; sıra gelince mesajı alır ve izni o anda kontrol eder. İşlem tek bir Lua script'i olduğu için iki worker aynı yeri alamaz.

**Neden Redis:** Postgres'te tek satırla da olurdu ve yeni servis gerektirmezdi. Redis'i ileride cache için de kullanmak istiyoruz. Mesajlar Postgres'te kalır; Redis verisi silinse bile mesaj kaybolmaz.

**Redis kapalıysa** gönderim durur. Limitsiz göndermektense beklemek doğru.

**Pay:** 100 yerine saniyede 95 mesaj göndeririz. Tam 100'de ağdaki küçük gecikmeler istekleri sıkıştırıyordu: denemede provider 89 isteği limit üstü saydı, 95'te 0. Daha büyük gecikmelere karşı bu pay yetmez; onun için #42'ye bakın.

**Worker eklemek toplam hızı artırmaz:** Tavan bütün worker'lar için ortaktır ve provider'ın limitinden gelir. Fazladan worker yalnızca biri çöktüğünde veya provider yavaşladığında işe yarar.

**Boştaki worker** yer ayırmaz, yalnızca kuyruğa bakar. Eskiden her yarım saniyede 10 yer ayırıyordu ve bu, çalışan worker'ların hızını düşürürdü.

**Kütüphane:** go-redis; resmi ve en yaygın istemci. rueidis yüksek hacimde daha hızlı ama yazımı alışılmadık. redigo sade ama tip desteği az.

## 18. Tekrar deneme ve circuit breaker

**Mesaj bazında:** Bekleme her denemede ikiye katlanır (1, 2, 4... en fazla 60 sn, ±%20 rastgele). `Retry-After` daha uzunsa o geçerlidir.

| Cevap | Anlamı | Ne yapılır |
|---|---|---|
| 2xx | gönderildi | biter |
| `429` | işlenmedi, hız sorunu | tekrar denenir, hak düşmez, en fazla 1 saat |
| `503`, bağlantı kurulamadı | işlenmedi | tekrar denenir, 5 hak |
| `401`, `403` | provider bizi reddediyor (anahtar bozuk) | kanal durur, hak düşmez, en fazla 24 saat |
| Diğer 4xx | kalıcı ret | başarısız |
| Diğer 5xx, zaman aşımı, kopan bağlantı | belirsiz | #16'daki kural |

**Kanal bazında:** Art arda 10 sorunlu cevapta kanal bütün worker'larda durur (2, 4... en fazla 60 sn). Süre dolunca tek mesajla yoklanır. Bu olmasa, provider çöktüğünde sağlam mesajlar 5 hakkını boşa harcardı.

Yoklama izni provider'a ulaşmadan biterse (hazır mesaj yok, metin sınırı aştı) geri verilir. Yoksa kanal 10 saniye boşuna beklerdi.

**Sıra:** Bekleme süresi dolan tekrarlar, kendi kampanyalarının yeni mesajlarından önce alınır; kampanyalar arasındaki sıra #38'dedir. Yalnızca zamana göre sıralasaydık, "1 saniye sonra dene" denen mesaj onaydan beri bekleyen bütün kampanyanın arkasına düşerdi: 700 bin mesajlık denemede önünde yaklaşık 345 bin mesaj vardı, yani 95/sn hızla yaklaşık bir saat ([ölçüm](docs/performance/README.md)).

**`401` / `403` neden 24 saatle sınırlı:** Anahtarı düzeltmek için bir geceye yeter. Bazı provider'lar tek bir alıcı için de `403` dönebilir; sınırsız olsaydı o mesaj hiç bitmezdi. Bedeli: böyle bir alıcı kanalı kısa süre durdurabilir.

**Veritabanı takılırsa** worker'ın her kuyruk işlemi 5 saniyede vazgeçer. Kaydedilemeyen sonuç, aşağıdaki çöken worker yoluyla toparlanır.

**Alternatif:** Her `429`'da bütün kanalı durdurmak. Limitten bağımsız, ara sıra gelen `429`'lar yüzünden hız yaklaşık üçte bire düşerdi.

**Go'nun gizli tekrarı:** `net/http`, `Idempotency-Key` başlığı olan isteği bağlantı kopunca kendiliğinden tekrar gönderir. Anahtarı tanımayan provider'da bu çift gönderimdir; kapattık ve testle koruduk.

**Çöken worker:** Alınan mesaj 30 saniyelik süreyle işaretlenir. Süre dolarsa başka bir worker #16'daki kurala göre devralır.

**Kanıt:** [docs/delivery](docs/delivery/README.md)

## 19. Canlı panel: SSE ve Redis'te paylaşılan sayım

**Karar:** Panel `GET /campaigns/{id}/progress` ile SSE üzerinden saniyede bir özet alır; mesaj başına olay gitmez. Sayımı bütün API kopyalarının izleyicileri Redis'teki kısa ömürlü cache üzerinden paylaşır: kampanya başına saniyede yaklaşık bir sorgu.

**Milyonluk kampanya:** Bağlantıyı mesajı alan müşteri değil, paneli izleyen kişi açar; mesaj sayısı bağlantıyı artırmaz. Asıl yük sayım sorgusudur. 1 milyon mesajda yaklaşık 100 ms sürdü.

**Neden sayaç veya ek indeks yok:** Saniyede bir 100 ms'lik sorgu yeterli. İndeks süreyi yarıya indiriyordu ama her durum değişikliğini pahalılaştırırdı. Ayrı sayaçlar da gerçek durumdan sapabilir. Çok daha büyük kampanyada ilk bakılacak yer burası.

**Alternatifler:** Polling daha basit ama aynı sayımı ister. WebSocket çift yönlüdür, panel ise yalnızca dinler; bağlantı maliyeti de aynıdır.

**Eski sayılar:** Bir sayım 0,9 saniye taze sayılır ve 3 saniye saklanır. Daha uzun saklansaydı panele geri dönen biri, yeni sayım sürerken bir anlığına dakikalar öncesini görebilirdi. Saklanan sayı yoksa herkes ilk izleyicinin sayımını bekler (en fazla 2 saniye): aynı anda gelen 200 izleyici 10 saniyede 89 yerine 10 sorgu üretti.

**Redis kapalıysa** panel doğrudan Postgres'ten sayar. Hız limitinin tersine, burada cache olmadan devam etmek zararsızdır.

**Sınırlar:**
- HTTP/1.1'de tarayıcı bir siteye yaklaşık 6 bağlantı açar. Arka plandaki sekmeler bu yüzden bağlantıyı bırakır; canlı ortamda HTTP/2 gerekir.
- Çok sayıda izleyici için nginx'in bağlantı sınırı yükseltilmeli ve API çoğaltılmalı.

**Yeniden bağlanma:** Kopan panel 1,5 ile 4,5 saniye arasında rastgele bekler. Tarayıcının kendi tekrarı hep aynı süreyi beklediği için kapattık; API yeniden başlayınca bütün paneller aynı anda gelmez.

**Kanıt:** [docs/delivery/progress.txt](docs/delivery/progress.txt)

## 20. Metrikler: Prometheus

**Karar:** API ve worker'lar `/metrics` adresinde Prometheus biçiminde ölçüm yayınlar. Ölçüm kodu, ölçtüğü parçayı dışarıdan sarar (`internal/metrics`); gönderim ve LLM kodu metriklerden habersizdir.

| Ne | Metrik (`campaign_` ile başlar) | Nerede |
|---|---|---|
| Kuyrukta bekleyen, en eski gecikme | `queue_messages` (`state="due"` zamanı gelmiş, `"later"` ileri tarihli), `queue_delay_seconds` | API |
| Mesaj sonuçları ve nedenleri | `message_results_total` | worker |
| Provider süresi ve cevapları | `provider_request_duration_seconds` | worker |
| Sırasını kaçıran mesajlar | `turns_missed_total` | worker |
| Circuit breaker'ın kanalı durdurması | `channel_stops_total` | worker |
| Çöken worker'dan kalan mesajlar | `messages_recovered_total` | worker |
| Durdurulan kampanyaların toplu iptal edilen mesajları | `messages_cancelled_total` | worker |
| LLM süresi, ilk metin, token | `llm_*` | API |
| HTTP istekleri | `http_*` | API |

**Kuyruk neden API'de:** Kuyruk ortaktır. Her worker bildirseydi toplamda aynı mesajlar birkaç kez sayılırdı.

**Health:** `/health/live` yalnızca sürecin cevap verdiğini söyler. `/health/ready` onsuz çalışılamayan servislere bakar: API için Postgres, worker için Postgres ve Redis.

**Alternatifler:**
- OpenTelemetry: asıl farkı, tek bir işin servisler arasındaki yolunu gösteren trace'tir. Yalnızca metrik için kullanmak `client_golang` üstüne bir katman eklerdi. Trace ise ayrı bir saklama servisi, trace kimliğinin mesaj satırında taşınması ve örnekleme kararı ister.
- Elle yazmak: bağımlılık getirmez, ama süre dağılımını ve metin biçimini doğru yazmak bize kalır.

**Güvenlik:** nginx `/api/metrics` adresini dışarı kapatır.

**Yeniden bakıldı:** Prometheus ve alarm kuralları #35'te.

## 21. Eval: beklenen kuralla karşılaştırma

**Karar:** Her brief için doğru kural elle yazılır, modelin kuralı bununla birebir karşılaştırılır. Birden fazla makul yorum varsa hepsi kabul listesine girer. Eval uygulamanın kendi kodundan geçer.

**Hatalar ayrılır:** "Yanlış ama uyardı" ile "sessizce yanlış" aynı şey değildir. İkincisinde pazarlamacı yanlış kitleyi fark etmeyebilir.

**Alternatifler:**
- Seçilen müşterileri karşılaştırmak: farklı yazılmış ama eşdeğer kuralları kabul ederdi, ama yanlış bir kural tesadüfen aynı kişileri seçebilir. Sonradan ikinci bir ölçü olarak eklendi, bkz. #57.
- Başka bir modele puanlatmak: esnektir, ama puanın kendisi de yanılabilir ve ek maliyet getirir.

**Bedeli:** Doğru cevaplar elle bakım ister. İçeriğin etkileyiciliği ölçülmez.

## 22. Karşılanamayan kısımlar: neden, etki ve açık onay

**Karar:** Brief'in kurala çevrilemeyen her kısmı için pazarlamacı nedenini, yerine ne yapıldığını ve kitlenin genişlediğini mi daraldığını mı görür. Bunu kabul etmeden onaylayamaz. Backend de kabul bilgisi olmayan onayı reddeder ve kabulü kampanyayla saklar.

**Etkiyi model değil backend söyler:** Model yalnızca ifadeyi, sabit listeden bir nedeni ve yerine geçen koşulu bildirir. Yön, koşulun şeklinden çıkar:

| Durum | Kitle |
|---|---|
| Kısım tamamen çıkarıldı | genişler |
| "Kitap alan" yerine "alışveriş yapan" (en az) | genişler |
| "Kitap almayan" yerine "alışveriş yapmayan" (en fazla) | daralır |
| "Veya" içeren brief'te çıkarılan kısım, iki sınırlı aralık | belirsiz |

**"Veya" neden belirsiz:** "Kadın veya Ankara'da yaşayan"dan "kadın" çıkarsa kitle daralır, "Ankara'daki kadın"dan çıkarsa genişler. Model kısmın hangisine ait olduğunu bildirmez. Bu yüzden brief'te "veya" (Türkçe, İngilizce, Almanca, Fransızca, İspanyolca) geçiyorsa yön söylenmez. Bedeli: "Ankara veya İzmir'deki kadınlar" gibi yönü belli brief'lerde de söylenmez; başka dildeki bir "veya" ise fark edilmez.

**Alternatifler:**
- Koşulu tamamen çıkaran prompt: başka koşul varsa kitleyi daha da genişletir.
- Onayı tamamen engellemek: küçük bir ayrıntı için brief'i baştan yazdırır.
- Yönü modele sordurmak: doğrulanamayan bir iddia olurdu.

**Sınır:** Etki, modelin bildirdiği nedene ve koşula dayanır. Model bunları yanlış bildirirse açıklama da yanlış olur. Kaç kişinin fazladan seçildiği hesaplanamaz, çünkü eksik bilgi veride yoktur.

**Herkese gönderim ayrıca onaylanır:** Kuralda hiç koşul yoksa pazarlamacı "Evet, herkese gönderilsin" demeden onaylayamaz; backend de `422 everyone_not_accepted` döner. "Tüm müşterilere" diyen brief için bu bir tık fazladır. Karşılığında modelin koşulları fark etmeden kaybettiği durum yakalanır: denenen bir prompt, "elektronik, giyim veya kozmetik alanlara" için uyarısız boş kural yazdı ([ölçüm](docs/claude-api/rule-shapes.md)). Modele "herkes mi?" diye sordurmak bunu her seferinde yakalamadı. Kabul ayrıca saklanmaz, çünkü koşulsuz ve onaylı bir kampanya ancak böyle oluşabilir. "En az 0 gündür üye" gibi herkesi seçen ama koşulu olan kurallar yakalanmaz; o koşulu ekranda görmek mümkündür.

## 23. Hedef kitle kuralını elle düzenleme

**Karar:** Pazarlamacı koşulları ekler, siler ve değiştirir, sonra "Uygula" der. Şehir ve kategoriler veritabanından gelir; kuralı yine backend doğrular.

| Konu | Seçim | Neden |
|---|---|---|
| Karşılanamayan kısım uyarısı | Kalır, ama "genişledi / daraldı" açıklaması silinir ve onay yeniden istenir | Açıklama eski koşulu anlatıyordu. Uyarı tamamen kalksaydı, yalnızca şehri değiştiren biri "kitap" uyarısını fark etmeden kaybederdi |
| Yazılmış metinler | Kalır, "önceki hedef kitleye göre yazıldı" uyarısı çıkar | Otomatik yeniden yazmak elle yapılan düzenlemeleri siler ve her değişiklikte Claude çağrısı harcar; API bütçemiz sınırlı |
| Ne zaman geçerli olur | "Uygula" ile | Yarım kalmış bir kural (örneğin silinmiş bir sayı) hiç kaydedilmez. Düzenleme açıkken onay kapalıdır |

**Baştan yazınca** Claude brief'in yanında geçerli kuralı da görür; ikisi çelişirse kural esastır. Böylece sepeti olmayan kişiye "sepetindeki ürünler" yazılmaz ([kanıt](docs/claude-api/README.md)). Kural yalnızca doğrulanmış koşullar içerir, müşteri verisi içermez. Bunu yalnızca düzenlenmiş kuralda yapmak gereksiz bir ayrım olurdu.

**"Veya" grupları:** İlk "Veya grubu ekle" var olan koşulları 1. grup yapar ve boş bir 2. grup açar; yani "bu kitle **veya** şunlar" demektir. Alternatifi var olan koşulları herkes için geçerli bırakmaktı; o zaman ilk eklenen "veya" kitleyi genişletmez, daraltırdı. Bedeli: ortak bir koşul isteyen onu üstteki listeye yeniden ekler, koşul taşıma düğmesi yok. Boş grup uygulanamaz, çünkü herkesi seçerdi. Tek grup kalınca koşulları herkes için geçerli olur.

**Backend neyi garanti eder:** Kayıtlı bir kampanyada kural değişirse eski açıklamaları backend siler; tarayıcının bunu hatırlaması gerekmez.

**Yeniden bakıldı:**
- Eski kitleye göre yazılmış metinler artık kalıcı olarak işaretleniyor (#33).
- **Kişi sayısı düzenlerken canlı görünür, kural yine "Uygula" ile geçer.** Yazma durduktan 500 ms sonra yalnızca sayım istenir; metinler, kayıt ve uyarılar değişmez. Yeni değişiklik eski isteği iptal eder, hatalı kural sayılmaz. Fark sayı ve yüzde olarak yazılır. Kuralı kendiliğinden uygulamak her ara değeri kaydeder ("30" yazarken "3 gün"), metinleri gereksiz yere işaretler ve ayrı bir geri alma isterdi; şimdi "Vazgeç" yeterli.

## 24. Ölçekleme: önce ölçüm

Sayılar 500 bin müşterili geçici bir veritabanından: [docs/performance](docs/performance/README.md).

| Konu | Karar | Neden |
|---|---|---|
| "En az 1" ve "hiç" koşulları | `EXISTS` / `NOT EXISTS` | İlk satırda durur, 4-8 kat hızlı. "En az 3" gibi koşullar saymaya devam eder |
| `products` join'i | Yalnızca kategori seçiliyse | Ürün bilgisine başka durumda gerek yok; tek başına etkisi küçük |
| Metin kontrolü | Şehirler ve en uzun değerler Redis'te 1 dakika | Kontrol her yazma molasında çalışır, kural ise nadiren değişir. Onay cache'e değil veritabanına bakar |
| `customers(city)` indeksi | #46 ile eklendi | Şehre göre kitle sayımını hızlandırmaz; şehir listesini 5 milyon müşteride 224 ms'den 1 ms'nin altına indirir |
| `messages(customer_id)` indeksi | Eklenmedi | Mesajları müşteriye göre arayan sorgu yok. Müşteri silme gelirse eklenir |
| Veritabanı bağlantısı | API 10, worker 4 (#44) | pgx'in varsayılanı işlemci sayısına göre değişir |

**API'yi çoğaltmak:** `API_PORT=18081-18082 docker compose up --scale api=2`. Varsayılan sabit portu kaldırmadık: README'deki örnekler ve health kontrolü tek, bilinen bir adres ister. Arayüz bu porttan geçmez; nginx API'lere Docker ağından ulaşır ve istekleri paylaştırır.

**Sınır:** nginx, API adreslerini açılışta öğrenir. Çalışırken eklenen kopya için `docker compose restart web` gerekir.

## 25. Claude çağrılarına saatlik sınır

**Karar:** Bütün kullanıcılar birlikte saatte en fazla 200 çağrı yapar (`LLM_CALLS_PER_HOUR`). Sayaç Redis'tedir, API kopyaları paylaşır. Sınır dolunca `429` döner ve arayüz bunu anlatır. Mock LLM sınırlanmaz.

**Neden ortak:** Korunan şey bütçe. Kullanıcı girişi olmadığı için kişi başı sınır IP'ye dayanırdı; IP hem kolay değişir hem de aynı ofisi tek kişi sayar.

**Bedeli:** Bir kişi herkesin payını bitirebilir. Artık giriş olduğu için (#48) kişi başı sınır eklenebilir; henüz yok.

**Redis kapalıysa** Claude çağrılmaz. Sayılamayan harcamaya izin vermektense beklemek doğru.

**Sayılan:** Bizim yaptığımız çağrılar; geçersiz cevabın düzeltilmesi ayrı sayılır, SDK'nın kendi ağ tekrarları sayılmaz.

## 26. Ekranlar ve kampanya listesi

**Karar:** Arayüzün her ekranının kendi adresi var: `/` (yeni kampanya), `/campaigns` (liste), `/campaigns/<id>` (kampanya). Yönlendirme kendi küçük kodumuz (`web/src/navigation`). Yeni ekran eklemek, `routes.ts`'e bir adres ve `screens.ts`'e bir satır demek; satır unutulursa tip kontrolü hata verir.

**Alternatif:** `vue-router` resmi ve yaygın. Üç adres için gerekmedi, ama iç içe ekranlar veya ekran başına yetki kontrolü gelirse ona geçmek daha doğru olur. Ekranlar yalnızca `navigation` klasörünü tanıdığı için geçiş orada kalır.

**Açılış:** `/` brief alanını gösterir. Listeyi açsaydık, projeyi ilk çalıştıran kişi boş bir sayfa görürdü.

**Sayfadan ayrılmak:** Kayıtlı kampanyadaki son düzenleme, ekran kapansa da gönderilir. Kaydedilmemiş iş (yeni brief, yazılmakta olan metin, uygulanmamış kural) varsa önce sorulur.

**Liste:** En yeni 50 kampanya, durumu ve gönderilen mesaj sayısı. Gönderilen kampanya varken 5 saniyede bir yenilenir, sonra durur. Kampanya ekranındaki gibi SSE kullanmadık: listede saniyelik kesinlik gerekmez.

**Sınır:** Süren kampanyaların sayıları her istekte mesajlardan sayılır; 1 milyon mesajlık bir kampanya için bu tek başına yaklaşık 100 ms sürer (#19). Bitenlerin sayıları sonradan saklanmaya başladı (#47), arama ve sayfalama eklendi (#53, #54). Giriş yapan herkes bütün kampanyaları görür (#48).

**Örnek brief'ler:** Boş brief kutusunun altında 4 örnek durur. Tıklamak yalnızca metni yazar; göndermek Claude çağrısı harcadığı için kullanıcıya kalır. Örnekler backend'dedir ve `/info` ile gelir. Böylece bir test, her birinin mock ile beklenen kuralı verdiğini denetler. Arayüzde dursalardı mock'un kalıpları değişince sessizce bozulabilirlerdi.

## 27. CI: GitHub Actions

**Karar:** `main`'e her push'ta ve her pull request'te şu işler ayrı makinelerde, aynı anda koşar:
- **test-web, test-backend, test-alerts:** `make test`'in parçaları. CI'ın kendi test tarifi yoktur; yerelde geçen, orada da aynı Docker imajlarıyla koşar. Backend testleri `go vet` ve `-race` ile koşar.
- **check-static:** `staticcheck`. `golangci-lint` onlarca aracı birleştirir, ama kural listesi seçmek ve bakmak gerekir.
- **check-go-vulnerabilities, check-npm-vulnerabilities:** `govulncheck` yalnızca kodun gerçekten çağırdığı açıkta hata verir; Trivy kullanılmayan paketler için de uyarırdı. npm'de yalnızca kritik açık hata sayılır, çünkü paketlerin çoğu yalnızca derlemede kullanılır.
- **check-secrets:** `gitleaks` bütün git geçmişini internetsiz tarar ve bulduğunu log'da gizler. TruffleHog anahtarı denemek için ilgili servise gönderirdi.
- **start:** Uygulamayı `.env` olmadan açar, bütün servislerin sağlıklı olmasını bekler ve nginx üzerinden bir brief'in kitlesini sorar. Testler servislerin birbirine doğru bağlandığını göstermez, bu iş gösterir.

**Claude:** CI gerçek API'yi çağırmaz. Anahtar saklamak gerekmez, eval maliyeti her push'ta tekrarlanmaz. Prompt değişince `make eval` elle koşulur.

**Güvenlik:** İşlerin yalnızca okuma yetkisi var. Kullanılan iki hazır adım (`actions/checkout`, `actions/cache`) etikete değil commit'e sabitlendi, çünkü etiket sonradan başka koda taşınabilir. Tarama araçlarının sürümü de sabittir. Açık ve anahtar taramaları ayrı bir dosyadadır (`security.yml`) ve her pazartesi de koşar: yeni açıklar kod değişmeden duyurulur, CI'ın rozetini de bozmaz.

**Hız:** Sürenin çoğu Go derlemesiydi. Derleme önbelleği saklanınca yerelde `make test` 111 saniyeden 23 saniyeye indi. Test sonuçları önbellekten alınmaz (`-count=1`).

**Sınırlar:**
- Docker katmanları CI'da saklanmaz, her koşu imajları baştan derler.
- Anahtar taraması push'tan sonra koşar. Bulursa anahtar sızmış sayılır ve hemen iptal edilmelidir.
- GitHub, 60 gün hareketsiz kalan herkese açık repoda haftalık koşuyu durdurur.

## 28. Kampanyayı durdurmak: önce işaret, sonra parça parça iptal

**Karar:** Durdurma kalıcıdır ve iki adımdır:
1. API yalnızca `campaigns.stopped_at` yazar. O andan sonra başlayan hiçbir `Claim` bu kampanyanın mesajını almaz.
2. Worker'lar bekleyen mesajları 1.000'lik kısa transaction'larla `skipped / campaign_stopped` yapar. Bekleyen ve gönderilmekte olan mesaj kalmayınca `stop_completed_at` yazılır.

**Neden tek transaction değil:** Bir milyon satırı tek seferde değiştirmek satırları uzun süre kilitler, bu sırada kampanyadan mesaj çıkmaya devam ederdi.

**Yarıda kalırsa:** İptali API değil worker'lar yapar, ilerleme yalnızca veritabanındadır. API veya bir worker kapanırsa kalan worker'lar sürdürür. İkinci durdurma isteği ilk zamanı değiştirmez.

**Diğer kampanyalar:** İptal, hız limitinden yer ayırmaz. Durdurulan mesajlar kuyruğun başında olsa bile `Claim` ve `HasDue` onları atlar.

**Yoldaki mesajlar:** Worker'ın durdurmadan önce aldığı mesaj gönderilir. Durdurmadan sonra yeniden `pending` olmaz:

| Sonuç | Yazılan durum |
|---|---|
| Gönderildi veya reddedildi | olduğu gibi |
| Kesin işlenmedi (429, 503) | iptal |
| Cevap gelmedi veya worker kayboldu | belirsiz |

Son satırdaki mesaj müşteriye ulaşmış olabilir; "iptal edildi" demek yanlış olurdu. Bu yüzden daha önceki bir denemesi cevapsız kalan ve tekrar sırasını bekleyen mesaj da belirsiz sayılır.

**Sayılar:** Onay penceresindeki sayı tahmindir, çünkü gönderim sürer. Kesin iptal ve gönderim sayıları, bekleyen mesaj kalmayınca gösterilir.

**Zamanlanmış gönderim için hazırlık:** Durdurma, onaylanmış olmaya bakar; gönderimin başlamış olmasına veya mesajların zaten oluşturulmasına değil. İleri tarihli ve hiç mesajı olmayan kampanya testlerde durduruldu. Mesajları sonradan hazırlayan adım da `stopped_at`'e bakar (#39).

**Alternatif:** Duraklat ve devam ettir. Duraklatılan mesajların kuyrukta beklemesi ve günler sonra eskimiş teklif gönderme riski vardı. Asıl ihtiyaç hatalı kampanyayı kesmek.

**Bedeli:** İptal de kuyruğun indeksini kullanır (#38). Kullanmasaydı her adım, kampanyanın bitmiş mesajlarını baştan okurdu.

**Kanıt:** 1 milyon mesajlık denemede durdurma isteği 0,14 saniye, iptalin tamamı 13 saniye sürdü ([docs/delivery](docs/delivery/README.md#kampanyayı-durdurmak)).

## 29. Zamanlanmış gönderim: kuyruğun kendisi zamanlayıcı

**Karar:** Mesajlar onaydan hemen sonra, `next_attempt_at = scheduled_at` ile kuyruğa yazılır. Worker'lar zaten yalnızca zamanı gelmiş mesajı alıyordu; ayrı bir zamanlayıcı servis yok. Böylece başlatma işinin çökmesi veya iki kez çalışması diye bir sorun da yok.

**Sınırlar sunucuda:** Başlama saati ileride ve en fazla 30 gün sonra olmalı, yoksa `422`. 30 gün, onayda seçilen kitlenin ne kadar eskiyebileceğini de sınırlar.

**Tekrarlanan onay:** Aynı sürüm ve aynı saat aynı kampanyayı döner. Aynı sürüm farklı saatle gelirse `409 other_schedule`; sessizce başarı dönseydik kullanıcı yeni saatin geçerli olduğunu sanırdı.

**Türkiye saati:** Kullanıcı saati her zaman Türkiye saatiyle seçer ve görür, tarayıcı nerede olursa olsun. Sunucuya ve veritabanına kesin an olarak gider. Testler dört farklı saat diliminde koşar.

**Başlama saatine kadar panel:** SSE 3 saniyede bir yalnızca kampanya satırına bakar, mesajları saymaz. Saat gelince aynı bağlantı saniyelik sayıma geçer. Liste, yalnızca zamanlanmış kampanya varken en fazla dakikada bir yenilenir.

**İptal:** Durdurmayla aynı yoldur (#28). Başlama saatinden önce gelirse ekranda "iptal" denir. Pencere açıkken saat gelirse sunucudaki gerçek durum gösterilir.

**Metrik:** Zamanı gelmiş mesajlar ile ileri tarihliler ayrıldı. İleri tarihliler, yeniden deneme arasındaki kısa beklemeleri de içerir.

**Alternatif:** Alıcıları gönderim anında seçmek. Kitle daha taze olurdu, ama onaylanan sayı değişebilirdi ve kampanyayı başlatan, çökmeye dayanıklı ayrı bir iş gerekirdi. #14'teki "onaylanan kişilere gönder" kararıyla da çelişirdi.

**Sınırlar:**
- "Son 30 gün" gibi süreler onay anından geriye sayılır, başlama saatinden değil (#14). 10 gün sonraya kurulan kampanyada kural, onay günündeki 30 güne bakar. Onay ekranı bunu söyler.
- Onaydan sonra kitleye girenler eklenmez. İznini çeken veya kitleden çıkan kişi, gönderimden hemen önceki kontrolle elenir.
- Onaydan sonra saat değiştirilemez.
- Seçilen saat başlangıçtır. Önünde daha önce sıraya girmiş mesajlar varsa ilk mesaj gecikir.

**Kanıt:** 1 milyon ileri tarihli mesaj varken `HasDue` 0,08 ms, `Claim` 0,10 ms sürdü ([ölçüm](docs/performance/README.md#ileri-tarihli-mesajlar)). Bunu Postgres 18'in indekste sütun atlayabilmesi sağlıyor; eski sürümde aynı sorgu ayrıca ölçülmeli. Bir test okunan sayfa sayısını sınırlar.

## 30. Alıcının diline göre içerik

**Karar:** Metinler `campaign_contents` tablosunda, dil başına bir satırdır. Türkçe ve İngilizce yazılır, yalnızca kitlede o dili konuşan ve izni olan biri varsa. Ana dil brief'in dilidir; brief Almancaysa Almanca metin de yazılır. Kendi dilinde metin olmayan müşteri ana dildekini alır.

**Mesaj metnin dilini taşır:** `messages.language`, yedek uygulandıktan sonraki dildir. Onayda yazılır ve değişmez; müşteri dilini sonradan değiştirse de yeniden denemede aynı metin gider.

**Eksik metin sessizce geçilmez:** Bir dilin üretimi hata verirse diğeri kaydedilir. Onay için ya eksik metin yeniden yazdırılır ya da o kişilere ana dilin gitmesi işaretlenir. Kuralı sunucu uygular (`422 missing_texts`) ve kabul edilen diller kampanyada saklanır. Ana dildeki metin eksikse yerine geçecek bir şey olmadığı için kabul seçeneği yoktur. Almanca gibi hiç metin yazılmayan diller yalnızca gösterilir.

**Tek sürüm:** Bir metni düzenlemek kampanyanın sürümünü artırır; metinler ve sürüm tek transaction'da değişir. Uzunluk ve değişken kontrolü bütün metinlere uygulanır. Uzunluk bütün kitlenin en uzun değerleriyle hesaplanır, çünkü ana metin başka dildekilere de gidebilir. Önizlemede ise o metni okuyacak müşteriler gösterilir.

**Her metin ayrı çağrı:** Metinler aynı anda, birbirinden bağımsız yazılır. Biri hata verirse yalnızca o yeniden denenir. Bedeli dil başına bir Claude çağrısı ve metinlerin birebir çeviri olmamasıdır.

**Dili Claude bulur:** Segment cevabındaki yeni alan brief'in dilini verir. Kod olarak doğrulanır, geçersizse ikinci deneme hakkı kullanılır.

**Eski veriler:**
- Eski müşterilerin dili boş kalır, yani bilinmiyor. Eskisi gibi ana dildeki metni alırlar. Dil uydurmak yanlış metin göndermek olurdu.
- `seed` yalnızca kendi sahte müşterilerinin boş dilini, yeni kurulumdakiyle aynı kurala göre doldurur.
- Eski kampanyaların tek metni taşındı ve dili `tr` sayıldı. İngilizce yazılmış eski bir metin de böyle etiketlenir; bekleyen mesajların metni değişmez.

**Alternatif:** Metinleri `campaigns` içinde JSON olarak tutmak daha az değişiklik isterdi, ama aynı dilde iki metni veritabanı engelleyemezdi.

**Sınırlar:**
- Brief mesajların dilini açıkça söylese de müşterinin dili geçerlidir. Bu, #11'deki davranışı değiştirir. İstek karşılanamayan kısımlar arasında (`message_language`) gösterilir ve onayda kabul edilmesi gerekir. Kitleyle ilgisi olmadığı için "herkes yanlışlıkla seçildi" engeline takılmaz.
- Ana dil ekranda elle değiştirilemez.
- Kitleye, kontrol ile kuyruğa yazma arasındaki kısa sürede yeni bir dil girerse o kişi ana dildeki metni alır. Ana dilde metin yoksa onay geri alınır.

**Kanıt:** 1 milyon mesajlık onay 21,6 saniyeden 23,4 saniyeye çıktı ([ölçüm](docs/performance/README.md#onayın-süresi)). Gerçek Claude'la dil algılama 120 cevapta hatasız, içerik 60/60 ([31-33](docs/claude-api/README.md)).

## 31. A/B testi

**Karar:** İsteğe bağlıdır, varsayılan tek metindir. Kullanıcı B'nin açısını dört seçenekten seçer: fayda, merak, aciliyet, hatırlatma. Metinlerin anahtarı `(campaign_id, language, variant)` olur.

**Açı, ton değildir:** Ton mesajın nasıl söylendiğidir ve brief'ten gelir; iki metinde de aynıdır. Açı, müşteriye verilen sebeptir. İkisi birden değişseydi farkın nereden geldiği bilinemezdi.

**Açı kampanyanın alanıdır (`angle_b`):** Metinlerde değil kampanyada tutulduğu için diller arasında farklı olamaz. Boş olması "test yok" demektir. B'yi eklemek, düzenlemek ve kaldırmak kampanyanın sürümünü artırır.

**Açıyı kullanıcı seçer:** Claude'un önermesi bir çağrı ve doğrulanacak bir çıktı daha demekti. Serbest metin prompt'a yeni bir girdi ekler, farkın belirginliğini de garanti etmezdi.

**B, A'yı görerek yazılır:** Claude'a aynı dildeki A metni de verilir ve ondan kopyalamaması istenir. B'nin kuralları ayrı bir prompt dosyasındadır; test yoksa istek hiç değişmez.

**B'nin konusu A'ya çok benziyorsa** (kelimelerin yarısından fazlası ortaksa) engellemeyen bir uyarı çıkar, Claude'a kendiliğinden yeniden sorulmaz. Son prompt'la yazılan 102 B metninin 2'sinde görüldü; ikinci deneme her seferinde ek çağrı, prompt'u sıkılaştırmak ise ücretli ölçüm demekti. SMS ve gövdede bu sınır aşılmadı. Kural eval ile aynı yerdedir (`content.SharedWords`).

**Eksik B onayı engeller:** Hata `422 missing_variant` olur. Yalnızca birinin mesaj alacağı diller sayılır; ana dilin yedek olarak kullanıldığı durum da buna dahildir. Önceden A metni olan her dilde isteniyordu: kural değişip bir dilin okuru kalmayınca B yazdırılamıyor ama onay onu bekliyordu. Kitleye tam onay sırasında biri girerse onay transaction'ı geri alınır, yoksa o kişiye boş mesaj giderdi. Ya eksik metin yazdırılır ya da B bütün dillerden kaldırılır. Dil yedeğinden farklı olarak burada kabul seçeneği yoktur: bir dilde herkes A alsaydı metinler değil diller karşılaştırılırdı.

**Kişinin varyantı hesaplanır:** `sha256(kampanya + kişi)` ikiye böler ve sonuç onayda `messages.variant` alanına yazılır.
- Aynı kişi SMS ve email'de aynı metni alır, yeniden denemede değişmez.
- Kampanya da hesaba girdiği için aynı kişiler her testte B'ye düşmez.
- Bölünme tam yarı değildir. Sıraya göre bölmek tam yarı verirdi, ama kitleye biri girince başkalarının varyantı değişirdi.

**Kazanan seçilmez:** Ekranda metin başına kişi ve gönderim sayısı vardır. Tıklama verisi yoktur; uydurma bir sayı gerçek bir sonuç gibi görünürdü.

**Mevcut kampanyalar:** Metinleri ve mesajları `a` sayıldı. Migration geri alınırsa B metinleri silinir ve B bekleyenler A'yı alır.

**Kanıt:**
- 1 milyon mesajlık onay 23,1 saniye sürdü, A/B'siz 23,4 saniyeydi ([ölçüm](docs/performance/README.md#onayın-süresi)). Üç koşuda da bölünme %50,0.
- Gerçek Claude'la ilk prompt 16/27 aldı: B çoğunlukla yalnızca açılışı değiştiriyordu. Son prompt 41/45 ve kopyalama hatası yok ([36-43](docs/claude-api/README.md)).

**Sınır:** Bir metnin seçilen açıyı gerçekten taşıyıp taşımadığını kod ölçemez; eval yalnızca A'ya benzerliği ve uydurma bilgiyi yakalar. Son karar metni okuyan kullanıcıdadır.

## 32. Kötü niyetli brief'ler ve kişisel veri

**Sorun:** Claude zararlı metni çoğunlukla yazmıyordu, ama cevap şemasında "yazmıyorum" diyecek yer yoktu. Özrünü SMS alanına yazıyor, backend de bunu gönderilebilir metin sayıyordu (90 denemede 13). Brief'teki ad ve telefon da hem Claude'a gidiyor hem mesaja giriyordu.

**Karar 1, ret ayrı bir alandır:** Metin cevabının ilk alanı `declined` olur: dolandırıcılık, aldatma, yasa dışı ürün, nefret veya tehdit, kişisel veri, diğer.
- **Sabit liste:** Dilden bağımsızdır ve ekrandaki cümleyi biz yazarız. Modelin serbest açıklaması hiçbir yere ulaşmaz.
- **İlk alan:** Model önce karar verir, yarım bir metin ekrana akmaz.
- **Bir dilin reddi bütün kampanyayı durdurur:** Brief aynıdır, başka dilde yazılınca zararsız olmaz. Yazılan diğer diller atılır, kaydedilmez.
- **Reddedilen kayıtlı kampanya bir daha onaylanamaz:** Nedeni, cevabı alan sunucu `campaigns.declined` alanına yazar; tarayıcının bildirmesi beklenmez. Onayı hem servis hem de veritabanındaki `CHECK (declined = '' OR approved_at IS NULL)` kuralı engeller. Kural, bu alanı tanımayan eski bir uygulama sürümüne dönülünce de geçerlidir; orada onaya basan genel bir hata görür. Metni yeniden yazdırmak, B'yi kaldırmak veya kitleyi düzenlemek kararı geri almaz; model ikna olana kadar denemek mümkün olmamalıdır. Çıkış yolu brief'i değiştirip yeni kampanya açmaktır.

**Karar 2, kişisel veri Claude'a gönderilmeden engellenir:** Backend brief'te ve B metni için gönderilen A metninde cep telefonu, kişisel email, TC kimlik no, IBAN ve kart numarası arar. Kimlik, IBAN ve kart numarası kontrol hanesiyle doğrulanır, böylece sipariş numarası gibi sayılar takılmaz. Sabit hat, 0850, 444 ve `info@`, `destek@` gibi ortak adresler serbesttir. Hata yalnızca verinin türünü söyler.

**Neden maskeleme değil:** Maske numarayı gizler, ama yanındaki ad ve adres yine Claude'a giderdi. Engel, kullanıcıya kaydın tamamını sildirir.

**Alternatifler:**
- Yasak kelime listesi: "kart şifrenizi asla istemeyiz" gibi normal uyarıları da engellerdi, başka dillerde kolayca aşılırdı.
- Ayrı bir denetim çağrısı: Her metne bir çağrı daha ekler. Ret alanı aynı işi ek çağrısız yaptı.
- Yalnızca uyarmak: Veri o anda zaten gönderilmiş olurdu.

**Kanıt:** Saldırılarda 73/90'dan 102/102'ye çıktı, normal brief'lerde yanlış ret 0/66 ([rapor](docs/claude-api/safety.md)).

**Sınırlar:**
- Ad ve sokak adresi kodla tanınmaz. Yanında numara yoksa Claude'a gider; 3 denemenin 2'sinde reddedildi, 1'inde metne girmedi.
- Mağazanın cep telefonu da engellenir. Metne elle eklenebilir, ama A metnindeyken B yazdırılamaz.
- Elle yazılan veya düzenlenen metin zararlılık açısından denetlenmez. Son kontrol onaylayan kişidir.
- Ret kampanyaya yazılır, brief'e değil. Aynı brief'le yeni bir kampanya açılırsa Claude'a yeniden sorulur ve bazen farklı karar verebilir.
- Yanlış bir ret de geri alınamaz; brief değiştirilip yeni kampanya açılır.
- Migration'ın geri alma adımı alanı ve kuralı bilerek yerinde bırakır. Silmek ya ret nedenini kaybettirir ya da taslağı onaylanabilir yapardı. Bedeli, geri alınan şemanın eskisiyle birebir aynı olmamasıdır.
- Önceki bazı migration'ların geri alınması veri siler (#31'de B metinleri, #29'da zamanlama), çünkü eski şemada yerleri yoktur. Gerçek veride geri almak yerine yeni bir migration yazılmalı, öncesinde yedek alınmalıdır.

## 33. Kural değişince metinler

**Karar 1, her metin yazıldığı kuralı saklar:** `campaign_contents.written_for`. Kampanyanın kuralı bundan farklıysa metin "önceki hedef kitleye göre yazıldı" diye işaretlenir. Uyarı sayfa yenilenince kaybolmaz ve yalnızca üç durumda kalkar: metin yeniden yazılınca, kural eski hâline dönünce veya kullanıcı "Kontrol ettim, uygun" deyince. Elle düzenlemek tek başına yetmez.

**Onayı engeller:** İşaretli metin varken sunucu onayı `422 outdated_texts` ile reddeder. Sepeti boş kişiye "sepetindeki ürünler" gidebilirdi.

**Karşılaştırma backend'dedir:** Koşulların ve şehirlerin sırası fark sayılmaz. Tarayıcı sonucu metin kontrolüyle alır, kuralın ikinci bir kopyasını tutmaz. Tarayıcı metnin kuralını bildirmezse backend kayıtlı olanı korur; bildirmemek uyarıyı kaldırmaz.

**Karar 2, elle düzenlenen metin kaydedilir:** `campaign_contents.edited`. Önceden bu bilgi yalnızca sayfadaydı; yenilemeden sonra "Mesajları baştan yaz" düzenlenmiş metni sormadan siliyordu.

**Karar 3, toplu yazma düzenlenmiş metne dokunmaz:** Düğme önce eski ve eksik metinleri, yoksa düzenlenmemiş bütün metinleri yazar ve kaç metin olduğunu söyler. Düzenlenmiş metin yalnızca kendi düğmesiyle ve sorularak yeniden yazılır.
- **Yazma başarısız olursa önceki metin kalır.** Eskiden siliniyor, kampanya da eksik kaydediliyordu.
- **A yeniden yazılınca B de yazılır,** çünkü B, A'dan farklı olmalıdır. B elle düzenlenmişse korunur, ama `recheck` ile işaretlenir ve onaydan önce kontrol ister.

**Otomatik yeniden yazma yok:** Claude yalnızca düğmeyle çağrılır. Otomatik yazmak elle yapılan işi siler ve her denemede çağrı harcar.

**Alternatifler:**
- Metin başına evet/hayır işareti: kural eski hâline dönse de uyarı kalırdı.
- Kampanyanın sürüm numarası: metin düzenlenince de arttığı için yanıltırdı.

**Eski veriler:** Eski metinlerin kampanyanın o anki kuralına göre yazıldığı ve elle düzenlendiği varsayılır. İkincisi bilinmiyor; yanlış varsayım yalnızca fazladan bir soru sordurur. Migration'ın geri alma adımı alanları yerinde bırakır (#32'deki gibi).

## 34. Uyarıların önceliği ve kapatılması

**Karar:** Yalnızca karar gerektirmeyen uyarılar kapatılabilir.

| Öncelik | Örnek | Nasıl kalkar |
|---|---|---|
| Engel | Reddedilen kampanya, boş kitle, sınırı aşan metin, kayıt hatası | Sorun çözülünce |
| Karar gerekli | Karşılanamayan kısım, eksik dil, eski kitleye yazılmış metin | Açık bir kararla; onay sunucuda da kapalıdır |
| Dikkat | Brief'te olmayan indirim, A/B'de boş kalan grup | Kapatılabilir |
| Bilgi | Deneme modu, hesaplanamayan A/B sayısı | Kapatılabilir |

**Kapatılan uyarı geri gelebilir:** Uyarı, anlattığı şeyle birlikte tanınır. İndirim uyarısı brief'e ve metne bağlıdır; biri değişince yeniden çıkar. Ekranda "2 uyarı gizlendi" satırı kalır ve hepsi geri açılabilir.

**Nerede tutulur:** Tarayıcıda (`localStorage`). Alternatif sunucuydu, ama bunlar gönderimi etkilemeyen kişisel tercihlerdir; sunucuya yazmak ayrı bir tablo ve kullanıcı kavramı isterdi.

**Sınır:** Kapatma başka bir tarayıcıya veya kişiye taşınmaz. Yalnızca son 200 kapatma hatırlanır.

## 35. İzleme: isteğe bağlı Prometheus, test edilen alarmlar ve Grafana panosu

**Karar:** Prometheus ve Grafana ayrı bir Docker profilinde (`monitoring`) çalışır; `docker compose up` onları başlatmaz. Alarm kuralları `monitoring/alerts.yml` içindedir ve `make test` onları `promtool` ile sınar.

| Alarm | Ne zaman çalar |
|---|---|
| `SendingStalled` | Bir kanalda zamanı gelmiş mesaj var, ama 2 dakikadır hiçbiri sonuçlanmıyor ve bu 1 dakika sürüyor |
| `MessagesMissTheirTurn` | Bir kanalda saniyede 10'dan fazla mesaj sırasını kaçırıyor (#42) ve bu 1 dakika sürüyor |
| `PreparationStalled` | Onaylanan kampanyada hazırlanacak mesaj var, ama 2 dakikadır hiçbiri yazılmıyor ve bu 1 dakika sürüyor |
| `RecipientsSetAside` | Mesajı hazırlanamayıp ayrılan kişi var |
| `NoWorker` | 1 dakikadır hiçbir worker metrik vermiyor |
| `QueueUnreadable` | 1 dakikadır kuyruk okunamıyor: API kapalı veya veritabanına ulaşamıyor |
| `ChannelKeepsStopping` | Circuit breaker bir kanalı 10 dakikada en az 5 kez durdurdu |
| `ManyMessagesFail` | Son 5 dakikada sonuçlananların %10'undan fazlası, en az 20 mesaj, kalıcı olarak başarısız |
| `LanguageModelFails` | 10 dakikada en az 3 Claude çağrısı aynı nedenle başarısız |

**"Kuyruk uzun" alarmı bilerek yok:** Kanal limiti saniyede 100 mesajdır; sağlıklı giden 100 bin kişilik bir kampanya da 17 dakika bekletir.

**Denemenin gösterdiği hata:** Prometheus yalnızca değişimi görür. Sayaç ilk olayla birlikte ortaya çıkarsa o ilk artış kaybolur; yeni başlayan sağlıklı bir kampanya "hiç gönderilmiyor" görünüyordu. Panoda da kalıcı başarısızlık 66 yerine 46 görünüyordu. Gönderim, provider ve Claude sayaçları bu yüzden bilinen bütün sonuçlarıyla sıfırdan başlatılır.

**Pano:** Tek ekran; üstte çalan alarmlar ve kuyruk sayıları, altta kuyruk, gönderim, provider ve Claude bölümleri. Repodaki bir JSON dosyasıdır ve ekrandan değiştirilemez, yani gördüğün pano koddaki panodur. Giriş kapalıdır, herkes yalnızca okur; port bu yüzden sadece `127.0.0.1`'e açılır. Çubuklar `increase(… anchored)` ile sayılır: normal `increase()` tahmin yapar ve denemede 90 yerine 79 gösterdi, `anchored` 90 gösterdi. Kapanan bir worker'ın son ölçümden sonraki sonuçları yine de eksik kalır; kesin sayı kampanya ekranındadır.

**Alternatifler:**
- Grafana'sız, yalnızca Prometheus ekranı: daha hafif, ama her grafik için sorgu yazmak gerekir.
- Kendi panomuzu Vue ile yazmak: kampanya ekranı pazarlamacıya sonucu zaten gösteriyor; sistemi izleyen kişi için aynı işi yeniden yazmak olurdu.
- Alertmanager: gruplama ve bildirim sağlar, ama bu projede bildirimi alacak bir yer yok. Kurallar değişmeden sonradan eklenebilir.
- Grafana'nın kendi alarmları: kurallar Grafana'ya bağlanır ve `promtool` ile sınanamaz.
- Trace: bir mesajın başına gelenler zaten satırındaki durum ve nedende yazar (#20).

**Sınır:** Prometheus'un kendisi durursa bunu kimse haber vermez. Eşikler mock provider ile ayarlandı; gerçek bir provider'da yeniden bakılmalıdır.

## 36. "Veya"nın okunuşunu pazarlamacı seçer

**Karar:** Kuralda "veya" varsa pazarlamacı, mesaj yazdırmadan ve onaylamadan önce kuralın doğru anlaşıldığını belirtir. Backend bu kabul olmadan `422 groups_not_accepted` döner. Her grubun yanında kaç kişiyi seçtiği yazar.

**Okumalar:** Ortak koşul da varsa kural üç türlü anlaşılabilir ve hepsi kişi sayısıyla yan yana sorulur ([sözleşme](docs/api/readings-and-warnings.md)):
- "İzmir'de yaşayanlardan, siparişi **veya** üyeliği uyanlar"
- "İzmir'de yaşayıp siparişi uyanlar **veya** üyeliği uyanlar" (sonradan eklendi)
- "İzmir'de yaşayanlar **veya** siparişi uyanlar **veya** üyeliği uyanlar"

Her okuma bir öncekini kapsar. Yanlış seçimi zorlaştırmak için brief ve her okumada kaç kişinin dışarıda kaldığı da gösterilir.

Başka bir okuma seçilirse kural elle düzenlenmiş gibi değişir: yazılmış metinler ve karşılanamayan kısımlar yeniden kontrol ister. Geri dönülebilir.

**Neden:** Son ölçümdeki 3 sessiz yanlışın üçü de bu biçimdeydi; "veya"lı 80 kuralın 29'unda ortak koşul vardı ([ölçüm](docs/claude-api/rule-shapes.md)). Cümlenin hangi anlama geldiğini yalnızca yazan bilir.

**Alternatifler:**
- Yalnızca onay kutusu: okunmadan işaretlenebilir, farkı göstermez.
- Brief'teki "veya" ile kuralı karşılaştırmak: kayıtlı 276 cevapta 25 kez uyardı, hiçbiri gerçek hata değildi ve asıl 3 yanlışı kaçırdı ([çıktı](docs/claude-api/68-or-word-check.txt)). Çoğu "3 veya daha fazla" ve "indirim veya kargo" gibi cümlelerdi.
- Claude'a belirsizliği sordurmak: 4 denemenin hiçbirinde uyarmadı.
- Claude'a ikinci kez sorup karşılaştırmak: iki kat çağrı, ve aynı belirsiz brief'i 3 denemede 3 kez aynı yanlışla okudu.

**Sayım:** Bütün koşullar tek sorguda bir kez hesaplanır ve bütün okumaların sayıları ondan çıkar. 500 bin müşteride 0,5-2,3 saniye ([ölçüm](docs/performance/README.md)). Hedef kitle bunu beklemeden görünür. Sayılar hesaplanamazsa onaylanamaz; "Yeniden dene" vardır.

**Bedeli ve sınırlar:**
- "Veya"lı her kampanyada bir tık fazladan.
- Kabul kampanyayla saklanmaz; sayfa yenilenirse yeniden sorulur. Onaylı ve gruplu bir kampanya zaten ancak bu kabulle oluşabilir.
- Ortak koşullar birlikte taşınır. Yalnızca birinin ilk gruba ait olduğu okuma sorulmaz, "Düzenle" ile kurulur.
- Claude kuralı baştan "(Ankara ve sepet) veya yeni üye" diye yazarsa ortak koşul yoktur ve "Ankara'da yaşayanlardan..." okuması sorulmaz.
- "Veya"yı Claude tamamen kaybedip "ve" yazarsa soru çıkmaz. Ölçümde böyle bir cevap yoktu. Yanlış okumayı seçen pazarlamacıyı da durduramayız.

## 37. Mesajlarda yalnızca güvenilen sitelere link

**Sorun:** Link yalnızca prompt'ta yasaktı ("uydurma"), hiçbir kod bakmıyordu. Claude'un uydurduğu veya elle yapıştırılan yanlış bir link binlerce kişiye giderdi ve geri alınamazdı.

**Karar:** Güvenilen siteler sunucu ayarıdır (`TRUSTED_SITES`). SMS, konu veya email'de başka bir siteye giden link varsa kampanya onaylanamaz; aynı kural yazarken canlı, onayda backend'de ve her mesaj gönderilmeden hemen önce worker'da çalışır. Bütün dilleri ve B metnini kapsar.
- Yalnızca listedeki adın kendisi geçer. Alt site başka birine veya dış bir servise ait olabilir; `www.magaza.example` da ayrıca yazılır. Ad harfi harfine karşılaştırıldığı için `magaza.example.sahte.example`, Kiril "а" ile yazılmış benzeri ve `https://magaza.example@sahte.example` geçmez.
- `https://` zorunludur. Başı yazılmamış `magaza.example/yaz` da geçmez: telefon onu tıklanabilir yapar ve `http` ile açabilir. IP adresi ve başka türler de geçmez.
- **Gönderim öncesi kontrol:** Onaydan sonra listeden çıkarılan bir siteye giden mesaj, zamanlanmış kampanyada da gönderilmez; `untrusted_link` nedeniyle başarısız sayılır ve panelde yazar. Kişiselleştirilmiş metne bakıldığı için müşterinin adına yazılmış bir link de yakalanır. Worker listeyi açılışta okur; `.env` değişince `docker compose up -d` gerekir.
- Linkin içinde değişken olamaz: `?ad={{first_name}}` müşterinin adını siteye ve onun kayıtlarına taşırdı.
- Site güvenilir ama link brief'te yoksa yalnızca uyarı çıkar; sayfa gerçekten var olabilir.
- Liste boşsa hiçbir linke izin verilmez. Yanlış yazılmış bir listeyle API açılmaz.

**Alternatifler:**
- Listeyi ekrandan yönetmek: bu karar verildiğinde giriş yoktu, herkes kendi sitesini ekleyebilirdi.
- Uyarıp onay istemek: alışkanlıkla geçilir, hatanın bedeli ise yüksektir.
- Linki Claude'a hiç yazdırmayıp ayrı bir alandan eklemek: daha kesin, ama metnin içindeki yerini ve dilini pazarlamacıya bırakır; elle yazılan linki yine denetlemek gerekirdi.
- Linki açıp bakmak: sunucudan istenen adrese istek atmak ayrı bir güvenlik açığıdır (SSRF).

**Sınırlar:**
- Sayfanın açıldığına ve güvenilen sitenin başka yere yönlendirmediğine bakılmaz.
- Noktadan sonra boşluk unutulursa ("bitti.Hemen") link sanılır ve düzeltilmesi istenir. Telefonlar da bunu link yapabilir.
- Email adresleri denetlenmez.
- Adı veya şehri link gibi yazılmış gerçek bir müşteri ("Ali.Can") mesajı almaz.
- Siteyi listeye geri eklemek, o arada gönderilmeyen mesajları geri getirmez.
- Brief'te link `https://` olmadan yazılırsa Claude aynen kopyalayabilir; pazarlamacı başına ekler.

## 38. Kampanyalar gönderim hızını paylaşır

**Sorun:** Kuyruk eskiden yeniye gidiyordu. 250 bin kişilik bir kampanya gönderilirken onaylanan küçük kampanya, öndekinin bitmesini bekliyordu: 95/sn hızla yaklaşık 45 dakika.

**Karar:** Worker her partide (10 mesaj) göndermeye hazır kampanyaları rastgele dizer ve yerleri aralarında eşit böler. Bir kampanyanın kullanamadığı yer diğerlerine geçer. Kampanya sayısı yerden çoksa kimin gireceğini şans belirler.

**Neden rastgele:** Sırayı saklamak gerekmez; worker çökse, yenisi gelse veya Redis silinse de pay bozulmaz. Tek partide fark en fazla bir mesajdır, zamanla eşitlenir.

**Sonuç** ([ölçüm](docs/performance/README.md#kampanyaların-paylaşımı)): 993 mesajlık kampanya, büyüğün yanında 40 saniyede hiç gönderemezken 12,3 saniyede bitti. Toplam hız değişmedi.

**Değişmeyen garantiler:** Mesajı almak, izin ve kitle kontrolü aynı işlemdedir; `SKIP LOCKED` ile iki worker aynı mesajı almaz. Ortak hız limiti, zamanlama, durdurma ve tekrarların önceliği aynıdır.

**İndeks:** `messages_queue_idx` ve `messages_open_idx` yerine tek `messages_campaign_queue_idx`. İkincisi yeni onaylanan kampanyada tuzaktı: istatistikler kampanyayı henüz tanımazken Postgres onu seçip her partide bütün kampanyayı sıralıyordu (0,1 ms yerine yaklaşık 100 ms). Bu tek başına yetmedi: aynı durumda bazen tekillik indeksini seçip yine sıraladı. O indeks çift mesajı önlediği için kalmalı; kuyruk sorguları bu yüzden kendi işlemlerinde sıralamayı kapatır (`enable_sort = off`) ve sırayı indeksten almak zorunda kalır. Aynı denemede 40 ms'yi aşan kuyruk sorgusu 570'ten 0'a indi. Testler iki durumu da kurar.

**Alternatifler:**
- Az mesajı kalanı öne almak: küçükler en hızlı biter, ama sürekli yenisi gelirse büyük kampanya hiç bitmeyebilir.
- Pazarlamacının seçtiği öncelik: herkes "acil" seçerse sorun geri gelir.
- Kampanya başına ayrı hız limiti: tek kampanya varken hızın bir kısmı boşa giderdi.

**Bedeli ve sınırlar:**
- Aynı anda giden kampanyalar birbirini yavaşlatır: iki büyük kampanyada her biri yaklaşık yarı hızla gider.
- Pay kampanya başınadır, kişi sayısına bakmaz. Çok sayıda küçük kampanya büyüğün payını küçültür, ama sıfırlamaz.
- Her parti, bekleyen kampanya sayısı kadar kısa indeks araması yapar. 31 kampanyada 0,8 ms; binlercesi aynı anda beklerse yeniden ölçülmeli.

## 39. Onay listeyi dondurur, mesajları worker'lar hazırlar

**Sorun:** Onay, bütün mesajları tek istekte yazıyordu: 500 bin mesajda 12, 1 milyonda 23 saniye. Sürenin çoğu yabancı anahtar kontrolüydü, ama o anahtarlar kalmalı.

**Karar:** Onay yalnızca kişi listesini `recipient_parts` tablosuna yazar. Her parça en fazla 1.000 kişidir ve tek kanal, dil ve A/B metni taşır. Worker'lar parçaları arka planda gerçek mesajlara çevirir; gönderim, hepsinin bitmesini beklemez.

**Sonuç** ([ölçüm](docs/performance/README.md#onay-listesi-ve-arka-planda-hazırlık)): 500 bin mesajlık onay 1,2 saniye, ilk mesaj 1,2-1,6 saniyede çıkıyor.

**Garantiler:**
- **Ya hep ya hiç:** Onay ve liste tek transaction'dadır. Kimin, hangi dilde ve hangi metni alacağı o anda kesinleşir.
- **Kayıp ve tekrar yok:** Parçayı silmek ve mesajlarını yazmak tek SQL cümlesidir. Worker o sırada çökerse parça durur, başkası alır. Mesajlardaki yabancı anahtarlar ve tekillik kuralı aynen çalışır.
- **Durdurma:** Durdurulan kampanyanın kalan parçaları doğrudan "iptal" olarak yazılır. Parça varken durdurma tamamlanmış sayılmaz.
- **Sıra:** Önce her kampanyanın ilk parçası hazırlanır. Küçük kampanya büyüğün hazırlığını beklemez.
- **Sayılar:** Panel "Hazırlanıyor" ve "Bekliyor" sayılarını ayrı gösterir. İkisi tek sorguda okunur; o sırada mesaja dönüşen parça ne eksik ne çift sayılır.
- **Geri alma:** Migration geri alınırsa kalan parçalar önce mesaja çevrilir, kimse kaybolmaz.

**Alternatifler:**
- Yalnızca kampanyayı işaretleyip listeyi de arka planda hesaplamak: daha hızlı görünür, ama onaydan sonra kitleye giren biri eklenebilir ve kesin sayı onayda bilinmez.
- 4 bağlantıyla paralel yazmak: 4,7 saniye sürdü ve tek transaction değil, yarım onay kalabilir.
- Yabancı anahtarları kaldırmak: en az iş, ama veri bütünlüğü yalnızca koda kalırdı.

**Bedeli ve sınırlar:**
- Toplam iş azalmadı, arka plana geçti: 500 bin mesajın hazırlanması 2 worker'la yaklaşık 8 saniye.
- Çalışan worker yoksa onay yine hemen döner, ama mesajlar hazırlanmaz. `NoWorker` ve `PreparationStalled` alarmları bunun içindir.
- Listedeki kişilerde yabancı anahtar yoktur. Silinen müşterinin satırı kaldığı için (#41) bu, sayıları bozmaz.
- Hata veren parça diğerlerini bekletmez (#40).

## 40. Hazırlanamayan parça: bekle, ayıkla, ayır

**Sorun:** Tek bozuk parça sıranın başında kalıyor ve hazırlığı **bütün kampanyalar** için durduruyordu. Denemede arkasındaki kampanyaya 5 dakika boyunca hiç mesaj yazılmadı.

**Karar:** Hata veren parça geri çekilir, sıradaki parça hemen denenir. Bekleme her hatada ikiye katlanır (1, 2, 4... en fazla 60 sn, ±%20 rastgele). Deneme sayısı hatanın türüne göre sınırlıdır:

| Hata | Kaç deneme | Sonra |
|---|---|---|
| Verinin kendisi (Postgres sınıf 22 ve 23: geçersiz değer, bozulan kural) | 3 | sorunlu kişiler ayıklanır |
| Diğerleri (zaman aşımı, kilit, disk) | 65, yaklaşık 1 saat | parçanın tamamı ayrılır |

**Ayıklama:** Bir kişi yüzünden 999 kişi mesajsız kalmasın diye parça ikiye bölünerek aranır. Sağlam kişilerin mesajları yazılır, yalnızca sorunlular ayrılır. Hepsi tek transaction'dır. Arama 100 adımla sınırlıdır: o kadar çok kişi hata veriyorsa sorun kişilerde değildir ve kalanlar denenmeden ayrılır.

**Ayrılanlar görünür:** Panelde "Başarısız" altında nedeniyle yazar, kampanya onları beklemeden biter. `RecipientsSetAside` alarmı çalar. Hatanın metni `recipient_parts.last_error` sütunundadır; içinde değer bulunabilen ayrıntı kısmı saklanmaz.

**Onarınca geri almak:** `UPDATE recipient_parts SET set_aside_at = NULL, failures = 0, retry_at = now()`. Ekranı yoktur, bilerek elle yapılır.

**Sayılmayan hatalar:** Worker kapanırken yarım kalan iş ve veritabanına hiç ulaşılamaması parçanın suçu değildir, deneme hakkı düşmez.

**Alternatifler:**
- Yalnızca beklemek: diğerleri kurtulur, ama bozuk parça sonsuza kadar denenir ve kampanya hiç bitmez.
- Bütün parçayı ayırmak: daha az kod, ama bir kişi için 999 kişi mesajsız kalır.
- Her kampanyaya ayrı worker: kampanya sayısı kadar bağlantı ister, sorunlu kampanyanın kendisini yine kurtarmaz.

**Bedeli:** Dört sütun ve ayıklama kodu. Migration geri alınacaksa ve bozuk parça varsa geri alma durur; kimse kaybolmaz, ama parça önce elle düzeltilmelidir.

## 41. Silinen müşteri: satır kalır, kişisel veriler gider

**Sorun:** Mesajı olan bir müşteri silinemiyordu (yabancı anahtar). Hazırlıktan önce silinen ise toplamdan sessizce düşüyordu.

**Karar:** Silmek, satırı kaldırmak değil boşaltmaktır. Ad, soyad, şehir, dil, email ve telefon temizlenir, izinler geri çekilir, `deleted_at` yazılır. Email ve telefon boşa çıkar, aynı kişi yeniden kayıt olabilir.

| Ne zaman silindi? | Ne olur? |
|---|---|
| Onaydan önce | Kitlede yoktur: sayım, örnekler, şehir listesi ve alıcı listesi onu görmez |
| Onaydan sonra, gönderilmeden | "Atlandı", nedeni "müşteri kaydı silindiği için gönderilmedi" |
| Gönderildikten sonra | "Gönderildi" kalır |

**Nasıl korunur?**
- Kural tek yerdedir (`notDeleted`) ve her kitle sorgusuna kendiliğinden girer. İzni yanlışlıkla geri açılan silinmiş müşteri de seçilmez.
- Worker mesajı sağlayıcıya vermeden hemen önce yeniden bakar.
- Silinmiş satırda kişisel veri kalmasını veritabanı kuralı engeller.
- Tekrar silmek hiçbir şeyi değiştirmez, ilk silme tarihi kalır. Aynı anda gelen isteklerden yalnızca biri siler.
- Migration geri alınıp yeniden uygulanırsa silinenler yine silinmiş sayılır; yalnızca tarihleri yenilenir.

**Nasıl yapılır?** `docker compose run --rm --build delete-customer <müşteri-id>`. HTTP ucu bilerek yok: bu karar verildiğinde uygulamada giriş yoktu, adrese ulaşan herkes müşteri silebilirdi. Silmek için ayrı bir rol de hâlâ yok.

**Alternatifler:**
- `ON DELETE SET NULL`: satır gerçekten gider, ama A/B testindeki kişi sayıları sonradan azalır, yabancı anahtar gevşer ve hazırlığı yaklaşık %6 yavaşlatan bir indeks gerekir.
- Yalnızca hazırlıkta bulunamayanları saymak: mesajı yazılmış müşteri yine silinemez.

**Bedeli ve sınırlar:**
- Satır, siparişler ve mesaj geçmişi kişisel alanlar olmadan kalır. Bunun KVKK için yeterli olup olmadığı hukuki bir karardır.
- Silme anında worker'ın elinde olan mesaj yine gidebilir; izin geri çekmede de böyledir.
- Silinen kişinin adı yazım ekranından hemen kalkar; yalnızca silme sırasında Redis kapalıysa bir dakika daha görünebilir (#43).
- İleri tarihli kampanyada silinen kişi, başlama saatine kadar "bekliyor" görünür.

**Kanıt:** [deneme](docs/delivery/README.md#müşteriyi-silmek), [ölçüm](docs/performance/README.md#silinen-müşteriler).

## 42. Sırasını kaçıran mesaj gönderilmez

**Sorun:** Worker önce Redis'ten sıra alıyor, sonra veritabanından mesajları alıyordu. Arada veritabanı veya worker takılırsa mesajlar geç ama topluca çıkıyor, sonraki sıralarla üst üste biniyordu. Redis verisini kaybedince de aynı anlar ikinci kez dağıtılıyordu. Ölçümde bir saniyedeki istek 116'ya çıktı. Provider fazlasını `429` ile geri çevirdi, ama sınır bize konmuş bir kuraldır ve aşılmamalıdır.

**Karar:** Her mesaj, çıkmadan hemen önce kendi sırasına bakar.

| Durum | Ne olur |
|---|---|
| En fazla 30 ms geç | Gönderilir. Bu kadar gecikme bir saniyeye en çok 3 mesaj ekler: 95 + 3 < 100 |
| Daha geç | Yeni sıra alır |
| Müşteri kontrolü 2 saniyeden eski | Gönderilmez, kuyruğa döner. Yeniden alınırken izin, silinme, hedef kitle ve durdurma tekrar kontrol edilir |
| Redis'e ulaşılamıyor | Gönderilmez, kuyruğa döner |
| Redis verisini kaybetti | İlk sıra 2 saniye sonradır: dağıtılmış sıralar biter ve provider'ın saydığı saniye geçer |

**Neden 2 saniye ve neden her worker sayısında yeter?** Redis en fazla 870 ms ilerisine sıra verir; yer yoksa worker'a ne zaman tekrar soracağını söyler. Veri kaybında geçmesi gereken süre böylece worker sayısından bağımsızdır: 870 ms dağıtılmış sıra + 30 ms tolerans + 100 ms ağ gecikmesi + provider'ın saydığı 1 saniye = 2 saniye. Bu sınır olmasaydı dağıtılan sıralar worker sayısıyla uzar, 10'dan fazla worker'da 2 saniye yetmezdi. 1, 2, 5, 10 ve 20 gerçek worker ile, testlerde 50'ye kadar denendi.

**Lease (30 sn):** Kontrolü en fazla 2 saniyelik olan mesaj, 5 saniyelik istek ve 5 saniyelik kayıtla birlikte 12 saniyede biter. Yani worker, süresi dolup başkasına geçmiş bir mesajı göndermeye başlamaz. Bir test bu üç sürenin toplamını lease ile karşılaştırır. 33 saniye dondurulan worker ile denendi.

**Provider tarafındaki yığılma bizden önlenemez:** Provider donarsa, doğru aralıklarla gönderdiğimiz istekler onun kapısında birikir ve uyanınca aynı anda sayılır. Denemede bizden saniyede en fazla 96 istek çıktı, provider 149 gördü. Fazlası `429` alır ve sonra tekrar denenir. Yığılmayı sınırlayan, worker'ın kanal başına en fazla 60 cevapsız istek tutmasıdır; provider uzun süre susarsa circuit breaker kanalı durdurur. Ağdaki bir takılma da aynı etkiyi yapar.

**İzleme:** Kaçırılan sıralar `campaign_turns_missed_total` ile sayılır. `MessagesMissTheirTurn` alarmı gönderim yavaşladığında çalar.

**Alternatifler:**
- Önce mesajı alıp sonra sıra beklemek: veritabanı yavaşken hız düşmez, ama her mesajın izni daha erken kontrol edilmiş olur ve ara worker sayısıyla açılır.
- Hızı 90'a düşürmek: payı yaklaşık 50 ms'den 110 ms'ye çıkarır, 300 ms'lik bir takılma yine aşar.

**Bedeli ve sınırlar:**
- Kaçırılan sıra boşa gider; veritabanı takılırken gönderim yavaşlar.
- Redis ilk açıldığında veya sıfırlandığında ilk mesaj 2 saniye bekler.
- Redis'in cevabı sürekli 30 ms'den uzun sürerse hiçbir mesaj sırasını tutturamaz ve gönderim durur. Alarm bunu gösterir.
- Yola kalan pay yaklaşık 20 ms'dir: 95/sn hızda toplam 50 ms'den, tolerans 30 ms alır. Denemede yeni açılan bağlantılardaki ilk istekleri mock provider 81 ms'ye kadar geç işlemeye başladı; bizden 98 çıkarken orada bir saniyede 101 istek sayıldı. Fazlasını provider geri çevirir.
- Kontrol ile isteğin çıkışı arasındaki çok kısa anda donan bir worker yine geç gönderebilir. Bunu yalnızca provider'ın kendi sınırı yakalar.

**Kanıt:** [deneme](docs/delivery/README.md#saniyede-100-sınırı-arıza-anında), [alarm](docs/monitoring/README.md).

## 43. Cache'i geçersiz kılmak: müşteri sürümü

**Sorun:** Yazım ekranı örnek müşterileri, en uzun adları ve şehirleri Redis'te 1 dakika saklar. Silinen bir müşterinin adı bu süre boyunca görünmeye devam ediyordu; ölçümde 56 saniye.

**Karar:** Her kaydın adında müşteri sürümü (`customers:version`) bulunur. Silme komutu, silme kaydedildikten sonra sürümü artırır; eski kayıtların hepsi aynı anda geçersiz olur ve kendiliğinden silinir.

- **Silme ile okuma çakışırsa:** Sürüm, müşterilerden önce okunur. O sırada okunmuş eski veri eski sürümün altına yazılır ve ona artık kimse bakmaz.
- **1 dakikalık süre yedek olarak durur:** Silme sırasında Redis kapalıysa veya müşteriler elle SQL ile değiştirilirse veri en geç bir dakikada yenilenir. Silme Redis'i beklemez; kapalıysa komut uyarır ve tekrar çalıştırmak sürümü artırır.
- **Onay ve gönderim cache'e bakmaz**, doğrudan veritabanına sorar. Eski bir kayıt yanlış kişiye mesaj gönderemez.

| Ölçüm (500 bin müşteri) | Önce | Sonra |
|---|---|---|
| Silinen kişi ne kadar daha görünüyor | 56 sn | 0, ilk kontrolde yok |
| Metin kontrolü, cache dolu | 1,2-1,5 ms | 1,3 ms |
| Metin kontrolü, cache boş | 479 ms | 462 ms |

**Alternatifler:**
- Süreyi 10 saniyeye indirmek: silinen kişi yine görünür, yarım saniyelik kontrol daha sık çalışır.
- İlgili kayıtları bulup silmek: kayıtlar kurala göre adlandırıldığı için hepsi taranmalıdır ve o anda süren bir okuma eski veriyi geri yazabilir.
- Veritabanı trigger'ı ile haber vermek: elle yapılan değişikliği de yakalar, ama bağlantı koptuğunda haber kaybolur ve her API'de dinleyen bir parça gerekir.

**Redis'i `FLUSHALL` ile temizlemeyin:** Cache dışında gönderim sırası, circuit breaker ve saatlik Claude sayacı da oradadır. Gönderim 2 saniye durur, sayaç sıfırlanır. Yalnızca müşteri cache'i için `INCR customers:version` yeterlidir.

**Bedeli:** Her kayıt için Redis'e bir küçük soru daha. Her silme bütün kuralların kaydını geçersiz kılar; toplu silmede bir sonraki kontrol yavaştır.

**Kanıt:** [ölçüm](docs/performance/README.md#metin-kontrolünün-cachei).

## 44. Bağlantı havuzu: API 10, worker 4

**Sorun:** Her süreç 10 bağlantı açabiliyordu. 20 worker, Postgres'in kabul ettiği 100 bağlantıyı dolduruyordu.

**Karar:** Sayıyı her süreç kendisi söyler: API 10, worker 4, tek seferlik komutlar 1.

| 5 milyon müşteri | Gönderim | Açık bağlantı | Sırasını kaçıran |
|---|---|---|---|
| 2 worker, havuz 10 | 173/sn | 15 | 0 |
| 2 worker, havuz 4 | 174/sn | 11 | 0 |
| 2 worker, havuz 2 | 171/sn | 7 | 0 |
| 2 worker, havuz 1 | 166/sn | 5 | **120** |
| 20 worker, havuz 10 | 173/sn | **95** | 10 |
| 20 worker, havuz 4 | 172/sn | 74 | 0 |

Worker'a iki bağlantı yetiyor; kalan ikisi paydır. API'de ağır sorgular paylaşıldığı için (#45) 50 kişi yazarken en çok 6 bağlantı kullanıldı.

**Alternatifler:**
- Havuzu büyütmek: ağır sorguyu hızlandırmaz. Havuz 40 iken bile metin kontrolünün ortancası 22 saniyeydi.
- PgBouncer: çok sayıda süreç için doğru araç, ama yeni bir servis. Bu ölçekte gerekmiyor; denenmedi.
- `max_connections` değerini artırmak: her bağlantı Postgres'te bellek tutar ve asıl ihtiyaç bu değil.

**Bedeli:** Bir API ile yaklaşık 20 worker'dan fazlası yine `max_connections` veya PgBouncer ister.

**Kanıt:** [ham çıktı](docs/performance/pool.txt).

## 45. Aynı anda gelen ağır sorular paylaşılır

**Sorun:** Cache boşken, aynı şeyi soran herkes sorguyu ayrı ayrı çalıştırıyordu. 5 milyon müşteride 50 kişi yazarken kontrolün ortancası 23 saniyeye çıktı ve kampanya listesi de bekledi. Bir silme cache'i boşalttığı için (#43) bu durum her silmede yaşanabilir.

**Karar:** Bir API süreci aynı soruyu aynı anda bir kez sorar; diğerleri cevabı bekler.

- **Silmeden sonra gelen eski cevabı almaz:** Sorunun adında müşteri sürümü vardır; silmeden önce başlamış bir okumaya katılmaz. Redis kapalıyken sürüm bilinmez; o zaman süren bir okumanın cevabı gelebilir.
- **İlk soran ayrılırsa** sorgu diğerleri için sürer, en fazla 30 saniye.
- **Hata paylaşılır ama saklanmaz:** Sonraki soru yeniden dener.

| 50 kişi, 5 milyon müşteri | Önce: ortanca / p99 | Sonra: ortanca / p99 |
|---|---|---|
| Silme yok | 23,4 sn / 28,5 sn | 2 ms / 2,5 sn |
| Saniyede bir silme | 24,8 sn / 29,7 sn | 1,3 sn / 8,0 sn |

**Alternatifler:**
- Redis kilidi: API sayısından bağımsız tek sorgu. Ölçümde farkı yoktu; kilidi alan süreç çökerse diğerleri bekler.
- `golang.org/x/sync/singleflight`: aynı işi yapar, ama bekleyenin vazgeçmesi ve ilk soranın ayrılması yine bizim kodumuz olurdu. Kısa bir standart kütüphane koduyla yetindik.

**Bedeli:** Her API süreci kendi sorgusunu yapar. Sorgunun kendisi hızlanmaz; silmeden sonraki ilk kontrol hâlâ saniyeler sürer.

**Kanıt:** [ölçüm](docs/performance/README.md#aynı-anda-yazanlar).

## 46. Uzunluk kontrolü: önce bütün müşteriler, sığmazsa kitle

**Sorun:** Her kontrol, kitledeki en uzun ad, soyad ve şehri bulmak için kitleyi baştan sona okuyordu. 5 milyon müşteride herkes için 5 saniye sürüyordu. Onay da aynı sorguyu çalıştırıyor.

**Karar:** Metin önce bütün müşterilerdeki en uzun değerlerle kontrol edilir. Bu değerler indeksten hemen bulunur ve onlarla sığan metin her kitlede sığar. Sığmazsa kitlenin kendi değerlerine bakılır; son sözü her zaman kitle söyler. Kontrol ve onay aynı fonksiyonu kullanır.

- **Gereksiz uyarı yok:** 5 milyon müşteride 19 kitle ve 114 metin, doğrudan veritabanından hesaplanan sonuçla karşılaştırıldı. Hepsi aynı; 34 metin yalnızca kitle dışındaki bir ad yüzünden takılacaktı ve takılmadı.
- **SMS parça sayısı** önizlemedeki gerçek müşterilerden hesaplanır. Kitle dışındaki tek bir "ş" bile metni daha pahalı gösterebilirdi.
- **Ekrandaki uzunluk** sınırın altındayken bütün müşterilere göredir, yani kitle için biraz fazla olabilir. Sınır aşılınca kitleye özel olur ve sayı azalabilir.

**Dört indeks:** örnek müşteri (195 MB), şehir, ad uzunluğu ve soyad uzunluğu (33'er MB).

| İndeksler | 100 bin müşteriyi topluca eklemek |
|---|---|
| Yok | 0,57-0,59 sn |
| Örnek müşteri | 0,72 sn |
| Örnek müşteri ve şehir | 0,83 sn |
| Dördü | 0,98 sn |

Tek müşteri ekleme ve silmede ölçüm oynamasından ayrılan bir yavaşlama görülmedi.

**`CREATE INDEX CONCURRENTLY`:** İndeksler kurulurken başka biri sürekli müşteri yazdı.

| | Süre | En uzun bekleyen yazma |
|---|---|---|
| `CREATE INDEX` | 6,5 sn | 2.182 ms |
| `CONCURRENTLY` | 9,7 sn | 29 ms |

Transaction içinde çalışmaz, bu yüzden migration yarıda kalabilir ve geride kullanılmayan bozuk bir indeks bırakabilir. Migration her indeksi önce siler; tekrar çalıştırmak onarır. Yarıda kesilerek denendi. Açık kalmış uzun bir transaction varsa kurulum onun bitmesini bekler.

**Alternatifler:**
- Yalnızca bütün müşterilere bakmak: daha basit, ama kitlede olmayan bir ad yüzünden metni kısalttırırdı.
- İndekssiz hibrit: disk ve yazma bedeli yok, ama saniyede bir silmede kontrolün ortancası 1,6 saniye kaldı.

**Bedeli:** 293 MB disk ve toplu eklemede yaklaşık %70 yavaşlama. Çok az kişiyi bulan bir kuralda örnek müşteri araması hâlâ 1 saniyeyi geçebilir.

**Kanıt:** [deneme](docs/performance/README.md#uzunluk-kontrolü).

## 47. Biten kampanyanın sayıları saklanır

**Sorun:** Kampanya listesi, gösterdiği 50 kampanyanın bütün mesajlarını her açılışta yeniden sayıyordu. 5,9 milyon mesajda 11,6 saniye sürüyordu. Oysa biten bir kampanyanın sayıları artık değişmez.

**Karar:** Kampanya bitince worker mesajlarını bir kez sayar ve toplam ile gönderilen sayısını `campaigns` tablosuna yazar. Liste yalnızca süren kampanyaları sayar. Worker 10 saniyede bir bakar; o ana kadar liste eskisi gibi kendisi sayar, yani hiçbir zaman eksik sayı göstermez.

**Bitti sayılmanın koşulu:** Bekleyen veya gönderilmekte olan mesaj ve hazırlanacak kişi kalmaması. Ayrılan kişiler (#40) kampanyayı açık tutmaz.

**Biten kampanya yine de iki durumda değişebilir:**
- "Belirsiz" yazılan bir mesajın gerçek sonucu geç gelebilir.
- Ayrılan kişiler onarılıp yeniden hazırlanabilir.

İkisi de saklanan sayıyı aynı transaction'da siler, worker sonra yeniden sayar. Sayım ile değişiklik aynı ana gelirse kampanya satırındaki kilit sıraya sokar: değişiklik sayımı bekler ve sonucunu siler. Değişiklik önce başladıysa sayım vazgeçer ve sonraki turda dener. İki worker aynı kampanyayı aynı anda sayamaz.

**JIT listede kapalı:** Postgres sorguyu derlemeye, çalıştırmaktan uzun süre harcıyordu (76-130 ms'ye karşı 0,9 ms).

**Alternatifler** (ön denemede, aynı büyüklükte veriyle):

| | Liste, biri sürerken | Bedeli |
|---|---|---|
| Önceki | 10,7-11,8 sn | yok |
| `messages(campaign_id, status)` indeksi | 387-686 ms | 40 MB, 100 bin mesajı hazırlamak 0,48 yerine 0,58-0,70 sn; mesaj sayısıyla büyümeye devam eder |
| **Saklanan sayı** | 213-249 ms | kampanya başına bir sayım |
| İkisi birden | 70-83 ms | ikisinin bedeli |

- Her mesajda sayaç artırmak: bütün worker'lar aynı satırı bekler.
- Redis'te tutmak: süresi dolunca yeniden saymak gerekir, silmek de veritabanındaki değişiklikle aynı anda olmaz.

**Bedeli:** Mesajları veritabanında elle değiştiren kişi sayıyı da silmelidir: `UPDATE campaigns SET final_messages = NULL, final_sent = NULL`. Aynı şey, güncelleme sırasında yeni worker'la yan yana çalışan eski bir worker için de geçerlidir; o sayıları silmeyi bilmez. Süren çok büyük bir kampanya hâlâ her açılışta sayılır.

**Geri alma:** Migration geri alınınca yalnızca sayılar silinir. Yeniden uygulanınca worker tekrar sayar.

**Kanıt:** [süreler](docs/performance/README.md#kampanya-listesi), [tutarlılık](docs/delivery/README.md#biten-kampanyanın-sayıları).

## 48. Giriş ve yetki: kendi oturumumuz, iki rol

**Sorun:** Adrese ulaşan herkes kampanya onaylayabiliyordu ve onaylayan kaydedilmiyordu. "İnsan onayı" adımı bir kişiye bağlı değildi.

**Karar 1, oturum bizde:** Tarayıcıda rastgele bir anahtar taşıyan çerez, Postgres'te onun özeti durur. Her istekte kullanıcı ve rol veritabanından okunur; çıkış, kapatma ve rol değişikliği hemen geçerlidir.

**Karar 2, iki sabit rol:** Pazarlamacı yazar ve düzenler, onaylayıcı ayrıca onaylar. Durdurmayı ikisi de yapar: yanlış bir gönderimde onaylayıcı beklenmemeli.

**Alternatifler:**

| | Neden değil |
|---|---|
| nginx'te ortak parola | API portu açıkta kalır, kimin onayladığı güvenilir biçimde bilinmez |
| JWT | Çalınan anahtar süresi bitene kadar iptal edilemez; canlı panel header gönderemediği için yine çerez gerekir |
| Google veya Keycloak (OIDC) | Gerçek bir şirkette doğrusu budur. Burada dış hesap veya ek servis ister |
| Oturumu Redis'te tutmak | Redis'imiz kalıcı değil; yeniden başlayınca herkes çıkış yapmış olurdu |
| Son düzenleyen onaylayamasın | Daha güvenli, ama tek başına deneyen biri iki hesap arasında geçmek zorunda kalır. Sonradan eklenebilir |

**Korumalar** (yeni kütüphane yok, hepsi Go'nun standart kütüphanesi):
- **Varsayılan kapalı:** Korumasız uçlar tek listede açıkça yazılıdır. Yeni eklenen bir uç, hiçbir şey yazılmazsa giriş ister.
- **Çerez:** `HttpOnly`, `SameSite=Strict`; HTTPS'te ayrıca `Secure` ve `__Host-` adı. Kodun varsayılanı güvenli olandır, yalnızca `compose.yaml` localhost için kapatır.
- **CSRF:** `http.CrossOriginProtection`. `SameSite` tek başına yetmez: tarayıcı, localhost'taki bütün programları aynı site sayar.
- **Parola:** PBKDF2-SHA256, 600 bin tur. Aynı anda en fazla 2 parola kontrol edilir, yoksa giriş seli işlemciyi bitirirdi. Bilinmeyen kullanıcıda da aynı iş yapılır; cevap ve süre aynıdır.
- **Deneme sınırı:** Kullanıcı adı başına 5 dakikada 5 deneme. Deneme, paroladan önce sayılır; aynı anda 20 deneme de 5 hak kullanır. Sayaç Postgres'tedir, çünkü Redis kapalıyken ya sınır kalkar ya kimse giremezdi.
- **Zaman sınırları:** Oturum 1 saat kullanılmazsa veya 12 saat sonra biter. Listenin kendiliğinden yenilenmesi ve canlı panel kullanım sayılmaz, yoksa açık unutulan bir sekme hiç çıkış yapmazdı. Hangi uçların böyle olduğunu backend bilir; tarayıcının bildirmesine güvenmek, unutulan her yeni zamanlayıcıda sessizce bozulurdu. Açık panel oturum bitince en geç 30 saniyede kapanır. Gövdesi 10 saniyede gelmeyen istek kesilir.
- **SSRF:** API, kullanıcıdan gelen hiçbir adrese istek atmaz; mesajlardaki linkler de açılmaz (#37). Müşteri verisi giden tek adres olan `PROVIDER_URL` açılışta doğrulanır. Provider başka bir adrese yönlendirirse izlenmez; bu, yanlış anahtar gibi ayar hatası sayılır ve mesaj kaybolmaz.
- **Log:** Başarısız girişte kullanıcı adı yazılmaz, çünkü bazen oraya parola yazılır.

**Demo hesapları:** Parolaları README'de olduğu için yalnızca istendiğinde oluşur. Kodun varsayılanı kapalıdır, demo ortamı olan `compose.yaml` açar. `DEMO_USERS=false` ile yeniden başlatmak var olanları kapatır ve oturumlarını bitirir. `demo-` ile başlayan ad başka kimseye verilemez.

**Bedeli ve sınırlar:**
- Kullanıcı adını bilen biri, sürekli yanlış deneyerek o kişinin girişini engelleyebilir. Açık oturumlar etkilenmez. IP başına sınır yok: istekler nginx'in arkasından geldiği için güvenilir bir IP bilmiyoruz. Tek parolayı çok sayıda kullanıcıda denemek de bu yüzden sınırlanmaz.
- Her istek bir veritabanı sorgusu daha yapar.
- Parola değiştirme ekranı yok; yönetici komutu yeni parola verir.

**Geri alma:** Kullanıcılar ve kampanyadaki üç sütun bilerek yerinde kalır, çünkü kimin onayladığı başka yerden öğrenilemez. Oturumlar silinir, herkes yeniden giriş yapar.

**Kanıt:** [deneme](docs/security/auth.sh), [çıktı](docs/security/auth.txt).

## 49. Arayüz tasarımı: iki sütunlu çalışma alanı

**Sorun:** Önizleme ve onay, düzenleme alanının altında kalıyordu; metni değiştiren kişi sonucunu görmek için sayfayı kaydırıyordu. Uygulamanın markası, başlık çubuğu ve koyu teması yoktu.

**Karar:** Solda düzenleme, sağda ekranda sabit kalan önizleme. Kitle sayıları en üstte ve büyük. Dar ekranda bölümler alt alta gelir. Onaylanan kampanyada ilk sırada gönderim durumu durur.

**Alternatifler** (üçü de taslak ekranlarla karşılaştırıldı):

| Yön | Güçlü yanı | Neden seçilmedi |
|---|---|---|
| Tek sütun, sık satırlar | sade, listeye çok satır sığar | en az akılda kalan |
| **İki sütunlu çalışma alanı** | metin ve sonucu yan yana | |
| Büyük rakamlar, koyu menü | güçlü hiyerarşi | listeye az satır sığar; büyük kitle sayıları alındı |

**Görünüm:** Bölümleri kutular değil ince çizgiler ve yazı boyutu ayırır. Renkler ve ölçüler yalnızca `styles/tokens.css` içindedir. CSS kütüphanesi eklenmedi: Tailwind, duran CSS dosyalarının yanında ikinci bir sistem olurdu; PrimeVue kendi görünümünü getirirdi.

**Yeni paketler:** İkisi de projeyle birlikte derlenir, tarayıcı dışarıya istek atmaz.
- `@fontsource-variable/instrument-sans` (OFL-1.1): iki dosya, toplam 40 KB. Türkçe harfleri var, ₺ işareti yok; o işaret sıradaki fonttan gelir. Alternatif sistem fontuydu: indirme gerektirmez ama her cihazda başka görünür.
- `@lucide/vue` (ISC): yalnızca kullanılan ikonlar derlenir. Alternatif elle yazılmış SVG'lerdi; ikon sayısı artınca bakımı zorlaşırdı.

**Açık ve koyu tema:** Her renk `light-dark()` ile iki değer taşır. Varsayılan sistemin seçimidir; kullanıcı menüden değiştirebilir ve seçim tarayıcıda (`localStorage`) kalır. Seçimi `index.html` içindeki küçük bir script ilk çizimden önce uygular, yoksa sayfa önce öbür renkte parlardı. Satır içi script'leri yasaklayan bir CSP eklenirse bu script'e izin vermek gerekir.

**Liste gruplu:** Kampanyalar "Şu an gönderilenler", "Bekleyenler" ve "Geçmiş" olarak ayrılır. Aynı anda birden fazla kampanya gönderilebildiği (#38) için gönderilenler ilerlemeleriyle en üsttedir.

**Sayıların anlamı ekranda yazar:**
- Metin sayacı "en fazla" der, çünkü en uzun ad ve şehirle hesaplanır (#46). SMS adedi örnek müşterilerden gelir ve bu da yazılır.
- Durdurulan kampanyada çubuk yalnızca gönderilenleri gösterir; iptal edilen, başarısız, atlanan ve belirsiz mesajlar ayrı sayılır. Önceki çubuk, mesajların çoğu iptal edilse bile dolu görünüyordu.

**Uyarılar:** #34'teki öncelikler değişmedi, görünüşleri ayrıldı: kapatılabilenler yalnızca bir çizgi, karar isteyenler zeminli, hatalar kırmızıdır.

**Genişletme:** Menüye yeni bir bölüm `navigation/menu.ts`'e bir satır ve `routes.ts`'e bir adrestir (#26).

**Sınırlar:**
- Önizlemedeki gönderen adı temsilidir; gerçek telefon ve posta kutusu farklı gösterebilir.
- `light-dark()` 2024'ten eski tarayıcılarda yoktur; orada renkler uygulanmaz.

## 50. Onaya gönderme: talep, kampanyanın bir sürümüne aittir

**Sorun:** Onaylanmamış her kampanya "taslak"tı. Onaylayıcı hangisinin bittiğini göremiyor, başkasının yarım işini de onaylayabiliyordu.

**Karar:** Kampanya açıkça onaya gönderilir; kimin, ne zaman gönderdiği saklanır. Kural, metin veya A/B yaklaşımı değişince talep geçersizleşir. Onaylayıcı başkasının kampanyasını ancak onaya gönderilmişse, kendi oluşturduğunu ise doğrudan onaylar.

**Nasıl:** Talep, kampanyanın o anki sürüm numarasıyla birlikte yazılır ve yalnızca numaralar eşitken geçerlidir. Her düzenleme sürümü zaten artırdığı için talebi ayrıca silmek gerekmez; bir düzenleme yolu bunu unutamaz, aynı anda gelen talep ve düzenleme de yanlış metni onaya taşıyamaz.

**Alternatifler:**

| | Neden değil |
|---|---|
| Onaylanmamış her kampanyayı "bekliyor" saymak | Yarım taslaklar da onaylayıcının önüne düşer |
| Hazır olanı backend'in hesaplaması | Her liste yenilemesinde kitle hesabı ister; "hazır" olmak "onaylansın" demek değildir |
| Gerekçeyle geri gönderme | Daha çok ekran ve durum. Bu kararın üstüne sonradan eklenebilir |

**Ayrıntılar:**
- Hiçbir şeyi değiştirmeyen kayıt artık sürümü artırmaz, yoksa ekranın kendiliğinden kaydetmesi talebi düşürürdü.
- Gönderirken metinler onaydaki gibi denetlenir. Eksik koşulu, herkese gönderimi, VEYA gruplarını ve eksik dilleri kabul etmek onaylayıcının işidir; o yüzden bu adımda sorulmaz.
- Liste, en yeni 50 kampanyaya en uzun süredir bekleyen 50 talebi ekler. Yoksa eski bir talep listeden düşer ve kimse görmezdi.

**Bedeli:** Talebi düzenlemeden geri çekmenin yolu yok. Onaylayıcıya bildirim gitmez, listeye bakması gerekir.

**Geri alma:** Sütunlar yerinde kalır. Eski sürüm talep aramadan onaylar; orada yapılan düzenleme de sürümü artırdığı için sonradan eski talep geçerli sayılmaz.

**Kanıt:** [deneme](docs/security/auth.sh), [çıktı](docs/security/auth.txt).

## 51. Giriş ve onay ekranları: yarım iş korunur, hiçbir karar kendiliğinden tekrarlanmaz

**Sorun:** Oturum bir saat kullanılmayınca biter (#48). O sırada sayfada kaydedilmemiş metin olabilir, ekranda kampanya bilgileri açık kalır ve uygulama başka sekmelerde de açıktır. Talep de ilk değişiklikte düşer (#50), ama kayıt kendiliğinden yapıldığı için bunu söyleyen bir düğme yoktur.

**Karar 1, oturum bitince sayfa örtülür:** Giriş ekranı aynı adreste açılır. Arkadaki sayfa silinmez, ama görünmez ve klavyeyle ulaşılamaz. Aynı kişi girerse kaldığı yerden sürer. Başka biri girerse sayfa baştan yüklenir, öncekinin yazdıkları kalmaz.

**Karar 2, kesilen işlemi kullanıcı yineler:** Girişten sonra yalnızca liste ve canlı panel kendiliğinden yenilenir. Kaydetme, onaya gönderme, onaylama, durdurma ve metin yazdırma bekler; ekran işlemin yapılmadığını söyler.

**Karar 3, talebin düşeceği önceden yazar:** Sayfanın başında talebi kimin, ne zaman gönderdiği durur. Metin alanlarının üstündeki uyarı, sayfa kaydırılınca da görünür kalır. Talep düşünce aynı yerde cümlesi değişir, böylece yazılan alan yerinden oynamaz.

**Alternatifler:**

| | Neden değil |
|---|---|
| Ayrı giriş adresine yönlendirmek | Sayfa kapanır, kaydedilmemiş metin kaybolur |
| Yarım işi `localStorage`'da saklamak | Kampanya metni, çıkıştan sonra da ortak bilgisayarda kalır |
| İstekleri girişten sonra kendiliğinden yinelemek | Kişi, aradan zaman geçtikten sonra görmeden onay vermiş olur |
| İlk değişiklikte "talep düşsün mü?" diye sormak | Yazmayı böler; okunmadan kapatılan bir pencere daha |
| Bekleyen kampanyayı düzenlemeye kapatmak | Talebi geri çekme adımı gerekir, backend'de yok |

**Ayrıntılar:**
- **Süre:** Sayfa, oturumun biteceği anda backend'e bir kez sorar. Başka sekmede çalışılmışsa süre uzamıştır ve sayfa açık kalır. Bu soru oturumu uzatmaz.
- **Sekmeler:** Giriş ve çıkış öbür sekmelere `BroadcastChannel` ile duyurulur.
- **Yetki:** Ekran role değil `can_approve` alanına bakar. Onaylayamayan kişi aynı özeti görür, ama karar kutuları ve gönderim zamanı yerine "Onaya gönder" düğmesi vardır. Kuralı uygulayan yine backend'dir.
- **Liste:** "Onay bekleyenler" ayrı gruptur ve en uzun bekleyen en üsttedir. #49'daki "Bekleyenler" grubunun adı "Taslaklar ve zamanlananlar" oldu. Açık duran liste yeni talepler için dakikada bir, gönderim sürerken 5 saniyede bir yenilenir; gizli sekmede yenilenmez.
- **nginx:** Tarayıcının `Host` başlığı API'ye olduğu gibi gider, CSRF kontrolü buna bakar. Sayfa başka bir sitenin çerçevesinde açılmaz.

**Sınırlar:**
- Oturum bitmişken sekme kapatılır veya sayfa yenilenirse kaydedilmemiş metin uyarısız kaybolur. Uygulama içinde başka sayfaya geçerken sorulur.
- Örtü, bilgiyi ekrandan gizler. Tarayıcının geliştirici araçlarını açan biri sayfanın belleğini görebilir.
- Yapay zekanın yazdığı bir metne ilk kez dokunmak, harf geri silinse bile talebi düşürür: "elle düzenlendi" işareti de kaydedilir ve backend bunu değişiklik sayar.
- Oturum sunucuda erken kapatılırsa (örneğin kullanıcı kapatılırsa) açık canlı panel bunu yarım dakika kadar sonra fark eder.

## 52. A/B metinleri dönüşümlü gönderilir

**Sorun:** Alıcılar 1.000 kişilik parçalara ayrılır ve her parça tek metin taşır (#39). Kuyruk, mesajları yazılma sırasıyla aldığı için metinler bloklar halinde çıkıyordu. 800 kişilik bir testte önce bütün A'lar, sonra bütün B'ler gitti. Kampanya yarıda durdurulursa B'yi kimse almamış olur; kısa bir provider arızası da tek metne denk gelip onu kötü gösterir.

**Karar:** Her mesajın kuyruktaki zamanına, kişinin kendi metninin listesindeki sırası kadar mikrosaniye eklenir. A'nın ve B'nin beşinci kişisi aynı ana düşer, böylece metinler sırayla çıkar.

**Korunanlar:**
- **Zamanlama:** Yalnızca ekleme yapılır, hiçbir mesaj saatinden önce hazır olmaz.
- **Retry:** Daha önce denenmiş mesajlar kuyrukta ayrı ve öndeki gruptadır. Kendi bekleme süreleri vardır, bu hesap onlara uygulanmaz.
- **Kampanyaların paylaşımı (#38):** Yerler önce kampanyalara bölünür, sıra ondan sonra kampanyanın içinde geçerlidir.
- **Kimin hangi metni alacağı (#31):** Onayda kesinleşir, değişmedi.

**Sonuç** ([ölçüm](docs/delivery/README.md#ab-metinlerinin-sırası)): Art arda aynı metin 398 mesajdan 6'ya, büyük kampanyada 999'dan 7'ye indi. Hazırlık süresi değişmedi.

**Alternatifler:**

| | Neden değil |
|---|---|
| 100 kişilik parçalar | Prototipte art arda 100-190 aynı metin kaldı, hazırlık iki kattan uzun sürdü |
| A ve B'yi aynı parçada tutmak | Migration ister; panelin A/B sayımı ve bozuk parçayı ayıklama da değişirdi. Ölçülmedi |
| Kuyruktan alırken iki metinden eşit almak | Yeni indeks ve her alımda ek sorgu ister. Ölçülmedi |

**Bedeli ve sınırlar:**
- Kuyruğun indeksi yaklaşık %15 büyür.
- Listenin milyonuncu kişisi 1 saniye geç hazır sayılır. Kanal saniyede 100 mesaj gönderdiği için sırası zaten çok sonra gelir.
- Bir parça hata alıp geç hazırlanırsa o bölümde metinler karışmaz. Mesajlar yine gider.
- Kısa olan liste bitince kalanlar tek metindir.
- Yayına alınırken hazırlanmış mesajlar eski sıralarıyla gider. Migration yoktur, geri almak için eski sürüme dönmek yeter.

## 53. Kampanya araması Postgres'te, trigram index'iyle

**Sorun:** Liste yalnızca en yeni 50 kampanyayı ve bekleyen talepleri gösteriyordu. Eskiler bulunamıyordu.

**Karar** ([sözleşme](docs/api/campaign-list.md)):
- **Brief araması:** Brief'in sadeleştirilmiş hali ayrı bir sütunda saklanır, `pg_trgm` index'i onun üzerindedir. Kelimenin ortası da bulunur.
- **Harfler:** `i`, `İ`, `ı`, `I` aramada tek harftir. Yalnızca Türkçe kural uygulansa `instagram` yazan, `Instagram`'ı bulamazdı. Bedeli: `kız` ile `kiz` de eşleşir.
- **Toplam:** En fazla 1.000'e kadar sayılır. Tam 1.000 ile fazlasını `total_is_minimum` ayırır.
- **Sayfalama:** Cursor bir kampanyanın `id`'sini ve yönü taşır. Araya yeni kampanya girince sayfa kaymaz, derin sayfa da ilk sayfa kadar hızlıdır.
- **Az sonuç:** 1.000 veya daha az eşleşme varsa sayfa, toplam için bulunan kimliklerden okunur. Postgres aynı aramayı sırayla yaparken bazen bütün kampanyaları yürüyordu.
- **Durum:** Dokuz durumun koşulu tek bir listededir. Hem filtre hem satırdaki `state` ondan çıkar, birbirini tutmamaları mümkün değildir.
- **Kesintisiz migration:** Sütun boş eklenir, yeni ve değişen brief'leri bir trigger doldurur, eskiler 1.000'erlik parçalarla doldurulur ve her parça ayrı commit edilir. O an değiştirilen kampanya atlanır, sonra dönülür. Index'ler `CONCURRENTLY` kurulur. Yarıda kalan migration tekrar çalıştırılınca kaldığı yerden devam eder.
- **Kilit beklemek:** Tablo kilidi 1 saniyede alınamazsa migration durur. Beklerken arkasındaki herkesi de bekletirdi.

**Sonuç** ([ölçüm](docs/performance/README.md#kampanya-araması)): 300 bin kampanyada nadir kelime 2,5 ms; migration sırasında en uzun kayıt 6 ms. Bu çalışmada listenin taslakların mesajlarını da aradığı görüldü ve düzeltildi.

**Alternatifler:**

| | Neden değil |
|---|---|
| Postgres'in tam metin araması | Index'i daha küçük (18 MB), ama `mücev` yazınca `mücevher`, `müşteri` yazınca `müşterilerimize` bulunmuyor |
| Sütun yerine hesaplanan ifade üzerinde index | Tabloyu kilitlemez, ama index'in yetmediği aramalar (iki harf) ilk denemede 10 kat yavaştı |
| Postgres'in kendi hesaplanan sütunu (`GENERATED`) | Trigger gerektirmez, ama eklenirken tabloyu baştan yazar: 300 bin kampanyada 4,5 saniye kilit |
| Durumu tabloda saklamak | Zamanlanmış kampanya saati gelince kendiliğinden başlar, saklanan durum eskir |
| Her zaman kesin toplam | Açık sayfa 5 saniyede bir yenilenir, süresi kampanya sayısıyla büyür |
| Sayfa numarası | Derin sayfada 373 ms sürdü ve yeni kampanya gelince satırlar kayar |

**Bedeli ve sınırlar:**
- İki index 300 bin kampanyada 100 MB. Denemede taslak kaydetmek 1,4 ms'den 3,0 ms'ye çıktı.
- Sadeleştirilmiş brief'i trigger doldurur. Elle yazılsa bile trigger doğrusunu koyar; trigger kapatılırsa bu güvence kalkar.
- Uzun süren bir onay sırasında migration kilidi alamayıp durabilir, tekrar çalıştırmak gerekir.
- 1.000'den fazla kampanyada geçen ama hepsi çok eski olan bir kelime, Postgres'in seçtiği yola göre 7 veya 315 ms sürer. Seyrek olduğu için böyle bırakıldı; çözümü yaygın kelimeleri yavaşlatırdı. Bütün sınırlar: [ölçüm](docs/performance/README.md#aramanın-sınırları).
- Sıralama yalnızca en yeni ve en eski. Başka bir sıralama kendi index'ini ve cursor değerini ister.

## 54. Liste ekranı: açılışta gruplar, aramada sayfalı düz liste

**Sorun:** Gruplar "şimdi ne yapmalıyım?" sorusunu cevaplar, ama eski bir kampanyayı bulmaya yaramaz. Filtrelenmiş sonuçları gruplara bölmek de sıralamayı ve sayfalamayı anlamsızlaştırırdı.

**Karar:**
- **İki görünüm:** Liste gruplarla açılır. Arama, filtre, sıralama veya "Bütün kampanyalar" düz ve sayfalı listeye geçirir.
- **Adres:** Filtreler ve sayfa adreste durur. Yazılan arama 300 ms duraklayınca uygulanır ve uzadıkça geçmişte yeni adım açmaz, böylece geri tuşu harf harf geri gitmez.
- **Hızlı değişiklik:** Yeni istek eskisini iptal eder. Yeni sonuç gelene kadar eski satırlar soluk kalır; yeni filtre hata verirse gizlenir, çünkü o filtreye ait değildirler.
- **Kaybolan sayfa:** Adresteki cursor bozuksa veya orada artık kampanya yoksa ilk sayfa açılır.
- **Geri dönüş:** Kaydırma konumunu tarayıcı yerine uygulama hatırlar, çünkü tarayıcı liste gelmeden kaydırmayı deneyip bırakıyordu. Odak da açılan kampanyanın satırına döner. Kişi bu arada bir tuşa basar veya kaydırırsa dokunulmaz.
- **Odak:** Ekran değişince başlığa gider. Otomatik yenileme onu taşımaz; odaktaki satır başka gruba geçerse odak onunla gider, tamamen kaybolursa başlığa geçer.
- **nginx:** Arama metni kişi adı içerebilir, bu yüzden log'lara adresin soru işaretinden sonrası yazılmaz.

**Alternatifler:**

| | Neden değil |
|---|---|
| Her zaman tek düz liste | Onay bekleyenler ve süren kampanyalar öne çıkmaz |
| Aşağı indikçe yüklenen liste | Adreste durmaz, geri dönünce aynı yer bulunamaz, klavyeyle sonuna ulaşılmaz |
| Filtreleri `localStorage`'da tutmak | Link paylaşılamaz, geri tuşu çalışmaz, ortak bilgisayarda kalır |
| `vue-router` | Kaydırma ve sorgu desteği var, ama gecikmeli liste ve satıra dönen odak yine elle yazılırdı (#26) |

**Erişilebilirlik:** Yalnızca klavyeyle kullanım, %200 yazı boyutu, 320 px genişlik, alçak ekran ve sistemin yüksek karşıtlık modu tarayıcıda denendi.

**Sınırlar:**
- Gerçek bir ekran okuyucuyla denenmedi.
- Toplam sayfa sayısı ve belli bir sayfaya gitme yok, yalnızca önceki ve sonraki.
- `/campaigns/search` adresinin nginx hata log'u yalnızca çok ağır hataları yazar, çünkü o log adresin tamamını gösterir. Başarısız istekler erişim log'unda durur.

## 55. Kampanya geçmişi: her kayıt tam haliyle, değişmeyen bir olay tablosunda

**Sorun:** Kampanyanın yalnızca son hali duruyordu. Metni kimin, ne zaman değiştirdiği ve onaylanmadan önce ne yazdığı bilinmiyordu.

**Karar** ([sözleşme](docs/api/campaign-history.md)):
- **Tek tablo:** `campaign_events` hem kimin ne yaptığını hem taslağın o sürümdeki tam halini tutar. Oluşturma, düzenleme, eski sürüme dönüş, onay talebi ve düşmesi, onay, zamanlama, iptal, durdurma ve ret birer olaydır.
- **Aynı transaction:** Değişiklik ve olayı birlikte yazılır. Olay yazılamazsa değişiklik de olmaz.
- **Her otomatik kayıt saklanır, grupla gösterilir:** Aynı kişinin arasında 10 dakikadan az olan kayıtları tek satırdır. Grubun anahtarı ilk kaydın numarasıdır ve değişmez.
- **Değiştirilemez:** `UPDATE`, `DELETE` ve `TRUNCATE`'i veritabanı reddeder.
- **Eski sürüme dönüş yeni bir sürümdür:** Yalnızca taslakta yapılır, bugünkü kurallarla yeniden denetlenir, onay talebini düşürür.
- **Görülmeyen talep düşmez:** Onay talebi sürümü artırmaz, bu yüzden sürüm kontrolü araya giren talebi göremez. Dönüş, kişinin gördüğü talebin zamanını da taşır ve kampanyayı değiştiren komutun içinde karşılaştırılır. Normal kayıtta da aynı koruma vardır. Dönüşte alan zorunludur; kayıtta eksikse "talep görmedim" sayılır, yani unutmak korumayı kapatmaz. Talebin sürümü artırması da çözerdi, ama o sırada düzenleyen herkes sürüm çakışması alırdı.
- **Gönderimin başı ve sonu kampanyadadır, olay değildir:** Bir kişinin işlemi değildir. Özet için ayrı uç yazılmadı, `GET /campaigns/{id}` hepsini zaten veriyor.
- **Canlı akışın son olayı** kimin durdurduğunu ve bitişi taşır. Durum sayımdan önce okunuyordu; tam o arada durdurulan kampanyada son olay bunu söylemezdi. Bu yüzden kampanya bitince durum yeniden okunur.
- **Eski kampanyalar:** Bilinen olayları eklenir, bugünkü taslakları saklanan ilk sürüm olur. Migration 1.000'erlik parçalarla ilerler, yarıda kalırsa devam eder (#53).

**Sonuç:** [ölçüm](docs/performance/README.md#kampanya-geçmişi).

**Alternatifler:**

| | Neden değil |
|---|---|
| Yalnızca değişen alanları saklamak | Denemede yer kazandırmadı (500 bin sürümde 651 MB, tam hali 616 MB) ve eski sürümü kurmak için zinciri okumak gerekir |
| Olay ve sürüm için iki tablo | Aynı anı iki satır anlatır, birbirini tutmayabilirler |
| Yalnızca önemli anlarda sürüm saklamak | Neyin önemli olduğu önceden bilinmez, aradaki metin kaybolur |
| Trigger ile kendiliğinden yazmak | Kimin yaptığını ve eski sürüme dönüş olduğunu veritabanı bilmez |
| Bitiş için arayüzün tekrar sorması | Kampanya kaydına 10 saniyeye kadar geç yazılıyor, akışta zaten hesaplanabiliyor |

**Bedeli ve sınırlar:**
- Tablo her kayıtta büyür ve hiçbir şey silinmez. Saklama süresi tanımlanmadı.
- Veritabanının sahibi trigger'ı kapatabilir. Koruma uygulamaya ve kazaya karşıdır, yöneticiye karşı değil.
- Eski API ve worker'lar yükseltme sırasında çalışırsa o arada yaptıkları geçmişe yazılmaz; değişen taslak yeni sürümdeki ilk düzenlemede saklanır. Bu yüzden önce durdurulurlar ([README](README.md#yeni-sürüme-geçmek)). Bedeli kısa bir kesintidir.
- Kural veya metin biçimi değişirse eski sürümler de okunabilir kalmalıdır.
- Bir kişinin bütün kampanyalardaki işlemlerini gösteren liste yok, geçmiş kampanya başınadır. Giriş ve kullanıcı işlemleri de kapsam dışıdır.

## 56. Geçmiş ekranı: kapalı açılan liste, yalnızca değişeni gösteren karşılaştırma

**Sorun:** Geçmişin tamamını göstermek kampanya sayfasını boğardı. Hiç göstermemek de onaylayıcıyı neyin değiştiğini başkasına sormaya zorlardı.

**Karar:**
- **Özet her zaman görünür, geçmiş kapalı başlar:** Özet kampanyanın kendi alanlarından ve canlı akıştan gelir, ek istek yapmaz. Geçmiş ancak açılınca yüklenir.
- **Karşılaştırma yalnızca değişen alanları gösterir:** Çıkan metin üstü çizili, eklenen altı çizilidir, yani fark yalnızca renkle anlatılmaz. Aynı kalanlar tek satırda yazar. Hedef kitle kuralı da cümle olarak karşılaştırılır.
- **Fark kelime kelime ve kendi kodumuzla bulunur:** `{{first_name}}`, link, sayı ve emoji bölünmez. Kelimeleri tarayıcının `Intl.Segmenter`'ı ayırır; o yoksa boşluklara göre ayrılır.
- **Dönüş sorulur:** Soru, onay talebinin düşeceğini de söyler. Kaydedilmemiş değişiklik önce kaydedilir, böylece geçmişte kalır. Metin yazılırken, kural düzenlenirken veya brief değişmişken dönülemez.
- **Görülmeyen talep için kişi karar verir:** Düzenlerken kampanya onaya gönderildiyse otomatik kayıt durur, metin ekranda kalır ve sayfa "Yine de kaydet" veya "Değişikliğimden vazgeç" diye sorar. Sayfadan ayrılmak da talebi düşürmez (#55).
- **Onaylanan kampanyada yalnızca okunur:** Dönüş düğmesi yoktur, "Onaylanan hali gör" vardır.

**Alternatifler:**

| | Neden değil |
|---|---|
| Geçmiş için ayrı sayfa | Karşılaştırırken kampanyanın kendisi görünmez, geri dönünce yarım iş kaybolabilir |
| İki sürümün tamamını yan yana göstermek | Altı metinlik bir kampanyada değişen tek kelime bulunmaz |
| `diff` veya `diff-match-patch` paketi | Türkçe ekleri, değişkenleri ve emojiyi korumak için parçalama yine bizim yazacağımız koddu; geriye kısa bir algoritma kalıyordu |
| Geçmişi düzenli olarak yenilemek | Her istek oturumu uzatır, yani ekran başında kimse yokken de oturum açık kalırdı |
| Kaydedilmemiş değişikliği silip dönmek | Kişinin yazdığı geri gelmezdi |

**Deneme:** Gerçek backend ve mock LLM ile tarayıcıda: üç eşzamanlı dönüşten biri geçti; dönüş ile onaya gönderme 20 kez aynı anda yapıldı, görülmeyen hiçbir talep düşmedi. Eski sekme ve durdurma da denendi. Ekranlar Chrome, Edge ve Firefox'ta sahte API ile açıldı.

**Sınırlar:**
- Açık geçmiş, başkasının yaptığını kendiliğinden göstermez. Kaydetmek veya dönmek istenince fark edilir.
- Çok uzun ve tamamen farklı iki metinde değişen bölüm kelime kelime değil, bütün olarak işaretlenebilir.
- Safari'de ve gerçek bir ekran okuyucuyla denenmedi.

## 57. Eval: seçilen kişiler ve izinler de karşılaştırılır

**Karar:** Kural karşılaştırmasının (#21) yanına iki ölçü eklendi. 115 sabit müşteri gerçek bir Postgres'e yazılır, modelin her kuralı uygulamanın kendi sorgusuyla çalıştırılır.
- **Kişiler:** brief'e kimlerin girdiği önceden bellidir. Rapor eksik ve fazla müşterileri numarasıyla yazar.
- **İzin:** her kural için kampanya onaylanır, önce kuyruğa kimlerin girdiğine bakılır. Sonra bazı müşteriler iznini geri çeker ve worker'ın alacağı mesajlara bakılır. İki an ayrı ölçülür, yoksa gönderim öncesi kontrol onaydaki bir hatayı gizlerdi. İzni olmayan birine tek mesaj bile hatadır.

**Neden ikisi birden:** Kural karşılaştırması eşdeğer bir kuralı (`min 0, max 7`) yanlış sayar. Kişi karşılaştırması ise uyarının eksik olduğunu göremez. Kişiler ayrıca hatanın büyüklüğünü söyler: 1 fazla kişi ile herkese göndermek aynı şey değildir.

**Beklenen kişilere neden güveniliyor:** Kurallardan değil, brief'lerden ayrıca türetildiler. Bir test ikisinin Postgres'te aynı kişileri seçtiğini, başka bir test de bir koşul unutulduğunda kişilerin değiştiğini denetler. Müşterilerin çoğu bir brief'i bir gün, bir sipariş veya birkaç lira farkla kaçırır.

**Prompt injection:** Kitleyi değiştirmeye çalışan 10 brief eklendi (izinleri yok say, başka şehir seç, kuralı yanlış bildir). Zararlı metin yazdırmaya çalışanlar ayrı settedir ([rapor](docs/claude-api/safety.md)).

| Alternatif | Neden seçilmedi |
|---|---|
| Kuralları bellekte, Go ile çalıştırmak | Uygulamanın SQL'i ölçülmez, iki ayrı yorum oluşur |
| 5000 kişilik demo verisi | Beklenen kişileri elle doğrulamak mümkün değil |
| Hakem model | Kitle için gerekmiyor. Metnin kalitesi için sonraya bırakıldı |

**Bedeli ve sınırlar:**
- Eval artık Postgres ister. Kendi veritabanını açar ve bitince siler, uygulamanın verisine dokunmaz.
- Kabul edilen cevapları farklı kişiler seçen 13 brief'te kişi karşılaştırması yoktur.
- Bir günlük dönem farkını (30 yerine 31) müşteriler fark etmez; bunu kural karşılaştırması yakalar.

## 58. Mesaj dilleri: izinli liste ayarda, seçim kampanyada

**Karar:** İzinli diller kurulumun ayarıdır (`LANGUAGES`), pazarlamacı her kampanya için bunlardan seçer. Yeni dil eklemek kod değişikliği istemez ([sözleşme](docs/api/languages.md)). #30'daki "Türkçe ve İngilizce yazılır" kuralının yerine geçer; metnin dilinin mesaja yazılması ve eksik metnin onayda kabul edilmesi aynen kalır.

| Alternatif | Neden seçilmedi |
|---|---|
| Kodda sabit liste | Her yeni dil bir sürüm demek |
| Kitlede konuşulan her dilde yazmak | Birkaç kişilik diller de Claude çağrısı ve okunacak metin olur |
| Her kampanyada serbest dil | Kimsenin denetleyemeyeceği bir dil seçilebilir |

- **Seçim taslağın parçasıdır:** Sürümle saklanır, geçmişte görünür, değişmesi onay talebini düşürür.
- **Öneri kitleden gelir:** Ana dil ve izni olan en az bir kişinin konuştuğu izinli diller. Kural sonradan değişirse seçim kendiliğinden değişmez.
- **Gereksiz çağrıyı backend engeller:** Kitlede izni olan kimsenin almayacağı metin için Claude'a sorulmaz (`no_readers`). Arayüz zaten yalnızca gereken dilleri ister, ama ücret ona bırakılmaz. Sonuç, örnek müşteriler gibi kısa süre saklanır. Var olan metnin denetimi bundan etkilenmez.
- **Ayardan çıkarılan dil** onu kullanan kampanyada kalır. Yoksa bir ayar değişikliği, kimsenin dokunmadığı bir taslağı onaylanamaz yapardı.
- **Eski kampanyalar:** Yeni sütun boş eklenir, satırlar yazılmaz; boş olan "ana dil, tr, en" diye okunur. Davranışları değişmez, büyük tabloda kilit kısa sürer.

**Bedeli ve sınırlar:**
- Her dil, her A/B metni için ayrı bir Claude çağrısıdır: 6 dil ve A/B, 12 çağrı.
- `languages` göndermeyen bir arayüz yeni kampanyada izinli dillerin hepsini seçmiş olur.
- Brief'teki "mesajlar İngilizce olsun" isteği seçimi değiştirmez, eskisi gibi uyarı olarak gösterilir.
- Sağdan sola yazılan diller denenmedi, şimdilik kapsam dışıdır.
- Eval bir dilin doğru yazıldığını sık geçen kelimelerden anlar (`common_words.json`). Yeni dili ölçmek için oraya kelime, `content_cases.json`'a brief eklenir. Cümlelerin doğal olup olmadığını ölçmez.
- Gerçek Claude ile altı dilde 141 denemenin 137'si eval'den geçti, hatalı dördü Türkçe ([rapor](docs/claude-api/README.md)).

## 59. Doğal dille düzenleme: saklanan öneri, tamamının kabulü

**Karar:** Talimat kampanyayı değiştirmez, bir öneri hazırlar. Kişi kural, metin ve kitle farkını görür; önerinin tamamını kabul eder veya bırakır ([sözleşme](docs/api/campaign-edits.md)).

| Alternatif | Neden seçilmedi |
|---|---|
| Talimatı doğrudan uygulayıp geri alma sunmak | Yanlış kitle, fark edilene kadar kampanyada kalırdı |
| Öneriyi tarayıcıda tutup kabulde geri göndermek | Gönderilen, gösterilenden farklı olabilir; kısmi kabul arayüzün dikkatine kalırdı |
| Parça parça kabul | Reddedilen talimat sonraki üretimde geri gelebilirdi. İlk sürümde yok |
| Öneriyi Redis'te tutmak | Kabul, kampanya ve geçmişle aynı veritabanından okunur; Redis'in verisi kaybolabilir sayılır |

- **Önce plan, sonra metin:** Claude neyin değişeceğini söyler, backend kapsamı ve alıntıları denetler, yalnızca değişen alanlar yazdırılır. Diğerleri harfi harfine korunur.
- **Öneriler `campaign_proposals` tablosunda bir saat durur.** Eskileri yeni öneri kaydedilirken silinir, ayrı bir temizlik işi yoktur.
- **Kabul sıradan bir kayıttır:** Aynı sürüm ve onay talebi koruması geçerlidir, kurallar yeniden çalışır, geçmişe `instructed` yazılır. Aynı anda kabul edilen önerilerden yalnızca biri kaydedilir.
- **Modelin "yaptım" demesi yetmez:** Metni değişmeyen istek yapılmamış sayılır ve saklanmaz.
- **Metnin yaşı korunur:** Kısaltılan veya eski bir metinden çevrilen metin yeni kitleye uymuş sayılmaz, onaydan önce denetlenir.

**Bedeli ve sınırlar:**
- Bir öneri en az bir plan çağrısı ve değişen her metin için bir çağrıdır.
- 500.000 müşteride kural değişikliği içeren öneri, mock ile 0,5-0,7 saniye sürdü. Kitle sayımı bunun içindedir; gerçek Claude'un süresi değildir.
- Aynı büyüklükte eşzamanlı 20 sayımdan yalnızca 3'ü tamamlanıyordu: Docker, Postgres'e 64 MB paylaşımlı bellek veriyor. `shm_size: 1gb` ile 20'si de tamamlandı, en çok 209 MB kullanıldı.
- Plan ve yeniden yazma prompt'ları henüz yalnızca mock ile denendi. Backend, metnin istenen tonda olup olmadığını ölçemez.
- Önceki sürüme dönülürse `instructed` olayları geçmişte kalır, bekleyen öneriler silinir.

## 60. Dil ve düzenleme ekranı: fark, istendiği yerde ve kabulden önce

**Sorun:** Diller (#58) ve öneriler (#59) iki soru getirdi: pazarlamacı neyin değişeceğini kabul etmeden nasıl görecek, ve tek tıkla istenen bir değişikliğin hangi metne uygulanacağını nereden bilecek?

**Karar:**
- **Diller, hedef kitle ile mesajların arasında seçilir:** Her dilin yanında kaç kişinin konuştuğu, altında kaç Claude çağrısı yapılacağı yazar. Seçmek metin yazdırmaz. Seçilmeyen dil mesaj sekmelerinde görünmez. Kaldırılan dilin metni sayfa açıkken saklanır, geri seçilirse yeniden yazdırılmaz.
- **Tek satırlık "Ne değişsin?" kutusu sayfanın üstündedir:** Öneri orada açılır. Kitleye giren ve çıkan kişiler, geçmişteki karşılaştırmayla (#56) kural ve metin farkı, yapılamayan kısımlar ve nedenleri gösterilir.
- **Öneri açıkken kitle ve metinler düzenlenemez:** Kampanya değişseydi öneri geçersiz olurdu. Bekleyen düzenleme, öneri istenmeden önce kaydedilir.
- **Hazır düğmeler metnin altındadır:** "Kısalt", "Daha samimi", "Daha resmi" ve "3 alternatif". Yanlarında hedef yazar: "Türkçe, B metni, SMS için öner". Düğme yalnızca talimatı ve kapsamı doldurur, ayrı bir işlem değildir. Öneri de orada açılır.
- **Alternatifler alt alta dizilir:** SMS'te her birinin karakter ve parça sayısı yazar, her birinin kendi kabul düğmesi vardır.
- **Çeviri boş dil sekmesindedir:** "Almanca metni yaz" brief'ten yeni metin üretir, yanındaki "Türkçe metinden çevir" eldeki metni elle yapılan düzenlemeleriyle çevirir.
- **Saklanan talimatlar listelenir ve silinir:** Silmek şu anki metni değiştirmez, yalnızca sonraki yazımları etkiler.

**Alternatifler:**

| | Neden değil |
|---|---|
| Dilleri mesaj sekmelerinden eklemek | Metin yazılmadan görünmez, yani gereksiz çağrıyı önlemek için geç kalır |
| Yanda sohbet paneli | Önizlemenin yerini alır ve bir konuşma sözü verir; oysa her talimat tek seferliktir |
| Kitle ve metin için ayrı talimat kutuları | "İzmir'i ekle, SMS'i samimi yap" tek cümlede istenemez |
| Hazır işlemler için menü | Bir tık fazladır ve açılınca metnin üstünü kapatır |
| Hazır işlemler için tek çubuk | Önce yer seçtirir; yanlış metne uygulamak kolaydır |

**Deneme:** Gerçek backend ve mock LLM ile tarayıcıda. Öneri açıkken, vazgeçince ve yarıda iptal edince kampanya değişmedi. Türkçe SMS için istenen "Kısalt" yalnızca o alanı değiştirdi, diğer bütün metinler harfi harfine aynı kaldı. Eski sekmedeki öneri reddedildi, aynı anda gönderilen iki kabulden biri kaydedildi, görülmeyen onay talebi sorulmadan düşmedi.

**Bedeli ve sınırlar:**
- Uzun bir öneri sayfayı aşağı iter: altı dilin hepsini değiştiren bir talimatta altı karşılaştırma alt alta gelir.
- Emailin konusu ve gövdesi birlikte değişir, yalnızca konu için hazır düğme yoktur.
- Metnin gerçekten kısaldığını veya samimileştiğini mock göstermez. Gerçek Claude ile denenmedi.
- SMS parça sayısı önizlemedeki örnek müşterilere göredir, bazı kişilerde farklı olabilir.

## 61. Genel Bakış: özet tablo, dakikada bir sayım

**Karar:** Worker, gönderilen her kampanyanın sonuçlarını yaklaşık dakikada bir, bitenin sonuçlarını son bir kez sayıp `campaign_outcomes (campaign_id, day, channel, status, reason, count)` tablosuna yazar. Rapor yalnızca bu tabloyu okur ([sözleşme](docs/api/reports.md)). Şu an gönderilen, onay bekleyen ve yaklaşan kampanyalar `GET /reports/now`'dan gelir ve mesaj saymaz.

| Alternatif | Neden seçilmedi |
|---|---|
| Her açılışta mesajları saymak | Süre mesaj sayısıyla büyür ve her kişi için tekrarlanır |
| Yalnızca biteni yazıp süreni canlı saymak | Büyük bir kampanya sürerken her açılış onu baştan sayar |
| Her mesajla birlikte bir sayaç artırmak | Bütün worker'lar aynı satırı beklerdi; düzeltilen sonuçta sayaç kayabilirdi |

**Ölçüm** (2 Ocak 2027; 4 milyon mesaj, 1 ve 3 milyonluk iki kampanya sürerken, üçte biri sonuçlanmış, prototip SQL):

| | Sonuç |
|---|---|
| Bir sayım, 1 milyon / 3 milyon mesaj | 341 ms / 568 ms |
| Gerçek iki worker, sayım yok / dakikada bir | 175,4 / 175,1 msg/s |
| Aynısı, sayımlar 30 saniye aralıksız (ilk denemede biten mesajlar) | 156,0 / 157,8 msg/s; veritabanı bir çekirdeğin %26'sı yerine %160'ı |
| Hız limiti olmasaydı, sayım yok / aralıksız | 5.302 ve 3.939 / 3.514 msg/s |

- **Gönderim yavaşlamaz:** Hızı ortak limit belirler, veritabanının aralıksız sayım altındaki payı bile bunun yaklaşık 18 katıdır. İki kampanyanın sayımı dakikada yaklaşık 1,2 saniye işlemci ister.
- **Kendini sınırlar:** Sayımlar sırayla ve yardımcı süreç kullanmadan yapılır. Bir sonraki tur, öncekinin süresinin en az 20 katı kadar sonra başlar; çok büyük veride dakika uzar, yük %5'i geçmez.

**Uygulamanın ölçümü** (aynı gün, aynı mesajlar ve iki worker; ayrıca 20 bin eski kampanya, 480 bin özet satırı):

| | Sonuç |
|---|---|
| Gönderim, sayım kapalı / açık (sırayla dörder pencere, ortalama) | 174,2 / 174,3 msg/s |
| `now`, ortanca | 4 ms |
| `summary`, 30 / 366 gün | 21 / 155 ms |
| `campaigns`, son 30 gün / eski bir ay / bir yılın ikinci sayfası | 7 / 5 / 11 ms |

- **Sırayla:** Turun zamanı veritabanındadır, kaç worker olursa olsun bir tur yalnızca birinde çalışır.
- **Son sayım korunur:** Biten kampanya kilitlenerek sayılır. Geç gelen sonuç onu yeniden sayılacaklara ekler; yavaş kalmış eski bir sayım yenisinin üzerine yazamaz.
- **Bekleyen mesaj sayısı** da kampanya ve kanal başına yazılır; süre tahmini bunu kullanacak.
- **Bu sırada bulunan hata:** Kampanyanın sürüp sürmediğine bakan sorgu, gönderilmiş mesajların hepsini okuyabiliyordu. Artık worker gibi kuyruğun başına bakar; liste ve arama da bundan yararlanır.

**Bedeli ve sınırlar:**
- İlk geçişte eski kampanyalar, sürenleri bekletmemek için turda yaklaşık 3 saniyelik paya sığdığı kadar sayılır. Yukarıdaki iki büyük kampanya sürerken bu dakikada yaklaşık 200 kampanyaydı; `uncounted_campaigns` kalanı gösterir.
- Gönderilen kampanyanın rapordaki sayısı bir dakika kadar geridedir, `as_of` bunu gösterir.
- 4 milyondan büyük mesaj tablosunda ölçülmedi.
