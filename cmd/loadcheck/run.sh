#!/usr/bin/env bash
# The load check: a local referee and hosted-taxi service, and
# cmd/loadcheck standing in for the room. Local only: no Maps or Routes key reaches the referee,
# and nothing deployed is called.
#
#   cmd/loadcheck/run.sh <out dir> [cmd/loadcheck flags]
#   ROUTES=cache/routes.json cmd/loadcheck/run.sh /tmp/lc -own 48 -hosted 72 -for 45m
#
# ROUTES: a routes cache of the city to copy in (the Routes API's durations); empty: straight
# lines. CPUS: GOMAXPROCS for the referee and the hosted service, 1 by default, as each runs on
# one vCPU on Cloud Run (infra/deploy-referee.sh, --cpu=1). The referee runs with all three
# switches on: SPEED=1 WINDOW=30 EVENTS=1.
#
# Out: events.jsonl (the referee's stdout), referee.log, hosted.log, loadcheck.log, polls.csv,
# procs.csv. Then: python3 cmd/loadcheck/report.py <out dir>.
set -euo pipefail
cd "$(dirname "$0")/../.."
OUT="${1:?usage: run.sh <out dir> [loadcheck flags]}"; shift
CPUS="${CPUS:-1}"
REF_PORT="${REF_PORT:-18080}"
HOSTED_PORT="${HOSTED_PORT:-18081}"
for p in "$REF_PORT" "$HOSTED_PORT"; do
  if lsof -iTCP:"$p" -sTCP:LISTEN >/dev/null 2>&1; then echo "port $p is in use: an earlier run still up?" >&2; exit 1; fi
done
mkdir -p "$OUT/bin"
go build -o "$OUT/bin/referee" ./cmd/referee
go build -o "$OUT/bin/hosted" ./cmd/hosted
go build -o "$OUT/bin/loadcheck" ./cmd/loadcheck
if [[ -n "${ROUTES:-}" ]]; then cp "$ROUTES" "$OUT/routes.json"; fi

# No key in the environment: the Routes API is never asked, and /config serves no Maps key.
env -u GOOGLE_MAPS_BROWSER_KEY -u GOOGLE_ROUTES_API_KEY GOMAXPROCS="$CPUS" \
  "$OUT/bin/hosted" -addr "127.0.0.1:$HOSTED_PORT" 2> "$OUT/hosted.log" &
HP=$!
env -u GOOGLE_MAPS_BROWSER_KEY -u GOOGLE_ROUTES_API_KEY -u FIRESTORE_PROJECT GOMAXPROCS="$CPUS" \
  "$OUT/bin/referee" -addr "127.0.0.1:$REF_PORT" -local-brains -fresh -events -speed -window 30 \
  -join-code load -hosted-url "http://127.0.0.1:$HOSTED_PORT" \
  -cache "$OUT/routes.json" -cache-ttl 1000000h -snapshot "$OUT/state.json" \
  > "$OUT/events.jsonl" 2> "$OUT/referee.log" &
RP=$!
trap 'kill $RP $HP 2>/dev/null || true; wait 2>/dev/null || true' EXIT
echo "referee pid $RP, hosted pid $HP, out $OUT"
"$OUT/bin/loadcheck" -referee "http://127.0.0.1:$REF_PORT" -code load \
  -pids "referee=$RP,hosted=$HP" -out "$OUT" "$@" 2> "$OUT/loadcheck.log"
echo "done; python3 cmd/loadcheck/report.py $OUT"
