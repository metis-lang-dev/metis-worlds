package home

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pluginMap: the wired map, the lab light and thermometer brought by Tuya, the lab's ventilation by Prana.
func pluginMap(t *testing.T, sources bool) *Home {
	t.Helper()
	b, err := os.ReadFile("../testdata/home.wired.map.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if sources {
		m["units"].(map[string]any)["u2"].(map[string]any)["source"] = "prana"
		m["lights"].(map[string]any)["l3"].(map[string]any)["source"] = "tuya"
		m["thermometers"].(map[string]any)["r2"].(map[string]any)["source"] = "tuya" // the lab's thermometer too
	}
	f := filepath.Join(t.TempDir(), "home.map.json")
	b, _ = json.Marshal(m)
	if err := os.WriteFile(f, b, 0o644); err != nil {
		t.Fatal(err)
	}
	mp, err := LoadMap(f)
	if err != nil {
		t.Fatal(err)
	}
	return New(mp, DefaultParams)
}

// A plugin's state is in her world (the user, 2026-12-11: "if Tuya is not logged in … the person, the director,
// everybody knows the state of the plugin"): Tuya not signed in puts its own devices' feed down, says so in its line
// and in theirs (its light's, its thermometer's), and is on the port plugin(P, K); Prana's unit is untouched; signed in again, its devices
// answer. A stopped module says so, and its link is not said beside it. CONTROLS: a world with no plugin event has no
// plugin entry, and the providers named in the map change no hash.
func TestAPluginsStateIsInHerWorldAndPutsOnlyItsDevicesDown(t *testing.T) {
	h := pluginMap(t, true)
	if g, plain := pluginMap(t, true), pluginMap(t, false); g.Hash() != plain.Hash() {
		t.Fatal("CONTROL: naming the providers in the map changed the hash")
	}
	at := 10.0
	apply := func(ev Event) {
		t.Helper()
		at += 1
		ev.At = at
		if _, err := h.Apply(ev); err != nil {
			t.Fatalf("%s: %v", ev.Kind, err)
		}
	}
	read := func() {
		apply(Event{Kind: "ha_state", HA: &HAState{EntityID: "light.lab", State: "on"}})
		apply(Event{Kind: "ha_state", HA: &HAState{EntityID: "fan.lab_supply_fan", State: "on", Attributes: map[string]any{"percentage": 50}}})
		apply(Event{Kind: "ha_state", HA: &HAState{EntityID: "fan.lab_extract_fan", State: "on", Attributes: map[string]any{"percentage": 50}}})
		apply(Event{Kind: "ha_state", HA: &HAState{EntityID: "sensor.lab_temperature", State: "21.0"}})
		apply(Event{Kind: "settle"})
	}
	read()
	if h.W.Entries[PluginPrefix+"tuya"] != nil {
		t.Fatal("CONTROL: a plugin entry before any plugin event")
	}
	before := h.State()
	if !before.Lights["l3"].OK || !before.Units["u2"].OK {
		t.Fatalf("before: lab light %+v, lab unit %+v", before.Lights["l3"], before.Units["u2"])
	}
	nothing := h.Hash()
	apply(Event{Kind: "plugin", ID: "tuya", Var: "link", Value: "unsigned", Ref: "its token was refused; sign in again on Settings, Tuya"})
	apply(Event{Kind: "settle"})
	if h.Hash() == nothing {
		t.Fatal("a plugin's state is not in the hash")
	}
	s := h.State()
	if s.Lights["l3"].OK || !s.Units["u2"].OK {
		t.Fatalf("Tuya unsigned: lab light %+v (want not ok), lab unit %+v (want ok)", s.Lights["l3"], s.Units["u2"])
	}
	if l := line(h, at, "plugin_tuya.link"); !strings.Contains(l, "not signed in") || !strings.Contains(l, "sign in again on Settings, Tuya") {
		t.Fatalf("the plugin's line: %q", l)
	}
	if l := line(h, at, "l3.power"); !strings.Contains(l, "its plugin tuya: not signed in") || !strings.Contains(l, "no fresh reading possible") {
		t.Fatalf("its light's line: %q", l)
	}
	if l := line(h, at, "r2.temperature"); !strings.Contains(l, "lab temperature (its plugin tuya: not signed in") || !strings.Contains(l, "no fresh reading possible") {
		t.Fatalf("its thermometer's line: %q", l)
	}
	if l := line(h, at, "u2.power"); strings.Contains(l, "plugin") {
		t.Fatalf("Prana's unit is told of Tuya: %q", l)
	}
	if p, words, down := h.Unwell("l3"); !down || p != "tuya" || words != "lab light, its plugin tuya: not signed in: it needs a sign-in (its token was refused; sign in again on Settings, Tuya)" {
		t.Fatalf("Unwell(l3): %q %q %v", p, words, down)
	}
	if _, _, down := h.Unwell("u2"); down {
		t.Fatal("CONTROL: Unwell(u2), Prana's unit")
	}
	if h.B.Weight("reachable")([]string{"l3"}, nil) != 0 || h.B.Weight("reachable")([]string{"u2"}, nil) == 0 {
		t.Fatal("the reachable port disagrees with State's ok")
	}
	w := h.B.Weight("plugin")
	if w([]string{"tuya", "unsigned"}, nil) != 1 || w([]string{"tuya", "unreachable"}, nil) != 0 {
		t.Fatalf("port plugin(tuya, ·): unsigned %v, unreachable %v", w([]string{"tuya", "unsigned"}, nil), w([]string{"tuya", "unreachable"}, nil))
	}
	apply(Event{Kind: "plugin", ID: "tuya", Var: "link", Value: "well"})
	read()
	if s := h.State(); !s.Lights["l3"].OK {
		t.Fatalf("signed in again: lab light %+v", s.Lights["l3"])
	}
	// never set up (no account given yet) is a state of its own: its devices are away as for a lapsed sign-in, and
	// its words say so without a fault
	apply(Event{Kind: "plugin", ID: "tuya", Var: "link", Value: "unset", Ref: "no account yet; add one on Settings, Tuya"})
	apply(Event{Kind: "settle"})
	if s := h.State(); s.Lights["l3"].OK || !s.Units["u2"].OK {
		t.Fatalf("Tuya unset: lab light %+v (want not ok), lab unit %+v (want ok)", s.Lights["l3"], s.Units["u2"])
	}
	if l := line(h, at, "plugin_tuya.link"); !strings.Contains(l, "not set up yet") || strings.Contains(l, "signed in") {
		t.Fatalf("the unset plugin's line: %q", l)
	}
	if w([]string{"tuya", "unset"}, nil) != 1 || w([]string{"tuya", "unsigned"}, nil) != 0 {
		t.Fatalf("port plugin(tuya, ·): unset %v, unsigned %v", w([]string{"tuya", "unset"}, nil), w([]string{"tuya", "unsigned"}, nil))
	}
	apply(Event{Kind: "plugin", ID: "tuya", Var: "link", Value: "well"})
	read()
	if s := h.State(); !s.Lights["l3"].OK {
		t.Fatalf("set up: lab light %+v", s.Lights["l3"])
	}
	if _, _, down := h.Unwell("l3"); down || h.B.Weight("reachable")([]string{"l3"}, nil) == 0 {
		t.Fatal("signed in again: still unwell, or not reachable")
	}
	if l := line(h, at, "l3.power"); strings.Contains(l, "plugin") || strings.Contains(l, "no fresh reading") {
		t.Fatalf("its light's line once well: %q", l)
	}
	if l := line(h, at, "r2.temperature"); strings.Contains(l, "plugin") || strings.Contains(l, "no fresh reading") {
		t.Fatalf("its thermometer's line once well: %q", l)
	}
	apply(Event{Kind: "plugin", ID: "tuya", Var: "module", Value: "stopped", Ref: "removed from her market"})
	if l := line(h, at, "plugin_tuya.module"); !strings.Contains(l, "stopped") {
		t.Fatalf("a stopped module's line: %q", l)
	}
	if l := line(h, at, "plugin_tuya.link"); l != "" {
		t.Fatalf("a stopped plugin's link is said: %q", l)
	}
	if h.State().Lights["l3"].OK {
		t.Fatal("a stopped plugin's light is ok")
	}
	for _, bad := range []Event{{Kind: "plugin", ID: "tuya", Var: "link", Value: "angry"},
		{Kind: "plugin", ID: "tuya", Var: "mood", Value: "well"}, {Kind: "plugin", ID: "tu.ya", Var: "link", Value: "well"},
		{Kind: "plugin", ID: "", Var: "module", Value: "running"}} {
		bad.At = at
		if _, err := h.Apply(bad); err == nil {
			t.Fatalf("refused: %+v", bad)
		}
	}
	// the snapshot carries it
	snap, err := h.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	g := pluginMap(t, true)
	if err := g.Restore(snap); err != nil {
		t.Fatal(err)
	}
	if g.Hash() != h.Hash() || g.State().Lights["l3"].OK {
		t.Fatal("restored: the plugin's state is not carried")
	}
}
