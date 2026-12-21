# Host your own session

For whoever runs the game for a room: the keys, the deploy, the settings, the event log and the
tests. To play it on your own machine, start with the [README](../README.md).

## Run it locally, in full

The README's two commands leave out the hosted taxis, which phones drive. With them:

```sh
go run ./cmd/hosted                                                    # hosted taxis on :8081
go run ./cmd/referee -local-brains -hosted-url http://localhost:8081   # a referee that uses them
```

`/join` is then the phone's way in. `-local-brains` admits brain URLs on this machine's loopback,
which the URL guard otherwise refuses. It is for a local run only: off by default, read from no
environment variable, and never set by the deploy script.

## Run it with real streets

`run.sh` runs the local game of the README with the project's two Maps keys, read from `gcloud` (`PROJECT`, the
project `infra/bootstrap.sh` made, is required). It gives the keys to the referee process only:

```sh
PROJECT=my-project BOTS=200 ./run.sh -local-brains          # 200 bots; flags go to the referee
PROJECT=my-project ./run.sh -local-brains -fresh            # a new game, ignoring the snapshot
PROJECT=my-project JOIN_CODE=beograd ./run.sh -local-brains # registration needs the room's code
PROJECT=my-project RUSH_GAME="Belgrade Rush" ./run.sh -local-brains   # the game's name on the guide and the big screen
```

The referee saves a snapshot every 5 seconds and on SIGTERM: who plays, their URL, token and
score. By default it is `cache/state.json`; with `FIRESTORE_PROJECT` set it is one Firestore
document, `games/current`. `-fresh` starts a new game. `cache/` stays out of git.

## Keys and costs

Two Maps keys, on purpose (`infra/bootstrap.sh`):

- `belgrade-rush-browser`: Maps JavaScript only, locked to the page's referrers. The page gets
  this one from `/config`; a browser key is public by nature.
- `belgrade-rush-server`: Routes only. It costs money per call and never leaves the referee
  process: no page gets it, and `run.sh` does not give it to the bots. The referee asks for
  the 210 routes at start only, and not at all when its cache file is younger than
  `-cache-ttl` (12 hours unless set; see the Routes API's terms on caching above); on Cloud
  Run, whose files do not outlive an instance, that is 210 calls at every start.

Neither is written to disk: `run.sh` reads them from `gcloud`, Cloud Run from Secret Manager.
`infra/bootstrap.sh` also sets a budget alert of EUR 20 on the project, at 50, 90 and 100%: it
warns, it does not cap.

**The daily cap on map loads.** `infra/set-maps-cap.sh --apply` sets a quota of
**600 map loads a day** on Maps JavaScript (`maps-backend.googleapis.com`, quota
`BillableDefaultPerDayPerProject`), sized for a room of 30: a map load is one load of the map on
a page, and 30 phones × 10 loads each is 300; the cap is twice that, so it also covers the big
screen and reloads and still stops a runaway. A cap that is too low stops the map for everyone
until the quota resets at midnight Pacific time. `CAP=1500` suits about 100 phones. Without
`--apply` the script only reads the quota and prints the command.

Google APIs the project uses: Maps JavaScript, Routes, API Keys, Firestore, Cloud Run,
Artifact Registry, Secret Manager, IAM and Billing Budgets.

## Deploy

The referee runs on Cloud Run as exactly one instance with CPU always allocated
(`--scaling=1 --no-cpu-throttling`): the game lives in memory and ticks between requests.

```sh
PROJECT=my-project BILLING=000000-000000-000000 infra/bootstrap.sh   # once: project, keys, Firestore, service account, registry, secrets, budget alert
PROJECT=my-project infra/publish-car.sh --public                    # the stock car image attendees deploy; prints its address last
PROJECT=my-project GAME="Belgrade Rush" JOIN_CODE=<the room's code> IMAGE=<the car's address> infra/deploy-referee.sh --dry-run   # print every step
PROJECT=my-project GAME="Belgrade Rush" JOIN_CODE=<the room's code> IMAGE=<the car's address> infra/deploy-referee.sh             # build, push, deploy
CREDIT_URL=<the claim link> PROJECT=my-project GAME="Belgrade Rush" JOIN_CODE=<the room's code> IMAGE=<the car's address> infra/deploy-referee.sh   # step 1 shows the claim link
```

`IMAGE` is the car the guide tells attendees to deploy. A deploy without it leaves the guide
showing its "not published yet" note, so give it on every deploy.

`PROJECT` is required by every script, which stops with a message when it is not set: no
script has a default project. `BILLING` is the billing account `infra/bootstrap.sh` links and puts the budget alert on;
once the project is linked it is read from the project. The deploy needs a clean git tree: the
image is tagged with the commit. It builds `Dockerfile` for `linux/amd64` with local Docker,
pushes it to Artifact Registry, deploys the service `referee` in europe-west4 as the service
account `referee` (1 vCPU, 1 GiB, both keys from Secret Manager as env), reruns
`infra/bootstrap.sh` with the service's URL added to the browser key's referrers, and checks
that `/state` answers and `/config` holds `mapsKey` only.

Every deploy sets the service's whole env list, so a setting not given is dropped:

| Variable | What it does |
|---|---|
| `GAME` | Required. The game's name on the guide and the big screen (`RUSH_GAME`, `-game`); no page spells a name or a city out |
| `JOIN_CODE` | Required. The room's code (`-join-code`); registration and the big screen need it |
| `CITY` | The landmark set (`RUSH_CITY`, `-city`): `belgrade`, the default and the only one |
| `FRESH=1` | Once: a new game that overwrites `games/current`. Deploy again without it right after |
| `CREDIT_URL` | Where attendees claim their cloud credit (`RUSH_CREDIT_URL`), and step 1 of the guide shows it as a claim link; without it, step 1 says the link is on the big screen |
| `CREDIT_LASTS` | How long the credit lasts from its claim, as the guide says it (`RUSH_CREDIT_LASTS`, `-credit-lasts`), such as `"8 hours"`; without it, the guide says the claim page gives the end |
| `HOSTED=1` | Also deploy the hosted-taxi service, private, called by the referee only (run `HOSTED=1 infra/bootstrap.sh` first) |
| `IMAGE` | The stock car image that the guide shows (`RUSH_IMAGE`, `-stock-image`) |
| `GUIDE_START` | One start the guide's clock times count from (`RUSH_GUIDE_START`, `-guide-start`), `10:00` or an ISO time. Given, it wins over `STARTS` on the guide. It was `START`, which the script now refuses |
| `READ_EVERY` | How often each Cloud Run taxi's service is read again; 3m by default, 0 turns reads off |
| `PRIVATE_FACTOR`, `PROOF_GRACE` | A proven-private taxi's factor on each fare (1.5) and the failed checks forgiven in a row (1) |
| `SPEED=1` | A fast answer earns more on each fare; `SPEED_BASE`, `SPEED_SLOPE` change its numbers |
| `WINDOW` | The boards rank the points of the last this many minutes (1 to 120) |
| `EVENTS=1` | The event log, below |
| `HOST_KEY` | The host's key for the lunch countdown, the questions and clearing the game (`RUSH_HOST_KEY`). The script never prints it: its commands show `<HOST_KEY>` |
| `LUNCH` | Lunch, which every screen counts down to (`RUSH_LUNCH`, `-lunch`): a clock time on the session's day, `12:30` by default, or a whole time such as `2027-03-06T12:45:00+01:00`. The host moves it five minutes at a time, within 30 days of this time |
| `DAY`, `ZONE` | The session's day (`RUSH_DAY`, `-event-day`, such as `2027-03-06`; by default the day the referee starts) and its time zone (`RUSH_ZONE`, `-event-zone`, such as `Europe/Belgrade`; `UTC` by default), for `LUNCH` and `STARTS` |
| `STARTS` | The guided starts on that day (`RUSH_STARTS`, `-event-starts`), such as `"11:00 14:00"`: the guide's agenda gets a column a start and marks the one that is on. None by default; `GUIDE_START`, when given, wins |
| `DOMAIN` | A Cloud Run custom URL, `<name>.cloud.run`, claimed once and kept |

`RUSH_REGION`, the region step 2 of the guide names, is the script's `REGION`, and
`RUSH_REFEREE_SA`, the referee's service account that steps 3 and 5 tell attendees to grant
roles on their taxi, is `referee@<PROJECT>.iam.gserviceaccount.com`; both are passed on every deploy.

The stock car is `cmd/car`: the guide's step 3 deploys its image to the attendee's own Cloud
Run, and a stock car on Cloud Run is registered by step 4's commands. `infra/publish-car.sh`
builds it, tags it with the commit and pushes it to a repository of its own; `--public` gives
`allUsers` read on that one repository only.

## The event log

With `EVENTS=1` (`RUSH_EVENTS=1`, the referee's `-events`) the referee writes each answer,
delivery and running-cost charge as a line of JSON on stdout (`cmd/referee/events.go`), so that a
session can be looked at afterwards, for example in BigQuery through a Cloud Logging sink. **Off by
default.** Cloud Run turns each line into a structured log entry, and `time` becomes the entry's
timestamp.

### The schema, version 1

A field that is only added keeps the version; one that goes or changes meaning raises it.

| Field | On | What it is |
|---|---|---|
| `schema` | all | 1 |
| `type` | all | `answer`, `delivery` or `charge` |
| `time` | all | UTC; the entry's `timestamp` in Cloud Logging |
| `game` | all | the game's name, `-game` |
| `city` | all | `-city` |
| `taxi` | all | the generated name; the taxi's id (`v12`) when the name is not one the referee offers |
| `class` | all | `hosted`, or `own_url`: the referee cannot tell a stock car from an attendee's own |
| `region` | all | the Cloud Run region the taxi's URL names, absent when the region table lacks it, for a hosted taxi and for any other URL |
| `private` | all | proven private at that moment |
| `score` | all | the taxi's score after it |
| `answer_ms` | answer | this answer's time; for a missed turn, how long the referee waited |
| `smoothed_ms` | answer | the board's ms after it |
| `ok` | answer | false: a missed turn |
| `missed` | answer | why: `timeout`, `no_answer`, `http_<status>` or `not_json`; absent when `ok` |
| `move` | answer | what it asked for: `pickup`, `goto`, `wait` or `other`; absent on a missed turn |
| `at` | answer | the landmark it stood at |
| `to` | answer | the landmark it goes to; absent: it stays. A `pickup` with no `to` came too late or was not valid |
| `from` | delivery | where the passenger got in |
| `dest` | delivery | where the passenger got out |
| `fare` | delivery | before the factors |
| `paid` | delivery | what the score gained |
| `private_factor` | delivery | 1 unless proven private |
| `speed_factor` | delivery | 1 while the speed factor is off |
| `over_ceiling` | delivery | true: it paid 0 |
| `points` | charge | what the score lost, which stops at zero |
| `per_min` | charge | the price in points a minute |
| `vcpu` | charge | as priced |
| `gib` | charge | memory, as priced |
| `instances` | charge | as priced |
| `band` | charge | `near`, `Europe` or `far` |
| `readable` | charge | false: priced as if at the ceiling |
| `over` | charge | over the ceiling |

A charge is one line a minute for each priced taxi; a hosted taxi has none. An answer that was
under way when the taxi moved to another URL has no `region` and `private` false.

**What is never in a line:** the service address or its project number, a token, a key, the join
code, an error text, or a word a brain sent. `TestEventsNameNoSecret` holds it. This is about these
lines only: the referee's plain-text `pricing:`, `proof:` and `runread:` lines do name service addresses,
so an export of the log takes the `json_payload` rows and leaves the rest.

**It never holds up the game.** Under the game's lock an event goes into a buffer of 8192; one
goroutine makes the JSON and writes it. A full buffer or a failed write loses the line and counts
it, and a text line on stderr says so once a minute: `events: 5210 lines written, 0 lost, 0 waiting`.
Lines still in the buffer when the referee stops are lost and not counted.

## Tests

```sh
go test ./...                       # the Go tests
e2e/run.sh                          # the Playwright suite, against a local referee it starts
e2e/run.sh tests/pages.spec.js      # one file; any Playwright argument works
BASE_URL=https://<the referee> JOIN_CODE=<the room's code> e2e/run.sh   # read-only, against a deployed referee
```

The Go tests cover the game, the API and the infra scripts (run in `--dry-run` against stub
`gcloud`, `docker` and `git`). Many of them also read the pages, the README and the style guide
and hold their words to what the game does: a step number, a price, a switch. Change the page
and the code together.

The Playwright suite needs Go and Node; its first run installs `@playwright/test` into
`e2e/node_modules`. Locally it builds the referee from this checkout and starts it on port 8095
with `-fresh -local-brains`, the join code `e2e`, no Routes key (straight streets, which the
tests are timed for), the session's day, starts and lunch the tests are timed to, and a temporary
snapshot, and the hosted-taxi service beside it. The game test joins `PLAYERS` brains (30 by default), lets them
play and reads `/state`; the page test screenshots every page at phone, laptop and projector
widths into `e2e/screenshots/`. `e2e/tests/screencode.spec.js` decodes the big screen's QR code
with macOS's own detector (`e2e/tools/qrdecode.swift`), so that check runs on a Mac only.
