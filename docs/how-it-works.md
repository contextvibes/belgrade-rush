# How it works

The rules of the game, its pages, its API and what is where in the code. To play it on your own
machine, start with the [README](../README.md).

## The game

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
  board (`cmd/referee/proof.go`, [the secure-taxi design](secure-taxi-design.md)). The referee calls `.run.app`
  taxis with its own Google-signed ID token (`cmd/referee/idtoken.go`).
- **The carbon mark.** A taxi in a region Google marks "Low CO2" gets a leaf on the board; no
  points change.
- **Optional switches:** the speed factor (a fast answer earns more), the rolling board (rank
  the points of the last minutes), the event log (a JSON line per answer, delivery and charge).
  Each is off by default; see [Deploy](hosting.md#deploy).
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
| `/style/` | The style page: every token and part of the guide, drawn ([the style guide](style-guide.md)) |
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
