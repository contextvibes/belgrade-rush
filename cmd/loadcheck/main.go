// loadcheck stands in for a room of attendees against a local referee:
// stock cars on their own ports, hosted taxis that keep their page open, phones polling /watch's
// /state, and the big screen. It also samples the referee's and the hosted service's memory and CPU.
// It never calls a deployed service: -referee must be a loopback URL.
//
//	go run ./cmd/loadcheck -referee http://127.0.0.1:18080 -code load -own 48 -hosted 72 \
//	  -pids <referee pid>,<hosted pid> -out <dir> -for 45m
//
// cmd/loadcheck/run.sh starts the referee and the hosted service and runs this; its header says how.
//
// What a stock car is here: brain.Car(brain.Greedy), the handler cmd/car serves, one listener a car.
// A "bad" car answers 503 to every ask (as a broken deploy does); a "slow" car answers
// after -slow-wait, past the referee's timeout, so each ask holds a goroutine and a connection.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/contextvibes/belgrade-rush/internal/brain"
)

type taxi struct{ name, token, url string }

func main() {
	referee := flag.String("referee", "http://127.0.0.1:18080", "the local referee; a loopback URL only")
	code := flag.String("code", "load", "the referee's join code")
	own := flag.Int("own", 48, "taxis with their own URL, stock cars, bad and slow ones included")
	bad := flag.Int("bad", 4, "of -own: cars that answer 503 to every ask")
	slow := flag.Int("slow", 2, "of -own: cars that answer after -slow-wait")
	slowWait := flag.Duration("slow-wait", 1200*time.Millisecond, "how long a slow car takes")
	hosted := flag.Int("hosted", 72, "hosted taxis, registered with no URL")
	phones := flag.Int("phones", -1, "pages polling /state every -phone-every, as /watch does; -1: one per taxi")
	phoneEvery := flag.Duration("phone-every", 1500*time.Millisecond, "watch.js POLL")
	boards := flag.Int("boards", 1, "big screens polling every -board-every")
	boardEvery := flag.Duration("board-every", 500*time.Millisecond, "the big screen's poll")
	clockEvery := flag.Duration("clock-every", 3*time.Second, "clock.js READ: each page's /clock read; 0: none (a referee from before the clock)")
	hereEvery := flag.Duration("here-every", time.Minute, "hosted.js EVERY: each hosted taxi's page signal")
	ramp := flag.Duration("ramp", 5*time.Minute, "taxis join spread over this long")
	carPort := flag.Int("car-port", 19100, "the first stock car's port; one port a car")
	pids := flag.String("pids", "", "comma-separated name=pid to sample, e.g. referee=123,hosted=456")
	sampleEvery := flag.Duration("sample-every", 10*time.Second, "how often memory and CPU are read")
	dur := flag.Duration("for", 45*time.Minute, "how long to run after the first join")
	out := flag.String("out", ".", "where polls.csv and procs.csv go")
	flag.Parse()

	if u, err := url.Parse(*referee); err != nil || !loopback(u.Hostname()) {
		log.Fatalf("-referee %q: a loopback URL only; this harness never loads a deployed service", *referee)
	}
	if *bad+*slow > *own {
		log.Fatalf("-bad %d and -slow %d are part of -own %d", *bad, *slow, *own)
	}
	if *phones < 0 {
		*phones = *own + *hosted
	}
	os.MkdirAll(*out, 0o755)

	// The stock cars, each on its own port, as each is its own Cloud Run service on the day.
	urls := make([]string, *own)
	for i := 0; i < *own; i++ {
		var h http.Handler = brain.Car(brain.Greedy)
		switch {
		case i < *bad:
			h = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "unavailable", 503) })
		case i < *bad+*slow:
			car, wait := h, *slowWait
			h = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(wait); car.ServeHTTP(w, r) })
		}
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *carPort+i))
		if err != nil {
			log.Fatalf("car %d: %v", i, err)
		}
		go http.Serve(ln, h)
		urls[i] = fmt.Sprintf("http://127.0.0.1:%d", *carPort+i)
	}
	log.Printf("cars: %d own (%d bad, %d slow) on ports %d-%d; %d hosted; %d phones every %s; %d board(s) every %s",
		*own, *bad, *slow, *carPort, *carPort+*own-1, *hosted, *phones, *phoneEvery, *boards, *boardEvery)

	start := time.Now()
	stop := start.Add(*ramp + *dur)
	pl := newPollLog(filepath.Join(*out, "polls.csv"))
	tf, err := os.Create(filepath.Join(*out, "taxis.csv"))
	if err != nil {
		log.Fatal(err)
	}
	defer tf.Close()
	fmt.Fprintln(tf, "name,kind,joined_utc")
	defer pl.close()
	go sample(*pids, *sampleEvery, filepath.Join(*out, "procs.csv"), stop)

	// Joins: own and hosted interleaved, spread evenly over the ramp. Each joining taxi brings its
	// phone; phones beyond the taxi count join at the end of the ramp; the big screen is there from the start.
	n := *own + *hosted
	for b := 0; b < *boards; b++ {
		go poller(*referee, "board", *boardEvery, stop, pl)
		go clockPoller(*referee, "board-clock", *clockEvery, stop, pl)
	}
	var wg sync.WaitGroup
	var joined atomic.Int64
	for i := 0; i < n; i++ {
		at := start.Add(time.Duration(float64(*ramp) * float64(i) / float64(n)))
		time.Sleep(time.Until(at))
		u := ""
		// The i-th taxi is own when the running share of own taxis falls behind; this interleaves them.
		if int64(*own)*int64(i+1)/int64(n) > int64(*own)*int64(i)/int64(n) {
			u = urls[int64(*own)*int64(i)/int64(n)]
		}
		t, err := register(*referee, *code, u)
		if err != nil {
			log.Fatalf("register %d: %v", i, err)
		}
		joined.Add(1)
		fmt.Fprintf(tf, "%s,%s,%s\n", t.name, kindOf(u, urls, *bad, *slow), time.Now().UTC().Format(time.RFC3339))
		if u == "" {
			wg.Add(1)
			go func() { defer wg.Done(); keepHere(*referee, t, *hereEvery, stop) }()
		}
		if i < *phones {
			go poller(*referee, "phone", *phoneEvery, stop, pl)
			go clockPoller(*referee, "phone-clock", *clockEvery, stop, pl)
		}
	}
	for i := n; i < *phones; i++ {
		go poller(*referee, "phone", *phoneEvery, stop, pl)
		go clockPoller(*referee, "phone-clock", *clockEvery, stop, pl)
	}
	log.Printf("joined %d taxis in %s; running until %s", joined.Load(), time.Since(start).Round(time.Second), stop.UTC().Format(time.RFC3339))
	time.Sleep(time.Until(stop))
	pl.flush()
	log.Printf("done at %s", time.Now().UTC().Format(time.RFC3339))
}

// kindOf names what a taxi is in taxis.csv: hosted, stock, bad or slow.
func kindOf(u string, urls []string, bad, slow int) string {
	if u == "" {
		return "hosted"
	}
	for i, x := range urls {
		if x == u {
			switch {
			case i < bad:
				return "bad"
			case i < bad+slow:
				return "slow"
			}
		}
	}
	return "stock"
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// DisableCompression: Go's client would otherwise ask for gzip itself and hand back the body
// already decompressed, so the poll log would count bytes no wire carried. The polls send the
// header a browser sends and count the body as it arrives (pollPath).
var client = &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 1000, DisableCompression: true}}

// register asks for a generated name and joins with it, as /join does.
func register(referee, code, carURL string) (taxi, error) {
	for try := 0; try < 20; try++ {
		resp, err := client.Get(referee + "/name")
		if err != nil {
			time.Sleep(500 * time.Millisecond)
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64))
		resp.Body.Close()
		name := string(b)
		body, _ := json.Marshal(map[string]string{"name": name, "url": carURL, "code": code})
		resp, err = client.Post(referee+"/register", "application/json", bytes.NewReader(body))
		if err != nil {
			return taxi{}, err
		}
		var got struct{ Token string }
		json.NewDecoder(resp.Body).Decode(&got)
		resp.Body.Close()
		switch resp.StatusCode {
		case 200:
			return taxi{name, got.Token, carURL}, nil
		case 409: // a name another join took a moment ago: ask for another
			continue
		default:
			return taxi{}, fmt.Errorf("POST /register: %s", resp.Status)
		}
	}
	return taxi{}, fmt.Errorf("no free name after 20 tries")
}

// keepHere is hosted.js keepHere: the signal at once, then every -here-every.
func keepHere(referee string, t taxi, every time.Duration, stop time.Time) {
	body, _ := json.Marshal(map[string]string{"name": t.name, "token": t.token})
	for time.Now().Before(stop) {
		if resp, err := client.Post(referee+"/here", "application/json", bytes.NewReader(body)); err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
		time.Sleep(every)
	}
}

// poller reads /state every period after the last read ended, as watch.js does (setTimeout after
// the answer), so a slow referee slows its pollers, as on the day.
func poller(referee, kind string, every time.Duration, stop time.Time, pl *pollLog) {
	pollPath(referee+"/state", kind, every, stop, pl)
}

func pollPath(u, kind string, every time.Duration, stop time.Time, pl *pollLog) {
	time.Sleep(time.Duration(time.Now().UnixNano() % int64(every))) // pages do not open in step
	for time.Now().Before(stop) {
		t0 := time.Now()
		status, size := 0, int64(0)
		req, _ := http.NewRequest("GET", u, nil)
		req.Header.Set("Accept-Encoding", "gzip, deflate, br") // what a browser sends
		resp, err := client.Do(req)
		if err == nil {
			status = resp.StatusCode
			size, _ = io.Copy(io.Discard, resp.Body) // the encoded body: bytes on the wire
			resp.Body.Close()
		}
		pl.add(kind, t0, time.Since(t0), status, size)
		time.Sleep(every)
	}
}

// clockPoller is clock.js's read of GET /clock, on /watch and the big screen alike.
func clockPoller(referee, kind string, every time.Duration, stop time.Time, pl *pollLog) {
	if every <= 0 {
		return
	}
	pollPath(referee+"/clock", kind, every, stop, pl)
}

// pollLog keeps one row a minute a kind: reads, failures, bytes, and the read times' quantiles.
type pollLog struct {
	mu   sync.Mutex
	f    *os.File
	min  time.Time
	rows map[string]*pollMin
}

type pollMin struct {
	ms          []float64
	fail, bytes int64
}

func newPollLog(path string) *pollLog {
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Fprintln(f, "minute_utc,kind,reads,failed,mb,p50_ms,p95_ms,p99_ms,max_ms")
	return &pollLog{f: f, rows: map[string]*pollMin{}}
}

func (p *pollLog) add(kind string, t0 time.Time, d time.Duration, status int, size int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	m := t0.UTC().Truncate(time.Minute)
	if !m.Equal(p.min) {
		p.write()
		p.min = m
	}
	r := p.rows[kind]
	if r == nil {
		r = &pollMin{}
		p.rows[kind] = r
	}
	r.ms = append(r.ms, float64(d.Microseconds())/1000)
	r.bytes += size
	if status != 200 {
		r.fail++
	}
}

func (p *pollLog) write() {
	if p.min.IsZero() {
		return
	}
	kinds := make([]string, 0, len(p.rows))
	for k := range p.rows {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	for _, k := range kinds {
		r := p.rows[k]
		sort.Float64s(r.ms)
		fmt.Fprintf(p.f, "%s,%s,%d,%d,%.1f,%.1f,%.1f,%.1f,%.1f\n", p.min.Format(time.RFC3339), k, len(r.ms), r.fail,
			float64(r.bytes)/1e6, q(r.ms, .5), q(r.ms, .95), q(r.ms, .99), q(r.ms, 1))
	}
	p.rows = map[string]*pollMin{}
}

func (p *pollLog) flush() { p.mu.Lock(); p.write(); p.min = time.Time{}; p.mu.Unlock() }
func (p *pollLog) close() { p.flush(); p.f.Close() }

func q(s []float64, f float64) float64 {
	if len(s) == 0 {
		return 0
	}
	i := int(f * float64(len(s)-1))
	return s[i]
}

// sample reads each named process's resident memory, CPU share and CPU time with ps, the same
// read on macOS and Linux.
func sample(pids string, every time.Duration, path string, stop time.Time) {
	if pids == "" {
		return
	}
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	fmt.Fprintln(f, "time_utc,name,pid,rss_mb,cpu_pct,cpu_time")
	for time.Now().Before(stop) {
		for _, kv := range strings.Split(pids, ",") {
			name, pid, _ := strings.Cut(kv, "=")
			b, err := exec.Command("ps", "-o", "rss=,%cpu=,time=", "-p", pid).Output()
			fs := strings.Fields(string(b))
			if err != nil || len(fs) < 3 {
				fmt.Fprintf(f, "%s,%s,%s,,,gone\n", time.Now().UTC().Format(time.RFC3339), name, pid)
				continue
			}
			var rss float64
			fmt.Sscan(fs[0], &rss)
			fmt.Fprintf(f, "%s,%s,%s,%.1f,%s,%s\n", time.Now().UTC().Format(time.RFC3339), name, pid, rss/1024, fs[1], fs[2])
		}
		time.Sleep(every)
	}
}
