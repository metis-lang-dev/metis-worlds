package home

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/place"
	"github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// The premises' building map (nina-mapper, s-e5c5ec2d; design v3 §4, §5): one map, its beliefs, what staff told, and
// the one way asked. Events:
//
//	map_seen   Person (the source) Trust Map    a converter's or a walk's map: evidence at its trust (plan 0.65)
//	map_edit   Person Map                       staff's map, outright: it becomes the map, its things set at the clamp
//	map_told   Person ID Var Value Until        what is only told: closed (true|false), open_to (["employee",..]),
//	                                            step_free (true|false), shown (true|false)
//	way        Way                              the way asked (Way.To empty: none held)
//
// Refused: a map that does not check (place.File.Map), an unknown id. A world with no map hashes as it did.
// Nothing here names a person: Holds are a unit's.

// WayAsk is the way asked: from a mark or a zone, to the places the host resolved the words to (two: she asks which),
// for an audience (the premises binding's: a visitor unless told apart), step-free or not.
type WayAsk struct {
	Member   string   `json:"member,omitempty"`
	From     string   `json:"from"`
	To       []string `json:"to"`
	Audience string   `json:"audience"`
	StepFree bool     `json:"step_free,omitempty"`
}

// WayOut is the way as the host and her rules get it: the frame (closed keys only, the same size whatever the
// building), and the steps for the host alone (the map is never projected to a model).
type WayOut struct {
	Member string
	Frame  map[string]string
	Cells  []place.Pos
	Points []place.Point
	Metres int
	Weak   string // the least sure thing on the way ("gate d1"), when it is not passable
}

type placeHeld struct {
	file   place.File
	m      *place.Map
	b      place.Beliefs
	edited bool              // staff's map holds the geometry; a seen map adds evidence only
	told   map[string]string // "id what" -> value (open_to, step_free, shown)
	way    *WayAsk
}

// TrustStaff: staff's edits, at the clamp.
var TrustStaff = semworld.P(semworld.LMax)

func (h *Home) applyPlace(ev Event, out *Out) error {
	switch ev.Kind {
	case "map_seen", "map_edit":
		if ev.Map == nil {
			return fmt.Errorf("home: %s with no map", ev.Kind)
		}
		m, err := ev.Map.Map()
		if err != nil {
			return err
		}
		if h.place == nil {
			h.place = &placeHeld{told: map[string]string{}}
		}
		p := h.place
		who, trust := ev.Person, ev.Trust
		if ev.Kind == "map_edit" {
			who, trust = "staff "+ev.Person, TrustStaff
		} else if trust <= 0 {
			trust = place.TrustPlan
		}
		if who == "" || who == "staff " {
			return fmt.Errorf("home: %s with no source", ev.Kind)
		}
		if ev.Kind == "map_edit" || !p.edited {
			p.file, p.m = *ev.Map, m
			p.edited = p.edited || ev.Kind == "map_edit"
		}
		for l := range m.Levels {
			p.b.Drew(who, l, trust)
		}
		for _, g := range m.Gates {
			p.b.See(who, place.Elem{Kind: "gate", ID: g.ID}, g.Open, trust)
		}
		for _, k := range m.Links {
			p.b.See(who, place.Elem{Kind: "link", ID: k.ID}, true, trust)
		}
		for _, s := range m.Spaces {
			p.b.See(who, place.Elem{Kind: "space", ID: s.ID}, true, trust)
		}
	case "map_told":
		p := h.place
		if p == nil {
			return fmt.Errorf("home: map_told with no map")
		}
		e, ok := p.elem(ev.ID)
		if !ok {
			return fmt.Errorf("home: map_told: unknown id %q", ev.ID)
		}
		switch ev.Var {
		case "closed":
			p.b.Tell(e, place.Told{Closed: ev.Value == "true", Until: ev.Until, Who: ev.Person})
		case "open_to", "step_free", "shown":
			p.told[ev.ID+" "+ev.Var] = ev.Value
		default:
			return fmt.Errorf("home: map_told: %q is not told", ev.Var)
		}
	case "way":
		if ev.Way == nil || len(ev.Way.To) == 0 {
			if h.place != nil {
				h.place.way = nil
			}
			return nil
		}
		if h.place == nil {
			h.place = &placeHeld{told: map[string]string{}}
		}
		w := *ev.Way
		h.place.way = &w
	}
	if h.place != nil && h.place.way != nil {
		o := h.place.compute(h.lastAt)
		out.Way = &o
	}
	return nil
}

// elem: the gate, link or space an id names.
func (p *placeHeld) elem(id string) (place.Elem, bool) {
	if p.m == nil {
		return place.Elem{}, false
	}
	for _, g := range p.m.Gates {
		if g.ID == id {
			return place.Elem{Kind: "gate", ID: id}, true
		}
	}
	for _, k := range p.m.Links {
		if k.ID == id {
			return place.Elem{Kind: "link", ID: id}, true
		}
	}
	for _, s := range p.m.Spaces {
		if s.ID == id {
			return place.Elem{Kind: "space", ID: id}, true
		}
	}
	for _, l := range p.m.Levels {
		if l.Storey == id {
			return place.Elem{Kind: "space", ID: id}, true
		}
	}
	return place.Elem{}, false
}

// admits: the audience may pass e (no open_to told: anybody).
func (p *placeHeld) admits(e place.Elem, audience string) bool {
	v, ok := p.told[e.ID+" open_to"]
	if !ok || e.Kind == "cell" {
		return true
	}
	var who []string
	if json.Unmarshal([]byte(v), &who) != nil {
		return false // a list that does not read lets nobody in
	}
	for _, a := range who {
		if a == audience {
			return true
		}
	}
	return false
}

// stepFree: e is checked step-free: yes, no (told not), or unknown.
func (p *placeHeld) stepFree(e place.Elem) string {
	if v, ok := p.told[e.ID+" step_free"]; ok {
		if v == "true" {
			return "yes"
		}
		return "no"
	}
	switch e.Kind {
	case "gate":
		for _, g := range p.m.Gates {
			if g.ID == e.ID && g.StepFree {
				return "yes"
			}
		}
	case "link":
		for _, k := range p.m.Links {
			if k.ID == e.ID && k.StepFree {
				return "yes"
			}
		}
	default:
		return "yes" // a cell, a space: only gates and links are steps
	}
	return "unknown"
}

// compute: the held way, over the map as believed now, as the frame and the steps.
func (p *placeHeld) compute(now float64) WayOut {
	a := p.way
	o := WayOut{Member: a.Member, Frame: map[string]string{"way_state": "way_none", "place_found": "none"}}
	if p.m == nil {
		return o
	}
	var to [][]place.Pos
	for _, id := range a.To {
		if c := p.m.Cells(id); len(c) > 0 && p.tellable(id, a.Audience) {
			to = append(to, c)
		}
	}
	switch {
	case len(to) == 0:
		return o
	case len(to) > 1:
		o.Frame["place_found"] = "many"
		return o
	}
	o.Frame["place_found"] = "one"
	o.Frame["place_sure"] = "no"
	if e, ok := p.elem(a.To[0]); ok && p.b.P(e, now) >= place.CutSure {
		o.Frame["place_sure"] = "yes"
	}
	if mk := p.mark(a.To[0]); mk != nil && mk.Kind == "meeting_point" {
		o.Frame["way_ends"] = "meeting_point"
	} else {
		o.Frame["way_ends"] = "place"
	}
	from := p.m.Cells(a.From)
	if len(from) == 0 {
		return o
	}
	only := func(e place.Elem) bool {
		return p.admits(e, a.Audience) && (!a.StepFree || p.stepFree(e) == "yes")
	}
	w, st, weak, ok := p.m.Ways(&p.b, now, from[0], to[0], only)
	if !ok {
		if _, _, _, any := p.m.Ways(&p.b, now, from[0], to[0], nil); any {
			o.Frame["way_admits"] = "no" // there is a way, not for them (or not step-free)
		}
		return o
	}
	o.Frame["way_admits"] = "yes"
	o.Frame["way_state"] = "way_" + st.String()
	o.Cells, o.Points, o.Metres = w.Cells, w.Points, w.Metres()
	if st != place.Passable {
		o.Weak = weak.Kind + " " + weak.ID
	}
	sf := "yes"
	for _, e := range p.onWay(w) {
		switch p.stepFree(e) {
		case "no":
			sf = "no"
		case "unknown":
			if sf == "yes" {
				sf = "unknown"
			}
		}
	}
	o.Frame["way_step_free"] = sf
	if l := p.leaves(from[0], w.Cells[len(w.Cells)-1]); l != "" {
		o.Frame["way_leaves"] = l
	}
	return o
}

// tellable: a place the audience may be told of (shown false on its storey: not to visitors).
func (p *placeHeld) tellable(id, audience string) bool {
	if audience == "employee" {
		return true
	}
	for _, c := range p.m.Cells(id) {
		if p.told[p.m.Levels[c.L].Storey+" shown"] == "false" {
			return false
		}
	}
	return true
}

func (p *placeHeld) mark(id string) *place.Mark {
	for i := range p.m.Marks {
		if p.m.Marks[i].ID == id {
			return &p.m.Marks[i]
		}
	}
	return nil
}

// onWay: the gates and links a way passes.
func (p *placeHeld) onWay(w place.Way) []place.Elem {
	var out []place.Elem
	gate := map[place.Pos]string{}
	for _, g := range p.m.Gates {
		gate[g.At] = g.ID
	}
	for _, c := range w.Cells {
		if id, ok := gate[c]; ok {
			out = append(out, place.Elem{Kind: "gate", ID: id})
		}
	}
	for _, pt := range w.Points {
		if pt.Link != "" {
			out = append(out, place.Elem{Kind: "link", ID: pt.Link})
		}
	}
	return out
}

// leaves: what the way crosses: another site, building or storey ("": it stays on one storey).
func (p *placeHeld) leaves(a, b place.Pos) string {
	if a.L == b.L {
		return ""
	}
	up := func(l int, class string) string {
		for _, z := range p.m.LiesIn(p.m.Levels[l].Storey) {
			for _, x := range p.m.Zones {
				if x.ID == z && x.Class == class {
					return z
				}
			}
		}
		return ""
	}
	switch {
	case up(a.L, "site") != up(b.L, "site"):
		return "site"
	case up(a.L, "building") != up(b.L, "building"):
		return "building"
	}
	return "storey"
}

// placeHash: the held map, its beliefs, what is told, the way; "" with no map (the world hashes as it did).
func (p *placeHeld) hashText() string {
	if p == nil {
		return ""
	}
	var s strings.Builder
	f, _ := json.Marshal(p.file)
	fmt.Fprintf(&s, "M %s %v\n", f, p.edited)
	s.WriteString(p.b.HashText())
	keys := make([]string, 0, len(p.told))
	for k := range p.told {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&s, "MT %s %s\n", k, p.told[k])
	}
	if p.way != nil {
		fmt.Fprintf(&s, "MW %+v\n", *p.way)
	}
	return s.String()
}

// placeSnap is the map's state in a snapshot.
type placeSnap struct {
	File    []byte
	Edited  bool
	Beliefs place.BeliefsState
	Told    map[string]string
	Way     *WayAsk
}

func (p *placeHeld) snap() placeSnap {
	f, _ := json.Marshal(p.file)
	return placeSnap{File: f, Edited: p.edited, Beliefs: p.b.Export(), Told: p.told, Way: p.way}
}

func (s placeSnap) held() (*placeHeld, error) {
	p := &placeHeld{edited: s.Edited, told: s.Told, way: s.Way}
	if p.told == nil {
		p.told = map[string]string{}
	}
	if len(s.File) > 0 && string(s.File) != "null" {
		if err := json.Unmarshal(s.File, &p.file); err != nil {
			return nil, err
		}
		if len(p.file.Levels) > 0 {
			m, err := p.file.Map()
			if err != nil {
				return nil, err
			}
			p.m = m
		}
	}
	p.b.Import(s.Beliefs)
	return p, nil
}
