package home

import (
	"bytes"
	"encoding/base64"
	"encoding/gob"
	"encoding/json"
	"io"
	"os"
	"reflect"
	"testing"
)

// story: commands that are obeyed, replaced, not obeyed, and one that still waits at the end.
func story(t *testing.T, h *Home) {
	t.Helper()
	ev := func(e Event) {
		if _, err := h.Apply(e); err != nil {
			t.Fatal(err)
		}
	}
	state := func(at float64, entity, s string) {
		x := st(entity, s)
		ev(Event{At: at, Kind: "ha_state", HA: &x})
	}
	cmd := func(at float64, id, v string) { ev(Event{At: at, Kind: "command", ID: id, Var: "power", Value: v}) }
	state(1, "light.lab", "off")
	cmd(2, "l3", "on")
	state(3, "light.lab", "on")
	cmd(4, "l3", "off")
	cmd(5, "l3", "on")
	ev(Event{At: 40, Kind: "settle"})
	cmd(50, "l3", "off")
	state(51, "light.lab", "on")
	ev(Event{At: 55, Kind: "settle"})
}

// With receipts off the world is what it was before there were any. The wanted values are from that code (afc3e5f),
// not from this one: the hash after a story with a waiting command, the shape of a snapshot (gob writes every type's
// field names), how an event is kept, and a snapshot that code made.
func TestWithReceiptsOffNothingChanges(t *testing.T) {
	h := wired(t)
	story(t, h)
	shape := "" // gob's own bytes also depend on which types a process wrote first
	for _, v := range []any{snapshot{}, pendSnap{}, radarSnap{}} {
		for i, ty := 0, reflect.TypeOf(v); i < ty.NumField(); i++ {
			shape += ty.Name() + "." + ty.Field(i).Name + " " + ty.Field(i).Type.String() + "; "
		}
	}
	x := st("light.lab", "on")
	kept, _ := json.Marshal(Event{At: 1, Kind: "ha_state", HA: &x})
	cmd, _ := json.Marshal(Event{At: 1, Kind: "command", ID: "l3", Var: "power", Value: "on"})
	got := map[string]string{"hash": h.Hash(), "shape": shape, "state": string(kept), "command": string(cmd)}
	if snap, err := h.Snapshot(); err != nil {
		t.Fatal(err)
	} else {
		var one snapshot
		var more map[string]any
		d := gob.NewDecoder(bytes.NewReader(snap))
		if err := d.Decode(&one); err != nil {
			t.Fatal(err)
		}
		if err := d.Decode(&more); err != io.EOF {
			t.Errorf("a snapshot has something after its one value: %v", err)
		}
	}
	const file = "testdata/receipts-off.json"
	if os.Getenv("RECEIPTS_OFF_RECORD") != "" { // only ever with the code from before receipts (2026-12-06: the shape alone gained the watches, by hand: an older snapshot has none and restores to the same hash; 2026-12-12: recorded again when a pending command came to keep the belief before it, for a refusal: its command and state outputs unchanged, its hash, shape and snapshot new; 2026-12-18: recorded again when a device state came to be read at R 0.99, so a change read once is sure: its outputs and shape unchanged, its hash and snapshot new)
		snap, err := h.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		got["snapshot"] = base64.StdEncoding.EncodeToString(snap)
		out, _ := json.MarshalIndent(got, "", " ")
		os.MkdirAll("testdata", 0o755)
		os.WriteFile(file, append(out, '\n'), 0o644)
		return
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	for k, v := range got {
		if want[k] != v || v == "" {
			t.Errorf("%s: %q, was %q", k, v, want[k])
		}
	}
	old, err := base64.StdEncoding.DecodeString(want["snapshot"])
	if err != nil || len(old) == 0 {
		t.Fatal("no old snapshot: ", err)
	}
	r := wired(t)
	if err := r.Restore(old); err != nil || r.Hash() != want["hash"] {
		t.Errorf("the old snapshot: %v, hash %s", err, r.Hash())
	}
}
