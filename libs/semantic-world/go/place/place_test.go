package place

import (
	"strings"
	"testing"
)

// level draws a level: '.' floor, '#' corridor, '+' a door, '<' stairs, '|' and '-' walls, ' ' nothing.
func level(storey string, rows ...string) Level {
	w := 0
	for _, r := range rows {
		if len(r) > w {
			w = len(r)
		}
	}
	lv := Level{Storey: storey, W: w, H: len(rows), Cells: make([]Kind, w*len(rows))}
	for y, r := range rows {
		for x, ch := range r {
			lv.Cells[y*w+x] = map[rune]Kind{'.': Floor, '#': Corridor, '+': Door, '<': Stairs, '|': Wall, '-': Wall}[ch]
		}
	}
	return lv
}

func mustIndex(t *testing.T, m *Map) *Map {
	t.Helper()
	if err := m.Index(); err != nil {
		t.Fatal(err)
	}
	return m
}

func P(x, y int) Pos { return Pos{0, x, y} }

// a T of hallways drawn one cell wide: the junction where one chooses. A hallway drawn two wide is lanes, never an
// area (grid.py's 2x2 rule made it one area with no junction). CONTROL: the same two-wide block drawn as floor is
// an area.
func TestJunctionAndCorridors(t *testing.T) {
	m := mustIndex(t, &Map{Levels: []Level{level("1", "#######", "   #   ", "   #   ")}})
	g := m.Segments()
	if k := g.Segments[g.Of[P(3, 0)]].Kind; k != Junction {
		t.Fatalf("the T's middle: %s", k)
	}
	if len(g.Deadends) != 3 {
		t.Fatalf("its three ends: %v", g.Deadends)
	}
	wide := mustIndex(t, &Map{Levels: []Level{level("1", "######", "######")}})
	for _, s := range wide.Segments().Segments {
		if s.Kind == Area {
			t.Fatalf("a two-wide hallway made an area: %+v", s)
		}
	}
	room := mustIndex(t, &Map{Levels: []Level{level("1", "......", "......")}})
	if s := room.Segments().Segments; len(s) != 1 || s[0].Kind != Area {
		t.Fatalf("CONTROL: a floor block: %+v", s)
	}
}

// two rooms whose walls touch at a corner: no way between them (grid.py walked diagonally through the corner).
// CONTROL: a cell beside the corner opened, there is one.
func TestNoStepThroughACorner(t *testing.T) {
	rows := []string{"..|  ", "..|  ", "--..", "  .."}
	m := mustIndex(t, &Map{Levels: []Level{level("1", rows...)}})
	if _, ok := m.Route(P(0, 0), []Pos{P(3, 3)}); ok {
		t.Fatal("walked through the corner")
	}
	rows[1] = "...  "
	m = mustIndex(t, &Map{Levels: []Level{level("1", rows...)}})
	if _, ok := m.Route(P(0, 0), []Pos{P(3, 3)}); !ok {
		t.Fatal("CONTROL: no way with the corner open")
	}
}

// a closed gate stops the route (grid.py walked through a locked door at a cost); an open one costs nothing more
// than its metre. CONTROL: the same door open.
func TestAClosedGateStops(t *testing.T) {
	lv := level("1", "###+###")
	m := mustIndex(t, &Map{Levels: []Level{lv}, Gates: []Gate{{ID: "d1", At: P(3, 0)}}})
	if _, ok := m.Route(P(0, 0), []Pos{P(6, 0)}); ok {
		t.Fatal("through a closed door")
	}
	m = mustIndex(t, &Map{Levels: []Level{lv}, Gates: []Gate{{ID: "d1", At: P(3, 0), Open: true}}})
	w, ok := m.Route(P(0, 0), []Pos{P(6, 0)})
	if !ok || w.Cost != 60 {
		t.Fatalf("CONTROL open: %v %d", ok, w.Cost)
	}
}

// a door with no gate given is closed: nothing is assumed open.
func TestADoorWithNoGateIsShut(t *testing.T) {
	m := mustIndex(t, &Map{Levels: []Level{level("1", "#+#")}})
	if _, ok := m.Route(P(0, 0), []Pos{P(2, 0)}); ok {
		t.Fatal("through a door nobody described")
	}
}

// a diagonal step costs 14, a straight one 10: four cells diagonally is 56 (5.6 m), not 4 (grid.py).
func TestDiagonalCosts(t *testing.T) {
	m := mustIndex(t, &Map{Levels: []Level{level("1", ".....", ".....", ".....", ".....", ".....")}})
	w, ok := m.Route(P(0, 0), []Pos{P(4, 4)})
	if !ok || w.Cost != 56 || len(w.Cells) != 5 || w.Metres() != 6 {
		t.Fatalf("diagonal: %v cost %d cells %d metres %d", ok, w.Cost, len(w.Cells), w.Metres())
	}
}

// an exit that opens only outwards: out, yes; back in, no.
func TestAOneWayExit(t *testing.T) {
	m := mustIndex(t, &Map{Levels: []Level{level("1", "##+##")}, Gates: []Gate{{ID: "x", At: P(2, 0), Open: true, Way: [2]int{1, 0}}}})
	if _, ok := m.Route(P(0, 0), []Pos{P(4, 0)}); !ok {
		t.Fatal("not out through the exit")
	}
	if _, ok := m.Route(P(4, 0), []Pos{P(0, 0)}); ok {
		t.Fatal("back in through a one-way exit")
	}
	g := m.Segments()
	n := 0
	for _, e := range g.Edges {
		if g.Segments[e.From].Kind == GateSeg || g.Segments[e.To].Kind == GateSeg {
			n++
		}
	}
	if n != 2 { // into the gate from the west, out of it to the east: one passage each, no reverse
		t.Fatalf("the exit's passages: %d %+v", n, g.Edges)
	}
}

// a shared wall: two rooms side by side with no door, no way.
func TestASharedWallGivesNoWay(t *testing.T) {
	m := mustIndex(t, &Map{Levels: []Level{level("1", "..|..", "..|..")}})
	if _, ok := m.Route(P(0, 0), []Pos{P(4, 0)}); ok {
		t.Fatal("through the wall")
	}
}

// two levels joined by a stair: the way rides it at its time and says so; told closed, no way. CONTROL: open.
func TestALinkBetweenLevels(t *testing.T) {
	mk := func(closed bool) *Map {
		return mustIndex(t, &Map{
			Levels: []Level{level("1", "##<"), level("2", "<##")},
			Links:  []Link{{ID: "stair", A: Pos{0, 2, 0}, B: Pos{1, 0, 0}, Seconds: 20, Closed: closed}},
		})
	}
	w, ok := mk(false).Route(P(0, 0), []Pos{{1, 2, 0}})
	if !ok || w.Cost != 20+20*Pace+20 {
		t.Fatalf("CONTROL open: %v %d", ok, w.Cost)
	}
	rode := false
	for _, p := range w.Points {
		rode = rode || (p.What == "link" && p.Link == "stair")
	}
	if !rode {
		t.Fatalf("the stair not said: %+v", w.Points)
	}
	if _, ok := mk(true).Route(P(0, 0), []Pos{{1, 2, 0}}); ok {
		t.Fatal("over a closed stair")
	}
}

// a landing missing on one level: refused.
func TestAMissingLandingIsRefused(t *testing.T) {
	m := &Map{Levels: []Level{level("1", "##<"), level("2", "|##")}, Links: []Link{{ID: "lift", A: Pos{0, 2, 0}, B: Pos{1, 0, 0}}}}
	if err := m.Index(); err == nil || !strings.Contains(err.Error(), "no landing") {
		t.Fatalf("refused: %v", err)
	}
}

// the same map given in another order (its spaces, gates): the same route, cell for cell.
func TestShuffledRowsSameRoute(t *testing.T) {
	lv := level("1", ".....", ".....", "..+..", ".....", ".....")
	spaces := []Space{{ID: "a", Cells: []Pos{P(0, 0), P(1, 0)}}, {ID: "b", Cells: []Pos{P(4, 4), P(3, 4)}}}
	gates := []Gate{{ID: "g", At: P(2, 2), Open: true}}
	m1 := mustIndex(t, &Map{Levels: []Level{lv}, Spaces: spaces, Gates: gates})
	m2 := mustIndex(t, &Map{Levels: []Level{lv}, Spaces: []Space{spaces[1], spaces[0]}, Gates: gates})
	w1, _ := m1.Route(P(0, 0), []Pos{P(4, 4), P(4, 0)})
	w2, _ := m2.Route(P(0, 0), []Pos{P(4, 0), P(4, 4)})
	if len(w1.Cells) == 0 || len(w1.Cells) != len(w2.Cells) {
		t.Fatalf("routes: %v %v", w1.Cells, w2.Cells)
	}
	for i := range w1.Cells {
		if w1.Cells[i] != w2.Cells[i] {
			t.Fatalf("at %d: %v %v", i, w1.Cells, w2.Cells)
		}
	}
}

// a segment ends at the edge of its space: one floor drawn as two rooms is two areas, a passage each way. CONTROL:
// with no spaces it is one area.
func TestASegmentStaysInItsSpace(t *testing.T) {
	lv := level("1", "....", "....")
	var a, b []Pos
	for y := 0; y < 2; y++ {
		a = append(a, P(0, y), P(1, y))
		b = append(b, P(2, y), P(3, y))
	}
	g := mustIndex(t, &Map{Levels: []Level{lv}, Spaces: []Space{{ID: "a", Cells: a}, {ID: "b", Cells: b}}}).Segments()
	if len(g.Segments) != 2 || g.Segments[0].Space == g.Segments[1].Space || len(g.Edges) != 2 {
		t.Fatalf("two rooms: %+v %+v", g.Segments, g.Edges)
	}
	if n := len(mustIndex(t, &Map{Levels: []Level{lv}}).Segments().Segments); n != 1 {
		t.Fatalf("CONTROL: %d segments", n)
	}
}

// a cell in two spaces: refused.
func TestACellInTwoSpacesIsRefused(t *testing.T) {
	m := &Map{Levels: []Level{level("1", "..")}, Spaces: []Space{{ID: "a", Cells: []Pos{P(0, 0)}}, {ID: "b", Cells: []Pos{P(0, 0)}}}}
	if err := m.Index(); err == nil {
		t.Fatal("a cell in two spaces")
	}
}

// the decision points: a hallway east, then south at a corner: start, right, end; north instead: left.
func TestLeftAndRight(t *testing.T) {
	m := mustIndex(t, &Map{Levels: []Level{level("1", "   #", "####", "   #")}})
	w, ok := m.Route(P(0, 1), []Pos{P(3, 2)})
	if !ok {
		t.Fatal("no way")
	}
	var says []string
	for _, p := range w.Points {
		says = append(says, p.What)
	}
	if strings.Join(says, " ") != "start right end" {
		t.Fatalf("south: %v", says)
	}
	w, _ = m.Route(P(0, 1), []Pos{P(3, 0)})
	says = nil
	for _, p := range w.Points {
		says = append(says, p.What)
	}
	if strings.Join(says, " ") != "start left end" {
		t.Fatalf("north: %v", says)
	}
}

// grid.py's test_the_segment_graph, ported: a room (an area), a door (a gate), a corridor with a junction and a dead
// end; the junction and the dead end where grid.py finds them.
func TestTheSegmentGraphOfGridPy(t *testing.T) {
	m := mustIndex(t, &Map{Levels: []Level{level("1",
		"|-----|        ",
		"|.....+####    ",
		"|.....|   #    ",
		"|-----|   ####<",
		"          #    ",
		"          #    ")}, Gates: []Gate{{ID: "d", At: P(6, 1)}}})
	g := m.Segments()
	kind := func(p Pos) string { return g.Segments[g.Of[p]].Kind }
	if kind(P(2, 1)) != Area || kind(P(6, 1)) != GateSeg || kind(P(8, 1)) != Lane || kind(P(10, 3)) != Junction {
		t.Fatalf("kinds: %s %s %s %s", kind(P(2, 1)), kind(P(6, 1)), kind(P(8, 1)), kind(P(10, 3)))
	}
	end := false
	for _, p := range g.Deadends {
		end = end || p == P(10, 5)
	}
	if !end {
		t.Fatalf("the spur's tip: %v", g.Deadends)
	}
}
