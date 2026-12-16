package home

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// occHome: the wired home (its radar in r2) with the office's levels over the occupancy ports and the plain rule's.
func occHome(t *testing.T) *Home {
	h := wired(t)
	h.B.Join(&sw.Manifest{Name: "office", Levels: map[string]sw.LevelSpec{
		"present": {From: map[string]string{"belief": "occupied"}, At: []float64{0.3, 0.7}, Names: []string{"nobody", "maybe_someone", "someone"}},
		"company": {From: map[string]string{"belief": "company"}, At: []float64{0.3, 0.7}, Names: []string{"alone_or_none", "maybe_several", "several"}},
		"sure":    {From: map[string]string{"belief": "count_sure"}, At: []float64{0.6}, Names: []string{"unsure", "sure"}},
		"plain":   {From: map[string]string{"belief": "present"}, At: []float64{0.3, 0.7}, Names: []string{"vacant", "unsure", "occupied"}},
	}})
	return h
}

func counted(t *testing.T, h *Home, at float64, source string, n string) {
	t.Helper()
	if _, err := h.Apply(Event{At: at, Kind: "count", ID: "r2", Ref: source, Value: n}); err != nil {
		t.Fatal(err)
	}
}

// settleTo: a settle every 10 s up to TO, a Bluetooth count of N every 30 s ("" none).
func settleTo(t *testing.T, h *Home, from, to float64, n string) {
	t.Helper()
	for s := from; s <= to; s += 10 {
		if n != "" && int(s)%30 == 0 {
			counted(t, h, s, "bluetooth", n)
		}
		h.Settle(s)
	}
}

// The office's count: its furniture learned while the radar sees nobody, then three people are told from one by the
// devices they bring. CONTROL: the plain rule (the radar's own belief, present) is the same for one and for three.
func TestOccupancyTellsSeveralFromOneWhereTheRadarCannot(t *testing.T) {
	h := occHome(t)
	h.Ingest(st("binary_sensor.lab_presence", "off"), 0)
	settleTo(t, h, 0, 1790, "")
	if _, _, _, ok := h.OccupancyOf("r2"); ok {
		t.Fatal("counted before any count")
	}
	settleTo(t, h, 1800, 2400, "8") // nobody for half an hour: 8 devices are the room's own
	if f := h.W.Var("r2", "furniture_bluetooth"); !f.G.Known || f.G.Mean < 7.5 || f.G.Mean > 8.5 {
		t.Fatalf("the furniture: %+v", f.G)
	}
	none, _, sure, ok := h.OccupancyOf("r2")
	if !ok || none < 0.85 || sure < 0.6 {
		t.Fatalf("an empty office: P(0) %.3f, sure %.3f, %v", none, sure, ok)
	}
	h.B.Lines("office")
	h.Ingest(st("binary_sensor.lab_presence", "on"), 2410) // somebody comes in, with one device
	settleTo(t, h, 2410, 3000, "9")
	none, several, _, _ := h.OccupancyOf("r2")
	if none > 0.01 || several > 0.3 {
		t.Fatalf("one person's devices: P(0) %.3f, P(>=2) %.3f", none, several)
	}
	plainOne := sw.P(h.W.Var("r2", "presence").Odds)
	lines := h.B.Lines("office")
	for _, want := range []string{"+present(someone, r2) 1", "+plain(occupied, r2) 1"} {
		if !contains(lines, want) {
			t.Fatalf("one person: %s missing from %v", want, lines)
		}
	}
	if contains(lines, "-company(alone_or_none, r2) 1") {
		t.Fatalf("one person: %v", lines)
	}
	settleTo(t, h, 3010, 3600, "11") // two more come in, with theirs
	none, several, _, _ = h.OccupancyOf("r2")
	if none > 0.01 || several < 0.7 {
		t.Fatalf("three people's devices: P(0) %.3f, P(>=2) %.3f", none, several)
	}
	if lines = h.B.Lines("office"); !contains(lines, "+company(several, r2) 1") {
		t.Fatalf("three people: %v", lines)
	}
	// CONTROL: the plain rule says the same of three as of one
	if plainThree := sw.P(h.W.Var("r2", "presence").Odds); plainOne != plainThree {
		t.Fatalf("the radar's own belief: %v of three, %v of one", plainThree, plainOne)
	}
}

// Nobody seen for long: the count falls to nobody; no count's source but bluetooth and network, no count in a place
// that is no room, and a home with no count has no occupancy and the same world.
func TestOccupancyIsOnlyWhereCountedAndEmptiesWithTheRadar(t *testing.T) {
	h, plain := occHome(t), occHome(t)
	for _, x := range []*Home{h, plain} {
		x.Ingest(st("binary_sensor.lab_presence", "on"), 0)
		x.Settle(0)
	}
	counted(t, h, 0, "network", "5")
	settleTo(t, h, 10, 1200, "")
	settleTo(t, plain, 10, 1200, "")
	h.Ingest(st("binary_sensor.lab_presence", "off"), 1200)
	settleTo(t, h, 1200, 2400, "")
	if none, _, _, ok := h.OccupancyOf("r2"); !ok || none < 0.9 {
		t.Fatalf("twenty minutes of nobody: P(0) %.3f", none)
	}
	if _, _, _, ok := plain.OccupancyOf("r2"); ok || plain.W.Var("r2", Occupancy) != nil {
		t.Fatal("a home with no count is counted")
	}
	for _, bad := range []Event{{At: 2400, Kind: "count", ID: "r2", Ref: "bluetooth_near", Value: "3"},
		{At: 2400, Kind: "count", ID: "home", Ref: "network", Value: "3"},
		{At: 2400, Kind: "count", ID: "r2", Ref: "network", Value: "-1"},
		{At: 2400, Kind: "count", ID: "r2", Ref: "network", Value: "three"}} {
		if _, err := h.Apply(bad); err == nil {
			t.Fatalf("taken: %+v", bad)
		}
	}
}

// A snapshot keeps the count: restored, the world is the same, and goes on the same.
func TestOccupancyIsKeptInASnapshot(t *testing.T) {
	h := occHome(t)
	h.Ingest(st("binary_sensor.lab_presence", "off"), 0)
	settleTo(t, h, 0, 2400, "8")
	h.Ingest(st("binary_sensor.lab_presence", "on"), 2410)
	settleTo(t, h, 2410, 2600, "10")
	b, err := h.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	r := occHome(t)
	if err := r.Restore(b); err != nil {
		t.Fatal(err)
	}
	settleTo(t, h, 2610, 2700, "10")
	settleTo(t, r, 2610, 2700, "10")
	a, c := h.W.Var("r2", Occupancy).Cat, r.W.Var("r2", Occupancy).Cat
	if !reflect.DeepEqual(a, c) || h.Hash() != r.Hash() {
		t.Fatalf("restored: %v\nkept: %v", c, a)
	}
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// her_room names the room her machine stands in: a room of the map, or the map is refused.
func TestHerRoomIsARoomOfTheMap(t *testing.T) {
	b, err := os.ReadFile("../testdata/home.wired.map.json")
	if err != nil {
		t.Fatal(err)
	}
	for room, ok := range map[string]bool{"r2": true, "r9": false} {
		p := filepath.Join(t.TempDir(), "m.json")
		if err := os.WriteFile(p, []byte(strings.Replace(string(b), "{", `{"her_room": "`+room+`", `, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		m, err := LoadMap(p)
		if ok && (err != nil || m.HerRoom != room) || !ok && err == nil {
			t.Fatalf("her_room %s: %v %v", room, m, err)
		}
	}
}
