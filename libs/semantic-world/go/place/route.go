package place

import "container/heap"

// Way is a route: its cells, start to end, its cost (10 a metre; a link at its time), and its decision points.
type Way struct {
	Cells  []Pos
	Cost   int
	Points []Point
}

// Point is where something is said: the start, a turn or a choice at a junction or a gate, a link ridden, the end.
type Point struct {
	At   Pos
	What string // start, left, right, straight, link, end
	Link string // the link ridden (What link)
}

// Metres: the way's walked length, its links left out, in whole metres.
func (w Way) Metres() int {
	n := 0
	for i := 1; i < len(w.Cells); i++ {
		a, b := w.Cells[i-1], w.Cells[i]
		if a.L != b.L {
			continue
		}
		if a.X != b.X && a.Y != b.Y {
			n += Diagonal
		} else {
			n += Straight
		}
	}
	return (n + 5) / 10
}

type item struct {
	p          Pos
	cost, hops int
}

type pq []item

func (q pq) Len() int { return len(q) }
func (q pq) Less(i, j int) bool {
	a, b := q[i], q[j]
	if a.cost != b.cost {
		return a.cost < b.cost
	}
	if a.hops != b.hops {
		return a.hops < b.hops
	}
	return a.p.less(b.p)
}
func (q pq) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *pq) Push(x any)   { *q = append(*q, x.(item)) }
func (q *pq) Pop() any     { o := *q; x := o[len(o)-1]; *q = o[:len(o)-1]; return x }

// Route: Dijkstra from a cell to the nearest cell of to, over the steps and the open links. Ties go to fewer cells,
// then to the smaller (level, row, column), so the order the map was given in changes nothing. ok false: no way.
func (m *Map) Route(from Pos, to []Pos) (Way, bool) { return m.route(from, to, nil) }

// route: Route over the steps whose things ok allows (nil: all).
func (m *Map) route(from Pos, to []Pos, ok func(Elem) bool) (Way, bool) {
	goal := map[Pos]bool{}
	for _, p := range to {
		goal[p] = true
	}
	type rec struct {
		cost, hops int
		prev       Pos
		has        bool
		link       string
	}
	best := map[Pos]rec{from: {}}
	q := &pq{{p: from}}
	end, found := Pos{}, false
	for q.Len() > 0 {
		it := heap.Pop(q).(item)
		if r := best[it.p]; it.cost > r.cost || (it.cost == r.cost && it.hops > r.hops) {
			continue
		}
		if goal[it.p] {
			end, found = it.p, true
			break
		}
	next:
		for _, e := range m.Next(it.p) {
			if ok != nil {
				for _, x := range m.elems(e.To, e.Link) {
					if !ok(x) {
						continue next
					}
				}
			}
			c, h := it.cost+e.Cost, it.hops+1
			r, seen := best[e.To]
			better := !seen || c < r.cost || (c == r.cost && (h < r.hops || (h == r.hops && it.p.less(r.prev))))
			if !better {
				continue
			}
			lk := ""
			if e.Link != nil {
				lk = e.Link.ID
			}
			best[e.To] = rec{cost: c, hops: h, prev: it.p, has: true, link: lk}
			heap.Push(q, item{p: e.To, cost: c, hops: h})
		}
	}
	if !found {
		return Way{}, false
	}
	var cells []Pos
	links := map[int]string{}
	for p := end; ; {
		cells = append(cells, p)
		r := best[p]
		if !r.has {
			break
		}
		if r.link != "" {
			links[len(cells)] = r.link // the ride into p: reversed below
		}
		p = r.prev
	}
	for i, j := 0, len(cells)-1; i < j; i, j = i+1, j-1 {
		cells[i], cells[j] = cells[j], cells[i]
	}
	n := len(cells)
	rode := map[int]string{} // index of the cell the ride starts from
	for k, id := range links {
		rode[n-1-k] = id
	}
	w := Way{Cells: cells, Cost: best[end].cost}
	w.Points = m.points(cells, rode)
	return w, true
}

// points: the start; at each junction or gate the way passes, a left, a right or straight on (left and right from
// the heading on the grid, rows growing down); each link ridden; the end.
func (m *Map) points(cells []Pos, rode map[int]string) []Point {
	out := []Point{{At: cells[0], What: "start"}}
	if id, ok := rode[0]; ok && len(cells) > 1 { // the way starts on a landing: the ride is said too
		out = append(out, Point{At: cells[0], What: "link", Link: id})
	}
	for i := 1; i < len(cells)-1; i++ {
		if id, ok := rode[i]; ok {
			out = append(out, Point{At: cells[i], What: "link", Link: id})
			continue
		}
		a, p, b := cells[i-1], cells[i], cells[i+1]
		if a.L != p.L || b.L != p.L {
			continue
		}
		k := m.kind(p)
		junction := k == Door
		if !junction && k != Void {
			n := 0
			for _, s := range steps[:4] {
				if m.kind(Pos{p.L, p.X + s[0], p.Y + s[1]}).Free() {
					n++
				}
			}
			junction = n >= 3 && m.kind(p) != Floor
		}
		h1 := [2]int{p.X - a.X, p.Y - a.Y}
		h2 := [2]int{b.X - p.X, b.Y - p.Y}
		dot := h1[0]*h2[0] + h1[1]*h2[1]
		cross := h1[0]*h2[1] - h1[1]*h2[0]
		switch {
		case dot <= 0 && cross > 0:
			out = append(out, Point{At: p, What: "right"})
		case dot <= 0 && cross < 0:
			out = append(out, Point{At: p, What: "left"})
		case junction:
			out = append(out, Point{At: p, What: "straight"})
		}
	}
	return append(out, Point{At: cells[len(cells)-1], What: "end"})
}
