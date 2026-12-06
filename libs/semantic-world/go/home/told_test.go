package home

import "testing"

// What she was told is the world's: a person's statement kept on its entry with who said it and when, never by her
// own word; a later word replaces it; it can be taken back and can have an end; somebody not known yet comes to be
// known by it; it is in the hash and the snapshot, and a world told nothing hashes as before.
func TestWhatSheWasToldIsKeptByTheWorld(t *testing.T) {
	h := wired(t)
	nothing := h.Hash()
	apply := func(ev Event) error {
		_, err := h.Apply(ev)
		return err
	}
	if err := apply(Event{At: 100, Kind: "tell", Person: "the person", ID: "person_ana", Var: "named", Value: "Ana", Ref: "I'm Ana"}); err != nil {
		t.Fatal(err)
	}
	s, ok := h.W.Told("person_ana", "named", 101)
	if !ok || s.Value != "Ana" || s.Who != "the person" || s.Ref != "I'm Ana" || s.At != 100 {
		t.Fatalf("told: %+v %v", s, ok)
	}
	if e := h.W.Entries["person_ana"]; e == nil || e.Kind != "agent" {
		t.Fatalf("she did not come to be known: %+v", e)
	}
	if h.Hash() == nothing {
		t.Fatal("a statement is not in the hash")
	}
	if err := apply(Event{At: 110, Kind: "tell", Person: "assistant", ID: "person_ana", Var: "named", Value: "Anna"}); err == nil {
		t.Fatal("her own word was kept as a statement")
	}
	// a part here, for a while: it stands until its end
	if err := apply(Event{At: 120, Kind: "tell", Person: "the person", ID: "person_ana", Var: "part", Value: "administrator", Until: 500}); err != nil {
		t.Fatal(err)
	}
	if _, ok := h.W.Told("person_ana", "part", 499); !ok {
		t.Fatal("it does not stand before its end")
	}
	if _, ok := h.W.Told("person_ana", "part", 500); ok {
		t.Fatal("it stands after its end")
	}
	if n := len(h.W.Tolds(130)); n != 2 {
		t.Fatalf("%d statements stand", n)
	}
	if err := apply(Event{At: 125, Kind: "tell", Person: "the person", ID: "person_ana", Var: "part", Value: "administrator", Until: 120}); err == nil {
		t.Fatal("a statement that had ended was kept")
	}
	// a later word replaces it; the snapshot carries it
	if err := apply(Event{At: 140, Kind: "tell", Person: "the person", ID: "person_ana", Var: "named", Value: "Maria", Ref: "no, I'm Maria"}); err != nil {
		t.Fatal(err)
	}
	if s, _ := h.W.Told("person_ana", "named", 141); s.Value != "Maria" {
		t.Fatalf("not replaced: %+v", s)
	}
	told := h.Hash()
	snap, err := h.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	g := wired(t)
	if err := g.Restore(snap); err != nil {
		t.Fatal(err)
	}
	if g.Hash() != told {
		t.Fatal("the snapshot does not carry what she was told")
	}
	// taken back, both: only that somebody is known remains
	for _, rel := range []string{"named", "part"} {
		if err := apply(Event{At: 150, Kind: "tell", Person: "the person", ID: "person_ana", Var: rel}); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(h.W.Tolds(151)); n != 0 {
		t.Fatalf("%d statements stand after they were taken back", n)
	}
}
