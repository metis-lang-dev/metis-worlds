package home

import (
	"bytes"
	"math"
	"reflect"
	"testing"
)

// TestASnapshotContinuesTheDay: at every point of the day, a world restored from a snapshot
// hashes as the original and, given the rest of the day, gives the same checkpoints and outputs
// as the world that never stopped.
func TestASnapshotContinuesTheDay(t *testing.T) {
	evs := dayEvents(t)
	full := run(t, evs)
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
			out, err := r.Apply(evs[i])
			if err != nil {
				t.Fatalf("cut %d, event %d: %v", cut, i, err)
			}
			if r.Hash() != full.Hashes[i] {
				t.Fatalf("cut %d: after event %d (%s) the restored world differs", cut, i, evs[i].Kind)
			}
			if !reflect.DeepEqual(out, full.Outs[i]) {
				t.Fatalf("cut %d: event %d's output differs:\n%+v\n%+v", cut, i, out, full.Outs[i])
			}
		}
	}
}

// TestARestoreRefusesAnotherWorld: a snapshot of a world built otherwise does not restore.
func TestARestoreRefusesAnotherWorld(t *testing.T) {
	h := dayHome(t)
	snap, _ := h.Snapshot()
	// damage the world's data, not gob's description of its types (a field of a type it no longer has is
	// skipped): a letter of a light's name
	i := bytes.Index(snap, []byte("living room li"))
	if i < 0 {
		t.Fatal("CONTROL: no light's name in the snapshot")
	}
	snap[i+3] ^= 0x20
	if err := dayHome(t).Restore(snap); err == nil {
		t.Fatal("a damaged snapshot restored")
	}
}

// A reading refused as an outlier, and waiting for a second that agrees (semworld ObserveGauss: the room moved), is
// part of what she holds: a world restored from a snapshot taken between the two re-acquires at the second as the
// live one does, and hashes as it (nina-controller, 2026-12-15). Without it the restored world judges the second a
// first outlier, and with a sensor that reports only on change it holds the room as it was.
func TestASnapshotKeepsARefusedReading(t *testing.T) {
	hum := func(at float64, v string) Event {
		return Event{At: at, Kind: "ha_state", HA: &HAState{EntityID: "sensor.lab_humidity", State: v,
			Attributes: map[string]any{"unit_of_measurement": "%", "device_class": "humidity"}}}
	}
	settled := []Event{hum(100, "78"), hum(105, "78.5"), hum(110, "78"), hum(115, "77.5"), hum(120, "78")}
	live := dayHome(t)
	for _, ev := range append(settled, hum(125, "60")) { // the first of the move: refused
		if _, err := live.Apply(ev); err != nil {
			t.Fatal(err)
		}
	}
	snap, err := live.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	r := dayHome(t)
	if err := r.Restore(snap); err != nil {
		t.Fatal(err)
	}
	for _, h := range []*Home{live, r} {
		if _, err := h.Apply(hum(130, "59")); err != nil {
			t.Fatal(err)
		}
	}
	mean := func(h *Home) float64 { h.W.Lock(); defer h.W.Unlock(); return h.W.Var("r2", "humidity").G.Mean }
	if math.Abs(mean(live)-59) > 0.5 {
		t.Fatalf("the live world did not re-acquire: %.1f", mean(live))
	}
	if mean(r) != mean(live) || r.Hash() != live.Hash() {
		t.Fatalf("the restored world believes %.1f, the live one %.1f (hashes %s, %s)", mean(r), mean(live), r.Hash(), live.Hash())
	}
}
