// Package place is a building's map as the semantic world holds it (nina-mapper, subject s-e5c5ec2d; design v3,
// "The building map in the semantic world", §2 and §5): inside, a grid, one level a storey and one cell a metre
// (NetHack's, ported from semantic_world/grid.py); its segment graph gives the points and the passages; the route
// runs over the cells and the links between levels. Pure: no clock, no I/O, no home code (go/home holds one map and
// folds its events).
//
// Changed from grid.py, for a visitor rather than a dungeon (v3 §2, each with its test):
//   - a hallway is drawn one cell wide, kind Corridor, and corridor cells never make an area (grid.py's 2x2 rule
//     made a 2-wide hallway one area, with no junction);
//   - no diagonal step unless both cells beside it are free (grid.py walked through two rooms' touching corners);
//   - a closed gate stops the route, an open one costs nothing (grid.py walked through a locked door at a cost);
//     a one-way gate is passed only its way;
//   - a straight step costs 10, a diagonal one 14 (grid.py counted each step 1);
//   - links (a lift, a stair) join levels; a segment does not cross the edge of a space.
//
// Kept out (the user's decisions, 2026-12-16): no escape arrows, no route out, no person.
package place

import "fmt"

// Kind is a cell's kind.
type Kind uint8

const (
	Void     Kind = iota // outside the drawing
	Wall                 // a wall, or anything not walked
	Floor                // a room's floor
	Corridor             // a hallway, drawn one cell wide
	Door                 // a gate's cell (its Gate says open, closed, one way)
	Stairs               // a stair's landing (its Link joins the levels)
)

// Free: a cell one may stand on (a door only when its gate lets one through: see Map.step).
func (k Kind) Free() bool { return k == Floor || k == Corridor || k == Door || k == Stairs }

// Pos is a cell: its level (an index in Map.Levels) and its column and row.
type Pos struct{ L, X, Y int }

func (p Pos) String() string { return fmt.Sprintf("L%d:%d,%d", p.L, p.X, p.Y) }

func (p Pos) less(q Pos) bool {
	if p.L != q.L {
		return p.L < q.L
	}
	if p.Y != q.Y {
		return p.Y < q.Y
	}
	return p.X < q.X
}

// Level is one storey drawn as cells, one a metre.
type Level struct {
	Storey string // the storey's id (a Zone of class storey)
	W, H   int
	Cells  []Kind // row-major, W*H
}

func (l *Level) at(x, y int) Kind {
	if x < 0 || y < 0 || x >= l.W || y >= l.H {
		return Void
	}
	return l.Cells[y*l.W+x]
}

// Gate is a door's cell: open or closed, both ways or one (Way: the step it lets through, from its cell; zero: both).
type Gate struct {
	ID       string
	At       Pos
	Open     bool
	Way      [2]int // one way only: the (dx, dy) of the step out of the gate's cell it allows, and its reverse in
	StepFree bool
}

// Link is a lift or a stair between two landings, on two levels.
type Link struct {
	ID       string
	A, B     Pos
	Seconds  int  // each way
	Closed   bool // told closed: no way uses it
	StepFree bool // as checked (a lift); never read from the grid
}

// Space is a room, a hallway, a lobby: its id and its cells. A cell lies in one space at most.
type Space struct {
	ID    string
	Cells []Pos
}

// Map is one building's levels, gates, links and spaces.
type Map struct {
	Levels []Level
	Gates  []Gate
	Links  []Link
	Spaces []Space
	Zones  []Zone // the containment tree: storeys, spaces and what they lie in
	Marks  []Mark // meeting points, checkpoints, exits, landmarks
	Holds  []Holds

	gate  map[Pos]*Gate
	links map[Pos][]*Link
	space map[Pos]string
}

// Index makes the lookups and checks the map: refused, a link whose landing is not a free cell of its level, a
// gate not on a Door cell, a cell in two spaces, a position off its level.
func (m *Map) Index() error {
	m.gate, m.links, m.space = map[Pos]*Gate{}, map[Pos][]*Link{}, map[Pos]string{}
	for i := range m.Gates {
		g := &m.Gates[i]
		if k := m.kind(g.At); k != Door {
			return fmt.Errorf("gate %s: %s is not a door's cell", g.ID, g.At)
		}
		m.gate[g.At] = g
	}
	for i := range m.Links {
		k := &m.Links[i]
		for _, p := range []Pos{k.A, k.B} {
			if !m.kind(p).Free() {
				return fmt.Errorf("link %s: no landing at %s", k.ID, p)
			}
			m.links[p] = append(m.links[p], k)
		}
	}
	for _, s := range m.Spaces {
		for _, p := range s.Cells {
			if m.kind(p) == Void {
				return fmt.Errorf("space %s: %s is off its level", s.ID, p)
			}
			if o, ok := m.space[p]; ok && o != s.ID {
				return fmt.Errorf("space %s: %s is already in %s", s.ID, p, o)
			}
			m.space[p] = s.ID
		}
	}
	return nil
}

func (m *Map) kind(p Pos) Kind {
	if p.L < 0 || p.L >= len(m.Levels) {
		return Void
	}
	return m.Levels[p.L].at(p.X, p.Y)
}

var steps = [8][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}, {1, -1}, {1, 1}, {-1, 1}, {-1, -1}}

// through: a gate lets a step (dx, dy) into or out of its cell: open, and a one-way gate only along its way (in
// and out along the way are the same direction).
func (g *Gate) through(dx, dy int) bool {
	return g.Open && (g.Way == [2]int{} || g.Way == [2]int{dx, dy})
}

// step: the cell one step (dx, dy) from p on its level, and whether it may be taken: both free; a diagonal only with
// both cells beside it free; a door only through its gate, its way; and never diagonally into or out of a door.
func (m *Map) step(p Pos, dx, dy int) (Pos, bool) {
	q := Pos{p.L, p.X + dx, p.Y + dy}
	a, b := m.kind(p), m.kind(q)
	if !a.Free() || !b.Free() {
		return q, false
	}
	if dx != 0 && dy != 0 {
		if a == Door || b == Door {
			return q, false
		}
		if !m.kind(Pos{p.L, p.X + dx, p.Y}).Free() || !m.kind(Pos{p.L, p.X, p.Y + dy}).Free() {
			return q, false
		}
	}
	if a == Door {
		if g := m.gate[p]; g == nil || !g.through(dx, dy) {
			return q, false
		}
	}
	if b == Door {
		if g := m.gate[q]; g == nil || !g.through(dx, dy) {
			return q, false
		}
	}
	return q, true
}

// Cost of a straight step and of a diagonal one (a metre is 10).
const (
	Straight = 10
	Diagonal = 14
	// Pace: a link's seconds as cost, at a walking pace of 1.3 m/s (13 tenths of a metre a second).
	Pace = 13
)

// Edge is a way from one cell to the next: its cost, and the link it rides (nil: a step).
type Edge struct {
	To   Pos
	Cost int
	Link *Link
}

// Next: the cells one may go to from p, in a fixed order.
func (m *Map) Next(p Pos) []Edge {
	var out []Edge
	for _, s := range steps {
		if q, ok := m.step(p, s[0], s[1]); ok {
			c := Straight
			if s[0] != 0 && s[1] != 0 {
				c = Diagonal
			}
			out = append(out, Edge{To: q, Cost: c})
		}
	}
	for _, k := range m.links[p] {
		if k.Closed {
			continue
		}
		to := k.B
		if to == p {
			to = k.A
		}
		out = append(out, Edge{To: to, Cost: k.Seconds * Pace, Link: k})
	}
	return out
}
