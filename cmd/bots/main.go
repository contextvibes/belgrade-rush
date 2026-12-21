// bots stands in for the audience: N brains behind one port, each registered
// with the referee as its own vehicle and asked over real HTTP.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/contextvibes/belgrade-rush/internal/brain"
)

// A bot's strategy is its index mod 4, in brain.Strategies' order: greedy, nearest, random,
// sleepy. Its name is not its strategy: the referee takes only names it offers (GET /name), so botNames asks for them.

// botNames returns n distinct names: the ones the bots registered before (their tokens say so,
// and only the token holder can take a name again), then new ones the referee offers.
func botNames(referee string, tokens map[string]string, n int) []string {
	names := make([]string, 0, n)
	seen := map[string]bool{}
	old := make([]string, 0, len(tokens))
	for k := range tokens {
		old = append(old, k)
	}
	sort.Strings(old)
	for _, k := range old {
		// A name from before the rule ("Yugo-01") is not one the referee takes now: it has no space.
		if len(names) < n && strings.Contains(k, " ") {
			names, seen[k] = append(names, k), true
		}
	}
	for len(names) < n {
		resp, err := http.Get(referee + "/name")
		if err != nil {
			time.Sleep(500 * time.Millisecond) // the referee is not up yet
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64))
		resp.Body.Close()
		if resp.StatusCode != 200 {
			log.Fatalf("GET /name: %s", resp.Status)
		}
		if name := string(b); !seen[name] {
			names, seen[name] = append(names, name), true
		}
	}
	return names
}

func main() {
	n := flag.Int("n", 40, "number of simulated vehicles")
	referee := flag.String("referee", "http://localhost:8080", "referee base URL")
	addr := flag.String("addr", ":9090", "listen address")
	self := flag.String("self", "http://localhost:9090", "how the referee reaches this process")
	code := flag.String("code", os.Getenv("JOIN_CODE"), "the room's join code")
	tokenPath := flag.String("tokens", "cache/bot-tokens.json", "where the bots keep their ownership tokens")
	flag.Parse()

	// A vehicle that already exists can only be re-registered with its token,
	// so the bots keep theirs between runs, as an attendee would.
	tokens := map[string]string{}
	if b, err := os.ReadFile(*tokenPath); err == nil {
		json.Unmarshal(b, &tokens)
	}

	http.HandleFunc("POST /b/{i}/move", func(w http.ResponseWriter, r *http.Request) {
		i, _ := strconv.Atoi(r.PathValue("i"))
		var in brain.MoveReq
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		s := brain.Strategies[i%len(brain.Strategies)]
		brain.Nap(s)
		json.NewEncoder(w).Encode(brain.Decide(s, in))
	})
	go func() { log.Fatal(http.ListenAndServe(*addr, nil)) }()

	names := botNames(*referee, tokens, *n)
	for i := 0; i < *n; i++ {
		name := names[i]
		body, _ := json.Marshal(map[string]string{
			"name": name, "url": fmt.Sprintf("%s/b/%d", *self, i),
			"code": *code, "token": tokens[name],
		})
		for {
			resp, err := http.Post(*referee+"/register", "application/json", bytes.NewReader(body))
			if err == nil {
				var out struct{ Token string }
				json.NewDecoder(resp.Body).Decode(&out)
				resp.Body.Close()
				if resp.StatusCode == 200 {
					tokens[name] = out.Token
					break
				}
				log.Fatalf("register %s refused: %s", name, resp.Status)
			}
			time.Sleep(500 * time.Millisecond)
		}
	}
	os.MkdirAll(filepath.Dir(*tokenPath), 0o755)
	if b, err := json.Marshal(tokens); err == nil {
		os.WriteFile(*tokenPath, b, 0o600)
	}
	log.Printf("%d bots registered with %s", *n, *referee)
	select {}
}
