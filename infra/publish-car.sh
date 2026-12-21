#!/usr/bin/env bash
# Builds the stock car (cmd/car) for Cloud Run's linux/amd64, tags it with the commit and
# pushes it to a registry. The address it prints last is RUSH_IMAGE on the referee: the
# guide's step 3 shows it.
#   PROJECT=my-project infra/publish-car.sh --dry-run   # print every step, change nothing
#   PROJECT=my-project infra/publish-car.sh             # create the repository if absent, build, push
#   PROJECT=my-project infra/publish-car.sh --public    # the same, then the public read on that repository
#   infra/publish-car.sh <registry path, no tag>        # another registry, e.g. ghcr.io/<owner>/stock-car
# The default is europe-west4-docker.pkg.dev/$PROJECT/stock-car/stock-car (PROJECT is required
# without a registry path; there is no default project): a repository of its own, apart from the one that holds the referee image,
# so that a public read covers the car only. The project must exist, with
# artifactregistry.googleapis.com on: infra/bootstrap.sh does both.
# Nothing becomes public without --public. It binds allUsers to Artifact Registry Reader on
# the one repository, never on the project
# (https://docs.cloud.google.com/artifact-registry/docs/access-control,
# "Configuring public access to a repository").
set -euo pipefail
cd "$(dirname "$0")/.."

DRY=0; PUBLIC=0; TARGET=""
for a in "$@"; do
  case "$a" in
    --dry-run) DRY=1 ;;
    --public) PUBLIC=1 ;;
    -*) echo "unknown flag: $a" >&2; exit 1 ;;
    *) [[ -z "$TARGET" ]] || { echo "one registry path, not two: $TARGET and $a" >&2; exit 1; }; TARGET="$a" ;;
  esac
done
if [[ -z "$TARGET" ]]; then
  [[ -n "${PROJECT:-}" ]] || { echo "PROJECT is required: your GCP project id, e.g. PROJECT=my-project infra/publish-car.sh (or give a registry path)" >&2; exit 1; }
  TARGET="europe-west4-docker.pkg.dev/$PROJECT/stock-car/stock-car"
fi
run() { echo "+ $*"; [[ $DRY == 1 ]] || "$@"; }

# <host>/<path>/<image>, lower case, with no tag or digest: the tag is the commit.
[[ "$TARGET" =~ ^[a-z0-9-]+(\.[a-z0-9-]+)+(/[a-z0-9._-]+)+$ ]] || {
  echo "the registry path has no tag and looks like ghcr.io/<owner>/stock-car; got '$TARGET'" >&2; exit 1; }

# An Artifact Registry path is <location>-docker.pkg.dev/<project>/<repository>/<image>.
REPO=""
if [[ "$TARGET" =~ ^([a-z0-9-]+)-docker\.pkg\.dev/([^/]+)/([^/]+)/([^/]+)$ ]]; then
  LOCATION="${BASH_REMATCH[1]}" PROJECT="${BASH_REMATCH[2]}" REPO="${BASH_REMATCH[3]}" NAME="${BASH_REMATCH[4]}"
fi
if [[ $PUBLIC == 1 ]]; then
  [[ -n "$REPO" ]] || { echo "--public is for Artifact Registry only; make the package public in the other registry" >&2; exit 1; }
  # A public read opens every image in the repository, the referee's too.
  [[ "$REPO" == "$NAME" ]] || { echo "--public needs a repository of the car's own, named as its image: $REPO is not $NAME" >&2; exit 1; }
fi

TAG="$(git rev-parse --short=12 HEAD)"
if [[ -n "$(git status --porcelain)" ]]; then
  if [[ $DRY == 1 ]]; then echo "note: the tree has changes; a real run refuses until it is clean"
  else echo "the tree has uncommitted changes; commit them so the tag $TAG names the code" >&2; exit 1; fi
fi
IMAGE="$TARGET:$TAG"

if [[ -n "$REPO" ]]; then
  if gcloud artifacts repositories describe "$REPO" --location="$LOCATION" --project="$PROJECT" >/dev/null 2>&1; then
    echo "artifact registry repository $REPO exists"
  else
    run gcloud artifacts repositories create "$REPO" --repository-format=docker --location="$LOCATION" \
      --project="$PROJECT" --description="The stock car image"
  fi
  run gcloud auth configure-docker "$LOCATION-docker.pkg.dev" --quiet
fi

# --provenance=false: one plain linux/amd64 image, no attestation beside it.
run docker build --platform linux/amd64 --provenance=false -f cmd/car/Dockerfile -t "$IMAGE" .
run docker push "$IMAGE"

if [[ -n "$REPO" ]]; then
  GRANT=(gcloud artifacts repositories add-iam-policy-binding "$REPO" --location="$LOCATION"
    --project="$PROJECT" --member=allUsers --role=roles/artifactregistry.reader)
  if [[ $PUBLIC == 1 ]]; then run "${GRANT[@]}"
  else echo "only with --public: ${GRANT[*]}"; fi
fi
echo "image: $IMAGE"
