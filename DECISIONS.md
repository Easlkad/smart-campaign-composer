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
