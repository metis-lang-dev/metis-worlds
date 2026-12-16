package home

import (
	"bytes"
	"encoding/gob"
	"errors"
	"fmt"
	"io"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// A snapshot is the world's state after a fold: the blackboard's entries, the where document, the
// surprises and the time, the board's dynamic state, and the adapter's own (the commands awaiting
// read-back, the radars, the outside readings, the fans). What New and the members' Join build
// (the map, the handlers, the ports) is not in it: a restore is New, the same joins, then
// Restore. gob, not JSON: a Gaussian not yet known holds NaN.

type snapshot struct {
	Entries   map[string]*sw.Entry
	Where     *sw.Doc
	Surprises []sw.Surprise
	Now       float64
	Taste     *sw.Taste
	Sched     *sw.Schedule
	Watches   *sw.Watches
	Board     sw.BoardSnap
	Pend      map[string]pendSnap
	Radar     map[string]radarSnap
	Out       map[string][2]float64
	RunFrom   map[string]float64
	FeedUp    bool
	Last      float64
	Started   bool
	Fans      map[string][2]string
	Hash      string
}

type pendSnap struct {
	Value    string
	Deadline float64
	Held     string
	Was      *sw.Var `json:",omitempty"`
}

type radarSnap struct {
	On    bool
	Since float64
}

// Snapshot is the world's state, to Restore later into a world built the same way.
func (h *Home) Snapshot() ([]byte, error) {
	hash := h.hash(false) // the numbers are kept apart (below)
	h.W.Lock()
	defer h.W.Unlock()
	s := snapshot{Entries: h.W.Entries, Where: h.W.Where, Surprises: h.W.Surprises, Now: h.W.Now, Taste: h.W.Taste, Sched: h.W.Sched, Watches: h.W.Watches, Board: h.B.Snap(),
		Pend: map[string]pendSnap{}, Radar: map[string]radarSnap{}, Out: map[string][2]float64{},
		RunFrom: h.runFrom, FeedUp: h.feedUp, Last: h.last, Started: h.started, Fans: h.fans, Hash: hash}
	for k, p := range h.pend {
		s.Pend[k] = pendSnap{p.value, p.deadline, p.held, p.was}
	}
	for k, r := range h.radar {
		s.Radar[k] = radarSnap{r.on, r.since}
	}
	for k, o := range h.out {
		if o != nil {
			s.Out[k] = *o
		}
	}
	var b bytes.Buffer
	e := gob.NewEncoder(&b)
	if err := e.Encode(s); err != nil {
		return nil, err
	}
	// a second value, and no new field above: gob writes a type's field names, so one would change every snapshot. A
	// reader that does not know it stops after the first.
	if h.Receipts {
		if err := e.Encode(h.sent); err != nil {
			return nil, err
		}
	}
	// a refused reading waiting for a second that agrees (semworld ObserveGauss): the last further value, below
	waiting := h.W.Pending()
	more := h.place != nil                                                 // the building map, last (place.go): what precedes it is written too
	if h.focus != nil || len(h.happened) > 0 || len(waiting) > 0 || more { // likewise a further value, only when there is a
		f := Subject{} // subject (an empty one, with no member, when there is none and something follows)
		if h.focus != nil {
			f = *h.focus
		}
		if err := e.Encode(f); err != nil {
			return nil, err
		}
	}
	if len(h.happened) > 0 || len(waiting) > 0 || more { // what was seen happen and is not said yet: a settle says it
		if err := e.Encode(append([]Occurrence{}, h.happened...)); err != nil {
			return nil, err
		}
	}
	if len(waiting) > 0 || more { // only while there is one (or the map follows): a snapshot without is as it was
		if waiting == nil {
			waiting = map[string]float64{}
		}
		if err := e.Encode(waiting); err != nil {
			return nil, err
		}
	}
	if more {
		if err := e.Encode(h.place.snap()); err != nil {
			return nil, err
		}
	}
	return b.Bytes(), nil
}

// Restore puts a snapshot's state into h (New on the same map and parameters, the same members
// joined); the world's hash after it must be the snapshot's, or nothing is kept.
func (h *Home) Restore(b []byte) error {
	var s snapshot
	dec := gob.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(&s); err != nil {
		return err
	}
	sent := map[string]sentCmd{}
	if h.Receipts { // none in a snapshot from before: its commands have no number, and get no receipt
		if err := dec.Decode(&sent); err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		for k := range sent {
			if _, ok := s.Pend[k]; !ok {
				return fmt.Errorf("the snapshot has a number for %s, and no command that waits", k)
			}
		}
	}
	var focus *Subject
	if f := (Subject{}); dec.Decode(&f) == nil && f.Member != "" {
		focus = &f
	}
	var happened []Occurrence
	if err := dec.Decode(&happened); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	var waiting map[string]float64
	if err := dec.Decode(&waiting); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	var held *placeHeld // the building map, last (place.go)
	var ps placeSnap
	if err := dec.Decode(&ps); err == nil {
		p, err := ps.held()
		if err != nil {
			return err
		}
		held = p
	} else if !errors.Is(err, io.EOF) {
		return err
	}
	// gob drops empty maps: a writer must find them made
	for _, e := range s.Entries {
		if e.Vars == nil {
			e.Vars = map[string]*sw.Var{}
		}
		for _, v := range e.Vars {
			if v.Kind == sw.VCat && v.Cat == nil {
				v.Cat = sw.Belief{}
			}
		}
	}
	if s.Where == nil {
		s.Where = sw.NewDoc()
	}
	d := s.Where
	if d.Places == nil {
		d.Places = map[string]map[string]any{}
	}
	for k, p := range d.Places {
		if p == nil {
			d.Places[k] = map[string]any{}
		}
	}
	if d.Things == nil {
		d.Things = map[string]*sw.Thing{}
	}
	if d.Belief == nil {
		d.Belief = map[string]sw.Belief{}
	}
	if d.Exists == nil {
		d.Exists = map[string]float64{}
	}
	if d.Looked == nil {
		d.Looked = map[string][]string{}
	}
	if d.Binding == nil {
		d.Binding = map[string]string{}
	}
	if s.Taste == nil {
		s.Taste = sw.NewTaste()
	}
	t := s.Taste // gob drops empty maps
	if t.Items == nil {
		t.Items = map[string]*sw.Item{}
	}
	if t.Prefs == nil {
		t.Prefs = map[string]*sw.Pref{}
	}
	if t.Priors == nil {
		t.Priors = map[string]float64{}
	}
	q := schedOf(s.Sched)
	h.W.Lock()
	oldE, oldW, oldS, oldN, oldT, oldQ, oldX := h.W.Entries, h.W.Where, h.W.Surprises, h.W.Now, h.W.Taste, h.W.Sched, h.W.Watches
	h.W.Entries, h.W.Where, h.W.Surprises, h.W.Now, h.W.Taste, h.W.Sched, h.W.Watches = s.Entries, d, s.Surprises, s.Now, t, q, watchesOf(s.Watches)
	oldPending := h.W.Pending()
	h.W.SetPending(waiting)
	h.W.Unlock()
	oldB := h.B.Snap()
	h.B.SetSnap(s.Board)
	oldP, oldR, oldO, oldRF, oldF := h.pend, h.radar, h.out, h.runFrom, h.fans
	oldFU, oldL, oldSt := h.feedUp, h.last, h.started
	oldFocus, oldH, oldMap := h.focus, h.happened, h.place
	h.focus, h.happened, h.wire, h.frame, h.place = focus, happened, nil, nil, held
	h.gen++
	h.pend, h.radar, h.out = map[string]*pending{}, map[string]*radar{}, map[string]*[2]float64{}
	for k, p := range s.Pend {
		h.pend[k] = &pending{p.Value, p.Deadline, p.Held, p.Was}
	}
	for k, r := range s.Radar {
		h.radar[k] = &radar{r.On, r.Since}
	}
	for k, o := range s.Out {
		o := o
		h.out[k] = &o
	}
	h.runFrom, h.fans, h.feedUp, h.last, h.started = s.RunFrom, s.Fans, s.FeedUp, s.Last, s.Started
	if h.runFrom == nil {
		h.runFrom = map[string]float64{}
	}
	if h.fans == nil {
		h.fans = map[string][2]string{}
	}
	if got := h.hash(false); got != s.Hash {
		h.W.Lock()
		h.W.Entries, h.W.Where, h.W.Surprises, h.W.Now, h.W.Taste, h.W.Sched, h.W.Watches = oldE, oldW, oldS, oldN, oldT, oldQ, oldX
		h.W.SetPending(oldPending)
		h.W.Unlock()
		h.B.SetSnap(oldB)
		h.pend, h.radar, h.out, h.runFrom, h.fans = oldP, oldR, oldO, oldRF, oldF
		h.feedUp, h.last, h.started = oldFU, oldL, oldSt
		h.focus, h.happened, h.wire, h.frame, h.place = oldFocus, oldH, nil, nil, oldMap
		return fmt.Errorf("the restored world's hash is %s, the snapshot's %s", got, s.Hash)
	}
	h.sent, h.receipts = sent, nil
	return nil
}

// RestoreTaste takes only the taste and the schedule from a snapshot: the person's preferences, the
// character's priors and what is due when depend on no map and no member, so a world built otherwise
// (another map, other members) keeps them when the rest of the snapshot cannot be restored.
func (h *Home) RestoreTaste(b []byte) error {
	var s snapshot
	if err := gob.NewDecoder(bytes.NewReader(b)).Decode(&s); err != nil {
		return err
	}
	if s.Sched != nil {
		h.W.Lock()
		h.W.Sched = schedOf(s.Sched)
		h.W.Watches = watchesOf(s.Watches) // a watch on a variable the other map lacks has no reading, and waits
		h.W.Unlock()
	}
	if s.Taste == nil {
		return nil
	}
	t := s.Taste
	if t.Items == nil {
		t.Items = map[string]*sw.Item{}
	}
	if t.Prefs == nil {
		t.Prefs = map[string]*sw.Pref{}
	}
	if t.Priors == nil {
		t.Priors = map[string]float64{}
	}
	h.W.Lock()
	h.W.Taste = t
	h.W.Unlock()
	return nil
}

// watchesOf: a snapshot's watches, made whole (as schedOf).
func watchesOf(x *sw.Watches) *sw.Watches {
	if x == nil {
		return sw.NewWatches()
	}
	if x.Entries == nil {
		x.Entries = map[string]*sw.Watch{}
	}
	return x
}

// schedOf: a snapshot's schedule, made whole (gob drops an empty map; an older snapshot has none).
func schedOf(q *sw.Schedule) *sw.Schedule {
	if q == nil {
		return sw.NewSchedule()
	}
	if q.Entries == nil {
		q.Entries = map[string]*sw.Sched{}
	}
	return q
}
