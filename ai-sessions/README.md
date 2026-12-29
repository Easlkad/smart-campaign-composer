# Oturum kayıtları

Projenin Claude Code ile geliştirildiği oturumun kaydı (`.jsonl`, satır başına bir mesaj). Kullanıcının mesajları, Claude'un cevapları, araç çağrıları ve sonuçları sırasıyla durur.

Dosyayı [export.mjs](export.mjs) üretir:
- API anahtarları, email adresi, kullanıcı adı, yerel klasörler ve bu projeyle ilgisi olmayan proje adları `[REDACTED]` olur.
- Ekran görüntüleri ve Claude Code'un kendi iç kayıtları çıkarılır.
- Maskelemeden sonra bu kalıplardan biri hâlâ bulunuyorsa dosya yazılmaz.

Uzun oturum birkaç kez özetlendiği için içinde `isCompactSummary` işaretli mesajlar vardır; onları kullanıcı değil, Claude Code yazdı.
