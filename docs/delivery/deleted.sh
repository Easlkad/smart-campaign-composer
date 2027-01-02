#!/usr/bin/env bash
# Deletes customers after the approval, before and after their messages are
# written, in a temporary stack. Usage: docs/delivery/deleted.sh first-port
base=$1
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=sccdelete ANTHROPIC_API_KEY=
export API_PORT=$((base+1)) MOCK_PROVIDER_PORT=$((base+2)) POSTGRES_PORT=$((base+3))
trap 'docker compose down -v >/dev/null 2>&1' EXIT
docker compose up -d --build --wait api worker >/tmp/delete-up.log 2>&1; echo "up exit $?"
. docs/sign-in.sh; sign_in http://127.0.0.1:$API_PORT
docker compose build -q delete-customer
api=http://127.0.0.1:$API_PORT
sql() { docker compose exec -T postgres psql -U campaign -d campaign -At -F ' ' -c "$1" </dev/null; }
remove() { docker compose run --rm -T delete-customer "$1" </dev/null 2>/dev/null | sed 's/.*"msg":"\([^"]*\)".*/  \1/'; }
approve() {
  text='"sms":"Selam {{first_name}}","email_subject":"Konu","email_body":"Metin"'
  id=$(curl -s $api/campaigns -d '{"brief":"'"$1"'","unsupported":[],"language":"tr","rule":{"conditions":[{"type":"city","cities":["'"$1"'"]}]},"texts":[{"language":"tr",'"$text"'},{"language":"en",'"$text"'}]}' | sed 's/^{"id":"\([^"]*\)".*/\1/')
  curl -s -o /dev/null -w "$1 approved, status %{http_code}\n" $api/campaigns/$id/approve -d '{"version":1,"scheduled_at":'"$2"'}'
}
states() { sql "SELECT status, coalesce(reason, '-'), count(*) FROM messages WHERE campaign_id = '$1' GROUP BY 1, 2 ORDER BY 1, 2" | paste -sd '|'; }

approve Bursa "\"$(date -u -d '+30 seconds' +%FT%TZ)\""; written=$id; sleep 3
echo "messages are written and wait for the start: $(states $written)"
for customer in $(sql "SELECT customer_id FROM messages WHERE campaign_id = '$written' AND channel = 'sms' ORDER BY id DESC LIMIT 3"); do remove $customer; done
echo "the last one again:"; remove $customer

docker compose stop worker >/dev/null 2>&1
approve Ankara null; unwritten=$id
echo "no worker, messages written: $(sql "SELECT count(*) FROM messages WHERE campaign_id = '$unwritten'")"
for customer in $(sql "SELECT customer_ids[1] FROM recipient_parts WHERE campaign_id = '$unwritten' AND channel = 'email' LIMIT 2"); do remove $customer; done
echo "somebody unknown:"; docker compose run --rm -T delete-customer 01a2d2c6-9c70-79c2-bdb2-c8db9dbd111e </dev/null 2>/dev/null | grep -o '"error".*'
docker compose up -d --wait worker >/dev/null 2>&1

for _ in $(seq 60); do
  [ "$(sql "SELECT (SELECT count(*) FROM recipient_parts) + (SELECT count(*) FROM messages WHERE status IN ('pending', 'sending'))")" = 0 ] && break; sleep 2
done
echo "deleted after the messages were written: $(states $written)"
echo "deleted before the messages were written: $(states $unwritten)"
echo "messages of deleted customers that were not skipped: $(sql "SELECT count(*) FROM messages m JOIN customers c ON c.id = m.customer_id WHERE c.deleted_at IS NOT NULL AND m.status <> 'skipped'")"
