package home

import (
	"testing"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// A service's statement about a thing it holds (a journey the person settled on, read again on the world's
// schedule): kept on its own entry with whose it is and its words; a watch on it fires on its change from no to yes,
// once; never on a variable that is not a service's; the entry forgotten once the thing is let go (plagiator,
// 2026-12-09: nina-narratives ontology/fields/travel.yaml watch:). CONTROLS: a statement repeated fires nothing; a
// world stated nothing hashes as before.
func TestAServicesStatementIsKeptWatchedAndForgotten(t *testing.T) {
	h := wired(t)
	nothing := h.Hash()
	if g := wired(t); g.Hash() != nothing {
		t.Fatal("CONTROL: two worlds stated nothing hash differently")
	}
	at := 1000.0
	apply := func(ev Event) Out {
		t.Helper()
		ev.At = at
		o, err := h.Apply(ev)
		if err != nil {
			t.Fatalf("%s: %v", ev.Kind, err)
		}
		return o
	}
	fired := func() []sw.Changed { at += 5; return apply(Event{Kind: "settle"}).Changed }
	key := "journey_t1.disrupted"
	apply(Event{Kind: "state", Member: "Transitous", ID: "journey_t1", Var: "disrupted", Value: "no", Ref: "on time"})
	apply(Event{Kind: "watch", Watch: &sw.Watch{Owner: "held", Slot: "journey_t1", Key: key, From: "no", To: "yes"}})
	if c := fired(); len(c) != 0 {
		t.Fatalf("fired on its starting point: %v", c)
	}
	v := h.W.Var("journey_t1", "disrupted")
	if v == nil || v.Src.Kind != "service" || v.Src.Who != "Transitous" || v.Src.Ref != "on time" || v.P("") > 0.1 {
		t.Fatalf("kept: %+v", v)
	}
	if h.Hash() == nothing {
		t.Fatal("a statement is not in the hash")
	}
	apply(Event{Kind: "state", Member: "Transitous", ID: "journey_t1", Var: "disrupted", Value: "no", Ref: "on time"})
	if c := fired(); len(c) != 0 {
		t.Fatalf("CONTROL: the same statement again fired %v", c)
	}
	apply(Event{Kind: "state", Member: "Transitous", ID: "journey_t1", Var: "disrupted", Value: "yes", Ref: "RE 3: cancelled"})
	c := fired()
	if len(c) != 1 || c[0].Watch.Owner != "held" || c[0].Was != "no" || c[0].Is != "yes" {
		t.Fatalf("its change to yes: %+v", c)
	}
	if c := fired(); len(c) != 0 {
		t.Fatalf("fired twice: %v", c)
	}
	// the snapshot carries it
	snap, err := h.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	g := wired(t)
	if err := g.Restore(snap); err != nil || g.Hash() != h.Hash() {
		t.Fatalf("restored: %v", err)
	}
	// refused: no service, not yes or no, a dot, an entry that is not a service's (her own)
	apply(Event{Kind: "strain", ID: "voice", Value: "well"})
	for _, ev := range []Event{
		{Kind: "state", ID: "journey_t1", Var: "disrupted", Value: "yes"},
		{Kind: "state", Member: "Transitous", ID: "journey_t1", Var: "disrupted", Value: "maybe"},
		{Kind: "state", Member: "Transitous", ID: "journey.t1", Var: "disrupted", Value: "yes"},
		{Kind: "state", Member: "Transitous", ID: Self, Var: "voice", Value: "yes"},
	} {
		ev.At = at
		if _, err := h.Apply(ev); err == nil {
			t.Errorf("kept: %+v", ev)
		}
	}
	// forgotten once let go; an entry with anything else on it stays
	apply(Event{Kind: "unwatch", Member: "held", ID: "journey_t1"})
	apply(Event{Kind: "forget", ID: "journey_t1"})
	if h.W.Entries["journey_t1"] != nil {
		t.Fatal("not forgotten")
	}
	if _, err := h.Apply(Event{At: at, Kind: "forget", ID: Self}); err == nil || h.W.Entries[Self] == nil {
		t.Fatalf("CONTROL: her own entry forgotten: %v", err)
	}
}
