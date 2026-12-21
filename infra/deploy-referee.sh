#!/usr/bin/env bash
# Builds the referee image, pushes it to the project's Artifact Registry, deploys it to
# Cloud Run as exactly one always-on instance, and adds its public URL to the browser
# key's referrers. Run infra/bootstrap.sh first: it makes the service account, the
# repository and the two secrets this script uses. PROJECT, your GCP project id, is required
# on every line below; it is left out of them for length.
#   GAME="Belgrade Rush" JOIN_CODE=belgrade infra/deploy-referee.sh            # build, push, deploy, referrer
#   GAME="Belgrade Rush" JOIN_CODE=belgrade infra/deploy-referee.sh --dry-run  # print every step, change nothing
#   FRESH=1 GAME="Belgrade Rush" JOIN_CODE=belgrade infra/deploy-referee.sh    # once: a new game, games/current overwritten
#   CREDIT_URL=<the claim link> GAME="Belgrade Rush" JOIN_CODE=belgrade infra/deploy-referee.sh  # step 1 shows the claim link
#   CREDIT_LASTS="8 hours" GAME="Belgrade Rush" JOIN_CODE=belgrade infra/deploy-referee.sh  # the guide says how long the credit lasts
#   READ_EVERY=5m GAME="Belgrade Rush" JOIN_CODE=belgrade infra/deploy-referee.sh  # read each Cloud Run taxi's service every 5 minutes
#   PRIVATE_FACTOR=1.25 PROOF_GRACE=2 GAME="Belgrade Rush" JOIN_CODE=belgrade infra/deploy-referee.sh  # a proven-private taxi's factor, failed checks forgiven
#   SPEED=1 GAME="Belgrade Rush" JOIN_CODE=belgrade infra/deploy-referee.sh  # a fast answer earns more on each fare
#   WINDOW=<minutes> GAME="Belgrade Rush" JOIN_CODE=belgrade infra/deploy-referee.sh  # the boards rank the points of the last minutes
#   PROJECT=my-project DOMAIN=<name>.cloud.run GAME="Belgrade Rush" JOIN_CODE=<code> infra/deploy-referee.sh  # your own project and custom URL
#   HOSTED=1 IMAGE=<the stock car image> GUIDE_START=10:00 GAME="Belgrade Rush" JOIN_CODE=belgrade infra/deploy-referee.sh  # hosted taxis drive; the guide gets its values
#   EVENTS=1 GAME="Belgrade Rush" JOIN_CODE=belgrade infra/deploy-referee.sh  # a JSON log line for each answer, delivery and charge
#   HOST_KEY=<a key> GAME="Belgrade Rush" JOIN_CODE=belgrade infra/deploy-referee.sh  # the host moves lunch and picks questions
#   DAY=2027-03-06 ZONE=Europe/Belgrade STARTS="11:00 14:00" LUNCH=12:45 GAME="Belgrade Rush" JOIN_CODE=belgrade infra/deploy-referee.sh  # the session's day
# PROJECT is the GCP project, and required: no script has a default, so none aims at a project
# that is not yours.
# DOMAIN is optional: a Cloud Run custom URL, <name>.cloud.run (Preview,
# https://docs.cloud.google.com/run/docs/custom-urls). The deploy claims it for the service
# once, through a domain mapping, and keeps it on every redeploy; it goes into the browser
# key's referrers beside localhost and the run.app URL. A claim is never deleted here: the
# docs say a deleted mapping makes the name "immediately available for other users to claim".
# GAME is the game's name on the guide and the big screen, and the one place it is set:
# No page spells a name out.
# CITY is the city the game is played in, the landmark set and so the map the big screen
# opens on: belgrade, the default and the only set (cmd/referee/cities.go), RUSH_CITY on the
# service. It is set apart from GAME. A new city needs FRESH=1 once: a car saved at another
# city's landmark is not restored.
# A redeploy keeps the game: the referee saves to Firestore games/current every 5 s and
# on SIGTERM, and the new instance restores it (logged "snapshot: restored").
# FRESH=1 puts -fresh into this revision's args, so any restart of that revision starts
# a new game again: follow it with a deploy without FRESH.
# CREDIT_URL is optional: where attendees claim their cloud credit, RUSH_CREDIT_URL on the
# service. Step 1 of the guide shows it as a claim link; without it, the page says the
# link is on the big screen. Give it at deploy time, like JOIN_CODE: it goes in no file.
# Every deploy sets the whole env list, so a deploy without it drops the link.
# CREDIT_LASTS is optional: how long the credit lasts from its claim, as the guide says it,
# such as "8 hours", RUSH_CREDIT_LASTS on the service. Without it the guide says only that the
# claim page gives the end.
# HOSTED=1 is optional: it deploys the hosted-taxi service (cmd/hosted) from the same image
# as a second, private Cloud Run service, grants its invoker role to the referee's service
# account only, and passes its URL to the referee as RUSH_HOSTED_URL. Without it nothing is
# deployed beside the referee and taxis with no URL stand still. It runs as the service
# account `hosted`, which holds no role: make it first with HOSTED=1 infra/bootstrap.sh.
# IMAGE is optional: the stock car image the guide tells attendees to deploy, RUSH_IMAGE.
# GUIDE_START is optional: one start for the guide's clock times, RUSH_GUIDE_START, 10:00 or
# an ISO time. Given, it wins over STARTS on the guide: the agenda counts from it alone.
# RUSH_REFEREE_SA, the referee's service account, is passed on every deploy:
# steps 3 and 5 of the guide show it to attendees, who grant it roles on their own taxi.
# RUSH_REGION, the region step 2 of the guide tells attendees to use, is REGION, where the
# referee runs. It is passed on every deploy.
# Like CREDIT_URL, HOSTED, IMAGE and GUIDE_START are each dropped by a deploy that does not give it.
# SPEED=1 is optional: the speed factor on each fare (cmd/referee/speed.go), RUSH_SPEED on the
# service. SPEED_BASE and SPEED_SLOPE change its numbers, 1.1 and 1.0, and need SPEED=1. A
# deploy without SPEED=1 switches it off.
# WINDOW is optional: the minutes the boards rank by (cmd/referee/rolling.go), RUSH_WINDOW on
# the service, 1 to 120. Without it, or at 0, they rank the total score. A deploy without it
# switches it off, and the next one with it starts every taxi's window at 0.
# HOST_KEY is optional: the host's key for the lunch clock (cmd/referee/clock.go) and the
# questions, RUSH_HOST_KEY on the service, 8 to 64 letters, digits, - or _. Give it at deploy
# time, like JOIN_CODE: it goes in no file. Without it the clock counts to LUNCH (12:30 unless
# set) and nobody can move it.
# DAY, ZONE, STARTS and LUNCH are optional: the session's day (2027-03-06; without it, the day
# the referee starts), its time zone (UTC by default), the guided starts on that day, one or
# more clock times such as "11:00 14:00" (the guide's agenda gets a column a start; none
# without it), and lunch, which every screen counts down to: a clock time on that day (12:30
# by default) or a whole time such as 2027-03-06T12:45:00+01:00. RUSH_DAY, RUSH_ZONE,
# RUSH_STARTS and RUSH_LUNCH on the service; a deploy without one goes back to its default.
# Each is checked here, before the build: a day that is not on the calendar or a clock time
# past 23:59 stops the script, where the referee would refuse it only after the push.
# EVENTS=1 is optional: the event log (cmd/referee/events.go, docs/hosting.md § The event log), RUSH_EVENTS on the
# service. A deploy without EVENTS=1 switches it off.
set -euo pipefail
cd "$(dirname "$0")/.."

PROJECT="${PROJECT:-}"
[[ -n "$PROJECT" ]] || { echo "PROJECT is required: your GCP project id, e.g. PROJECT=my-project infra/deploy-referee.sh" >&2; exit 1; }
REGION="${REGION:-europe-west4}"
REPO="${REPO:-belgrade-rush}"                        # Artifact Registry, made by bootstrap.sh
SERVICE="${SERVICE:-referee}"
REFEREE_SA="referee@$PROJECT.iam.gserviceaccount.com" # made by bootstrap.sh
BROWSER_KEY="belgrade-rush-browser"                   # secret names = key names (bootstrap.sh)
SERVER_KEY="belgrade-rush-server"
LOCAL_REFERRER="http://localhost:8080/*"              # bootstrap.sh's default, kept for run.sh
JOIN_CODE="${JOIN_CODE:-}"                            # the room's code; on the slide, not a secret
CITIES="belgrade"                                    # the cities the referee knows (cmd/referee/cities.go); a test holds the two level
CITY="${CITY:-belgrade}"                              # the city the game is played in; RUSH_CITY on the service
GAME="${GAME:-}"                                      # the game's name, e.g. "Belgrade Rush"; RUSH_GAME on the service
FRESH="${FRESH:-0}"                                   # 1: ignore and overwrite games/current, once
CREDIT_URL="${CREDIT_URL:-}"                          # optional: the credit claim link; RUSH_CREDIT_URL on the service
CREDIT_LASTS="${CREDIT_LASTS:-}"                      # optional: how long the credit lasts, e.g. "8 hours"; RUSH_CREDIT_LASTS on the service
READ_EVERY="${READ_EVERY:-}"                          # optional: how often a taxi's service is read; RUSH_READ_EVERY, 3m when unset
PRIVATE_FACTOR="${PRIVATE_FACTOR:-}"                  # optional: a proven-private taxi's factor on each fare; RUSH_PRIVATE_FACTOR, 1.5 when unset
PROOF_GRACE="${PROOF_GRACE:-}"                        # optional: failed proof checks forgiven in a row; RUSH_PROOF_GRACE, 1 when unset
SPEED="${SPEED:-0}"                                   # 1: a fast answer earns more on each fare; RUSH_SPEED on the service
SPEED_BASE="${SPEED_BASE:-}"                          # optional, with SPEED=1: RUSH_SPEED_BASE, 1.1 when unset
SPEED_SLOPE="${SPEED_SLOPE:-}"                        # optional, with SPEED=1: RUSH_SPEED_SLOPE, 1.0 when unset
WINDOW="${WINDOW:-0}"                                 # optional: the boards rank the points of the last WINDOW minutes; RUSH_WINDOW, off when unset
DOMAIN="${DOMAIN:-}"                                  # optional: the custom URL's host, e.g. my-rush.cloud.run
HOSTED="${HOSTED:-0}"                                 # 1: deploy the hosted-taxi service too; RUSH_HOSTED_URL on the referee
HOSTED_SERVICE="hosted"
HOSTED_SA="hosted@$PROJECT.iam.gserviceaccount.com"   # made by HOSTED=1 bootstrap.sh; holds no role
STOCK_IMAGE="${IMAGE:-}"                              # optional: IMAGE, the stock car; RUSH_IMAGE on the service
GUIDE_START="${GUIDE_START:-}"                        # optional: one start for the guide's times, e.g. 10:00; RUSH_GUIDE_START on the service
HOST_KEY="${HOST_KEY:-}"                              # optional: the host's key for the lunch clock and the questions; RUSH_HOST_KEY on the service
EVENTS="${EVENTS:-0}"                                 # 1: a JSON log line for each answer, delivery and charge; RUSH_EVENTS on the service
DAY="${DAY:-}"                                        # optional: the session's day, e.g. 2027-03-06; RUSH_DAY on the service
ZONE="${ZONE:-}"                                      # optional: its time zone, e.g. Europe/Belgrade; RUSH_ZONE, UTC when unset
STARTS="${STARTS:-}"                                  # optional: the guided starts, e.g. "11:00 14:00"; RUSH_STARTS on the service
LUNCH="${LUNCH:-}"                                    # optional: lunch, e.g. 12:45; RUSH_LUNCH, 12:30 when unset

DRY=0; [[ "${1:-}" == "--dry-run" ]] && DRY=1
# The host key goes to the service but never to the terminal: the echo shows <HOST_KEY>.
run() { local line="$*"; [[ -z "$HOST_KEY" ]] || line="${line//"$HOST_KEY"/<HOST_KEY>}"
  echo "+ $line"; [[ $DRY == 1 ]] || "$@"; }

# START was renamed GUIDE_START, so that it is not read as one of STARTS; refused, not ignored.
[[ -z "${START:-}" ]] || { echo "START is now GUIDE_START (one start for the guide's times); STARTS gives the guided starts" >&2; exit 1; }
[[ -n "$JOIN_CODE" ]] || { echo "JOIN_CODE is required: registration on a public URL needs the room's code" >&2; exit 1; }
# Required, so a session never goes out under the referee's fallback name. No comma: the
# name travels in --set-env-vars, a comma-separated list.
[[ -n "$GAME" ]] || { echo 'GAME is required: the game'"'"'s name on the guide and the big screen, e.g. GAME="Belgrade Rush"' >&2; exit 1; }
[[ "$GAME" != *,* ]] || { echo "GAME cannot hold a comma: $GAME" >&2; exit 1; }
[[ " $CITIES " == *" $CITY "* ]] || { echo "CITY is one of: $CITIES; not $CITY" >&2; exit 1; }
[[ "$FRESH" == 0 || "$FRESH" == 1 ]] || { echo "FRESH is 0 or 1, not $FRESH" >&2; exit 1; }
# Optional, and no comma either: it travels in the same --set-env-vars list as GAME.
[[ "$CREDIT_URL" != *,* ]] || { echo "CREDIT_URL cannot hold a comma: $CREDIT_URL" >&2; exit 1; }
ENV_VARS="FIRESTORE_PROJECT=$PROJECT,RUSH_GAME=$GAME,RUSH_CITY=$CITY"  # gcloud --set-env-vars: replaces the whole list
[[ -z "$CREDIT_URL" ]] || ENV_VARS="$ENV_VARS,RUSH_CREDIT_URL=$CREDIT_URL"
# A number and a unit, as the guide says it: "8 hours", "1 day".
[[ -z "$CREDIT_LASTS" || "$CREDIT_LASTS" =~ ^[1-9][0-9]{0,2}\ (minute|hour|day|week)s?$ ]] || { echo "CREDIT_LASTS is a number and a unit such as \"8 hours\", not $CREDIT_LASTS" >&2; exit 1; }
[[ -z "$CREDIT_LASTS" ]] || ENV_VARS="$ENV_VARS,RUSH_CREDIT_LASTS=$CREDIT_LASTS"
# Optional: a Go duration such as 3m or 90s; 0 turns the reads off. The referee refuses
# to start on one it cannot read, so it is checked here first.
[[ -z "$READ_EVERY" || "$READ_EVERY" =~ ^(0|([0-9]+(\.[0-9]+)?(ms|s|m|h))+)$ ]] || { echo "READ_EVERY is a duration such as 3m, not $READ_EVERY" >&2; exit 1; }
[[ -z "$READ_EVERY" ]] || ENV_VARS="$ENV_VARS,RUSH_READ_EVERY=$READ_EVERY"
[[ -z "$PRIVATE_FACTOR" || "$PRIVATE_FACTOR" =~ ^[0-9]+(\.[0-9]+)?$ ]] || { echo "PRIVATE_FACTOR is a number such as 1.5, not $PRIVATE_FACTOR" >&2; exit 1; }
[[ -z "$PRIVATE_FACTOR" ]] || ENV_VARS="$ENV_VARS,RUSH_PRIVATE_FACTOR=$PRIVATE_FACTOR"
[[ -z "$PROOF_GRACE" || "$PROOF_GRACE" =~ ^[0-9]+$ ]] || { echo "PROOF_GRACE is a whole number such as 1, not $PROOF_GRACE" >&2; exit 1; }
[[ -z "$PROOF_GRACE" ]] || ENV_VARS="$ENV_VARS,RUSH_PROOF_GRACE=$PROOF_GRACE"
[[ "$SPEED" == 0 || "$SPEED" == 1 ]] || { echo "SPEED is 0 or 1, not $SPEED" >&2; exit 1; }
[[ -z "$SPEED_BASE" || "$SPEED_BASE" =~ ^[0-9]+(\.[0-9]+)?$ ]] || { echo "SPEED_BASE is a number such as 1.1, not $SPEED_BASE" >&2; exit 1; }
[[ -z "$SPEED_SLOPE" || "$SPEED_SLOPE" =~ ^[0-9]+(\.[0-9]+)?$ ]] || { echo "SPEED_SLOPE is a number such as 1.0, not $SPEED_SLOPE" >&2; exit 1; }
[[ "$SPEED" == 1 || -z "$SPEED_BASE$SPEED_SLOPE" ]] || { echo "SPEED_BASE and SPEED_SLOPE need SPEED=1" >&2; exit 1; }
[[ "$SPEED" == 0 ]] || ENV_VARS="$ENV_VARS,RUSH_SPEED=1"
[[ -z "$SPEED_BASE" ]] || ENV_VARS="$ENV_VARS,RUSH_SPEED_BASE=$SPEED_BASE"
[[ -z "$SPEED_SLOPE" ]] || ENV_VARS="$ENV_VARS,RUSH_SPEED_SLOPE=$SPEED_SLOPE"
[[ "$WINDOW" =~ ^(0|[1-9][0-9]{0,2})$ && "$WINDOW" -le 120 ]] || { echo "WINDOW is a whole number of minutes, 0 (off) to 120, not $WINDOW" >&2; exit 1; }
[[ "$WINDOW" == 0 ]] || ENV_VARS="$ENV_VARS,RUSH_WINDOW=$WINDOW"
# The docs' Limitations: the subdomain is "between 6 and 63 characters", letters, digits and
# hyphens, and "cannot start or end with a hyphen". Lower case here, as DNS compares it.
[[ -z "$DOMAIN" || "$DOMAIN" =~ ^[a-z0-9][a-z0-9-]{4,61}[a-z0-9]\.cloud\.run$ ]] || { echo "DOMAIN is <6 to 63 letters, digits or hyphens>.cloud.run, not $DOMAIN" >&2; exit 1; }
[[ "$HOSTED" == 0 || "$HOSTED" == 1 ]] || { echo "HOSTED is 0 or 1, not $HOSTED" >&2; exit 1; }
# Both travel in --set-env-vars too, so neither may hold a comma or a space.
[[ -z "$STOCK_IMAGE" || "$STOCK_IMAGE" =~ ^[A-Za-z0-9][A-Za-z0-9._:/@-]*$ ]] || { echo "IMAGE is a container image such as europe-west4-docker.pkg.dev/p/r/car:v1, not $STOCK_IMAGE" >&2; exit 1; }
[[ -z "$GUIDE_START" || "$GUIDE_START" =~ ^(([01]?[0-9]|2[0-3]):[0-5][0-9]|[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:.]+(Z|[+-][0-9]{2}:[0-9]{2})?)$ ]] || { echo "GUIDE_START is 10:00 or an ISO time such as 2027-03-06T10:00:00+01:00, not $GUIDE_START" >&2; exit 1; }
[[ -z "$STOCK_IMAGE" ]] || ENV_VARS="$ENV_VARS,RUSH_IMAGE=$STOCK_IMAGE"
[[ -z "$GUIDE_START" ]] || ENV_VARS="$ENV_VARS,RUSH_GUIDE_START=$GUIDE_START"
[[ -z "$HOST_KEY" || "$HOST_KEY" =~ ^[A-Za-z0-9_-]{8,64}$ ]] || { echo "HOST_KEY is 8 to 64 letters, digits, - or _" >&2; exit 1; }
[[ -z "$HOST_KEY" ]] || ENV_VARS="$ENV_VARS,RUSH_HOST_KEY=$HOST_KEY"
[[ "$EVENTS" == 0 || "$EVENTS" == 1 ]] || { echo "EVENTS is 0 or 1, not $EVENTS" >&2; exit 1; }
[[ "$EVENTS" == 0 ]] || ENV_VARS="$ENV_VARS,RUSH_EVENTS=1"
ENV_VARS="$ENV_VARS,RUSH_REFEREE_SA=$REFEREE_SA,RUSH_REGION=$REGION"   # the guide shows both, on every deploy
# The session's day, zone, starts and lunch; the referee refuses one it cannot read, so each
# is checked here first, values as well as shapes. No comma: STARTS takes spaces between its times.
# on_calendar YYYY-MM-DD: true for a day that exists (bash 3.2: no date parsing to lean on).
on_calendar() {
  [[ "$1" =~ ^([0-9]{4})-([0-9]{2})-([0-9]{2})$ ]] || return 1
  local y=$((10#${BASH_REMATCH[1]})) m=$((10#${BASH_REMATCH[2]})) d=$((10#${BASH_REMATCH[3]})) last=31
  case $m in 4|6|9|11) last=30 ;; 2) last=28; (( (y % 4 == 0 && y % 100 != 0) || y % 400 == 0 )) && last=29 ;; esac
  (( m >= 1 && m <= 12 && d >= 1 && d <= last ))
}
HHMM='([01][0-9]|2[0-3]):[0-5][0-9]'                   # 00:00 to 23:59
[[ -z "$DAY" ]] || on_calendar "$DAY" || { echo "DAY is a date on the calendar such as 2027-03-06, not $DAY" >&2; exit 1; }
[[ -z "$ZONE" || "$ZONE" =~ ^[A-Za-z][A-Za-z0-9_+/-]*$ ]] || { echo "ZONE is a time zone such as Europe/Belgrade, not $ZONE" >&2; exit 1; }
[[ -z "$STARTS" || "$STARTS" =~ ^$HHMM( $HHMM)*$ ]] || { echo "STARTS is one or more clock times, 00:00 to 23:59, such as \"11:00 14:00\", not $STARTS" >&2; exit 1; }
lunch_ok() {
  [[ "$1" =~ ^([01]?[0-9]|2[0-3]):[0-5][0-9]$ ]] && return 0
  [[ "$1" =~ ^([0-9]{4}-[0-9]{2}-[0-9]{2})T$HHMM:[0-5][0-9](Z|[+-]$HHMM)$ ]] && on_calendar "${BASH_REMATCH[1]}"
}
[[ -z "$LUNCH" ]] || lunch_ok "$LUNCH" || { echo "LUNCH is a clock time such as 12:45 or a time such as 2027-03-06T12:45:00+01:00, not $LUNCH" >&2; exit 1; }
[[ -z "$DAY" ]] || ENV_VARS="$ENV_VARS,RUSH_DAY=$DAY"
[[ -z "$ZONE" ]] || ENV_VARS="$ENV_VARS,RUSH_ZONE=$ZONE"
[[ -z "$STARTS" ]] || ENV_VARS="$ENV_VARS,RUSH_STARTS=$STARTS"
[[ -z "$LUNCH" ]] || ENV_VARS="$ENV_VARS,RUSH_LUNCH=$LUNCH"
ARGS="-join-code=$JOIN_CODE"                          # gcloud --args: a comma-separated list
if [[ "$FRESH" == 1 ]]; then
  ARGS="$ARGS,-fresh"
  echo "FRESH=1: this revision starts a new game and overwrites games/current; deploy again without FRESH after it"
fi

# The image is named after the commit, so the service says which code it runs.
TAG="$(git rev-parse --short=12 HEAD)"
if [[ -n "$(git status --porcelain)" ]]; then
  if [[ $DRY == 1 ]]; then echo "note: the tree has changes; a real run refuses until it is clean"
  else echo "the tree has uncommitted changes; commit them so the tag $TAG names the code" >&2; exit 1; fi
fi
IMAGE="$REGION-docker.pkg.dev/$PROJECT/$REPO/referee:$TAG"

echo "account: $(gcloud config get-value account 2>/dev/null)"
echo "project: $PROJECT"
echo "image:   $IMAGE"
echo "domain:  ${DOMAIN:-none: the run.app URL only}"
echo "game:    $GAME"
echo "city:    $CITY"
echo "credit:  ${CREDIT_URL:-none: step 1 says the claim link is on the big screen}"
echo "lasts:   ${CREDIT_LASTS:-not said: the guide sends attendees to the claim page}"
echo "reads:   every ${READ_EVERY:-3m (the default)}"
[[ "$HOSTED" == 0 ]] || echo "hosted:  the service $HOSTED_SERVICE, private, called by $REFEREE_SA only"
[[ -z "$STOCK_IMAGE" ]] || echo "car:     $STOCK_IMAGE"
[[ -z "$GUIDE_START" ]] || echo "guide:   counts from $GUIDE_START${STARTS:+ (over STARTS)}"
if [[ "$EVENTS" == 1 ]]; then echo "events:  on: a JSON log line for each answer, delivery and charge"
else echo "events:  off (EVENTS=1 switches it on)"; fi
echo "proof:   ×${PRIVATE_FACTOR:-1.5 (the default)} on each fare, ${PROOF_GRACE:-1 (the default)} failed check(s) forgiven"
if [[ "$SPEED" == 1 ]]; then echo "speed:   on: each fare × (${SPEED_BASE:-1.1} - ${SPEED_SLOPE:-1.0} × answer time in seconds)"
else echo "speed:   off (SPEED=1 switches it on)"; fi
if [[ "$WINDOW" != 0 ]]; then echo "window:  on: the boards rank the points of the last $WINDOW minutes"
else echo "window:  off: the boards rank the total score (WINDOW=<minutes> switches it on)"; fi
[[ -z "$STARTS" ]] || echo "starts:  $STARTS on ${DAY:-the day the referee starts}, ${ZONE:-UTC}"
LUNCH_SAID="${LUNCH:-12:30 (the default)}"
[[ "$LUNCH_SAID" == *T* ]] || LUNCH_SAID="$LUNCH_SAID on ${DAY:-the day the referee starts}, ${ZONE:-UTC}"
if [[ -n "$HOST_KEY" ]]; then echo "clock:   to lunch at $LUNCH_SAID; the host moves it from /watch#host=<HOST_KEY>"
else echo "clock:   to lunch at $LUNCH_SAID; no host key, so nobody can move it (HOST_KEY=<a key> gives one)"; fi

# 1. Build for Cloud Run's platform and push. Docker reaches Artifact Registry through
#    gcloud's credential helper; configure-docker adds it to ~/.docker/config.json once.
run gcloud auth configure-docker "$REGION-docker.pkg.dev" --quiet
run docker build --platform linux/amd64 -t "$IMAGE" .
run docker push "$IMAGE"

# 1a. The hosted-taxi service, before the referee, which needs its URL at start. The same
#     image with another command. Private: the invoker check stays on and only the referee's
#     service account may call; the referee sends its ID token to any .run.app URL
#     (cmd/referee/idtoken.go). Sized for a room of 30: a taxi is asked at most once a
#     second, so at most 30 small requests a second; one instance is kept warm, so a cold
#     start does not cost a turn, and a second is the ceiling.
if [[ "$HOSTED" == 1 ]]; then
  run gcloud run deploy "$HOSTED_SERVICE" --project="$PROJECT" --region="$REGION" \
    --image="$IMAGE" --command=/hosted --service-account="$HOSTED_SA" \
    --min-instances=1 --max-instances=2 --concurrency=80 --cpu=1 --memory=512Mi \
    --no-allow-unauthenticated --quiet
  run gcloud run services add-iam-policy-binding "$HOSTED_SERVICE" --project="$PROJECT" --region="$REGION" \
    --member="serviceAccount:$REFEREE_SA" --role=roles/run.invoker --quiet
  if [[ $DRY == 1 ]]; then
    HOSTED_URL="https://$HOSTED_SERVICE-<project-number>.$REGION.run.app"
    echo "+ gcloud run services describe $HOSTED_SERVICE --project=$PROJECT --region=$REGION --format=value(status.url)"
  else
    HOSTED_URL="$(gcloud run services describe "$HOSTED_SERVICE" --project="$PROJECT" --region="$REGION" --format='value(status.url)')"
    [[ "$HOSTED_URL" == https://*.run.app ]] || { echo "no run.app URL for $HOSTED_SERVICE: '$HOSTED_URL'" >&2; exit 1; }
  fi
  ENV_VARS="$ENV_VARS,RUSH_HOSTED_URL=$HOSTED_URL"
fi

# 2. Deploy. The service gets both keys: the browser key for /config, and the server key,
#    with which the referee asks the Routes API for the streets at start (no route is built
#    into the image). --set-secrets replaces the whole list.
SECRETS="GOOGLE_MAPS_BROWSER_KEY=$BROWSER_KEY:latest,GOOGLE_ROUTES_API_KEY=$SERVER_KEY:latest"
echo "routes:  the service gets the Routes key and asks Google for $CITY's streets at start"
#    One instance by manual scaling, CPU always allocated, which is
#    instance-based billing: the game lives in memory and ticks between
#    requests. Keys come from Secret Manager as env and are never on the command line.
#    Public: the big screen and /register are for anyone with the URL and the join code.
run gcloud run deploy "$SERVICE" --project="$PROJECT" --region="$REGION" \
  --image="$IMAGE" --service-account="$REFEREE_SA" \
  --scaling=1 --no-cpu-throttling --cpu=1 --memory=1Gi \
  --set-secrets="$SECRETS" \
  --set-env-vars="$ENV_VARS" \
  --args="$ARGS" \
  --allow-unauthenticated --quiet

# 2a. The custom URL, claimed once. A domain mapping in this project that already routes
#     to the service is kept as it is; one routing elsewhere stops the script, since moving
#     a name means deleting its mapping, which frees it for anyone. Otherwise it is created,
#     which claims the name, or fails when another project holds it ("If the requested
#     subdomain is already in use by another user or service across Google Cloud, you
#     receive an error", the docs). Beta: the docs give no GA command for it.
if [[ -n "$DOMAIN" ]]; then
  describe=(gcloud beta run domain-mappings describe --domain="$DOMAIN" --region="$REGION"
    --project="$PROJECT" --format='value(spec.routeName)')
  if [[ $DRY == 1 ]]; then
    echo "+ ${describe[*]}   # already held here? then nothing to claim"
    echo "+ gcloud beta run domain-mappings create --service=$SERVICE --domain=$DOMAIN --region=$REGION --project=$PROJECT   # only when not held: claims the name"
  elif route="$("${describe[@]}" 2>/dev/null)"; then
    if [[ "$route" == "$SERVICE" ]]; then echo "domain $DOMAIN already routes to $SERVICE"
    else echo "domain $DOMAIN is held in $PROJECT but routes to ${route:-nothing}, not $SERVICE; left as it is" >&2; exit 1; fi
  else
    run gcloud beta run domain-mappings create --service="$SERVICE" --domain="$DOMAIN" \
      --region="$REGION" --project="$PROJECT"
  fi
fi

# 3. The public URLs into the browser key's referrers, through bootstrap.sh: the key is
#    script-owned (AGENTS.md), and the script sets the whole list, so localhost, the
#    run.app URL and the custom URL are all named on every deploy.
if [[ $DRY == 1 ]]; then
  URL="${URL:-https://$SERVICE-<project-number>.$REGION.run.app}"
  echo "+ gcloud run services describe $SERVICE --project=$PROJECT --region=$REGION --format=value(status.url)"
else
  URL="$(gcloud run services describe "$SERVICE" --project="$PROJECT" --region="$REGION" --format='value(status.url)')"
fi
echo "url:     $URL"
REFERRERS="$LOCAL_REFERRER,$URL/*"
[[ -z "$DOMAIN" ]] || REFERRERS="$REFERRERS,https://$DOMAIN/*"
BOOT=(PROJECT="$PROJECT" REGION="$REGION" REPO="$REPO" REFERRERS="$REFERRERS")
[[ "$HOSTED" == 0 ]] || BOOT+=(HOSTED=1)
run env "${BOOT[@]}" infra/bootstrap.sh

# 4. Checks on the live service.
echo "+ curl -fsS $URL/state   # answers"
echo "+ curl -fsS $URL/config  # only mapsKey: the server key is never served"
echo "+ curl -fsS $URL/workshop/config.js  # carries the game's name, and creditUrl only when CREDIT_URL is set"
if [[ $DRY == 0 ]]; then
  curl -fsS "$URL/state" >/dev/null && echo "/state answers"
  keys="$(curl -fsS "$URL/config" | tr -d ' \n')"
  if [[ "$keys" =~ ^\{\"mapsKey\":\"[^\"]*\"\}$ ]]; then echo "/config holds the browser key only"
  else echo "/config holds more than mapsKey" >&2; exit 1; fi
  # The referee writes config.js with Go's encoding/json, which writes & < > as &
  # < >; undo those three so a link with a query string compares as given.
  site="$(curl -fsS "$URL/workshop/config.js" | sed -e 's/\\u0026/\&/g' -e 's/\\u003c/</g' -e 's/\\u003e/>/g')"
  if grep -qF "\"game\":\"$GAME\"" <<<"$site"; then echo "the pages are named $GAME"
  else echo "/workshop/config.js does not carry the game name $GAME" >&2; exit 1; fi
  if [[ -n "$CREDIT_URL" ]]; then
    if grep -qF "\"creditUrl\":\"$CREDIT_URL\"" <<<"$site"; then echo "step 1 shows the claim link $CREDIT_URL"
    else echo "/workshop/config.js does not carry the credit link $CREDIT_URL" >&2; exit 1; fi
  elif grep -qF '"creditUrl"' <<<"$site"; then
    echo "/workshop/config.js carries a creditUrl, but CREDIT_URL was not given" >&2; exit 1
  else echo "no credit link: step 1 says the claim link is on the big screen"; fi
fi
if [[ "$HOSTED" == 1 ]]; then
  echo "+ curl -s -o /dev/null -w %{http_code} -X POST $HOSTED_URL/t/check/move   # 401 or 403: private"
  echo "+ gcloud logging read 'resource.labels.service_name=$SERVICE AND textPayload:\"hosted taxis: driven by\"' --project=$PROJECT --limit=1   # the referee took the URL"
  if [[ $DRY == 0 ]]; then
    code="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$HOSTED_URL/t/check/move" || true)"
    if [[ "$code" == 401 || "$code" == 403 ]]; then echo "$HOSTED_SERVICE refuses a caller with no token ($code)"
    else echo "$HOSTED_SERVICE answered $code to a caller with no token; want 401 or 403" >&2; exit 1; fi
  fi
fi
if [[ -n "$DOMAIN" ]]; then
  # "It might take a few seconds after creating a custom URL before it's fully operational."
  echo "+ curl -fsS https://$DOMAIN/state   # the custom URL answers"
  if [[ $DRY == 0 ]]; then
    for _ in 1 2 3 4 5 6; do curl -fsS "https://$DOMAIN/state" >/dev/null 2>&1 && break; sleep 10; done
    curl -fsS "https://$DOMAIN/state" >/dev/null && echo "https://$DOMAIN/state answers"
  fi
fi
echo "+ gcloud logging read 'resource.labels.service_name=$SERVICE AND textPayload:\"snapshot: restored\"' --project=$PROJECT --limit=1   # after a redeploy"
echo "done."
