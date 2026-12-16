package home

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/place"
	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// The world as a fold over events: Nina's event log keeps these, in order, and the world is
// rebuilt by applying them again. They are the world's whole input alphabet; nothing else may
// change it. Every one carries its world time At, the `now` each call takes, so the world never
// reads a clock.
//
//	ha_state   HA             Ingest
//	feed_down                 FeedDown
//	command    ID Var Value   Command (the host's prediction, written before the device call)
//	report     Person ID Var Value Ref   World.Report (a person's word)
//	aim        Person ID Var Value Ref   World.Aim (a person's goal for a quantity; Value "": taken back)
//	tell       Person ID Var Value Ref Until   World.Tell (a person's statement about an entry; Value "": taken back)
//	state      Member ID Var Value Ref   World.State (a service's yes | no about an entry's variable, MEMBER the
//	                                     service, REF its words: a held thing read again, stated.go)
//	forget     ID                       World.Forget (an entry of services' statements, the thing no longer held)
//	conclude   Member Fact On Rule       World.Conclude (a Metis member's fact)
//	link       Person ID Value Ref      Link (the device ID is VALUE's, as Person said; Value "": taken back, forgotten)
//	seen       ID Value Ref             Seen (a linked device ID at VALUE dBm, via REF; unlinked: refused)
//	machine    Value Ref Limit          SetMachine (the machine she runs on is at VALUE °C by sensor REF, against
//	                                     LIMIT °C, the provider's setting: her own, never a room's)
//	count      ID Ref Value             Count (a scanner counted VALUE of source REF in room ID: bluetooth, the devices
//	                                     in the room's band; network, the addresses answering; counts only: occupancy.go)
//	dnd        Value Ref                SetDND (do-not-disturb on | off, the person's switch or their phone's: quiet)
//	narration  Value Ref                SetNarration (what she may bring up by herself, the person's setting:
//	                                     info | important | urgent | off; urgent and off are quiet)
//	strain     ID Value Ref              Strain (the assistant's own service, ID, is VALUE: well | busy |
//	                                     tired | offline; an API error's kind, Ref its gist)
//	plugin     ID Var Value Ref          Plugin (plugin ID's module is running | starting | failed | stopped, the
//	                                     host's word; its link is well | unset | unsigned | unreachable | refused, its own
//	                                     self-check's; REF the words that said so: plugins.go)
//	settle                    Settle, then every member's beat: Wake and Lines, in sorted order
//	item       Item           Taste.Register (an item a domain offers, with its tags; again: more tags)
//	prefer     ID Pref Delta  Taste.Prefer (evidence: kept +1, skipped -1, in a context)
//	prior      Value Pref Delta  Taste.Prior (the character's lean for a tag, Value, in a context)
//	curious    Delta          Taste.Curious (how often the home tries something new on purpose)
//	schedule   Sched          Schedule.Set (a member's entry: one-shot, or periodic by a cron spec or a period)
//	unschedule Member ID      Schedule.Cancel (the member's entry for its slot ID)
//	watch      Watch          Watches.Set (a member's watch on one variable: a change, a threshold, an occurrence)
//	unwatch    Member ID      Watches.Cancel (the member's watch for its slot ID)
//	discovered Home           Discover (a provider's home as it found it: floors, rooms, devices, settings; found.go)
//	focus      Member Sel Var Value   Focus (the member's subject, VAR what a set is of and VALUE to what; no Sel:
//	                                  none), then the member's level lines (subject.go)
//	act        Member Do Rule         Act (a deed on the member's subject: its orders and what it left come back)
//
// Reading the board changes it (Lines retracts the previous level atoms, Wake records what a
// member has seen), so a beat's reads are part of applying the settle and come back in Out: a
// host must take its members' lines from there and never call Board.Lines or Board.Wake itself.
type Event struct {
	// Seq is the event's number in the host's log, which the host sets after it is appended, and again on a replay:
	// never part of what is kept (receipts.go).
	Seq    int64    `json:"-"`
	At     float64  `json:"at"`
	Kind   string   `json:"kind"`
	HA     *HAState `json:"ha,omitempty"`
	ID     string   `json:"id,omitempty"`
	Var    string   `json:"var,omitempty"`
	Value  string   `json:"value,omitempty"`
	Person string   `json:"person,omitempty"`
	Ref    string   `json:"ref,omitempty"`
	Until  float64  `json:"until,omitempty"` // tell: the statement's end (0: none)
	Limit  float64  `json:"limit,omitempty"` // machine: the provider's limit (°C)
	Member string   `json:"member,omitempty"`
	Fact   string   `json:"fact,omitempty"`
	On     bool     `json:"on,omitempty"`
	Rule   string   `json:"rule,omitempty"`
	// taste
	Item  *sw.Item    `json:"item,omitempty"`
	Pref  *sw.Context `json:"pref,omitempty"`
	Delta float64     `json:"delta,omitempty"`
	// the schedule
	Sched *sw.Sched `json:"sched,omitempty"`
	// the watches
	Watch *sw.Watch `json:"watch,omitempty"`
	// the discovered home, the subject and a deed on it
	Home *Discovered `json:"home,omitempty"`
	Sel  *Selection  `json:"sel,omitempty"`
	Do   *Deed       `json:"do,omitempty"`
	// the building map (place.go)
	Map   *place.File `json:"map,omitempty"`
	Trust float64     `json:"trust,omitempty"`
	Way   *WayAsk     `json:"way,omitempty"`
}

// Out is what applying an event produced: outputs, recomputed by a replay, never read back.
type Out struct {
	Receipts  []Receipt           // what became of numbered commands (receipts.go; none when they are off)
	Surprises []sw.Surprise       // the surprises this event raised
	Wake      map[string]bool     // settle: the members that beat
	Lines     map[string][]string // settle: each member's do-lines (one level atom per known key)
	Projected []sw.Line           // settle: the world's lines for the LLMs
	Due       []sw.Sched          // settle: the schedule's entries that fell due, each to its owner once
	Changed   []sw.Changed        // settle: the watches that fired, each to its owner once
	Occurred  []Occurrence        // settle: what the world saw happen to a part of the discovered home
	Found     *Found              // discovered: the home's names now, and what changed
	Subject   *Framed             // focus: the subject as resolved
	Orders    []Order             // act: what each device's provider is asked
	Left      []Left              // act: the subject's devices the deed did not act on, and why
	Way       *WayOut             // way, map_*: the way held, as now believed (place.go)
}

// Apply folds one event into the world. An event the world cannot take (a variable it names is not there: the world's
// own "semworld: ..." panic) is its error, never a panic: her start counts it as failed and goes on.
func (h *Home) Apply(ev Event) (out Out, err error) {
	defer func() {
		if r := recover(); r != nil {
			msg, ok := r.(string)
			if !ok || !strings.HasPrefix(msg, "semworld: ") {
				panic(r)
			}
			out, err = Out{}, fmt.Errorf("home: %s cannot be taken: %s", ev.Kind, msg)
		}
	}()
	if ev.At > h.lastAt {
		h.lastAt = ev.At
	}
	n := len(h.W.Surprises)
	switch ev.Kind {
	case "map_seen", "map_edit", "map_told", "way":
		if err := h.applyPlace(ev, &out); err != nil {
			return Out{}, err
		}
	case "ha_state":
		if ev.HA == nil {
			return out, fmt.Errorf("home: ha_state without a state")
		}
		h.Ingest(*ev.HA, ev.At)
	case "item":
		if ev.Item == nil {
			return out, fmt.Errorf("home: item without an item")
		}
		h.W.Lock()
		h.W.Taste.Register(*ev.Item)
		h.W.Unlock()
	case "curious":
		h.W.Lock()
		h.W.Taste.Curious = ev.Delta
		h.W.Unlock()
	case "prefer", "prior":
		c := sw.Context{}
		if ev.Pref != nil {
			c = *ev.Pref
		}
		h.W.Lock()
		if ev.Kind == "prefer" {
			h.W.Taste.Prefer(ev.ID, c, ev.Delta, ev.At)
		} else {
			h.W.Taste.Prior(ev.Value, c, ev.Delta)
		}
		h.W.Unlock()
	case "schedule":
		if ev.Sched == nil {
			return out, fmt.Errorf("home: schedule without an entry")
		}
		h.W.Lock()
		err := h.W.Sched.Set(*ev.Sched, ev.At)
		h.W.Unlock()
		if err != nil {
			return out, err
		}
	case "unschedule":
		h.W.Lock()
		h.W.Sched.Cancel(ev.Member, ev.ID)
		h.W.Unlock()
	case "watch":
		if ev.Watch == nil {
			return out, fmt.Errorf("home: watch without a watch")
		}
		h.W.Lock()
		err := h.W.Watches.Set(*ev.Watch)
		h.W.Unlock()
		if err != nil {
			return out, err
		}
	case "unwatch":
		h.W.Lock()
		h.W.Watches.Cancel(ev.Member, ev.ID)
		h.W.Unlock()
	case "feed_down":
		h.FeedDown(ev.At)
	case "command":
		if err := h.command(ev.ID, ev.Var, ev.Value, ev.Seq, ev.At); err != nil {
			return out, err
		}
	case "refused": // its provider did not take the command waiting on ID's VAR
		h.refused(ev.ID, ev.Var, ev.At)
	case "report":
		h.W.Lock()
		_, err := h.W.Report(ev.Person, ev.ID, ev.Var, ev.Value, 0, ev.Ref, ev.At)
		h.W.Unlock()
		if err != nil {
			return out, err
		}
	case "tell": // a person's statement about an entry (who somebody is, their part here); no value: taken back
		h.W.Lock()
		var err error
		if ev.Value == "" {
			h.W.Untell(ev.ID, ev.Var)
		} else {
			_, err = h.W.Tell(ev.Person, ev.ID, ev.Var, ev.Value, ev.Ref, ev.Until, ev.At)
		}
		h.W.Unlock()
		if err != nil {
			return out, err
		}
	case "state": // a service's yes | no about a thing it holds (stated.go)
		h.W.Lock()
		_, err := h.W.State(ev.Member, ev.ID, ev.Var, ev.Value, ev.Ref, ev.At)
		h.W.Unlock()
		if err != nil {
			return out, err
		}
	case "forget": // an entry of services' statements, no longer held
		h.W.Lock()
		_, err := h.W.Forget(ev.ID, ev.At)
		h.W.Unlock()
		if err != nil {
			return out, err
		}
	case "aim": // a person's goal for a quantity ("21 in the bedroom"); no value: the goal is taken back
		h.W.Lock()
		var err error
		if ev.Value == "" {
			h.W.Unaim(ev.ID, ev.Var, ev.At)
		} else if z, perr := strconv.ParseFloat(ev.Value, 64); perr != nil {
			err = fmt.Errorf("home: a goal is a number, not %q", ev.Value)
		} else {
			_, err = h.W.Aim(ev.Person, ev.ID, ev.Var, z, ev.Ref, ev.At)
		}
		h.W.Unlock()
		if err != nil {
			return out, err
		}
	case "link":
		if err := h.Link(ev.Person, ev.ID, ev.Value, ev.Ref, ev.At); err != nil {
			return out, err
		}
	case "seen":
		x, err := rssiOf(ev.Value)
		if err != nil {
			return out, err
		}
		if err := h.Seen(ev.ID, x, ev.Ref, ev.At); err != nil {
			return out, err
		}
	case "machine":
		c, err := strconv.ParseFloat(ev.Value, 64)
		if err != nil {
			return out, fmt.Errorf("home: machine %q: not a temperature", ev.Value)
		}
		if err := h.SetMachine(c, ev.Limit, ev.Ref, ev.At); err != nil {
			return out, err
		}
	case "near":
		rssi, err := strconv.Atoi(ev.Value)
		if err != nil || ev.Ref == "" {
			return out, fmt.Errorf("home: near %q by %q: an RSSI and the phone's name", ev.Value, ev.Ref)
		}
		h.SetNear(rssi, ev.Ref, ev.At)
	case "count":
		n, err := strconv.Atoi(ev.Value)
		if err != nil {
			return out, fmt.Errorf("home: count %q: not a number", ev.Value)
		}
		if err := h.Count(ev.ID, ev.Ref, n, ev.At); err != nil {
			return out, err
		}
	case "dnd":
		if ev.Value != "on" && ev.Value != "off" {
			return out, fmt.Errorf("home: dnd %q: on or off", ev.Value)
		}
		h.SetDND(ev.Value == "on", ev.Ref, ev.At)
	case "narration":
		if err := h.SetNarration(ev.Value, ev.Ref, ev.At); err != nil {
			return out, err
		}
	case "strain":
		if err := h.Strain(ev.ID, ev.Value, ev.Ref, ev.At); err != nil {
			return out, err
		}
	case "plugin":
		if err := h.Plugin(ev.ID, ev.Var, ev.Value, ev.Ref, ev.At); err != nil {
			return out, err
		}
	case "set": // a Metis member's conclusion about the home (its mode, its mood): outright, never on a sensed variable
		if !Settable[ev.ID+"."+ev.Var] {
			return out, fmt.Errorf("home: %s.%s is not a variable a set writes", ev.ID, ev.Var)
		}
		h.W.Lock()
		v := h.W.Var(ev.ID, ev.Var)
		known := false
		for _, x := range v.Values {
			known = known || x == ev.Value
		}
		if !known {
			h.W.Unlock()
			return out, fmt.Errorf("home: %s.%s has no value %q", ev.ID, ev.Var, ev.Value)
		}
		h.W.SetCat(ev.ID, ev.Var, sw.Belief{ev.Value: 1}, sw.Source{Kind: "metis", Who: ev.Member, Ref: ev.Rule}, ev.At)
		h.W.Unlock()
	case "discovered":
		if ev.Home == nil {
			return out, fmt.Errorf("home: discovered without a home")
		}
		f, err := h.Discover(*ev.Home, ev.At)
		if err != nil {
			return out, err
		}
		out.Found = &f
	case "focus":
		if ev.Member == "" {
			return out, fmt.Errorf("home: focus without its member")
		}
		s := Subject{Member: ev.Member, What: ev.Var, Value: ev.Value}
		if ev.Sel != nil {
			s.Sel = *ev.Sel
		}
		f := h.Focus(s)
		out.Subject = &f
		h.W.Lock()
		h.B.Settle()
		if in(h.B.Members(), ev.Member) {
			out.Lines = map[string][]string{ev.Member: h.B.Lines(ev.Member)}
		}
		h.W.Unlock()
	case "act":
		if ev.Do == nil {
			return out, fmt.Errorf("home: act without a deed")
		}
		var err error
		if out.Orders, out.Left, err = h.Act(ev.Member, *ev.Do, ev.Rule, ev.Seq, ev.At); err != nil {
			return out, err
		}
	case "conclude":
		h.W.Lock()
		h.W.Conclude(ev.Member, ev.Fact, ev.On, ev.Rule, ev.At)
		h.W.Unlock()
	case "settle":
		h.Settle(ev.At)
		h.W.Lock()
		out.Due = h.due
		h.due = nil
		out.Changed, out.Occurred = h.occurred(h.changed)
		h.changed = nil
		out.Wake, out.Lines = map[string]bool{}, map[string][]string{}
		for _, m := range h.B.Members() {
			out.Lines[m] = h.B.Lines(m)
			out.Wake[m] = h.B.Wake(m, ev.At)
		}
		h.W.Unlock()
		out.Projected = h.Lines(ev.At)
	default:
		return out, fmt.Errorf("home: unknown event kind %q", ev.Kind)
	}
	out.Surprises = append(out.Surprises, h.W.Surprises[n:]...)
	out.Receipts, h.receipts = h.receipts, nil
	return out, nil
}

// Hash is a checkpoint: a digest of everything a replay must reproduce, the world, the board
// and the adapter's own state (the commands awaiting read-back, the radars, the outside readings).
// It is a sorted text walk over values (fmt prints maps sorted and a float in its shortest exact
// form, NaN included), never over pointers.
func (h *Home) Hash() string { return h.hash(true) }

// hash: with the commands' numbers, or without them, as it is when receipts are off.
func (h *Home) hash(numbers bool) string {
	h.W.Lock()
	defer h.W.Unlock()
	d := sha256.New()
	p := func(format string, a ...any) { fmt.Fprintf(d, format, a...) }
	w := h.W
	for _, id := range sortedEntries(w) {
		e := w.Entries[id]
		p("E %s %v %s %s %v\n", e.ID, e.Kind, e.Name, e.In, e.Attrs)
		for _, n := range allKeys(e.Vars) {
			p("V %s.%s %v\n", id, n, *e.Vars[n])
		}
	}
	if doc := w.Where; doc != nil {
		p("D %v %v %v %v %v %v\n", doc.Places, doc.Belief, doc.Exists, doc.Looked, doc.Gone, doc.Binding)
		for _, k := range allKeys(doc.Things) {
			p("T %s %v\n", k, *doc.Things[k])
		}
	}
	p("S %v\nN %v\n", w.Surprises, w.Now)
	p("%s", w.Taste.HashText())
	p("%s", w.Sched.HashText())
	p("%s", w.Watches.HashText())
	b := h.B.State()
	p("B %v %v %v %v %v %v\n", b.Levels, b.C, b.Last, b.PV, b.Seen, b.Beat)
	for _, k := range allKeys(h.pend) {
		x := h.pend[k]
		p("P %s %s %v %s\n", k, x.value, x.deadline, x.held)
		if x.was != nil { // what a refusal gives back
			p("W %s %v %v %v %v %v %v %v %v %v\n", k, x.was.Values, x.was.Cat, x.was.Odds, x.was.G, x.was.Fact, x.was.Src, x.was.At, x.was.C, x.was.Unsure)
		}
	}
	if numbers {
		p("%s", h.sentText())
	}
	for _, k := range allKeys(h.radar) {
		p("R %s %v\n", k, *h.radar[k])
	}
	for _, k := range allKeys(h.out) {
		if o := h.out[k]; o != nil {
			p("O %s %v\n", k, *o)
		}
	}
	p("F %v %v %v %v %v\n", h.runFrom, h.feedUp, h.last, h.started, h.fans)
	if h.focus != nil { // nothing while there is no subject: a world with none hashes as it did
		p("U %v\n", *h.focus)
	}
	if len(h.happened) > 0 { // likewise: what was seen happen and is not said yet (a settle says it)
		p("H %v\n", h.happened)
	}
	p("%s", h.place.hashText()) // likewise: the building map, only when there is one (place.go)
	waiting := w.Pending()      // likewise: a refused reading waiting for a second that agrees (semworld ObserveGauss)
	for _, k := range allKeys(waiting) {
		p("G %s %v\n", k, waiting[k])
	}
	return hex.EncodeToString(d.Sum(nil)[:12])
}

// allKeys: every key, sorted (keys skips the map file's "_" notes; a checkpoint skips nothing).
func allKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
