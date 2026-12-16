package place

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The invented office of nina-narratives ontology/testdata/wayfinding drawn as levels: the mill (a ground floor with
// the reception and the lift's landing, a first floor with the green hall and cedar 214), and the barn (its ground
// floor with birch 214, its own 214). No place is anybody's.
func office(t *testing.T) *Map {
	t.Helper()
	m := &Map{
		Levels: []Level{
			level("mill_g", "......#<", "......# "),
			level("mill_l1", "<####+..", "      .."),
			level("barn_g", "..+#", "..  "),
		},
		Gates: []Gate{{ID: "cedar_door", At: Pos{1, 5, 0}, Open: true}, {ID: "birch_door", At: Pos{2, 2, 0}, Open: true}},
		Links: []Link{{ID: "lift", A: Pos{0, 7, 0}, B: Pos{1, 0, 0}, Seconds: 20}},
		Zones: []Zone{{ID: "mill", PartOf: "office_site"}, {ID: "barn", PartOf: "office_site"},
			{ID: "mill_g", PartOf: "mill"}, {ID: "mill_l1", PartOf: "mill"}, {ID: "barn_g", PartOf: "barn"},
			{ID: "reception", PartOf: "mill_g"}, {ID: "green_hall", PartOf: "mill_l1"}, {ID: "cedar_214", PartOf: "mill_l1"},
			{ID: "birch_214", PartOf: "barn_g"}},
	}
	var rec, cedar, birch, hall []Pos
	for y := 0; y < 2; y++ {
		for x := 0; x < 6; x++ {
			rec = append(rec, Pos{0, x, y})
		}
		for x := 6; x < 8; x++ {
			cedar = append(cedar, Pos{1, x, y})
		}
		for x := 0; x < 2; x++ {
			birch = append(birch, Pos{2, x, y})
		}
	}
	for x := 1; x < 5; x++ {
		hall = append(hall, Pos{1, x, 0})
	}
	m.Spaces = []Space{{ID: "reception", Cells: rec}, {ID: "cedar_214", Cells: cedar}, {ID: "birch_214", Cells: birch}, {ID: "green_hall", Cells: hall}}
	return mustIndex(t, m)
}

// The invented home: a hall, a kitchen and a living room on the ground floor, the porch outside its door.
func home(t *testing.T) *Map {
	t.Helper()
	m := &Map{
		Levels: []Level{level("ground_floor", "..+..", "..|..", "--+--", "  .  ")},
		Gates:  []Gate{{ID: "kitchen_door", At: P(2, 0), Open: true}, {ID: "front_door", At: P(2, 2), Open: true}},
		Zones: []Zone{{ID: "ground_floor", PartOf: "home"}, {ID: "porch", PartOf: "home"},
			{ID: "hall", PartOf: "ground_floor"}, {ID: "kitchen", PartOf: "ground_floor"}},
	}
	m.Spaces = []Space{{ID: "hall", Cells: []Pos{P(0, 0), P(1, 0), P(0, 1), P(1, 1)}},
		{ID: "kitchen", Cells: []Pos{P(3, 0), P(4, 0), P(3, 1), P(4, 1)}}, {ID: "porch", Cells: []Pos{P(2, 3)}}}
	return mustIndex(t, m)
}

// placed_in by Go: the mill's points are the reception's, the hallway's and landing's and cedar's, never birch's.
func TestPlacedInTheMill(t *testing.T) {
	m := office(t)
	g := m.Segments()
	var inMill, inBarn int
	for i := range g.Segments {
		for _, z := range m.PlacedIn(g, i) {
			if z == "mill" {
				inMill++
			}
			if z == "barn" {
				inBarn++
			}
		}
		if p := m.PlacedIn(g, i); len(p) > 0 && p[len(p)-1] != "office_site" && !contains(p, "office_site") {
			t.Fatalf("%s not in the site: %v", g.Segments[i].ID, p)
		}
	}
	if inMill == 0 || inBarn == 0 {
		t.Fatalf("mill %d barn %d", inMill, inBarn)
	}
	for i, s := range g.Segments {
		if contains(s.Cells, Pos{2, 0, 0}) && contains(m.PlacedIn(g, i), "mill") {
			t.Fatal("birch's 214 placed in the mill")
		}
	}
}

func contains[T comparable](xs []T, x T) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// The same answers as the ontology: the office's segment graph written as an instance of behavior/wayfinding,
// metisc's lies_in and placed_in read off its grounding, compared with Go's, pair for pair; no flaw. Needs METISC
// and NINA_WAYFINDING (nina-narratives ontology/behavior/wayfinding/wayfinding.llp); skipped without them. CONTROL:
// a part_of row added only on metisc's side shows as a difference.
func TestSameClosuresAsTheOntology(t *testing.T) {
	metisc, wf := os.Getenv("METISC"), os.Getenv("NINA_WAYFINDING")
	if metisc == "" || wf == "" {
		t.Skip("METISC and NINA_WAYFINDING not set")
	}
	for name, m := range map[string]*Map{"office": office(t), "home": home(t)} {
		t.Run(name, func(t *testing.T) { sameClosures(t, metisc, wf, m) })
	}
}

func sameClosures(t *testing.T, metisc, wf string, m *Map) {
	g := m.Segments()
	want := map[string]bool{}
	for _, z := range m.Zones {
		for _, y := range m.LiesIn(z.ID) {
			want["lies_in("+z.ID+","+y+")"] = true
		}
	}
	for i, s := range g.Segments {
		for _, z := range m.PlacedIn(g, i) {
			want["placed_in(p_"+s.ID+","+z+")"] = true
		}
	}
	inst := m.Instance(g, "office_grid")
	got := ground(t, metisc, wf, inst)
	if d := diff(want, got); d != "" {
		t.Fatalf("Go and metisc differ:\n%s", d)
	}
	row := "" // two zones neither lies in: a new row, no cycle
	for _, a := range m.Zones {
		for _, b := range m.Zones {
			if row == "" && a.ID != b.ID && !contains(m.LiesIn(a.ID), b.ID) && !contains(m.LiesIn(b.ID), a.ID) {
				row = "part_of(" + a.ID + ", " + b.ID + ").\n"
			}
		}
	}
	ctl := ground(t, metisc, wf, inst+row)
	if diff(want, ctl) == "" {
		t.Fatal("CONTROL: a row only metisc has went unseen")
	}
}

func ground(t *testing.T, metisc, wf, inst string) map[string]bool {
	t.Helper()
	dir := t.TempDir()
	b, err := os.ReadFile(wf)
	if err != nil {
		t.Fatal(err)
	}
	must := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	must("wayfinding.llp", string(b))
	must("map.llp", inst)
	probe := `catalog grid_parity 1.
layers (dyn).
stages (act).
include "wayfinding.llp".
include "map.llp".
namespace probe produce (dyn).
pred go : probe.
pred got_lies_in(zone, zone) : probe.
pred got_placed_in(point, zone) : probe.
pred got_flaw_inside_itself(zone) : probe.
pred got_flaw_nowhere(passage) : probe.
stage act {
  %% .
  a [dyn] : $go * lies_in(X, Y) -o got_lies_in(X, Y).
  %% .
  b [dyn] : $go * placed_in(X, Y) -o got_placed_in(X, Y).
  %% .
  c [dyn] : $go * flaw_inside_itself(X) -o got_flaw_inside_itself(X).
  %% .
  d [dyn] : $go * flaw_nowhere(X) -o got_flaw_nowhere(X).
}
`
	must("world.llp", probe)
	out, err := exec.Command(metisc, "--wire", filepath.Join(dir, "world.llp")).CombinedOutput()
	if err != nil {
		t.Fatalf("metisc: %v\n%s", err, tail(string(out)))
	}
	got := map[string]bool{}
	for _, mm := range regexp.MustCompile(` o got_(\w+)\(([\w, ]+)\) 1`).FindAllStringSubmatch(string(out), -1) {
		if strings.HasPrefix(mm[1], "flaw") {
			t.Fatalf("a flaw: %s(%s)", mm[1], mm[2])
		}
		got[mm[1]+"("+strings.ReplaceAll(mm[2], " ", "")+")"] = true
	}
	if len(got) == 0 {
		t.Fatalf("nothing read off metisc's grounding:\n%s", tail(string(out)))
	}
	return got
}

func diff(a, b map[string]bool) string {
	var out []string
	for k := range a {
		if !b[k] {
			out = append(out, "Go only: "+k)
		}
	}
	for k := range b {
		if !a[k] {
			out = append(out, "metisc only: "+k)
		}
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func tail(s string) string {
	if len(s) > 1500 {
		return s[len(s)-1500:]
	}
	return s
}
