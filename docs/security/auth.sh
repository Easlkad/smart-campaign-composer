#!/usr/bin/env bash
# Tries the sign-in, the roles and the limits against the running api, without
# the web application. About a minute. Usage: docs/security/auth.sh first-port
base=$1
cd "$(dirname "$0")/../.." || exit 1
export COMPOSE_PROJECT_NAME=sccauth ANTHROPIC_API_KEY= API_PORT=$((base+1)) MOCK_PROVIDER_PORT=$((base+2)) POSTGRES_PORT=$((base+3))
work=$(mktemp -d)
trap 'docker compose down -v >/dev/null 2>&1; rm -rf "$work"' EXIT
docker compose up -d --build --wait api >"$work/up.log" 2>&1; echo "up exit $?"
api=http://127.0.0.1:$API_PORT
sql() { docker compose exec -T postgres psql -q -U campaign -d campaign -At -c "$1" </dev/null; }
# status [curl arguments]: the status and the code of an error.
status() { curl -s -o "$work/body" -w '%{http_code}' "$@"; sed -n 's/.*"code":"\([^"]*\)".*/ \1/p' "$work/body" | tr -d '\n'; echo; }
sign_in() { curl -s -o /dev/null -w '%{http_code}' -c "$work/$1" $api/session -d '{"username":"'"$1"'","password":"'"$1"'"}'; }

echo "no session, list:             $(status $api/campaigns)"
echo "marketer and approver:        $(sign_in demo-pazarlama) $(sign_in demo-onay)"
echo "cookie:                       $(curl -s -D - -o /dev/null $api/session -d '{"username":"demo-onay","password":"demo-onay"}' | grep -i '^set-cookie' | sed 's/=[A-Z0-9]*;/=...;/' | tr -d '\r')"
text='"sms":"Selam","email_subject":"Konu","email_body":"Metin"'
draft='"rule":{"conditions":[{"type":"city","cities":["Adana"]}]},"texts":[{"language":"tr",'"$text"'},{"language":"en",'"$text"'}]'
id=$(curl -s -b "$work/demo-pazarlama" $api/campaigns -d '{"brief":"b","unsupported":[],"language":"tr",'"$draft"'}' | sed 's/^{"id":"\([^"]*\)".*/\1/')
approval='{"version":1,"fallbacks_accepted":["de","fr","ar","ru"]}'
echo "approved by the marketer:     $(status -b "$work/demo-pazarlama" $api/campaigns/$id/approve -d "$approval")"
echo "approved from another site:   $(status -b "$work/demo-onay" -H 'Sec-Fetch-Site: cross-site' $api/campaigns/$id/approve -d "$approval")"
echo "messages until now:           $(sql 'SELECT count(*) FROM recipient_parts')"
echo "approved before the request:  $(status -b "$work/demo-onay" $api/campaigns/$id/approve -d "$approval")"
request() { status -b "$work/demo-pazarlama" $api/campaigns/$id/request-approval -d '{"version":'"$1"'}'; }
save() { status -b "$work/demo-pazarlama" -X PUT $api/campaigns/$id -d '{"version":1,'"$1"'}'; }
asked() { curl -s -b "$work/demo-onay" $api/campaigns/$id | grep -o '"version":[0-9]*\|"approval_requested_[a-z]*":[^,]*' | tr "\n" " "; }
echo "approval requested:           $(request 1)  $(asked)"
echo "saved without a change:       $(save "$draft")  $(asked)"
seen=$(asked | grep -o '"approval_requested_at":"[^"]*"')
echo "another text, request unseen: $(save "${draft/Selam/Merhaba}")  $(asked)"
echo "another text, request seen:   $(save "$seen,${draft/Selam/Merhaba}")  $(asked)"
echo "approved after the edit:      $(status -b "$work/demo-onay" $api/campaigns/$id/approve -d "${approval/1/2}")"
echo "requested for the old text:   $(request 1)"
echo "requested again:              $(request 2)"
approval=${approval/1/2}
echo "approved by the approver:     $(status -b "$work/demo-onay" $api/campaigns/$id/approve -d "$approval")"
echo "stopped by the marketer:      $(status -b "$work/demo-pazarlama" -X POST $api/campaigns/$id/stop)"
echo "people:                       $(grep -o '"[a-z]*_by":{[^}]*}' "$work/body" | tr '\n' ' ')"
sql "UPDATE sessions SET last_used_at = now() - interval '30 minutes'"
left() { curl -s -o "$work/body" -b "$work/demo-onay" $api$1; sql "SELECT round(extract(epoch FROM max(last_used_at) + interval '1 hour' - now()) / 60) FROM sessions JOIN users ON users.id = user_id WHERE username = 'demo-onay'"; }
echo "minutes left after the list:  $(left /campaigns), its creator $(grep -o '"created_by":{[^}]*}' "$work/body")"
echo "after opening a campaign:     $(left /campaigns/$id)"
echo "stored token is a hash:       $(sql "SELECT bool_and(length(token_hash) = 32) FROM sessions")"

echo "20 wrong passwords at once:   $(seq 20 | xargs -P 20 -I{} curl -s -o /dev/null -w '%{http_code}\n' $api/session -d '{"username":"demo-onay","password":"x"}' | sort | uniq -c | awk '{printf "%s x %s  ", $1, $2}')"
echo "then the right one:           $(status $api/session -d '{"username":"demo-onay","password":"demo-onay"}')"
echo "the open session still works: $(status -b "$work/demo-onay" $api/campaigns)"
ms() { curl -s -o /dev/null -w '%{time_total}' $api/session -d '{"username":"'"$1"'","password":"x"}'; }
echo "seconds, known and unknown:   $(ms demo-pazarlama) $(ms nobody) $(ms demo-pazarlama) $(ms nobody2)"

began=$(date +%s); exec 3<>/dev/tcp/127.0.0.1/$API_PORT; printf 'POST /session HTTP/1.1\r\nHost: a\r\nContent-Length: 50\r\n\r\n{' >&3
read -r -t 30 answer <&3; exec 3>&-; echo "a body that never arrives:    ${answer%$'\r'} after $(( $(date +%s) - began )) s"
began=$(date +%s); (sleep 3; curl -s -o /dev/null -X DELETE -b "$work/demo-pazarlama" $api/session) &
sql "UPDATE campaigns SET stopped_at = NULL, stop_completed_at = NULL" # Makes the panel go on, there is no worker.
curl -sN -m 50 -b "$work/demo-pazarlama" $api/campaigns/$id/progress | grep -c '^event' | sed 's/^/events of an open panel:       /'
echo "panel closed after:           $(( $(date +%s) - began )) s, signed out after 3 s"
echo "signed out:                   $(status -b "$work/demo-pazarlama" $api/campaigns)"

docker compose run --rm --build -T user add ayse approver Ayşe Yılmaz 2>/dev/null </dev/null >"$work/added"; password=$(sed -n 's/^password of ayse.*: //p' "$work/added" | tr -d '\r')
echo "a new user signs in:          $(status -c "$work/ayse" $api/session -d '{"username":"ayse","password":"'"$password"'"}')"
docker compose run --rm -T user disable ayse >/dev/null 2>&1 </dev/null
echo "and is disabled:              $(status -b "$work/ayse" $api/campaigns)"
DEMO_USERS=false docker compose run --rm -T seed >/dev/null 2>&1 </dev/null
echo "demo switched off:            $(status -b "$work/demo-onay" $api/campaigns), active users $(sql 'SELECT count(*) FROM users WHERE disabled_at IS NULL')"
docker compose logs api >"$work/log" 2>/dev/null; token=$(awk '/campaign_session/ {print $7}' "$work/demo-onay"); echo "to look for in the log:       password of ${#password} and token of ${#token} characters"
echo "found in the log:             $(grep -cE "demo-onay|demo-pazarlama|$password|$token" "$work/log")"; grep -E "demo-onay|demo-pazarlama|$password|$token" "$work/log" | head -3
echo "the log of sign-ins:"; grep -o '"msg":"sign[^}]*' "$work/log" | sed 's/"user_id":"[^"]*"/"user_id":"..."/' | sort | uniq -c
