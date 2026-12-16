package place

import (
	"fmt"
	"sort"
)

// Segment kinds (grid.py's): an area (a room's floor, in a 2x2 block of floor), a lane (a hallway, a doorway's
// floor, a narrow room), a junction (a lane cell with three or more free cells beside it, where one chooses), a gate.
const (
	Area     = "area"
	Lane     = "lane"
	Junction = "junction"
	GateSeg  = "gate"
)

// Segment is one node of the segment graph: a navigable point of the ontology (a gate's: the portal's point).
type Segment struct {
	ID    string
	Kind  string
	Space string // the space its cells lie in ("": none)
	Cells []Pos  // sorted
}

// Graph is the segment graph of a map: its segments, the segment of each free cell, the directed edges between
// segments (a passage each: two for a way both ways, one through a one-way gate; a link's carry their link), the
// dead ends.
type Graph struct {
	Segments []Segment
	Of       map[Pos]int // cell -> index in Segments
	Edges    []SegEdge   // sorted
	Deadends []Pos       // sorted
}

// SegEdge is a passage between two segments: by a step, or by a link (its id).
type SegEdge struct {
	From, To int
	Link     string
}

// Segments builds the segment graph. A segment never crosses the edge of a space, so its point lies in one.
func (m *Map) Segments() *Graph {
	g := &Graph{Of: map[Pos]int{}}
	floor := func(p Pos) bool { return m.kind(p) == Floor }
	sp := func(p Pos) string { return m.space[p] }
	var free []Pos
	for l := range m.Levels {
		lv := &m.Levels[l]
		for y := 0; y < lv.H; y++ {
			for x := 0; x < lv.W; x++ {
				if lv.at(x, y).Free() {
					free = append(free, Pos{l, x, y})
				}
			}
		}
	}
	kind := map[Pos]string{}
	for _, p := range free {
		switch {
		case m.kind(p) == Door:
			kind[p] = GateSeg
		case floor(p) && m.inBlock(p, floor, sp):
			kind[p] = Area
		default:
			kind[p] = Lane
		}
	}
	for _, p := range free {
		if kind[p] != Lane {
			continue
		}
		n := 0
		for _, s := range steps[:4] {
			if m.kind(Pos{p.L, p.X + s[0], p.Y + s[1]}).Free() {
				n++
			}
		}
		if n >= 3 {
			kind[p] = Junction
		}
	}
	add := func(k string, cells []Pos) {
		sort.Slice(cells, func(i, j int) bool { return cells[i].less(cells[j]) })
		i := len(g.Segments)
		g.Segments = append(g.Segments, Segment{ID: fmt.Sprintf("%c%d", k[0], i), Kind: k, Space: sp(cells[0]), Cells: cells})
		for _, c := range cells {
			g.Of[c] = i
		}
	}
	for _, k := range []string{Area, Lane} { // flooded, within one kind and one space
		for _, p := range free {
			if kind[p] != k {
				continue
			}
			if _, done := g.Of[p]; done {
				continue
			}
			comp, todo := []Pos{}, []Pos{p}
			g.Of[p] = -1
			for len(todo) > 0 {
				u := todo[len(todo)-1]
				todo = todo[:len(todo)-1]
				comp = append(comp, u)
				for _, s := range steps {
					v := Pos{u.L, u.X + s[0], u.Y + s[1]}
					if _, done := g.Of[v]; !done && kind[v] == k && sp(v) == sp(p) {
						g.Of[v] = -1
						todo = append(todo, v)
					}
				}
			}
			add(k, comp)
		}
	}
	for _, k := range []string{Junction, GateSeg} {
		for _, p := range free {
			if kind[p] == k {
				add(k, []Pos{p})
			}
		}
	}
	seen := map[SegEdge]bool{}
	for _, p := range free {
		a := g.Of[p]
		nsteps := 0
		for _, e := range m.Next(p) {
			if e.Link == nil {
				nsteps++
			}
			b, ok := g.Of[e.To]
			if !ok || b == a {
				continue
			}
			se := SegEdge{From: a, To: b}
			if e.Link != nil {
				se.Link = e.Link.ID
			}
			if !seen[se] {
				seen[se] = true
				g.Edges = append(g.Edges, se)
			}
		}
		if kind[p] == Lane && nsteps == 1 {
			g.Deadends = append(g.Deadends, p)
		}
	}
	sort.Slice(g.Edges, func(i, j int) bool {
		x, y := g.Edges[i], g.Edges[j]
		if x.From != y.From {
			return x.From < y.From
		}
		if x.To != y.To {
			return x.To < y.To
		}
		return x.Link < y.Link
	})
	return g
}

// inBlock: p is in a 2x2 block of cells that all satisfy ok and lie in p's space.
func (m *Map) inBlock(p Pos, ok func(Pos) bool, sp func(Pos) string) bool {
	for _, a := range [][2]int{{-1, -1}, {-1, 0}, {0, -1}, {0, 0}} {
		all := true
		for _, d := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
			q := Pos{p.L, p.X + a[0] + d[0], p.Y + a[1] + d[1]}
			if !ok(q) || sp(q) != sp(p) {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}
