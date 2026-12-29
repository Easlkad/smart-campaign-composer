# Smart Campaign Composer

Pazarlamacının doğal dille yazdığı brief'i Claude ile hedef kitleye ve SMS/email mesajlarına çeviren, onaydan sonra gönderip durumu canlı gösteren sistem. Go, Vue 3, Postgres ve Redis kullanır.

> Geliştirme sürüyor. Şu an brief'ten segment kuralı, kişi sayısı ve SMS/email içeriği üretiliyor, hedef kitle ve metinler arayüzde düzenlenip onaylanıyor, worker'lar mesajları mock provider'a gönderiyor ve durum canlı izleniyor.

## Kurulum
Yalnızca Docker gerekir:

```sh
docker compose up --build
```

Veritabanı şeması ve 5.000 sahte müşteri kendiliğinden hazırlanır. Arayüz `http://localhost:18080`, API `http://localhost:18081` adresinde açılır.

```sh
curl http://localhost:18081/segments/compose \
  -d '{"brief":"Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'\''daki kullanıcılar"}'
```

İçerik, yazıldıkça akar:

```sh
curl -N http://localhost:18081/content/compose \
  -d '{"brief":"Herkese %30 indirim duyur, samimi olsun","rule":{"conditions":[]}}'
```

- `.env` olmadan uygulama **mock LLM** ile çalışır. Mock yalnızca birkaç Türkçe kalıbı tanır, gerçek dil anlama yeteneği yoktur. Brief kutusunun altındaki 4 örnek onunla da çalışır; "Karşılanamayan istek" uyarı ve açık onay adımını gösterir.
- Gerçek Claude için `cp .env.example .env` yapıp `ANTHROPIC_API_KEY` değerini doldurun. Hangi modelin çalıştığını `GET /info` gösterir.
- Bütün kullanıcılar birlikte saatte en fazla 200 Claude çağrısı yapabilir; `LLM_CALLS_PER_HOUR` ile değişir.
- Portlar `.env` ile değiştirilebilir.
- Seed tarihleri ilk kurulum anına göredir. Veritabanı uzun süre beklediyse "son 30 gün" kitleleri küçülür; `docker compose down -v` sıfırlar.

## Testler

```sh
make test
```

`make` yoksa: `docker compose run --rm --build backend-test` ve `docker compose run --rm --build web-test`. API key gerekmez; veritabanı testleri ayrı, geçici Postgres ve Redis'te koşar.

## Gönderim
Onaylanan mesajları 2 worker, kanal başına saniyede en fazla 100 mesaj sınırıyla gönderir. Mock provider bilerek hata üretir; ne gördüğünü `curl http://localhost:18082/stats` gösterir. `.env` içindeki `PROVIDER_IDEMPOTENT` ve `PROVIDER_FAILURES` davranışını değiştirir.

Worker öldürülürken, provider donarken veya anahtarı reddederken, Redis ve Postgres takılırken yapılan denemelerin sonuçları [docs/delivery](docs/delivery/README.md) altında.

## Health ve metrikler

```sh
curl http://localhost:18081/health/ready
curl http://localhost:18081/metrics
docker compose exec --index 1 worker wget -qO- http://127.0.0.1:8080/metrics
```

Worker'lar dışarı port açmaz. Metriklerin listesi [DECISIONS.md](DECISIONS.md) #20'de.

## Arayüzü geliştirmek
`docker compose up` çalışırken, Node.js 24 ile:

```sh
cd web && npm install && npm run dev
```

## Gerçek Claude API denemesi
Uygulama `claude-haiku-5-5` ile gerçek API'ye karşı denendi. Ham çıktılar, Anthropic mesaj ID'lerini içeren log ve bulduğumuz hata [docs/claude-api](docs/claude-api/README.md) altında.

## Eval seti
`make eval`, 59 segment ve 16 içerik brief'ini 3'er kez sorup beklenen cevaplarla karşılaştırır. Anahtar yoksa mock'u ölçer. Haiku sonuçları: [docs/claude-api](docs/claude-api/README.md#eval-seti).

## Ölçekleme
İki API ve beş worker ile: `API_PORT=18081-18082 docker compose up --scale api=2 --scale worker=5`. Kanal başına hız ortak olduğu için worker eklemek gönderimi hızlandırmaz. Büyük veriyle ölçümler: [docs/performance](docs/performance/README.md).

## Kararlar
Önemli kararlar ve nedenleri [DECISIONS.md](DECISIONS.md) dosyasında.
