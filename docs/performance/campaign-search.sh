#!/usr/bin/env bash
# The migration and the campaign search with 300,000 campaigns, through the API.
# About 3 minutes, mostly for the data. Usage: docs/performance/campaign-search.sh first-port
base=$1
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=sccfind ANTHROPIC_API_KEY= API_PORT=$((base+1)) MOCK_PROVIDER_PORT=$((base+2)) POSTGRES_PORT=$((base+3))
trap 'docker compose down -v >/dev/null 2>&1' EXIT
docker compose up -d --build --wait api mock-provider >/tmp/find-up.log 2>&1; echo "up exit $?"
. docs/sign-in.sh
psql() { docker compose exec -T postgres psql -q -v ON_ERROR_STOP=1 -U campaign -d campaign -At "$@"; }
undo() { for file in $(ls -r backend/migrations/*.sql); do [ "$(basename "$file" | cut -c1-5)" -ge 24 ] && sed '1,/+goose Down/d' "$file"; done; echo "DELETE FROM goose_db_version WHERE version_id >= 24;"; }
undo | psql || exit 1
psql < docs/performance/campaign-search.sql >/dev/null || exit 1
psql -c "VACUUM ANALYZE" </dev/null
echo "$(psql -c "SELECT count(*) || ' campaigns, ' || (SELECT count(*) FROM messages) || ' messages' FROM campaigns" </dev/null)"

echo "## the migration, interrupted once, while somebody saves and changes campaigns"
psql -c "CREATE TABLE saves (kind text, seconds float)" </dev/null
psql >/dev/null 2>&1 <<'SQL' &
DO $$ DECLARE began timestamptz; target uuid; BEGIN
  FOR i IN 1..100000 LOOP
    EXIT WHEN to_regclass('migrated') IS NOT NULL;
    began := clock_timestamp();
    INSERT INTO campaigns (brief, rule, unsupported, language) VALUES ('KAYIT ' || i, '{"conditions":[]}', '[]', 'tr');
    INSERT INTO saves VALUES ('new', extract(epoch FROM clock_timestamp() - began));
    COMMIT;
    SELECT id INTO target FROM campaigns WHERE id > uuidv7(-random() * 600 * interval '1 day') ORDER BY id LIMIT 1;
    COMMIT;
    began := clock_timestamp();
    UPDATE campaigns SET brief = brief || ' DEĞİŞTİ', version = version + 1 WHERE id = target;
    INSERT INTO saves VALUES ('changed', extract(epoch FROM clock_timestamp() - began));
    COMMIT;
    PERFORM pg_sleep(0.02);
  END LOOP; END $$
SQL
sleep 1
migrate() { docker compose run --rm -T migrate </dev/null >/tmp/find-migrate.log 2>&1; }
unfolded() { psql -c "SELECT count(*) FROM campaigns WHERE brief_folded IS NULL" </dev/null 2>/dev/null; }
migrate & migration=$!
for _ in $(seq 100); do left=$(unfolded); [ -n "$left" ] && [ "$left" -lt 200000 ] && break; sleep 0.2; done
psql -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE query LIKE '%some campaigns have been locked%' AND pid <> pg_backend_pid()" </dev/null >/dev/null
wait $migration && { echo "the migration was not interrupted"; exit 1; }
echo "interrupted, still to do: $(unfolded)"
began=$(date +%s%N)
migrate || { echo "the migration failed"; exit 1; }
echo "run again, the rest and the indexes: $(( ($(date +%s%N) - began) / 1000000 )) ms"
psql -c "CREATE TABLE migrated ()" </dev/null; wait $!
psql -c "SELECT kind || ': ' || count(*) || ' saves, longest ' || round(max(seconds)::numeric * 1000) || ' ms' FROM saves GROUP BY kind ORDER BY kind DESC" \
  -c "SELECT 'wrong or missing: ' || count(*) FROM campaigns WHERE brief_folded IS DISTINCT FROM fold_letters(brief)" \
  -c "SELECT relname || ' ' || pg_size_pretty(pg_relation_size(oid)) || CASE WHEN (SELECT indisvalid FROM pg_index WHERE indexrelid = c.oid) THEN '' ELSE ' INVALID' END FROM pg_class c WHERE relname IN ('campaigns_brief_idx', 'campaigns_creator_idx')" \
  -c "DELETE FROM campaigns WHERE brief LIKE 'KAYIT %'" -c "VACUUM ANALYZE campaigns" </dev/null

sign_in http://127.0.0.1:$API_PORT
# ask prints the middle of five answers.
ask() {
  for _ in 1 2 3 4 5; do curl -s -o /tmp/find-answer -w '%{http_code} %{time_total}\n' "http://127.0.0.1:$API_PORT/campaigns$2"; done | sort -k2 -n | sed -n 3p >/tmp/find-time
  awk -v name="$1" -v total="$(grep -o '"total":[0-9]*,"total_is_minimum":[a-z]*' /tmp/find-answer | sed 's/"total"://; s/,"total_is_minimum":true/+/; s/,.*//')" '{ printf "%-40s %s %7.1f ms   %s\n", name, $1, $2 * 1000, total }' /tmp/find-time
}
next() { grep -o '"next_cursor":"[^"]*' /tmp/find-answer | cut -d'"' -f4; }
searches() {
  ask "nothing chosen" "/search"
  ask "a word in 60% of the briefs" "/search?q=indirim"
  ask "a word in 1%" "/search?q=m%C3%BCcevher"
  ask "a word in the 1,500 of the oldest" "/search?q=kadife"
  ask "a word in 10 briefs" "/search?q=z%C3%BCmr%C3%BCt"
  ask "a word in no brief" "/search?q=bulunmaz"
  ask "two letters" "/search?q=zq"
  ask "somebody with 3% of the campaigns" "/search?created_by=user7"
  ask "somebody without any" "/search?created_by=nobody"
  ask "a week a year ago" "/search?created_from=$(date -d '-372 days' +%F)&created_to=$(date -d '-366 days' +%F)"
  ask "a word in 1%, somebody, finished" "/search?q=m%C3%BCcevher&created_by=user7&status=finished"
  ask "oldest first" "/search?sort=oldest"
  ask "the people" "/creators"
}
ask "the short list, without a search" ""
echo "## with the indexes"; searches
for state in draft requested declined scheduled cancelled sending finished stopping stopped; do ask "$state" "/search?status=$state"; done
ask "requested or sending" "/search?status=requested&status=sending"
ask "sending, and a word in 60%" "/search?status=sending&q=indirim"
echo "## far behind: the cursor of the campaign 290,000 places down"
deep=$(printf 'n:%s' "$(psql -c "SELECT id FROM campaigns ORDER BY id DESC OFFSET 290000 LIMIT 1" </dev/null)" | base64 -w0 | tr '+/' '-_' | tr -d '=')
ask "a word in 60%" "/search?q=indirim&cursor=$deep"
echo "## the word of the oldest again: the statistics decide how Postgres looks for it"
for round in 1 2 3 4 5 6 7 8; do psql -c "ANALYZE campaigns" </dev/null; ask "after new statistics, $round" "/search?q=kadife"; done
echo "## without the two indexes"
psql -c "DROP INDEX campaigns_brief_idx, campaigns_creator_idx" </dev/null; searches
