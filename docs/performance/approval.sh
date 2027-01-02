#!/usr/bin/env bash
# Approves a million messages three times in a temporary stack without workers.
# Usage: docs/performance/approval.sh first-port [before|ab]
# "before" is for a checkout from the time when a campaign had one text, "ab" approves
# campaigns with an A/B test.
base=$1
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=sccapproval ANTHROPIC_API_KEY=
export API_PORT=$((base+1)) MOCK_PROVIDER_PORT=$((base+2)) POSTGRES_PORT=$((base+3))
sql() { docker compose exec -T postgres psql -U campaign -d campaign -At -F ' ' -c "$1" </dev/null; }
docker compose up -d --build --wait api >/tmp/approval-up.log 2>&1; echo "up exit $?"
. docs/sign-in.sh; sign_in http://127.0.0.1:$API_PORT
api=http://127.0.0.1:$API_PORT
sql "WITH added AS (INSERT INTO customers (first_name,last_name,email,phone,city) SELECT 'Ad','Soyad','big'||n||'@example.com','big'||n,'Rize' FROM generate_series(1,500000) n RETURNING id)
  INSERT INTO channel_consents (customer_id,channel,granted) SELECT id, channel, true FROM added, (VALUES ('sms'),('email')) c(channel)"
text='"sms":"Selam {{first_name}}","email_subject":"Konu","email_body":"Metin"'
draft='"content":{'$text'}'
if [ "$2" != before ]; then
  sql "UPDATE customers SET language = CASE WHEN right(phone, 1) < '8' THEN 'tr' ELSE 'en' END WHERE city = 'Rize'" >/dev/null
  draft='"language":"tr","texts":[{"language":"tr",'$text'},{"language":"en",'$text'}]'
fi
if [ "$2" = ab ]; then
  draft='"angle_b":"urgency","language":"tr","texts":[{"language":"tr",'$text'},{"language":"en",'$text'},{"language":"tr","variant":"b",'$text'},{"language":"en","variant":"b",'$text'}]'
fi
sql "VACUUM ANALYZE" >/dev/null
for run in 1 2 3; do
  id=$(curl -s $api/campaigns -d '{"brief":"big","unsupported":[],"rule":{"conditions":[{"type":"city","cities":["Rize"]}]},'"$draft"'}' | sed 's/^{"id":"\([^"]*\)".*/\1/')
  curl -s -o /dev/null -w "run $run: approved in %{time_total}s, status %{http_code}\n" $api/campaigns/$id/approve -d '{"version":1}'
done
[ "$2" = before ] || variants="variant,"
sql "SELECT campaign_id, $variants count(*) FROM messages GROUP BY 1 ${variants:+, 2} ORDER BY 1 ${variants:+, 2}"
docker compose down -v >/dev/null 2>&1
