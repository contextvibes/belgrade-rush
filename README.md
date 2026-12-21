# Belgrade Rush

A live audience game for a cloud workshop. Every attendee deploys a small web service to
Cloud Run that is the brain of one taxi in Belgrade. A referee asks each brain for its next
move about once a second, scores the deliveries, and a big screen shows every taxi on Google
Maps. Attendees with only a phone get a hosted taxi and pick its strategy from the phone.

The game is a way to talk about scaling, latency, cost and security with something on the
screen: a faster service wins a contested passenger, a bigger one costs points every minute,
and a private one, called with the referee's own identity, earns more on each fare.

Origin: first run live at a workshop in Belgrade.

## What is in the box

| Path | What it is |
|---|---|
| `cmd/referee` | The referee: the game, the HTTP API, and every page (embedded from `cmd/referee/web/`) |
| `cmd/car` | The stock car: one taxi brain, the greedy strategy, one static binary for Cloud Run |
| `cmd/hosted` | The hosted-taxi service: drives every taxi registered without a URL |
| `cmd/bots` | A crowd of simulated brains behind one port, for local runs |
| `cmd/loadcheck` | A local load harness that stands in for a room of phones and cars |
| `internal/brain` | The four strategies, the brain contract as the brains read it, and the stock car's dashboard |
| `infra/` | `gcloud` scripts: create the project, deploy the referee, publish the stock car, cap map loads |
| `e2e/` | The Playwright suite |
| `docs/` | The style guide, the workshop design and the secure-taxi design |

## How the game works

- **The referee owns the truth.** It holds every position, passenger and score. About once a
  second it POSTs `/move` to each idle taxi's URL and applies the answers in the order they
  arrive, so a faster service wins a contested passenger. No answer within 800 ms
  (`-timeout`) is a missed turn. The order in which taxis are asked is shuffled every tick.
- **The city.** Belgrade, 15 landmarks (`cmd/referee/cities.go`). Passengers appear at the
  landmarks, each with a destination, a fare that grows with the trip's travel time, and 60
  to 120 seconds before they give up. Now and then one stop gets a rush: a burst of extra
  passengers (`cmd/referee/rush.go`).
- **Streets and travel times** come from the Google **Routes API**, one route per directed
  pair of landmarks (210 for Belgrade's 15). The referee fetches them once, at start, with the
  server key, and keeps them in a local cache file (`-cache`, `cache/routes.json`) that a
  restart within 12 hours (`-cache-ttl`) reads instead; nothing from the Routes API is kept in
  this repository or the image. That file is the operator's run, not this repository's
  content: keep it only as Google's terms for the Routes API allow, and set `-cache-ttl` to
  match them (`-cache-ttl 0` never reads it back). Without the key, or for a pair Google does
  not answer, a street is a straight line at 25 km/h.
- **Simulated traffic** sits on top: every game taxi already on a stretch slows the next one
  by 8%, up to twice the Google time. The game clock runs 20 times real time (`-speedup`).
- **Three classes of taxi.** *Hosted*: registered without a URL and driven by the hosted-taxi
  service; the owner picks its strategy, honks it and parks it from the phone. *Cloud Run*:
  an attendee's own service on `.run.app`. *Open*: any other public HTTPS URL. The big screen
  lists hosted taxis apart from the ranking.
- **Running cost.** The referee reads each Cloud Run taxi's service (with a `run.viewer` grant
  the attendee gives it) and charges points a minute for its vCPU, memory and maximum
  instances, by region band: europe-west4, the rest of Europe, the rest of the world. Over a
  ceiling a fare earns nothing. A taxi it cannot read, and the open class, pay as if at the
  ceiling (`cmd/referee/pricing.go`, `cmd/referee/regions.go`).
- **Proven private.** A Cloud Run taxi that only the referee may call, proven by a probe and a
  read of its IAM policy, earns each fare × 1.5 (`-private-factor`) and shows a lock on the
  board (`cmd/referee/proof.go`, `docs/secure-taxi-design.md`). The referee calls `.run.app`
  taxis with its own Google-signed ID token (`cmd/referee/idtoken.go`).
- **The carbon mark.** A taxi in a region Google marks "Low CO2" gets a leaf on the board; no
  points change.
- **Optional switches:** the speed factor (a fast answer earns more), the rolling board (rank
  the points of the last minutes), the event log (a JSON line per answer, delivery and charge).
  Each is off by default; see *Deploy* below.
- **Fairness.** One car address gets one taxi, and taxi names are generated from two word
  lists (`cmd/referee/names.go`), so nobody can put free text on the big screen.

### The pages

All served by the referee:

| Address | What it is |
|---|---|
| `/` | The big screen: the map, the board, the room's way in (QR code and join code). With a join code set it opens only at `/?code=<the code>` |
| `/join` | The phone's way in: join with a generated name and get a hosted taxi |
| `/watch` | The phone view: the map, the board and your own taxi's card, strategy, honk and questions |
| `/workshop/` | The attendee guide, step by step, from claiming a credit to a car of your own |
| `/style/` | The style page: every token and part of the guide, drawn (`docs/style-guide.md`) |
| `/w/<code>` | The laptop's way in with the room's code |

The host's phone opens `/watch#host=<HOST_KEY>`: a console to move the lunch countdown, pick
attendees' questions for the big screen and clear the game.

### The API

| Request | What it does |
|---|---|
| `POST /register` | `{"name", "url", "code"}`. Returns a `token`. A name that exists can only be pointed at a new URL with its token, so a redeploy keeps the score. `code` is the join code, required when one is set. An empty `url` makes a hosted taxi |
| `GET /name` | A free generated name, such as `Quick Otter`; `/register` takes no other |
| `GET /state` | Landmarks, taxis, passengers, scores: what every page draws |
| `GET /config` | The browser Maps key, and only that |
| `GET /card`, `GET /dash` | A hosted taxi's small card (phone) and dashboard (laptop) |
| `POST /settings`, `/here`, `/honk`, `/dismiss` | A hosted taxi's owner, with its token: strategy, "the page is open", honk, leave the game |
| `POST /ask`; `GET /question` | An attendee's question to the host; the one on the big screen |
| `GET /clock` | The lunch time and the seconds left to it, by the referee's clock |
| `POST /clock/earlier`, `/clock/later`, `/clock/reset` | The host, with the host key in `X-Host-Key`: lunch five minutes earlier or later, or back to the set time |
| `GET /questions`; `POST /questions/add`, `/questions/dismiss`, `/questions/done` | The host, with the host key in `X-Host-Key`: every question; queue one for the big screen, dismiss it, or mark it done (`{"id"}`) |
| `POST /game/clear` | The host, with the host key in `X-Host-Key`: remove every taxi; the snapshot is saved at once |
| `GET /net` | The bytes the referee sends, for the big screen |

## The brain contract

A taxi is whatever answers `POST /move` with `200` and JSON within 800 ms. The referee sends
(`MoveReq` in `cmd/referee/game.go`):

```json
{
  "you": { "id": "v12", "name": "Quick Otter", "at": "slavija", "score": 140 },
  "passengers": [
    { "id": "p9", "from": "slavija", "to": "zemun", "fare": 64, "expires_in_s": 42.0 }
  ],
  "travel_s": { "zemun": 31.2, "hram": 9.4 },
  "rivals_at": { "hram": 2 }
}
```

- `you.at`: the landmark the taxi stands at.
- `passengers`: every waiting passenger in the game.
- `travel_s`: real seconds from your landmark to each other landmark, now, traffic included.
- `rivals_at`: idle taxis per landmark.

A Cloud Run taxi also gets a `dash` object (its own row of the board, for the stock car's
dashboard); a hosted taxi's `settings` go only to the hosted-taxi service.

It answers (`MoveResp`):

```json
{ "action": "pickup", "passenger": "p9" }
{ "action": "goto", "landmark": "hram" }
{ "action": "wait" }
```

A `pickup` takes a passenger waiting where the taxi stands and drives them to their
destination; the fare is paid on arrival. A `goto` drives empty to a landmark. The four
strategies in `internal/brain/brain.go` (greedy, nearest, random, sleepy) are short worked
examples; the guide's `own-car.html` and `06-ai.html` give the same contract to write a car in
any language.

## Run it locally

Needs Go (see `go.mod`). No Google key is needed to play: without the server key the streets
are straight lines, and without a browser key the big screen shows a "No Maps key" notice in
place of the map.

```sh
go run ./cmd/referee -local-brains                 # the referee on :8080
go run ./cmd/bots -n 40                            # 40 simulated taxis on :9090
go run ./cmd/hosted                                # optional: hosted taxis on :8081 ...
go run ./cmd/referee -local-brains -hosted-url http://localhost:8081   # ... and a referee that uses it
PORT=9091 go run ./cmd/car                         # one stock car, to register yourself
```

`-local-brains` admits brain URLs on this machine's loopback, which the URL guard otherwise
refuses. It is for a local run only: off by default, read from no environment variable, and
never set by the deploy script. Open `http://localhost:8080/` for the big screen,
`/workshop/` for the guide and `/join` for the phone's way in.

`run.sh` does the same with the project's two Maps keys, read from `gcloud` (`PROJECT`, the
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

`IMAGE` is what step 3 of the guide tells attendees to deploy. A deploy without it leaves that
step showing its "not published yet" note, so give it on every deploy.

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

## Contributing

See `AGENTS.md` for the rules that keep the game honest and the keys safe, and the git hooks.

## License

MIT. See [LICENSE](LICENSE). The fonts and horn sounds carry their own licences: `cmd/referee/web/fonts/LICENSE.md` and `cmd/referee/web/horns/SOURCES.md`.
