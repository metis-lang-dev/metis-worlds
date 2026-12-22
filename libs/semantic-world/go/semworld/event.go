package semworld

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
)

// The world's input, with no domain in it (nina-split step 2, 2026-12-22). A host keeps its events in a log and
// rebuilds the world by applying them again. Each event carries its world time, At, so the world never reads a clock.
//
// The neutral kinds are the ones a world folds by itself (ApplyNeutral):
//
//	item       Item           Taste.Register (an item a domain offers, with its tags)
//	prefer     ID Pref Delta  Taste.Prefer (evidence: kept +1, skipped -1, in a context)
//	prior      Value Pref Delta  Taste.Prior (the character's lean for a tag, Value, in a context)
//	curious    Delta          Taste.Curious
//	schedule   Sched          Schedule.Set;    unschedule Member ID   Schedule.Cancel
//	watch      Watch          Watches.Set;     unwatch    Member ID   Watches.Cancel
//	report     Person ID Var Value Ref        World.Report (a person's word)
//	aim        Person ID Var Value Ref        World.Aim (a goal for a quantity; Value "": taken back)
//	tell       Person ID Var Value Ref Until  World.Tell (a statement about an entry; Value "": taken back)
//	state      Member ID Var Value Ref        World.State (a service's yes | no about an entry's variable)
//	forget     ID                             World.Forget
//	conclude   Member Fact On Rule            World.Conclude (a Metis member's fact)
//
// A domain takes every other kind (Domain), among them a member's subject and deed on the domain's parts:
//
//	focus      Member Sel Var Value           the member's subject (no Sel: none); Out.Subject
//	act        Member Do Rule Ref             a deed on the member's subject; Out.Orders and Out.Left
//
// It also takes the neutral form of a source's report:
//
//	reading    ID Value Attrs Taken           a source (ID: the sensor or entity) reads VALUE, with its attributes;
//	                                          Taken: when the source took it (seconds, 0: unknown)
//
// What the domain understands by a reading is up to the domain. A home reads Home Assistant's states as readings.
// A domain's own fields (a discovered home, a deed, a map) stay in Ext under their JSON names, so a line written by
// a domain comes back the same through Decode and Encode.
type Event struct {
	// Seq is the event's number in the host's log: set after it is appended, and again on a replay; never kept.
	Seq    int64   `json:"-"`
	At     float64 `json:"at"`
	Kind   string  `json:"kind"`
	ID     string  `json:"id,omitempty"`
	Var    string  `json:"var,omitempty"`
	Value  string  `json:"value,omitempty"`
	Person string  `json:"person,omitempty"`
	Ref    string  `json:"ref,omitempty"`
	Until  float64 `json:"until,omitempty"`
	Member string  `json:"member,omitempty"`
	Fact   string  `json:"fact,omitempty"`
	On     bool    `json:"on,omitempty"`
	Rule   string  `json:"rule,omitempty"`
	// a reading
	Attrs map[string]any `json:"attrs,omitempty"`
	Taken float64        `json:"taken,omitempty"`
	// the taste
	Item  *Item    `json:"item,omitempty"`
	Pref  *Context `json:"pref,omitempty"`
	Delta float64  `json:"delta,omitempty"`
	// the schedule and the watches
	Sched *Sched `json:"sched,omitempty"`
	Watch *Watch `json:"watch,omitempty"`
	// a member's subject (focus: Sel, with Var and Value for a set) and its deed (act: Do, with Rule and Ref)
	Sel *Selection `json:"sel,omitempty"`
	Do  *Deed      `json:"do,omitempty"`
	// Ext: a domain's own fields, by JSON name, as they came (Decode); Encode writes them back beside the rest.
	Ext map[string]json.RawMessage `json:"-"`
}

// Out is what applying an event produced: outputs, recomputed by a replay, never read back.
type Out struct {
	Surprises []Surprise          // the surprises this event raised
	Wake      map[string]bool     // settle: the members that beat
	Lines     map[string][]string // settle: each member's do-lines
	Projected []Line              // settle: the world's lines for the LLMs
	Due       []Sched             // settle: the schedule's entries that fell due
	Changed   []Changed           // settle: the watches that fired
	Occurred  []Occurrence        // settle: what the world saw happen to a part of the domain
	Subject   *Framed             // focus: the subject as resolved
	Orders    []Order             // act: what each provider is asked
	Left      []Left              // act: the subject's parts the deed did not act on, and why
	Ext       any                 // the domain's own outputs (a home's receipts, what it found, the way)
}

// Domain is what a world is about (a home, a cabin). It takes every event: the neutral kinds by ApplyNeutral on its
// world, the rest by itself, readings included.
type Domain interface {
	Take(ev Event) (Out, error)
	// Hash is a checkpoint: a digest of everything a replay must reproduce.
	Hash() string
}

// Neutral are the kinds ApplyNeutral folds.
var Neutral = map[string]bool{
	"item": true, "curious": true, "prefer": true, "prior": true, "schedule": true, "unschedule": true,
	"watch": true, "unwatch": true, "report": true, "aim": true, "tell": true, "state": true, "forget": true,
	"conclude": true,
}

// ApplyNeutral folds a neutral event into W, under W's lock. handled is false for a kind that is not neutral,
// which is the domain's.
func ApplyNeutral(w *World, ev Event) (handled bool, err error) {
	if !Neutral[ev.Kind] {
		return false, nil
	}
	w.Lock()
	defer w.Unlock()
	switch ev.Kind {
	case "item":
		if ev.Item == nil {
			return true, shape("item without an item")
		}
		w.Taste.Register(*ev.Item)
	case "curious":
		w.Taste.Curious = ev.Delta
	case "prefer", "prior":
		c := Context{}
		if ev.Pref != nil {
			c = *ev.Pref
		}
		if ev.Kind == "prefer" {
			w.Taste.Prefer(ev.ID, c, ev.Delta, ev.At)
		} else {
			w.Taste.Prior(ev.Value, c, ev.Delta)
		}
	case "schedule":
		if ev.Sched == nil {
			return true, shape("schedule without an entry")
		}
		err = w.Sched.Set(*ev.Sched, ev.At)
	case "unschedule":
		w.Sched.Cancel(ev.Member, ev.ID)
	case "watch":
		if ev.Watch == nil {
			return true, shape("watch without a watch")
		}
		err = w.Watches.Set(*ev.Watch)
	case "unwatch":
		w.Watches.Cancel(ev.Member, ev.ID)
	case "report":
		_, err = w.Report(ev.Person, ev.ID, ev.Var, ev.Value, 0, ev.Ref, ev.At)
	case "tell": // no value: taken back
		if ev.Value == "" {
			w.Untell(ev.ID, ev.Var)
		} else {
			_, err = w.Tell(ev.Person, ev.ID, ev.Var, ev.Value, ev.Ref, ev.Until, ev.At)
		}
	case "state":
		_, err = w.State(ev.Member, ev.ID, ev.Var, ev.Value, ev.Ref, ev.At)
	case "forget":
		_, err = w.Forget(ev.ID, ev.At)
	case "aim": // no value: the goal is taken back
		if ev.Value == "" {
			w.Unaim(ev.ID, ev.Var, ev.At)
		} else if z, perr := strconv.ParseFloat(ev.Value, 64); perr != nil {
			err = shape(fmt.Sprintf("a goal is a number, not %q", ev.Value))
		} else {
			_, err = w.Aim(ev.Person, ev.ID, ev.Var, z, ev.Ref, ev.At)
		}
	case "conclude":
		w.Conclude(ev.Member, ev.Fact, ev.On, ev.Rule, ev.At)
	}
	return true, err
}

// ShapeError is a neutral event that is not whole (an item without its item, a goal that is not a number): the event's
// fault, not the world's.
type ShapeError struct{ Msg string }

func (e *ShapeError) Error() string { return "semworld: " + e.Msg }

func shape(msg string) error { return &ShapeError{Msg: msg} }

// eventFields are Event's own JSON names: the rest of a line is a domain's (Ext).
var eventFields = map[string]bool{}

func init() {
	b, _ := json.Marshal(Event{Kind: "x", ID: "x", Var: "x", Value: "x", Person: "x", Ref: "x", Until: 1, Member: "x",
		Fact: "x", On: true, Rule: "x", Attrs: map[string]any{"x": 1}, Taken: 1, Item: &Item{}, Pref: &Context{},
		Delta: 1, Sched: &Sched{}, Watch: &Watch{}, Sel: &Selection{}, Do: &Deed{}})
	var m map[string]json.RawMessage
	_ = json.Unmarshal(b, &m)
	for k := range m {
		eventFields[k] = true
	}
}

// Decode reads one line of the log: Event's fields, and a domain's in Ext.
func Decode(line []byte) (Event, error) {
	var ev Event
	if err := json.Unmarshal(line, &ev); err != nil {
		return Event{}, err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(line, &all); err != nil {
		return Event{}, err
	}
	for k, v := range all {
		if !eventFields[k] {
			if ev.Ext == nil {
				ev.Ext = map[string]json.RawMessage{}
			}
			ev.Ext[k] = v
		}
	}
	return ev, nil
}

// Encode writes one line of the log: Event's fields and Ext's, keys sorted. An Ext key that is one of Event's own
// fields is refused: it would be read back as the other.
func Encode(ev Event) ([]byte, error) {
	b, err := json.Marshal(ev)
	if err != nil || len(ev.Ext) == 0 {
		return b, err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(b, &all); err != nil {
		return nil, err
	}
	for k, v := range ev.Ext {
		if eventFields[k] {
			return nil, fmt.Errorf("semworld: Ext has %q, a field of the event itself", k)
		}
		all[k] = v
	}
	keys := make([]string, 0, len(all))
	for k := range all {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(all[k])
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}
