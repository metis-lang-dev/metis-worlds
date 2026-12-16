package place

import (
	"fmt"
	"sort"
	"strings"
)

// Zone is a place in the containment tree (nina-narratives ontology base/places, BOT): a site, a building, a storey,
// a space; PartOf the zone it lies in ("" for a root). A Level's Storey and a Space's ID are zones.
type Zone struct {
	ID     string
	PartOf string
	Class  string // site, building, storey, space or under it (the ontology's)
}

// LiesIn: every zone z lies in, over any number of part_of steps, sorted (ontology wayfinding's lies_in). A zone that
// lies in itself is listed among its own (the ontology's flaw_inside_itself), and the walk stops there.
func (m *Map) LiesIn(z string) []string {
	parent := map[string]string{}
	for _, x := range m.Zones {
		parent[x.ID] = x.PartOf
	}
	seen := map[string]bool{}
	for y := parent[z]; y != "" && !seen[y]; y = parent[y] {
		seen[y] = true
	}
	return keys(seen)
}

// InZone: the nearest zone a segment's point lies in: its space, else its level's storey ("": none).
func (m *Map) InZone(g *Graph, seg int) string {
	s := g.Segments[seg]
	if s.Space != "" {
		return s.Space
	}
	if l := s.Cells[0].L; l < len(m.Levels) {
		return m.Levels[l].Storey
	}
	return ""
}

// PlacedIn: every zone a segment's point lies in: its own, and each that one lies in, sorted (wayfinding's
// placed_in).
func (m *Map) PlacedIn(g *Graph, seg int) []string {
	z := m.InZone(g, seg)
	if z == "" {
		return nil
	}
	out := map[string]bool{z: true}
	for _, y := range m.LiesIn(z) {
		out[y] = true
	}
	return keys(out)
}

func keys(s map[string]bool) []string {
	out := make([]string, 0, len(s))
	for k := range s {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Instance: the segment graph written as an instance of ontology behavior/wayfinding (its abstract types completed:
// zone, point, passage; part_of, in_zone, starts_at, ends_at), the point of segment i named p_<its id>, the passage
// of edge i t<i>. A segment in no zone is left out, with its passages (wayfinding's interface: one in_zone each).
func (m *Map) Instance(g *Graph, catalog string) string {
	var zones, points, passages []string
	var rows strings.Builder
	zs := map[string]bool{}
	for _, z := range m.Zones {
		zs[z.ID] = true
		if z.PartOf != "" {
			zs[z.PartOf] = true
			fmt.Fprintf(&rows, "part_of(%s, %s).\n", z.ID, z.PartOf)
		}
	}
	zones = keys(zs)
	pt := func(i int) string { return "p_" + g.Segments[i].ID }
	placed := map[int]bool{}
	for i := range g.Segments {
		if z := m.InZone(g, i); z != "" {
			placed[i] = true
			points = append(points, pt(i))
			fmt.Fprintf(&rows, "in_zone(%s, %s).\n", pt(i), z)
		}
	}
	for i, e := range g.Edges {
		if !placed[e.From] || !placed[e.To] {
			continue
		}
		t := fmt.Sprintf("t%d", i)
		passages = append(passages, t)
		fmt.Fprintf(&rows, "starts_at(%s, %s). ends_at(%s, %s).\n", t, pt(e.From), t, pt(e.To))
	}
	return fmt.Sprintf("catalog %s 1.\ntype zone {%s}.\ntype point {%s}.\ntype passage {%s}.\n%s",
		catalog, strings.Join(zones, " "), strings.Join(points, " "), strings.Join(passages, " "), rows.String())
}
