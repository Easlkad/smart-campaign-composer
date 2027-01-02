#!/usr/bin/env bash
# Checks a text again and again with 500,000 customers, and deletes a customer
# who is shown in the preview. Usage: docs/performance/cache.sh first-port
base=$1
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=scccache ANTHROPIC_API_KEY=
export API_PORT=$((base+1)) POSTGRES_PORT=$((base+3))
trap 'docker compose down -v >/dev/null 2>&1' EXIT
docker compose up -d --build --wait api >/tmp/cache-up.log 2>&1; echo "up exit $?"; docker compose build -q delete-customer
. docs/sign-in.sh; sign_in http://127.0.0.1:$API_PORT
sql() { docker compose exec -T postgres psql -q -U campaign -d campaign -At -c "$1" </dev/null; }
sql "INSERT INTO customers (first_name,last_name,email,phone,city) SELECT 'Ad'||n%200, 'Soyad'||n%300, 'big'||n||'@example.com', 'big'||n, 'Rize' FROM generate_series(1,500000) n"
sql "INSERT INTO customers (first_name,last_name,email,phone,city) VALUES ('Silinecekmüşteri', 'Uzunsoyad', 'gone@example.com', 'gone', 'Rize')"; sql "VACUUM ANALYZE"
body='{"brief":"Duyuru","rule":{"conditions":[{"type":"city","cities":["Rize"]}]},"language":"tr","main_language":"tr","content":{"sms":"Selam {{first_name}}","email_subject":"Konu","email_body":"Metin"}}'
check() { curl -s -o /tmp/cache-answer -w '%{time_total} %{http_code}\n' http://127.0.0.1:$API_PORT/content/check -d "$body"; }
shown() { grep -c Silinecek /tmp/cache-answer; }
report() { awk -v name="$1" '{ ms = $1 * 1000; if ($2 != 200) bad++; t[NR] = ms } END { n = asort_(t, NR); printf "%-34s median %6.1f ms, slowest of 20 %6.1f ms, failed %d\n", name, t[int((n + 1) / 2)], t[int(n * 0.95 + 0.5)], bad }
  function asort_(a, n,  i, j, v) { for (i = 2; i <= n; i++) { v = a[i]; for (j = i - 1; j > 0 && a[j] > v; j--) a[j + 1] = a[j]; a[j + 1] = v } return n }'; }
many() { for _ in $(seq "$1"); do [ -n "$2" ] && docker compose exec -T redis redis-cli --raw eval "for _, k in ipairs(redis.call('KEYS', '*')) do if k:find('longest') or k:find('samples') or k:find('vocabulary') then redis.call('DEL', k) end end" 0 </dev/null >/dev/null; check; done; }
check >/dev/null
many 20 empty | report "nothing in the cache"
many 300 | report "everything in the cache"
echo "the customer is shown: $(shown)"
id=$(sql "SELECT id FROM customers WHERE phone = 'gone'")
docker compose run --rm -T delete-customer "$id" </dev/null 2>/dev/null | sed 's/.*"msg":"\([^"]*\)".*/\1/'
began=$(date +%s%N); echo "first check after it: $(check | awk '{ printf "%.1f ms", $1 * 1000 }'), the customer is shown: $(shown)"
while [ "$(shown)" != 0 ]; do sleep 1; check >/dev/null; done
echo "gone after $(( ($(date +%s%N) - began) / 1000000000 )) s"
many 300 | report "everything in the cache again"

docker compose stop redis >/dev/null 2>&1
sql "INSERT INTO customers (first_name,last_name,email,phone,city) VALUES ('Başkası', 'B', 'other@example.com', 'other', 'Rize')"
echo "without redis:"; docker compose run --rm -T --no-deps delete-customer "$(sql "SELECT id FROM customers WHERE phone = 'other'")" </dev/null 2>/dev/null | sed 's/.*"msg":"\([^"]*\)".*/  \1/'
echo "  deleted: $(sql "SELECT count(*) FROM customers WHERE deleted_at IS NOT NULL")"
