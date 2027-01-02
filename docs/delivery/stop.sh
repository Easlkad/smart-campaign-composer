#!/usr/bin/env bash
# Stops a campaign of a million messages in a temporary stack, kills the api
# right after it and a worker in the middle of cancelling.
# Usage: docs/delivery/stop.sh first-port
base=$1
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=sccstop ANTHROPIC_API_KEY=
export WEB_PORT=$base API_PORT=$((base+1)) MOCK_PROVIDER_PORT=$((base+2)) POSTGRES_PORT=$((base+3))
sql() { docker compose exec -T postgres psql -U campaign -d campaign -At -F ' ' -c "$1" </dev/null; }
docker compose up -d --build --wait >/tmp/stop-up.log 2>&1; echo "up exit $?"
. docs/sign-in.sh; sign_in http://127.0.0.1:$API_PORT
api=http://127.0.0.1:$API_PORT; prov=http://127.0.0.1:$MOCK_PROVIDER_PORT
sql "WITH added AS (INSERT INTO customers (first_name,last_name,email,phone,city) SELECT 'Ad','Soyad','big'||n||'@example.com','big'||n,'Trabzon' FROM generate_series(1,500000) n RETURNING id)
  INSERT INTO channel_consents (customer_id,channel,granted) SELECT id, channel, true FROM added, (VALUES ('sms'),('email')) c(channel)"
sql "ANALYZE" >/dev/null
approve() { # brief, conditions
  local id; id=$(curl -s $api/campaigns -d '{"brief":"'"$1"'","unsupported":[],"rule":{"conditions":['"$2"']},"language":"tr","texts":[{"language":"tr","sms":"Selam {{first_name}}","email_subject":"Konu","email_body":"Metin"},{"language":"en","sms":"Selam {{first_name}}","email_subject":"Konu","email_body":"Metin"}]}' | sed 's/^{"id":"\([^"]*\)".*/\1/')
  curl -s -o /dev/null -w "approved $1 in %{time_total}s, status %{http_code}\n" $api/campaigns/$id/approve -d '{"version":1}' >&2; echo $id
}
states() { sql "SELECT status, coalesce(reason,'-'), count(*) FROM messages WHERE campaign_id='$1' GROUP BY 1,2 ORDER BY 1,2"; }
began=$(date +%s%N); at() { echo "$(( ($(date +%s%N)-began)/1000000 )) ms: $*"; }

big=$(approve big '{"type":"city","cities":["Trabzon"]}')
small=$(approve small '{"type":"city","cities":["Bursa"]}')
sleep 5
echo "sent before the stop: big $(sql "SELECT count(*) FROM messages WHERE campaign_id='$big' AND status='sent'"), small $(sql "SELECT count(*) FROM messages WHERE campaign_id='$small' AND status='sent'")"
began=$(date +%s%N)
curl -s -o /dev/null -w "stopped in %{time_total}s, status %{http_code}\n" -X POST $api/campaigns/$big/stop
docker kill -s KILL sccstop-api-1 >/dev/null; at "killed the api"
for i in $(seq 100); do [ "$(sql "SELECT count(*) FROM messages WHERE campaign_id='$small' AND status='sent'")" != 0 ] && break; done; at "the small campaign is being sent"
docker kill -s KILL sccstop-worker-1 >/dev/null; at "killed a worker, still waiting:" $(sql "SELECT count(*) FROM messages WHERE campaign_id='$big' AND status='pending'")
for i in $(seq 200); do
  [ "$(sql "SELECT stop_completed_at IS NOT NULL FROM campaigns WHERE id='$big'")" = t ] && break
  [ $((i % 10)) = 0 ] && at "waiting big/small:" $(sql "SELECT count(*) FILTER (WHERE campaign_id='$big'), count(*) FILTER (WHERE campaign_id='$small') FROM messages WHERE status='pending'")
  sleep 0.5
done
at "the stop is completed"
docker compose up -d --wait api worker >/dev/null 2>&1
first=$(sql "SELECT stopped_at, stop_completed_at FROM campaigns WHERE id='$big'")
curl -s -o /dev/null -w "stopped again, status %{http_code}\n" -X POST $api/campaigns/$big/stop
[ "$first" = "$(sql "SELECT stopped_at, stop_completed_at FROM campaigns WHERE id='$big'")" ] && echo "the second stop changed nothing"
for i in $(seq 60); do [ "$(sql "SELECT count(*) FROM messages WHERE status IN ('pending','sending')")" = 0 ] && break; sleep 1; done
echo "big:"; states "$big"; echo "small:"; states "$small"
echo "sent by both: $(sql "SELECT count(*) FROM messages WHERE status='sent'"), provider: $(curl -s $prov/stats)"
docker compose logs worker --no-log-prefix 2>/dev/null | grep -E '"level":"(ERROR|WARN)"' | sed 's/"time":"[^"]*",//; s/"message_id":"[^"]*",//' | sort | uniq -c | sort -rn | cut -c1-240 | head
