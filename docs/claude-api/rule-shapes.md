# "Veya" içeren kurallar: üç yapının karşılaştırması

1 Ocak 2027, `claude-haiku-5-5`. Ölçüm sırasında uygulama düz listeyi kullanıyordu; sonrasında ikinci turdaki gruplara geçti ([#7](../../DECISIONS.md)). Kod [`backend/experiments/ruleshape`](../../backend/experiments/ruleshape) altında.

## Ne karşılaştırıldı
| Yapı | Kural | "Veya" |
|---|---|---|
| Düz liste (o günkü) | hepsi "ve" ile bağlı koşullar | yazılamaz, "karşılanamadı" diye bildirilir |
| Ortak koşullar + gruplar | `conditions` ve `any_of`; müşteri ortak koşulların hepsine ve en az bir gruba uyar | tek blok; iki ayrı "veya" çarpılarak açılır |
| Ağaç | her düğüm üst düğümünün numarasını yazan düz bir liste | sınırsız iç içe |

Claude'un yapılandırılmış çıktısı özyinelemeli şemayı desteklemez; ağaç bu yüzden numaralı listedir.

## Nasıl ölçüldü
77 brief, her yapıda 3'er kez: 57 eski brief, "veya" içeren 14 brief (`compound`) ve "veya" içerse de düz kalması gereken 6 brief (`looks-compound`). Düz liste için uygulamanın kendi prompt'u kullanıldı.

- Kurallar yazılışlarına göre değil, seçtikleri müşteriye göre karşılaştırılır. "Ankara veya İzmir" iki grup olarak da tek şehir koşulu olarak da doğrudur.
- "Veya" brief'lerinde beklenen cevap tam kuraldır. Düz liste bunu yazamadığı için oradaki en iyi sonuç "eksik ama uyardı"dır.
- Prompt'lar yalnızca ayrı 4 brief ile denendi. Ana set ilk koşudan önce modele sorulmadı, sonuca göre beklenen cevap değiştirilmedi.

## Sonuç
| | Düz liste | Ortak + gruplar | Ağaç |
|---|---|---|---|
| "Veya" brief'leri, doğru kural | 0/42 | 36/42 | 38/42 |
| **"Veya" brief'leri, sessiz yanlış** | **0** | **6** | **4** |
| Düz kalması gerekenler | 15/18 | 18/18 | 18/18 |
| 57 eski brief | 168/171 | 170/171 | 168/171 |
| Eski brief'lerde sessiz yanlış | 0 | 0 | 0 |
| Ortanca / p95 süre | 2,2 / 4,7 sn | 2,4 / 4,2 sn | 2,4 / 4,2 sn |
| 231 brief'in maliyeti | $0,121 | $0,130 | $0,139 |

Ölçümden önce koyduğumuz eşik "veya" brief'lerinde en az %90 doğru ve düz listeden fazla sessiz yanlış olmamasıydı. **İki yeni yapı da eşiği geçemedi:** gruplar %86, ağaç %90, ikisinde de sessiz yanlış var.

## Sessiz yanlışlar yalnızca iki brief'te
**"Son 30 günde elektronik, giyim veya kozmetik alanlara yeni sezon indirimi."** Model boş kural döndürdü: uyarı yok, kampanya herkese gider. Gruplarda 3/3, ağaçta 1/3.

Aynı brief 5'er kez daha soruldu ([62](62-rule-shapes-trials.txt)):

| Prompt | Doğru |
|---|---|
| Ölçümdeki | 2/5 |
| "Teklifteki 'veya' müşteriyi anlatmaz" cümlesi olmadan | 5/5 |
| O cümleyle, ayrıca "herkes mi?" alanı sorularak | 4/5 |

Neden büyük olasılıkla bizim eklediğimiz bu cümle, ama 5 tekrar kesin konuşmaya yetmez. Modele "herkes mi?" diye sormak yeterli değil: bir cevapta yanlışlıkla "evet" dedi. Aynı türden 4 yeni brief, ölçümdeki prompt'la 8/8 doğruydu; hata her kategorili "veya"da çıkmıyor.

**"İzmir'de yaşayan, son 90 günde en az 3 sipariş veren ya da 2 yıldan uzun süredir üye olan müşterilerden herhangi birine davetiye."** İki yapı da 3 denemenin 3'ünde "İzmir ve (sipariş veya üyelik)" okudu; beklenen üçünden biriydi. Brief belirsiz yazılmış, bu okuma da savunulabilir. Yine de sayıldı, çünkü gerçek brief'ler de böyle olabilir. Bu brief çıkarılırsa gruplar 36/39, ağaç 38/39 olur.

## İkinci tur: yalnızca gruplar
Tek değişiklik, teklifle ilgili cümlenin prompt'tan çıkması. Aynı 77 brief'e, hiç sorulmamış 15 brief eklendi: 12 "veya", 3 düz kalması gereken. Her biri 3 kez soruldu ([63](63-rule-shapes-second-round.txt)).

| | Düz liste (1. tur) | Gruplar, 1. tur | Gruplar, 2. tur |
|---|---|---|---|
| "Veya" brief'leri, doğru kural | 0/42 | 36/42 | 75/78 (%96) |
| yalnızca 12 yeni brief | - | - | 36/36 |
| Sessiz yanlış | 0 | 6 | 3 |
| Düz kalması gerekenler | 15/18 | 18/18 | 27/27 |
| 57 eski brief | 168/171 | 170/171 | 166/171 |

- Kategori brief'i bu kez 3/3 doğru. Çıkarılan cümlenin koruduğu brief'ler (teklifteki "veya") onsuz da 6/6 doğru.
- Kalan 3 sessiz yanlışın hepsi yukarıdaki belirsiz İzmir brief'i. Aynı üç grubu açıkça sayan yeni brief 3/3 doğru.
- **Eşik harfiyen geçilmedi:** %90 aşıldı, ama sessiz yanlış 0 değil ve eski brief'lerde sonuç düz listenin 2 cevap altında. Eski brief'lerdeki 5 hatanın hepsinde uyarı var ve 4'ünde kuralın kendisi doğru (gereksiz uyarı veya eksik koşul numarası). Aynı yapı ilk turda 170/171 almıştı; bu kadar fark 3 tekrarda koşudan koşuya değişiyor.
- **Belirsizliği modele bildirtmek işe yaramadı:** Bunu isteyen bir prompt, iki belirsiz deneme brief'inde 4 cevabın hiçbirinde uyarmadı ([62](62-rule-shapes-trials.txt), son bölüm). Bu yüzden kullanılmadı.

### Uygulamaya geçiş
Uygulamanın prompt'u ve şeması ikinci turdakinin aynısıdır. Kayıtlı 276 cevap Claude'a sorulmadan uygulamanın kendi kodundan geçirildi; hepsi ölçümdeki kuralla aynı müşterileri seçiyor (`TestTheApplicationReadsTheMeasuredAnswers`).

**Mesajlar:** Gruplu kitlede yalnızca bazı gruplar için doğru olan bir şey herkese yazılmamalı ("sepetindeki ürünler"). Prompt'a bunu söyleyen bir cümle eklendi ve 4 brief cümleyle ve cümlesiz 5'er kez soruldu ([65](65-content-with-groups.txt), [66](66-content-with-groups-old-prompt.txt)): 19/20 ve 18/20. **Bu fark cümlenin işe yaradığını göstermez**; zararı da görülmedi. Her iki koşuda da sepet veya şehir, herkes için geçerli olmadıkça yazılmadı. Kalan hata aynı brief'te: "90 gündür almayan ya da yeni üye olan" kitleye "sizi özledik". Kod yalnızca belirli ifadeleri arar; "sizi tekrar aramızda görmek isteriz" gibi daha hafif olanları saymaz.

## Gruplar mı, ağaç mı?
İki yapı arasındaki 2 cevaplık farkın tamamı kategori brief'inden geliyor; 3 tekrarla bu bir üstünlük sayılmaz. Ağacın yazabildiği ama grupların yazamadığı bir brief çıkmadı. "İki ayrı veya" brief'inde gruplar da 3/3 doğruydu.

## Alan sırası sonucu değiştiriyor
İlk denemede şemadaki alanlar alfabetikti ve 4 deneme brief'inde gruplar 3/4, ağaç 1/4 aldı. Model alanları şemadaki sırayla yazdığı için ortak koşullardan önce grupları yazmak zorundaydı. Sıra düzeltilince ikisi de 4/4 oldu.

## SQL hızı
500 bin müşteriyle ([sorgular ve süreler](../performance/README.md#veya-içeren-kurallar)): "veya" sorguları 0,25-1,8 saniye, düz olanlar 0,1-0,9 saniye. "İki ayrı veya"yı gruplara çarpmak, ağacın yazdığı biçimin yaklaşık iki katı sürdü (1,7 ve 0,9 saniye), sonuç aynı.

## Sınırlar
- Brief'leri bu projeyi yazan kişi/araç hazırladı ve her biri 3 kez soruldu.
- Atlanan bir "veya" seçeneğinin kitleyi daralttığını söylemek için modelin parçanın yerini de bildirmesi gerekir. Bu ölçülmedi; uygulama bu durumda yön söylemez.
- Düzenleme ekranı denenmedi.

## Tekrarlamak için
Kayıtlı cevapları Claude'a sormadan yeniden puanlamak (`backend/experiments/ruleshape` içinde):

```sh
go run . -rejudge -shape groups -answers ../../../docs/claude-api/61-rule-shapes-answers.jsonl \
  -cases existing_cases.json,compound_cases.json
```

`existing_cases.json`, eval setinin ölçüm günündeki halidir.

`-rejudge` olmadan ve `ANTHROPIC_API_KEY` ile Claude'a sorar; düz liste artık yalnızca yeniden puanlanabilir. İlk tur denemelerle birlikte $0,42, ikinci tur $0,16 tuttu.
