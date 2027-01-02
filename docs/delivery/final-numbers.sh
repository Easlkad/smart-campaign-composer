#!/usr/bin/env bash
# Compares the list with the messages themselves, while three workers send and
# things go wrong. The provider does not know a message again, so lost answers
# end as "unknown". About a minute and a half.
# Usage: docs/delivery/final-numbers.sh first-port
base=$1
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=sccfinal ANTHROPIC_API_KEY= PROVIDER_IDEMPOTENT=false
export API_PORT=$((base+1)) MOCK_PROVIDER_PORT=$((base+2)) POSTGRES_PORT=$((base+3))
trap 'docker compose down -v >/dev/null 2>&1' EXIT
api=http://127.0.0.1:$API_PORT
docker compose up -d --build --wait api mock-provider >/tmp/final-up.log 2>&1; echo "up exit $?"
. docs/sign-in.sh; sign_in http://127.0.0.1:$API_PORT
sql() { docker compose exec -T postgres psql -q -U campaign -d campaign -At -F ' ' -c "$1" </dev/null; }
approve() { # city
  text='"sms":"Selam","email_subject":"Konu","email_body":"Metin"'
  id=$(curl -s $api/campaigns -d '{"brief":"b","unsupported":[],"language":"tr","rule":{"conditions":[{"type":"city","cities":["'"$1"'"]}]},"texts":[{"language":"tr",'"$text"'},{"language":"en",'"$text"'}]}' | sed 's/^{"id":"\([^"]*\)".*/\1/')
  curl -s -o /dev/null $api/campaigns/$id/approve -d '{"version":1,"fallbacks_accepted":["de","fr","ar","ru"]}'; echo "$id"
}
# Only campaigns whose numbers are saved: the others change between two questions.
truth="SELECT c.id, c.final_messages + (SELECT coalesce(sum(size),0) FROM recipient_parts WHERE campaign_id = c.id), c.final_sent,
  (SELECT count(*) FROM messages WHERE campaign_id = c.id) + (SELECT coalesce(sum(size),0) FROM recipient_parts WHERE campaign_id = c.id),
  (SELECT count(*) FROM messages WHERE campaign_id = c.id AND status = 'sent') FROM campaigns c WHERE final_messages IS NOT NULL"
compared=0; wrong=0
compare() { while read -r id all sent real_all real_sent; do [ -z "$id" ] && continue
  compared=$((compared+1)); [ "$all $sent" = "$real_all $real_sent" ] || { wrong=$((wrong+1)); echo "  wrong: $id says $all/$sent, is $real_all/$real_sent"; }; done < <(sql "$truth"); }
for city in Adana Ankara Konya Samsun Trabzon; do approve $city >/dev/null; done
stopped=$(approve İzmir)
sql "UPDATE recipient_parts SET set_aside_at = now() WHERE id IN (SELECT id FROM recipient_parts ORDER BY size DESC LIMIT 2)"
echo "set aside: $(sql "SELECT sum(size) FROM recipient_parts WHERE set_aside_at IS NOT NULL") people"
docker compose up -d --scale worker=3 worker >/dev/null 2>&1
for second in $(seq 1 75); do
  case $second in
    4) docker kill -s KILL sccfinal-worker-1 >/dev/null; echo "$second: a worker is killed";;
    6) docker pause sccfinal-worker-2 >/dev/null; echo "$second: a worker freezes, for longer than its lease";;
    8) curl -s -o /dev/null -X POST $api/campaigns/$stopped/stop; echo "$second: a campaign is stopped";;
    42) docker unpause sccfinal-worker-2 >/dev/null; echo "$second: the worker wakes up with late results";;
    50) echo "$second: the parts are repaired, $(sql "SELECT count(final_messages) FROM campaigns") campaigns have final numbers"; sql "UPDATE recipient_parts SET set_aside_at = NULL, failures = 0, retry_at = now()";;
  esac
  compare; sleep 0.8
done
echo "compared $compared times, wrong $wrong"
sql "SELECT 'campaigns ' || count(*) || ', with final numbers ' || count(final_messages) FROM campaigns"
echo "the list of the API against the messages, in the end:"
curl -s $api/campaigns | tr '{' '\n' | sed -n 's/.*"id":"\([^"]*\)".*"messages":\([0-9]*\),"waiting":\([0-9]*\),"sent":\([0-9]*\).*/\1 \2 \3 \4/p' | sort >/tmp/final-api
sql "SELECT c.id, count(m.id), count(m.id) FILTER (WHERE status IN ('pending','sending')), count(m.id) FILTER (WHERE status = 'sent') FROM campaigns c LEFT JOIN messages m ON m.campaign_id = c.id GROUP BY c.id ORDER BY c.id" >/tmp/final-sql
cmp /tmp/final-api /tmp/final-sql && echo "  the same for $(wc -l </tmp/final-api) campaigns"; cut -d' ' -f2- /tmp/final-api | sed 's/^/  /'
sql "SELECT status, coalesce(reason, '-'), count(*) FROM messages GROUP BY 1, 2 ORDER BY 1, 2" | sed 's/^/  /'
docker compose logs worker 2>/dev/null | grep '"level":"ERROR"' | sed 's/.*"msg":"\([^"]*\)".*/\1/' | sort | uniq -c
