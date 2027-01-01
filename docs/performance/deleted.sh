#!/usr/bin/env bash
# What it costs to leave deleted customers out, with 500,000 customers, and how
# long a deletion takes. Usage: docs/performance/deleted.sh port
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=sccdeleted POSTGRES_PORT=$1 ANTHROPIC_API_KEY=
trap 'docker compose down -v >/dev/null 2>&1' EXIT
docker compose up -d --build --wait postgres >/tmp/deleted-up.log 2>&1; docker compose run --rm --build migrate >>/tmp/deleted-up.log 2>&1; echo "up exit $?"
psql() { docker compose exec -T postgres psql -U campaign -d campaign -At "$@"; }
psql -q <docs/performance/data.sql

consents="LEFT JOIN channel_consents sms ON sms.customer_id = c.id AND sms.channel = 'sms' AND sms.granted LEFT JOIN channel_consents email ON email.customer_id = c.id AND email.channel = 'email' AND email.granted"
count="SELECT count(*), count(sms.customer_id), count(email.customer_id) FROM customers c $consents WHERE"
example="c.city = 'İstanbul' AND EXISTS (SELECT 1 FROM carts WHERE carts.customer_id = c.id AND EXISTS (SELECT 1 FROM cart_items i WHERE i.cart_id = carts.id AND i.added_at >= now() - interval '30 days')) AND NOT EXISTS (SELECT 1 FROM orders WHERE orders.customer_id = c.id AND orders.ordered_at >= now() - interval '30 days')"
names=("everybody" "one city" "example brief" "cities" "longest values")
queries=(
  "$count @"
  "$count @ AND c.city = 'Adana'"
  "$count @ AND $example"
  "SELECT count(*) FROM (SELECT DISTINCT city FROM customers c WHERE @) cities"
  "SELECT (array_agg(first_name ORDER BY char_length(first_name) DESC))[1], (array_agg(last_name ORDER BY char_length(last_name) DESC))[1] FROM customers c WHERE @"
)
# Both forms take turns, and the first of seven rounds only warms up.
compare() {
  for i in "${!queries[@]}"; do
    {
      echo '\timing on'
      for _ in 1 2 3 4 5 6 7; do
        echo "${queries[$i]//@/true};"
        echo "${queries[$i]//@/c.deleted_at IS NULL};"
      done
    } | psql | awk -v name="${names[$i]}" '
      /^Time/ { n++; if (n > 2) print (n % 2 ? "without" : "with"), $2 }' | sort -k1,1 -k2,2n |
      awk -v name="${names[$i]}" '{ time[$1, ++n[$1]] = $2 } END {
        printf "%-15s median without the check %6.0f ms, with it %6.0f ms\n", name, (time["without", 3] + time["without", 4]) / 2, (time["with", 3] + time["with", 4]) / 2 }'
  done
}
echo "## nobody is deleted"; compare

echo "## deletions, one transaction each"
# The same statements as in backend/internal/postgres/customers.go.
psql -q <<'SQL'
CREATE PROCEDURE delete_customers(people uuid[]) LANGUAGE plpgsql AS $$
DECLARE person uuid; began timestamptz; took float8[]; changed int; total int := 0;
BEGIN
  FOREACH person IN ARRAY people LOOP
    began := clock_timestamp();
    UPDATE customers SET first_name = '', last_name = '', city = '', language = NULL,
      email = 'deleted:' || id, phone = 'deleted:' || id, deleted_at = now() WHERE id = person AND deleted_at IS NULL;
    GET DIAGNOSTICS changed = ROW_COUNT;
    IF changed > 0 THEN UPDATE channel_consents SET granted = false, updated_at = now() WHERE customer_id = person AND granted; END IF;
    COMMIT;
    total := total + changed; took := took || extract(epoch FROM clock_timestamp() - began)::float8 * 1000;
  END LOOP;
  RAISE NOTICE '% of % deleted, median % ms, slowest of 100 % ms', total, cardinality(people),
    round((SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY t) FROM unnest(took) t)::numeric, 2),
    round((SELECT percentile_cont(0.99) WITHIN GROUP (ORDER BY t) FROM unnest(took) t)::numeric, 2);
END $$;
CREATE TABLE chosen AS SELECT array_agg(id) AS people FROM (SELECT id FROM customers ORDER BY md5(id::text) LIMIT 2000) c;
SQL
run="DO \$\$ DECLARE chosen_people uuid[] := (SELECT people FROM chosen); BEGIN CALL delete_customers(chosen_people); END \$\$"
psql -q -c "$run" 2>&1 | sed 's/^NOTICE:  /first time: /'
psql -q -c "$run" 2>&1 | sed 's/^NOTICE:  /repeated:   /'

psql -q -c "UPDATE customers SET first_name = '', last_name = '', city = '', email = 'deleted:' || id, phone = 'deleted:' || id, deleted_at = now() WHERE deleted_at IS NULL AND right(phone, 1) = '7'" -c "VACUUM ANALYZE customers"
echo "## deleted: $(psql -c "SELECT count(*) FROM customers WHERE deleted_at IS NOT NULL") of 500000"; compare
