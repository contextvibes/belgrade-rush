#!/usr/bin/env bash
# Creates the GCP project behind the game: two Maps keys, a Firestore
# database for the referee's snapshot, and a budget alert. For Cloud Run: the
# referee's service account, an Artifact Registry repository, both keys as secrets.
# Idempotent: every step checks before it changes. A plain gcloud script.
#   PROJECT=my-project BILLING=<billing account id> infra/bootstrap.sh   # create or complete
#   PROJECT=my-project infra/bootstrap.sh --dry-run                     # print what it would do
#   PROJECT=my-project REFERRERS='http://localhost:8080/*,https://referee-xyz.run.app/*' infra/bootstrap.sh
#   HOSTED=1 PROJECT=my-project infra/bootstrap.sh    # also the hosted-taxi service's account
# PROJECT is required: your project id (project ids are global; no default). BILLING is the
# billing account to link and to hold the budget alert; when unset, the account the project
# is already linked to is used, and a project with none needs it (a --dry-run shows a stand-in).
set -euo pipefail

DRY=0; [[ "${1:-}" == "--dry-run" ]] && DRY=1
PROJECT="${PROJECT:-}"
[[ -n "$PROJECT" ]] || { echo "PROJECT is required: your GCP project id, e.g. PROJECT=my-project infra/bootstrap.sh" >&2; exit 1; }
BILLING="${BILLING:-}"
if [[ -z "$BILLING" ]]; then
  BILLING="$(gcloud billing projects describe "$PROJECT" --format='value(billingAccountName)' 2>/dev/null || true)"
  BILLING="${BILLING#billingAccounts/}"
fi
if [[ -z "$BILLING" ]]; then
  [[ $DRY == 1 ]] || { echo "BILLING is required: the billing account id, e.g. 000000-000000-000000" >&2; exit 1; }
  BILLING="<billing-account>"
fi
REGION="${REGION:-europe-west4}"
REFERRERS="${REFERRERS:-http://localhost:8080/*}"
BUDGET="${BUDGET:-20EUR}"                     # an alert, not a cap
BROWSER_KEY="belgrade-rush-browser"           # Maps JavaScript only, referrer-locked, public by nature
SERVER_KEY="belgrade-rush-server"             # Routes only, never leaves the referee
APIS=(maps-backend.googleapis.com routes.googleapis.com apikeys.googleapis.com
      firestore.googleapis.com billingbudgets.googleapis.com
      run.googleapis.com artifactregistry.googleapis.com secretmanager.googleapis.com
      iam.googleapis.com)                       # iam: service accounts are made through it
REFEREE_SA="referee@$PROJECT.iam.gserviceaccount.com"   # the referee runs as this on Cloud Run
REPO="${REPO:-belgrade-rush}"                 # Docker images, in $REGION
HOSTED="${HOSTED:-0}"                         # 1: the service account `hosted`, for deploy-referee.sh HOSTED=1

run() { echo "+ $*"; [[ $DRY == 1 ]] || "$@" >/dev/null; }   # output dropped: key create prints the key string
# A grant right after its service account is made can fail until IAM sees the account.
run_retry() { echo "+ $*"; [[ $DRY == 1 ]] && return
  local _; for _ in 1 2 3 4 5; do "$@" >/dev/null 2>&1 && return; sleep 10; done; "$@" >/dev/null; }
# A describe on a service whose API is off can prompt to enable it, a write; check first.
api_on() { grep -qx "$1" <<<"$ENABLED"; }
# Prints the role if the referee holds it in the policy that the command ($@) prints.
held() { local role="$1"; shift
  "$@" --flatten='bindings[].members' --format='value(bindings.role)' \
    --filter="bindings.role=$role AND bindings.members:serviceAccount:$REFEREE_SA" 2>/dev/null || true; }
# Empty when there is no such key, or no such project yet: a --dry-run before the project
# exists reads nothing, and without `|| true` pipefail ended the script here, silently.
key_name() { { gcloud services api-keys list --project="$PROJECT" \
  --filter="displayName=$1" --format='value(name)' 2>/dev/null || true; } | head -1; }

echo "account: $(gcloud config get-value account 2>/dev/null)"

if gcloud projects describe "$PROJECT" --format='value(projectId)' >/dev/null 2>&1; then
  echo "project $PROJECT exists"
else
  run gcloud projects create "$PROJECT" --name="$PROJECT" \
    --labels=managed-by=bootstrap-script
fi

linked="$(gcloud billing projects describe "$PROJECT" --format='value(billingAccountName)' 2>/dev/null || true)"
if [[ "$linked" == "billingAccounts/$BILLING" ]]; then
  echo "billing already $BILLING"
else
  run gcloud billing projects link "$PROJECT" --billing-account="$BILLING"
fi

run gcloud services enable "${APIS[@]}" --project="$PROJECT"
ENABLED="$(gcloud services list --enabled --project="$PROJECT" --format='value(config.name)' 2>/dev/null || true)"

server="$(key_name "$SERVER_KEY")"
if [[ -n "$server" ]]; then
  run gcloud services api-keys update "$server" --api-target=service=routes.googleapis.com
else
  run gcloud services api-keys create --project="$PROJECT" --display-name="$SERVER_KEY" \
    --api-target=service=routes.googleapis.com
fi

browser="$(key_name "$BROWSER_KEY")"
if [[ -n "$browser" ]]; then
  run gcloud services api-keys update "$browser" \
    --api-target=service=maps-backend.googleapis.com --allowed-referrers="$REFERRERS"
else
  run gcloud services api-keys create --project="$PROJECT" --display-name="$BROWSER_KEY" \
    --api-target=service=maps-backend.googleapis.com --allowed-referrers="$REFERRERS"
fi

if gcloud firestore databases describe --database='(default)' --project="$PROJECT" >/dev/null 2>&1; then
  echo "firestore database exists"
else
  run gcloud firestore databases create --database='(default)' --location="$REGION" --project="$PROJECT"
fi

if api_on iam.googleapis.com && gcloud iam service-accounts describe "$REFEREE_SA" --project="$PROJECT" >/dev/null 2>&1; then
  echo "service account referee exists"
else
  run gcloud iam service-accounts create referee --project="$PROJECT" --display-name="Belgrade Rush referee"
fi

# The hosted-taxi service runs as its own account with no role: it keeps no state and
# calls nothing, so it must not run as the referee or the default compute account.
if [[ "$HOSTED" == 1 ]]; then
  if api_on iam.googleapis.com && gcloud iam service-accounts describe "hosted@$PROJECT.iam.gserviceaccount.com" --project="$PROJECT" >/dev/null 2>&1; then
    echo "service account hosted exists"
  else
    run gcloud iam service-accounts create hosted --project="$PROJECT" --display-name="Hosted taxis"
  fi
fi

if [[ -n "$(held roles/datastore.user gcloud projects get-iam-policy "$PROJECT")" ]]; then
  echo "referee already has Firestore access"
else
  run_retry gcloud projects add-iam-policy-binding "$PROJECT" --member="serviceAccount:$REFEREE_SA" \
    --role=roles/datastore.user --condition=None
fi

if api_on artifactregistry.googleapis.com &&
   gcloud artifacts repositories describe "$REPO" --location="$REGION" --project="$PROJECT" >/dev/null 2>&1; then
  echo "artifact registry repository $REPO exists"
else
  run gcloud artifacts repositories create "$REPO" --repository-format=docker --location="$REGION" \
    --project="$PROJECT" --description="Belgrade Rush images"
fi

# Each key as a secret of the same name, read by the referee only. The key string goes
# from gcloud to Secret Manager through a pipe: never an argument, never printed.
for secret in "$BROWSER_KEY" "$SERVER_KEY"; do
  key="$(key_name "$secret")"
  exists=0
  if api_on secretmanager.googleapis.com && gcloud secrets describe "$secret" --project="$PROJECT" >/dev/null 2>&1; then
    exists=1; echo "secret $secret exists"
  else
    run gcloud secrets create "$secret" --project="$PROJECT" \
      --replication-policy=user-managed --locations="$REGION"
  fi

  if [[ -z "$key" && $DRY == 0 ]]; then echo "key $secret not found" >&2; exit 1; fi
  if [[ $exists == 1 && -n "$key" ]] &&
     [[ "$(gcloud secrets versions access latest --secret="$secret" --project="$PROJECT" 2>/dev/null || true)" == \
        "$(gcloud services api-keys get-key-string "$key" --format='value(keyString)')" ]]; then
    echo "secret $secret holds the current key"
  else
    echo "+ gcloud services api-keys get-key-string <$secret> | gcloud secrets versions add $secret --project=$PROJECT --data-file=-"
    if [[ $DRY == 0 ]]; then
      gcloud services api-keys get-key-string "$key" --format='value(keyString)' | tr -d '\n' |
        gcloud secrets versions add "$secret" --project="$PROJECT" --data-file=- >/dev/null
    fi
  fi

  if [[ $exists == 1 && -n "$(held roles/secretmanager.secretAccessor gcloud secrets get-iam-policy "$secret" --project="$PROJECT")" ]]; then
    echo "referee already reads secret $secret"
  else
    run_retry gcloud secrets add-iam-policy-binding "$secret" --project="$PROJECT" \
      --member="serviceAccount:$REFEREE_SA" --role=roles/secretmanager.secretAccessor --condition=None
  fi
done

budget="$(gcloud billing budgets list --billing-account="$BILLING" --billing-project="$PROJECT" \
  --filter="displayName=$PROJECT" --format='value(name)' 2>/dev/null | head -1 || true)"
if [[ -n "$budget" ]]; then
  echo "budget alert exists"
else
  run gcloud billing budgets create --billing-account="$BILLING" --billing-project="$PROJECT" \
    --display-name="$PROJECT" \
    --budget-amount="$BUDGET" --filter-projects="projects/$PROJECT" \
    --threshold-rule=percent=0.5 --threshold-rule=percent=0.9 --threshold-rule=percent=1.0
fi

echo "done. Key strings are never written to disk; run.sh reads them from gcloud, Cloud Run from Secret Manager."
