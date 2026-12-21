package main

// The lunch clock: every screen the room sees counts down to lunch,
// "NN min to lunch".
//
// It is a label and nothing more: lunch ends no game, stops no taxi and changes no score. There is nothing to start: it counts whenever a page is open.
//
// The referee holds the lunch time, so every screen shows the same minutes. It sends the seconds
// left by its own clock, never the time alone, so a phone whose clock or zone is wrong still counts
// right: a page counts down from its read, not from its own wall clock. The lunch time is a
// setting (-lunch, -event-day, -event-zone; lunchAt below); the snapshot carries a moved time
// over a restart, as long as the setting is the same.
//
// The host moves it five minutes at a time, or back to the set time. The host is whoever holds the
// host key (-host-key, RUSH_HOST_KEY); with no host key set, nobody can move it. The pages read
// the key from their address's fragment (#host=...), which a browser never sends, and send it in
// a header, never in a URL.
//
// It reaches the pages through reads they already make: GET /clock on the big screen and /watch,
// and the X-Lunch-In header on /card (the join page with a taxi) and /dash (the hosted dashboard).

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // -event-zone names a zone; the image may carry no zone files
)

// defaultLunchClock is -lunch's default: a clock time on the session's day.
const defaultLunchClock = "12:30"

const (
	lunchStep  = 5 * time.Minute
	lunchReach = 30 * 24 * time.Hour // a move that takes lunch further than this from the set time is refused
)

var clockTime = regexp.MustCompile(`^([01]?\d|2[0-3]):([0-5]\d)$`)

// eventDay is the session's day in zone: day ("2027-03-06") when given, else now's date there.
func eventDay(day string, zone *time.Location, now time.Time) (time.Time, error) {
	if day == "" {
		y, m, d := now.In(zone).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, zone), nil
	}
	t, err := time.ParseInLocation("2006-01-02", day, zone)
	if err != nil {
		return time.Time{}, fmt.Errorf("the day is YYYY-MM-DD, not %q", day)
	}
	return t, nil
}

// lunchAt reads the -lunch setting: a clock time ("12:30") on the session's day in zone, or a
// whole time with its offset ("2027-03-06T12:30:00+01:00"). It gives the time in UTC, as GET
// /clock sends it.
func lunchAt(lunch, day string, zone *time.Location, now time.Time) (time.Time, error) {
	if m := clockTime.FindStringSubmatch(lunch); m != nil {
		d, err := eventDay(day, zone, now)
		if err != nil {
			return time.Time{}, err
		}
		h, _ := strconv.Atoi(m[1])
		min, _ := strconv.Atoi(m[2])
		return time.Date(d.Year(), d.Month(), d.Day(), h, min, 0, 0, zone).UTC(), nil
	}
	t, err := time.Parse(time.RFC3339, lunch)
	if err != nil {
		return time.Time{}, fmt.Errorf("lunch is a clock time such as 12:30 or a time such as 2027-03-06T12:30:00+01:00, not %q", lunch)
	}
	return t.UTC(), nil
}

// startTimes reads -event-starts: one or more clock times, apart by spaces or commas ("12:00",
// "11:00 14:00"), and gives them comma-separated, as config.js carries them.
func startTimes(s string) (string, error) {
	ts := strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' })
	for _, t := range ts {
		if !clockTime.MatchString(t) || len(t) != 5 {
			return "", fmt.Errorf("the starts are clock times such as 12:00 or \"11:00 14:00\", not %q", s)
		}
	}
	return strings.Join(ts, ","), nil
}

type lunchClock struct {
	mu   sync.Mutex
	base time.Time // the set time: where reset puts lunch, and the middle of the moves' reach
	at   time.Time
	now  func() time.Time
}

func newLunchClock(base time.Time) *lunchClock {
	return &lunchClock{base: base, at: base, now: time.Now}
}

// clockView is what GET /clock answers. Left is the seconds to lunch by the referee's clock,
// below zero once lunch has come; a page counts from its own read.
type clockView struct {
	Lunch time.Time `json:"lunch"`
	Left  float64   `json:"left"`
}

func (c *lunchClock) view() clockView {
	c.mu.Lock()
	defer c.mu.Unlock()
	return clockView{Lunch: c.at, Left: c.at.Sub(c.now()).Seconds()}
}

// left is the seconds to lunch, rounded to a tenth, for the X-Lunch-In header.
func (c *lunchClock) left() string {
	return strconv.FormatFloat(c.view().Left, 'f', 1, 64)
}

// move puts lunch d later (earlier when d is negative). A move that takes it more than
// lunchReach from the set time is refused, and lunch stays where it was. The reach is from the
// set time, not from now, so a set time long past or far ahead can still be moved.
func (c *lunchClock) move(d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	at := c.at.Add(d)
	if gap := at.Sub(c.base); gap > lunchReach || gap < -lunchReach {
		return fmt.Errorf("lunch would be %s from the set time; it stays at %s", gap.Round(time.Minute), c.at.Format(time.RFC3339))
	}
	c.at = at
	return nil
}

func (c *lunchClock) reset() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.base
	return nil
}

// savedClock is the lunch time in the snapshot, with the set time it was moved from. A
// snapshot from another setting, or one without the set time, is ignored: lunch is the set time.
type savedClock struct {
	Lunch time.Time `json:"lunch,omitempty"`
	Base  time.Time `json:"base,omitempty"`
}

func (c *lunchClock) saved() *savedClock {
	c.mu.Lock()
	defer c.mu.Unlock()
	return &savedClock{Lunch: c.at, Base: c.base}
}

func (c *lunchClock) restore(s *savedClock) {
	if s == nil || s.Lunch.IsZero() || !s.Base.Equal(c.base) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = s.Lunch
}

// withLunch adds the X-Lunch-In header to h's answers: how /card and /dash carry the clock.
func withLunch(c *lunchClock, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Lunch-In", c.left())
		h(w, r)
	}
}

// addClock serves GET /clock to every page, and POST /clock/earlier, /clock/later and
// /clock/reset to the host.
func addClock(mux *http.ServeMux, c *lunchClock, hostKey string) {
	mux.HandleFunc("GET /clock", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(c.view())
	})
	host := func(move func() error) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if hostKey == "" {
				http.Error(w, "this dispatch has no host key (-host-key), so nobody can move lunch", 403)
				return
			}
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Host-Key")), []byte(hostKey)) != 1 {
				http.Error(w, "wrong or missing host key", 403)
				return
			}
			if err := move(); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			json.NewEncoder(w).Encode(c.view())
		}
	}
	mux.HandleFunc("POST /clock/earlier", host(func() error { return c.move(-lunchStep) }))
	mux.HandleFunc("POST /clock/later", host(func() error { return c.move(lunchStep) }))
	mux.HandleFunc("POST /clock/reset", host(c.reset))
}
