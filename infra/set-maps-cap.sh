#!/usr/bin/env bash
# The daily cap on Maps JavaScript map loads. The number and its reason are in docs/hosting.md
# (Keys and costs). This lowers a quota on the project, so it changes nothing unless told to.
#   PROJECT=my-project infra/set-maps-cap.sh            # read the quota and the cap now; print the command; change nothing
#   PROJECT=my-project infra/set-maps-cap.sh --apply    # set the cap
#   PROJECT=my-project CAP=900 infra/set-maps-cap.sh    # another number, for a bigger room
# PROJECT is required: your project id; no script has a default.
# Re-run it to read the result: the preference shows the value asked for and the value granted.
set -euo pipefail

PROJECT="${PROJECT:-}"
[[ -n "$PROJECT" ]] || { echo "PROJECT is required: your GCP project id, e.g. PROJECT=my-project infra/set-maps-cap.sh" >&2; exit 1; }
CAP="${CAP:-600}"                            # map loads a day, whole project (docs/hosting.md)
SERVICE=maps-backend.googleapis.com
QUOTA=BillableDefaultPerDayPerProject        # metric "Map loads", refreshes each day
PREF=map-loads-per-day

APPLY=0; [[ "${1:-}" == "--apply" ]] && APPLY=1

echo "account: $(gcloud config get-value account 2>/dev/null)"
echo "the quota now (the default, before any cap):"
gcloud beta quotas info describe "$QUOTA" --service="$SERVICE" --project="$PROJECT" \
  --format='value(metricDisplayName,refreshInterval,dimensionsInfos[0].details.value)' 2>&1 | sed 's/^/  /'
echo "the cap asked for and granted, if one is set:"
if pref="$(gcloud beta quotas preferences describe "$PREF" --project="$PROJECT" \
  --format='yaml(quotaConfig.preferredValue,quotaConfig.grantedValue,quotaConfig.stateDetail,reconciling)' 2>/dev/null)"; then
  printf '  %s\n' "${pref//$'\n'/$'\n  '}"
else
  echo "  none set"
fi

cmd=(gcloud beta quotas preferences update "$PREF" --allow-missing
  --service="$SERVICE" --quota-id="$QUOTA" --project="$PROJECT"
  --preferred-value="$CAP" --allow-high-percentage-quota-decrease
  --justification="daily cap sized for a room of 30")
echo "+ ${cmd[*]}"
if [[ $APPLY == 1 ]]; then
  "${cmd[@]}"
else
  echo "(not run: add --apply)"
fi
