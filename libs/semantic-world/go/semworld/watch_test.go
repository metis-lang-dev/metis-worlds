package semworld

import (
	"math"
	"testing"
)

// vars is a tiny world for the watches: variables by key, written as a sensor would.
type vars map[string]*Var

func (b vars) get(key string) *Var { return b[key] }
func (b vars) cat(key, value string, p float64) {
	v := b[key]
	if v == nil {
		v = &Var{Kind: VCat, Values: []string{"off", "on"}}
		b[key] = v
	}
	other := "off"
	if value == "off" {
		other = "on"
	}
	v.Cat, v.Unsure = Belief{value: p, other: 1 - p}, false
	v.C++
}
func (b vars) odds(key string, p float64) {
	v := b[key]
	if v == nil {
		v = &Var{Kind: VOdds}
		b[key] = v
	}
	v.Odds, v.Unsure = math.Log(p/(1-p)), false
	v.C++
}
func (b vars) gauss(key string, x float64) {
	v := b[key]
	if v == nil {
		v = &Var{Kind: VGauss}
		b[key] = v
	}
	v.G, v.Unsure = Gauss{Mean: x, Var: 0.1, Known: true}, false
	v.C++
}

func fired(t *testing.T, s *Watches, b vars, now float64) []Changed {
	t.Helper()
	return s.Settle(b.get, now)
}

func mustSet(t *testing.T, s *Watches, w Watch) {
	t.Helper()
	if err := s.Set(w); err != nil {
		t.Fatal(err)
	}
}

// TestAWatchFiresOnAChangeItSaw: what held when the watch was set fires nothing; the change fires once; the same
// reading again fires nothing; From and To choose the changes.
func TestAWatchFiresOnAChangeItSaw(t *testing.T) {
	b, s := vars{}, NewWatches()
	b.cat("lamp.power", "on", 0.95)
	mustSet(t, s, Watch{Owner: "routines", Slot: "any", Key: "lamp.power"})
	mustSet(t, s, Watch{Owner: "routines", Slot: "off", Key: "lamp.power", To: "off"})
	mustSet(t, s, Watch{Owner: "routines", Slot: "on", Key: "lamp.power", From: "off", To: "on"})
	if got := fired(t, s, b, 0); len(got) != 0 {
		t.Fatalf("the starting point fired: %+v", got)
	}
	b.cat("lamp.power", "on", 0.97) // written again, the same reading
	if got := fired(t, s, b, 1); len(got) != 1 || got[0].Watch.Slot != "any" || got[0].Was != "" {
		t.Fatalf("a write of the same reading: %+v (only the occurrence watch counts writes)", got)
	}
	b.cat("lamp.power", "off", 0.95)
	got := fired(t, s, b, 2)
	if len(got) != 2 || got[0].Watch.Slot != "any" || got[1].Watch.Slot != "off" || got[1].Was != "on" || got[1].Is != "off" {
		t.Fatalf("on → off: %+v", got)
	}
	if got := fired(t, s, b, 3); len(got) != 0 {
		t.Fatalf("nothing changed, and it fired: %+v", got)
	}
	b.cat("lamp.power", "on", 0.95)
	got = fired(t, s, b, 4)
	if len(got) != 2 || got[1].Watch.Slot != "on" || got[1].Watch.Fired != 1 {
		t.Fatalf("off → on: %+v", got)
	}
}

// TestAnUnsureBeliefIsNoReading: a belief that is undecided, or a variable no evidence can reach, changes nothing;
// when it comes back as it was nothing fires, and when it comes back changed the change fires.
func TestAnUnsureBeliefIsNoReading(t *testing.T) {
	b, s := vars{}, NewWatches()
	b.cat("door.state", "off", 0.95)
	mustSet(t, s, Watch{Owner: "routines", Slot: "d", Key: "door.state"}.with("off", "on"))
	fired(t, s, b, 0)
	b.cat("door.state", "on", 0.55) // a hint, inside the margin
	if got := fired(t, s, b, 1); len(got) != 0 {
		t.Fatalf("a hint fired: %+v", got)
	}
	b["door.state"].Unsure = true
	b.cat("door.state", "on", 0.95)
	b["door.state"].Unsure = true // the feed is down: what it says is not evidence
	if got := fired(t, s, b, 2); len(got) != 0 {
		t.Fatalf("an unreachable variable fired: %+v", got)
	}
	b.cat("door.state", "off", 0.95) // back, as it was
	if got := fired(t, s, b, 3); len(got) != 0 {
		t.Fatalf("back as it was, and it fired: %+v", got)
	}
	b.cat("door.state", "on", 0.95)
	if got := fired(t, s, b, 4); len(got) != 1 || got[0].Was != "off" || got[0].Is != "on" {
		t.Fatalf("off → on: %+v", got)
	}
}

func (w Watch) with(from, to string) Watch { w.From, w.To = from, to; return w }

// TestABinaryHasHysteresis: presence wavering around one half fires once, not at every waver.
func TestABinaryHasHysteresis(t *testing.T) {
	b, s := vars{}, NewWatches()
	b.odds("hall.presence", 0.05)
	mustSet(t, s, Watch{Owner: "routines", Slot: "p", Key: "hall.presence", To: "yes"})
	fired(t, s, b, 0)
	n := 0
	for i, p := range []float64{0.45, 0.55, 0.48, 0.58, 0.7, 0.52, 0.45, 0.9} {
		n += len(fired(t, s, b.set(func() { b.odds("hall.presence", p) }), float64(i+1)))
	}
	if n != 1 {
		t.Fatalf("it fired %d times over the waver, want once", n)
	}
	b.odds("hall.presence", 0.1)
	fired(t, s, b, 20)
	b.odds("hall.presence", 0.9)
	if got := fired(t, s, b, 21); len(got) != 1 {
		t.Fatalf("gone and back: %+v", got)
	}
}

func (b vars) set(f func()) vars { f(); return b }

// TestAThresholdIsCrossedOnce: a quantity crossing its level fires on the way in, with the margin as hysteresis.
func TestAThresholdIsCrossedOnce(t *testing.T) {
	b, s := vars{}, NewWatches()
	b.gauss("room.temperature", 22)
	mustSet(t, s, Watch{Owner: "routines", Slot: "warm", Key: "room.temperature", Thresh: "above", Level: 24, Margin: 0.5})
	mustSet(t, s, Watch{Owner: "routines", Slot: "cool", Key: "room.temperature", Thresh: "below", Level: 20, Margin: 0.5})
	mustSet(t, s, Watch{Owner: "routines", Slot: "left", Key: "room.temperature", Thresh: "above", Level: 24, Margin: 0.5, To: "out"})
	fired(t, s, b, 0)
	var seq []string
	for i, x := range []float64{23.8, 24.2, 24.6, 24.1, 23.8, 24.3, 23.4, 24.6, 19.4} {
		b.gauss("room.temperature", x)
		for _, c := range fired(t, s, b, float64(i+1)) {
			seq = append(seq, c.Watch.Slot)
		}
	}
	want := []string{"warm", "left", "warm", "cool", "left"} // the last reading leaves one threshold and enters the other: by slot
	if len(seq) != len(want) {
		t.Fatalf("fired %v, want %v", seq, want)
	}
	for i := range want {
		if seq[i] != want[i] {
			t.Fatalf("fired %v, want %v", seq, want)
		}
	}
	if err := s.Set(Watch{Owner: "routines", Slot: "bad", Key: "room.temperature", Thresh: "over"}); err == nil {
		t.Fatal("a threshold that is neither above nor below was taken")
	}
}

// TestHeldFor: the change must stay for its time; a change back, or a lost reading, drops the count.
func TestHeldFor(t *testing.T) {
	b, s := vars{}, NewWatches()
	b.odds("room.presence", 0.95)
	mustSet(t, s, Watch{Owner: "routines", Slot: "empty", Key: "room.presence", To: "no", For: 600})
	fired(t, s, b, 0)
	b.odds("room.presence", 0.05)
	if got := fired(t, s, b, 100); len(got) != 0 {
		t.Fatalf("it fired before its time: %+v", got)
	}
	b.odds("room.presence", 0.95) // someone came back
	fired(t, s, b, 400)
	b.odds("room.presence", 0.05)
	fired(t, s, b, 500)
	if got := fired(t, s, b, 900); len(got) != 0 {
		t.Fatalf("the count was not started anew: %+v", got)
	}
	b["room.presence"].Unsure = true // the sensor is lost: an unsure hold is no hold
	fired(t, s, b, 1000)
	b["room.presence"].Unsure = false
	if got := fired(t, s, b, 1200); len(got) != 0 {
		t.Fatalf("a hold through a lost sensor fired: %+v", got)
	}
	b.odds("room.presence", 0.95)
	fired(t, s, b, 1300)
	b.odds("room.presence", 0.05)
	fired(t, s, b, 1400)
	got := fired(t, s, b, 2000)
	if len(got) != 1 || got[0].Was != "yes" || got[0].Is != "no" {
		t.Fatalf("held 600 s: %+v", got)
	}
	if got := fired(t, s, b, 3000); len(got) != 0 {
		t.Fatalf("it fired twice for one hold: %+v", got)
	}
}

// TestOnceAndCancel: a once watch goes when it fires; a cancelled one never fires; a set replaces.
func TestOnceAndCancel(t *testing.T) {
	b, s := vars{}, NewWatches()
	b.cat("lamp.power", "off", 0.95)
	mustSet(t, s, Watch{Owner: "routines", Slot: "r1", Key: "lamp.power", To: "on", Once: true})
	mustSet(t, s, Watch{Owner: "routines", Slot: "r2", Key: "lamp.power", To: "on"})
	fired(t, s, b, 0)
	if !s.Cancel("routines", "r2") || s.Cancel("routines", "r2") {
		t.Fatal("cancel")
	}
	b.cat("lamp.power", "on", 0.95)
	if got := fired(t, s, b, 1); len(got) != 1 || got[0].Watch.Slot != "r1" {
		t.Fatalf("%+v", got)
	}
	if _, ok := s.Get("routines", "r1"); ok || len(s.Of("routines")) != 0 {
		t.Fatal("the once watch stayed")
	}
	if err := s.Set(Watch{Owner: "routines", Slot: "x", Key: "nokey"}); err == nil {
		t.Fatal("a watch with no variable was taken")
	}
	mustSet(t, s, Watch{Owner: "routines", Slot: "gone", Key: "nothing.here", To: "on"})
	if got := fired(t, s, b, 2); len(got) != 0 { // a variable the world lacks: no reading, it waits
		t.Fatalf("%+v", got)
	}
}
