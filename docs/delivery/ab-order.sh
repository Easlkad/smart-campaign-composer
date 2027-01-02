#!/usr/bin/env bash
# Shows in which order the texts A and B of a test leave: of a small campaign, of
# the first minute of a big one, and of a small one that is scheduled meanwhile.
# Then measures three times how long a big one takes to prepare. Uses a temporary
# stack. About three minutes.
# Usage: docs/delivery/ab-order.sh first-port
base=$1
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=sccab$base ANTHROPIC_API_KEY=
export API_PORT=$((base+1)) MOCK_PROVIDER_PORT=$((base+2)) POSTGRES_PORT=$((base+3))
trap 'docker compose down -v >/dev/null 2>&1' EXIT
docker compose up -d --build --wait api mock-provider worker >/tmp/$COMPOSE_PROJECT_NAME.log 2>&1; echo "up exit $?"
api=http://127.0.0.1:$API_PORT
. docs/sign-in.sh; sign_in $api
sql() { docker compose exec -T postgres psql -U campaign -d campaign -At -F ' | ' -c "$1" </dev/null; }
people() { # city, number: all speak Turkish and may get both channels
  sql "WITH added AS (INSERT INTO customers (first_name, last_name, email, phone, city, language) SELECT 'Ad', 'Soyad', '$1' || n || '@example.com', '$1' || n, '$1', 'tr' FROM generate_series(1, $2) n RETURNING id)
    INSERT INTO channel_consents (customer_id, channel, granted) SELECT id, channel, true FROM added, (VALUES ('sms'), ('email')) c(channel)" >/dev/null
}
approve() { # city, time of the first message in JSON
  local id text='"sms":"Selam","email_subject":"Konu","email_body":"Metin"'
  id=$(curl -s $api/campaigns -d '{"brief":"b","unsupported":[],"language":"tr","angle_b":"benefit","rule":{"conditions":[{"type":"city","cities":["'"$1"'"]}]},"texts":[{"language":"tr","variant":"a",'"$text"'},{"language":"tr","variant":"b",'"$text"'}]}' | sed 's/^{"id":"\([^"]*\)".*/\1/')
  curl -s -o /dev/null -w "approved $1 in %{time_total}s, status %{http_code}\n" $api/campaigns/$id/approve -d '{"version":1,"scheduled_at":'"${2:-null}"'}' >&2; echo "$id"
}
order() { # campaign
  echo "channel | tried | longest run of one text | A among the first 10%, 25%, 50% | mean time of B after A"
  sql "WITH tried AS (
      SELECT channel, variant, first_attempt_at, row_number() OVER w AS n, row_number() OVER (PARTITION BY channel, variant ORDER BY first_attempt_at, next_attempt_at, id) AS m, count(*) OVER (PARTITION BY channel) AS total
      FROM messages WHERE campaign_id = '$1' AND first_attempt_at IS NOT NULL WINDOW w AS (PARTITION BY channel ORDER BY first_attempt_at, next_attempt_at, id)
    ), runs AS (SELECT channel, max(length) AS longest FROM (SELECT channel, count(*) AS length FROM tried GROUP BY channel, variant, n - m) r GROUP BY channel)
    SELECT channel, max(total), max(longest),
      (SELECT string_agg(round(100 * part)::text || '%', ', ' ORDER BY share) FROM (SELECT share, avg((variant = 'a')::int) AS part FROM tried t, (VALUES (0.1), (0.25), (0.5)) s(share) WHERE t.channel = tried.channel AND n <= total * share GROUP BY share) p),
      round((avg(extract(epoch FROM first_attempt_at)) FILTER (WHERE variant = 'b') - avg(extract(epoch FROM first_attempt_at)) FILTER (WHERE variant = 'a'))::numeric, 1) || ' s'
    FROM tried JOIN runs USING (channel) GROUP BY channel ORDER BY channel"
}
people Rize 800; people Artvin 20000; people Bayburt 250000; sql "VACUUM ANALYZE" >/dev/null

echo "## small: about 400 people for each text"; small=$(approve Rize); sleep 15; order $small
echo "## big: 10,000 people for each text, the first minute"
big=$(approve Artvin); scheduled=$(approve Rize "\"$(date -u -d '+20 seconds' +%FT%TZ)\""); sleep 60; order $big
echo "## small, scheduled 20 s after the start of the big one"; order $scheduled
sql "SELECT 'first message ' || round(extract(epoch FROM min(first_attempt_at) - c.scheduled_at)::numeric, 2) || ' s after the scheduled time, last one after ' || round(extract(epoch FROM max(first_attempt_at) - c.scheduled_at)::numeric, 1) || ' s, too early: ' || count(*) FILTER (WHERE first_attempt_at < c.scheduled_at) FROM messages JOIN campaigns c ON c.id = campaign_id WHERE c.id = '$scheduled' GROUP BY c.id"
echo "## retries, all campaigns"
sql "SELECT count(*) || ' messages were sent after a retry, half of them within ' || round(percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM finished_at - first_attempt_at))::numeric, 1) || ' s, the slowest after ' || round(extract(epoch FROM max(finished_at - first_attempt_at))::numeric, 1) || ' s' FROM messages WHERE status = 'sent' AND attempts > 1"
curl -s -o /dev/null -X POST $api/campaigns/$big/stop; sleep 5
echo "## preparing 500,000 messages"
( flock 9; for _ in 1 2 3; do huge=$(approve Bayburt)
  until [ "$(sql "SELECT count(*) FROM recipient_parts")" = 0 ]; do sleep 0.3; done
  echo "all messages written after $(sql "SELECT round(extract(epoch FROM now() - approved_at)::numeric, 1) FROM campaigns WHERE id = '$huge'") s"
  echo "index of the queue, since the start: $(sql "SELECT pg_size_pretty(pg_relation_size('messages_campaign_queue_idx'))")"
  curl -s -o /dev/null -X POST $api/campaigns/$huge/stop
  until [ "$(sql "SELECT count(*) FROM messages WHERE campaign_id = '$huge' AND status IN ('pending', 'sending')")" = 0 ]; do sleep 1; done; done ) 9>/tmp/ab-order.lock
echo "sent twice, over the limit: $(curl -s http://127.0.0.1:$MOCK_PROVIDER_PORT/stats | grep -o '"delivered_twice":[0-9]*\|"over_limit":[0-9]*' | tr '\n' ' ')"
