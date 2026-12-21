# Belgrade Rush

The taxi game from the workshop in Belgrade. You deployed a small service to Cloud Run, it became
the brain of one taxi, and the big screen showed who earned what. This is all the code behind it:
play it again on your laptop, read how it works, or build a better taxi.

## Play it again

You need [Go](https://go.dev/dl/). No Google key and no cloud project.

```sh
git clone https://github.com/contextvibes/belgrade-rush.git
cd belgrade-rush
go run ./cmd/referee -local-brains     # the referee and every page, on :8080
go run ./cmd/bots -n 40                # in a second terminal: 40 simulated taxis
```

- <http://localhost:8080/> is the big screen. Without a Maps key it shows the board, and a notice
  in place of the map.
- <http://localhost:8080/workshop/> is the guide you followed.

## Build your own taxi

A taxi is any web service that answers `POST /move` with `200` and JSON within 800 ms, in any
language. About once a second the referee sends it what it can see:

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

- `you.at`: the landmark your taxi stands at.
- `passengers`: every waiting passenger in the game.
- `travel_s`: seconds from where you stand to each other landmark, now, traffic included.
- `rivals_at`: idle taxis per landmark.

Ignore any other field. Answer with one of these:

```json
{ "action": "pickup", "passenger": "p9" }
{ "action": "goto", "landmark": "hram" }
{ "action": "wait" }
```

`pickup` takes a passenger who waits where you stand, and pays the fare on arrival. `goto` drives
empty to a landmark.

Start your taxi on a port of your own, 9091 here, and put it in the local game:

```sh
NAME=$(curl -s http://localhost:8080/name); echo "$NAME"
curl -s http://localhost:8080/register -H 'Content-Type: application/json' \
  -d '{"name":"'"$NAME"'","url":"http://localhost:9091"}'
```

No taxi yet? `PORT=9091 go run ./cmd/car` is the one you deployed in the session. Its strategy, and
three others to beat, are in [`internal/brain/brain.go`](internal/brain/brain.go).

## After the session

Done with the taxi you deployed? Delete it, in the project and region you used:

```sh
gcloud run services delete my-taxi
```

## Read more

- [How it works](docs/how-it-works.md): the rules, the scoring, the pages, the API and what is where
  in the code.
- [Host your own session](docs/hosting.md): the Maps keys, the deploy, every setting and the tests.
- [The secure-taxi design](docs/secure-taxi-design.md): how the referee proves that a taxi is private.
- [The workshop design](docs/workshop-design.md) and [the style guide](docs/style-guide.md): how the
  guide and the screens were made.

Questions and ideas are welcome as [issues](https://github.com/contextvibes/belgrade-rush/issues).
To change the code, read [`AGENTS.md`](AGENTS.md) first.

## License

MIT. See [LICENSE](LICENSE). The fonts and horn sounds carry their own licences: `cmd/referee/web/fonts/LICENSE.md` and `cmd/referee/web/horns/SOURCES.md`.
