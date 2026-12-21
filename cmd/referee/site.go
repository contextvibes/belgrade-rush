package main

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
)

// siteConfig is what the pages cannot know by themselves: the per-session values the
// referee was started with. Game is the one place the game's name is set ("Belgrade Rush"); no page, stylesheet or script spells a name or a city out.
type siteConfig struct {
	Game      string // the game's name on the guide and the big screen
	Start     string // -guide-start: one start for the guide's clock times; wins over Starts
	Region    string // Cloud Run region the guide tells attendees to use
	Image     string // stock car image the guide tells attendees to deploy
	RefereeSA string // service account attendees grant run.viewer to
	CreditURL string // where attendees claim their cloud credit
	// CreditLasts is how long the credit lasts from its claim, in the guide's words ("8 hours");
	// empty, the guide says only that the claim page gives the end.
	CreditLasts string
	// The guided starts (-event-starts), clock times on Day ("2027-03-06") at UTC ("+01:00"),
	// the session's zone's offset on that day. The guide's agenda gets a column a start.
	Day, UTC, Starts string
	// The three switches, as this referee runs them: the guide says what is on, and no more.
	Speed  speedRule // speed.go
	Window rolling   // rolling.go
	Events bool      // events.go
	// JoinCode is the room's code. With one set, the big screen opens only with it in its
	// address (/?code=...). It is compared here and written nowhere: not into config.js, not
	// into a page, not into a log line. The big screen reads it from its own address.
	JoinCode string
}

// js is the script the pages load as config.js: window.RUSH, holding every value that is set.
func (c siteConfig) js() []byte {
	cfg := map[string]string{"game": c.Game}
	for k, v := range map[string]string{"start": c.Start, "region": c.Region,
		"image": c.Image, "refereeSa": c.RefereeSA, "creditUrl": c.CreditURL, "creditLasts": c.CreditLasts} {
		if v != "" {
			cfg[k] = v
		}
	}
	if c.Starts != "" {
		cfg["starts"], cfg["day"], cfg["utc"] = c.Starts, c.Day, c.UTC
	}
	if c.Speed.On {
		cfg["speed"], cfg["speedFloor"] = c.Speed.formula(), fmt.Sprint(speedFloor)
	}
	if c.Window != 0 {
		cfg["window"] = fmt.Sprint(int(c.Window))
	}
	if c.Events {
		cfg["events"] = "on"
	}
	b, _ := json.Marshal(cfg)
	return append(append([]byte("window.RUSH = "), b...), ";\n"...)
}

// addSite serves the embedded pages: the big screen at / (behind the join code, when one is set), the guide at /workshop/, the
// style page at /style/, the join page at /join, the phone view at /watch, and config.js
// beside the guide.
func addSite(mux *http.ServeMux, c siteConfig) {
	mux.HandleFunc("GET /workshop/config.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(c.js())
	})
	web, _ := fs.Sub(webFS, "web")
	// The join page. /join is what the QR code carries, with the room's code in the query
	// (/join?code=...): served in place, because the file server would redirect it to /join/.
	page, _ := fs.ReadFile(web, "join/index.html")
	mux.HandleFunc("GET /join", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(page)
	})
	// The laptop's way in with the room's code: the big screen shows
	// <host>/w/<join code>, typed once, and web/w/index.html keeps the code in the browser for the
	// guide's join page (04-join.html) and goes on to the guide. The page is the same bytes for any code: the referee
	// checks nothing here, opens nothing, and writes the code nowhere. /register checks it, as before.
	wpage, _ := fs.ReadFile(web, "w/index.html")
	mux.HandleFunc("GET /w/{code}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Write(wpage)
	})
	// The phone view, at /watch itself for the same reason: a link from the join page or a
	// message should not cost a redirect on a phone's connection.
	watch, _ := fs.ReadFile(web, "watch/index.html")
	mux.HandleFunc("GET /watch", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(watch)
	})
	// The big screen shows the room's code and its QR code, so with a join code set it opens
	// only with that code in its address: /?code=<the join code>. Anything else lands on the
	// guide. 302 and no-store: no browser and no cache remembers the answer either way, so a
	// visitor who is given the code later gets the page. The compare takes the same time
	// whatever the guess. Without a join code the file server below serves / as before.
	// Good enough, not a lock: /state, /watch, /join and the guide stay open.
	if c.JoinCode != "" {
		screen, _ := fs.ReadFile(web, "index.html")
		gate := func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("code")), []byte(c.JoinCode)) != 1 {
				http.Redirect(w, r, "/workshop/", http.StatusFound)
				return
			}
			// The address holds the code. Another host, Google Maps among them, is sent the
			// origin alone, never the query: every current browser's default, said here so it
			// does not rest on a default.
			w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(screen)
		}
		mux.HandleFunc("GET /{$}", gate)
		mux.HandleFunc("GET /index.html", gate)
	}
	files := http.FileServer(http.FS(web))
	// The icons: the same files all day, so a browser keeps them a
	// day and does not ask again on every page.
	icons := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		files.ServeHTTP(w, r)
	}
	mux.HandleFunc("GET /icons/", icons)
	mux.HandleFunc("GET /horns/", icons) // the recorded horns (web/horns/*.m4a), the same all day
	mux.HandleFunc("GET /favicon.ico", icons)
	mux.Handle("GET /", files)
}
