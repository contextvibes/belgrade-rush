// The referee owns every position and score. Brains only answer questions.
package main

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed web
var webFS embed.FS

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	speedup := flag.Float64("speedup", 20, "game seconds per real second")
	timeout := flag.Duration("timeout", 800*time.Millisecond, "how long a brain gets to answer")
	cachePath := flag.String("cache", "cache/routes.json", "local Routes API cache")
	cacheTTL := flag.Duration("cache-ttl", 12*time.Hour, "refetch routes after this")
	hostSuffix := flag.String("host-suffix", "", "only accept brain URLs whose host ends with this, e.g. .run.app")
	joinCode := flag.String("join-code", os.Getenv("JOIN_CODE"), "the room's code; registration needs it when set")
	snapPath := flag.String("snapshot", "cache/state.json", "local snapshot file")
	fsProject := flag.String("firestore", os.Getenv("FIRESTORE_PROJECT"), "keep the snapshot in this project's Firestore instead of a file")
	hostedURL := flag.String("hosted-url", os.Getenv("RUSH_HOSTED_URL"),
		"the hosted-taxi service (cmd/hosted) that drives taxis registered with no URL; empty: they stand still")
	fresh := flag.Bool("fresh", false, "start a new game, ignoring any snapshot")
	// What the pages fill into their text and commands (site.go). -game is the one place
	// the game's name is set; infra/deploy-referee.sh passes it as RUSH_GAME.
	gameName := flag.String("game", envOr("RUSH_GAME", "City Rush"), `the game's name on the guide and the big screen, e.g. "Belgrade Rush"`)
	// -city is the other one: the landmark set the game is played on (cities.go).
	city := flag.String("city", envOr("RUSH_CITY", defaultCity), "the city the game is played in: "+strings.Join(cityNames(), ", "))
	// -guide-start is one start the guide's agenda counts from; given, it wins over -event-starts.
	guideStart := flag.String("guide-start", os.Getenv("RUSH_GUIDE_START"),
		`one start for the guide's clock times, "10:00" or an ISO time; given, it wins over -event-starts on the guide`)
	// The session's day and zone, its guided starts and lunch (clock.go): settings, never in the code.
	eventDayFlag := flag.String("event-day", os.Getenv("RUSH_DAY"), `the session's day, "2027-03-06"; empty: the day the referee starts, in -event-zone`)
	eventZone := flag.String("event-zone", envOr("RUSH_ZONE", "UTC"), `the time zone of -event-day, -event-starts and -lunch, e.g. "Europe/Belgrade"`)
	eventStarts := flag.String("event-starts", os.Getenv("RUSH_STARTS"), `the guided starts' clock times on -event-day, "12:00" or "11:00 14:00"; the guide's agenda gets a column each; empty: none`)
	lunch := flag.String("lunch", envOr("RUSH_LUNCH", defaultLunchClock), `lunch, which every screen counts down to: a clock time on -event-day, or a time such as 2027-03-06T12:30:00+01:00`)
	eventRegion := flag.String("event-region", os.Getenv("RUSH_REGION"), "Cloud Run region the guide tells attendees to use")
	stockImage := flag.String("stock-image", os.Getenv("RUSH_IMAGE"), "stock car image the guide tells attendees to deploy")
	refereeSA := flag.String("referee-sa", os.Getenv("RUSH_REFEREE_SA"), "service account attendees grant run.viewer to")
	creditURL := flag.String("credit-url", os.Getenv("RUSH_CREDIT_URL"), "where attendees claim their cloud credit")
	creditLasts := flag.String("credit-lasts", os.Getenv("RUSH_CREDIT_LASTS"),
		`how long the cloud credit lasts from its claim, as the guide says it, e.g. "8 hours"; empty: the guide sends attendees to the claim page`)
	// One interval for the private re-check and the pricing re-read (runread.go).
	readEvery := flag.Duration("read-every", envDuration("RUSH_READ_EVERY", defaultReadEvery),
		"how often each Cloud Run taxi's service and IAM policy are read again; 0 turns reading off")
	// The proof's numbers (proof.go): the factor and the grace.
	privateFactor := flag.Float64("private-factor", envFloat("RUSH_PRIVATE_FACTOR", defaultPrivateFactor),
		"what each fare is multiplied by while a Cloud Run taxi is proven private")
	proofGrace := flag.Int("proof-grace", envInt("RUSH_PROOF_GRACE", defaultProofGrace),
		"failed proof checks in a row forgiven before the factor stops")
	// Pricing's numbers (pricing.go): the ceiling, the prices and the band factors; placeholders.
	pr := defaultPricing()
	flag.Float64Var(&pr.CeilCPU, "ceiling-cpu", envFloat("RUSH_CEILING_CPU", pr.CeilCPU),
		"vCPU a Cloud Run taxi may have before its fares stop counting")
	flag.Float64Var(&pr.CeilGiB, "ceiling-gib", envFloat("RUSH_CEILING_GIB", pr.CeilGiB),
		"GiB of memory a Cloud Run taxi may have before its fares stop counting")
	flag.IntVar(&pr.CeilInstances, "ceiling-instances", envInt("RUSH_CEILING_INSTANCES", pr.CeilInstances),
		"maximum instances a Cloud Run taxi may reserve before its fares stop counting")
	flag.Float64Var(&pr.PriceCPU, "price-cpu", envFloat("RUSH_PRICE_CPU", pr.PriceCPU),
		"points a minute per vCPU per instance")
	flag.Float64Var(&pr.PriceGiB, "price-gib", envFloat("RUSH_PRICE_GIB", pr.PriceGiB),
		"points a minute per GiB of memory per instance")
	flag.Float64Var(&pr.Bands[bandNear], "band-near", envFloat("RUSH_BAND_NEAR", pr.Bands[bandNear]),
		"factor on the running cost in europe-west4")
	flag.Float64Var(&pr.Bands[bandEurope], "band-europe", envFloat("RUSH_BAND_EUROPE", pr.Bands[bandEurope]),
		"factor on the running cost in every other europe-* region")
	flag.Float64Var(&pr.Bands[bandFar], "band-far", envFloat("RUSH_BAND_FAR", pr.Bands[bandFar]),
		"factor on the running cost in every other region")
	// The speed factor (speed.go): off unless -speed.
	sp := defaultSpeed()
	flag.BoolVar(&sp.On, "speed", envBool("RUSH_SPEED", sp.On),
		"multiply each fare by (-speed-base - -speed-slope × the taxi's answer time in seconds)")
	flag.Float64Var(&sp.Base, "speed-base", envFloat("RUSH_SPEED_BASE", sp.Base),
		"with -speed: the factor on a fare at an answer time of zero")
	flag.Float64Var(&sp.Slope, "speed-slope", envFloat("RUSH_SPEED_SLOPE", sp.Slope),
		"with -speed: what each second of answer time takes off that factor")
	// The rolling board (rolling.go): off unless -window.
	window := flag.Int("window", envInt("RUSH_WINDOW", 0),
		"rank the boards by the points of the last this many minutes; 0: by the total score")
	// The event log (events.go): off unless -events.
	events := flag.Bool("events", envBool("RUSH_EVENTS", false),
		"write each answer, delivery and running-cost charge as a line of JSON on stdout")
	// The host key: whoever holds it moves lunch (clock.go) and reads the questions (questions.go).
	hostKey := flag.String("host-key", os.Getenv("RUSH_HOST_KEY"),
		"the host's key: whoever holds it moves the lunch clock and picks questions; empty: nobody can")
	flag.Parse()
	if err := rolling(*window).check(); err != nil {
		log.Fatalf("window: %v", err)
	}
	if err := pr.check(); err != nil {
		log.Fatalf("pricing: %v", err)
	}
	if err := sp.check(); err != nil {
		log.Fatalf("speed: %v", err)
	}
	if err := useCity(*city); err != nil {
		log.Fatalf("city: %v", err)
	}
	zone, err := time.LoadLocation(*eventZone)
	if err != nil {
		log.Fatalf("event-zone: %v", err)
	}
	lunchTime, err := lunchAt(*lunch, *eventDayFlag, zone, time.Now())
	if err != nil {
		log.Fatalf("lunch: %v", err)
	}
	starts, err := startTimes(*eventStarts)
	if err != nil {
		log.Fatalf("event-starts: %v", err)
	}
	day, err := eventDay(*eventDayFlag, zone, time.Now())
	if err != nil {
		log.Fatalf("event-day: %v", err)
	}
	if p := os.Getenv("PORT"); p != "" {
		*addr = ":" + p
	}
	// Two keys on purpose: the browser key is public by nature and can only
	// load the map; the Routes key costs money per call and stays in this process.
	browserKey := os.Getenv("GOOGLE_MAPS_BROWSER_KEY")
	routesKey := os.Getenv("GOOGLE_ROUTES_API_KEY")
	// With the server key the routes come from the Routes API and the cache file (routes.go);
	// without it, straight lines.
	routes, source := loadRoutes(routesKey, *cachePath, *cacheTTL)
	log.Printf("routes: %d, source %s", len(routes), source)
	g := NewGame(routes, source, *speedup, *timeout)
	g.runs.every = *readEvery // before Restore, which schedules the first reads
	if *privateFactor <= 0 || *proofGrace < 0 {
		log.Fatalf("-private-factor %g must be above 0 and -proof-grace %d not below 0", *privateFactor, *proofGrace)
	}
	g.privateFactor, g.proofGrace = *privateFactor, *proofGrace
	log.Printf("proof: a proven-private taxi earns ×%g; %d failed checks forgiven; checked every %s", *privateFactor, *proofGrace, *readEvery)
	g.pricing = pr
	log.Printf("pricing: %s; re-read every %s", pr, *readEvery)
	g.speed = sp
	log.Printf("speed: %s", sp)
	g.window = rolling(*window) // before Restore, which keeps the boxes inside it
	log.Printf("window: %s", g.window)
	if *events {
		g.events = startEvents(*gameName, *city)
		log.Printf("events: on, one line of JSON on stdout for each answer, delivery and charge")
	}
	guard := registerGuard(*localBrains)
	if *localBrains {
		g.client = brainClient(dialRule(true))
		log.Printf("url guard: -local-brains, loopback brains admitted; a local preview only, never a deploy")
	}

	if *hostedURL != "" {
		// The hosted service is called like any brain, so it passes the same guard.
		if err := guard(context.Background(), *hostedURL, systemLookup); err != nil {
			log.Fatalf("-hosted-url %s refused: %v", *hostedURL, err)
		}
		g.hostedURL = strings.TrimRight(*hostedURL, "/")
		log.Printf("hosted taxis: driven by %s", g.hostedURL)
	} else {
		log.Printf("hosted taxis: no -hosted-url, so they stand still")
	}

	clock := newLunchClock(lunchTime) // clock.go: the countdown to lunch on every screen
	// net.go: the bytes the referee sends, for the big screen.
	meter := newNetMeter()
	go meter.run()
	log.Printf("lunch clock: %s, host key set: %v", lunchTime.Format(time.RFC3339), *hostKey != "")

	var store Store = fileStore{*snapPath}
	if *fsProject != "" {
		store = &firestoreStore{project: *fsProject}
	}
	if !*fresh {
		s, err := store.Load()
		switch {
		case err != nil:
			log.Fatalf("snapshot: cannot read %s: %v (start with -fresh to ignore it)", store, err)
		case s != nil:
			g.Restore(*s)
			clock.restore(s.Clock)
			log.Printf("snapshot: restored %d vehicles from %s, saved %s", len(s.Vehicles), store, s.Saved.Format(time.RFC3339))
		}
	}
	save := func() {
		s := g.Snapshot()
		s.Clock = clock.saved()
		if err := store.Save(s); err != nil {
			log.Printf("snapshot: save to %s failed: %v", store, err)
		}
	}
	go func() {
		for range time.Tick(5 * time.Second) {
			save()
		}
	}()
	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, syscall.SIGINT, syscall.SIGTERM)
		<-c
		save()
		os.Exit(0)
	}()

	go g.Run(context.Background())
	go g.ids.report(time.Hour) // idtoken.go: ID token fetches per taxi URL, once an hour
	go g.runs.run(context.Background())

	mux := http.NewServeMux()
	mux.HandleFunc("POST /register", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name, URL, Code, Token string }
		if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in) != nil {
			http.Error(w, `want {"name":..., "url":..., "code":...}`, 400)
			return
		}
		if *joinCode != "" && subtle.ConstantTimeCompare([]byte(in.Code), []byte(*joinCode)) != 1 {
			http.Error(w, "wrong or missing join code", 403)
			return
		}
		in.Name = strings.TrimSpace(in.Name)
		if in.Name == "" || len([]rune(in.Name)) > 24 || badURL(in.URL, *hostSuffix) {
			http.Error(w, "name (1-24 chars) is required, and a url, if sent, must be http(s)", 400)
			return
		}
		// The big screen shows this name, so only a generated one gets there (names.go).
		if !validName(in.Name) {
			http.Error(w, "name must be one the dispatch offers: GET /name", 400)
			return
		}
		// Registration and re-point both come here: the URL guard (urlguard.go).
		if err := guard(r.Context(), in.URL, systemLookup); err != nil {
			http.Error(w, "url refused: "+err.Error(), 400)
			return
		}
		v, err := g.Register(in.Name, in.URL, in.Token)
		if errors.Is(err, errNameTaken) || errors.Is(err, errURLTaken) {
			http.Error(w, err.Error(), 409)
			return
		}
		if err != nil {
			http.Error(w, "could not register", 500)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"id": v.ID, "name": v.Name, "token": v.Token})
	})
	mux.HandleFunc("GET /name", serveName(g))
	mux.HandleFunc("POST /settings", serveSettings(g)) // settings.go: a hosted taxi's strategy, with its token
	mux.HandleFunc("POST /here", serveHere(g))         // park.go: a page has the taxi open
	mux.HandleFunc("POST /honk", serveHonk(g))         // honk.go: the owner honks a hosted taxi
	mux.HandleFunc("POST /dismiss", serveDismiss(g))   // dismiss.go: the owner takes a hosted taxi off the game
	mux.HandleFunc("GET /state", g.ServeState)
	mux.HandleFunc("GET /card", withLunch(clock, g.ServeCard))       // card.go: the phone's card for its taxi, in place of /state
	mux.HandleFunc("GET /dash", withLunch(clock, g.ServeHostedDash)) // hostdash.go: a hosted taxi's dashboard, for a laptop
	addNet(mux, meter)                                               // net.go: what the referee sends, for the big screen
	addClock(mux, clock, *hostKey)                                   // clock.go: the countdown to lunch, moved by the host only
	// clear.go: the host removes every taxi, and the snapshot is saved at once.
	mux.HandleFunc("POST /game/clear", serveClear(g, *hostKey, save))
	mux.HandleFunc("GET /config", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"mapsKey": browserKey})
	})

	// questions.go: a taxi asks; the host reads, and picks one for the big screen.
	addQuestions(mux, newQuestionBox(), g, *hostKey)
	addSite(mux, siteConfig{Game: *gameName, Start: *guideStart, Region: *eventRegion,
		Day: day.Format("2006-01-02"), UTC: day.Add(12 * time.Hour).Format("-07:00"), Starts: starts,
		Image: *stockImage, RefereeSA: *refereeSA, CreditURL: *creditURL, CreditLasts: *creditLasts, JoinCode: *joinCode,
		Speed: sp, Window: rolling(*window), Events: *events})

	log.Printf("referee on %s, game %q, city %q, speedup x%.0f, brain timeout %s, join code %v, snapshot %s",
		*addr, *gameName, *city, *speedup, *timeout, *joinCode != "", store)
	log.Fatal(http.ListenAndServe(*addr, meter.wrap(mux)))
}

// badURL refuses a brain URL the referee will not call. An empty URL is not
// refused: that taxi is hosted and needs only the join code.
func badURL(raw, hostSuffix string) bool {
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	return err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		!strings.HasSuffix(u.Hostname(), hostSuffix)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// envDuration is a duration flag's default from the environment, as the deploy
// script passes it; an unreadable value stops the referee rather than run on a guess.
func envDuration(k string, def time.Duration) time.Duration {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		log.Fatalf("%s=%q: want a duration such as 3m", k, v)
	}
	return d
}

// envFloat and envInt are a number flag's default from the environment, as the
// deploy script passes it; an unreadable value stops the referee.
func envFloat(k string, def float64) float64 {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		log.Fatalf("%s=%q: want a number such as 1.5", k, v)
	}
	return f
}

// envBool is a switch's default from the environment: 1 or 0, as the deploy script passes it.
func envBool(k string, def bool) bool {
	switch v := os.Getenv(k); v {
	case "":
		return def
	case "1":
		return true
	case "0":
		return false
	default:
		log.Fatalf("%s=%q: want 1 or 0", k, v)
		return def
	}
}

func envInt(k string, def int) int {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		log.Fatalf("%s=%q: want a whole number such as 1", k, v)
	}
	return n
}
