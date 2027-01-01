# Alarm denemesi

Her satır ayrı ve geçici bir Docker ortamında bir kez koştu ([trial.sh](trial.sh)). Prometheus 10 saniyede bir ölçüm topladı, mock provider'ın rastgele hataları açıktı.

## Metrikler doğru toplanıyor mu?
[Çıktı](healthy.txt). "Herkese" giden 6.987 mesajlık kampanya bitince veritabanı ile Prometheus karşılaştırıldı:

| | Email gönderildi | Email başarısız | SMS gönderildi | SMS başarısız |
|---|---|---|---|---|
| Veritabanı | 3.436 | 36 | 3.480 | 35 |
| Prometheus (2 worker toplamı) | 3.436 | 36 | 3.480 | 35 |

- API ve iki worker kendiliğinden bulundu.
- Gönderim boyunca hiçbir alarm çalmadı, beklemeye bile geçmedi.
- 1.000.068 mesaj ileri tarihte beklerken API'nin ölçümü en fazla 0,29 saniyede okundu ve alarm çıkmadı.

## Alarmlar gerçekten çalıyor mu?

| Bozulan | Alarm | Ne kadar sonra |
|---|---|---|
| Provider kapatıldı ([çıktı](provider.txt)) | `ChannelKeepsStopping` | 35 sn |
| | `SendingStalled` | 185 sn; provider dönünce 41 sn içinde kapandı |
| Claude anahtarı geçersiz ([çıktı](provider.txt)) | `LanguageModelFails` | 4. hatalı çağrıdan yaklaşık 10 sn sonra |
| Provider her mesajı `400` ile reddetti ([çıktı](rejects.txt)) | `ManyMessagesFail` | 50 sn |
| İki worker da durduruldu ([çıktı](services.txt)) | `NoWorker` | 80 sn; worker'lar dönünce 8 sn |
| Postgres donduruldu ([çıktı](services.txt)) | `QueueUnreadable` | 81 sn; Postgres dönünce 10 sn |

Provider denemesi, `ChannelKeepsStopping` eşiği 3'ten 5 duruşa çıkarıldıktan sonra yeniden koştu: ilk koşuda alarm, sistemin kendi toparlayacağı kısa bir kesinti kadar sürede (16 sn) çalmıştı. Diğer üç çıktı o değişiklikten öncedir ve ondan etkilenmez.

## Denenmeyenler
- Saatlik Claude sınırına takılma (`limited`) gerçek çağrılarla denenmedi; aynı kuralın `promtool` testi var.
- Günlerce süren çalışma ve Prometheus'un kendi arızası.
