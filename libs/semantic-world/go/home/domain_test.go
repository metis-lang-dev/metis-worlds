package home

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// The log shapes (nina-split step 2), as nina's logs have them, with made-up ids: shape-ha is a desktop's (Home
// Assistant's states as ha_state lines, a person's statements, the schedule, the quiet settings, the taste);
// shape-reading is the same log with its states written as readings; shape-found is a phone's (a plugin's home as
// discovered, a member's subject and deed).

func logLines(t *testing.T, path string) [][]byte {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out [][]byte
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" {
			out = append(out, []byte(l))
		}
	}
	return out
}

// replayed folds a log into H, through Apply (as the host does today) or as semworld's events through Take.
func replayed(t *testing.T, h *Home, lines [][]byte, asDomain bool) *Home {
	t.Helper()
	for i, l := range lines {
		if asDomain {
			n, err := sw.Decode(l)
			if err != nil {
				t.Fatalf("line %d: %v", i+1, err)
			}
			if _, err := h.Take(n); err != nil {
				t.Fatalf("line %d (%s) through Take: %v", i+1, n.Kind, err)
			}
			continue
		}
		var ev Event
		if err := json.Unmarshal(l, &ev); err != nil {
			t.Fatalf("line %d: %v", i+1, err)
		}
		if _, err := h.Apply(ev); err != nil {
			t.Fatalf("line %d (%s) through Apply: %v", i+1, ev.Kind, err)
		}
	}
	return h
}

func TestAnOldHAStateLogAndItsReadingTwinFoldToTheSameWorld(t *testing.T) {
	old := replayed(t, wired(t), logLines(t, "testdata/shape-ha.jsonl"), false)
	twin := replayed(t, wired(t), logLines(t, "testdata/shape-reading.jsonl"), false)
	if old.Hash() != twin.Hash() {
		t.Fatalf("the ha_state log folds to %s, its reading twin to %s", old.Hash(), twin.Hash())
	}
	if old.Hash() == wired(t).Hash() {
		t.Fatal("the log changed nothing: the comparison proves nothing")
	}
}

// CONTROL: a reading is taken, not passed over: the twin with one reading changed is another world.
func TestAReadingTwinWithOneValueChangedIsAnotherWorld(t *testing.T) {
	lines := logLines(t, "testdata/shape-reading.jsonl")
	changed := false
	for i, l := range lines {
		if strings.Contains(string(l), `"at":1060,"kind":"reading","id":"light.lab","value":"on"`) {
			lines[i] = []byte(strings.Replace(string(l), `"value":"on"`, `"value":"off"`, 1))
			changed = true
		}
	}
	if !changed {
		t.Fatal("the fixture has no reading at 1060 to change")
	}
	a := replayed(t, wired(t), logLines(t, "testdata/shape-reading.jsonl"), false)
	b := replayed(t, wired(t), lines, false)
	if a.Hash() == b.Hash() {
		t.Fatal("a different reading folded to the same world")
	}
}

func TestEachLogShapeFoldsTheSameThroughTakeAsThroughApply(t *testing.T) {
	for _, c := range []struct {
		file string
		home func(*testing.T) *Home
	}{
		{"testdata/shape-ha.jsonl", wired},
		{"testdata/shape-reading.jsonl", wired},
		{"testdata/shape-found.jsonl", found},
	} {
		t.Run(c.file, func(t *testing.T) {
			lines := logLines(t, c.file)
			applied := replayed(t, c.home(t), lines, false)
			taken := replayed(t, c.home(t), lines, true)
			if applied.Hash() != taken.Hash() {
				t.Fatalf("through Apply %s, through Take %s", applied.Hash(), taken.Hash())
			}
			if applied.Hash() == c.home(t).Hash() {
				t.Fatal("the log changed nothing")
			}
		})
	}
}

func TestADeedTakenAsADomainEventGivesItsOrders(t *testing.T) {
	h := found(t)
	var orders []Order
	for _, l := range logLines(t, "testdata/shape-found.jsonl") {
		n, err := sw.Decode(l)
		if err != nil {
			t.Fatal(err)
		}
		out, err := h.Take(n)
		if err != nil {
			t.Fatalf("%s: %v", n.Kind, err)
		}
		if n.Kind == "act" {
			o, ok := out.Ext.(*Out)
			if !ok {
				t.Fatalf("the act's Out.Ext is %T, not the home's *Out", out.Ext)
			}
			if len(o.Orders) != len(out.Orders) {
				t.Fatalf("the home's orders %v, semworld's %v", o.Orders, out.Orders)
			}
			orders = out.Orders // semworld's own: a host needs no home type to carry them
		}
	}
	if len(orders) != 1 || orders[0].Entity != "light.fake_studio_lamp" || orders[0].Act != "turn_on" {
		t.Fatalf("orders %+v, want the studio lamp turned on", orders)
	}
}

func TestAReadingOfASourceNotOnTheMapChangesNothing(t *testing.T) {
	h := replayed(t, wired(t), logLines(t, "testdata/shape-reading.jsonl"), false)
	before := h.Hash()
	apply(t, h, Event{At: 1200, Kind: "reading", ID: "sensor.made_up_nowhere", Value: "12"})
	if h.Hash() != before {
		t.Fatal("a reading of a source the home does not have changed the world")
	}
	// CONTROL: one of its own sources, at a new value, does.
	apply(t, h, Event{At: 1201, Kind: "reading", ID: "light.lab", Value: "off"})
	if h.Hash() == before {
		t.Fatal("a reading of the lab light, now off, changed nothing")
	}
}

func TestAnHAStateWithoutAStateIsStillRefused(t *testing.T) {
	if _, err := wired(t).Apply(Event{At: 1, Kind: "ha_state"}); err == nil || err.Error() != "home: ha_state without a state" {
		t.Fatalf("err %v", err)
	}
	if _, err := wired(t).Apply(Event{At: 1, Kind: "reading"}); err == nil {
		t.Fatal("a reading without its source was taken")
	}
}

func TestANeutralEventsFaultIsSaidInTheHomesWords(t *testing.T) {
	for kind, want := range map[string]string{
		"item":     "home: item without an item",
		"schedule": "home: schedule without an entry",
		"watch":    "home: watch without a watch",
	} {
		if _, err := wired(t).Apply(Event{At: 1, Kind: kind}); err == nil || err.Error() != want {
			t.Errorf("%s: err %v, want %q", kind, err, want)
		}
	}
	if _, err := wired(t).Apply(Event{At: 1, Kind: "aim", ID: "lab", Var: "temperature", Value: "warm"}); err == nil ||
		err.Error() != `home: a goal is a number, not "warm"` {
		t.Errorf("aim: err %v", err)
	}
}

func TestLiftedReadsAnHAStateAsAReadingAndLeavesTheRest(t *testing.T) {
	ev := Lifted(Event{At: 5, Kind: "ha_state", HA: &HAState{EntityID: "light.lab", State: "on",
		Attributes: map[string]any{"brightness": 3.0}, Updated: 4}})
	if ev.Kind != "reading" || ev.ID != "light.lab" || ev.Value != "on" || ev.Taken != 4 || ev.HA != nil ||
		ev.Attrs["brightness"] != 3.0 {
		t.Fatalf("lifted %+v", ev)
	}
	tell := Event{At: 5, Kind: "tell", ID: "place", Var: "lives_in", Value: "x"}
	if got := Lifted(tell); got.Kind != "tell" || got.Value != "x" {
		t.Fatalf("a tell became %+v", got)
	}
}
