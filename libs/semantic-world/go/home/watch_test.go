package home

import (
	"reflect"
	"testing"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// watchDay: the day's events with watches in them: her own voice going offline (the strain a failed call
// leaves: a watch needs no signal of its own for it), every write of it, one cancelled.
func watchDay(t *testing.T) []Event {
	evs := dayEvents(t)
	t0 := evs[0].At
	key := Self + ".voice"
	out := []Event{
		{At: t0, Kind: "strain", ID: "voice", Value: "well"},
		{At: t0, Kind: "watch", Watch: &sw.Watch{Owner: "routines", Slot: "r1", Subject: "her voice is gone", Key: key, To: "offline"}},
		{At: t0, Kind: "watch", Watch: &sw.Watch{Owner: "routines", Slot: "r2", Key: key, From: "offline", To: "well"}},
		{At: t0, Kind: "watch", Watch: &sw.Watch{Owner: "routines", Slot: "r3", Key: key}},
		{At: t0, Kind: "watch", Watch: &sw.Watch{Owner: "routines", Slot: "r4", Key: key, To: "offline"}},
		{At: t0, Kind: "unwatch", Member: "routines", ID: "r4"},
	}
	n := 0
	for _, ev := range evs {
		out = append(out, ev)
		if ev.Kind != "settle" {
			continue
		}
		n++
		switch n {
		case 3, 4, 5: // three failed calls in a row: sure by the second
			out = append(out, Event{At: ev.At, Kind: "strain", ID: "voice", Value: "offline", Ref: "503"})
		case 8:
			out = append(out, Event{At: ev.At, Kind: "strain", ID: "voice", Value: "well"})
		}
	}
	return out
}

// TestTheWatchesAreTheWorlds: a change is handed out at the world's settle, each firing in one settle's Out only,
// and a world restored from a snapshot at any point carries the watches on as the one that never stopped.
func TestTheWatchesAreTheWorlds(t *testing.T) {
	evs := watchDay(t)
	full := run(t, evs)
	fired := map[string]int{}
	var order []string
	for i, o := range full.Outs {
		if len(o.Changed) > 0 && evs[i].Kind != "settle" {
			t.Fatalf("event %d (%s) has changes", i, evs[i].Kind)
		}
		for _, c := range o.Changed {
			fired[c.Watch.Slot]++
			if c.Watch.Slot != "r3" {
				order = append(order, c.Watch.Slot+":"+c.Was+">"+c.Is)
			}
		}
	}
	t.Logf("fired %v: %v", fired, order)
	if !reflect.DeepEqual(order, []string{"r1:well>offline", "r2:offline>well"}) || fired["r4"] != 0 {
		t.Fatalf("fired %v: %v", fired, order)
	}
	if fired["r3"] < 3 {
		t.Fatalf("the occurrence watch counted %d writes of her voice's strain", fired["r3"])
	}
	for cut := 0; cut < len(evs); cut += 7 {
		h := dayHome(t)
		for _, ev := range evs[:cut] {
			h.Apply(ev)
		}
		snap, err := h.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		r := dayHome(t)
		if err := r.Restore(snap); err != nil {
			t.Fatalf("cut %d: %v", cut, err)
		}
		for i := cut; i < len(evs); i++ {
			out, _ := r.Apply(evs[i])
			if r.Hash() != full.Hashes[i] || !reflect.DeepEqual(out, full.Outs[i]) {
				t.Fatalf("cut %d: event %d (%s) differs", cut, i, evs[i].Kind)
			}
		}
		k := New(dayHome(t).M, DefaultParams)
		if err := k.RestoreTaste(snap); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(k.W.Watches.Entries, h.W.Watches.Entries) {
			t.Fatalf("cut %d: RestoreTaste: %+v, want %+v", cut, k.W.Watches.Entries, h.W.Watches.Entries)
		}
	}
}

// TestAWorldWithoutWatchesHashesAsBefore: the watches add nothing to a checkpoint until one is set, so the logs
// and snapshots of before replay to the same hashes.
func TestAWorldWithoutWatchesHashesAsBefore(t *testing.T) {
	h := dayHome(t)
	if got := h.W.Watches.HashText(); got != "" {
		t.Fatalf("an empty set hashes as %q", got)
	}
}
