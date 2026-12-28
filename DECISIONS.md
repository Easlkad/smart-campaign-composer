# Kararlar

Her kayıt: ne seçildi, neden, neyden vazgeçildi, ne olursa yeniden bakılır.

## 1. Kuyruk: Kafka yerine Postgres

**Karar:** Gönderim kuyruğu bir Postgres tablosudur. Worker'lar işleri `FOR UPDATE SKIP LOCKED` ile alır.

**Neden:**
- Kampanya onayı ile mesajların kuyruğa yazılması tek transaction'da olur. Kafka'da aynı güvence için outbox gerekir.
- Gecikmeli retry bir zaman kolonudur. Kafka'da retry topic'leri gerekir.
- Tekrar engelleme, güncel izin ve ortak hız limiti zaten paylaşılan bir veritabanı ister.
- Üst sınır iki kanalda toplam 200 msg/s; bu hacim Kafka gerektirmez.

**Bedeli:** Kuyruk yükü ana veritabanına biner ve mesaj akışı baştan oynatılamaz.

**Yeniden bakılır:** Hacim Postgres'i zorlarsa, aynı olayları birden çok sistem tüketecekse veya replay gerekirse.

## 2. Migration: ayrı, tek seferlik servis

**Karar:** Şemayı `migrate` servisi günceller ve çıkar. `api` ve worker'lar o başarıyla bitince başlar.

**Neden:** Birden çok kopya aynı anda migration çalıştırmaya kalkmaz, hata tek yerde görünür ve `api` şema değiştirmez.

**Bedeli:** Compose'da bir servis daha olur.

## 3. Go kütüphaneleri

- **HTTP:** `net/http`. Yol parametrelerini ve SSE'yi destekliyor; `chi` ve `gin` az sayıda endpoint için gerekli değil.
- **Postgres:** `pgx`. Kuyruk ve hız limiti sorguları açıkça görünür; GORM bunları gizler, `sqlc` dinamik segment sorgusuna uymaz.
- **Migration:** `goose`. Up ve down tek dosyada durur, dosyalar binary'ye gömülür.
- **Log ve test:** standart kütüphane (`slog`, `testing`).
