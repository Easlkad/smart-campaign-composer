# Alarm denemesi

Her satır ayrı ve geçici bir Docker ortamında bir kez koştu ([trial.sh](trial.sh)). Prometheus 10 saniyede bir ölçüm topladı, mock provider'ın rastgele hataları açıktı.

## Metrikler doğru toplanıyor mu?
[Çıktı](healthy.txt). "Herkese" giden 6.987 mesajlık kampanya bitince veritabanı ile Prometheus karşılaştırıldı:

| | Email gönderildi | Email başarısız | SMS gönderildi | SMS başarısız |
|---|---|---|---|---|
| Veritabanı | 3.438 | 34 | 3.483 | 32 |
| Prometheus (2 worker toplamı) | 3.438 | 34 | 3.483 | 32 |

- API ve iki worker kendiliğinden bulundu.
- Gönderim boyunca hiçbir alarm çalmadı, beklemeye bile geçmedi.
- 1.000.068 mesaj ileri tarihte beklerken API'nin ölçümü en fazla 0,27 saniyede okundu ve alarm çıkmadı.

## Alarmlar gerçekten çalıyor mu?

| Bozulan | Alarm | Ne kadar sonra |
|---|---|---|
| Provider kapatıldı ([çıktı](provider.txt)) | `ChannelKeepsStopping` | 35 sn |
| | `SendingStalled` | 185 sn; provider dönünce 41 sn içinde kapandı |
| Claude anahtarı geçersiz ([çıktı](provider.txt)) | `LanguageModelFails` | 4. hatalı çağrıdan yaklaşık 10 sn sonra |
| Provider her mesajı `400` ile reddetti ([çıktı](rejects.txt)) | `ManyMessagesFail` | 41 sn |
| İki worker da durduruldu ([çıktı](services.txt)) | `NoWorker` | 80 sn; worker'lar dönünce 8 sn |
| Postgres donduruldu ([çıktı](services.txt)) | `QueueUnreadable` | 81 sn; Postgres dönünce 10 sn |
| Sıranın başına, hazırlanamayan bozuk bir parça kondu ([çıktı](prepare.txt)) | `RecipientsSetAside` | 14 sn; parça silinince 10 sn |
| `messages` tablosu kilitlendi, hiçbir mesaj yazılamadı ([çıktı](prepare.txt)) | `PreparationStalled` | 159 sn; kilit kalkınca 8 sn |
| Mesaj almak veritabanında 10'lu parti başına 0,2 sn uzatıldı ([çıktı](turns.txt)) | `MessagesMissTheirTurn` | 91 sn; düzelince 100 sn |

`MessagesMissTheirTurn` denemesinde gönderim sürdü (son dakikada 5.193 mesaj) ve limit aşılmadı. Ondan önceki iki satır aynı koşudandır; öncesinde hazırlanan sağlıklı kampanya alarm çıkarmadı. Bozuk parçanın arkasından onaylanan kampanyanın 568 mesajının hepsi 2 saniyede yazıldı; bozuk parçalar ayrılmadan önceki sürümde 5 dakika boyunca hiçbiri yazılmamıştı. Kilit sürerken kimse ayrılmadı ve kilit kalkınca bütün mesajlar sonuçlandı.

Provider denemesi, `ChannelKeepsStopping` eşiği 3'ten 5 duruşa çıkarıldıktan sonra yeniden koştu: ilk koşuda alarm, sistemin kendi toparlayacağı kısa bir kesinti kadar sürede (16 sn) çalmıştı. Sağlıklı koşu ve reddetme denemesi, sayaçlar sıfırdan başlatıldıktan sonra yenilendi. Worker ve Postgres denemesi ikisinden de öncedir ve etkilenmez.

## Pano
![Grafana panosu](dashboard.png)

Mock LLM ile çekildi, bu yüzden token sıfırdır. 6.987 mesajlık kampanya sürerken provider 50 saniye kapatıldı: kuyruk yerinde saydı, süre 5 saniyelik üst sınıra çıktı, `ChannelKeepsStopping` çaldı; provider dönünce kuyruk boşaldı.

### Çubuklardaki sayılar kesin mi?
Evet, tahmin yapılmaz. Prometheus'un normal `increase()` sorgusu pencerenin ilk ve son ölçümü arasındaki farkı alır, kalanını tahmin eder. Pano `anchored` seçeneğini kullanır: pencereden önceki son ölçümden başlar, tahmin etmez. Aynı verinin dakikalık toplamları:

| | Veritabanı | Normal `increase()` | `anchored` |
|---|---|---|---|
| Kalıcı başarısız | 90 | 79,1 | 90 |
| Gönderildi | 6.897 | 6.445,2 | 6.897 |
| Cevaplanan Claude çağrısı | 12 (yapılan) | 11,3 | 12 |

Panonun veritabanından geri kaldığı iki durum vardır:
- **Bitmemiş dakika:** Çubuk, dakikası bitince eklenir. Yukarıdaki görüntüde toplam 60'tır; son dakikayla birlikte 66 olur ve veritabanıyla aynıdır.
- **Worker'ın kapanması:** Son ölçümden sonraki, en fazla 10 saniyelik sonuçlar Prometheus'a ulaşmaz. Gönderimin ortasında iki worker birden yeniden başlatılınca pano 153 yerine 145 gösterdi. Kesin sayı her zaman kampanya ekranındadır.

## Denenmeyenler
- Saatlik Claude sınırına takılma (`limited`) gerçek çağrılarla denenmedi; aynı kuralın `promtool` testi var.
- Günlerce süren çalışma ve Prometheus'un kendi arızası.
