// car is the stock car: one process is one taxi. It answers the referee's
// POST /move with the greedy strategy of internal/brain and does nothing else:
// no flag, no key, no outgoing call. Cloud Run sets $PORT; without it, :8080.
//
//	PORT=9091 go run ./cmd/car
//
// Its image is cmd/car/Dockerfile, published by infra/publish-car.sh. It is not a
// mode of cmd/bots, because cmd/bots calls the referee and writes tokens to disk.
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/contextvibes/belgrade-rush/internal/brain"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("stock car on :%s: POST /move, strategy %s", port, brain.Greedy)
	log.Fatal(http.ListenAndServe(":"+port, brain.Car(brain.Greedy)))
}
