#!/usr/bin/env bash
# Breaks a temporary stack in several ways while a campaign of 500,000 messages
# is sent, and counts the messages in the busiest second of each channel.
# "leave" is measured in the workers, "arrive" in the mock provider.
# With numbers of workers, each of them goes through the worst case instead: the
# database freezes, and Redis loses its data just when everybody is late.
# Usage: docs/delivery/rate-limit.sh first-port [workers...]
base=$1; shift
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=sccrate ANTHROPIC_API_KEY= LOG_LEVEL=debug
export API_PORT=$((base+1)) MOCK_PROVIDER_PORT=$((base+2)) POSTGRES_PORT=$((base+3))
work=$(mktemp -d); trap 'docker compose down -v >/dev/null 2>&1; rm -rf "$work"' EXIT
docker compose up -d --build --wait api worker >/tmp/rate-up.log 2>&1; echo "up exit $?"
api=http://127.0.0.1:$API_PORT
[ $# = 0 ] || { # Every worker may open several connections.
  docker compose exec -T postgres psql -q -U campaign -d campaign -c "ALTER SYSTEM SET max_connections = 400" </dev/null
  docker compose restart postgres >/dev/null 2>&1; docker compose up -d --wait api worker >/dev/null 2>&1; }
sql() { docker compose exec -T postgres psql -U campaign -d campaign -At -F ' ' -c "$1" </dev/null; }
missed() { for container in $(docker compose ps -q worker); do docker exec "$container" wget -qO- http://127.0.0.1:8080/metrics </dev/null; done | awk '/^campaign_turns_missed_total/ { n += $2 } END { print n + 0 }'; }
phase() { echo "$(date -u +%FT%T.%NZ) $(missed) $*" >>"$work/phases"; }
# Freezes a container several times, for so many seconds.
freeze() { for _ in $(seq "$3"); do docker pause "$COMPOSE_PROJECT_NAME-$1-1" >/dev/null; sleep "$2"; docker unpause "$COMPOSE_PROJECT_NAME-$1-1" >/dev/null; sleep 1.5; done; }

sql "WITH added AS (INSERT INTO customers (first_name,last_name,email,phone,city) SELECT 'Ad','Soyad','big'||n||'@example.com','big'||n,'Rize' FROM generate_series(1,250000) n RETURNING id)
  INSERT INTO channel_consents (customer_id,channel,granted) SELECT id, channel, true FROM added, (VALUES ('sms'),('email')) c(channel)" >/dev/null; sql "VACUUM ANALYZE" >/dev/null
text='"sms":"Selam","email_subject":"Konu","email_body":"Metin"'
id=$(curl -s $api/campaigns -d '{"brief":"big","unsupported":[],"language":"tr","rule":{"conditions":[{"type":"city","cities":["Rize"]}]},"texts":[{"language":"tr",'"$text"'},{"language":"en",'"$text"'}]}' | sed 's/^{"id":"\([^"]*\)".*/\1/')
curl -s -o /dev/null $api/campaigns/$id/approve -d '{"version":1}'

phase "messages are being written"; for _ in $(seq 60); do [ "$(sql "SELECT count(*) FROM recipient_parts")" = 0 ] && break; sleep .5; done
if [ $# = 0 ]; then
phase "nothing is wrong";           sleep 12
phase "database frozen 4 x 0.3 s";  freeze postgres .3 4
phase "database frozen 2 x 3 s";    freeze postgres 3 2
phase "a worker frozen 4 x 0.7 s";  freeze worker .7 4
phase "a worker frozen 33 s";       freeze worker 33 1; sleep 3
phase "redis loses its data, 3 x";  for _ in 1 2 3; do docker compose exec -T redis redis-cli flushall </dev/null >/dev/null; sleep 3; done
phase "provider frozen 4 x 0.7 s";  freeze mock-provider .7 4
fi
lose_everything() {
  docker pause $COMPOSE_PROJECT_NAME-postgres-1 >/dev/null; sleep .6; docker unpause $COMPOSE_PROJECT_NAME-postgres-1 >/dev/null
  sleep "$1"; docker exec $COMPOSE_PROJECT_NAME-redis-1 redis-cli flushall >/dev/null; sleep 4
}
for workers in "$@"; do
  docker compose up -d --wait --no-recreate --scale worker="$workers" worker >/dev/null 2>&1; sleep 2
  phase "$workers workers, nothing is wrong"; sleep 6
  phase "$workers workers, worst case 4 x"; for late in 0 .1 .2 .4; do lose_everything $late; done
done
phase end

docker compose logs worker --no-log-prefix 2>/dev/null | grep '"message leaves"' | sed 's/^/leave /' >"$work/times"
docker compose logs mock-provider --no-log-prefix 2>/dev/null | grep '"message arrives"' | sed 's/^/arrive /' >>"$work/times"
printf '%-28s %6s %7s %14s %7s\n' phase leave arrive "sms+email/s" missed
sed 's/^\([a-z]*\) .*"time":"\([^"]*\)".*"channel":"\([^"]*\)".*/\2 \1 \3/' "$work/times" | sort | awk '
  function seconds(time) { split(substr(time, 12), t, /[:Z]/); return t[1] * 3600 + t[2] * 60 + t[3] }
  function report() { if (name != "") printf "%-28s %6d %7d %14.0f %7d\n", name, busiest["leave"], busiest["arrive"], leaves / (ends - begins), missed }
  function next_phase() {
    ends = at[current + 1]; report(); current++
    name = names[current]; begins = at[current]; missed = counts[current + 1] - counts[current]
    leaves = 0; delete busiest; delete first; delete last; delete times
  }
  NR == FNR { n++; at[n] = seconds($1); counts[n] = $2; $1 = $2 = ""; sub(/^ */, ""); names[n] = $0; next }
  {
    time = seconds($1)
    while (current < n && time >= at[current + 1]) next_phase()
    if (current < 1 || current == n) next
    key = $2 " " $3; times[key, ++last[key]] = time
    if (!first[key]) first[key] = 1
    while (time - times[key, first[key]] >= 1) first[key]++
    if (last[key] - first[key] + 1 > busiest[$2]) busiest[$2] = last[key] - first[key] + 1
    if ($2 == "leave") leaves++
  }
  END { while (current < n) next_phase() }' "$work/phases" -
echo "provider: $(curl -s http://127.0.0.1:$MOCK_PROVIDER_PORT/stats)"
echo "messages: $(sql "SELECT status, coalesce(reason, '-'), count(*) FROM messages GROUP BY 1, 2 ORDER BY 1, 2" | paste -sd '|')"
