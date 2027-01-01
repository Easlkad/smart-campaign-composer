-- One million messages that are due tomorrow, nothing else. Needs an empty
-- database after the migrations up to 00010.
SET synchronous_commit = off;
INSERT INTO customers (first_name,last_name,email,phone,city) SELECT 'Ad','Soyad',n||'@x.test',n::text,'Ankara' FROM generate_series(1,500000) n;
INSERT INTO campaigns (id,brief,unsupported,rule,sms,email_subject,email_body,approved_at) VALUES ('00000000-0000-7000-8000-000000000001','x','[]','{"conditions":[]}','a','b','c',now());
INSERT INTO messages (campaign_id,customer_id,channel,next_attempt_at) SELECT '00000000-0000-7000-8000-000000000001', id, ch, now()+interval '1 day' FROM customers, (VALUES ('sms'),('email')) v(ch);
VACUUM ANALYZE;
-- The queries of backend/internal/postgres/messages.go.
\set first_due 'WHERE channel = ''sms'' AND status = ''pending'' AND next_attempt_at <= now() AND campaign_id <> ALL (ARRAY(SELECT id FROM campaigns WHERE stopped_at IS NOT NULL AND stop_completed_at IS NULL)) ORDER BY (claims = 0), next_attempt_at, id'
\set claim 'WITH due AS (SELECT id FROM messages ' :first_due ' LIMIT 10 FOR UPDATE SKIP LOCKED) UPDATE messages m SET status = ''sending'', claims = claims + 1, lease_until = now() + interval ''30 s'', first_attempt_at = coalesce(first_attempt_at, now()) FROM due WHERE m.id = due.id RETURNING m.id'
SELECT count(*) AS messages_of_the_future FROM messages WHERE next_attempt_at > now();
\echo ## HasDue, nothing is due
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT count(*) > 0 FROM (SELECT 1 FROM messages :first_due LIMIT 1) AS first;
\echo ## Claim, nothing is due
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) :claim;
UPDATE messages SET next_attempt_at = now() WHERE id IN (SELECT id FROM messages WHERE channel = 'sms' ORDER BY id DESC LIMIT 50);
\echo ## HasDue, 50 messages are due
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT count(*) > 0 FROM (SELECT 1 FROM messages :first_due LIMIT 1) AS first;
\echo ## Claim, 50 messages are due
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) :claim;
