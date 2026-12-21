package main

// The event log: with -events on, one JSON object a line on
// stdout for each answer, delivery and running-cost charge, for a look in BigQuery after the
// event. Off by default, and then nothing here runs. docs/hosting.md § The event log has the schema.
//
// Cloud Run makes a structured entry of each line: "built-in agents parse single-line JSON
// written to stdout or stderr into the jsonPayload field", and "time or timestamp [...] Sets the
// LogEntry.timestamp field" (https://docs.cloud.google.com/logging/docs/structured-logging,
// "Last updated 2026-12-03 UTC", read that day).
//
// A line never names an address, a token, a key, the join code or a person. Each field is a
// number, a flag, a word from a list in this code (a landmark, a region of the table in
// regions.go, a generated name of names.go), or the -game and -city the deploy was given. No
// error text and nothing a brain sent goes in as it came.
//
// The game never waits for the log. Under the game's lock an event is only put into a bounded
// buffer; one goroutine makes the JSON and writes it. A full buffer drops the event and counts it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	// eventSchema is raised when a field changes its meaning or goes. A field that is only
	// added, such as one more factor on a delivery, keeps the version.
	eventSchema = 1
	eventBuffer = 8192 // events held while the writer is slow
	eventReport = time.Minute
)

// event is one line. A pointer or omitempty field is there only for the types that have it.
type event struct {
	Schema  int       `json:"schema"`
	Type    string    `json:"type"` // answer, delivery, charge
	Time    time.Time `json:"time"` // Cloud Logging moves it to the entry's timestamp
	Game    string    `json:"game"`
	City    string    `json:"city"`
	Taxi    string    `json:"taxi"`             // the generated name; the id when it is not one
	Class   string    `json:"class"`            // hosted, or own_url: stock and own code look the same here
	Region  string    `json:"region,omitempty"` // of a deterministic Cloud Run URL, when the table has it
	Private bool      `json:"private"`          // proven private now (proof.go)
	Score   int       `json:"score"`            // after the event

	*answerEvent
	*deliveryEvent
	*chargeEvent
}

type answerEvent struct {
	AnswerMs   float64 `json:"answer_ms"`
	SmoothedMs float64 `json:"smoothed_ms"` // the board's ms, after this answer
	OK         bool    `json:"ok"`
	Missed     string  `json:"missed,omitempty"` // timeout, no_answer, http_<status>, not_json
	Move       string  `json:"move,omitempty"`   // pickup, goto, wait, other: what it asked for
	At         string  `json:"at"`               // the landmark it stood at
	To         string  `json:"to,omitempty"`     // where it goes; absent: it stays
}

type deliveryEvent struct {
	From          string  `json:"from"`
	Dest          string  `json:"dest"`
	Fare          int     `json:"fare"`           // before the factors
	Paid          int     `json:"paid"`           // what it added to the score
	PrivateFactor float64 `json:"private_factor"` // 1 unless proven private
	SpeedFactor   float64 `json:"speed_factor"`   // speed.go; 1 while that rule is off
	OverCeiling   bool    `json:"over_ceiling"`   // then it paid 0
}

type chargeEvent struct {
	Points    int     `json:"points"`  // taken from the score, which stops at zero
	PerMin    float64 `json:"per_min"` // the price
	VCPU      float64 `json:"vcpu"`
	GiB       float64 `json:"gib"`
	Instances int     `json:"instances"`
	Band      string  `json:"band"`
	Readable  bool    `json:"readable"` // false: priced as if at the ceiling
	Over      bool    `json:"over"`
}

type eventLog struct {
	game, city string
	ch         chan event
	written    atomic.Uint64
	lost       atomic.Uint64 // the buffer was full, or the write failed
}

func newEventLog(game, city string, size int) *eventLog {
	return &eventLog{game: game, city: city, ch: make(chan event, size)}
}

// startEvents is -events: the log on stdout, and the count of lost lines in the log of today.
func startEvents(game, city string) *eventLog {
	// Without this, a write to a closed stdout ends the process (os/signal, § SIGPIPE).
	signal.Ignore(syscall.SIGPIPE)
	l := newEventLog(game, city, eventBuffer)
	go l.run(os.Stdout)
	go func() {
		for range time.Tick(eventReport) {
			log.Print(l.report())
		}
	}()
	return l
}

// add never waits: a full buffer drops e.
func (l *eventLog) add(e event) {
	select {
	case l.ch <- e:
	default:
		l.lost.Add(1)
	}
}

func (l *eventLog) run(w io.Writer) {
	for e := range l.ch {
		b, err := json.Marshal(e)
		if err == nil {
			_, err = w.Write(append(b, '\n'))
		}
		if err != nil {
			l.lost.Add(1)
			continue
		}
		l.written.Add(1)
	}
}

func (l *eventLog) report() string {
	return fmt.Sprintf("events: %d lines written, %d lost, %d waiting", l.written.Load(), l.lost.Load(), len(l.ch))
}

// about is an event with the common fields of v. Called under g.mu.
func (l *eventLog) about(typ string, v *Vehicle) event {
	e := event{Schema: eventSchema, Type: typ, Time: time.Now().UTC(), Game: l.game, City: l.city,
		Taxi: v.ID, Class: "own_url", Region: eventRegion(v.URL), Private: v.proven, Score: v.Score}
	if validName(v.Name) {
		e.Taxi = v.Name
	}
	if v.Class == classHosted {
		e.Class = classHosted
	}
	return e
}

// eventRegion is the Cloud Run region a URL names, "" when the table does not have it: the
// label of a URL is text an attendee chose.
func eventRegion(url string) string {
	name, ok := runServiceName(url)
	if !ok {
		return ""
	}
	r, _ := lookupRegion(regionOf(name))
	return r.Region
}

// logAnswer is called under g.mu, once an answer has been applied; at is where v stood.
func (g *Game) logAnswer(v *Vehicle, url string, ms float64, missed string, mv *MoveResp, at string) {
	if g.events == nil {
		return
	}
	e := g.events.about("answer", v)
	if v.Class != classHosted && url != v.URL {
		e.Region, e.Private = "", false // re-pointed during the ask: not the new URL's answer
	}
	a := &answerEvent{AnswerMs: round2(ms), SmoothedMs: round2(v.LatencyMs), OK: missed == "", Missed: missed, At: at, To: v.To}
	if a.OK {
		a.Move = "other"
		switch mv.Action {
		case "pickup", "goto", "wait":
			a.Move = mv.Action
		}
	}
	e.answerEvent = a
	g.events.add(e)
}

// missedWhy says in a word why an ask got no valid answer, "" when it did.
func missedWhy(ctx context.Context, ok bool, status int) string {
	switch {
	case ok:
		return ""
	case status != 0 && status != 200:
		return fmt.Sprintf("http_%d", status)
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return "timeout"
	case status == 0:
		return "no_answer"
	}
	return "not_json"
}

// logDelivery is called under g.mu, with the passenger still on board; paid is what the score gained.
func (g *Game) logDelivery(v *Vehicle, paid int) {
	if g.events == nil {
		return
	}
	e := g.events.about("delivery", v)
	p := v.Carrying
	d := &deliveryEvent{From: p.From, Dest: p.To, Fare: p.Fare, Paid: paid, PrivateFactor: 1,
		SpeedFactor: g.speed.factor(v.LatencyMs), OverCeiling: !g.earns(v)}
	if v.proven {
		d.PrivateFactor = g.privateFactor
	}
	e.deliveryEvent = d
	g.events.add(e)
}

// logCharge is called under g.mu, after one minute's running cost; points is what the score lost.
func (g *Game) logCharge(v *Vehicle, points int) {
	if g.events == nil {
		return
	}
	e, s := g.events.about("charge", v), v.price
	e.chargeEvent = &chargeEvent{Points: points, PerMin: round2(s.PerMin), VCPU: round2(s.VCPU), GiB: round2(s.GiB),
		Instances: s.Instances, Band: s.Band.String(), Readable: s.Readable, Over: s.Over}
	g.events.add(e)
}
