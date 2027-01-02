#!/usr/bin/env bash
# Approves a small campaign while two workers send a big one, then 30 more at
# once. Uses a temporary stack. Usage: docs/performance/fair-queue.sh first-port
base=$1
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=sccfair ANTHROPIC_API_KEY=
export API_PORT=$((base+1)) MOCK_PROVIDER_PORT=$((base+2)) POSTGRES_PORT=$((base+3))
api=http://127.0.0.1:$API_PORT
sql() { docker compose exec -T postgres psql -U campaign -d campaign -At -F ' | ' -c "$1" </dev/null; }
approve() { # city
  text='"sms":"Selam","email_subject":"Konu","email_body":"Metin"'
  id=$(curl -s "$api/campaigns" -d '{"brief":"b","unsupported":[],"language":"tr","rule":{"conditions":[{"type":"city","cities":["'"$1"'"]}]},"texts":[{"language":"tr",'"$text"'},{"language":"en",'"$text"'}]}' | sed 's/^{"id":"\([^"]*\)".*/\1/')
  curl -s -o /dev/null -w "approved $1 in %{time_total}s, status %{http_code}\n" "$api/campaigns/$id/approve" -d '{"version":1}'
}
# Also those whose message is not written yet.
waiting() { sql "SELECT (SELECT count(*) FROM messages WHERE campaign_id = '$1' AND status IN ('pending', 'sending')) + (SELECT count(*) FROM recipient_parts WHERE campaign_id = '$1')"; }
speed() { # campaign, seconds: the sent messages of each channel
  sql "SELECT channel, round(count(*) / $2.0, 1) || ' per second' FROM messages
    WHERE campaign_id = '$1' AND status = 'sent' AND finished_at > now() - interval '$2 seconds' GROUP BY 1 ORDER BY 1"
}
statements() {
  sql "SELECT calls, round(mean_exec_time::numeric, 2) || ' ms', left(regexp_replace(query, '\s+', ' ', 'g'), 60)
    FROM pg_stat_statements WHERE query ~ '^\s*(WITH|SELECT count\(\*\) > 0)' AND query ~ 'next_attempt_at <= now' AND query !~ 'INSERT' ORDER BY calls DESC"
}

docker compose up -d --build --wait api mock-provider >/tmp/fair-up.log 2>&1; echo "up exit $?"
. docs/sign-in.sh; sign_in http://127.0.0.1:$API_PORT
sql "ALTER SYSTEM SET shared_preload_libraries = 'pg_stat_statements'" >/dev/null
docker compose restart postgres >/dev/null 2>&1; docker compose up -d --wait api >/dev/null 2>&1
sql "CREATE EXTENSION pg_stat_statements" >/dev/null
sql "WITH added AS (INSERT INTO customers (first_name, last_name, email, phone, city, language) SELECT 'Ad', 'Soyad', 'big' || n || '@example.com', 'big' || n, 'Rize', 'tr' FROM generate_series(1, 250000) n RETURNING id)
  INSERT INTO channel_consents (customer_id, channel, granted) SELECT id, channel, true FROM added, (VALUES ('sms'), ('email')) c(channel)" >/dev/null
sql "VACUUM ANALYZE" >/dev/null
approve Rize; big=$id
docker compose up -d --build --wait worker >/dev/null 2>&1; sleep 10
echo "## only the big campaign"; speed "$big" 8

echo "## a small campaign next to it"
sql "SELECT pg_stat_statements_reset()" >/dev/null
approve Ankara; small=$id
for _ in $(seq 40); do [ "$(waiting "$small")" = 0 ] && break; sleep 1; done
echo "small campaign: $(sql "SELECT count(*) || ' messages, ' || count(finished_at) || ' finished after ' || coalesce(round(extract(epoch FROM max(finished_at) - min(c.approved_at))::numeric, 1)::text, '-') || ' s, 95% of them after '
  || coalesce(round(extract(epoch FROM percentile_disc(0.95) WITHIN GROUP (ORDER BY finished_at) - min(c.approved_at))::numeric, 1)::text, '-') || ' s' FROM messages m JOIN campaigns c ON c.id = m.campaign_id WHERE campaign_id = '$small'")"
statements

echo "## 30 more campaigns at once"
for _ in $(seq 30); do approve Ankara; done | sort | uniq -c | wc -l >/dev/null
sql "SELECT pg_stat_statements_reset()" >/dev/null; sleep 15
echo "both channels, all campaigns: $(sql "SELECT round(count(*) / 10.0, 1) || ' finished per second' FROM messages WHERE finished_at > now() - interval '10 seconds'")"
echo "campaigns with a sent message in the last 10 s: $(sql "SELECT count(DISTINCT campaign_id) FROM messages WHERE finished_at > now() - interval '10 seconds'")"
statements
echo "provider: $(curl -s "http://127.0.0.1:$MOCK_PROVIDER_PORT/stats")"
docker compose down -v >/dev/null 2>&1
