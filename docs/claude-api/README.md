# Gerçek Claude API denemeleri

Uygulama 28 Aralık 2026'da gerçek Claude API'siyle, `claude-haiku-5-5` modeliyle denendi. Dosyalar elle düzenlenmemiş ham çıktılardır (yalnızca satır sonları LF yapıldı). Koşular aynı zamanda `ai-sessions/` altındaki session kaydında da yer alacak.

## Koşular
01-08 `POST /segments/compose` ucuna gider: brief → Claude → doğrulama → kişi sayısı. 09-13 `POST /content/compose` ucuna gider: brief → Claude → akan SMS/email → doğrulama.

| Dosya | Ne denendi | Sonuç |
|---|---|---|
| `01-segment-briefs.txt` | 9 farklı brief, ilk koşu | 8 doğru, 1 sessiz hata |
| `02-purchase-wording-before-prompt-fix.txt` | "Aldı" ifadesi, 6 brief x 2, eski prompt | 12/12 |
| `03-purchase-wording-after-prompt-fix.txt` | Aynı brief'ler, düzeltilmiş prompt | 12/12 |
| `04-segment-briefs-after-prompt-fix.txt` | 01'deki brief'ler, düzeltilmiş prompt | 9/9 |
| `05-languages.txt` | İngilizce, İspanyolca, Almanca, Arapça ve karışık dil, 7 brief | 7/7 |
| `06-segment-briefs-with-log.txt` | 04'ün tekrarı, API log'u ile | 9/9 |
| `07-languages-with-log.txt` | 05'in tekrarı, API log'u ile | 7/7 |
| `08-api-log.jsonl` | 06 ve 07 sırasındaki `api` log'u | 16 çağrı |
| `09-content-streaming.txt` | İçerik yazımı, 8 brief x 4 | 160/80 sınırı 0/32 aşıldı, 3 metin yanlış dilde |
| `10-content-language-before-prompt-fix.txt` | Mesaj dili, 6 brief x 6, eski prompt | 34/36 |
| `11-content-language-after-prompt-fix.txt` | Aynısı, düzeltilmiş prompt | 36/36 |
| `12-content-streaming-after-prompt-fix.txt` | 09'un tekrarı, düzeltilmiş prompt | sınır 0/32 aşıldı |
| `13-content-api-log.jsonl` | 11 ve 12 sırasındaki `api` log'u | 68 çağrı |

`08-api-log.jsonl` her çağrının Anthropic mesaj ID'sini, modelini, token sayılarını ve süresini içerir. 16 çağrı toplam 42.570 girdi ve 4.646 çıktı token'ı kullandı, 0,9-3,1 saniye sürdü. Liste fiyatıyla yaklaşık 0,007 dolar eder. İlk beş koşuda bu log henüz yoktu.

"Doğru", kuralın brief'le elle karşılaştırılması demektir. İfade edilemeyen bir koşulun `unsupported` olarak bildirilmesi de doğru sayıldı.

`13-content-api-log.jsonl` içindeki 68 çağrı 48.666 girdi ve 40.189 çıktı token'ı kullandı, 1,3-5,8 saniye sürdü; liste fiyatıyla yaklaşık 0,025 dolar. 09 ve 10'un log'u saklanmadı.

11'deki ve 12'deki koşular aynı anda yapıldı. Dil, betikteki basit kelime sayımıyla belirlendi; metinler dosyalarda görülebilir.

## İçerikte bulduğumuz hata
"Remind customers who left something in their cart..." brief'ine 09 ve 10'daki toplam 10 denemenin 5'inde Türkçe metin yazıldı. Prompt brief'lerin "genellikle Türkçe" olduğunu söylüyordu; bunu kaldırıp dil kuralını açıkça yazdık. Sonraki 10 denemenin (11 ve 12) hepsi İngilizce çıktı.

## Segmentte bulduğumuz hata
İlk koşuda "son 1 ayda kozmetik alanlara" ifadesi sipariş yerine sepet koşuluna çevrildi. Geçerli bir kural olduğu için backend doğrulaması bunu yakalayamaz. Prompt'a açık bir kural ekledik.

**Bunun hatayı giderdiği kanıtlanmış değil:** eski prompt da ikinci denemede 12/12 yaptı, yani hata ara sıra çıkıyor. Oranını eval setiyle ölçeceğiz.

01 ile 04 arasında seed verisi de değişti; kişi sayılarındaki fark bundandır.

## Tekrarlamak için
`.env` dosyasına `ANTHROPIC_API_KEY` yazıp uygulamayı başlatın, sonra Node.js ile:

```sh
node docs/claude-api/scripts/segment-briefs.js
node docs/claude-api/scripts/purchase-wording.js
node docs/claude-api/scripts/languages.js
node docs/claude-api/scripts/content-streaming.js
node docs/claude-api/scripts/content-language.js
```

Model her seferinde aynı cevabı vermeyebilir.
