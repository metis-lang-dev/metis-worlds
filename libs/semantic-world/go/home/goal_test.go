package home

import "testing"

// A person's goal for a room is the world's: kept beside the quantity with who said it, never a reading; the
// room's cold and warm are measured from it; a later word replaces it; taken back, the house's thresholds return;
// and it is in the hash and the snapshot, while a world with no goal hashes as before.
func TestAGoalIsAPersonsWordBesideTheQuantity(t *testing.T) {
	h := wired(t)
	before := h.Hash()
	for i, z := range []string{"20.2", "20.3", "20.3"} {
		h.Ingest(st("sensor.lab_temperature", z), float64(i*60))
		h.Settle(float64(i * 60))
	}
	cold := func() float64 { return h.B.Weight("cold")([]string{"r2"}, nil) }
	warm := func() float64 { return h.B.Weight("warm")([]string{"r2"}, nil) }
	aimed := func() float64 {
		if _, ok := h.W.Goal("r2", "temperature"); ok {
			return 1
		}
		return 0
	}
	if cold() > 0.05 || warm() > 0.05 || aimed() != 0 {
		t.Fatalf("20.3 with no goal: cold %v warm %v aimed %v", cold(), warm(), aimed())
	}
	noGoal := h.Hash()
	apply := func(ev Event) {
		t.Helper()
		if _, err := h.Apply(ev); err != nil {
			t.Fatal(err)
		}
	}
	apply(Event{At: 200, Kind: "aim", Person: "ana", ID: "r2", Var: "temperature", Value: "22", Ref: "make it 22 in the lab"})
	if cold() < 0.95 || warm() > 0.05 || aimed() != 1 {
		t.Fatalf("20.3 with 22 wanted is under it: cold %v warm %v aimed %v", cold(), warm(), aimed())
	}
	if h.Hash() == noGoal {
		t.Fatal("the goal is not in the hash")
	}
	if v := h.W.Var("r2", "temperature"); v.G.Mean > 20.5 || v.Src.Kind != "sensor" {
		t.Fatalf("the goal was taken for a reading: %+v", v)
	}
	if g := h.W.Var("r2", "temperature_goal"); g.Src.Kind != "person" || g.Src.Who != "ana" || g.Src.Ref == "" {
		t.Fatalf("who set it: %+v", g.Src)
	}
	apply(Event{At: 210, Kind: "aim", Person: "ana", ID: "r2", Var: "temperature", Value: "18"})
	if cold() > 0.05 || warm() < 0.95 {
		t.Fatalf("20.3 with 18 wanted is over it: cold %v warm %v", cold(), warm())
	}
	snap, err := h.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	h2 := wired(t)
	if err := h2.Restore(snap); err != nil {
		t.Fatal(err)
	}
	if h2.Hash() != h.Hash() || h2.B.Weight("warm")([]string{"r2"}, nil) < 0.95 {
		t.Fatal("a restored world lost the goal")
	}
	apply(Event{At: 220, Kind: "aim", Person: "ana", ID: "r2", Var: "temperature"})
	if cold() > 0.05 || warm() > 0.05 || aimed() != 0 || h.Hash() != noGoal {
		t.Fatalf("taken back: cold %v warm %v aimed %v, hash as before %v", cold(), warm(), aimed(), h.Hash() == noGoal)
	}
	for _, bad := range []Event{
		{At: 230, Kind: "aim", Person: "assistant", ID: "r2", Var: "temperature", Value: "22"},
		{At: 230, Kind: "aim", Person: "ana", ID: "r2", Var: "temperature", Value: "warm"},
		{At: 230, Kind: "aim", Person: "ana", ID: "home", Var: "mode", Value: "22"},
	} {
		if _, err := h.Apply(bad); err == nil {
			t.Fatalf("%+v was taken", bad)
		}
	}
	_ = before
}
