package main

// Questions from the room. In a workshop questions are hard to get; this gives a taxi holder a
// low-threshold way to ask, and the host a way to put them on the big screen. Anyone with a taxi
// may ask, and the taxi's name is shown; the host picks from a list. Whether the host dismisses a
// question or adds it to the main screen, it is removed from the host's list.
//
// The host reads first. A question goes to an inbox only the host key can read; nothing a
// participant types reaches the big screen until the host adds it. Add moves it from the inbox to
// the end of the queue; Dismiss drops it for good. The big screen shows the queue: the first added
// large, the rest small beneath it. Done takes one off the queue (the host's phone offers it on the
// first), and the next moves up.
//
//	POST /ask                {"name","token","text"}: a taxi asks; the token proves the taxi
//	GET  /questions          the inbox and the queue, with the host key (X-Host-Key)
//	POST /questions/add      {"id"}: inbox to the end of the queue, with the host key
//	POST /questions/dismiss  {"id"}: out of the inbox, gone, with the host key
//	POST /questions/done     {"id"}: off the queue, with the host key
//	GET  /question           the queue for the big screen: the first one's fields, and "next"
//
// The limits: one question per taxi per askEvery, at most askMax characters, the newest
// keepQuestions kept in the inbox, the oldest dropped, and at most queueMax on the queue. The
// taxi's name is the referee's own record of it, never a name the page sends back.
//
// In memory only: the snapshot does not carry questions, so a referee restart drops the inbox and
// the queue. The big screen then shows no question, which is the safe side.
//
// Nothing here is on the per-turn path: no tick, no /state, no call to the hosted service. The
// big screen reads GET /question every 3 s (question.js): a few hundred bytes at most, one screen.
// The host's inbox is read by the host's own device only.

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	askEvery      = time.Minute // least time between two questions of one taxi
	askMax        = 200         // characters (runes) in a question, after trimming
	keepQuestions = 100         // questions kept in the inbox; past it the oldest is dropped
	queueMax      = 20          // questions on the big screen's queue at most
)

type question struct {
	ID   int       `json:"id"`
	Taxi string    `json:"taxi"`
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

type questionBox struct {
	mu    sync.Mutex
	list  []question           // the inbox, oldest first, at most keepQuestions
	queue []question           // the big screen's, first added first, at most queueMax
	last  map[string]time.Time // each taxi's last question taken
	next  int
	now   func() time.Time
}

func newQuestionBox() *questionBox {
	return &questionBox{last: map[string]time.Time{}, now: time.Now}
}

var (
	errAskEmpty   = errors.New("a question needs some words")
	errAskTooLong = fmt.Errorf("a question is at most %d characters", askMax)
	errNoQuestion = errors.New("no such question: it may have been dropped as the oldest, or taken already")
	errQueueFull  = fmt.Errorf("the big screen holds %d questions: mark one done first", queueMax)
)

// errAskSoon says how long until the taxi may ask again.
type errAskSoon struct{ wait time.Duration }

func (e errAskSoon) Error() string {
	return fmt.Sprintf("one question a minute: try again in %d s", e.secs())
}

func (e errAskSoon) secs() int { return int(math.Ceil(e.wait.Seconds())) }

// cleanQuestion trims the text and turns every control character (a new line among them) into a
// space, so a question is one line of plain text. It is never markup: every page sets it as text.
func cleanQuestion(s string) (string, error) {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s))
	switch {
	case s == "":
		return "", errAskEmpty
	case len([]rune(s)) > askMax:
		return "", errAskTooLong
	}
	return s, nil
}

// add takes a question from the taxi named taxi. The caller has checked the taxi's token.
func (b *questionBox) add(taxi, text string) (question, error) {
	text, err := cleanQuestion(text)
	if err != nil {
		return question{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	if at, ok := b.last[taxi]; ok {
		if wait := askEvery - now.Sub(at); wait > 0 {
			return question{}, errAskSoon{wait}
		}
	}
	b.next++
	q := question{ID: b.next, Taxi: taxi, Text: text, At: now}
	b.list = append(b.list, q)
	if len(b.list) > keepQuestions {
		b.list = append([]question(nil), b.list[len(b.list)-keepQuestions:]...)
	}
	b.last[taxi] = now
	return q, nil
}

type questionList struct {
	Questions []question `json:"questions"` // the inbox, newest first
	Queue     []question `json:"queue"`     // on the big screen, first added first
}

func (b *questionBox) all() questionList {
	b.mu.Lock()
	defer b.mu.Unlock()
	l := questionList{Questions: make([]question, 0, len(b.list)), Queue: append([]question{}, b.queue...)}
	for i := len(b.list) - 1; i >= 0; i-- {
		l.Questions = append(l.Questions, b.list[i])
	}
	return l
}

// cut takes the question with that id out of qs: the question, the rest, and whether it was there.
func cut(qs []question, id int) (question, []question, bool) {
	for i, q := range qs {
		if q.ID == id {
			return q, append(qs[:i:i], qs[i+1:]...), true
		}
	}
	return question{}, qs, false
}

// queueAdd moves a question from the inbox to the end of the queue.
func (b *questionBox) queueAdd(id int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.queue) >= queueMax {
		return errQueueFull
	}
	q, rest, ok := cut(b.list, id)
	if !ok {
		return errNoQuestion
	}
	b.list, b.queue = rest, append(b.queue, q)
	return nil
}

// dismiss drops a question from the inbox for good.
func (b *questionBox) dismiss(id int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, rest, ok := cut(b.list, id)
	if !ok {
		return errNoQuestion
	}
	b.list = rest
	return nil
}

// done takes a question off the queue; the next moves up.
func (b *questionBox) done(id int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, rest, ok := cut(b.queue, id)
	if !ok {
		return errNoQuestion
	}
	b.queue = rest
	return nil
}

// shownQuestion is one question as the big screen reads it, without its time.
type shownQuestion struct {
	ID   int    `json:"id"`
	Taxi string `json:"taxi"`
	Text string `json:"text"`
}

// onScreen is what GET /question gives: the first on the queue at the top level, as the one picked
// question was before the queue, and the rest in next. {} when the queue is empty.
type onScreen struct {
	ID   int             `json:"id,omitempty"`
	Taxi string          `json:"taxi,omitempty"`
	Text string          `json:"text,omitempty"`
	Next []shownQuestion `json:"next,omitempty"`
}

func (b *questionBox) onScreen() onScreen {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.queue) == 0 {
		return onScreen{}
	}
	q := b.queue[0]
	s := onScreen{ID: q.ID, Taxi: q.Taxi, Text: q.Text}
	for _, n := range b.queue[1:] {
		s.Next = append(s.Next, shownQuestion{ID: n.ID, Taxi: n.Taxi, Text: n.Text})
	}
	return s
}

// taxiName gives the referee's own name of the taxi with that name and token. A wrong token or
// an unknown name is errBadToken. Any taxi asks, hosted or with its own URL.
func (g *Game) taxiName(name, token string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	v := g.vehicles[name]
	if v == nil || subtle.ConstantTimeCompare([]byte(token), []byte(v.Token)) != 1 {
		return "", errBadToken
	}
	return v.Name, nil
}

// addQuestions serves the six routes above. With no host key set, nobody reads or picks.
func addQuestions(mux *http.ServeMux, b *questionBox, g *Game, hostKey string) {
	asJSON := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(v)
	}
	host := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if hostKey == "" {
				http.Error(w, "this dispatch has no host key (-host-key), so nobody reads the questions", 403)
				return
			}
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Host-Key")), []byte(hostKey)) != 1 {
				http.Error(w, "wrong or missing host key", 403)
				return
			}
			h(w, r)
		}
	}

	mux.HandleFunc("POST /ask", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name  string `json:"name"`
			Token string `json:"token"`
			Text  string `json:"text"`
		}
		dec := json.NewDecoder(io.LimitReader(r.Body, 4096))
		dec.DisallowUnknownFields()
		if dec.Decode(&in) != nil || dec.More() || in.Name == "" || in.Token == "" {
			http.Error(w, `want {"name":..., "token":..., "text":...} and nothing else`, 400)
			return
		}
		taxi, err := g.taxiName(in.Name, in.Token)
		if err != nil {
			http.Error(w, err.Error(), 403)
			return
		}
		q, err := b.add(taxi, in.Text)
		var soon errAskSoon
		switch {
		case errors.As(err, &soon):
			w.Header().Set("Retry-After", fmt.Sprint(soon.secs()))
			http.Error(w, err.Error(), http.StatusTooManyRequests)
			return
		case err != nil:
			http.Error(w, err.Error(), 400)
			return
		}
		asJSON(w, map[string]int{"id": q.ID})
	})
	mux.HandleFunc("GET /questions", host(func(w http.ResponseWriter, r *http.Request) {
		asJSON(w, b.all())
	}))
	for path, move := range map[string]func(int) error{
		"/questions/add": b.queueAdd, "/questions/dismiss": b.dismiss, "/questions/done": b.done,
	} {
		mux.HandleFunc("POST "+path, host(func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				ID int `json:"id"`
			}
			if json.NewDecoder(io.LimitReader(r.Body, 256)).Decode(&in) != nil || in.ID <= 0 {
				http.Error(w, `want {"id":...}`, 400)
				return
			}
			switch err := move(in.ID); {
			case errors.Is(err, errQueueFull):
				http.Error(w, err.Error(), http.StatusConflict)
				return
			case err != nil:
				http.Error(w, err.Error(), 404)
				return
			}
			asJSON(w, b.all())
		}))
	}
	mux.HandleFunc("GET /question", func(w http.ResponseWriter, r *http.Request) {
		asJSON(w, b.onScreen())
	})
}
