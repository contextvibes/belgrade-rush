package main

// Reading a taxi's Cloud Run service (for the proof and pricing). From a
// deterministic taxi URL the referee names the service, and reads it and its IAM
// policy from the Cloud Run Admin API with its own access token. The attendee
// grants roles/run.viewer to the referee's account for that (the guide's "Let the
// referee read your settings"). The proof (proof.go) and pricing (pricing.go) use the
// latest read; this file only reads and keeps it.
//
// Each taxi is read when it registers or is re-pointed, then once every
// -read-every (one interval shared by the private re-check and the pricing
// re-read, 3 minutes by default). After a restart the first reads are spread at random over one
// interval, so a hundred taxis do not all read in the same second. A refused read
// (no grant) is logged and the taxi keeps driving.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	mrand "math/rand"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// defaultReadEvery is -read-every's default.
const defaultReadEvery = 3 * time.Minute

// runServiceName is the Cloud Run Admin API name of the service behind a
// deterministic taxi URL, https://[TAG---]SERVICE-PROJECT_NUMBER.REGION.run.app
// (plan § 1.7): projects/{number}/locations/{region}/services/{service}. The other
// URL form, SERVICE-HASH-REGIONCODE.a.run.app, is not parsed ("Don't parse the
// SERVICE_IDENTIFIER"): ok is false for it, and for any URL off .run.app.
func runServiceName(raw string) (name string, ok bool) {
	aud := audience(raw) // idtoken.go: https, on .run.app, lower case, no port or user
	if aud == "" {
		return "", false
	}
	labels := strings.Split(strings.TrimPrefix(aud, "https://"), ".")
	if len(labels) != 4 || labels[2] != "run" || labels[3] != "app" || labels[1] == "" {
		return "", false
	}
	first, region := labels[0], labels[1]
	if i := strings.Index(first, "---"); i >= 0 {
		first = first[i+3:] // a traffic tag
	}
	dash := strings.LastIndexByte(first, '-')
	if dash <= 0 || dash == len(first)-1 {
		return "", false
	}
	svc, num := first[:dash], first[dash+1:]
	for _, c := range num {
		if c < '0' || c > '9' {
			return "", false
		}
	}
	return "projects/" + num + "/locations/" + region + "/services/" + svc, true
}

// runService is what the referee keeps of a Service (v2 REST resource).
type runService struct {
	Name               string   `json:"name"`
	URI                string   `json:"uri"`
	URLs               []string `json:"urls"`
	InvokerIamDisabled bool     `json:"invokerIamDisabled"`
	Ingress            string   `json:"ingress"`
	Scaling            struct {
		MinInstanceCount    int    `json:"minInstanceCount"`
		MaxInstanceCount    int    `json:"maxInstanceCount"`
		ManualInstanceCount int    `json:"manualInstanceCount"`
		ScalingMode         string `json:"scalingMode"`
	} `json:"scaling"`
	Template struct {
		// The revision's own scaling: `gcloud run deploy --max-instances` sets it
		// (pricing.go, maxInstances).
		Scaling struct {
			MinInstanceCount int `json:"minInstanceCount"`
			MaxInstanceCount int `json:"maxInstanceCount"`
		} `json:"scaling"`
		Containers []struct {
			Resources struct {
				Limits map[string]string `json:"limits"`
			} `json:"resources"`
		} `json:"containers"`
	} `json:"template"`
}

type iamBinding struct {
	Role    string   `json:"role"`
	Members []string `json:"members"`
}

type iamPolicy struct {
	Bindings []iamBinding `json:"bindings"`
}

// runRead is one read of a taxi's service: both calls answered, or why not.
type runRead struct {
	At      time.Time
	URL     string // the taxi URL it was read for
	Name    string // projects/…/services/…; "" when the URL names no service
	Service *runService
	Policy  *iamPolicy
	Err     string // "" when both calls answered 200
	Refused bool   // 403 or 404 from the API: no run.viewer grant, or no such service
	// The unauthenticated probe (proof.go), made after a read that answered:
	// ProbeOpen when the taxi gave it a valid 200; Probe says what came back.
	Probe     string
	ProbeOpen bool
}

func (r *runRead) OK() bool { return r != nil && r.Err == "" }

// summary is the read in one line, for the log.
func (r *runRead) summary() string {
	if !r.OK() {
		return "unreadable: " + r.Err
	}
	s := r.Service
	var limits []string
	for _, c := range s.Template.Containers {
		for _, k := range sortedKeys(c.Resources.Limits) {
			limits = append(limits, k+"="+c.Resources.Limits[k])
		}
	}
	var binds []string
	for _, b := range r.Policy.Bindings {
		binds = append(binds, b.Role+"="+strings.Join(b.Members, "+"))
	}
	sort.Strings(binds)
	return fmt.Sprintf("invokerIamDisabled=%v urls=%v scaling=%s/min %d/max %d/manual %d limits=%v bindings=%v",
		s.InvokerIamDisabled, s.URLs, s.Scaling.ScalingMode, s.Scaling.MinInstanceCount,
		s.Scaling.MaxInstanceCount, s.Scaling.ManualInstanceCount, limits, binds)
}

func sortedKeys(m map[string]string) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

type runTaxi struct {
	url    string
	next   time.Time
	busy   bool
	last   *runRead
	logged string // the last summary written to the log
}

// runReader keeps the latest read of every Cloud Run taxi, under its own lock;
// the game's lock is never held while reading.
type runReader struct {
	api    string // https://run.googleapis.com
	client *http.Client
	token  func(ctx context.Context) (string, error)
	every  time.Duration // -read-every; 0 turns reading off
	// probe and onRead are the proof's (proof.go), set by NewGame; nil in a
	// reader that only reads.
	probe  func(ctx context.Context, url string) (open bool, note string)
	onRead func(id string, rr *runRead)
	now    func() time.Time
	logf   func(format string, args ...any)

	mu      sync.Mutex
	rng     *mrand.Rand
	taxis   map[string]*runTaxi // by vehicle id
	calls   int                 // API calls since the last report
	refused int                 // refused reads since the last report
}

func newRunReader(every time.Duration) *runReader {
	return &runReader{
		api:    "https://run.googleapis.com",
		client: &http.Client{Timeout: 10 * time.Second},
		token: func(ctx context.Context) (string, error) {
			t, _, err := googleToken.get(ctx) // store.go
			return t, err
		},
		every: every,
		now:   time.Now,
		logf:  log.Printf,
		rng:   mrand.New(mrand.NewSource(time.Now().UnixNano())),
		taxis: map[string]*runTaxi{},
	}
}

// track puts a taxi on the read schedule: read at once (a registration or a
// re-point), or, after a restart, at a random point in the next interval. A URL
// off .run.app (the open class, a local preview) is not a Cloud Run service and
// is not read; a re-point to one takes the taxi off the schedule.
func (r *runReader) track(id, url string, restored bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.every <= 0 {
		return
	}
	if audience(url) == "" {
		delete(r.taxis, id)
		return
	}
	t := r.taxis[id]
	if t == nil {
		t = &runTaxi{}
		r.taxis[id] = t
	}
	if t.url != url {
		t.last = nil
	}
	t.url, t.next = url, r.now()
	if restored {
		t.next = t.next.Add(time.Duration(r.rng.Int63n(int64(r.every))))
	}
}

// forget takes a taxi off the read schedule for good (a dismissed taxi).
func (r *runReader) forget(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.taxis, id)
}

// latest is the taxi's most recent read for the URL it plays on now, or nil.
func (r *runReader) latest(id string) *runRead {
	r.mu.Lock()
	defer r.mu.Unlock()
	if t := r.taxis[id]; t != nil {
		return t.last
	}
	return nil
}

type runJob struct{ id, url string }

// due marks and returns the taxis whose read is due.
func (r *runReader) due() []runJob {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	var jobs []runJob
	for id, t := range r.taxis {
		if !t.busy && !now.Before(t.next) {
			t.busy = true
			jobs = append(jobs, runJob{id, t.url})
		}
	}
	slices.SortFunc(jobs, func(a, b runJob) int { return strings.Compare(a.id, b.id) })
	return jobs
}

// do reads one taxi and keeps the read. A read for a URL the taxi has since
// left is dropped: the re-point already asked for a new one.
func (r *runReader) do(ctx context.Context, j runJob) {
	rr, calls := r.read(ctx, j.url)
	if r.keep(j, rr, calls) && r.onRead != nil {
		r.onRead(j.id, rr) // outside r.mu: the proof takes the game's lock
	}
}

// keep stores a read, and says whether it is the taxi's current one.
func (r *runReader) keep(j runJob, rr *runRead, calls int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls += calls
	if rr.Refused {
		r.refused++
	}
	t := r.taxis[j.id]
	if t == nil {
		return false
	}
	t.busy = false
	if t.url != j.url {
		return false
	}
	t.last, t.next = rr, rr.At.Add(r.every)
	if s := rr.summary(); s != t.logged {
		t.logged = s
		if rr.OK() {
			r.logf("runread: %s %s read: %s", j.id, j.url, s)
		} else {
			r.logf("runread: %s %s %s; the taxi keeps driving", j.id, j.url, s)
		}
	}
	return true
}

// read makes the two calls, services.get and services.getIamPolicy, and says
// how many it made.
func (r *runReader) read(ctx context.Context, url string) (*runRead, int) {
	rr := &runRead{At: r.now(), URL: url}
	name, ok := runServiceName(url)
	if !ok {
		rr.Err = "not a deterministic .run.app URL, so it names no service"
		return rr, 0
	}
	rr.Name = name
	tok, err := r.token(ctx)
	if err != nil {
		rr.Err = "no access token: " + err.Error()
		return rr, 0
	}
	var svc runService
	if code, err := r.get(ctx, tok, "/v2/"+name, &svc); err != nil {
		rr.Err, rr.Refused = "services.get: "+err.Error(), code == 403 || code == 404
		return rr, 1
	}
	var pol iamPolicy
	if code, err := r.get(ctx, tok, "/v2/"+name+":getIamPolicy", &pol); err != nil {
		rr.Err, rr.Refused = "services.getIamPolicy: "+err.Error(), code == 403 || code == 404
		return rr, 2
	}
	rr.Service, rr.Policy = &svc, &pol
	if r.probe != nil {
		rr.ProbeOpen, rr.Probe = r.probe(ctx, url)
	}
	return rr, 2
}

func (r *runReader) get(ctx context.Context, tok, path string, into any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", r.api+path, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := r.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		var e struct {
			Error struct {
				Message string `json:"message"`
				Status  string `json:"status"`
			} `json:"error"`
		}
		msg := strings.TrimSpace(string(raw))
		if json.Unmarshal(raw, &e) == nil && e.Error.Message != "" {
			msg = e.Error.Status + ": " + e.Error.Message
		}
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return resp.StatusCode, fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return resp.StatusCode, fmt.Errorf("HTTP 200, unreadable answer: %v", err)
	}
	return 200, nil
}

// takeReport is the counter line: API calls (two per read) and refused reads
// since the last one. The quota is 3,000 read requests a minute per project and
// region (plan § 1.7).
func (r *runReader) takeReport(every time.Duration) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := fmt.Sprintf("runread: last %s, %d API calls for %d taxis, %d reads refused", every, r.calls, len(r.taxis), r.refused)
	r.calls, r.refused = 0, 0
	return s
}

// run reads whatever is due, once a second, at most eight reads at a time, and
// writes the counter once a minute when anything was read.
func (r *runReader) run(ctx context.Context) {
	if r.every <= 0 {
		r.logf("runread: off (-read-every 0); no taxi's service is read")
		return
	}
	r.logf("runread: every %s", r.every)
	sem := make(chan struct{}, 8)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		for _, j := range r.due() {
			sem <- struct{}{}
			go func(j runJob) {
				defer func() { <-sem }()
				rctx, cancel := context.WithTimeout(ctx, 15*time.Second)
				defer cancel()
				r.do(rctx, j)
			}(j)
		}
		if time.Since(last) >= time.Minute {
			last = time.Now()
			r.mu.Lock()
			n := r.calls
			r.mu.Unlock()
			if n > 0 {
				r.logf("%s", r.takeReport(time.Minute))
			}
		}
	}
}
