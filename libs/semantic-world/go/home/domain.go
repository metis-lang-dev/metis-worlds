package home

import (
	"encoding/json"
	"errors"
	"fmt"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// The home as one domain of the semantic world (nina-split step 2): a host that knows only semworld's neutral events
// gives them to Take. Home Assistant's states are the home's readings. The home's own fields (a discovered home, a
// subject, a deed, the building map) travel in the event's Ext under their JSON names, as they are in the log.

var _ sw.Domain = (*Home)(nil)

// Lifted reads an ha_state, as the log kept it before the reading, as the reading it is: the entity is the source,
// its state the value, its attributes and Home Assistant's time the reading's. Any other event is returned as it is.
func Lifted(ev Event) Event {
	if ev.Kind != "ha_state" || ev.HA == nil {
		return ev
	}
	st := ev.HA
	ev.Kind, ev.ID, ev.Value, ev.Attrs, ev.Taken, ev.HA = "reading", st.EntityID, st.State, st.Attributes, st.Updated, nil
	return ev
}

// neutral is the event's semworld part, without the home's own fields (for sw.ApplyNeutral).
func (ev Event) neutral() sw.Event {
	return sw.Event{Seq: ev.Seq, At: ev.At, Kind: ev.Kind, ID: ev.ID, Var: ev.Var, Value: ev.Value, Person: ev.Person,
		Ref: ev.Ref, Until: ev.Until, Member: ev.Member, Fact: ev.Fact, On: ev.On, Rule: ev.Rule, Attrs: ev.Attrs,
		Taken: ev.Taken, Item: ev.Item, Pref: ev.Pref, Delta: ev.Delta, Sched: ev.Sched, Watch: ev.Watch, Sel: ev.Sel,
		Do: ev.Do}
}

// Neutral is the event as semworld's: the home's own fields in Ext, as the log line has them.
func (ev Event) Neutral() (sw.Event, error) {
	b, err := json.Marshal(ev)
	if err != nil {
		return sw.Event{}, err
	}
	n, err := sw.Decode(b)
	n.Seq = ev.Seq
	return n, err
}

// Lift is semworld's event as the home's: its Ext read into the home's own fields.
func Lift(n sw.Event) (Event, error) {
	b, err := sw.Encode(n)
	if err != nil {
		return Event{}, err
	}
	var ev Event
	if err := json.Unmarshal(b, &ev); err != nil {
		return Event{}, fmt.Errorf("home: %s: %w", n.Kind, err)
	}
	ev.Seq = n.Seq
	return ev, nil
}

// Neutral is what applying the event produced, as semworld's: the home's own outputs (receipts, what it found, the
// way) are the Out itself, in Ext; the subject, the orders, what was left and what occurred are semworld's too.
func (o Out) Neutral() sw.Out {
	return sw.Out{Surprises: o.Surprises, Wake: o.Wake, Lines: o.Lines, Projected: o.Projected, Due: o.Due,
		Changed: o.Changed, Occurred: o.Occurred, Subject: o.Subject, Orders: o.Orders, Left: o.Left, Ext: &o}
}

// Take is Apply on semworld's event: the home as a sw.Domain.
func (h *Home) Take(n sw.Event) (sw.Out, error) {
	ev, err := Lift(n)
	if err != nil {
		return sw.Out{}, err
	}
	out, err := h.Apply(ev)
	return out.Neutral(), err
}

// homeErr is a neutral event's error as the home said it before semworld folded those (the same words).
func homeErr(err error) error {
	var shape *sw.ShapeError
	if errors.As(err, &shape) {
		return fmt.Errorf("home: %s", shape.Msg)
	}
	return err
}
