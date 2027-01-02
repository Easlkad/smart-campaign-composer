#!/usr/bin/env bash
# The history of campaigns with 300,000 campaigns and 3 million events, through the
# API. About 3 minutes, mostly for the data. Usage: docs/performance/campaign-history.sh first-port
base=$1
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=scchistory ANTHROPIC_API_KEY= API_PORT=$((base+1)) MOCK_PROVIDER_PORT=$((base+2)) POSTGRES_PORT=$((base+3))
trap 'docker compose down -v >/dev/null 2>&1' EXIT
docker compose up -d --build --wait api mock-provider >/tmp/history-up.log 2>&1; echo "up exit $?"
. docs/sign-in.sh
psql() { docker compose exec -T postgres psql -q -v ON_ERROR_STOP=1 -U campaign -d campaign -At "$@"; }
undo() { for file in $(ls -r backend/migrations/*.sql); do [ "$(basename "$file" | cut -c1-5)" -ge 26 ] && sed '1,/+goose Down/d' "$file"; done; echo "DELETE FROM goose_db_version WHERE version_id >= 26;"; }
undo | psql || exit 1
# The campaigns of the search, without their messages, and with a text in two languages.
{ sed -e '/^INSERT INTO messages/,$d' -e 's/^SET session_replication_role = replica;//' docs/performance/campaign-search.sql; echo "
INSERT INTO campaign_contents (campaign_id, language, variant, sms, email_subject, email_body, written_for)
SELECT id, spoken, 'a', left(brief, 130), left(brief, 40), brief || ' ' || reverse(brief), rule FROM campaigns, (VALUES ('tr'), ('en')) AS languages (spoken);"; } |
  psql >/dev/null || exit 1
psql -c "VACUUM ANALYZE" </dev/null

echo "## the migration, while somebody saves new campaigns and changes old ones"
psql -c "CREATE TABLE saves (kind text, seconds float)" </dev/null
psql >/dev/null 2>&1 <<'SQL' &
DO $$ DECLARE began timestamptz; target uuid; BEGIN
  FOR i IN 1..100000 LOOP
    EXIT WHEN to_regclass('migrated') IS NOT NULL;
    began := clock_timestamp();
    INSERT INTO campaigns (brief, rule, unsupported, language) VALUES ('KAYIT ' || i, '{"conditions":[]}', '[]', 'tr');
    INSERT INTO saves VALUES ('new', extract(epoch FROM clock_timestamp() - began)); COMMIT;
    SELECT id INTO target FROM campaigns WHERE id > uuidv7(-random() * 600 * interval '1 day') ORDER BY id LIMIT 1; COMMIT;
    began := clock_timestamp();
    UPDATE campaigns SET rule = rule WHERE id = target;
    INSERT INTO saves VALUES ('changed', extract(epoch FROM clock_timestamp() - began)); COMMIT;
    PERFORM pg_sleep(0.02);
  END LOOP; END $$
SQL
sleep 1; began=$(date +%s%N)
docker compose run --rm -T migrate </dev/null >/tmp/history-migrate.log 2>&1 || { echo "the migration failed"; exit 1; }
echo "both migrations: $(( ($(date +%s%N) - began) / 1000000 )) ms"
psql -c "CREATE TABLE migrated ()" </dev/null; wait $!
size="pg_size_pretty(pg_table_size('campaign_events')) || ', indexes ' || pg_size_pretty(pg_indexes_size('campaign_events')) FROM campaign_events"
psql -c "SELECT kind || ': ' || count(*) || ' saves, longest ' || round(max(seconds)::numeric * 1000) || ' ms' FROM saves GROUP BY kind ORDER BY kind DESC" \
  -c "SELECT count(*) || ' events, ' || $size" \
  -c "SELECT 'campaigns without any: ' || count(*) FROM campaigns c WHERE brief NOT LIKE 'KAYIT %' AND NOT EXISTS (SELECT FROM campaign_events WHERE campaign_id = c.id)" </dev/null

api=http://127.0.0.1:$API_PORT; sign_in $api
field() { grep -o "\"$1\":[^,}]*" | head -1 | cut -d: -f2- | tr -d '"'; }
post() { curl -s -H 'Content-Type: application/json' -X "$1" -d "$3" "$api/campaigns$2"; }
# body takes the fields before the draft, and a number that makes the text a new one.
body() { printf '{%s,"rule":{"conditions":[]},"texts":[{"language":"tr","sms":"Selam %s","email_subject":"Konu","email_body":"%s"}]}' "$1" "$2" "$(printf 'Yeni sezon ürünleri sizi bekliyor. %.0s' $(seq 15))"; }
# saves prints the middle of 101 saves, one after the other.
saves() {
  id=$(post POST "" "$(body '"brief":"Hafta sonu indirimi","language":"tr","unsupported":[]' 0)" | field id)
  [ -n "$id" ] || { echo "the campaign was not created"; exit 1; }
  for n in $(seq 101); do curl -s -o /dev/null -w '%{http_code} %{time_total}\n' -H 'Content-Type: application/json' -X PUT -d "$(body "\"version\":$n" "$n")" "$api/campaigns/$id"; done |
    sort -k2 -n | awk -v name="$1" '{ codes[$1]++; if (NR == 51) middle = $2; if (NR == 96) slow = $2 } END { for (c in codes) printf "%s: %d saves with status %s, ", name, codes[c], c; printf "middle %.1f ms, 95%% below %.1f ms\n", middle * 1000, slow * 1000 }'
}
echo "## saving"; saves "with 300,000 campaigns"
psql <<SQL || exit 1
SET synchronous_commit = off;
INSERT INTO campaign_events (campaign_id, number, group_start, version, kind, actor_id, draft)
SELECT campaign_id, 100 + n, 101, 1000 + n, 'edited', actor_id, draft FROM campaign_events, generate_series(1, 9) n
WHERE number = 1 AND draft IS NOT NULL AND campaign_id <> '$id';
SQL
psql -c "VACUUM ANALYZE campaign_events" -c "SELECT count(*) || ' events, ' || $size" </dev/null
saves "with 3 million events"
busy=$id
psql -c "INSERT INTO campaign_events (campaign_id, number, group_start, version, kind, actor_id, draft)
  SELECT campaign_id, number + n, number + n - (n - 1) % 50, version + n, 'edited', actor_id, draft FROM campaign_events, generate_series(1, 20000) n WHERE campaign_id = '$busy' AND version = 102" \
  -c "UPDATE campaigns SET version = 20102 WHERE id = '$busy'" </dev/null

# ask prints the middle of five answers.
ask() {
  for _ in 1 2 3 4 5; do curl -s -o /tmp/history-answer -w '%{http_code} %{time_total}\n' "$api/campaigns/$busy$2"; done | sort -k2 -n | sed -n 3p |
    awk -v name="$1" '{ printf "%-44s %s %6.1f ms\n", name, $1, $2 * 1000 }'
}
cursor() { printf '%s' "$1" | base64 -w0 | tr '+/' '-_' | tr -d '='; }
echo "## reading a campaign that was saved 20,000 times"
ask "the newest 25 edits, of 50 saves each" "/history"
ask "the newest 25 saves" "/history?grouped=false"
ask "15,000 saves further back" "/history?cursor=$(cursor 5000)"
ask "a version" "/revisions/10000"
ask "the campaign itself" ""
echo "a return to version 5: $(curl -s -o /tmp/history-answer -w '%{http_code} %{time_total}' -H 'Content-Type: application/json' -X POST -d '{"version":20102,"from_version":5}' "$api/campaigns/$busy/restore") s, now version $(field version </tmp/history-answer)"
