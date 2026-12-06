package semworld

import (
	"fmt"
	"sort"
	"strings"
)

// ── the watches: what changed, on the world's own beliefs ──
//
// The schedule's twin. The schedule hands its owner a moment in time; a watch hands its owner a moment of
// change: a variable of the world went from one reading to another. A watch is set by a member (its owner)
// for one of its handles (its slot), on one variable (an entry's, by its key). The world looks at its watches
// at its settle, after the evidence of the beat is in, and hands each firing to its owner once (the settle
// event's Out), as it hands a due time: a change is a moment, not a level.
//
// What a watch reads is the belief, never a raw value:
//
//   - a categorical variable reads as its most likely value, once that is more likely than not by the margin;
//   - a binary one (odds, a fact) reads "yes" or "no", with the margin around one half as its hysteresis;
//   - a quantity reads "in" or "out" of the watch's threshold (above or below a level), with the margin, in the
//     quantity's own unit, as its hysteresis;
//   - a variable that no evidence can reach now (unsure), or whose belief is undecided, has no reading.
//
// No reading is not a change: the watch keeps the last reading it had, so a sensor that comes back with what it
// said before fires nothing, and one that comes back changed fires. A watch fires on a change it saw happen: what
// already held when the watch was set is its starting point and fires nothing.
//
// Held for a time (For): the change starts a count; the watch fires when the reading has stayed for that long,
// and the count is dropped when the reading changes or is lost (an unsure hold is no hold).
//
// With no From, no To and no threshold a watch counts occurrences: it fires whenever the variable was written
// anew since the last settle, whatever its value (a button pressed twice, a message after a message).
//
// The world never reads a clock: every call takes its `now`.

// Watch is one watch.
type Watch struct {
	Owner   string  `json:"owner"`             // the member that set it: its firing goes to that member
	Slot    string  `json:"slot"`              // the owner's handle for it
	Subject string  `json:"subject,omitempty"` // what it is for, in the person's words
	Key     string  `json:"key"`               // the variable: entry.variable
	From    string  `json:"from,omitempty"`    // fire only on a change from this reading
	To      string  `json:"to,omitempty"`      // fire only on a change to this reading
	Thresh  string  `json:"thresh,omitempty"`  // a quantity's threshold: above | below (its readings: in, out)
	Level   float64 `json:"level,omitempty"`   // the threshold's level, in the quantity's unit
	Margin  float64 `json:"margin,omitempty"`  // hysteresis: a probability's (default 0.1), or the quantity's unit (default 0)
	For     float64 `json:"for,omitempty"`     // fire once the new reading has held this long (s)
	Once    bool    `json:"once,omitempty"`    // the watch goes when it fires

	Is      string  `json:"is,omitempty"`      // the last reading it had ("" before its first)
	Seen    uint64  `json:"seen,omitempty"`    // the variable's change counter at the last settle
	Began   bool    `json:"began,omitempty"`   // it has had its starting point
	Was     string  `json:"was,omitempty"`     // a held change under way: the reading it came from
	Holding bool    `json:"holding,omitempty"` // … and that one is under way
	Since   float64 `json:"since,omitempty"`   // … since when (s)
	Fired   int     `json:"fired,omitempty"`   // times it has fired
}

// Changed is one firing: the watch as it was when it fired, and the change.
type Changed struct {
	Watch Watch   `json:"watch"`
	Was   string  `json:"was,omitempty"` // the reading before ("" for an occurrence)
	Is    string  `json:"is,omitempty"`  // the reading now
	At    float64 `json:"at"`
}

// Watches are the world's watches, by owner/slot.
type Watches struct {
	Entries map[string]*Watch
}

// NewWatches is an empty set.
func NewWatches() *Watches { return &Watches{Entries: map[string]*Watch{}} }

// Set enters W (replacing the owner's watch for the slot). Its starting point is taken at the next settle.
func (s *Watches) Set(w Watch) error {
	if w.Owner == "" || w.Slot == "" {
		return fmt.Errorf("watch: a watch needs its owner and its slot")
	}
	if w.Key == "" || !strings.Contains(w.Key, ".") {
		return fmt.Errorf("watch: %s/%s: no variable (entry.variable)", w.Owner, w.Slot)
	}
	switch w.Thresh {
	case "", "above", "below":
	default:
		return fmt.Errorf("watch: %s/%s: a threshold is above or below, not %q", w.Owner, w.Slot, w.Thresh)
	}
	if w.Margin < 0 || w.For < 0 {
		return fmt.Errorf("watch: %s/%s: a negative margin or hold", w.Owner, w.Slot)
	}
	if w.Thresh != "" {
		if w.To == "" {
			w.To = "in"
		}
		for _, x := range []string{w.From, w.To} {
			if x != "" && x != "in" && x != "out" {
				return fmt.Errorf("watch: %s/%s: a threshold's readings are in and out, not %q", w.Owner, w.Slot, x)
			}
		}
	}
	w.Is, w.Seen, w.Began, w.Was, w.Holding, w.Since, w.Fired = "", 0, false, "", false, 0, 0
	s.Entries[schedKey(w.Owner, w.Slot)] = &w
	return nil
}

// Cancel takes the owner's watch for the slot off (false: there was none).
func (s *Watches) Cancel(owner, slot string) bool {
	k := schedKey(owner, slot)
	_, ok := s.Entries[k]
	delete(s.Entries, k)
	return ok
}

// Get is the owner's watch for the slot.
func (s *Watches) Get(owner, slot string) (Watch, bool) {
	e, ok := s.Entries[schedKey(owner, slot)]
	if !ok {
		return Watch{}, false
	}
	return *e, true
}

// Of are the owner's watches, by slot.
func (s *Watches) Of(owner string) []Watch {
	var out []Watch
	for _, k := range sortedKeys(s.Entries) {
		if e := s.Entries[k]; e.Owner == owner {
			out = append(out, *e)
		}
	}
	return out
}

// occurrence: the watch counts writes, not readings.
func (w *Watch) occurrence() bool { return w.From == "" && w.To == "" && w.Thresh == "" }

// reading is what the watch reads of V now, given its last reading ("": none).
func (w *Watch) reading(v *Var) string {
	if v == nil || v.Unsure {
		return ""
	}
	m := w.Margin
	switch v.Kind {
	case VCat:
		if w.Thresh != "" {
			return ""
		}
		if m == 0 {
			m = 0.1
		}
		top, p := v.Top()
		if p >= 0.5+m || (top == w.Is && p >= 0.5-m) {
			return top
		}
		return ""
	case VOdds, VFact:
		if w.Thresh != "" {
			return ""
		}
		if m == 0 {
			m = 0.1
		}
		p := v.P("")
		switch {
		case p >= 0.5+m:
			return "yes"
		case p <= 0.5-m:
			return "no"
		}
		return w.Is // inside the margin: as it was
	case VGauss:
		if w.Thresh == "" || !v.G.Known {
			return ""
		}
		x, lvl := v.G.Mean, w.Level
		if w.Thresh == "below" {
			x, lvl = -x, -lvl
		}
		switch {
		case x > lvl+m:
			return "in"
		case x < lvl-m:
			return "out"
		}
		return w.Is
	}
	return ""
}

// Settle looks at every watch at NOW, given the world's variables, and returns what fired, in order of owner and
// slot. A watch set since the last settle takes its starting point and fires nothing.
func (s *Watches) Settle(vars func(key string) *Var, now float64) []Changed {
	var out []Changed
	for _, k := range sortedKeys(s.Entries) {
		w := s.Entries[k]
		v := vars(w.Key)
		var c uint64
		if v != nil {
			c = v.C
		}
		if !w.Began {
			w.Began, w.Is, w.Seen = true, w.reading(v), c
			continue
		}
		wrote := c != w.Seen
		w.Seen = c
		fire := func(was, is string) {
			w.Fired++
			out = append(out, Changed{Watch: *w, Was: was, Is: is, At: now})
		}
		if w.occurrence() {
			if wrote && v != nil && !v.Unsure {
				fire("", "")
			}
		} else {
			r := w.reading(v)
			if r == "" { // no reading: an unsure hold is no hold; the last reading stays
				w.Holding = false
			} else if r != w.Is {
				was := w.Is
				w.Is, w.Holding = r, false
				if was != "" && (w.From == "" || w.From == was) && (w.To == "" || w.To == r) {
					if w.For > 0 {
						w.Was, w.Holding, w.Since = was, true, now
					} else {
						fire(was, r)
					}
				}
			} else if w.Holding && now-w.Since >= w.For {
				w.Holding = false
				fire(w.Was, r)
			}
		}
		if w.Once && w.Fired > 0 {
			delete(s.Entries, k)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Watch.Owner+"/"+out[i].Watch.Slot < out[j].Watch.Owner+"/"+out[j].Watch.Slot
	})
	return out
}

// HashText is the watches as sorted text (a checkpoint's).
func (s *Watches) HashText() string {
	var b strings.Builder
	for _, k := range sortedKeys(s.Entries) {
		fmt.Fprintf(&b, "X %s %v\n", k, *s.Entries[k])
	}
	return b.String()
}

// Reading is what the watch reads of V now (its Is the reading it had before, for the margin): the same reading a
// test of the world takes at a moment, so a routine's condition and its moment never disagree about a belief.
func (w Watch) Reading(v *Var) string { return w.reading(v) }

// VarOf is the world's variable for a key (entry.variable), nil when it has none: under the world's lock.
func (w *World) VarOf(key string) *Var {
	id, name, ok := strings.Cut(key, ".")
	if !ok {
		return nil
	}
	if e := w.Entries[id]; e != nil {
		return e.Vars[name]
	}
	return nil
}
