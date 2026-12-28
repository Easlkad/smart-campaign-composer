# Gerçek Claude API denemeleri

Uygulama 28 Aralık 2026'da gerçek Claude API'siyle, `claude-haiku-5-5` modeliyle denendi. Dosyalar elle düzenlenmemiş ham çıktılardır (yalnızca satır sonları LF yapıldı). Koşular aynı zamanda `ai-sessions/` altındaki session kaydında da yer alacak.

## Koşular
Hepsi `POST /segments/compose` ucuna gider: brief → Claude → doğrulama → kişi sayısı.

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

`08-api-log.jsonl` her çağrının Anthropic mesaj ID'sini, modelini, token sayılarını ve süresini içerir. 16 çağrı toplam 42.570 girdi ve 4.646 çıktı token'ı kullandı, 0,9-3,1 saniye sürdü. Liste fiyatıyla yaklaşık 0,007 dolar eder. İlk beş koşuda bu log henüz yoktu.

"Doğru", kuralın brief'le elle karşılaştırılması demektir. İfade edilemeyen bir koşulun `unsupported` olarak bildirilmesi de doğru sayıldı.

## Bulduğumuz hata
İlk koşuda "son 1 ayda kozmetik alanlara" ifadesi sipariş yerine sepet koşuluna çevrildi. Geçerli bir kural olduğu için backend doğrulaması bunu yakalayamaz. Prompt'a açık bir kural ekledik.

**Bunun hatayı giderdiği kanıtlanmış değil:** eski prompt da ikinci denemede 12/12 yaptı, yani hata ara sıra çıkıyor. Oranını eval setiyle ölçeceğiz.

01 ile 04 arasında seed verisi de değişti; kişi sayılarındaki fark bundandır.

## Tekrarlamak için
`.env` dosyasına `ANTHROPIC_API_KEY` yazıp uygulamayı başlatın, sonra Node.js ile:

```sh
node docs/claude-api/scripts/segment-briefs.js
node docs/claude-api/scripts/purchase-wording.js
node docs/claude-api/scripts/languages.js
```

Model her seferinde aynı cevabı vermeyebilir.
