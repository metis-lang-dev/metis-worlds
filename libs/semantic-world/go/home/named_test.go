package home

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A light whose room has no slot (a household with more rooms than her rules hold) is named by its own words in its
// line, never " light"; one in a room is "<room> light" as before (the CONTROL).
func TestADeviceWithNoRoomSlotKeepsItsOwnName(t *testing.T) {
	f := filepath.Join(t.TempDir(), "map.json")
	os.WriteFile(f, []byte(`{"rooms":{"r1":{"name":"study","words":["study"]}},
		"lights":{"l1":{"room":"r1","words":["study lamp"],"entity":"light.study"},
			"l7":{"room":"","words":["bathroom light"],"entity":"light.bathroom"},
			"l8":{"room":"","words":[],"entity":"light.nameless"}}}`), 0o644)
	m, err := LoadMap(f)
	if err != nil {
		t.Fatal(err)
	}
	h := New(m, DefaultParams)
	for _, e := range []string{"light.study", "light.bathroom", "light.nameless"} {
		h.Ingest(st(e, "off"), 1)
	}
	for key, want := range map[string]string{"l1.power": "study light: off", "l7.power": "bathroom light: off",
		"l8.power": "a light with no room: off"} {
		if got := line(h, 2, key); !strings.HasPrefix(got, want) {
			t.Fatalf("%s: %q, want %q…", key, got, want)
		}
	}
}
