package place

import "testing"

// a hallway with a door in its middle, drawn by a converted plan
func doorway(t *testing.T) (*Map, *Beliefs) {
	t.Helper()
	m := mustIndex(t, &Map{Levels: []Level{level("1", "###+###")}, Gates: []Gate{{ID: "d", At: P(3, 0), Open: true}}})
	b := &Beliefs{}
	b.Drew("plan-1", 0, TrustPlan)
	b.See("plan-1", Elem{Kind: "gate", ID: "d"}, true, TrustPlan)
	return m, b
}

var door = Elem{Kind: "gate", ID: "d"}

// a photographed plan alone leaves the way unsure ("I think"); one walk along it makes it passable. CONTROL: before
// the walk, unsure, and the door named as the least sure.
func TestAPlanIsUnsureAWalkMakesItPassable(t *testing.T) {
	m, b := doorway(t)
	w, st, weak, ok := m.Ways(b, 0, P(0, 0), []Pos{P(6, 0)}, nil)
	if !ok || st != Unsure || weak.Kind != "cell" && weak != door {
		t.Fatalf("CONTROL plan alone: %v %v %+v", ok, st, weak)
	}
	for _, c := range w.Cells {
		b.See("walk-7", Elem{Kind: "cell", At: c}, true, TrustWalk)
	}
	b.See("walk-7", door, true, TrustWalk)
	if _, st, _, _ := m.Ways(b, 0, P(0, 0), []Pos{P(6, 0)}, nil); st != Passable {
		t.Fatalf("after the walk: %v", st)
	}
}

// the same report twice counts once; two people count twice. CONTROL: the second person moves it.
func TestTheSameReportCountsOnce(t *testing.T) {
	_, b := doorway(t)
	b.See("visitor-a", door, false, TrustWord)
	p1 := b.P(door, 0)
	if b.See("visitor-a", door, false, TrustWord) || b.P(door, 0) != p1 {
		t.Fatal("the same word counted twice")
	}
	b.See("visitor-b", door, false, TrustWord)
	if b.P(door, 0) >= p1 {
		t.Fatal("CONTROL: a second person did not count")
	}
}

// "it's shut" fades: two visitors' word blocks a door the plan drew; six hours later it is as the plan had it.
func TestAShutFades(t *testing.T) {
	m, b := doorway(t)
	b.Shut("visitor-a", door, TrustWord, 0)
	b.Shut("visitor-b", door, TrustWord, 0)
	if s := b.State(door, 60); s != Blocked {
		t.Fatalf("just said: %v (p %.2f)", s, b.P(door, 60))
	}
	if _, st, _, _ := m.Ways(b, 60, P(0, 0), []Pos{P(6, 0)}, nil); st != Blocked {
		t.Fatalf("the way just said: %v", st)
	}
	if s := b.State(door, 6*3600); s != Unsure {
		t.Fatalf("hours later: %v (p %.2f)", s, b.P(door, 6*3600))
	}
}

// a lift told closed blocks each ride, whatever any number of people say; a way round is taken while it is closed;
// its closure run out, it is as believed before the closure (walked: passable, ridden again; staff's until is their
// word it reopens). CONTROL: before the closure, the lift is ridden; a lift only a plan drew is unsure again after
// its closure, not passable: the closure returns the belief, it does not open the lift.
func TestALiftToldClosed(t *testing.T) {
	m := mustIndex(t, &Map{
		Levels: []Level{level("1", "<####<"), level("2", "<####<")},
		Links: []Link{{ID: "lift", A: Pos{0, 0, 0}, B: Pos{1, 0, 0}, Seconds: 10},
			{ID: "stair", A: Pos{0, 5, 0}, B: Pos{1, 5, 0}, Seconds: 30}},
	})
	b := &Beliefs{}
	for l := 0; l < 2; l++ {
		b.Drew("walk", l, TrustWalk)
	}
	lift, stair := Elem{Kind: "link", ID: "lift"}, Elem{Kind: "link", ID: "stair"}
	b.See("walk", lift, true, TrustWalk)
	b.See("walk", stair, true, TrustWalk)
	rides := func(w Way, id string) bool {
		for _, p := range w.Points {
			if p.Link == id {
				return true
			}
		}
		return false
	}
	w, st, _, _ := m.Ways(b, 0, P(0, 0), []Pos{{1, 0, 0}}, nil)
	if st != Passable || !rides(w, "lift") {
		t.Fatalf("CONTROL: %v %+v", st, w.Points)
	}
	b.Tell(lift, Told{Closed: true, Until: 7200, Who: "facilities"})
	for i := 0; i < 100; i++ {
		b.See("visitor-"+string(rune('a'+i%26))+string(rune('a'+i/26)), lift, true, TrustWord)
	}
	if b.State(lift, 100) != Blocked {
		t.Fatal("visitors reopened a closed lift")
	}
	w, st, _, _ = m.Ways(b, 100, P(0, 0), []Pos{{1, 0, 0}}, nil)
	if st != Passable || rides(w, "lift") || !rides(w, "stair") {
		t.Fatalf("closed: not round by the stair: %v %+v", st, w.Points)
	}
	if s := b.State(lift, 7300); s != Passable {
		t.Fatalf("the closure run out: %v", s)
	}
	if w, _, _, _ := m.Ways(b, 7300, P(0, 0), []Pos{{1, 0, 0}}, nil); !rides(w, "lift") {
		t.Fatalf("the closure run out: not by the lift again: %+v", w.Points)
	}
	planned := &Beliefs{}
	planned.See("plan", lift, true, TrustPlan)
	planned.Tell(lift, Told{Closed: true, Until: 7200})
	if s := planned.State(lift, 7300); s != Unsure {
		t.Fatalf("CONTROL: a planned lift after its closure: %v", s)
	}
}

// only the closed: there is still an answer (blocked), and its thing named; nothing at all: no way.
func TestABlockedWayIsNamed(t *testing.T) {
	m, b := doorway(t)
	b.Tell(door, Told{Closed: true})
	_, st, weak, ok := m.Ways(b, 0, P(0, 0), []Pos{P(6, 0)}, nil)
	if !ok || st != Blocked || weak != door {
		t.Fatalf("blocked: %v %v %+v", ok, st, weak)
	}
	if _, _, _, ok := m.Ways(b, 0, P(0, 0), []Pos{{0, 9, 9}}, nil); ok {
		t.Fatal("a way to nowhere")
	}
}
