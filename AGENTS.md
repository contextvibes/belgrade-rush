# AGENTS.md

Notes for contributors and coding agents. See `README.md` for what the project is and how to
run it.

## Rules

- **No key in git.** Both Maps keys are read from gcloud at run time (`run.sh`) or from
  Secret Manager on Cloud Run. Never paste one into a file, a log or a commit.
- **The server key never reaches the page.** `/config` serves the browser key only.
- **`cache/` stays out of git.** It holds Routes API answers, the snapshot and the bots'
  tokens.
- **The GCP project is script-owned.** `infra/bootstrap.sh` makes and completes it. Change
  the script, not the project by hand.
- **The referee owns the truth.** A brain answers `/move` and nothing else. Do not add an
  endpoint that lets a brain set a position or a score.
- **Pages and the code agree.** Many Go tests read the pages under `cmd/referee/web/` and
  the docs, and hold their words to what the game does. Change both together, and run
  `go test ./...`.

## Hooks

`.githooks/commit-msg` (Conventional Commits) and `.githooks/pre-commit` (gofmt and a
credential scan) run per clone once enabled:

```sh
git config core.hooksPath .githooks
```

`.github/workflows/hygiene.yml` runs the same checks on every push and pull request
(Conventional Commits, the credential scan over the added lines, and gofmt), and also
`go vet ./...` and `go test ./...`.
