# Smart Campaign Composer

Pazarlamacının brief'ini Claude ile segment kuralına ve SMS/email içeriğine çeviren, onay sonrası mesajları kuyruktan mock provider'a gönderip durumu canlı gösteren sistem. Go + Vue 3 + Postgres.

## Çalışma şekli
- Küçük adımlarla ilerle. Her adımda diff'i göster, kullanıcı onaylamadan commit atma.
- Commit'ler küçük ve tek bir anlamlı değişiklik içerir. Squash, rebase ve force push yasak.
- Tasarım kararı veya tradeoff çıkarsa seçenekleri ve önerini sun, kararı kullanıcı verir. Karar `DECISIONS.md`'ye işlenir.
- Gerçek Claude API'siyle yapılan denemelerin ham çıktısını ve log'unu `docs/claude-api/` altına koy. Kanıtı olmayan iddia yazma.
- Yeni bir kütüphane eklemeden önce alternatifleriyle karşılaştır ve onay al. Standart kütüphane de her zaman bir seçenektir.

## Kod kuralları
- Önce okunabilirlik: açık isimler, kısa fonksiyonlar, erken dönüş. Zekice ama zor okunan koddan kaçın.
- DRY: aynı kural tek yerde yaşar. Tesadüfen benzeyen kodu ise zorla birleştirme.
- SOLID: her paketin tek sorumluluğu olur. Interface'ler küçüktür ve kullanan tarafta tanımlanır, bağımlılıklar constructor'dan verilir.
- Kod ve tanımlayıcılar İngilizce, dokümanlar Türkçe. Yorum, kodun söyleyemediği nedeni anlatır.

## Bozulmaması gerekenler
- LLM çıktısı güvenilmez girdidir: backend'de doğrulanmadan kullanılmaz, asla SQL olarak çalıştırılmaz.
- LLM'e son kullanıcı verisi gönderilmez. Brief'teki kişisel veri, Claude'a gitmeden backend'de engellenir.
- İzin, gönderimden hemen önce tekrar kontrol edilir.
- Aynı mesaj aynı kişiye iki kez gitmez; 100 msg/s kanal limiti tüm worker'lar için ortaktır.
- Uygulama `.env` olmadan mock LLM ile açılır. Testler API key istemez.

## Ortam
- Docker, WSL içindeki Ubuntu'da çalışır: `wsl -d Ubuntu`. Docker Desktop yok.
- Makinede başka Postgres'ler ve projeler var; onların container'larına dokunma.
- Host portları yalnızca `127.0.0.1`'e açılır ve env ile değiştirilebilir: web 18080, api 18081, mock-provider 18082, Postgres 15432.
