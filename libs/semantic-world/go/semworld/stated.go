package semworld

import (
	"fmt"
	"strings"
)

// What a service states. A provider read again on the world's schedule (a carrier's timetable for a journey the
// person settled on, a parcel's tracking) answers yes or no about a thing it holds: the journey is disrupted, the
// parcel is out for delivery. Its answer is neither a sensor's evidence nor a person's word: it is the service's own
// statement, outright and replaced by its next one, kept with whose it is and in its own words (Source{Kind:
// "service", Who, Ref}), so a watch on it turns its change into a moment (nina-narratives ontology/fields/travel.yaml,
// watch:). The variable is a binary (log-odds at ±LMax), so a watch reads it yes or no.
//
// A service states only on a variable that is its kind's: a new one, or one a service stated before. A sensed
// variable, a person's word, a member's conclusion are never overwritten by it. Forget drops an entry made of such
// statements once the thing is no longer held (the journey over, let go): an entry with anything else on it stays.
//
// The world never reads a clock: every call takes its `now`.

// State keeps a service's yes or no about an entry's variable (WHO: the service, REF: its words). An entry not known
// yet comes to be known by it, as a thing. → changed.
func (w *World) State(who, id, name, value, ref string, now float64) (bool, error) {
	if who == "" || who == "assistant" {
		return false, fmt.Errorf("semworld: a statement of a service needs the service")
	}
	if id == "" || name == "" || strings.ContainsAny(id, ". ") || strings.ContainsAny(name, ". ") {
		return false, fmt.Errorf("semworld: a service's statement needs an entry and a variable (no dots, no spaces)")
	}
	var odds float64
	switch value {
	case "yes":
		odds = LMax
	case "no":
		odds = -LMax
	default:
		return false, fmt.Errorf("semworld: a service states yes or no, not %q", value)
	}
	e := w.Entries[id]
	if e == nil {
		e = w.Add(&Entry{ID: id, Kind: KThing, Name: id})
	}
	if e.Kind != KThing || !servicesOnly(e) {
		return false, fmt.Errorf("semworld: %s is not a service's to state on", id)
	}
	v := e.Vars[name]
	if v != nil && v.Kind != VOdds {
		return false, fmt.Errorf("semworld: %s is not a service's to state", Key(id, name))
	}
	src := Source{Kind: "service", Who: who, Ref: ref}
	if v == nil {
		v = &Var{Kind: VOdds}
		e.Vars[name] = v
	} else if v.Odds == odds && v.Src == src {
		v.At = now
		return false, nil
	}
	v.Odds, v.At, v.Src, v.Unsure = odds, now, src, false
	w.changed(id, name, v)
	return true, nil
}

// Forget drops an entry that holds only services' statements (the thing no longer held). → it was dropped.
func (w *World) Forget(id string, now float64) (bool, error) {
	e := w.Entries[id]
	if e == nil {
		return false, nil
	}
	if e.Kind != KThing || !servicesOnly(e) {
		return false, fmt.Errorf("semworld: %s holds more than services' statements", id)
	}
	delete(w.Entries, id)
	return true, nil
}

// servicesOnly: every variable of the entry is a service's statement (an entry a service's statement made).
func servicesOnly(e *Entry) bool {
	for _, v := range e.Vars {
		if v.Src.Kind != "service" {
			return false
		}
	}
	return true
}
