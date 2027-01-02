# Büyük veriyle ölçümler

Uygulamadan ayrı, geçici bir Postgres 18'de: 500 bin müşteri, 900 bin sipariş, 350 bin sepet, 700 bin mesaj. Her segment sorgusu iki kez koştu, tabloda ikinci süre var. Süreler tek bir geliştirme makinesinden; mutlak değerlere değil farka bakın.

## Segment sorguları
Eski ve yeni sorgu her satırda aynı kişi sayısını verdi. Ham çıktı: [segments.txt](segments.txt).

| Koşul | Sayarak (eski) | İlk satırda durarak (yeni) |
|---|---|---|
| En az 1 sipariş | 931 ms | 166 ms |
| Hiç sipariş yok | 1.002 ms | 222 ms |
| Kategoriden en az 1 sipariş | 982 ms | 159 ms |
| Sepette en az 1 ürün | 1.238 ms | 149 ms |
| İstanbul + sepet dolu + sipariş yok | 707 ms | 185 ms |
| En az 3 sipariş | 893 ms | 883 ms (saymak zorunda) |

- `customers(city)` indeksi (o sürümde eklenmedi, sonra bkz. [uzunluk kontrolü](#uzunluk-kontrolü)): "Adana" 79 ms'den 79 ms'ye, şehir listesi 33 ms'den 29 ms'ye. Fark ölçüm oynaması kadar.
- Metin kontrolünün her seferinde hesapladığı en uzun değerler: herkes için 376 ms. Artık 1 dakika saklanıyor.

## "Veya" içeren kurallar
Yapı seçilmeden önceki ölçüm. Sorgular: [or-rules.sql](or-rules.sql), ham süreler: [or-rules.txt](or-rules.txt). Üç koşunun sonuncusu:

| Kural | Süre |
|---|---|
| İzmir ve sepet dolu (düz) | 84 ms |
| Son 30 günde sipariş (düz) | 150 ms |
| Harcama ve en az 3 sipariş (düz) | 908 ms |
| İstanbul veya sipariş | 450 ms |
| İzmir ve (sepet dolu veya yeni üye) | 244 ms |
| Ankara ve (ayakkabı veya elektronik) | 545 ms |
| Harcama veya en az 3 sipariş | 1.764 ms |
| (İstanbul ve siparişsiz) veya (Ankara ve eski üye) | 474 ms |
| (Sepet veya yeni üye) ve (ayakkabı veya elektronik) | 872 ms |
| Aynı kural, 4 gruba çarpılmış | 1.675 ms |

### "Veya" sorusunun sayıları
Uygulamanın API'siyle, aynı 500 bin müşteri. Betik: [readings.sh](readings.sh), çıktı: [readings.txt](readings.txt). Üç koşunun sonuncusu:

| Kural | Hedef kitle sayımı | İki okuma ve grup sayıları |
|---|---|---|
| İzmir ve (sepet dolu veya yeni üye) | 0,41 sn | 0,51 sn |
| Harcama veya en az 3 sipariş | 1,88 sn | 2,03 sn |
| İzmir ve (harcama veya en az 3 sipariş veya sepet) | 0,72 sn | 2,26 sn |

Sonuncuda fark büyük: hedef kitle yalnızca İzmir'dekilere bakar, ikinci okuma ise herkesi saymak zorundadır.

## Kuyruk
Ham çıktı: [queue.txt](queue.txt).

- Eski sırada, süresi dolmuş 50 tekrarın önünde 345.253 yeni mesaj vardı. Yeni sırada ilk onlar alınıyor; sorgu 0,1 ms.
- "Hazır mesaj var mı" sorusu, 1,4 milyon gönderilmiş mesaj ve boş kuyrukta: `EXISTS` ile 488 ms, tekrarında 114 ms. Sıralı sorguyla ilk seferde 271 ms, sonra 7 ms.
- 700 bin mesajlık onayın `INSERT`'i yaklaşık 15 saniye. Yeni indeks bunu değiştirmedi.

## İleri tarihli mesajlar
1 milyon mesaj (500 bin kişi, iki kanal) yarına zamanlandı. Ham planlar: [scheduled.txt](scheduled.txt).

| Durum | `HasDue` | `Claim` |
|---|---|---|
| Zamanı gelmiş mesaj yok | 0,08 ms | 0,10 ms |
| 50 mesajın zamanı gelmiş | 0,06 ms | 0,23 ms (10 mesaj aldı) |

İndeks araması `now()` noktasında biter, ileri tarihli mesajlar okunmaz.

## Kampanyaların paylaşımı
2 worker, 500 bin mesajlık bir kampanya gönderirken önce 993 mesajlık bir kampanya, sonra 30 tane daha onaylandı. Betik: [fair-queue.sh](fair-queue.sh), çıktı: [fair-queue.txt](fair-queue.txt). Her sürüm bir kez koştu.

| | Eskiden yeniye (önce) | Paylaşarak (sonra) |
|---|---|---|
| Küçük kampanya | 40 saniyede 0 mesaj | 993 mesajın tamamı 12,3 saniyede |
| 31 kampanyadan son 10 saniyede gönderen | 1 | 31 |
| İki kanalda toplam hız | 175,5/sn | 175,0/sn |
| Kuyruktan alma sorgusu | 114-118 ms | 0,3-0,5 ms |

Eski sorgunun yavaşlığı her zaman görülmez: istatistikler güncelken 0,5 ms sürdü. Yeni onaylanan kampanyayı henüz tanımazken yanlış indeksi seçiyordu (#38).

A/B metinleri dönüşümlü gönderilmeye başlayınca (#52) aynı deneme yeniden koştu: küçük kampanya 14,3 saniyede bitti, 31 kampanyanın hepsi gönderdi, toplam hız 173,8/sn. Betik artık küçük kampanyanın mesajlarının yazılmasını da bekler; beklemediği bir koşuda 0 mesaj ölçmüştü.

## Onay listesi ve arka planda hazırlık
250 bin kişi, 500 bin mesaj, 2 worker. Büyük kampanyanın hemen ardından 993 mesajlık küçük bir kampanya onaylandı, sonra büyük olan durduruldu. Her sürümde 3 tur; 3. turda hazırlık (eski sürümde gönderim) sürerken bir worker öldürüldü. Betik: [prepare.sh](prepare.sh), çıktı: [prepare.txt](prepare.txt).

| | Onay her mesajı yazar (önce) | Onay listeyi yazar (sonra) |
|---|---|---|
| Onayın süresi | 11,9 / 12,6 / 11,9 sn | 1,2 / 1,2 / 1,2 sn |
| İlk mesaj, onaydan sonra | 11,7 / 12,2 / 11,7 sn | 1,2 / 1,4 / 1,6 sn |
| Son mesajın yazılması | onayla birlikte | 7,6 / 8,3 / 14,3 sn (sonuncuda tek worker) |
| Küçük kampanyanın bitişi | 14,6 / 17,0 / 15,7 sn | 13,8 / 14,0 / 12,9 sn |
| Durdurmanın tamamlanması | 4,0 / 4,7 / 19,7 sn | 4,6 / 4,1 / 6,4 sn |
| İki kez giden | 0 | 0 |

Öldürülen worker hiçbir mesajı kaybettirmedi: her turda 500.000 mesajın hepsinin sonucu var. Eski sürümün 19,7 saniyesi, ölen worker'ın elindeki mesajların süresinin dolmasını beklemesidir; yeni sürümde worker'ın elinde mesaj yokken öldürüldü, yani bu satır bir kazanç göstermez.

Bozuk parçaların ayrılması (#40) eklendikten sonra aynı deneme yeniden koştu: onay 1,1-1,2 saniye, hazırlık 7,7 / 7,6 / 14,3 saniye, iki kez giden 0. Hız değişmedi.

Aynı değişiklik, aşağıdaki 1 milyon mesajlık denemede iki dilli onayı ortalama 23,4 saniyeden 2,5'e, A/B testli onayı 23,1'den 3,4'e indirdi.

## Silinen müşteriler
500 bin müşteri. Silinenleri dışarıda bırakan koşul varken ve yokken aynı sorgular sırayla koştu; tablo 6 turun ortancasıdır. Betik: [deleted.sh](deleted.sh), çıktı: [deleted.txt](deleted.txt).

| Sorgu | Kimse silinmemişken: koşulsuz / koşullu | Yaklaşık %10'u silinmişken: koşulsuz / koşullu |
|---|---|---|
| Herkes | 164 / 155 ms | 145 / 140 ms |
| Tek şehir | 58 / 61 ms | 60 / 63 ms |
| Örnek brief | 150 / 141 ms | 137 / 135 ms |
| Şehir listesi | 23 / 26 ms | 26 / 27 ms |
| En uzun ad ve soyad | 248 / 260 ms | 245 / 238 ms |

Fark iki yöne de çıkıyor ve en fazla 12 ms; bu yüzden ek indeks konmadı. Bir müşteriyi silmek ortanca 0,8 ms, tekrar silmek 0,02 ms.

Onay ve hazırlık değişmedi. Yukarıdaki 500 bin mesajlık deneme aynı gün iki sürümle de koştu: hazırlık önceki sürümde 7,9 / 8,3 / 15,0 saniye, yenisinde 8,0 / 8,4 / 15,2 saniye; onay ikisinde de yaklaşık 1,2 saniye. İki kez giden 0. Yeni sürümün ilk koşusunda sağlayıcı 2 isteği limit üstü sayıp geri çevirdi, sonraki koşuda 0; önceki sürümlerin denemelerinde de ara sıra görülmüştü ([#17](../../DECISIONS.md)).

## Metin kontrolünün cache'i
500 bin müşteri; aynı metin arka arkaya kontrol edildi, arada önizlemede görünen müşteri silindi. Her sürümle bir kez koştu. Betik: [cache.sh](cache.sh), çıktı: [cache.txt](cache.txt).

| | Önce | Sonra |
|---|---|---|
| Cache boşken, 20 kontrolün ortancası | 479 ms | 462 ms |
| Cache doluyken, 300 kontrolün ortancası | 1,2 ms | 1,3 ms |
| Silmeden sonraki ilk kontrol | 2 ms, kişi hâlâ görünüyor | 468 ms, kişi yok |
| Kişinin kaybolması | 56 sn | hemen |

## Aynı anda yazanlar
5 milyon müşteri, 5 farklı kural, 50 kişi; her biri yarım saniyede bir kontrol ister. Denemenin geçici bir kopyada alınmış çıktısı: [shared-loads.txt](shared-loads.txt). Her satır bir kez, 12 saniye koştu.

| | Silme yok: ortanca / p99 | Saniyede bir silme: ortanca / p99 |
|---|---|---|
| Herkes kendi sorgusunu yapar | 23,4 sn / 28,5 sn | 24,8 sn / 29,7 sn |
| API içinde paylaşılır | 2 ms / 2,5 sn | 1,3 sn / 8,0 sn |
| Redis kilidiyle paylaşılır | 1 ms / 2,3 sn | 1,2 sn / 7,8 sn |

Paylaşımla en çok 6 bağlantı kullanıldı. Yük altında 8 müşteri gerçek komutla silindi; silmeden sonraki kontrollerin hiçbirinde adları görünmedi.

## Uzunluk kontrolü
5 milyon müşteri. Betik: [lengths.sh](lengths.sh) (yaklaşık 5 dakika), çıktı: [lengths.txt](lengths.txt). Yazanlar [editors.js](editors.js) ile taklit edilir; bu sırada saniyede bir müşteri silinir.

| | Ortanca | p99 |
|---|---|---|
| 50 kişi | 2 ms | 7 ms |
| 50 kişi, metinlerin %20'si uzun | 2 ms | 6 ms |
| 300 kişi, metinlerin %20'si uzun | 1 ms | 3 ms |

Önceki sürümde benzer bir yükte (aynı sayıda kişi, saniyede bir silme) ortanca 1,3 sn, p99 9,7 sn idi. İndekslerin yazma bedeli, bir ön denemeden: [length-indexes.txt](length-indexes.txt). Oradaki sorgular son haline yakın, ama aynısı değildir.

## Kampanya listesi
49 bitmiş kampanya (toplam 4,9 milyon mesaj) ve gönderilmekte olan 1 milyon mesajlık bir kampanya, 2 worker. Her süre 3 isteğin ortancasıdır. Bir kez koştu: [list.sh](list.sh), [çıktı](list.txt).

| | Liste |
|---|---|
| Hiçbir sayı saklanmamışken (önceki davranış) | 11.645 ms |
| 49'u saklanmış, biri gönderilirken | 128 ms |
| Hepsi bitince | 1 ms |

- Worker'lar başladıktan 8 saniye sonra 49 kampanyanın hepsi sayılmıştı.
- Bu sırada iki kanalda toplam saniyede 170 mesaj gönderildi. Önceki ölçümlerde 171-174 idi ([pool.txt](pool.txt)).

## Kampanya araması
300 bin kampanya (brief ortalama 312 harf) ve gönderilmekte olan, toplam 1 milyon mesajlı 5 kampanya. API üzerinden, her süre 5 isteğin ortancasıdır: [campaign-search.sh](campaign-search.sh), [çıktı](campaign-search.txt).

| | İki index olmadan | İndexlerle |
|---|---|---|
| Brief'lerin %60'ında geçen kelime | 6,8 ms | 6,8 ms |
| %1'inde geçen kelime | 147 ms | 10 ms |
| 10 brief'te geçen kelime | 109 ms | 2,5 ms |
| Yalnızca en eski 1.500 kampanyada geçen kelime | 213 ms | 7 veya 315 ms (aşağıda) |
| İki harf | 230 ms | 240 ms (index üç harften başlar) |
| Kampanyası olmayan kişi | 91 ms | 2,1 ms |
| Kelime, kişi ve durum birlikte | 214 ms | 7,4 ms |
| Kişi listesi | 110 ms | 0,9 ms |
| Bir yıl önceki hafta | 3,3 ms | 2,9 ms |
| 290.000 kampanya geriden devam (cursor) | ölçülmedi | 5,7 ms |

- İki sütunda da sadeleştirilmiş brief saklıdır. Saklanmayıp her aramada hesaplanınca nadir kelime, uygulama yazılmadan önceki denemede yaklaşık 0,8 saniye sürüyordu.
- **1.000'den fazla, ama hepsi eski kampanyada geçen kelime:** Postgres istatistiklerine göre iki yoldan birini seçer. Index'ten okursa 7 ms; en yeniden başlayıp eskiye yürürse, ilk sonucu bulana kadar 294 bin kampanya geçer ve 315 ms sürer. İstatistikler 8 kez yenilendi, 3'ünde yavaş yolu seçti.
- **İki harf:** Postgres bazen index'in tamamını okuyordu ve arama 1.071 ms sürüyordu. Böyle metinlerde index artık kullanılmaz.
- Durum filtreleri 2-48 ms. "Gönderiliyor" 361 ms, çünkü satırda görünen sayılar için bu kampanyaların 1 milyon mesajı sayılır. Bu, arama olmayan listede de böyledir.
- **Migration:** Bu sırada sürekli kampanya kaydedildi ve değiştirildi; en uzun kayıt 6 ms. Migration ortasında öldürüldü, 192 bin kampanya kalmıştı. Tekrar çalıştırılınca kalanlar ve index'ler 25 saniyede bitti, yanlış veya eksik satır çıkmadı. Tabloyu tek adımda yeniden yazan ilk hali 4,5 saniye kilitliyordu.

### Aramanın sınırları
300 bin kampanyada, bilerek böyle bırakılanlar:

| Durum | Süre | Neden | Gerekirse |
|---|---|---|---|
| 1.000'den fazla, ama hepsi eski kampanyada geçen kelime | 7 veya 315 ms | Postgres bazen en yeniden başlayıp eskiye yürür | Önce bütün eşleşmeleri bulup sıralamak. Yaygın kelimede yalnızca bu sorgu 365 ms sürdü, bu yüzden yapılmadı |
| Bir veya iki harf | 240 ms | Trigram index'i üç harften başlar, bütün brief'ler okunur | Arayüzde en az üç harf istemek |
| "Gönderiliyor" filtresi | 361 ms | Süren kampanyaların 1 milyon mesajı sayılır | Sayıları gönderirken biriktirmek |
| 1.000'den fazla sonuç | | Toplam kesin değildir, "1.000+" yazılır | |

- İlk iki satırda okunan kampanya sayısı, üçüncüde süren kampanyaların mesaj sayısı süreyi belirler; büyüdükçe uzamaları beklenir. 300 binden fazla kampanyayla ölçülmedi.
- Süreler tek kullanıcıyladır. Aynı anda çok kişinin araması ölçülmedi.

## Kampanya geçmişi
300 bin kampanya ve 3,3 milyon olay. API üzerinden; okumalar 5 isteğin, kayıtlar art arda 101 kaydın ortancasıdır: [campaign-history.sh](campaign-history.sh), [çıktı](campaign-history.txt).

| | Süre |
|---|---|
| Taslak kaydetmek, 580 bin olay varken | 4,1 ms (%95'i 5,9 ms altında) |
| Taslak kaydetmek, 3,3 milyon olay varken | 6,0 ms (%95'i 10,6 ms altında) |
| 20.000 kez kaydedilmiş kampanyanın son 25 grubu (1.250 kayıt) | 3,2 ms |
| Aynı kampanyanın son 25 kaydı | 2,6 ms |
| 15.000 kayıt geriden devam (cursor) | 2,5 ms |
| Tek bir sürüm | 1,5 ms |
| Eski sürüme dönüş (tek istek) | 7,0 ms |

- **Migration:** 300 bin kampanyada iki migration birlikte 60 saniye sürdü. Bu sırada sürekli kampanya kaydedildi ve değiştirildi; en uzun kayıt 29 ms, bir önceki denemede 10 ms. Geçmişi eksik kampanya çıkmadı.
- **Yer:** 3,3 milyon olay 3,3 GB, index'leri 0,4 GB. Buradaki metinler iki dilde ve olay başına yaklaşık 1 KB; gerçek metinlerin uzunluğu bunu değiştirir.
- Okuma süresi kampanyanın toplam kayıt sayısına değil, sayfadaki grupların büyüklüğüne bağlıdır. 1.000'erlik gruplarla ayrı bir test var.
- **Ölçülmeyen:** Aynı API üzerinden geçmiş olmadan kaydetmenin süresi ve aynı anda çok kişinin kaydetmesi.

## Onayın süresi
Aşağıdaki tablo, mesajların onayda yazıldığı sürümlere aittir; yenisi [approval.txt](approval.txt) dosyasının sonundadır. 1 milyon mesajlık onay (500 bin kişi, iki kanal), API üzerinden arka arkaya 3 kez. Worker'lar kapalıydı. Ham çıktı: [approval.txt](approval.txt).

| Sürüm | Süreler | Ortalama |
|---|---|---|
| Tek metin | 21,9 / 21,2 / 21,6 sn | 21,6 sn |
| Türkçe ve İngilizce metin | 23,5 / 23,0 / 23,6 sn | 23,4 sn |
| İki dil ve A/B testi | 23,1 / 22,9 / 23,3 sn | 23,1 sn |

İki dilin farkı yaklaşık %8, A/B testinin ölçülebilir bir maliyeti yok. Yeni sürüm her mesaja dil yazar, onaydan önce kitleyi dillere göre sayar ve metinsiz mesaj kalmadığını kontrol eder. Hangisinin ne kadar tuttuğu ayrıca ölçülmedi.

## Tekrarlamak için
Boş bir Postgres'e 00007'ye kadar olan migration'ları, sonra `data.sql`, `segments.sql` ve `queue.sql` dosyalarını `psql` ile verin. `segments.txt` kısaltılmıştır: satır başına kişi | SMS izinli | email izinli ve süreler (ms).

`scheduled.sql` ayrı koşar: 00010'a kadar olan migration'lar uygulanmış boş bir veritabanı ister. Sonraki migration'lar tabloları değiştirdiği için bu dosyalar güncel şemada çalışmaz. `fair-queue.sh`, `prepare.sh`, `deleted.sh`, `cache.sh`, `lengths.sh`, `list.sh`, `campaign-search.sh` ve `approval.sh` güncel şemayla çalışır.

Onay ölçümü: `docs/performance/approval.sh 28080`. Kendi geçici ortamını kurar ve siler. Sonuna `ab` eklenirse A/B testli kampanyaları onaylar.
