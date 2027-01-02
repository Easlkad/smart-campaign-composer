#!/usr/bin/env bash
# With 5 million customers: what building the indexes does to somebody who
# writes customers, whether a text is ever called too long by mistake, and how
# long a check takes. About 5 minutes. Usage: docs/performance/lengths.sh first-port
base=$1
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=scclengths ANTHROPIC_API_KEY= API_PORT=$((base+1)) POSTGRES_PORT=$((base+3))
trap 'docker compose down -v >/dev/null 2>&1' EXIT
docker compose up -d --build --wait api >/tmp/lengths-up.log 2>&1; echo "up exit $?"
psql() { docker compose exec -T postgres psql -q -v ON_ERROR_STOP=1 -U campaign -d campaign -At "$@"; }
indexes="customers_sample_idx customers_city_idx customers_first_name_length_idx customers_last_name_length_idx"
# The migrations after this one are undone too: goose refuses to fill a gap.
later() { for file in $(ls -r backend/migrations/*.sql); do [ "$(basename "$file" | cut -c1-5)" -gt 20 ] && sed '1,/+goose Down/d' "$file"; done; }
forget_indexes() { later | psql >/dev/null 2>&1; for i in $indexes; do psql -c "DROP INDEX IF EXISTS $i" </dev/null 2>/dev/null; done; psql -c "DELETE FROM goose_db_version WHERE version_id >= 20" </dev/null; }
forget_indexes
psql <<'SQL'
SET synchronous_commit = off;
INSERT INTO customers (first_name, last_name, email, phone, city)
SELECT 'Ad' || n % 200, 'Soyad' || n % 300, n || '@x.test', n,
  (ARRAY['İstanbul','İstanbul','İstanbul','Ankara','Ankara','İzmir','Bursa','Adana','Konya','Muğla','Trabzon','Samsun'])[1 + n % 12]
FROM generate_series(1, 5000000) n;
-- In every city the longest first and last name have another length.
INSERT INTO customers (first_name, last_name, email, phone, city)
SELECT repeat('ş', 20 + n::int), repeat('b', 45 - n::int), 'long' || n || '@x.test', 'long' || n, city
FROM (SELECT city, row_number() OVER (ORDER BY city) * 2 AS n FROM (SELECT DISTINCT city FROM customers) c) c;
SQL
psql -c "VACUUM ANALYZE customers" </dev/null

echo 'INSERT INTO customers (first_name, last_name, email, phone, city) VALUES ($$Yeni$$, $$Kisi$$, uuidv7() || $$@x.test$$, uuidv7(), $$Adana$$);' | docker compose exec -T postgres sh -c 'cat >/tmp/write.sql'
# Somebody writes customers one after the other while "$@" runs.
while_writing() {
  docker compose exec -T postgres sh -c 'rm -f /tmp/log.*; pgbench -n -U campaign -d campaign -f /tmp/write.sql -T 60 -l --log-prefix=/tmp/log' </dev/null >/dev/null 2>&1 & 
  sleep 2; local began=$(date +%s%N); "$@"; local took=$(( ($(date +%s%N) - began) / 1000000 ))
  sleep 1; docker compose exec -T postgres pkill -INT pgbench </dev/null; wait $!
  docker compose exec -T postgres sh -c 'cat /tmp/log.*' </dev/null | awk -v took=$took '{ n++; if ($3 > m) m = $3 } END { printf "took %.1f s, meanwhile %d customers written, the longest wait was %.0f ms\n", took / 1000, n, m / 1000 }'
}
plainly() { sed -n '/+goose Up/,/+goose Down/p' backend/migrations/00020*.sql | grep -v '^--' | sed 's/CONCURRENTLY//' | psql >/dev/null 2>&1; }
migrate() { docker compose run --rm -T migrate </dev/null >/tmp/lengths-migrate.log 2>&1 || echo "the migration failed"; }
echo "## CREATE INDEX"; while_writing plainly; forget_indexes
echo "## CREATE INDEX CONCURRENTLY, the migration"; while_writing migrate
echo "## the migration is interrupted"
forget_indexes; (sleep 4; psql -c "SELECT pg_cancel_backend(pid) FROM pg_stat_activity WHERE query LIKE 'CREATE INDEX%' AND pid <> pg_backend_pid()" </dev/null >/dev/null) & migrate; wait $!
state="SELECT 'valid indexes: ' || count(*) FILTER (WHERE indisvalid) || ', broken: ' || count(*) FILTER (WHERE NOT indisvalid) FROM pg_index WHERE indexrelid::regclass::text IN ('${indexes// /\',\'}')"
psql -c "$state" </dev/null; echo "again:"; migrate; psql -c "$state" </dev/null
psql -c "$state" </dev/null | grep -q "valid indexes: 4, broken: 0" || { echo "the indexes are missing"; exit 1; }
psql -c "SELECT indexrelname || ' ' || pg_size_pretty(pg_relation_size(indexrelid)) FROM pg_stat_user_indexes WHERE indexrelname IN ('${indexes// /\',\'}')" -c "VACUUM ANALYZE customers" </dev/null

echo "## is a text ever called too long by mistake?"
# Only now: undoing the migrations has removed every session.
. docs/sign-in.sh; sign_in http://127.0.0.1:$API_PORT
api=http://127.0.0.1:$API_PORT; right=0; wrong=0; rescued=0
all=$(psql -c "SELECT max(char_length(first_name)) FROM customers" </dev/null)
mapfile -t cities < <(psql -c "SELECT DISTINCT city FROM customers ORDER BY city" </dev/null)
verify() { # conditions in the API, the same in SQL
  longest=$(psql -c "SELECT max(char_length(first_name)) FROM customers WHERE $2" </dev/null)
  for text in 100 $((160-all)) $((161-all)) $((160-longest)) $((161-longest)) 159; do
    answer=$(curl -s $api/content/check -d '{"brief":"b","rule":{"conditions":['"$1"']},"language":"tr","main_language":"tr","content":{"sms":"'"$(printf "%${text}s" | tr ' ' a)"'{{first_name}}","email_subject":"K","email_body":"M"}}')
    says=fits; [[ $answer == *too_long* ]] && says=too_long
    is=fits; [ $((text + longest)) -gt 160 ] && is=too_long
    [ $((text + all)) -gt 160 ] && [ $is = fits ] && rescued=$((rescued+1))
    if [ $says = $is ] && [[ $answer == *'"sizes"'* ]]; then right=$((right+1)); else wrong=$((wrong+1)); echo "  wrong: $2, $text characters, says $says, is $is"; fi
  done
}
verify '' true
for city in "${cities[@]}"; do verify '{"type":"city","cities":["'"$city"'"]}' "city = '$city'"; done
for i in 0 2 4 6; do a=${cities[i]} b=${cities[i+1]}; verify '{"type":"city","cities":["'"$a"'","'"$b"'"]}' "city IN ('$a', '$b')"; done
echo "right $right, wrong $wrong; $rescued texts fit although the longest name of all customers would not"

echo "## checks while a customer is deleted every second"
cookie=$(awk '/campaign_session/ { print $6 "=" $7 }' "$session")
for options in "50 0" "50 2" "300 2"; do set -- $options
  docker run --rm --network ${COMPOSE_PROJECT_NAME}_default -v "$PWD/docs/performance/editors.js:/editors.js:ro" -e EDITORS=$1 -e TOO_LONG=$2 -e SESSION="$cookie" node:24-alpine node /editors.js; done
