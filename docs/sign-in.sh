# For the trials: source this from the root of the repository, and call sign_in
# when the api answers. Every curl after that is sent by the demo approver.
session=/tmp/${COMPOSE_PROJECT_NAME:?}.session

sign_in() { # address of the api
  command curl -sf -o /dev/null -c "$session" "$1/session" -d '{"username":"demo-onay","password":"demo-onay"}' ||
    echo "cannot sign in, which is only right for a version without users" >&2
}

curl() { command curl -b "$session" "$@"; }
