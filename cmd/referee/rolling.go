package main

// The rolling board: the boards rank the points of the last
// minutes, so whoever joins late can catch up. One value, the window in minutes (-window);
// 0, the default, is off, and then nothing is kept and /state and the boards are as they were.
//
// On, each taxi keeps one box a minute of the change in its score: what a delivery paid, and
// what the running cost really took (a score at the floor of zero loses nothing). The window
// is the sum of the boxes inside it. The total score is not touched by any of this.
//
// A minute is a minute of the wall clock, in UTC, not of the referee's run. The window is the
// minute that is on now and the N-1 before it, so a point counts for at least N-1 minutes and
// at most N, and drops off for every taxi at the same moment. Time the referee was down counts
// as passed.
//
// A window below zero is kept as it is and ranks below zero: a taxi that lost points in these
// minutes stands under one that did nothing. A tie goes to the higher total, then to the name.

import (
	"fmt"
	"sort"
	"time"
)

// maxWindow bounds the boxes kept, and so the snapshot: it is one Firestore document, at most
// 1 MiB, and 200 taxis with full boxes fit (TestRollingFitsTheSnapshot).
const maxWindow = 120

// rolling is the window in minutes; 0 is off.
type rolling int

func (r rolling) String() string {
	if r == 0 {
		return "off: the boards rank the total score"
	}
	return fmt.Sprintf("on: the boards rank the points of the last %d minutes, the total beside them", int(r))
}

func (r rolling) check() error {
	if r < 0 || r > maxWindow {
		return fmt.Errorf("the window %d must be 0 (off) to %d minutes", int(r), maxWindow)
	}
	return nil
}

// scoreBox is the change in one taxi's score in one minute.
type scoreBox struct {
	Min int64 `json:"m"` // the minute: Unix time / 60
	Pts int   `json:"p"`
}

func minuteOf(t time.Time) int64 { return t.Unix() / 60 }

// inside drops the boxes that have left the window at now. Boxes are in order of time.
func (r rolling) inside(boxes []scoreBox, now time.Time) []scoreBox {
	oldest := minuteOf(now) - int64(r) + 1
	for len(boxes) > 0 && boxes[0].Min < oldest {
		boxes = boxes[1:]
	}
	return boxes
}

// add puts pts in now's box, and drops what has left the window, so at most r boxes are kept.
// A clock that stepped back adds to the latest box.
func (r rolling) add(boxes []scoreBox, pts int, now time.Time) []scoreBox {
	if r == 0 || pts == 0 {
		return boxes
	}
	boxes = r.inside(boxes, now)
	m := minuteOf(now)
	if n := len(boxes); n > 0 && boxes[n-1].Min >= m {
		boxes[n-1].Pts += pts
		return boxes
	}
	return append(boxes, scoreBox{m, pts})
}

// tally records a change in v's score. Called under g.mu, beside each such change.
func (g *Game) tally(v *Vehicle, pts int) {
	v.boxes = g.window.add(v.boxes, pts, g.clock())
}

// saved is a copy of the boxes for the snapshot; nil, so left out, while the rule is off.
func (r rolling) saved(boxes []scoreBox, now time.Time) []scoreBox {
	if r == 0 {
		return nil
	}
	return append([]scoreBox(nil), r.inside(boxes, now)...)
}

// windowView is a taxi's window in /state, there only while the rule is on.
type windowView struct {
	Points int `json:"points"`
	Rank   int `json:"rank"`
}

// windows is every taxi's window and its place by it, by taxi ID; nil while the rule is off.
// The boards sort by this rank, so the order and the tie rule live here only. Called under g.mu.
func (g *Game) windows() map[string]*windowView {
	if g.window == 0 {
		return nil
	}
	now := g.clock()
	out := make(map[string]*windowView, len(g.order))
	for _, v := range g.order {
		w := &windowView{}
		for _, b := range g.window.inside(v.boxes, now) {
			w.Points += b.Pts
		}
		out[v.ID] = w
	}
	by := append([]*Vehicle(nil), g.order...)
	sort.SliceStable(by, func(i, j int) bool {
		a, b := by[i], by[j]
		if pa, pb := out[a.ID].Points, out[b.ID].Points; pa != pb {
			return pa > pb
		}
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		return a.Name < b.Name
	})
	for i, v := range by {
		out[v.ID].Rank = i + 1
	}
	return out
}
