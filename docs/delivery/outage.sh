#!/usr/bin/env bash
# Refuses the key of the provider and freezes the database while messages are
# being sent. Uses a separate stack; remove it with
# docker compose -p sccscale down -v
cd "$(dirname "$0")/../.."
export COMPOSE_PROJECT_NAME=sccscale WEB_PORT=28080 API_PORT=28081-28082 MOCK_PROVIDER_PORT=28085 POSTGRES_PORT=25432 ANTHROPIC_API_KEY=
docker compose up -d --wait --scale api=2 --scale worker=5 >"${TMPDIR:-/tmp}"/scale-up.log 2>&1; echo "up $?"
. docs/sign-in.sh; sign_in http://127.0.0.1:28080/api
docker compose ps --format '{{.Service}} {{.Ports}}' | sort | uniq -c
sql() { docker compose exec -T postgres psql -U campaign -d campaign -At -F ' ' -c "$1" </dev/null; }
left() { sql "SELECT status, coalesce(reason,'-'), count(*) FROM messages GROUP BY 1,2 ORDER BY 1,2" | tr '\n' ';'; }
echo "connections: $(sql "SELECT count(*) FROM pg_stat_activity WHERE datname='campaign'")"
sleep 3
approve() { id=$(curl -s http://127.0.0.1:28080/api/campaigns -d '{"brief":"x","unsupported":[],"rule":{"conditions":['"$1"']},"language":"tr","texts":[{"language":"tr","sms":"Selam {{first_name}}","email_subject":"Konu","email_body":"Metin"},{"language":"en","sms":"Selam {{first_name}}","email_subject":"Konu","email_body":"Metin"}]}' | sed 's/.*"id":"\([^"]*\)".*/\1/'); curl -s http://127.0.0.1:28080/api/campaigns/$id/approve -d '{"version":1}' | grep -o '"messages":{[^}]*}'; }
approve '{"type":"city","cities":["Trabzon"]}'; sleep 0.7
echo "5 idle workers, 0.7s after a small approval: $(left)"
for i in $(seq 40); do [ "$(sql "SELECT count(*) FROM messages WHERE status IN ('pending','sending')")" = 0 ] && break; sleep 0.5; done
echo "== provider refuses the key"
docker compose stop mock-provider >/dev/null 2>&1
echo 'server { listen 8080; location / { return 401; } }' > "${TMPDIR:-/tmp}"/refuse.conf
docker run -d --quiet --name sccscale-refuse --network sccscale_default --network-alias mock-provider -v "${TMPDIR:-/tmp}"/refuse.conf:/etc/nginx/conf.d/default.conf:ro nginx:alpine >/dev/null
approve '{"type":"city","cities":["Ankara"]}'
sleep 8; echo "after 8s: $(left)"
docker rm -f sccscale-refuse >/dev/null; docker compose start mock-provider >/dev/null 2>&1
echo "== key repaired"; sleep 6; echo "after 6s: $(left)"; echo "connections while sending: $(sql "SELECT count(*) FROM pg_stat_activity WHERE datname='campaign'")"
echo "== database frozen for 12s"; docker compose pause postgres >/dev/null 2>&1; sleep 12; docker compose unpause postgres >/dev/null 2>&1
for i in $(seq 45); do [ "$(sql "SELECT count(*) FROM messages WHERE status IN ('pending','sending')")" = 0 ] && break; sleep 1; done
echo "end after ${i}s: $(left)"
curl -s http://127.0.0.1:28085/stats
docker compose logs worker --no-log-prefix 2>/dev/null | grep -v '"INFO"' | sed 's/"time":"[^"]*",//; s/"message_id":"[^"]*",//; s/user=.*//; s/"pause_ms":[0-9]*//' | sort | uniq -c | sort -rn | cut -c1-230 | head -14
echo "== 20 requests through nginx, answered by"
for i in $(seq 20); do curl -s -o /dev/null http://127.0.0.1:28080/api/campaigns/00000000-0000-7000-8000-000000000000; done
for p in 28081 28082; do echo "api on $p: $(curl -s http://127.0.0.1:$p/metrics | grep 'http_request_duration_seconds_count' | grep 'GET /campaigns/{id}"' | sed 's/.* //')"; done
echo "sent in total: $(sql "SELECT count(*) FROM messages WHERE status='sent'")"
