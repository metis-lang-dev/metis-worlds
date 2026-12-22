package semworld

import (
	"bufio"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestEveryLogLineComesBackTheSameThroughDecodeAndEncode(t *testing.T) {
	ext := map[string]bool{}
	for _, file := range []string{"shape-ha.jsonl", "shape-reading.jsonl", "shape-found.jsonl"} {
		f, err := os.Open("testdata/" + file) // the event shapes (home's, before it moved to nina-home in nina-split step 8)
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			ev, err := Decode([]byte(line))
			if err != nil {
				t.Fatalf("%s: %v", file, err)
			}
			for k := range ev.Ext {
				ext[k] = true
			}
			back, err := Encode(ev)
			if err != nil {
				t.Fatalf("%s: %v", file, err)
			}
			var a, b any
			_ = json.Unmarshal([]byte(line), &a)
			_ = json.Unmarshal(back, &b)
			if !reflect.DeepEqual(a, b) {
				t.Errorf("%s:\n in  %s\n out %s", file, line, back)
			}
		}
		f.Close()
	}
	for _, k := range []string{"ha", "home"} { // the domain's own fields, kept as they came
		if !ext[k] {
			t.Errorf("no line kept %q in Ext", k)
		}
	}
	for _, k := range []string{"kind", "at", "id", "value", "attrs", "sched", "pref", "sel", "do"} { // the event's own, never Ext
		if ext[k] {
			t.Errorf("%q went to Ext", k)
		}
	}
}

func TestEncodeRefusesAnExtKeyThatIsAnEventsOwnField(t *testing.T) {
	_, err := Encode(Event{At: 1, Kind: "x", Ext: map[string]json.RawMessage{"value": json.RawMessage(`"y"`)}})
	if err == nil {
		t.Fatal("Ext's value was written over the event's")
	}
	// CONTROL: a key of the domain's own is written.
	b, err := Encode(Event{At: 1, Kind: "x", Ext: map[string]json.RawMessage{"cabin": json.RawMessage(`{"seat":"driver"}`)}})
	if err != nil || !strings.Contains(string(b), `"cabin":{"seat":"driver"}`) {
		t.Fatalf("%s %v", b, err)
	}
}

func TestANeutralEventIsFoldedAndADomainsIsLeft(t *testing.T) {
	w := New()
	handled, err := ApplyNeutral(w, Event{At: 1, Kind: "schedule", Sched: &Sched{Owner: "agenda", Slot: "s1", Cron: "0 9 * * *"}})
	if !handled || err != nil {
		t.Fatalf("schedule: handled %v, err %v", handled, err)
	}
	if _, ok := w.Sched.Get("agenda", "s1"); !ok {
		t.Fatal("the entry was not set")
	}
	for _, kind := range []string{"settle", "reading", "command", "discovered"} {
		if handled, _ := ApplyNeutral(w, Event{At: 2, Kind: kind}); handled {
			t.Errorf("%s was folded as neutral", kind)
		}
	}
	if _, err := ApplyNeutral(w, Event{At: 3, Kind: "schedule"}); err == nil {
		t.Error("a schedule without its entry was taken")
	} else if _, ok := err.(*ShapeError); !ok {
		t.Errorf("err %T, want a ShapeError", err)
	}
}
