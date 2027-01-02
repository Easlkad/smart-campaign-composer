#!/usr/bin/env bash
# Compares how long two versions take to prepare an A/B test of 500,000 messages.
# They take turns, so that both see the same machine. Uses temporary stacks.
# Usage: docs/delivery/ab-prepare.sh folder-before folder-after first-port [rounds]
before=$(realpath "$1") after=$(realpath "$2") base=$3
use() { # version
  if [ "$1" = before ]; then cd "$before" && offset=0; else cd "$after" && offset=10; fi || exit 1
  export COMPOSE_PROJECT_NAME=sccprepare$1 ANTHROPIC_API_KEY=
  export API_PORT=$((base+offset+1)) MOCK_PROVIDER_PORT=$((base+offset+2)) POSTGRES_PORT=$((base+offset+3))
  api=http://127.0.0.1:$API_PORT
  . docs/sign-in.sh
}
sql() { docker compose exec -T postgres psql -U campaign -d campaign -At -c "$1" </dev/null; }
start() {
  use "$1"; docker compose up -d --build --wait api worker >/dev/null 2>&1; sign_in $api
  sql "WITH added AS (INSERT INTO customers (first_name, last_name, email, phone, city, language) SELECT 'Ad', 'Soyad', 'b' || n || '@example.com', 'b' || n, 'Bayburt', 'tr' FROM generate_series(1, 250000) n RETURNING id)
    INSERT INTO channel_consents (customer_id, channel, granted) SELECT id, channel, true FROM added, (VALUES ('sms'), ('email')) c(channel)" >/dev/null
  sql "VACUUM ANALYZE" >/dev/null
}
round() {
  use "$1"; sql "TRUNCATE messages, recipient_parts" >/dev/null; sql CHECKPOINT >/dev/null
  local id took text='"sms":"Selam","email_subject":"Konu","email_body":"Metin"'
  id=$(curl -s $api/campaigns -d '{"brief":"b","unsupported":[],"language":"tr","angle_b":"benefit","rule":{"conditions":[{"type":"city","cities":["Bayburt"]}]},"texts":[{"language":"tr","variant":"a",'"$text"'},{"language":"tr","variant":"b",'"$text"'}]}' | sed 's/^{"id":"\([^"]*\)".*/\1/')
  took=$(curl -s -o /dev/null -w '%{time_total}' $api/campaigns/$id/approve -d '{"version":1}')
  until [ "$(sql "SELECT count(*) FROM recipient_parts")" = 0 ]; do sleep 0.3; done
  echo "$1: approved in $took s, written after $(sql "SELECT round(extract(epoch FROM now() - approved_at)::numeric, 1) FROM campaigns WHERE id = '$id'") s, queue index $(sql "SELECT pg_size_pretty(pg_relation_size('messages_campaign_queue_idx'))")"
  curl -s -o /dev/null -X POST $api/campaigns/$id/stop
  until [ "$(sql "SELECT count(*) FROM messages WHERE status IN ('pending', 'sending')")" = 0 ]; do sleep 0.5; done
}
(start before) & (start after) & wait
for _ in $(seq "${4:-5}"); do (round before); (round after); done
for version in before after; do (use $version; docker compose down -v >/dev/null 2>&1); done
