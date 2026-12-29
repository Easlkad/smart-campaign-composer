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

- `customers(city)` indeksi: "Adana" 79 ms'den 79 ms'ye, şehir listesi 33 ms'den 29 ms'ye. Fark ölçüm oynaması kadar.
- Metin kontrolünün her seferinde hesapladığı en uzun değerler: herkes için 376 ms. Artık 1 dakika saklanıyor.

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

## Tekrarlamak için
Boş bir Postgres'e 00007'ye kadar olan migration'ları, sonra `data.sql`, `segments.sql` ve `queue.sql` dosyalarını `psql` ile verin. `segments.txt` kısaltılmıştır: satır başına kişi | SMS izinli | email izinli ve süreler (ms).

`scheduled.sql` ayrı koşar: bütün migration'lar uygulanmış boş bir veritabanı ister.
