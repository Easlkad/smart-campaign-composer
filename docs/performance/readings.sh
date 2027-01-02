#!/usr/bin/env bash
# Measures the question about "or" with 500,000 customers in a temporary stack.
# Usage: docs/performance/readings.sh first-port
base=$1
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=sccreadings ANTHROPIC_API_KEY=
export API_PORT=$((base+1)) MOCK_PROVIDER_PORT=$((base+2)) POSTGRES_PORT=$((base+3))
docker compose up -d --build --wait api >/tmp/readings-up.log 2>&1; echo "up exit $?"
. docs/sign-in.sh; sign_in http://127.0.0.1:$API_PORT
# The sample data would collide with the data of the measurement.
{ echo "TRUNCATE customers, products CASCADE;"; cat docs/performance/data.sql; } |
  docker compose exec -T postgres psql -q -v ON_ERROR_STOP=1 -U campaign -d campaign || exit 1
docker compose exec -T postgres psql -U campaign -d campaign -At -F " " -c "SELECT (SELECT count(*) FROM customers), (SELECT count(*) FROM orders), (SELECT count(*) FROM order_items), (SELECT count(*) FROM cart_items)" </dev/null
ask() { curl -s -o /tmp/readings.json -w '%{time_total}s ' "http://127.0.0.1:$API_PORT/segments/$1" -d "{\"rule\":$2${3:-}}"; }
measure() { # name, rule
  echo "## $1"
  printf 'audience: '; for _ in 1 2 3; do ask audience "$2" ',"language":"tr"'; done; echo
  printf 'readings: '; for _ in 1 2 3; do ask readings "$2"; done; echo
  grep -o '"total":[0-9]*,"groups":\[[0-9,]*\]' /tmp/readings.json
}
city='{"type":"city","cities":["İzmir"]}'
cart='{"type":"carts","count":{"min":1},"within_days":30}'
new='{"type":"membership","days":{"max":7}}'
spent='{"type":"total_spent","amount_try":{"min":300},"within_days":90}'
orders='{"type":"orders","count":{"min":3},"within_days":90}'
measure 'city AND (cart OR new member)' "{\"conditions\":[$city],\"any_of\":[{\"conditions\":[$cart]},{\"conditions\":[$new]}]}"
measure 'spent OR 3 orders' "{\"conditions\":[],\"any_of\":[{\"conditions\":[$spent]},{\"conditions\":[$orders]}]}"
measure 'city AND (spent OR 3 orders OR cart)' "{\"conditions\":[$city],\"any_of\":[{\"conditions\":[$spent]},{\"conditions\":[$orders]},{\"conditions\":[$cart]}]}"
docker compose down -v >/dev/null 2>&1
