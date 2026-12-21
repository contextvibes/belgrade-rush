#!/usr/bin/env bash
# The Playwright tests: the game flow at room size and every page's screenshots.
#   e2e/run.sh                                   # both, against a local referee it starts
#   PLAYERS=400 e2e/run.sh                       # a larger room (30 by default)
#   e2e/run.sh tests/pages.spec.js               # one test file; any Playwright argument works
#   BASE_URL=https://<referee> JOIN_CODE=<code> e2e/run.sh   # against a deployed referee, read only
# The first run installs @playwright/test (the version in package-lock.json) into
# e2e/node_modules; it drives the Chromium build that version pins; if it is missing,
# Playwright says so and names `npx playwright install chromium`. Screenshots go to
# e2e/screenshots/.
set -euo pipefail
cd "$(dirname "$0")"
[[ -d node_modules/@playwright/test ]] || PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1 npm ci --no-audit --no-fund
exec npx playwright test "$@"
