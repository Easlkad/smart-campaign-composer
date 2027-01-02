#!/usr/bin/env bash
# The campaign list with 5.9 million messages: 49 finished campaigns, and one of
# a million that is being sent. About 3 minutes, mostly for the data. Usage: docs/performance/list.sh first-port
base=$1
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=scclist ANTHROPIC_API_KEY= API_PORT=$((base+1)) MOCK_PROVIDER_PORT=$((base+2)) POSTGRES_PORT=$((base+3))
trap 'docker compose down -v >/dev/null 2>&1' EXIT
docker compose up -d --build --wait api mock-provider >/tmp/list-up.log 2>&1; echo "up exit $?"; docker compose build -q worker
. docs/sign-in.sh; sign_in http://127.0.0.1:$API_PORT
psql() { docker compose exec -T postgres psql -q -v ON_ERROR_STOP=1 -U campaign -d campaign -At "$@"; }
psql <<'SQL'
SET session_replication_role = replica; SET synchronous_commit = off;
INSERT INTO campaigns (brief, rule, unsupported, language, approved_at) SELECT 'b', '{"conditions":[]}', '[]', 'tr', now() FROM generate_series(1, 50);
INSERT INTO campaign_contents (campaign_id, language, variant, sms, email_subject, email_body, written_for) SELECT id, 'tr', 'a', 'Selam', 'Konu', 'Metin', rule FROM campaigns;
INSERT INTO channel_consents (customer_id, channel, granted) SELECT id, name, true FROM customers, (VALUES ('sms'), ('email')) AS channels (name)
  ON CONFLICT (customer_id, channel) DO UPDATE SET granted = true;
CREATE TEMP TABLE numbered AS SELECT id, row_number() OVER (ORDER BY id) AS r FROM campaigns;
CREATE TEMP TABLE people AS SELECT id, row_number() OVER () AS r FROM customers;
INSERT INTO messages (campaign_id, customer_id, channel, status, language, variant, finished_at, claims)
SELECT c.id, uuidv7(), CASE WHEN n % 2 = 0 THEN 'sms' ELSE 'email' END, CASE WHEN n % 50 = 0 THEN 'failed' ELSE 'sent' END, 'tr', 'a', now(), 1
FROM numbered c, generate_series(1, 100000) n WHERE r < 50;
ALTER TABLE messages DROP CONSTRAINT messages_campaign_id_customer_id_channel_key;
INSERT INTO messages (campaign_id, customer_id, channel, language, variant)
SELECT c.id, p.id, CASE WHEN n % 2 = 0 THEN 'sms' ELSE 'email' END, 'tr', 'a' FROM numbered c, generate_series(1, 1000000) n JOIN people p ON p.r = 1 + n % 5000 WHERE c.r = 50;
CREATE INDEX messages_campaign_id_customer_id_channel_key ON messages (campaign_id, customer_id, channel);
SQL
[ "$(psql -c "SELECT count(*) FROM messages" </dev/null)" = 5900000 ] || { echo "the data is missing"; exit 1; }
psql -c "VACUUM ANALYZE" </dev/null
list() { for _ in 1 2 3; do curl -s -o /tmp/list-answer -w '%{time_total}\n' http://127.0.0.1:$API_PORT/campaigns; done | sort -n | sed -n 2p | awk -v name="$1" '{ printf "%-46s %7.0f ms\n", name, $1 * 1000 }'; }
counted() { psql -c "SELECT count(final_messages) FROM campaigns" </dev/null; }
list "list, nothing counted yet"
began=$(date +%s%N); docker compose up -d --no-deps worker >/dev/null 2>&1
for _ in $(seq 120); do [ "$(counted)" = 49 ] && break; sleep 0.5; done
echo "$(counted) campaigns were counted $(( ($(date +%s%N) - began) / 1000000000 )) s after the worker started"
list "list, a million messages being sent"
# Each of the two workers counts what it has sent itself.
sent() { for n in 1 2; do docker compose exec -T --index $n worker wget -qO- http://127.0.0.1:8080/metrics </dev/null; done | awk '/^campaign_message_results_total.*result="sent"/ { n += $2 } END { print n + 0 }'; }
began=$(date +%s%N); before=$(sent); sleep 20; after=$(sent)
echo "sent meanwhile: $(( (after - before) * 1000000000 / ($(date +%s%N) - began) )) messages per second, both channels"
docker compose logs worker 2>/dev/null | grep -c '"level":"ERROR"' | sed 's/^/errors of the worker: /'
psql -c "UPDATE messages SET status = 'skipped', reason = 'campaign_stopped', lease_until = NULL, finished_at = now() WHERE status IN ('pending', 'sending')" </dev/null
for _ in $(seq 60); do [ "$(counted)" = 50 ] && break; sleep 0.5; done
echo "$(counted) campaigns counted"; list "list, everything finished"
