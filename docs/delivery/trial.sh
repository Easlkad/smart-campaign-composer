#!/usr/bin/env bash
# Sends one campaign to everyone in a temporary stack and breaks things meanwhile.
# Usage: docs/delivery/trial.sh true|false first-port
mode=$1; base=$2
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=scce2e$mode PROVIDER_IDEMPOTENT=$mode ANTHROPIC_API_KEY=
export WEB_PORT=$base API_PORT=$((base+1)) MOCK_PROVIDER_PORT=$((base+2)) POSTGRES_PORT=$((base+3))
sql() { docker compose exec -T postgres psql -U campaign -d campaign -At -F ' ' -c "$1" </dev/null; }
docker compose up -d --build --wait >/tmp/e2e-$mode-up.log 2>&1; echo "[$mode] up exit $?"
. docs/sign-in.sh; sign_in http://127.0.0.1:$API_PORT
api=http://127.0.0.1:$API_PORT; prov=http://127.0.0.1:$MOCK_PROVIDER_PORT
id=$(curl -s $api/campaigns -d '{"brief":"herkes","unsupported":[],"rule":{"conditions":[]},"language":"tr","texts":[{"language":"tr","sms":"Selam {{first_name}}","email_subject":"Konu","email_body":"Metin"},{"language":"en","sms":"Selam {{first_name}}","email_subject":"Konu","email_body":"Metin"}]}' | sed 's/.*"id":"\([^"]*\)".*/\1/')
curl -s $api/campaigns/$id/approve -d '{"version":1,"everyone_accepted":true}' | grep -o '"messages":{[^}]*}' || { echo "approval failed"; exit 1; }
start=$(date +%s); at() { echo "[$mode] $(( $(date +%s)-start ))s: $*"; }
sleep 5
worker=scce2e$mode-worker-1
if [ $mode = true ]; then
  sql "WITH later AS (SELECT customer_id FROM messages WHERE channel='sms' AND status='pending' ORDER BY id DESC LIMIT 300) UPDATE channel_consents c SET granted=false FROM later WHERE c.customer_id=later.customer_id AND c.channel='sms'"
  at "withdrew 300 sms consents"
fi
docker kill -s KILL $worker >/dev/null; at "killed a worker, abandoned:" $(sql "SELECT count(*) FROM messages WHERE status='sending'") in flight
sleep 4; docker start $worker >/dev/null; at "worker is back"
sleep 3
if [ $mode = true ]; then docker compose pause mock-provider 2>/dev/null; at "provider frozen"; sleep 8; docker compose unpause mock-provider 2>/dev/null; at "provider back"
else docker compose stop redis 2>/dev/null; at "redis stopped, sent:" $(sql "SELECT count(*) FROM messages WHERE status='sent'"); sleep 5; at "still:" $(sql "SELECT count(*) FROM messages WHERE status='sent'"); docker compose start redis 2>/dev/null; at "redis back"; fi
for i in $(seq 60); do left=$(sql "SELECT count(*) FROM messages WHERE status IN ('pending','sending')"); [ "$left" = 0 ] && break; sleep 2; done
at "left: $left"
sql "SELECT channel, status, coalesce(reason,'-'), attempts>0 AS retried, count(*) FROM messages GROUP BY 1,2,3,4 ORDER BY 1,2,3,4"
echo "provider: $(curl -s $prov/stats)"
echo "busiest seconds: $(sql "SELECT channel, max(n), round(avg(n)) FROM (SELECT channel, date_trunc('second', finished_at) s, count(*) n FROM messages WHERE status='sent' GROUP BY 1,2) x GROUP BY 1" | tr '\n' ';')"
docker compose logs worker --no-log-prefix 2>/dev/null | sed 's/"time":"[^"]*",//; s/"message_id":"[^"]*",//' | sort | uniq -c | sort -rn | cut -c1-260 | head -14
t=$(date +%s); docker compose stop worker >/dev/null 2>&1; echo "stop took $(( $(date +%s)-t ))s"
docker compose stop >/dev/null 2>&1
