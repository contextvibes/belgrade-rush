#!/usr/bin/env bash
# Runs the referee and a crowd of simulated vehicles on this machine. Flags go to the referee.
# The bots listen on loopback, which the referee's URL guard refuses without -local-brains, so
# every line below gives it.
#   PROJECT=my-project ./run.sh -local-brains           # 40 bots
#   PROJECT=my-project BOTS=200 ./run.sh -local-brains  # the full room
#   PROJECT=my-project ./run.sh -local-brains -fresh    # new game, ignore the snapshot (flags go to the referee)
#   PROJECT=my-project JOIN_CODE=beograd ./run.sh -local-brains   # registration needs the room's code
#   PROJECT=my-project RUSH_GAME="Belgrade Rush" ./run.sh -local-brains   # the game's name on the guide and the big screen
# The two Maps keys are read from gcloud at start (PROJECT is the project infra/bootstrap.sh
# made, and required) and given to the referee process only: the bots never get them.
set -euo pipefail
cd "$(dirname "$0")"
PROJECT="${PROJECT:-}"
[[ -n "$PROJECT" ]] || { echo "PROJECT is required: the GCP project that holds the keys, e.g. PROJECT=my-project ./run.sh -local-brains" >&2; exit 1; }

key() {
  local name
  name="$(gcloud services api-keys list --project="$PROJECT" \
    --filter="displayName=$1" --format='value(name)' | head -1)"
  [[ -n "$name" ]] || { echo "no key named $1 in $PROJECT; run infra/bootstrap.sh" >&2; exit 1; }
  gcloud services api-keys get-key-string "$name" --format='value(keyString)'
}
# browser key: Maps JavaScript only, locked to this page. server key: Routes only.
[[ -n "${GOOGLE_MAPS_BROWSER_KEY:-}" ]] || GOOGLE_MAPS_BROWSER_KEY="$(key belgrade-rush-browser)"
[[ -n "${GOOGLE_ROUTES_API_KEY:-}" ]] || GOOGLE_ROUTES_API_KEY="$(key belgrade-rush-server)"

mkdir -p bin
go build -o bin/referee ./cmd/referee
go build -o bin/bots ./cmd/bots

trap 'kill 0' EXIT
GOOGLE_MAPS_BROWSER_KEY="$GOOGLE_MAPS_BROWSER_KEY" GOOGLE_ROUTES_API_KEY="$GOOGLE_ROUTES_API_KEY" bin/referee "$@" &
env -u GOOGLE_MAPS_BROWSER_KEY -u GOOGLE_ROUTES_API_KEY bin/bots -n "${BOTS:-40}" &
# With a join code the big screen opens only with it in its address (cmd/referee/site.go).
echo "big screen: http://localhost:8080/${JOIN_CODE:+?code=$JOIN_CODE}"
wait
