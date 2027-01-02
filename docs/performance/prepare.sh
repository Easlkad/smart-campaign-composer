#!/usr/bin/env bash
# Approves a campaign of 500,000 messages and right after it a small one, while
# two workers run. Stops the big one. In the last round a worker is killed.
# Uses a temporary stack. Usage: docs/performance/prepare.sh first-port
base=$1
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=sccprep ANTHROPIC_API_KEY=
export API_PORT=$((base+1)) MOCK_PROVIDER_PORT=$((base+2)) POSTGRES_PORT=$((base+3))
api=http://127.0.0.1:$API_PORT
sql() { docker compose exec -T postgres psql -U campaign -d campaign -At -F ' | ' -c "$1" </dev/null; }
draft() { # city
  text='"sms":"Selam","email_subject":"Konu","email_body":"Metin"'
  curl -s "$api/campaigns" -d '{"brief":"b","unsupported":[],"language":"tr","rule":{"conditions":[{"type":"city","cities":["'"$1"'"]}]},"texts":[{"language":"tr",'"$text"'},{"language":"en",'"$text"'}]}' | sed 's/^{"id":"\([^"]*\)".*/\1/'
}
approve() { curl -s -o /dev/null -w "$1 approved in %{time_total}s, status %{http_code}\n" "$api/campaigns/$2/approve" -d '{"version":1}'; }
since() { # campaign, aggregate, condition: seconds since the approval
  sql "SELECT coalesce(round(extract(epoch FROM $2 - min(c.approved_at))::numeric, 1)::text, '-') FROM messages m JOIN campaigns c ON c.id = m.campaign_id WHERE c.id = '$1' AND $3"
}
waits_for() { for _ in $(seq "$1"); do [ "$(sql "$2")" = t ] && return; sleep 0.5; done; echo "gave up: $2"; }
panel() { curl -sN -m 3.5 "$api/campaigns/$1/progress" | grep '^data' | sed 's/,"failed.*"email":/ email /; s/,"failed.*//; s/^data: //; s/^/  panel /'; }

docker compose up -d --build --wait api mock-provider worker >/tmp/prep-up.log 2>&1; echo "up exit $?"
. docs/sign-in.sh; sign_in http://127.0.0.1:$API_PORT
sql "WITH added AS (INSERT INTO customers (first_name, last_name, email, phone, city, language) SELECT 'Ad', 'Soyad', 'big' || n || '@example.com', 'big' || n, 'Rize', 'tr' FROM generate_series(1, 250000) n RETURNING id)
  INSERT INTO channel_consents (customer_id, channel, granted) SELECT id, channel, true FROM added, (VALUES ('sms'), ('email')) c(channel)" >/dev/null
sql "VACUUM ANALYZE" >/dev/null

for round in 1 2 3; do
  echo "## round $round"
  big=$(draft Rize); small=$(draft Ankara)
  approve big "$big"; approve small "$small"
  [ $round = 3 ] && docker kill -s KILL sccprep-worker-1 >/dev/null && echo "killed a worker"
  panel "$big"
  waits_for 100 "SELECT count(*) = 500000 FROM messages WHERE campaign_id = '$big'"
  waits_for 100 "SELECT count(*) = 0 FROM messages WHERE campaign_id = '$small' AND status IN ('pending', 'sending')"
  echo "big: last message written after $(since "$big" 'max(m.created_at)' true) s, first sent after $(since "$big" 'min(m.finished_at)' "m.status = 'sent'") s"
  echo "small: first sent after $(since "$small" 'min(m.finished_at)' "m.status = 'sent'") s, finished after $(since "$small" 'max(m.finished_at)' true) s"
  curl -s -o /dev/null -X POST "$api/campaigns/$big/stop"
  waits_for 100 "SELECT stop_completed_at IS NOT NULL FROM campaigns WHERE id = '$big'"
  echo "big: $(sql "SELECT 'stop completed after ' || round(extract(epoch FROM stop_completed_at - stopped_at)::numeric, 1) || ' s' FROM campaigns WHERE id = '$big'")"
  sql "SELECT status, coalesce(reason, '-'), count(*) FROM messages WHERE campaign_id = '$big' GROUP BY 1, 2 ORDER BY 1, 2" | sed 's/^/  /'
done
echo "sent: $(sql "SELECT count(*) FROM messages WHERE status = 'sent'"), provider: $(curl -s "http://127.0.0.1:$MOCK_PROVIDER_PORT/stats")"
docker compose logs worker 2>/dev/null | grep -E '"level":"(WARN|ERROR)"' | sed 's/.*"level"/"level"/' | cut -c1-160 | sort | uniq -c
docker compose down -v >/dev/null 2>&1
