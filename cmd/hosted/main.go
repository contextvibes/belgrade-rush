// hosted is the hosted-taxi service: one service that
// drives every taxi registered with no URL, so an attendee with only a phone
// gets a taxi that drives. The referee calls POST /t/{id}/move with the taxi's
// settings in the body; this service keeps no state and holds no token.
//
//	go run ./cmd/hosted                 # :8081
//	PORT=8080 go run ./cmd/hosted       # as Cloud Run starts it
//
// The referee finds it by -hosted-url.
package main

import (
	"flag"
	"log"
	"net/http"
	"os"

	"github.com/contextvibes/belgrade-rush/internal/brain"
)

func main() {
	addr := flag.String("addr", ":8081", "listen address; $PORT wins when set")
	flag.Parse()
	if p := os.Getenv("PORT"); p != "" {
		*addr = ":" + p
	}
	log.Printf("hosted taxis on %s: POST /t/{id}/move, strategies %v", *addr, brain.Strategies)
	log.Fatal(http.ListenAndServe(*addr, brain.Hosted()))
}
