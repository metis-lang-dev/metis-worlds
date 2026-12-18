package home

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// ── the subject: how rules that name no device decide about any device ──
//
// Her rules are compiled once, for every home: no machine she runs on has a compiler, and a home is known only when
// it is discovered (found.go). So a rule cannot name a device, a room or a floor: there is no such type in her rules
// at all. What her rules have is closed vocabularies that are the same in every home (a device's kind, what it can
// do, what can be done to it) and one subject at a time:
//
//	the subject   a selection of the discovered home, in Home Assistant's own target shape: one device or setting,
//	              a room, a floor, the home, narrowed to a kind, with exceptions. Whoever brings a matter to the
//	              rules says what it is about: the host, for a person's words ("the lamp upstairs"); the world
//	              itself, for what it saw happen (an occurrence: a room left vacant).
//	the frame     what the world believes about the subject, as ordinary belief ports (spec 16) whose keys are
//	              closed vocabulary only: how many it holds, of which kinds, how many of them can take an act, how
//	              many are already as the act would leave them, how many answer, whether a value fits them, whether
//	              anyone is there. A package quantises them with its own levels (none | some | all) and reads them
//	              as it reads any level: $can(all, turn_on).
//	the deed      what a rule decided, carried out by the world on the subject: which of its devices take the act
//	              (those that can, that answer, that are not so already), each one's prediction, and the orders
//	              the host hands to each device's provider.
//	the mark      what a package remembers about a thing ("I turned this one off") is a fact of the thing, kept in
//	              the world by the package's name. A mark is one of the acts: her own deed on the thing. The frame
//	              says how many of the subject carry it, and a deed can be narrowed to them.
//
// So a rule reads "the subject's lights: some are on; nobody is there" and never "l3 is on, r2 is vacant", and the
// same ground rules serve a home of three devices and one of three hundred.
//
//	event focus     {member, sel, var (what), value}    the member's subject (no sel: none); its frame's lines come back
//	event act       {member, do, rule}                  a deed on the member's subject; its orders come back
//	settle's Out.Occurred                               what the world saw happen, each with its subject
//
// One subject at a time: a focus is the home's attention, and the host brings one matter to the rules per beat.

// Acts are what can be done to a device (Home Assistant's services, by what they do, not by entity domain).
var Acts = []string{"turn_on", "turn_off", "open", "shut", "stop", "play", "pause", "set", "sound", "silence", "arm", "disarm"}

// ownActs: a kind whose power is no one's to turn on or off with the rest: a siren is only sounded and silenced, an
// alarm only armed and disarmed, and no other act reaches it (a room's "everything off" never disarms the alarm, nor
// its "everything on" sounds the siren). Who may sound, silence, arm or disarm is Nina's rules' (her devices card).
var ownActs = map[string][]string{"siren": {"sound", "silence"}, "alarm": {"arm", "disarm"}}

// act: the capability an act needs, and the variable and value it leaves ("" none).
var actOf = map[string][3]string{
	"turn_on": {"power", "power", "on"}, "turn_off": {"power", "power", "off"},
	"open": {"motion", "motion", "open"}, "shut": {"motion", "motion", "shut"},
	"stop": {"halt", "", ""}, "play": {"playback", "playback", "playing"}, "pause": {"playback", "playback", "paused"},
	"set":   {"", "", ""}, // a level, a mode or a setting: the subject's what and value
	"sound": {"power", "power", "on"}, "silence": {"power", "power", "off"},
	"arm": {"power", "power", "on"}, "disarm": {"power", "power", "off"},
}

// Scopes are what a subject is.
var Scopes = []string{"none", "device", "setting", "room", "floor", "home"}

// States are the readings the frame gives by kind: how many of the subject's devices of a kind are so.
var States = [][2]string{{"power", "on"}, {"motion", "open"}, {"playback", "playing"}, {"playback", "paused"}}

// Occurrences are what the world sees happen to a subject (climate.go): to a room, then to a device.
var Occurrences = []string{"vacated", "entered", "got_cold", "got_warm", "got_humid",
	"lost", "back", "turned_on", "turned_off", "opened", "shut", "played", "paused", "stopped"}

// worldOwner owns the watches the world sets for itself (a room's presence and climate, a device's reach).
const worldOwner = "world"

// Selection is which of the discovered home: the first of device, room, floor, home that is given. A name is a
// handle, or the words a thing is called by, when they are one thing's.
type Selection struct {
	Device string   `json:"device,omitempty"` // a device or a setting
	Room   string   `json:"room,omitempty"`
	Floor  string   `json:"floor,omitempty"`
	Home   bool     `json:"home,omitempty"`
	Kind   string   `json:"kind,omitempty"`   // only its devices of this kind
	Except []string `json:"except,omitempty"` // rooms and devices left out
}

func (s Selection) empty() bool { return s.Device == "" && s.Room == "" && s.Floor == "" && !s.Home }

// Subject is a member's subject: the selection, and for an act that sets something, what and to which value.
type Subject struct {
	Member string    `json:"member"`
	Sel    Selection `json:"sel"`
	What   string    `json:"what,omitempty"`  // the level's, the mode's name
	Value  string    `json:"value,omitempty"` // the value asked for
}

// Framed is a subject as the world resolved it.
type Framed struct {
	Scope   string   `json:"scope"`
	Name    string   `json:"name,omitempty"`    // the handle of what was named ("" the home, or nothing found)
	Members []string `json:"members,omitempty"` // its devices (or its setting), by handle
	ids     []string
}

// Deed is what a rule decided about its member's subject.
type Deed struct {
	Act    string `json:"act,omitempty"`    // "": only the mark
	Kind   string `json:"kind,omitempty"`   // only the subject's devices of this kind
	Only   string `json:"only,omitempty"`   // only those the member marked with this act
	What   string `json:"what,omitempty"`   // the subject's, when not given
	Value  string `json:"value,omitempty"`  // the subject's, when not given
	Mark   string `json:"mark,omitempty"`   // mark what the deed gave an order with this act (its own, as a rule)
	Unmark string `json:"unmark,omitempty"` // take this act's mark off what is now as the deed leaves it
}

// Order is one device's part of a deed: what its provider is asked.
type Order struct {
	ID     string `json:"id"`
	Handle string `json:"handle"`
	Entity string `json:"entity"`
	Source string `json:"source"`
	Kind   string `json:"kind"`
	Act    string `json:"act"`
	What   string `json:"what,omitempty"`  // set: the level's, the mode's name ("value": a setting's)
	Value  string `json:"value,omitempty"` // set: the value
	Var    string `json:"var,omitempty"`   // the variable its command waits on ("" none): a refusal names it
}

// Left is a device of the subject a deed did not act on, and why: cannot | unreachable | already | unfit.
type Left struct {
	Handle string `json:"handle"`
	Why    string `json:"why"`
}

// Occurrence is something the world saw happen, and what it is about.
type Occurrence struct {
	What    string    `json:"what"`
	Subject Selection `json:"subject"`
	At      float64   `json:"at"`
}

// ── naming a thing ──

// find: the one discovered thing called NAME among those OK admits: by handle, else by its words (a room's only
// device of a kind is also "<the room's words> <kind>"). → its id, "" none or more than one.
func (h *Home) find(name string, ok func(e *sw.Entry) bool) string {
	if hit := h.calls(name, ok); len(hit) == 1 {
		return hit[0]
	}
	return ""
}

// calls: every thing NAME calls that OK takes: the thing whose handle it is first, then, in the home's order, every
// other thing its words call. A handle is one of the hits, not the end of the search: a name that is one thing's
// handle and another's words calls both, and Nina's gate asks which (Pascal, 2026-12-12: "bedroom" was one room's
// handle and the other bedroom's name, and only the first was left out).
func (h *Home) calls(name string, ok func(e *sw.Entry) bool) []string {
	hit, _ := h.callsAll(name, ok)
	return hit
}

// callsAll: calls, and whether every hit is meant. A leading article is no part of a name ("the kitchen" is the
// kitchen) unless something is called by it. A kind's plural after a room's words calls every thing of the kind in
// the room, all of them meant ("the kitchen lights" is both kitchen lights, "the living room lights" its one light):
// several things one plural calls are not ambiguous (adhoc-to-rules H3).
func (h *Home) callsAll(name string, ok func(e *sw.Entry) bool) ([]string, bool) {
	if hit := h.callsBy(name, ok, true, h.wordsFor); len(hit) > 0 {
		return hit, false
	}
	bare := name
	if b, cut := withoutArticle(name); cut {
		bare = b
		if hit := h.callsBy(b, ok, true, h.wordsFor); len(hit) > 0 {
			return hit, false
		}
	}
	hit := h.callsBy(bare, ok, false, h.pluralsFor)
	return hit, len(hit) > 0
}

// callsBy: the things NAME calls by words (and by handle, when handles): calls' search.
func (h *Home) callsBy(name string, ok func(e *sw.Entry) bool, handles bool, words func(e *sw.Entry) []string) []string {
	x := h.wired()
	var hit []string
	if id := x.handle[name]; handles && id != "" && ok(h.W.Entries[id]) {
		hit = append(hit, id)
	}
	q := said(name)
	if len(q) == 0 {
		return hit
	}
	for _, id := range h.inOrder() {
		e := h.W.Entries[id]
		if !ok(e) || slices.Contains(hit, id) {
			continue
		}
		for _, w := range words(e) {
			if w == q[0] {
				hit = append(hit, id)
				break
			}
		}
	}
	return hit
}

// withoutArticle: NAME without a leading "the", "a" or "an" (said's words), and whether it had one.
func withoutArticle(name string) (string, bool) {
	q := said(name)
	if len(q) == 0 {
		return name, false
	}
	for _, a := range []string{"the ", "a ", "an "} {
		if rest, cut := strings.CutPrefix(q[0], a); cut && rest != "" {
			return rest, true
		}
	}
	return name, false
}

// excepted: what NAME calls as a selection's exception, a room or a device, and whether all of them are meant (a
// kind's plural): a room and things in it called by one name are the room (a room's only switch is called by the
// room's name too: "all but the kitchen" is the kitchen).
func (h *Home) excepted(name string) ([]string, bool) {
	hit, all := h.callsAll(name, func(e *sw.Entry) bool { return isDevice(e) || discovered(e, classRoom) })
	if all || len(hit) < 2 {
		return hit, all
	}
	room := map[string]bool{}
	for _, id := range hit {
		if discovered(h.W.Entries[id], classRoom) {
			room[id] = true
		}
	}
	return slices.DeleteFunc(hit, func(id string) bool { return room[h.W.Entries[id].In] }), false
}

// Called: the handles of every room and device NAME calls as a selection's exception: one, the thing it names;
// none, nothing here is called so; more, it is ambiguous, and the selection leaves none of them out, unless one
// plural word calls them all (Calls says so). For a question before a selection is acted on (Nina's gate: "all but
// the shared lamp" asks which).
func (h *Home) Called(name string) []string {
	out, _ := h.Calls(name)
	return out
}

// Calls is Called, and whether every handle is meant: a kind's plural ("the kitchen lights"), which a selection's
// exception leaves out all of, and which is no question.
func (h *Home) Calls(name string) ([]string, bool) {
	h.W.Lock()
	defer h.W.Unlock()
	hit, all := h.excepted(name)
	var out []string
	for _, id := range hit {
		out = append(out, h.W.Entries[id].Attrs["handle"])
	}
	return out, all
}

// pluralOf: a kind's word as several of it are called: lights, switches, batteries.
func pluralOf(w string) string {
	switch {
	case strings.HasSuffix(w, "s"), strings.HasSuffix(w, "sh"), strings.HasSuffix(w, "ch"), strings.HasSuffix(w, "x"):
		return w + "es"
	case len(w) > 1 && strings.HasSuffix(w, "y") && !strings.ContainsRune("aeiou", rune(w[len(w)-2])):
		return w[:len(w)-1] + "ies"
	}
	return w + "s"
}

// onlyOfKind: the home's only device of a kind, when NAME calls it by its kind: the kind's word alone ("the alarm")
// or followed by one word that calls nothing here ("the alarm system"); KIND, when given, is that kind. "" when the
// home has none or several of it, or the name says more (a room's: "the garage alarm" is not the house alarm).
func (h *Home) onlyOfKind(name, kind string) string {
	bare, _ := withoutArticle(name)
	q := said(bare)
	if len(q) == 0 {
		return ""
	}
	byKind := map[string][]string{}
	for _, id := range h.inOrder() {
		if e := h.W.Entries[id]; isDevice(e) {
			byKind[e.Attrs["class"]] = append(byKind[e.Attrs["class"]], id)
		}
	}
	for c, ids := range byKind {
		word := strings.ReplaceAll(c, "_", " ")
		rest, ok := strings.CutPrefix(q[0], word)
		if !ok || len(ids) != 1 || (kind != "" && kind != c) {
			continue
		}
		rest = strings.TrimSpace(rest)
		if rest == "" || (q[0][len(word)] == ' ' && !strings.Contains(rest, " ") && len(h.calls(rest, func(*sw.Entry) bool { return true })) == 0) {
			return ids[0]
		}
	}
	return ""
}

// pluralRoom: the room and the kind a kind's plural calls all of ("kitchen lights": the kitchen, light); "" when
// NAME is no such plural (a plural is one room's things of one kind: pluralsFor).
func (h *Home) pluralRoom(name string) (room, kind string) {
	hit, all := h.callsAll(name, isDevice)
	if !all || len(hit) == 0 {
		return "", ""
	}
	first := h.W.Entries[hit[0]]
	for _, id := range hit[1:] {
		if e := h.W.Entries[id]; e.In != first.In || e.Attrs["class"] != first.Attrs["class"] {
			return "", ""
		}
	}
	return first.In, first.Attrs["class"]
}

// pluralsFor: what every thing of a device's kind in its room is called by together: the room's words and the
// kind's plural ("kitchen lights").
func (h *Home) pluralsFor(e *sw.Entry) []string {
	p := h.W.Entries[e.In]
	if !isDevice(e) || !discovered(p, classRoom) {
		return nil
	}
	kind := pluralOf(strings.ReplaceAll(e.Attrs["class"], "_", " "))
	var out []string
	for _, r := range h.wordsFor(p) {
		out = append(out, r+" "+kind)
	}
	return out
}

// wordsFor: what a thing is called by: its own words; a room's only device of its kind also by the room's and the
// kind's; a room on a floor also by the floor's and its own.
func (h *Home) wordsFor(e *sw.Entry) []string {
	out := wordsOf(e)
	p := h.W.Entries[e.In]
	switch {
	case isDevice(e) && discovered(p, classRoom):
		rooms := h.wordsFor(p)
		for _, own := range wordsOf(e) { // "the bedroom thermostat", "the upstairs bedroom thermostat"
			for _, r := range rooms {
				if !strings.HasPrefix(own, r+" ") {
					out = append(out, r+" "+own)
				}
			}
		}
		n := 0
		for _, o := range h.W.Entries {
			if isDevice(o) && o.In == e.In && o.Attrs["class"] == e.Attrs["class"] {
				n++
			}
		}
		if n == 1 {
			for _, r := range rooms {
				out = append(out, r+" "+strings.ReplaceAll(e.Attrs["class"], "_", " "))
			}
		}
	case discovered(e, classRoom) && discovered(p, classFloor):
		for _, f := range wordsOf(p) {
			out = append(out, f+" "+strings.ToLower(e.Name))
		}
	}
	return out
}

// Selected is one device a selection names: its handle, its provider's entity and that provider's device class.
type Selected struct {
	Handle, Entity, DeviceClass string
	Kind                        string // the world's class of device (light, tv, unit; a discovered one's kind)
}

// Resolve: the devices a selection names, in the home's order, as the member's focus on it would hold them; no member's
// focus changes. Her host asks her rules once for each kind among them (a deed over kinds is the called device's).
func (h *Home) Resolve(s Selection) []Selected {
	h.W.Lock()
	defer h.W.Unlock()
	f := h.resolve(s)
	out := make([]Selected, 0, len(f.ids))
	for _, id := range f.ids {
		out = append(out, selectedOf(h.W.Entries[id]))
	}
	return out
}

// resolve: a selection's devices, in the home's order.
func (h *Home) resolve(s Selection) Framed {
	w := h.W
	class := func(c string) func(*sw.Entry) bool {
		return func(e *sw.Entry) bool { return discovered(e, c) }
	}
	thing := func(e *sw.Entry) bool { return isDevice(e) || discovered(e, classSetting) }
	out := Framed{Scope: "none"}
	within := map[string]bool{} // the rooms of the selection
	all := false
	switch {
	case s.Device != "":
		id := h.find(s.Device, thing)
		if id != "" && s.Kind != "" && s.Kind != w.Entries[id].Attrs["class"] && h.find(s.Device, class(classRoom)) != "" {
			id = "" // a room's name that also calls its only device of another kind: the room, of the kind asked
		}
		if id == "" {
			// a kind's plural ("the living room lights") is the room's devices of that kind: the room, narrowed to
			// the kind (claudia's live suite, 2026-12-16: "make the living room lights brighter" named nothing)
			room, kind := h.pluralRoom(s.Device)
			if room != "" && (s.Kind == "" || s.Kind == kind) {
				s.Kind = kind
				out.Scope, out.Name = "room", w.Entries[room].Attrs["handle"]
				within[room] = true
				break
			}
			// a room named where a device is ("device": "living room", kind light): the room, narrowed to the kind
			if rid := h.find(s.Device, class(classRoom)); rid != "" {
				out.Scope, out.Name = "room", w.Entries[rid].Attrs["handle"]
				within[rid] = true
				break
			}
			// the home's only device of a kind is called by the kind ("disarm the alarm system": the house alarm,
			// the live suite's alarm1b)
			if id = h.onlyOfKind(s.Device, s.Kind); id == "" {
				return out
			}
		}
		e := w.Entries[id]
		out.Scope, out.Name = "device", e.Attrs["handle"]
		if e.Attrs["class"] == classSetting {
			out.Scope = "setting"
		}
		if s.Kind == "" || s.Kind == e.Attrs["class"] {
			out.ids, out.Members = []string{id}, []string{e.Attrs["handle"]}
		}
		return out
	case s.Room != "":
		id := h.find(s.Room, class(classRoom))
		if id == "" {
			return out
		}
		out.Scope, out.Name = "room", w.Entries[id].Attrs["handle"]
		within[id] = true
	case s.Floor != "":
		id := h.find(s.Floor, class(classFloor))
		if id == "" {
			return out
		}
		out.Scope, out.Name = "floor", w.Entries[id].Attrs["handle"]
		for rid, e := range w.Entries {
			if discovered(e, classRoom) && e.In == id {
				within[rid] = true
			}
		}
	case s.Home:
		out.Scope, all = "home", true
	default:
		return out
	}
	except := map[string]bool{}
	for _, x := range s.Except {
		if hit, all := h.excepted(x); len(hit) == 1 || all { // one thing, or all a plural calls
			for _, id := range hit {
				except[id] = true
			}
		}
	}
	for _, id := range h.inOrder() {
		e := w.Entries[id]
		if !isDevice(e) || !(all || within[e.In]) || except[id] || except[e.In] {
			continue
		}
		if s.Kind != "" && s.Kind != e.Attrs["class"] {
			continue
		}
		out.ids, out.Members = append(out.ids, id), append(out.Members, e.Attrs["handle"])
	}
	return out
}

// ── what a device can take ──

func can(e *sw.Entry, c string) bool { return in(strings.Fields(e.Attrs["can"]), c) }

// target: the variable ACT leaves on E and its value, and whether E can take the act at all. set: WHAT names the
// level or the mode (none given: the device's only one); a setting has its value. A level that takes few values
// is left at the one nearest the value asked (a fan of two speeds asked 51 % is at 50): that is what is ordered,
// predicted and read back.
func (h *Home) target(e *sw.Entry, act, what, value string) (variable, val string, able bool) {
	a, known := actOf[act]
	if !known || !ownKind(e.Attrs["class"], act) {
		return "", "", false
	}
	if act != "set" {
		if e.Attrs["class"] == classSetting || !can(e, a[0]) {
			return "", "", false
		}
		if act == "stop" && e.Vars["playback"] != nil {
			return "playback", "idle", true
		}
		return a[1], a[2], true
	}
	if e.Attrs["class"] == classSetting {
		var b Bounds
		json.Unmarshal([]byte(e.Attrs["bounds"]), &b)
		return "value", stepped(b, value), true
	}
	var levels map[string]Bounds
	var modes map[string]Options
	json.Unmarshal([]byte(e.Attrs["levels"]), &levels)
	json.Unmarshal([]byte(e.Attrs["modes"]), &modes)
	if what == "" && len(levels)+len(modes) == 1 {
		for n := range levels {
			what = n
		}
		for n := range modes {
			what = n
		}
	}
	if b, ok := levels[what]; ok {
		return what, stepped(b, h.relative(e, what, b, value)), true
	}
	if _, ok := modes[what]; ok {
		return what, value, true
	}
	return "", "", false
}

// relative: a set's VALUE said from where E's level is now, as the level it comes to: "more" or "less" (brighter,
// dimmer, warmer: a fifth of its range, or its next value when it takes few), "+N" or "-N" in its own units, "+N%"
// or "-N%" of its range; clamped to its bounds. Any other value is itself. A level not read yet takes no relative
// value ("": nothing fits; claudia's live suite, 2026-12-16: "make the living room lights brighter" had no value).
func (h *Home) relative(e *sw.Entry, variable string, b Bounds, value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	sign, amount := 0.0, ""
	switch {
	case v == "more" || v == "up" || v == "higher":
		sign = 1
	case v == "less" || v == "down" || v == "lower":
		sign = -1
	case strings.HasPrefix(v, "+"):
		sign, amount = 1, strings.TrimSpace(v[1:])
	case strings.HasPrefix(v, "-") && len(v) > 1:
		if _, err := strconv.ParseFloat(v, 64); err == nil && b.Min != nil && *b.Min < 0 {
			return value // a negative level, said as itself (a level that goes below zero)
		}
		sign, amount = -1, strings.TrimSpace(v[1:])
	default:
		return value
	}
	cur := e.Vars[variable]
	if cur == nil || cur.Kind != sw.VCat || cur.Unsure || cur.Src.Kind == "prior" {
		return ""
	}
	top, _ := cur.Top()
	z, err := strconv.ParseFloat(strings.TrimSpace(top), 64)
	if err != nil {
		return ""
	}
	var to float64
	switch {
	case amount == "" && len(b.Takes) > 1: // its next value that way
		to = z
		for _, x := range b.Takes {
			if (sign > 0 && x > z && (to == z || x < to)) || (sign < 0 && x < z && (to == z || x > to)) {
				to = x
			}
		}
	case amount == "":
		if b.Min == nil || b.Max == nil {
			return ""
		}
		to = z + sign*(*b.Max-*b.Min)/5
	case strings.HasSuffix(amount, "%"):
		n, err := strconv.ParseFloat(strings.TrimSuffix(amount, "%"), 64)
		if err != nil || b.Min == nil || b.Max == nil {
			return ""
		}
		to = z + sign*n*(*b.Max-*b.Min)/100
	default:
		n, err := strconv.ParseFloat(amount, 64)
		if err != nil {
			return ""
		}
		to = z + sign*n
	}
	if b.Min != nil && to < *b.Min {
		to = *b.Min
	}
	if b.Max != nil && to > *b.Max {
		to = *b.Max
	}
	return strconv.FormatFloat(math.Round(to*100)/100, 'f', -1, 64)
}

func within(b Bounds, value string) bool {
	z, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return false
	}
	return (b.Min == nil || z >= *b.Min) && (b.Max == nil || z <= *b.Max)
}

// stepped: VALUE as a level that takes few values will have it: the nearest of them (of two equally near, the
// greater). A value that is no number, one out of the bounds and a level that takes any value are left as they
// are: whether they fit is fits'.
func stepped(b Bounds, value string) string {
	if len(b.Takes) == 0 || !within(b, value) {
		return value
	}
	z, _ := strconv.ParseFloat(strings.TrimSpace(value), 64)
	best := b.Takes[0]
	for _, x := range b.Takes[1:] {
		if d, e := math.Abs(x-z), math.Abs(best-z); d < e || d == e && x > best {
			best = x
		}
	}
	return strconv.FormatFloat(best, 'f', -1, 64)
}

// fits: VALUE is one E's VARIABLE can be set to (its own bounds, its own options; a mode with no options listed
// takes what its provider takes). Only a set has a value to fit: any other act fits.
func (h *Home) fits(e *sw.Entry, act, variable, value string) bool {
	if act != "set" {
		return true
	}
	if value == "" {
		return false
	}
	if e.Attrs["class"] == classSetting {
		var opts []string
		json.Unmarshal([]byte(e.Attrs["options"]), &opts)
		if len(opts) > 0 {
			return in(opts, value)
		}
		var b Bounds
		json.Unmarshal([]byte(e.Attrs["bounds"]), &b)
		return within(b, value)
	}
	var levels map[string]Bounds
	json.Unmarshal([]byte(e.Attrs["levels"]), &levels)
	if b, ok := levels[variable]; ok {
		return within(b, value)
	}
	var modes map[string]Options
	json.Unmarshal([]byte(e.Attrs["modes"]), &modes)
	if m, ok := modes[variable]; ok {
		return len(m.Options) == 0 || in(m.Options, value)
	}
	return true // an act with its own value (on, open): nothing to fit
}

// is: E's VARIABLE is believed to be VALUE now (read, and more likely than not).
func (h *Home) is(e *sw.Entry, variable, value string) bool {
	v := e.Vars[variable]
	if v == nil || v.Kind != sw.VCat || v.Unsure || v.Src.Kind == "prior" {
		return false
	}
	top, p := v.Top()
	return p > 0.5 && norm(top) == norm(value)
}

// answers: E has been read and is believed reachable, its provider up.
func (h *Home) answers(e *sw.Entry) bool {
	id := e.ID
	if e.Attrs["class"] == classSetting { // a setting answers when it does, and its provider is its device's
		if !h.pluginUp(e.Attrs["source"]) {
			return false
		}
	} else if !h.pluginUp(h.prov[id]) {
		return false
	}
	r := e.Vars["reach"]
	return r != nil && r.Src.Kind != "prior" && sw.P(r.Odds) >= 0.5
}

// ── the focus and its frame ──

// Focus sets MEMBER's subject (an empty selection: none) and returns it resolved.
func (h *Home) Focus(s Subject) Framed {
	h.W.Lock()
	defer h.W.Unlock()
	h.gen++
	if s.Sel.empty() {
		h.focus = nil
		return Framed{Scope: "none"}
	}
	s.Value = strings.TrimSpace(s.Value)
	h.focus = &s
	return h.framed()
}

// framed: the focus resolved, once per change of the world.
func (h *Home) framed() Framed {
	if h.focus == nil {
		return Framed{Scope: "none"}
	}
	if h.frameGen != h.gen || h.frame == nil {
		f := h.resolve(h.focus.Sel)
		h.frame, h.frameGen = &f, h.gen
	}
	return *h.frame
}

// frac: of the subject's entries that IN admits, the share for which SO holds; known when there is one.
func (h *Home) frac(in, so func(e *sw.Entry) bool) (float64, bool) {
	if h.focus == nil {
		return 0, false
	}
	n, k := 0, 0
	for _, id := range h.framed().ids {
		e := h.W.Entries[id]
		if e == nil || !in(e) {
			continue
		}
		n++
		if so(e) {
			k++
		}
	}
	if n == 0 {
		return 0, false
	}
	return float64(k) / float64(n), true
}

// count as a belief a level quantises: 0 none, 0.5 one, 1 many.
func count(n int) float64 {
	switch {
	case n == 0:
		return 0
	case n == 1:
		return 0.5
	}
	return 1
}

func markFact(mark, id string) string { return mark + "@" + id }

func (h *Home) marked(member, mark, id string) bool {
	e := h.W.Entries["metis."+member]
	if e == nil {
		return false
	}
	v := e.Vars[markFact(mark, id)]
	return v != nil && v.Fact
}

// framePorts offers the frame. A port has its keys once a home is discovered or a subject is named (a world with
// neither is as it was), and knows them while there is a subject.
//
//	subject_scope(S)      one of none | device | setting | room | floor | home: what the subject is (none: what
//	                      was named is not in this home)
//	subject_size()        its devices: 0 none, 0.5 one, 1 many
//	subject_holds(K)      its devices of kind K, likewise
//	subject_can(A)        the share of its devices that can take act A (0 when it holds none)
//	subject_so(A)         of those, the share already as A leaves them (set: at the subject's value)
//	subject_reach(A)      of those, the share that answer
//	subject_fits(A)       of those, the share the subject's value fits (a set with no value: none)
//	subject_is(V, K)      of its devices of kind K that have the reading, the share that are V: on | open | playing |
//	                      paused (0 when it holds none)
//	subject_presence()    someone is where the subject is: its room, the rooms of its floor, of the home
//	subject_climate(C)    one of the rooms where the subject is is C: cold | warm | humid (climate.go)
//	subject_marked(A)     the share of its devices its member marked with act A (her own deed on them)
func (h *Home) framePorts() {
	w := h.W
	world := func([]string) sw.Source { return sw.Source{Kind: "world", Who: "subject"} }
	keyed := func(ks func() [][]string) func() [][]string {
		return func() [][]string {
			if h.focus == nil && len(h.wired().handle) == 0 {
				return nil
			}
			return ks()
		}
	}
	each := func(names []string) func() [][]string {
		return keyed(func() [][]string {
			out := make([][]string, len(names))
			for i, n := range names {
				out[i] = []string{n}
			}
			return out
		})
	}
	unit := keyed(func() [][]string { return [][]string{{}} })
	any := func(*sw.Entry) bool { return true }
	h.B.Offer(&sw.Port{Name: "subject_scope", One: "S", Keys: each(Scopes), Src: world, P: func(a []string) (float64, bool) {
		if h.focus == nil {
			return 0, false
		}
		if h.framed().Scope == a[0] {
			return 1, true
		}
		return 0, true
	}})
	h.B.Offer(&sw.Port{Name: "subject_size", Keys: unit, Src: world, P: func([]string) (float64, bool) {
		if h.focus == nil {
			return 0, false
		}
		return count(len(h.framed().ids)), true
	}})
	h.B.Offer(&sw.Port{Name: "subject_holds", Keys: each(Kinds), Src: world, P: func(a []string) (float64, bool) {
		if h.focus == nil {
			return 0, false
		}
		n := 0
		for _, id := range h.framed().ids {
			if w.Entries[id].Attrs["class"] == a[0] {
				n++
			}
		}
		return count(n), true
	}})
	able := func(act string) func(e *sw.Entry) bool {
		return func(e *sw.Entry) bool {
			_, _, ok := h.target(e, act, h.focus.What, h.focus.Value)
			return ok
		}
	}
	h.B.Offer(&sw.Port{Name: "subject_can", Keys: each(Acts), Src: world, P: func(a []string) (float64, bool) {
		if h.focus == nil {
			return 0, false
		}
		p, _ := h.frac(any, able(a[0])) // a subject that holds nothing can take nothing: 0, and known
		return p, true
	}})
	h.B.Offer(&sw.Port{Name: "subject_so", Keys: each(Acts), Src: world, P: func(a []string) (float64, bool) {
		if h.focus == nil {
			return 0, false
		}
		return h.frac(able(a[0]), func(e *sw.Entry) bool {
			v, val, _ := h.target(e, a[0], h.focus.What, h.focus.Value)
			return v != "" && val != "" && h.is(e, v, val)
		})
	}})
	h.B.Offer(&sw.Port{Name: "subject_reach", Keys: each(Acts), Src: world, P: func(a []string) (float64, bool) {
		if h.focus == nil {
			return 0, false
		}
		return h.frac(able(a[0]), h.answers)
	}})
	h.B.Offer(&sw.Port{Name: "subject_fits", Keys: each(Acts), Src: world, P: func(a []string) (float64, bool) {
		if h.focus == nil {
			return 0, false
		}
		return h.frac(able(a[0]), func(e *sw.Entry) bool { // a set with no value fits nothing
			v, val, _ := h.target(e, a[0], h.focus.What, h.focus.Value)
			return h.fits(e, a[0], v, val)
		})
	}})
	h.B.Offer(&sw.Port{Name: "subject_is", Src: world, Keys: keyed(func() [][]string {
		var out [][]string
		for _, s := range States {
			for _, k := range Kinds {
				out = append(out, []string{s[1], k})
			}
		}
		return out
	}), P: func(a []string) (float64, bool) {
		variable := ""
		for _, s := range States {
			if s[1] == a[0] {
				variable = s[0]
			}
		}
		if h.focus == nil {
			return 0, false
		}
		p, _ := h.frac(func(e *sw.Entry) bool { return e.Attrs["class"] == a[1] && e.Vars[variable] != nil },
			func(e *sw.Entry) bool { return h.is(e, variable, a[0]) })
		return p, true // none of the kind: none of them is so
	}})
	h.B.Offer(&sw.Port{Name: "subject_presence", Keys: unit, Src: world, P: func([]string) (float64, bool) {
		if h.focus == nil {
			return 0, false
		}
		none, known := 1.0, false
		for _, id := range h.subjectRooms() {
			v := w.Var(id, "presence")
			if v == nil || v.Src.Kind == "prior" || w.Entries[id].Attrs["radar"] == "" {
				continue
			}
			known = true
			none *= 1 - sw.P(v.Odds)
		}
		return 1 - none, known
	}})
	h.B.Offer(&sw.Port{Name: "subject_climate", Keys: each(Climates), Src: world, P: func(a []string) (float64, bool) {
		if h.focus == nil {
			return 0, false
		}
		none, known := 1.0, false
		for _, id := range h.subjectRooms() {
			if p, ok := h.climate(id, a[0]); ok {
				known = true
				none *= 1 - p
			}
		}
		return 1 - none, known
	}})
	h.B.Offer(&sw.Port{Name: "subject_marked", Src: world, Keys: each(Acts), P: func(a []string) (float64, bool) {
		if h.focus == nil {
			return 0, false
		}
		p, _ := h.frac(any, func(e *sw.Entry) bool { return h.marked(h.focus.Member, a[0], e.ID) })
		return p, true
	}})
}

// ── the deed ──

// Act carries MEMBER's deed out on its subject: the orders for the devices that take it, and those left with why.
// Each order's prediction is written at once (a command: read back after the grace, a surprise if it does not hold).
func (h *Home) Act(member string, d Deed, rule string, seq int64, now float64) ([]Order, []Left, error) {
	h.W.Lock()
	if h.focus == nil || h.focus.Member != member {
		h.W.Unlock()
		return nil, nil, fmt.Errorf("home: act: %s has no subject", member)
	}
	for _, a := range []string{d.Act, d.Only, d.Mark, d.Unmark} { // a mark is an act too: her own deed on the thing
		if _, ok := actOf[a]; a != "" && !ok {
			h.W.Unlock()
			return nil, nil, fmt.Errorf("home: act: no act %q (%s)", a, strings.Join(Acts, ", "))
		}
	}
	what, value := d.What, d.Value
	if what == "" {
		what = h.focus.What
	}
	if value == "" {
		value = h.focus.Value
	}
	type cmd struct{ id, variable, value string }
	var orders []Order
	var left []Left
	var cmds []cmd
	var acted, so []string // those the deed gave an order, and those that are as it leaves them
	for _, id := range h.framed().ids {
		e := h.W.Entries[id]
		if e == nil || d.Kind != "" && e.Attrs["class"] != d.Kind || d.Only != "" && !h.marked(member, d.Only, id) {
			continue
		}
		hd := e.Attrs["handle"]
		if d.Act == "" {
			acted, so = append(acted, id), append(so, id)
			continue
		}
		variable, val, able := h.target(e, d.Act, what, value)
		switch {
		case !able:
			left = append(left, Left{hd, "cannot"})
		case !h.answers(e):
			left = append(left, Left{hd, "unreachable"})
		case !h.fits(e, d.Act, variable, val):
			left = append(left, Left{hd, "unfit"})
		case variable != "" && d.Act != "stop" && h.is(e, variable, val):
			left = append(left, Left{hd, "already"})
			so = append(so, id)
		default:
			o := Order{ID: id, Handle: hd, Entity: e.Attrs["entity"], Source: e.Attrs["source"], Kind: e.Attrs["class"], Act: d.Act}
			if d.Act == "set" {
				o.What, o.Value = variable, norm(val)
			}
			o.Var = variable
			orders = append(orders, o)
			acted, so = append(acted, id), append(so, id)
			if variable != "" {
				cmds = append(cmds, cmd{id, variable, val})
			}
		}
	}
	if d.Mark != "" { // the mark is what the deed did: one that was so already is not the deed's
		for _, id := range acted {
			h.W.Conclude(member, markFact(d.Mark, id), true, rule, now)
		}
	}
	if d.Unmark != "" { // a mark goes from all that is now as the deed leaves it
		for _, id := range so {
			if h.marked(member, d.Unmark, id) {
				h.W.Conclude(member, markFact(d.Unmark, id), false, rule, now)
			}
		}
	}
	h.gen++
	h.W.Unlock()
	for _, c := range cmds {
		if err := h.command(c.id, c.variable, c.value, seq, now); err != nil {
			return orders, left, err
		}
	}
	return orders, left, nil
}

// occurred turns the world's own watches' firings into occurrences, after someone else's changes seen as they were
// read, and returns the other firings.
func (h *Home) occurred(changed []sw.Changed) (rest []sw.Changed, out []Occurrence) {
	out = append(out, h.happened...)
	h.happened = nil
	for _, c := range changed {
		if c.Watch.Owner != worldOwner {
			rest = append(rest, c)
			continue
		}
		what, id, _ := strings.Cut(c.Watch.Slot, ":")
		switch e := h.W.Entries[id]; {
		case discovered(e, classRoom):
			out = append(out, Occurrence{What: what, Subject: Selection{Room: e.Attrs["handle"]}, At: c.At})
		case isDevice(e):
			out = append(out, Occurrence{What: what, Subject: Selection{Device: e.Attrs["handle"]}, At: c.At})
		}
	}
	return rest, out
}

// subjectRooms: the rooms where the subject is: its room (a setting: its device's), the rooms of its floor, of the
// home. Sorted.
func (h *Home) subjectRooms() []string {
	w := h.W
	f := h.framed()
	var out []string
	switch f.Scope {
	case "room":
		out = append(out, h.wired().handle[f.Name])
	case "floor", "home":
		fl := h.wired().handle[f.Name]
		for _, id := range sortedEntries(w) {
			if e := w.Entries[id]; discovered(e, classRoom) && (f.Scope == "home" || e.In == fl) {
				out = append(out, id)
			}
		}
	case "device", "setting":
		e := w.Entries[h.wired().handle[f.Name]]
		if e != nil && e.Attrs["class"] == classSetting {
			e = w.Entries[e.In]
		}
		if e != nil && discovered(w.Entries[e.In], classRoom) {
			out = append(out, e.In)
		}
	}
	return out
}

// ownKind: whether a device of this class takes the act: a siren and an alarm only their own acts (ownActs), and
// their own acts no other device.
func ownKind(class, act string) bool {
	if own, ok := ownActs[class]; ok {
		return slices.Contains(own, act)
	}
	for _, own := range ownActs {
		if slices.Contains(own, act) {
			return false
		}
	}
	return true
}
