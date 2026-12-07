package semworld

import (
	"fmt"
	"sort"
	"strings"
)

// What she was told. A statement is a person's word about an entry that is neither evidence about something sensed
// (Report) nor a goal for a quantity (Aim): who somebody is, what their part is here, that they are away. It is kept
// on the entry as its own variable, exact, with who said it, in which turn and when; a later word replaces it, it
// can be taken back, and it may have an end, after which it no longer stands. It is never fused with a reading and
// never written by the assistant's own word. Which relations there are, and who may state one, is not decided here:
// that is the rules' (the ontology and the memory member); the world only keeps what was admitted.
//
// The statement is a categorical variable of one value (so a world's hash and snapshot carry it as any variable, and
// a world with no statement hashes as before); its end, when it has one, is a quantity beside it.

// ToldOf names the variable that keeps a statement of a relation; untilOf, its end.
func ToldOf(relation string) string  { return relation + "_told" }
func untilOf(relation string) string { return relation + "_told_until" }

// Statement is one thing she was told, as it stands.
type Statement struct {
	About    string  `json:"about"`    // the entry
	Relation string  `json:"relation"` // what is said of it
	Value    string  `json:"value"`
	Who      string  `json:"who"` // who said it
	Ref      string  `json:"ref,omitempty"`
	At       float64 `json:"at"`
	Until    float64 `json:"until,omitempty"` // 0: no end
}

// Tell keeps a person's statement about an entry (replacing an earlier one of the same relation). An entry not known
// yet comes to be known by it, as an agent: that is how a person who introduces herself enters the world. until is
// its end (0: none). → changed.
func (w *World) Tell(person, id, relation, value, ref string, until, now float64) (bool, error) {
	if person == "" || person == "assistant" {
		return false, fmt.Errorf("semworld: the assistant's own words are no statement")
	}
	if id == "" || relation == "" || value == "" || strings.ContainsAny(relation, ". ") {
		return false, fmt.Errorf("semworld: a statement needs an entry, a relation and a value")
	}
	if until != 0 && until <= now {
		return false, fmt.Errorf("semworld: a statement that has ended already")
	}
	e := w.Entries[id]
	if e == nil {
		e = w.Add(&Entry{ID: id, Kind: KAgent, Name: id})
	}
	name := ToldOf(relation)
	v := e.Vars[name]
	same := v != nil && len(v.Values) == 1 && v.Values[0] == value && w.until(e, relation) == until
	if v == nil {
		v = &Var{Kind: VCat}
		e.Vars[name] = v
	}
	v.Values, v.Cat = []string{value}, Belief{value: 1}
	v.At, v.Src, v.Unsure = now, Source{Kind: "person", Who: person, Ref: ref}, false
	delete(e.Vars, untilOf(relation))
	if until != 0 {
		e.Vars[untilOf(relation)] = &Var{Kind: VGauss, G: Gauss{Mean: until, Known: true}, At: now, Src: v.Src}
	}
	if !same {
		w.changed(id, name, v)
	}
	return !same, nil
}

func (w *World) until(e *Entry, relation string) float64 {
	if u := e.Vars[untilOf(relation)]; u != nil && u.G.Known {
		return u.G.Mean
	}
	return 0
}

// Untell takes a statement back. → there was one.
func (w *World) Untell(id, relation string) bool {
	e := w.Entries[id]
	if e == nil || e.Vars[ToldOf(relation)] == nil {
		return false
	}
	v := e.Vars[ToldOf(relation)]
	delete(e.Vars, ToldOf(relation))
	delete(e.Vars, untilOf(relation))
	v.Values, v.Cat = nil, nil
	w.changed(id, ToldOf(relation), v)
	return true
}

// Told is the statement of a relation about an entry as it stands at now (not one that has ended).
func (w *World) Told(id, relation string, now float64) (Statement, bool) {
	e := w.Entries[id]
	if e == nil {
		return Statement{}, false
	}
	v := e.Vars[ToldOf(relation)]
	if v == nil || len(v.Values) != 1 {
		return Statement{}, false
	}
	s := Statement{About: id, Relation: relation, Value: v.Values[0], Who: v.Src.Who, Ref: v.Src.Ref, At: v.At, Until: w.until(e, relation)}
	if s.Until != 0 && now >= s.Until {
		return Statement{}, false
	}
	return s, true
}

// Tolds are all the statements standing at now, by entry and relation.
func (w *World) Tolds(now float64) []Statement {
	var out []Statement
	for id, e := range w.Entries {
		for name := range e.Vars {
			if rel, ok := strings.CutSuffix(name, "_told"); ok {
				if s, ok := w.Told(id, rel, now); ok {
					out = append(out, s)
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].About != out[j].About {
			return out[i].About < out[j].About
		}
		return out[i].Relation < out[j].Relation
	})
	return out
}
