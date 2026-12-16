package place

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// What is believed of a map, and what is only told (design v3 §2 "What is believed", §4). The map starts rough and
// learns: each source moves the belief that a thing is passable by how far it is trusted (log-odds, clamped at
// ±semworld.LMax, as the world's). Staff's closures are told outright: no evidence moves them.
//
// The trust numbers are v3's guesses, to be fitted on an office's own corrections; none comes from fiction.
const (
	TrustPlan    = 0.65 // a converted plan's picture
	TrustWord    = 0.7  // a visitor's or anybody's word (semworld.Report's default)
	TrustFollow  = 0.7  // a way she gave, followed to its end
	TrustWalk    = 0.9  // a walk survey
	TrustListing = 0.9  // the directory, a plugin's port
	ShutHalf     = 3600 // "shut now" fades with this half-life, in seconds
)

// The cuts of a passage's state (semworld's levels: 0.3 / 0.7).
const (
	CutBlocked = 0.3
	CutSure    = 0.7
)

// State of a thing on a way, or of a way: its least sure thing's.
type State int

const (
	Passable State = iota
	Unsure
	Blocked
)

func (s State) String() string { return [...]string{"passable", "unsure", "blocked"}[s] }

// Elem names a thing a way passes: a cell (Pos), a gate, a link, a space (ID).
type Elem struct {
	Kind string // cell, gate, link, space
	ID   string
	At   Pos
}

func (e Elem) key() string {
	if e.Kind == "cell" {
		return fmt.Sprintf("cell %d %d %d", e.At.L, e.At.X, e.At.Y)
	}
	return e.Kind + " " + e.ID
}

// Told is a fact told outright by somebody allowed to (a closure): until 0, for good; after until, it has run out.
type Told struct {
	Closed bool
	Until  float64
	Who    string
}

type shut struct {
	odds, at float64
}

// Beliefs: the evidence on a map's things. The zero value is ready.
type Beliefs struct {
	odds  map[string]float64 // lasting evidence that a thing is passable
	level map[int]float64    // lasting evidence on every cell of a level (a plan drew it)
	once  map[string]bool    // a source's claim counted once: who, thing, value
	shuts map[string]shut    // "shut now", by who and thing: fades
	told  map[string]Told    // outright, by thing
}

func (b *Beliefs) init() {
	if b.odds == nil {
		b.odds, b.level, b.once, b.shuts, b.told = map[string]float64{}, map[int]float64{}, map[string]bool{}, map[string]shut{}, map[string]Told{}
	}
}

func clamp(x float64) float64 { return math.Max(-semworld.LMax, math.Min(semworld.LMax, x)) }

// See: a source (who) says a thing is passable or not, at its trust: counted once for that source and claim (a
// copy, a retry, the same person again adds nothing). → counted.
func (b *Beliefs) See(who string, e Elem, free bool, trust float64) bool {
	b.init()
	k := fmt.Sprintf("%s|%s|%v", who, e.key(), free)
	if b.once[k] {
		return false
	}
	b.once[k] = true
	d := semworld.LogOdds(trust)
	if !free {
		d = -d
	}
	b.odds[e.key()] = clamp(b.odds[e.key()] + d)
	return true
}

// Drew: a source drew a whole level (a converted plan): each of its cells is believed there, at its trust, once.
func (b *Beliefs) Drew(who string, level int, trust float64) bool {
	b.init()
	k := fmt.Sprintf("%s|level %d", who, level)
	if b.once[k] {
		return false
	}
	b.once[k] = true
	b.level[level] = clamp(b.level[level] + semworld.LogOdds(trust))
	return true
}

// Shut: somebody says a thing is shut now (a door, a lift): it fades back within hours (ShutHalf). Their latest word
// replaces their earlier one on the same thing.
func (b *Beliefs) Shut(who string, e Elem, trust, now float64) {
	b.init()
	b.shuts[who+"|"+e.key()] = shut{odds: -semworld.LogOdds(trust), at: now}
}

// Tell: staff tell a thing closed (until 0: for good) or open again (Closed false: the closure lifted).
func (b *Beliefs) Tell(e Elem, t Told) {
	b.init()
	if !t.Closed {
		delete(b.told, e.key())
		return
	}
	b.told[e.key()] = t
}

// P: the belief that a thing is passable now (lasting evidence, its level's drawing for a cell, the fading shuts).
func (b *Beliefs) P(e Elem, now float64) float64 {
	b.init()
	x := b.odds[e.key()]
	if e.Kind == "cell" {
		x += b.level[e.At.L]
	}
	suffix := "|" + e.key()
	for k, s := range b.shuts {
		if len(k) > len(suffix) && k[len(k)-len(suffix):] == suffix {
			x += s.odds * math.Exp2(-math.Max(0, now-s.at)/ShutHalf)
		}
	}
	return semworld.P(clamp(x))
}

// State of a thing now: blocked while told closed, or believed below 0.3; unsure between 0.3 and 0.7; else
// passable. A closure that has run out leaves the thing as it was believed before it: staff's until is their word
// that it reopens then (nina-controller, 2026-12-17; a closure never moved the belief).
func (b *Beliefs) State(e Elem, now float64) State {
	b.init()
	if t, ok := b.told[e.key()]; ok && (t.Until == 0 || now < t.Until) {
		return Blocked
	}
	p := b.P(e, now)
	switch {
	case p < CutBlocked:
		return Blocked
	case p < CutSure:
		return Unsure
	}
	return Passable
}

// elems: the things a step onto q passes: the cell, its gate, its space; and a link ridden.
func (m *Map) elems(q Pos, link *Link) []Elem {
	if link != nil {
		return []Elem{{Kind: "link", ID: link.ID}, {Kind: "cell", At: q}}
	}
	out := []Elem{{Kind: "cell", At: q}}
	if g := m.gate[q]; g != nil {
		out = append(out, Elem{Kind: "gate", ID: g.ID})
	}
	if s := m.space[q]; s != "" {
		out = append(out, Elem{Kind: "space", ID: s})
	}
	return out
}

// Ways: the route from a cell to the nearest of to, over what is believed: first over the passable only; if there
// is none, with the unsure; if none, with the blocked. → the way, its state (its least sure thing's), that thing
// (the first on the way, for "I'm not sure the door by the kitchen is open"), and whether there is a way at all.
//
// only, when given, leaves out what an audience may not pass (open_to) or a step-free way may not (a gate, a link
// not checked step-free), in every tier.
func (m *Map) Ways(b *Beliefs, now float64, from Pos, to []Pos, only func(Elem) bool) (Way, State, Elem, bool) {
	for tier := Passable; tier <= Blocked; tier++ {
		allow := tier
		w, ok := m.route(from, to, func(e Elem) bool { return (only == nil || only(e)) && b.State(e, now) <= allow })
		if !ok {
			continue
		}
		worst, at := Passable, Elem{}
		var prev Pos
		for i, c := range w.Cells {
			var lk *Link
			if i > 0 && c.L != prev.L {
				for _, k := range m.links[prev] {
					if k.A == c || k.B == c {
						lk = k
					}
				}
			}
			prev = c
			for _, e := range m.elems(c, lk) {
				if s := b.State(e, now); s > worst {
					worst, at = s, e
				}
			}
		}
		return w, worst, at, true
	}
	return Way{}, Blocked, Elem{}, false
}

// BeliefsState is Beliefs as kept in a snapshot.
type BeliefsState struct {
	Odds  map[string]float64
	Level map[int]float64
	Once  map[string]bool
	Shuts map[string][2]float64 // odds, at
	Told  map[string]Told
}

// Export: the beliefs as kept.
func (b *Beliefs) Export() BeliefsState {
	b.init()
	s := BeliefsState{Odds: map[string]float64{}, Level: map[int]float64{}, Once: map[string]bool{}, Shuts: map[string][2]float64{}, Told: map[string]Told{}}
	for k, v := range b.odds {
		s.Odds[k] = v
	}
	for k, v := range b.level {
		s.Level[k] = v
	}
	for k := range b.once {
		s.Once[k] = true
	}
	for k, v := range b.shuts {
		s.Shuts[k] = [2]float64{v.odds, v.at}
	}
	for k, v := range b.told {
		s.Told[k] = v
	}
	return s
}

// Import: the beliefs from a snapshot's.
func (b *Beliefs) Import(s BeliefsState) {
	*b = Beliefs{}
	b.init()
	for k, v := range s.Odds {
		b.odds[k] = v
	}
	for k, v := range s.Level {
		b.level[k] = v
	}
	for k := range s.Once {
		b.once[k] = true
	}
	for k, v := range s.Shuts {
		b.shuts[k] = shut{odds: v[0], at: v[1]}
	}
	for k, v := range s.Told {
		b.told[k] = v
	}
}

// HashText: the beliefs in a fixed order, for the world's hash.
func (b *Beliefs) HashText() string {
	s := b.Export()
	var out strings.Builder
	for _, k := range sortedKeys(s.Odds) {
		fmt.Fprintf(&out, "bo %s %.6f\n", k, s.Odds[k])
	}
	lv := make([]int, 0, len(s.Level))
	for k := range s.Level {
		lv = append(lv, k)
	}
	sort.Ints(lv)
	for _, k := range lv {
		fmt.Fprintf(&out, "bl %d %.6f\n", k, s.Level[k])
	}
	for _, k := range sortedKeys(s.Once) {
		fmt.Fprintf(&out, "b1 %s\n", k)
	}
	for _, k := range sortedKeys(s.Shuts) {
		fmt.Fprintf(&out, "bs %s %v\n", k, s.Shuts[k])
	}
	for _, k := range sortedKeys(s.Told) {
		fmt.Fprintf(&out, "bt %s %+v\n", k, s.Told[k])
	}
	return out.String()
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
