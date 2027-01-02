# Smart Campaign Composer

Pazarlamacının doğal dille yazdığı brief'i Claude ile hedef kitleye ve SMS/email mesajlarına çeviren, onaydan sonra gönderip durumu canlı gösteren sistem. Go, Vue 3, Postgres ve Redis kullanır.

- **Kurup denemek:** [Kurulum](#kurulum)
- **Nasıl çalıştığı:** [Mimari](#mimari)
- **Neyin eksik olduğu:** [Neler yapılmadı](#neler-yapılmadı)
- **Neden böyle yapıldığı:** [DECISIONS.md](DECISIONS.md)

## Kurulum
Yalnızca Docker gerekir:

```sh
docker compose up --build
```

Veritabanı şeması ve 5.000 sahte müşteri kendiliğinden hazırlanır. Arayüz `http://localhost:18080`, API `http://localhost:18081` adresinde açılır.

| Demo hesabı | Parola | Yapabildiği |
|---|---|---|
| `demo-pazarlama` | `demo-pazarlama` | Kampanya yazar, düzenler, onaya gönderir, durdurur |
| `demo-onay` | `demo-onay` | Bunlara ek olarak onaylar |

```sh
curl -c session.txt http://localhost:18081/session -d '{"username":"demo-onay","password":"demo-onay"}'
curl -b session.txt http://localhost:18081/segments/compose \
  -d '{"brief":"Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'\''daki kullanıcılar"}'
```

İçerik, yazıldıkça akar:

```sh
curl -N -b session.txt http://localhost:18081/content/compose \
  -d '{"brief":"Herkese %30 indirim duyur, samimi olsun","rule":{"conditions":[]},"language":"tr","main_language":"tr"}'
```

- `.env` olmadan uygulama **mock LLM** ile çalışır. Mock yalnızca birkaç Türkçe ve İngilizce brief kalıbı tanır, gerçek dil anlama yeteneği yoktur; metinleri altı dilde hazırdır, başka bir dil istenirse İngilizce yazar. Brief kutusunun altındaki 5 örnek onunla da çalışır; "Karşılanamayan istek" uyarı ve açık onay adımını gösterir.
- Gerçek Claude için `cp .env.example .env` yapıp `ANTHROPIC_API_KEY` değerini doldurun. Hangi modelin çalıştığını `GET /info` gösterir.
- Bütün kullanıcılar birlikte saatte en fazla 200 Claude çağrısı yapabilir; `LLM_CALLS_PER_HOUR` ile değişir. Bir kampanyanın baştan sona bir kez yazılması, varsayılan altı dilin hepsi seçilirse **en fazla 16 çağrıdır**, yani bir saate en az 12 kampanya sığar. İki dilde 6 çağrıdır:

  | | En fazla | Türkçe brief, iki dilli kitle |
  |---|---|---|
  | Hedef kitle (cevap geçersizse bir kez daha sorulur) | 2 | 1 |
  | A metinleri (seçilen her dil ve listede yoksa brief'in dili) | 7 | 2 |
  | B metinleri (yalnızca A/B testinde) | 7 | 2 |

  "Mesajları baştan yaz" metin çağrılarını, brief'i yeniden çözdürmek hepsini tekrarlar; tekrar sayısının kampanya başına sınırı yoktur. Metin düzenlemek çağrı yapmaz. SDK'nın geçici hatalardaki kendi denemeleri bu sayıya girmez.
- Portlar `.env` ile değiştirilebilir.
- Seed tarihleri ilk kurulum anına göredir. Veritabanı uzun süre beklediyse "son 30 gün" kitleleri küçülür; `docker compose down -v` sıfırlar.

### Yeni sürüme geçmek
Veritabanı, yeni API açılmadan önce yükseltilir. Eski API o sırada çalışıyorsa yaptığı işlemler kampanya geçmişine yazılmaz, eski worker'ların bitirdiği kampanyaların bitiş zamanı da eksik kalır. Bu yüzden önce ikisi durdurulur:

```bash
docker compose exec -T postgres pg_dump -U campaign -Fc campaign > yedek.dump
docker compose stop api worker
docker compose up -d --build
```

- **Kesinti:** Yeni API açılana kadar arayüz çalışmaz. Gönderim durur, yeni worker'lar kuyrukta kaldığı yerden devam eder. 300 bin kampanyada yükseltme 60 saniye sürdü.
- **Yarıda kalırsa:** Yeni API ve worker açılmaz. Son komut tekrar çalıştırılınca kaldığı yerden devam eder; o arada eski sürümü başlatmayın.
- **Geri almak geçmişi siler:** Geçmişi ekleyen migration geri alınırsa tablo da kaldırılır. Bu yüzden yedek alınmadan geri alınmamalıdır.

## Mimari

```mermaid
flowchart LR
  B[Tarayıcı<br>Vue 3] --> N[nginx] --> A[API<br>Go]
  A -->|brief ve kural| C[Claude veya mock]
  A --> P[(Postgres<br>kampanyalar ve kuyruk)]
  A --> R[(Redis)]
  W[Worker x2<br>Go] --> P
  W -->|ortak hız limiti| R
  W --> M[Mock provider<br>SMS ve email]
```

1. **Hedef kitle:** Claude, brief'i sabit bir şemaya uyan JSON kurala çevirir. Backend kuralı doğrular ve parametreli SQL'e kendisi dönüştürür; modelin yazdığı hiçbir şey SQL olarak çalışmaz. Çevrilemeyen kısımlar nedeniyle birlikte gösterilir ve açıkça kabul edilmeden kampanya onaylanamaz.
2. **İçerik:** SMS ve email yazıldıkça ekrana akar (SSE). Uzunluk ve değişkenler hem ekranda hem backend'de denetlenir. Önizlemeyi backend, gönderimde kullandığı kodla üretir.
3. **Onay:** Pazarlamacı kampanyayı onaya gönderir, onaylayıcı onaylar. Sonradan yapılan bir değişiklik talebi düşürür ([#50](DECISIONS.md)). Alıcılar onay anında dondurulur. Her mesajı Postgres'te bir satır olarak worker'lar arka planda yazar; ilk mesajlar çıkarken kalanlar hazırlanır ([#39](DECISIONS.md)). Aynı kampanyayı iki kez onaylamak ikinci bir liste oluşturmaz.
4. **Gönderim:** Worker'lar satırları `FOR UPDATE SKIP LOCKED` ile paylaşır. İzin ve kural, gönderimden hemen önce tekrar kontrol edilir. Hız limiti Redis'te ortaktır. Geçici hatalar artan beklemeyle yeniden denenir, provider çökerse devre kesici gönderimi durdurur.
5. **İzleme:** Durum SSE ile saniyede bir yenilenir. Sayım Redis'te paylaşılır, izleyen sayısı veritabanı yükünü artırmaz. Biten bir kampanyanın sayıları saklanır, kampanya listesi yalnızca sürenleri sayar ([#47](DECISIONS.md)).

| Klasör | İçerik |
|---|---|
| `backend/cmd` | Çalışan programlar: api, worker, migrate, seed, user, delete-customer, mock-provider, eval |
| `backend/internal` | İş kuralları (`segment`, `content`, `campaign`, `delivery`, `account`) ve bağlantılar (`postgres`, `redisstate`, `llm`, `httpapi`) |
| `web/src` | Arayüz: `screens`, `components`, `navigation`, `api` |
| `docs` | Gerçek Claude, gönderim ve performans denemelerinin kanıtları |
| `ai-sessions` | Claude Code oturum kaydı, kişisel bilgiler maskelenmiş |

## Testler

```sh
make test
```

`make` yoksa: `docker compose run --rm --build backend-test` ve `docker compose run --rm --build web-test`. API key gerekmez; veritabanı testleri ayrı, geçici Postgres ve Redis'te koşar.

`make check` kodu `staticcheck` ile inceler, Go ve npm paketlerinde bilinen açık (npm'de yalnızca kritik olanlar), git geçmişinde de anahtar arar. İkisi de işlerini aynı anda koşar.

GitHub Actions, `main`'e her push'ta ve her pull request'te bunların hepsini koşar, ayrıca uygulamayı `.env` olmadan açıp dener ([ci.yml](.github/workflows/ci.yml), [security.yml](.github/workflows/security.yml)). Açık taraması her pazartesi de koşar ([#27](DECISIONS.md)).

## Gönderim
Onaylanan mesajları 2 worker, kanal başına saniyede en fazla 100 mesaj sınırıyla gönderir. Mock provider bilerek hata üretir; ne gördüğünü `curl http://localhost:18082/stats` gösterir. `.env` içindeki `PROVIDER_IDEMPOTENT` ve `PROVIDER_FAILURES` davranışını değiştirir.

**Güvenlik:** Brief'te cep telefonu, kişisel email, TC kimlik no, IBAN veya kart numarası varsa Claude'a gönderilmez. Claude zararlı bir kampanyayı reddederse neden gösterilir ve hiçbir dilde yeni metin kaydedilmez. Kayıtlı bir kampanya reddedilirse kalıcı olarak onaya kapanır.

**Giriş ve yetki:** Pazarlamacı yazar ve onaya gönderir, yalnızca onaylayıcı onaylar; durdurmayı ikisi de yapabilir. Onaylayıcı kendi kampanyasını doğrudan, başkasınınkini ancak onaya gönderilmişse onaylar. Oluşturan, onaya gönderen, onaylayan ve durduran kişi kampanyada görünür. Oturum 1 saat kullanılmazsa, her durumda 12 saat sonra biter; aynı kişi yeniden girerse sayfadaki kaydedilmemiş iş durur. Uçlar ve hatalar: [docs/api/auth.md](docs/api/auth.md), kararlar: [#48, #50, #51](DECISIONS.md).

**Kampanya listesi:** Açılışta kampanyalar durumlarına göre gruplanır. Brief'te arama, durum, oluşturan ve tarih filtreleri ile "Bütün kampanyalar" sayfalı düz bir liste açar. Seçimler adreste durur, bu yüzden geri tuşu, yenileme ve paylaşılan link aynı listeyi açar. Uçlar: [docs/api/campaign-list.md](docs/api/campaign-list.md), kararlar: [#53, #54](DECISIONS.md).

**"Veya" ve A/B uyarısı:** Belirsiz bir "veya" için bütün okumalar kişi sayısıyla sorulur. B'nin email konusu A'ya çok benziyorsa engellemeyen bir uyarı çıkar. Sözleşme: [docs/api/readings-and-warnings.md](docs/api/readings-and-warnings.md), karar: [#36](DECISIONS.md).

**Doğal dille düzenleme:** Taslağın üstündeki "Ne değişsin?" kutusuna istenen değişiklik yazılır: "İzmir'i de ekle, SMS'i daha samimi yap". Ekran kural, metin ve kitle farkını, yapılamayan kısımlarla birlikte gösterir; öneri kabul edilene kadar kampanya değişmez. Metinlerin altındaki düğmeler aynı yolla kısaltır, tonu değiştirir veya üç alternatif yazdırır, boş bir dil ana dildeki metinden çevrilebilir. Kabul edilen metin talimatlarına sonraki yazımlar da uyar, istenirse silinirler. Mock yalnızca birkaç kalıp tanır ve istenen tonu üretmez. Sözleşme: [docs/api/campaign-edits.md](docs/api/campaign-edits.md), kararlar: [#59, #60](DECISIONS.md).

**Kampanya geçmişi:** Her kayıt, kimin ne zaman yaptığıyla birlikte saklanır ve değiştirilemez. Onay, zamanlama, iptal ve durdurma da oradadır. Kampanyanın üstündeki özet kimin oluşturduğunu, onayladığını ve durdurduğunu gösterir; "Geçmiş" bütün olayları açar. Oradan iki sürüm karşılaştırılır, taslak eski bir sürüme döndürülür veya onaylanan hali okunur. Uçlar: [docs/api/campaign-history.md](docs/api/campaign-history.md), kararlar: [#55, #56](DECISIONS.md).

**Raporlar:** `GET /reports/now`, `/reports/summary` ve `/reports/campaigns` bir dönemde kaç mesajın gönderildiğini, kaçının neden gönderilemediğini ve sürmekte olan kampanyaları verir. Mesajlar her açılışta sayılmaz; worker sonuçları yaklaşık dakikada bir özet tabloya yazar. Uçlar: [docs/api/reports.md](docs/api/reports.md), karar: [#61](DECISIONS.md).

- **Kullanıcı eklemek:** `docker compose run --rm --build user add ayse approver Ayşe Yılmaz` parolayı bir kez gösterir. Tekrarlamak yeni parola verir ve açık oturumları kapatır. Kapatmak: `user disable ayse`.
- **Demo dışında:** `.env` içinde `DEMO_USERS=false` demo hesaplarını kapatır, HTTPS arkasında `SECURE_COOKIES=true` gerekir.

**Linkler:** Mesajlarda yalnızca `.env` içindeki `TRUSTED_SITES` adreslerine, `https://` ile link verilebilir (varsayılan `magaza.example`; alt siteler ayrıca yazılır). Başka bir link, `https://` eksiği veya linkin içinde müşteri bilgisi varsa kampanya onaylanamaz. Worker her mesajı göndermeden önce güncel listeye yeniden bakar ([#37](DECISIONS.md)).

**Dil:** Mesajlar `.env` içindeki `LANGUAGES` dillerinde yazılabilir (varsayılan Türkçe, İngilizce, Almanca, Fransızca, İspanyolca, İtalyanca). Yeni dil eklemek için kod değişmez. Pazarlamacı her kampanyanın dillerini seçer; öneri, kitlede konuşulan dillerdir. Ana dil brief'in dilidir; dili bilinmeyen veya dili seçilmemiş müşteri ana dildeki metni alır. Onay ekranı her dilden kaç kişinin hangi metni alacağını gösterir. Örnek müşterilerin %84'ü Türkçe, %11'i İngilizce, %2'si Almanca, %1'er'i Fransızca, İspanyolca ve İtalyanca konuşur ([#58, #60](DECISIONS.md)).

**Müşteri silmek:** `docker compose run --rm --build delete-customer <müşteri-id>` kişisel verileri temizler ve izinleri geri çeker; satır, mesajlar ve istatistikler için kalır. Bekleyen mesajları gönderilmez, panelde "atlandı" görünür. Tekrarlamak zararsızdır ([#41](DECISIONS.md)).

**A/B testi (isteğe bağlı):** Mesajların altındaki "A/B testi ekle" ile ikinci bir metin yazdırılır. B'nin açısı fayda, merak, aciliyet veya hatırlatma olarak seçilir ve bütün dillerde aynıdır. Kitle kampanya ve kişiye göre yaklaşık yarı yarıya bölünür; aynı kişi SMS ve email'de aynı metni alır. Ekran metin başına kişi ve gönderim sayısını gösterir. **Kazanan metin seçilemez:** sistem tıklama verisi toplamaz ve sahte tıklama üretmez ([#31](DECISIONS.md)).

Onayda ileri bir başlama saati seçilebilir (Türkiye saati, en fazla 30 gün sonrası). Seçilen saat gönderimin **başlama** saatidir, bitişi değil: kuyrukta başka kampanya varsa ilk mesaj gecikebilir ([#29](DECISIONS.md)).

Gönderilen bir kampanya, durum panelinden kalıcı olarak durdurulabilir. Bekleyen mesajlar iptal edilir, o anda yolda olanlar tamamlanır ([#28](DECISIONS.md)).

Worker öldürülürken, kampanya durdurulurken, provider donarken veya anahtarı reddederken, Redis ve Postgres takılırken yapılan denemelerin sonuçları [docs/delivery](docs/delivery/README.md) altında.

## Health ve metrikler

```sh
curl http://localhost:18081/health/ready
curl http://localhost:18081/metrics
docker compose exec --index 1 worker wget -qO- http://127.0.0.1:8080/metrics
```

Worker'lar dışarı port açmaz. Metriklerin listesi [DECISIONS.md](DECISIONS.md) #20'de.

Metrikleri toplayan ve alarmları hesaplayan Prometheus ile Grafana panosu isteğe bağlıdır:

```sh
docker compose --profile monitoring up --build
```

Pano: <http://localhost:18091>, giriş istemez ve salt okunurdur ([ekran görüntüsü](docs/monitoring/dashboard.png)). Alarmlar: <http://localhost:18090/alerts>. Her birinin gerçek bir arızada çaldığı denendi: [docs/monitoring](docs/monitoring/README.md).

## Arayüzü geliştirmek
`docker compose up` çalışırken, Node.js 24 ile:

```sh
cd web && npm install && npm run dev
```

## Gerçek Claude API denemesi
Uygulama `claude-haiku-5-5` ile gerçek API'ye karşı denendi. Ham çıktılar, Anthropic mesaj ID'lerini içeren log ve bulduğumuz hata [docs/claude-api](docs/claude-api/README.md) altında.

## Eval seti
`make eval`, 102 segment ve 33 içerik brief'ini 3'er kez sorup beklenen cevaplarla karşılaştırır. Kuralların seçtiği müşterileri ve mesajların izinli kişilere gittiğini de sabit 115 müşteriyle denetler. Anahtar yoksa mock'u ölçer. Kötü niyetli 34 ve normal 22 brief ayrı çalışır: `docker compose run --rm --build -T eval -safety` ([rapor](docs/claude-api/safety.md)). Haiku sonuçları: [docs/claude-api](docs/claude-api/README.md#eval-seti).

## Ölçekleme
İki API ve beş worker ile: `API_PORT=18081-18082 docker compose up --scale api=2 --scale worker=5`. Kanal başına hız ortak olduğu için worker eklemek gönderimi hızlandırmaz. API en fazla 10, worker en fazla 4 veritabanı bağlantısı açar ve Postgres toplam 100 kabul eder: bir API ile 20 worker sığar. Büyük veriyle ölçümler: [docs/performance](docs/performance/README.md).

## Kararlar
Önemli kararlar ve nedenleri [DECISIONS.md](DECISIONS.md) dosyasında.

## Neler yapılmadı

**Bilerek kapsam dışı bırakılanlar**
- **Yetki iki rolle sınırlı.** Giriş yapan herkes bütün kampanyaları görür ve düzenler; onaylayıcı kendi yazdığını da onaylayabilir. Ekip, tek oturum (SSO), iki adımlı giriş ve ekrandan kullanıcı yönetimi yok.
- **Gerçek SMS/email provider'ı yok.** Gönderim yalnızca mock provider'a yapılır.
- **Alarmlar bildirim göndermez.** Prometheus ve Grafana ekranında görünürler; Slack veya email'e bağlı değildirler. Tracing yok ([#35](DECISIONS.md)).

**Bilinen sınırlar**
- "Veya" içeren bir kitlede mesaj bazen yalnızca bir gruba uyar: "90 gündür almayan ya da yeni üye olan" kitleye "sizi özledik" yazılabilir. Metni onaydan önce okumak gerekir ([ölçüm](docs/claude-api/rule-shapes.md)).
- "İzmir'de yaşayan, 3 sipariş veren ya da 2 yıllık üye olan" gibi iki türlü okunabilen bir brief'te Claude sormaz, birini seçer. Bu yüzden ekran olası okumaları kişi sayılarıyla gösterir ve biri seçilmeden kampanya onaylanamaz. Claude "veya"yı tamamen "ve"ye çevirirse bu soru çıkmaz ([#36](DECISIONS.md)).
- Bir kişi iki ayrı kampanyanın kitlesindeyse iki kampanyadan da mesaj alır. Tekrar koruması kampanya içindedir.
- Kampanyalar aynı kuyruğu paylaşır; hız paylaşıldığı için büyük bir kampanya sürerken diğerleri daha yavaş gönderilir ([#38](DECISIONS.md)).
- Provider tekrar anahtarını desteklemiyorsa cevabı kaybolan mesaj yeniden gönderilmez, "belirsiz" sayılır ([#16](DECISIONS.md)).
- Provider anahtarı uzun süre reddederse, o sırada denenmiş bir mesaj sonraki ilk geçici hatada başarısız sayılabilir.
- Brief "mesajlar İngilizce olsun" dese de herkes kendi dilindeki metni alır; bu, onayda kabul edilmesi gereken bir uyarı olarak gösterilir. Ana dil elle değiştirilemez.
- Bir öneri yalnızca bütünüyle kabul edilir ve bir saat saklanır. Kampanya o arada değişirse geçersizleşir ve yeniden istenir ([#59](DECISIONS.md)).
- Talimatla düzenleme, çeviri ve alternatifler gerçek Claude ile henüz denenmedi, yalnızca mock ile ([#59](DECISIONS.md)).
- Brief'te kişinin yalnızca adı veya adresi varsa kod bunu tanımaz ve brief Claude'a gider. Elle yazılan metin zararlılık açısından denetlenmez ([#32](DECISIONS.md)).
- A/B testinde bölünme küçük kitlelerde yarıdan belirgin biçimde kayabilir; tek kişilik kitlede metinlerden birini kimse almaz. Ekran bunu söyler ama onayı engellemez.
- Onay talebi kampanya düzenlenmeden geri çekilemez. Onaylayıcıya bildirim gitmez, listeye bakması gerekir ([#50](DECISIONS.md)).
- Zamanlanmış kampanyanın saati onaydan sonra değiştirilemez; kampanya iptal edilip yenisi açılır.
- Zamanlanmış kampanyanın alıcıları onayda belirlenir. Başlama saatine kadar kitleye yeni girenler mesaj almaz.
- Durdurulan kampanya yeniden başlatılamaz. Aynı kitleye yeni kampanya açılırsa, mesajı almış olanlara tekrar gider.
- Gruplu kampanya listesi en yeni 50 kaydı ve en uzun süredir onay bekleyen 50 kaydı gösterir; kalanlar arama veya "Bütün kampanyalar" ile bulunur. Sıralama yalnızca oluşturma tarihine göredir ve 1.000'den fazla sonuçta kesin toplam yazılmaz ([#53](DECISIONS.md)).
- Geçmiş açıkken başkasının yaptığı değişiklik kendiliğinden görünmez; sayfa yenilenince, bir düzenleme kaydedilince veya eski sürüme dönülmek istenince fark edilir. Durdurma ve bitiş ise canlı gelir ([#56](DECISIONS.md)).
- Arayüz klavye, büyük yazı ve yüksek karşıtlıkla denendi, ama gerçek bir ekran okuyucuyla (NVDA, VoiceOver gibi) denenmedi ([#54](DECISIONS.md)).
- Yeni sürüme geçerken önce eski worker'lar kapatılmalıdır: eski bir worker, biten bir kampanya sonradan değişirse listede saklanan sayıyı silmez ([#47](DECISIONS.md)).
- Yazarken gösterilen metin uzunluğu bütün müşterilere göre hesaplanır, kitle için biraz fazla olabilir. Onayı yalnızca kitlenin kendi uzunluğu engeller ([#46](DECISIONS.md)).
