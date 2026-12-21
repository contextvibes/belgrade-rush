package main

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/contextvibes/belgrade-rush/internal/brain"
)

// TestStockCarScores: the stock car's handler (cmd/car), registered by its own URL
// as an attendee's is, is asked at /move, misses no turn and earns a fare.
func TestStockCarScores(t *testing.T) {
	car := httptest.NewServer(brain.Car(brain.Greedy))
	defer car.Close()
	routes, _ := loadRoutes("", t.TempDir()+"/routes.json", time.Hour)
	g := NewGame(routes, "straight", 200, 800*time.Millisecond)
	g.client = brainClient(dialRule(true)) // the car is on loopback
	if _, err := g.Register("Stock Car", car.URL, ""); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		g.step()
		if g.State().Vehicles[0].Deliveries > 0 {
			break
		}
	}
	v := g.State().Vehicles[0]
	t.Logf("stock car: %d asks, %d missed, %d deliveries, score %v", v.Asks, v.Timeouts, v.Deliveries, v.Score)
	if v.Deliveries == 0 || v.Score <= 0 || v.Timeouts > 0 {
		t.Fatal("want a delivery, a positive score and no missed turn")
	}
}
