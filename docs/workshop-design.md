# Workshop design

How the workshop around the game is shaped, and why. A rough design, open to change; the
guide's pages (`cmd/referee/web/workshop/`) and the referee's flags are what actually runs.

## The format

- **A 30-minute start.** Each start takes about 30 minutes, so people only need to skip one
  talk to join. Whoever wants more stays and keeps working into the next slot, and everyone
  has the written guide to finish the rest later.
- **What the 30 minutes cover:** claim the credit, set up a project, deploy the stock car,
  join the game (steps 1 to 4 of the guide). Tuning, Gemini and writing your own car are for
  whoever stays on, or for later from the guide.
- **Stock car first.** The 30-minute start is on the stock car; whoever stays on, or comes
  back later, may move to a car of their own. The referee does not check this; the guide's
  words set it.
- **Alone, one project each.** Each participant deploys into a project of their own, paid by
  a small event credit.
- **No session winner; the score is kept.** The boards rank all day. With `WINDOW` set, they
  rank the points of the last minutes, so a late joiner can still climb.
- **Times as offsets.** Without a session start (`RUSH_GUIDE_START`, or the guided starts
  `RUSH_STARTS`) the guide shows times as minutes from the start ("+8 min"), so every time
  reads right for any start.

## The levers: cheap, fast, good, pick two

Scaling and sizing matter through a combination of how many cars, how much load, how much
thinking and how fast. The game makes that a trade-off:

- **Cheap** is not real money. Resources cost points: the referee reads each Cloud Run taxi's
  settings through a viewer role the participant grants at joining, and charges a running
  cost in points a minute for its vCPU, memory and maximum instances. Over a ceiling, a fare
  earns nothing (`cmd/referee/pricing.go`).
- **Fast**: a taxi that answers late misses its turn, and with `SPEED=1` a fast answer earns
  more on each fare (`cmd/referee/speed.go`).
- **Region is a lever.** The running cost is priced by region from the start: near the
  referee costs most, the rest of Europe less, far away least, so latency trades against
  cost (`cmd/referee/regions.go`).
- **Good**: the strategy, the stock car's or your own.

## AI

An optional step: prompts to paste into Google AI Studio, for advice on the car's Cloud Run
settings and for writing a car of your own from the brain contract (`06-ai.html`,
`own-car.html`). Participants decide for themselves what to change.

## Dashboards

The big screen is the referee's page. Each stock car serves its own dashboard at its own
address; a hosted taxi's dashboard is on the referee (`/dash`).

## Audience

Mixed developers and operators, on laptops for the deploy and on phones for a hosted taxi.

## Known tensions

- On a small credit the ceiling sits near 1 to 2 vCPU. That is an estimate from list prices,
  not a measurement. Cloud Build and Gemini calls come out of the same credit.
- A self-written car could forward its work to a bigger machine elsewhere. Nothing in the
  game stops it; one car address gets one taxi.
