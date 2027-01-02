#!/usr/bin/env bash
# Breaks a temporary stack in one way and waits for the alert.
# Usage: docs/monitoring/trial.sh healthy|provider|rejects|services|turns|prepare first-port
# Remove the stack with: docker compose -p sccmon-<name> --profile monitoring down -v
name=$1; base=$2
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=sccmon-$name COMPOSE_PROFILES=monitoring
export WEB_PORT=$base API_PORT=$((base+1)) MOCK_PROVIDER_PORT=$((base+2)) POSTGRES_PORT=$((base+3)) PROMETHEUS_PORT=$((base+4)) GRAFANA_PORT=$((base+5))
# The key is wrong on purpose: Claude refuses it, which costs nothing.
export ANTHROPIC_API_KEY=; [ "$name" = provider ] && export ANTHROPIC_API_KEY=not-a-real-key
api=http://127.0.0.1:$API_PORT; prom=http://127.0.0.1:$PROMETHEUS_PORT
docker compose up -d --build --wait >"/tmp/$COMPOSE_PROJECT_NAME.log" 2>&1; echo "up exit $?"
. docs/sign-in.sh; sign_in http://127.0.0.1:$API_PORT

began=$(date +%s); at() { echo "$(( $(date +%s)-began ))s: $*"; }
sql() { docker compose exec -T postgres psql -U campaign -d campaign -At -F ' ' -c "$1" </dev/null; }
ask() { curl -sG "$prom/api/v1/query" --data-urlencode "query=$1"; }
value() { ask "$1" | sed -n 's/.*"value":\[[^,]*,"\([^"]*\)"\].*/\1/p'; }
alerts() { ask "ALERTS{alertstate=~\"$1\"}" | grep -o '"alertname":"[^"]*"\|"channel":"[^"]*"' | cut -d'"' -f4 | tr '\n' ' '; }
fires() { for _ in $(seq 150); do [ "$(value "count(ALERTS{alertname=\"$1\",alertstate=\"firing\"})")" ] && { at "$1 fires: $(curl -s "$prom/api/v1/alerts" | grep -o "\"alertname\":\"$1\"[^}]*},\"annotations\":{\"summary\":\"[^}]*" | sed 's/.*"summary"://' | tr '\n' ' ')"; return; }; sleep 2; done; at "$1 DOES NOT FIRE"; }
ends() { for _ in $(seq 150); do [ "$(value "count(ALERTS{alertname=\"$1\",alertstate=\"firing\"})")" ] || { at "$1 has ended"; return; }; sleep 2; done; at "$1 DOES NOT END"; }
texts='"language":"tr","texts":[{"language":"tr","sms":"Selam {{first_name}}","email_subject":"Konu","email_body":"Metin"},{"language":"en","sms":"Selam {{first_name}}","email_subject":"Konu","email_body":"Metin"}]'
approve() { # conditions, more fields of the approval
  local id; id=$(curl -s "$api/campaigns" -d '{"brief":"x","unsupported":[],"rule":{"conditions":['"$1"']},'"$texts"'}' | sed 's/^{"id":"\([^"]*\)".*/\1/')
  at "approved, status $(curl -s -o /dev/null -w '%{http_code}' "$api/campaigns/$id/approve" -d '{"version":1,"everyone_accepted":true'"$2"'}')"
}
left() { sql "SELECT count(*) FROM messages WHERE status IN ('pending','sending')"; }

for _ in $(seq 30); do [ "$(value 'sum(up)')" = 3 ] && break; sleep 2; done
at "collected from: $(ask 'up' | grep -o '"job":"[^"]*"\|"value":\[[^]]*\]' | sed 's/.*,//; s/"job"://' | tr -d '"]\n' | sed 's/api/ api=/; s/worker/ worker=/g')"

case $name in
healthy)
  approve ""
  seen=""
  for _ in $(seq 60); do seen+=" $(alerts 'pending|firing')"; [ "$(left)" = 0 ] && break; sleep 2; done
  at "everything is sent"; sleep 25; seen+=" $(alerts 'pending|firing')"
  at "alerts meanwhile, also pending ones: $(echo $seen | tr ' ' '\n' | sort | uniq -c | tr '\n' ';')"
  echo "database:   $(sql "SELECT channel, status, count(*) FROM messages GROUP BY 1,2 ORDER BY 1,2" | tr '\n' ';')"
  echo "prometheus: $(for c in email sms; do for r in failed sent; do echo "$c $r $(value "sum(campaign_message_results_total{channel=\"$c\",result=\"$r\"})");"; done; done | tr -d '\n')"
  echo "channel stops: $(value 'sum(campaign_channel_stops_total)'), fastest sending over 20s: $(value 'max_over_time(sum(rate(campaign_message_results_total{channel="sms",result="sent"}[20s]))[3m:10s])') sms/s"
  sql "WITH added AS (INSERT INTO customers (first_name,last_name,email,phone,city) SELECT 'Ad','Soyad','big'||n||'@example.com','big'||n,'Trabzon' FROM generate_series(1,500000) n RETURNING id)
    INSERT INTO channel_consents (customer_id,channel,granted) SELECT id, channel, true FROM added, (VALUES ('sms'),('email')) c(channel)" >/dev/null; sql "ANALYZE" >/dev/null
  approve '{"type":"city","cities":["Trabzon"]}' ',"scheduled_at":"'"$(date -u -d '+2 days' +%FT%TZ)"'"'
  sleep 25; at "waiting: $(value 'sum(campaign_queue_messages{state="later"})'), slowest read of the api: $(value 'max_over_time(scrape_duration_seconds{job="api"}[25s])')s"
  at "alerts: $(alerts 'pending|firing')" ;;
provider)
  for _ in 1 2 3 4; do curl -s -o /dev/null -w 'claude: %{http_code}\n' "$api/segments/compose" -d '{"brief":"Herkese duyur"}'; done
  approve ""; sleep 5; docker compose stop mock-provider >/dev/null 2>&1; at "the provider is gone"; began=$(date +%s)
  fires LanguageModelFails; fires ChannelKeepsStopping; fires SendingStalled
  docker compose start mock-provider >/dev/null 2>&1; at "the provider is back"; ends SendingStalled; at "left: $(left)" ;;
rejects)
  docker compose stop mock-provider >/dev/null 2>&1
  echo 'server { listen 8080; location / { return 400; } }' >/tmp/sccmon-reject.conf
  docker run -d --quiet --name sccmon-reject --network sccmon-rejects_default --network-alias mock-provider -v /tmp/sccmon-reject.conf:/etc/nginx/conf.d/default.conf:ro nginx:alpine >/dev/null
  approve ""; began=$(date +%s); fires ManyMessagesFail; docker rm -f sccmon-reject >/dev/null ;;
services)
  docker compose stop worker >/dev/null 2>&1; at "both workers are stopped"; fires NoWorker
  docker compose start worker >/dev/null 2>&1; at "the workers are back"; ends NoWorker
  docker compose pause postgres >/dev/null 2>&1; at "the database is frozen"; fires QueueUnreadable
  docker compose unpause postgres >/dev/null 2>&1; at "the database is back"; ends QueueUnreadable ;;
turns)
  approve ""; sleep 20; at "a healthy campaign is sent, alerts: $(alerts 'pending|firing')"
  while [ "$(left)" != 0 ]; do sleep 2; done
  # Taking a message lasts 20 ms longer now, a batch of ten 200 ms.
  sql "CREATE FUNCTION be_slow() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN PERFORM pg_sleep(0.02); RETURN NEW; END'" >/dev/null
  sql "CREATE TRIGGER be_slow BEFORE UPDATE ON messages FOR EACH ROW WHEN (NEW.status = 'sending') EXECUTE FUNCTION be_slow()" >/dev/null
  began=$(date +%s); at "the database is slow"; approve ""; approve ""
  fires MessagesMissTheirTurn; at "all alerts: $(alerts firing), sent in the last minute: $(value 'sum(increase(campaign_message_results_total{result="sent"}[1m]))' | cut -d. -f1)"
  sql "DROP TRIGGER be_slow ON messages" >/dev/null; at "the database is fast again"; ends MessagesMissTheirTurn
  echo "provider: $(curl -s "http://127.0.0.1:$MOCK_PROVIDER_PORT/stats")" ;;
prepare)
  parts() { sql "SELECT count(*) || ' parts, set aside: ' || count(set_aside_at) || ', last error: ' || coalesce(max(last_error), '-') FROM recipient_parts"; }
  approve '{"type":"city","cities":["Ankara"]}'; sleep 15
  at "a healthy campaign is prepared: $(parts), alerts: $(alerts 'pending|firing')"
  # The same person twice breaks the unique key of the messages every time.
  sql "INSERT INTO recipient_parts (campaign_id, channel, language, variant, position, customer_ids)
    SELECT campaign_id, 'sms', 'tr', 'a', -1, ARRAY[customer_id, customer_id] FROM messages LIMIT 1" >/dev/null
  began=$(date +%s); at "a broken part is the first in the queue"
  approve '{"type":"city","cities":["Bursa"]}'; sleep 2
  at "the next campaign: $(sql "SELECT count(*) || ' messages written' FROM messages WHERE campaign_id = (SELECT max(id::text)::uuid FROM campaigns)")"
  fires RecipientsSetAside; at "$(parts); all alerts: $(alerts firing)"
  docker compose logs worker --no-log-prefix 2>/dev/null | grep 'recipients' | grep -o '"level".*' | sed 's/"time":"[^"]*",//; s/"\(campaign\|part\)_id":"[^"]*",//g' | cut -c1-230
  sql "DELETE FROM recipient_parts" >/dev/null; at "the part is removed"; ends RecipientsSetAside

  # A forgotten transaction holds the messages, so nobody can write any.
  docker compose exec -T postgres psql -U campaign -d campaign -c "BEGIN; LOCK TABLE messages IN SHARE ROW EXCLUSIVE MODE; SELECT pg_sleep(900)" >/dev/null 2>&1 </dev/null &
  sleep 2; began=$(date +%s); at "the messages are locked"
  approve '{"type":"city","cities":["Adana"]}'
  fires PreparationStalled; at "$(parts), most failures of a part: $(sql "SELECT max(failures) FROM recipient_parts")"
  sql "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE query LIKE '%pg_sleep(900)%' AND pid <> pg_backend_pid()" >/dev/null; at "the lock is gone"
  ends PreparationStalled
  for _ in $(seq 60); do [ "$(sql "SELECT (SELECT count(*) FROM recipient_parts) + (SELECT count(*) FROM messages WHERE status IN ('pending','sending'))")" = 0 ] && break; sleep 2; done
  at "left: $(left) messages and $(parts)" ;;
esac
