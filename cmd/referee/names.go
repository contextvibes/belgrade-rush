package main

import (
	"math/rand/v2"
	"net/http"
	"strings"
)

// Taxi names are generated, not typed:
// the big screen shows what attendees send, so POST /register accepts only a name built from
// these two lists, "Adjective Noun". A curl, an open-class registration or a page cannot put
// free text there. The words are plain English and short; no speaker of the host city's
// language has checked them.
var nameAdjectives = []string{
	"Quick", "Brave", "Calm", "Clever", "Bright", "Lucky", "Gentle", "Swift", "Merry", "Witty",
	"Jolly", "Nimble", "Sunny", "Proud", "Eager", "Daring", "Cosmic", "Silent", "Golden", "Silver",
	"Amber", "Coral", "Misty", "Rapid", "Sleepy", "Steady", "Fuzzy", "Zesty", "Plucky", "Mighty",
	"Humble", "Snappy", "Breezy", "Peppy", "Frosty", "Stormy", "Velvet", "Cheery", "Dapper", "Lively",
	"Noble", "Polite", "Quirky", "Radiant", "Gleeful", "Sturdy", "Tidy", "Vivid",
}

var nameNouns = []string{
	"Otter", "Falcon", "Heron", "Badger", "Walrus", "Lynx", "Gecko", "Raven", "Beaver", "Marmot",
	"Ferret", "Moose", "Osprey", "Quokka", "Toucan", "Weasel", "Puffin", "Narwhal", "Lemur", "Mantis",
	"Newt", "Ibis", "Manatee", "Ocelot", "Rooster", "Stoat", "Tapir", "Vole", "Wombat", "Alpaca",
	"Bison", "Condor", "Dingo", "Egret", "Finch", "Gibbon", "Hedgehog", "Iguana", "Jackal", "Kestrel",
	"Limpet", "Magpie", "Nutria", "Oriole", "Plover", "Robin", "Sparrow", "Wren",
}

var (
	adjectiveSet = wordSet(nameAdjectives)
	nounSet      = wordSet(nameNouns)
)

func wordSet(words []string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

// randomName is one name of the allowed form, such as "Quick Otter".
func randomName() string {
	return nameAdjectives[rand.IntN(len(nameAdjectives))] + " " + nameNouns[rand.IntN(len(nameNouns))]
}

// validName is true for exactly the names randomName can make: one word from each list, one
// space, nothing else. A name that exists already (a taxi re-registering) still has to pass.
func validName(s string) bool {
	adj, noun, ok := strings.Cut(s, " ")
	return ok && adjectiveSet[adj] && nounSet[noun]
}

// serveName answers GET /name with a name no taxi has yet, as plain text with no newline, so a
// shell can take it with $(curl -s .../name). The lists hold a few thousand names; if the room
// has taken the twenty tried, the last one goes out and registration answers 409 for it.
func serveName(g *Game) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := randomName()
		for i := 0; i < 20 && g.NameTaken(name); i++ {
			name = randomName()
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte(name))
	}
}

// NameTaken reports whether a taxi is registered under name.
func (g *Game) NameTaken(name string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	_, ok := g.vehicles[name]
	return ok
}
