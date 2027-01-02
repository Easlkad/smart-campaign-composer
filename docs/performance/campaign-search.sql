-- 300,000 campaigns of 20 people over 21 months, and five that are being sent, with
-- 200,000 messages each. The newest finished campaigns have messages too, so that
-- Postgres does not take every campaign for a huge one. Used by campaign-search.sh, before the search is migrated.
SET session_replication_role = replica; SET synchronous_commit = off; SET work_mem = '256MB'; SELECT setseed(0.42);
INSERT INTO users (username, name, role, password_hash) SELECT 'user' || n, 'User ' || n, 'marketer', 'x' FROM generate_series(1, 20) n;
CREATE TEMP TABLE w AS SELECT array_agg(x) AS list FROM unnest(string_to_array('müşteri müşterilerimize son gün içinde sepetine ürün ekleyip alışveriş yapmayan kullanıcılara hatırlatması gönder samimi ama kısa olsun yeni sezon ayakkabı kozmetik elektronik giyim spor ev ürünleri İstanbul Ankara İzmir Bursa Antalya Adana şehrinde yaşayan kadın erkek üyelere özel fırsat kupon kod geçerli hafta sonu kampanya duyur resmi dil kullan teşekkür mesajı yaz kargo ücretsiz iade taksit peşin yılbaşı bayram okula dönüş anneler babalar sevgililer günü doğum tarihi yaklaşan sadık eski kayıp geri kazan davet et hoş geldin bülten uygulama indir Instagram takip stok bitmeden acele yakında sürpriz hediye çekiliş puan kazanç üyelik yükselt premium VIP erişim erken', ' ')) x;
INSERT INTO campaigns (id, brief, rule, unsupported, language, created_at, created_by)
SELECT uuidv7(at - clock_timestamp()), b, '{"conditions":[{"type":"city","cities":["İstanbul"]},{"type":"carts","days":{"max":30}}]}', '[]', 'tr', at, u.id
FROM (SELECT n, now() - (300001 - n) * interval '3 minutes' AS at, CASE WHEN random() < 0.4 THEN 1 ELSE 1 + floor(random() * 20)::int END AS who,
  (SELECT string_agg(w.list[1 + floor(random() * array_length(w.list, 1) + 0 * n)::int], ' ') FROM w, generate_series(1, 30 + n % 30)) || CASE WHEN n % 5 < 3 THEN ' %30 İNDİRİM' ELSE '' END
  || CASE WHEN n <= 6000 AND n % 4 = 0 THEN ' kadife' ELSE '' END || CASE WHEN n % 100 = 7 THEN ' mücevher' ELSE '' END || CASE WHEN n % 30000 = 11 THEN ' zümrüt' ELSE '' END AS b FROM generate_series(1, 300000) n) g JOIN users u ON u.username = 'user' || g.who;
CREATE TEMP TABLE k AS SELECT id, created_at, row_number() OVER (ORDER BY id) AS n FROM campaigns;
-- 80% finished, 5% stopped, 1% cancelled, 3% declined, 10% draft, 200 scheduled, 50 requested, 5 sending
UPDATE campaigns c SET
  approved_at = CASE WHEN n % 100 < 86 OR n > 299795 THEN k.created_at END,
  stopped_at = CASE WHEN n % 100 BETWEEN 80 AND 85 AND n <= 299795 THEN k.created_at + interval '1 minute' END,
  scheduled_at = CASE WHEN n > 299800 THEN now() + interval '1 day' WHEN n % 100 = 85 THEN k.created_at + interval '1 day' END,
  declined = CASE WHEN n % 100 BETWEEN 86 AND 88 AND n <= 299795 THEN 'fraud' ELSE '' END,
  final_messages = CASE WHEN n % 100 < 86 AND n <= 299795 THEN 1000 END, final_sent = CASE WHEN n % 100 < 86 AND n <= 299795 THEN 950 END,
  approval_requested_at = CASE WHEN n % 6000 = 95 THEN k.created_at END, approval_requested_version = CASE WHEN n % 6000 = 95 THEN 1 END,
  approval_requested_by = CASE WHEN n % 6000 = 95 THEN c.created_by END
FROM k WHERE k.id = c.id;
INSERT INTO messages (campaign_id, customer_id, channel, language, variant) SELECT k.id, uuidv7(), CASE WHEN i % 2 = 0 THEN 'sms' ELSE 'email' END, 'tr', 'a' FROM k, generate_series(1, 200000) i WHERE n BETWEEN 299796 AND 299800;
INSERT INTO messages (campaign_id, customer_id, channel, language, variant, status, finished_at, claims)
SELECT k.id, uuidv7(), 'sms', 'tr', 'a', 'sent', now(), 1 FROM k JOIN campaigns c USING (id), generate_series(1, 200) i WHERE n > 296000 AND c.final_messages IS NOT NULL;
INSERT INTO messages (campaign_id, customer_id, channel, language, variant)
SELECT k.id, uuidv7(), 'sms', 'tr', 'a' FROM k, generate_series(1, 200) i WHERE n > 299800;
