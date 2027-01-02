# Gönderim denemesi

Bir kampanya "herkese" onaylandı (3.515 SMS + 3.472 email) ve 2 worker gönderirken sistem bozuldu. Mock provider'ın rastgele hataları açıktı. Her deneme, geliştirme verisinden ayrı, geçici bir Docker ortamında bir kez koştu.

| | [Tekrar anahtarı var](idempotent.txt) | [Tekrar anahtarı yok](not-idempotent.txt) |
|---|---|---|
| Bozulan | 1 worker `SIGKILL`, provider 8 sn donduruldu, 300 SMS izni geri çekildi | 1 worker `SIGKILL`, Redis 5 sn kapatıldı |
| "Gönderildi" yazan / provider'ın teslim ettiği | 6.609 / 6.609 | 6.807 / 6.890 |
| **İki kez giden** (`delivered_twice`) | **0** | **0** |
| Belirsiz (`unknown`) | 0 | 96 |
| Kalıcı ret | 78 | 84 |
| İzni olmadığı için atlanan | 300 | 0 |
| Limit üstü istek | 67 | 0 |

- Anahtar yokken belirsiz 96 mesajın 83'ü aslında gitmiş (6.890 − 6.807), 13'ü gitmemiş. Sistem hangisinin hangisi olduğunu bilemez, bu yüzden hiçbirini tekrar göndermez.
- Redis kapalıyken gönderim durdu (2.098'de kaldı), açılınca devam etti.
- 67 limit üstü istek yalnızca provider'ın dondurulduğu denemede görüldü. Hepsi `429` aldı ve sonra tekrar denendi. İsteklerin tam zamanı kaydedilmedi.
- Çıktıdaki "in flight", worker öldürüldüğünde iki worker'ın elindeki toplam mesajdır; "recovered" satırı öldürülenden geri alınanlardır.

Tekrarlamak için: `docs/delivery/trial.sh true 28080`. Ortamı silmek için: `docker compose -p scce2etrue down -v`.

## Anahtar reddi ve takılan veritabanı
[Çıktı](outage.txt), 5 worker ve 2 API kopyasıyla bir kez koştu ([outage.sh](outage.sh)).

- **Provider her isteğe `401` döndü:** İki kanal da durdu. 8 saniye sonra 50 mesaj denenmişti, hiçbiri başarısız olmadı. Anahtar düzelince gönderim kendiliğinden sürdü.
- **Postgres 12 saniye donduruldu:** Worker'lar 5 saniyede vazgeçip yeniden denedi, yarım kalan 28 mesaj geri alındı.
- **Sonuç:** 1.061 mesajın 1.050'si gönderildi, 11'ini mock provider kalıcı olarak reddetti. İki kez giden 0. Provider yeniden başladığı için onun sayacı ilk 68 mesajı içermez (982 + 68 = 1.050).
- **Boştaki 5 worker**, 68 mesajlık onayın 62'sini 0,7 saniyede göndermişti; kalan 6'sı mock'un geçici hatalarını bekliyordu.
- Bütün servisler gönderim sırasında toplam 18 veritabanı bağlantısı kullandı. nginx 20 isteği iki API'ye 10 / 10 dağıttı.

## Kampanyayı durdurmak
[Çıktı](stop.txt), 2 worker ile bir kez koştu ([stop.sh](stop.sh)). 1.000.068 mesajlık kampanya 5 saniye gönderildikten sonra durduruldu. API hemen ardından, bir worker da iptalin ortasında `SIGKILL` ile öldürüldü.

- **Durdurma isteği** 0,14 saniye sürdü. API kapalıyken kalan worker iptali tamamladı; durdurmadan 13 saniye sonra bekleyen mesaj kalmamıştı.
- **Sonuç:** 999.131 mesaj iptal edildi, 927'si gönderildi, 10'unu provider reddetti. Durdurmadan hemen önce 858 mesaj gönderilmişti; aradaki 69'u o sırada yoldaydı veya sayımla durdurma arasında gönderildi.
- **Diğer kampanya:** Arkada bekleyen 568 mesajlık kampanyanın ilk mesajı, 900 binden fazla iptal beklerken, durdurmadan en geç 0,8 saniye sonra gitti.
- **Provider ile fark yok:** Bizde 1.492 gönderildi, provider'da 1.492 teslim; iki kez giden 0.
- Durdurma isteği ikinci kez gelince zamanlar değişmedi.

**Kampanyalar hızı paylaşmaya başladıktan sonra** ([çıktı](stop-shared-queue.txt)) aynı deneme bir kez daha koştu: durdurma 15 saniyede tamamlandı, iki kez giden 0. Küçük kampanya bu kez beklemedi; durdurmadan önce 454 mesajı gitmişti. Bizde 1.086, provider'da 1.088 teslim var: aradaki 2 mesaj, cevabı alınamadan durdurulduğu için "belirsiz" yazıyor.

## Müşteriyi silmek
[Çıktı](deleted.txt), 2 worker ile bir kez koştu ([deleted.sh](deleted.sh)). İki kampanya onaylandıktan sonra beş müşteri silindi: üçünün mesajları yazılmış ve başlama saatini bekliyordu, ikisininki henüz yazılmamıştı.

- Silinenlerin mesajlarının hepsi "atlandı" oldu, sağlayıcıya hiçbiri verilmedi. Diğerleri gönderildi, toplamlar değişmedi.
- Aynı müşteriyi ikinci kez silmek hiçbir şeyi değiştirmedi. Olmayan bir müşteri hata verdi.

## Saniyede 100 sınırı, arıza anında
[Çıktı](rate-limit.txt), 500 bin mesajlık kampanya ve 2 worker ile bir kez koştu ([rate-limit.sh](rate-limit.sh), yaklaşık 3 dakika). Worker her mesajın çıktığı, mock provider da vardığı anı yazdı (`LOG_LEVEL=debug`). Sayılar, bir kanalın herhangi bir 1 saniyesindeki en yüksek istek sayısıdır.

| Arıza | Önceki sürüm: çıkan / varan | Bu sürüm: çıkan / varan | Sırasını kaçıran |
|---|---|---|---|
| Mesajlar hazırlanırken | 98 / 98 | 97 / 97 | 0 |
| Arıza yok | 96 / 96 | 96 / 96 | 0 |
| Veritabanı 4 kez 0,3 sn dondu | 115 / 115 | 96 / 97 | 160 |
| Veritabanı 2 kez 3 sn dondu | ölçülmedi | 96 / 96 | 0 (kuyruğa döndü) |
| Bir worker 4 kez 0,7 sn dondu | 115 / 115 | 96 / 96 | 99 |
| Bir worker 33 sn dondu (lease 30 sn) | ölçülmedi | 96 / 96 | 20 |
| Redis verisini 3 kez kaybetti | 116 / 116 | 96 / 96 | 0 |
| Provider 4 kez 0,7 sn dondu | 96 / 155 | 96 / **149** | 0 |

- Önceki sürüm, aynı arızalarla ama ölçüm satırları eklenmiş geçici bir kopyada ölçüldü; çıktısı burada yok. Redis'in verisi orada 4 kez silindi.
- İki kez giden 0. Provider'ın 186 `over_limit` sayısı son satırdandır: istekler donan provider'ın kapısında birikti ([#42](../../DECISIONS.md)).
- Arıza yokken hız değişmedi: kanal başına saniyede 95.
- Çıktıdaki "sent" provider'ın sayısından biraz fazladır, çünkü gönderim sürerken birkaç an sonra okundu.

### Worker sayısı fark eder mi?
[Çıktı](workers.txt), aynı betik worker sayılarıyla bir kez koştu (`docs/delivery/rate-limit.sh 29180 1 2 5 10 20`, yaklaşık 4 dakika). En kötü durum: veritabanı 0,6 saniye donar, herkes geç kalır ve tam o sırada Redis verisini kaybeder; her sayıda 4 kez.

| Worker | Arıza yok: çıkan / varan | En kötü durum: çıkan / varan | Sırasını kaçıran |
|---|---|---|---|
| 1 | 96 / 96 | 97 / 97 | 91 |
| 2 | 96 / 96 | 97 / 99 | 180 |
| 5 | 96 / 96 | 97 / 100 | 446 |
| 10 | 96 / 96 | 98 / **101** | 436 |
| 20 | 97 / 97 | 98 / 98 | 378 |

- Bizden çıkan istek hiçbir sayıda 98'i geçmedi, iki kez giden 0. Provider 2 isteği limit üstü sayıp geri çevirdi.
- O 2 istek yolda sıkıştı. Ayrı bir koşuda izlendi: 30 ms'den uzun süren isteklerin hepsi yeni açılan bağlantılardaydı; worker isteği 2 ms içinde yazmış, mock provider en geç 81 ms sonra işlemeye başlamıştı.
- Arıza yokken toplam hız her sayıda aynı: kanal başına saniyede 95.
- 20 worker, Postgres'in 100 bağlantısına sığmadı ve ilk koşuda bazıları yeniden başladı. Bu tablo sınır 400'e çıkarılarak alındı. Worker başına bağlantı 10'dan 4'e inince (#44) 20 worker varsayılan sınıra sığdı: bizden en fazla 98 istek çıktı, iki kez giden 0. Yeni açılan bağlantılardaki gecikme yüzünden mesajlar yazılırken bir saniyede 103 istek vardı; koşu boyunca 9'u limit üstü sayılıp geri çevrildi.
- Önceki sürüm de aynı denemede 98'i geçmedi. Sınır, bu denemenin yakalayamadığı uzun sıralar içindir; testlerde sınır kaldırılınca bir saniyede 190 mesaj çıkıyor.

## Biten kampanyanın sayıları
[Çıktı](final-numbers.txt), 3 worker ve 6 kampanya ile bir kez koştu ([final-numbers.sh](final-numbers.sh)). Provider'ın mesajı tanımadığı ayar kullanıldı, çünkü "belirsiz" sonuçlar en çok onda oluşur.

- **Bozulanlar:** Bir worker `SIGKILL` ile öldürüldü. Biri, elindeki mesajlar devralınana kadar donduruldu ve sonra uyandırıldı. Bir kampanya gönderilirken durduruldu. Ayrılmış 839 kişi, kampanyaları bittikten sonra onarıldı.
- **Sonuç:** Saklanan sayılar koşu boyunca 172 kez mesajların kendisiyle karşılaştırıldı, hiçbiri yanlış değildi. Sonunda API'nin listesi 6 kampanyanın hepsinde mesajlarla aynıydı.
- **Testlerde** aynı anda gelen sayım, geç sonuç ve onarım ayrıca denenir. Koruyan dört parçadan herhangi biri çıkarılınca en az bir test düşüyor.

## A/B metinlerinin sırası
Öncesi ve sonrası aynı anda, ayrı ortamlarda, 2'şer worker ile bir kez koştu. Betik: [ab-order.sh](ab-order.sh), çıktı: [ab-order.txt](ab-order.txt). "Büyük" kampanya 20 bin kişi ve ilk dakikası ölçüldü; "küçük" 800 kişi. Sayılar SMS'e aittir, e-posta da benzer.

| | Parçalar sırayla (önce) | Metinler dönüşümlü (sonra) |
|---|---|---|
| Küçük: art arda aynı metin, en fazla | 398 | 6 |
| Küçük: gönderilenlerin ilk yarısında A'nın payı | %100 | %50 |
| Küçük: B ortalama ne kadar geç | 4,6 sn | 0,1 sn |
| Büyük: art arda aynı metin, en fazla | 999 | 7 |
| Büyük: ilk %10, %25, %50'de A'nın payı | %100, %84, %55 | %50, %50, %50 |
| Zamanlanmış küçük, büyüğün yanında: ilk yarıda A'nın payı | %100 | %50 |

**Değişmeyenler:**

| | Önce | Sonra |
|---|---|---|
| Zamanlanmış kampanya: ilk mesaj, saatinden sonra | 0,02 sn | 0,05 sn |
| Zamanlanmış kampanya: saatinden önce giden | 0 | 0 |
| Zamanlanmış küçük kampanya, büyüğün yanında biter | 18,4 sn | 18,3 sn |
| Retry ile giden mesajlar: ortanca, en yavaş | 3,6 / 8,8 sn | 3,5 / 8,2 sn |
| İki kez giden, sınırı aşan | 0, 0 | 0, 0 |
| 500 bin mesajı hazırlama, dönüşümlü 5 turun ortancası ([ab-prepare.sh](ab-prepare.sh)) | 9,6 sn (8,8-11,5) | 9,3 sn (8,9-10,7) |

- **Bedeli:** Kuyruğun indeksi 500 bin mesajda 46 MB yerine 53 MB.
- **Açıklanamayan bir ölçüm:** `ab-order.sh`'nin sonundaki üç hazırlıktan biri, değişiklikten sonraki sürümde 25,9 saniye sürdü; onayı da 5,2 saniyeydi. Makine o sırada doluydu. Bu yüzden iki sürüm dönüşümlü 5'er kez daha ölçüldü, tekrarlanmadı.
- **Kampanyaların paylaşımı** da değişmedi: bkz. [ölçüm](../performance/README.md#kampanyaların-paylaşımı).
- **Testlerde** hesabın dört parçasından (sıra, parçanın yeri, bölünen parçanın yeri, başlangıç saati) hangisi bozulsa en az bir test düşüyor.
