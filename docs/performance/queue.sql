-- 700,000 messages of one approval. Old and new order of the queue.
\timing on
INSERT INTO campaigns (id,brief,unsupported,rule,sms,email_subject,email_body,approved_at) VALUES ('00000000-0000-7000-8000-000000000001','x','[]','{"conditions":[]}','a','b','c',now()-interval '1 hour');
\echo ## approval insert, current indexes
INSERT INTO messages (campaign_id, customer_id, channel, next_attempt_at) SELECT '00000000-0000-7000-8000-000000000001', c.id, consent.channel, now()-interval '1 hour' FROM customers c JOIN channel_consents consent ON consent.customer_id = c.id AND consent.granted;
\echo ## extra index on customer_id, price of building
CREATE INDEX big_customer ON messages (customer_id);
SELECT pg_size_pretty(pg_relation_size('big_customer'));
DROP INDEX big_customer;
UPDATE messages SET claims=1, first_attempt_at=now()-interval '30 s', next_attempt_at=now()-interval '1 s', reason='unavailable' WHERE id IN (SELECT id FROM messages WHERE channel='sms' ORDER BY id DESC LIMIT 50);
UPDATE messages SET claims=1, first_attempt_at=now(), next_attempt_at=now()+interval '1 hour', reason='unavailable' WHERE id IN (SELECT id FROM messages WHERE channel='sms' AND claims=0 ORDER BY id LIMIT 5000);
ANALYZE messages;
\echo ## OLD: position of the due retries
SELECT count(*) FROM messages WHERE channel='sms' AND status='pending' AND claims=0 AND next_attempt_at < now()-interval '1 s';
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT id FROM messages WHERE channel='sms' AND status='pending' AND next_attempt_at<=now() ORDER BY next_attempt_at,id LIMIT 10 FOR UPDATE SKIP LOCKED;
\echo ## NEW index
CREATE INDEX messages_queue_idx ON messages (channel, (claims = 0), next_attempt_at, id) WHERE status='pending';
ANALYZE messages;
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT id FROM messages WHERE channel='sms' AND status='pending' AND next_attempt_at<=now() ORDER BY (claims = 0), next_attempt_at,id LIMIT 10 FOR UPDATE SKIP LOCKED;
UPDATE messages SET next_attempt_at=now()+interval '1 hour' WHERE claims=1;
\echo ## NEW, only fresh messages are due, 5050 retries wait
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT id FROM messages WHERE channel='sms' AND status='pending' AND next_attempt_at<=now() ORDER BY (claims = 0), next_attempt_at,id LIMIT 10 FOR UPDATE SKIP LOCKED;
\echo ## is anything due, with EXISTS
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT EXISTS (SELECT 1 FROM messages WHERE channel='sms' AND status='pending' AND next_attempt_at<=now() ORDER BY (claims = 0), next_attempt_at, id LIMIT 1);
\echo ## is anything due, with an ordered subquery
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT count(*) > 0 FROM (SELECT 1 FROM messages WHERE channel='sms' AND status='pending' AND next_attempt_at<=now() ORDER BY (claims = 0), next_attempt_at, id LIMIT 1) AS first;
\echo ## approval insert again, with the new index instead of the old one
DROP INDEX messages_ready_idx;
INSERT INTO campaigns (id,brief,unsupported,rule,sms,email_subject,email_body,approved_at) VALUES ('00000000-0000-7000-8000-000000000002','x','[]','{"conditions":[]}','a','b','c',now());
INSERT INTO messages (campaign_id, customer_id, channel) SELECT '00000000-0000-7000-8000-000000000002', c.id, consent.channel FROM customers c JOIN channel_consents consent ON consent.customer_id = c.id AND consent.granted;
\echo ## everything was sent, statistics are still old
SET synchronous_commit = off;
ALTER TABLE messages SET (autovacuum_enabled = off);
UPDATE messages SET status = 'sent';
\echo ## nothing is due, with EXISTS
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT EXISTS (SELECT 1 FROM messages WHERE channel='sms' AND status='pending' AND next_attempt_at<=now() ORDER BY (claims = 0), next_attempt_at, id LIMIT 1);
\echo ## nothing is due, with an ordered subquery
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT count(*) > 0 FROM (SELECT 1 FROM messages WHERE channel='sms' AND status='pending' AND next_attempt_at<=now() ORDER BY (claims = 0), next_attempt_at, id LIMIT 1) AS first;
\echo ## the same again
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT count(*) > 0 FROM (SELECT 1 FROM messages WHERE channel='sms' AND status='pending' AND next_attempt_at<=now() ORDER BY (claims = 0), next_attempt_at, id LIMIT 1) AS first;
\echo ## EXISTS again
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF) SELECT EXISTS (SELECT 1 FROM messages WHERE channel='sms' AND status='pending' AND next_attempt_at<=now() ORDER BY (claims = 0), next_attempt_at, id LIMIT 1);
