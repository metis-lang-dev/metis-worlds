package home

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// ── the home as it is discovered: any device, by name, with no pool ──
//
// A provider (a plugin: Home Assistant's, Tuya's, the ventilation's) tells the home it found: its floors, its rooms,
// its devices with what each is (kind), what it can do (capabilities), which of its states and attributes are read
// as what, and its settings. The world keeps each as an entry, gives each its handle (naming.go) and wires its
// readings. Nothing here is bound to a slot of her rules: her rules never name a device (subject.go), so a home of
// three devices and one of three hundred run the same rules.
//
//	event discovered {home: {source, floors, rooms, devices}}     a provider's whole home, each time it looked
//
// The identity of a thing is its provider's (source, uid); its handle is derived. A discovery is reconciled against
// what the same source said before: a new uid is a new entry, a known one keeps its entry (and so its beliefs, its
// pending commands and its watches) whatever was renamed or moved, a uid no longer listed is gone. A provider that
// could not be reached sends nothing, and its entries stay.
//
// Entries (the class attribute says which):
//
//	floor    a place in the home                       handle upper
//	room     a place in its floor (or in the home)     handle upper_bedroom       presence, when it has a sensor
//	<kind>   a device in its room (or in none)         handle upper_bedroom_lamp  reach, and by capability: power
//	         (on | off), motion (open | shut), playback (playing | paused | idle), each level by its own name
//	         (brightness, temperature, …: the value last read or commanded), each mode by its own name
//	setting  an adjustable value of a device           handle …_diffuser_intensity  value
//
// The entry's id is the handle it was first given (stable: a later rename changes the handle, not the id).

// Kinds are what a device is, in Home Assistant's own vocabulary (the entity domain, refined by the device class
// where there is one). A provider may bring another kind (its own class): it is kept and commanded by its
// capabilities; only what is said of kinds here (the frame's kind) does not know it.
// A siren and an alarm (Home Assistant's siren and alarm_control_panel) are turned on and off as any power: who may
// sound, silence, arm or disarm one is her rules' (the card's own verbs), not the world's.
var Kinds = []string{"light", "climate", "fan", "humidifier", "dehumidifier", "shade", "door", "water_heater", "player", "switch",
	"siren", "alarm"}

// Capabilities are what a device can do; value is a setting's.
var Capabilities = []string{"power", "level", "mode", "motion", "halt", "playback", "value"}

// Discovered is one provider's home as it found it.
type Discovered struct {
	Source  string    `json:"source"` // the provider (plugin) these come through
	Floors  []DFloor  `json:"floors,omitempty"`
	Rooms   []DRoom   `json:"rooms,omitempty"`
	Devices []DDevice `json:"devices,omitempty"`
}

// DFloor is a floor.
type DFloor struct {
	UID   string   `json:"uid"`
	Name  string   `json:"name"`
	Words []string `json:"words,omitempty"`
}

// DRoom is a room (an area), on its provider's floor FLOOR (its uid, "" none), with its presence sensor's entity.
type DRoom struct {
	UID         string   `json:"uid"`
	Name        string   `json:"name"`
	Floor       string   `json:"floor,omitempty"`
	Words       []string `json:"words,omitempty"`
	Presence    string   `json:"presence,omitempty"`
	Temperature string   `json:"temperature,omitempty"` // its thermometer: a sensor in the room, in °C
	Humidity    string   `json:"humidity,omitempty"`    // its hygrometer: a sensor in the room, in %
}

// Bounds are a level's: its least and greatest value, the values it takes when they are few (a fan's speeds as
// percentages, a thermostat's half degrees; none: any value within the bounds), and the state attribute it is read
// from ("": the state).
type Bounds struct {
	Min   *float64  `json:"min,omitempty"`
	Max   *float64  `json:"max,omitempty"`
	Takes []float64 `json:"takes,omitempty"`
	From  string    `json:"from,omitempty"`
}

// Options are a mode's: its values, and the state attribute it is read from ("": the state).
type Options struct {
	Options []string `json:"options"`
	From    string   `json:"from,omitempty"`
}

// DDevice is a device: in its provider's room ROOM (its uid), or in the room called ROOMNAME (a provider with no
// rooms of its own: the room the person gave it), or in none.
type DDevice struct {
	UID      string `json:"uid"`
	Name     string `json:"name"`
	Room     string `json:"room,omitempty"`
	RoomName string `json:"room_name,omitempty"`
	Kind     string `json:"kind"`
	Entity   string `json:"entity"`
	// Class: the provider's own device class for it (Home Assistant's device_class: blind, dehumidifier, outlet), ""
	// none: with its entity's domain, the label its kind is known by in her ontology (ontology/port/ha.llp known_as)
	Class string   `json:"device_class,omitempty"`
	Can   []string `json:"can,omitempty"`
	// Read: how its state is read: variable (power, motion, playback) → the provider's state → the value ("*": any
	// other state; a state with no value says nothing of the variable).
	Read     map[string]map[string]string `json:"read,omitempty"`
	Levels   map[string]Bounds            `json:"levels,omitempty"`
	Modes    map[string]Options           `json:"modes,omitempty"`
	Words    []string                     `json:"words,omitempty"`
	Settings []DSetting                   `json:"settings,omitempty"`
	// Measures: what it measures of the room it is in, as its provider's model says (Home Assistant's current_* of a
	// climate or a humidifier): a room variable (temperature, humidity) → the state attribute it is read from. Its
	// setting of the same quantity is a level, never this. The room reads it where it has no sensor of its own
	// (wired: measured).
	Measures map[string]string `json:"measures,omitempty"`
}

// DSetting is one adjustable value of a device: a number within bounds, or one of options.
type DSetting struct {
	UID     string    `json:"uid"`
	Name    string    `json:"name"`
	Entity  string    `json:"entity"`
	Min     *float64  `json:"min,omitempty"`
	Max     *float64  `json:"max,omitempty"`
	Takes   []float64 `json:"takes,omitempty"`
	Options []string  `json:"options,omitempty"`
	Words   []string  `json:"words,omitempty"`
}

// Named is one thing of a discovery as the world holds it.
type Named struct {
	Source string `json:"source"`
	UID    string `json:"uid"`
	Class  string `json:"class"` // floor | room | setting | a device's kind
	ID     string `json:"id"`
	Handle string `json:"handle"`
	In     string `json:"in,omitempty"` // the handle of what it is in
}

// Found is what a discovery did.
type Found struct {
	Names    []Named     `json:"names"`              // every discovered thing now, in naming order
	Added    []string    `json:"added,omitempty"`    // handles
	Removed  []string    `json:"removed,omitempty"`  // handles, as they were
	Renamed  [][2]string `json:"renamed,omitempty"`  // handle before, handle now
	Findings []string    `json:"findings,omitempty"` // two things that came to one name, a room that could not be told
}

// wiring is what is derived from the discovered entries (rebuilt when they change, and after a restore).
type wiring struct {
	handle map[string]string    // handle → id
	entity map[string]string    // a device's or a setting's entity → id
	radar  map[string]string    // a room's presence entity → id
	air    map[string][2]string // a room's thermometer or hygrometer → id, variable
	// measured: a device's entity → what it measures of its room, read as the room's own reading: room, variable,
	// the state attribute. THE RULE: a room's own sensor of a variable (its provider's thermometer or hygrometer,
	// thermo, hygro) wins; a device's measure is read only where the room has none, and of several devices in it,
	// the first by id.
	measured map[string][][3]string
	reads    map[string]bool // a room's variable read by a device's measure (sw.Key)
}

const (
	classFloor   = "floor"
	classRoom    = "room"
	classSetting = "setting"
	provisional  = "\x00"
)

func (h *Home) wired() *wiring {
	if h.wire != nil {
		return h.wire
	}
	x := &wiring{handle: map[string]string{}, entity: map[string]string{}, radar: map[string]string{}, air: map[string][2]string{},
		measured: map[string][][3]string{}, reads: map[string]bool{}}
	for id, e := range h.W.Entries {
		if e.Attrs["uid"] == "" {
			continue
		}
		x.handle[e.Attrs["handle"]] = id
		switch e.Attrs["class"] {
		case classFloor:
		case classRoom:
			if r := e.Attrs["radar"]; r != "" {
				x.radar[r] = id
			}
			if t := e.Attrs["thermo"]; t != "" {
				x.air[t] = [2]string{id, "temperature"}
			}
			if t := e.Attrs["hygro"]; t != "" {
				x.air[t] = [2]string{id, "humidity"}
			}
		default:
			if en := e.Attrs["entity"]; en != "" {
				x.entity[en] = id
			}
			h.prov[id] = e.Attrs["source"]
		}
	}
	own := map[string]string{"temperature": "thermo", "humidity": "hygro"}
	for _, id := range sortedEntries(h.W) {
		e := h.W.Entries[id]
		if e.Attrs["uid"] == "" || e.Attrs["measures"] == "" || e.Attrs["entity"] == "" {
			continue
		}
		room := h.W.Entries[e.In]
		var m map[string]string
		json.Unmarshal([]byte(e.Attrs["measures"]), &m)
		for _, name := range allKeys(m) {
			k := sw.Key(e.In, name)
			if !discovered(room, classRoom) || own[name] == "" || room.Attrs[own[name]] != "" || x.reads[k] || h.W.Var(e.In, name) == nil {
				continue
			}
			x.measured[e.Attrs["entity"]] = append(x.measured[e.Attrs["entity"]], [3]string{e.In, name, m[name]})
			x.reads[k] = true
		}
	}
	h.wire = x
	return x
}

// roomVars: a room's own variables, however it came (a provider's room, a room by a device's room_name, a room another
// provider's joins): its presence, temperature and humidity. A thermometer wired to a room that had no temperature was
// a panic at its first reading: a room made by name had presence only, and the room that joined it brought its
// thermometer (Pascal, 2026-12-16: "semworld: no variable bedroom.temperature" at every start).
func roomVars(w *sw.World, e *sw.Entry) {
	for _, v := range []struct {
		n string
		k sw.VKind
	}{{"presence", sw.VOdds}, {"temperature", sw.VGauss}, {"humidity", sw.VGauss}} {
		if e.Vars[v.n] == nil {
			w.Declare(e.ID, v.n, v.k, nil, nil)
		}
	}
}

// discovered: is this entry a thing of a discovery (of CLASS, or of any when "")?
func discovered(e *sw.Entry, class string) bool {
	return e != nil && e.Attrs["uid"] != "" && (class == "" || e.Attrs["class"] == class)
}

func isDevice(e *sw.Entry) bool { return e != nil && e.Kind == sw.KDevice && e.Attrs["uid"] != "" }

func jsonOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func wordsOf(e *sw.Entry) []string {
	var out []string
	json.Unmarshal([]byte(e.Attrs["words"]), &out)
	return out
}

func said(texts ...string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range texts {
		t = strings.Join(strings.Fields(strings.ToLower(t)), " ")
		if t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// Discover folds a provider's home in.
func (h *Home) Discover(d Discovered, now float64) (Found, error) {
	if strings.TrimSpace(d.Source) == "" {
		return Found{}, fmt.Errorf("home: a discovery names its source")
	}
	h.W.Lock()
	defer h.W.Unlock()
	w := h.W
	key := func(class, uid string) string { return class + "\x00" + d.Source + "\x00" + uid }
	known := map[string]string{} // this source's things → id
	before := map[string]string{}
	for id, e := range w.Entries {
		if e.Attrs["uid"] == "" {
			continue
		}
		before[id] = e.Attrs["handle"]
		if e.Attrs["source"] == d.Source {
			c := e.Attrs["class"]
			if e.Kind == sw.KDevice {
				c = "device"
			}
			known[key(c, e.Attrs["uid"])] = id
		}
	}
	seen := map[string]bool{}
	var fresh []string
	n := 0
	entry := func(class, uid string, kind sw.Kind, name, in string, attrs map[string]string) (*sw.Entry, error) {
		if uid == "" {
			return nil, fmt.Errorf("home: %s's %s %q has no uid", d.Source, class, name)
		}
		k := key(class, uid)
		if seen[k] {
			return nil, fmt.Errorf("home: %s names %s %q twice", d.Source, class, uid)
		}
		seen[k] = true
		n++
		id, old := known[k]
		var e *sw.Entry
		if old {
			e = w.Entries[id]
			e.Name, e.In = name, in
		} else {
			id = provisional + k
			e = w.Add(&sw.Entry{ID: id, Kind: kind, Name: name, In: in, Attrs: map[string]string{"handle": ""}})
			known[k] = id
			fresh = append(fresh, id)
		}
		keep := e.Attrs["handle"]
		for _, k := range joinedAttrs { // what another provider that joined this room brought to it
			if s := e.Attrs[k+"_by"]; s != "" && s != d.Source && attrs[k] == "" {
				attrs[k], attrs[k+"_by"] = e.Attrs[k], s
			}
		}
		e.Attrs = attrs
		e.Attrs["uid"], e.Attrs["source"], e.Attrs["handle"], e.Attrs["order"] = uid, d.Source, keep, fmt.Sprintf("%06d", n)
		return e, nil
	}
	// a room is the person's, not a provider's: a room this source lists by a name another source's room already has
	// is that room (Pascal, 2026-12-12: the recuperators' bedroom and the lights' bedroom were two rooms, and "all but
	// the bedroom" turned the bedroom light off). It joins it: its devices are in it, and its thermometer, hygrometer
	// or presence sensor are the room's when the room has none. What it brought before is taken back first, and given
	// again if it still lists the room.
	for _, e := range w.Entries {
		if discovered(e, classRoom) && e.Attrs["source"] != d.Source {
			for _, k := range joinedAttrs {
				if e.Attrs[k+"_by"] == d.Source {
					delete(e.Attrs, k)
					delete(e.Attrs, k+"_by")
				}
			}
		}
	}
	joins := func(name string) string {
		q := said(name)
		if len(q) == 0 {
			return ""
		}
		var hit []string
		for _, id := range sortedEntries(w) {
			e := w.Entries[id]
			if discovered(e, classRoom) && e.Attrs["source"] != d.Source && slices.Contains(wordsOf(e), q[0]) {
				hit = append(hit, id)
			}
		}
		if len(hit) == 1 {
			return hit[0]
		}
		return "" // none, or several: a room of its own
	}
	var findings []string
	var left []string // its own rooms that joined another's, gone once nothing is in them
	for _, f := range d.Floors {
		if _, err := entry(classFloor, f.UID, sw.KPlace, f.Name, "home",
			map[string]string{"class": classFloor, "words": jsonOf(said(append([]string{f.Name}, f.Words...)...))}); err != nil {
			return Found{}, err
		}
	}
	for _, r := range d.Rooms {
		in := "home"
		if r.Floor != "" {
			if id, ok := known[key(classFloor, r.Floor)]; ok && seen[key(classFloor, r.Floor)] {
				in = id
			} else {
				findings = append(findings, fmt.Sprintf("room %s names a floor %s that %s did not list", r.Name, r.Floor, d.Source))
			}
		}
		// a room of its own already called so too (renamed to another's name, or kept from before rooms were joined:
		// Pascal's world, restored from a snapshot): the two are one, and the one whose id comes first stays, so each
		// provider comes to the same one; this one's devices move to it, and its own room goes once it is empty
		if own, isOwn := known[key(classRoom, r.UID)]; !isOwn || w.Entries[own] == nil || discovered(w.Entries[own], classRoom) {
			if id := joins(r.Name); id != "" && (!isOwn || id < own) {
				k := key(classRoom, r.UID)
				if seen[k] {
					return Found{}, fmt.Errorf("home: %s names %s %q twice", d.Source, classRoom, r.UID)
				}
				if isOwn {
					left = append(left, own)
				}
				seen[k], known[k] = true, id
				e := w.Entries[id]
				for k, v := range map[string]string{"radar": r.Presence, "thermo": r.Temperature, "hygro": r.Humidity} {
					if v != "" && e.Attrs[k] == "" {
						e.Attrs[k], e.Attrs[k+"_by"] = v, d.Source
					}
				}
				roomVars(w, e) // what joins it is read there: the room it joins has the climate it reads (Pascal, 2026-12-16)
				continue
			}
		}
		a := map[string]string{"class": classRoom, "words": jsonOf(said(append([]string{r.Name}, r.Words...)...))}
		if r.Presence != "" {
			a["radar"] = r.Presence
		}
		if r.Temperature != "" {
			a["thermo"] = r.Temperature
		}
		if r.Humidity != "" {
			a["hygro"] = r.Humidity
		}
		e, err := entry(classRoom, r.UID, sw.KPlace, r.Name, in, a)
		if err != nil {
			return Found{}, err
		}
		roomVars(w, e)
	}
	// a room by its name, for a provider with no rooms of its own: the one room called so, of any source
	byName := func(name string) (string, bool) {
		q := said(name)
		if len(q) == 0 {
			return "", false
		}
		var hit []string
		for _, id := range sortedEntries(w) {
			e := w.Entries[id]
			if !discovered(e, classRoom) || (e.Attrs["source"] == d.Source && !seen[key(classRoom, e.Attrs["uid"])]) {
				continue
			}
			for _, x := range wordsOf(e) {
				if x == q[0] {
					hit = append(hit, id)
					break
				}
			}
		}
		if len(hit) == 1 {
			return hit[0], true
		}
		return "", len(hit) > 1
	}
	for _, dev := range d.Devices {
		in := ""
		switch {
		case dev.Room != "":
			if id, ok := known[key(classRoom, dev.Room)]; ok && seen[key(classRoom, dev.Room)] {
				in = id
			} else {
				findings = append(findings, fmt.Sprintf("device %s names a room %s that %s did not list", dev.Name, dev.Room, d.Source))
			}
		case dev.RoomName != "":
			id, several := byName(dev.RoomName)
			switch {
			case id != "":
				in = id
			case several:
				findings = append(findings, fmt.Sprintf("device %s is in %q, and more than one room is called so: it has no room until one is told apart", dev.Name, dev.RoomName))
			default: // a room of this provider's own, by the name the person gave
				e, err := entry(classRoom, "name:"+part(dev.RoomName, "room"), sw.KPlace, dev.RoomName, "home",
					map[string]string{"class": classRoom, "words": jsonOf(said(dev.RoomName))})
				if err != nil {
					return Found{}, err
				}
				roomVars(w, e)
				in = e.ID
			}
		}
		if dev.Entity == "" {
			return Found{}, fmt.Errorf("home: %s's device %q has no entity", d.Source, dev.Name)
		}
		can := append([]string(nil), dev.Can...)
		sort.Strings(can)
		e, err := entry("device", dev.UID, sw.KDevice, dev.Name, in, map[string]string{
			"class": dev.Kind, "entity": dev.Entity, "can": strings.Join(can, " "), "read": jsonOf(dev.Read),
			"levels": jsonOf(dev.Levels), "modes": jsonOf(dev.Modes), "words": jsonOf(said(append([]string{dev.Name}, dev.Words...)...))})
		if err != nil {
			return Found{}, err
		}
		if dev.Class != "" { // only when its provider says one: a home found before keeps its hash
			e.Attrs["device_class"] = dev.Class
		}
		if len(dev.Measures) > 0 { // so too
			e.Attrs["measures"] = jsonOf(dev.Measures)
		}
		h.declare(e, dev)
		for _, s := range dev.Settings {
			if s.Entity == "" {
				return Found{}, fmt.Errorf("home: %s's setting %q has no entity", d.Source, s.Name)
			}
			full := s.Name // "Intensity" of "Diffuser", or "Diffuser Intensity" itself
			if !strings.HasPrefix(strings.ToLower(s.Name), strings.ToLower(dev.Name)+" ") {
				full = dev.Name + " " + s.Name
			}
			a := map[string]string{"class": classSetting, "entity": s.Entity, "can": "value",
				"words": jsonOf(said(append([]string{full}, s.Words...)...))}
			if len(s.Options) > 0 {
				a["options"] = jsonOf(s.Options)
			}
			if s.Min != nil || s.Max != nil {
				a["bounds"] = jsonOf(Bounds{Min: s.Min, Max: s.Max, Takes: s.Takes})
			}
			se, err := entry(classSetting, s.UID, sw.KQuantity, s.Name, e.ID, a)
			if err != nil {
				return Found{}, err
			}
			if se.Vars["reach"] == nil {
				w.Declare(se.ID, "reach", sw.VOdds, nil, nil)
			}
			h.cat(se.ID, "value", s.Options)
		}
	}
	// what this source no longer lists is gone: its devices and settings; a room or a floor of its own once nothing
	// is in it
	var removed []string
	gone := func(id string) {
		e := w.Entries[id]
		removed = append(removed, e.Attrs["handle"])
		for k := range h.pend {
			if strings.HasPrefix(k, id+".") {
				delete(h.pend, k)
				delete(h.sent, k)
			}
		}
		delete(h.prov, id)
		delete(h.radar, id)
		delete(w.Where.Places, id)
		for _, o := range Occurrences {
			w.Watches.Cancel(worldOwner, o+":"+id)
		}
		delete(w.Entries, id)
	}
	holds := func(id string) bool {
		for _, e := range w.Entries {
			if e.In == id && e.Attrs["uid"] != "" {
				return true
			}
		}
		return false
	}
	for _, id := range left {
		if w.Entries[id] != nil && !holds(id) {
			gone(id)
		}
	}
	for _, class := range []string{classSetting, "device", classRoom, classFloor} {
		for _, k := range allKeys(known) {
			id := known[k]
			if seen[k] || !strings.HasPrefix(k, class+"\x00") || w.Entries[id] == nil {
				continue
			}
			if (class == classRoom || class == classFloor) && holds(id) {
				continue
			}
			gone(id)
		}
	}
	// the handles, over every discovered thing of every source; then a new entry takes its id from its handle
	findings = append(findings, h.rename()...)
	for _, id := range fresh {
		e := w.Entries[id]
		if e == nil {
			continue
		}
		nid := e.Attrs["handle"]
		for i := 2; w.Entries[nid] != nil; i++ {
			nid = fmt.Sprintf("%s~%d", e.Attrs["handle"], i)
		}
		delete(w.Entries, id)
		e.ID = nid
		w.Entries[nid] = e
		if e.Kind == sw.KPlace {
			delete(w.Where.Places, id)
			w.Where.Places[nid] = map[string]any{}
		}
		for _, o := range w.Entries {
			if o.In == id {
				o.In = nid
			}
		}
	}
	h.wire = nil
	h.wired()
	out := Found{Findings: findings, Removed: removed}
	sort.Strings(out.Removed)
	for _, id := range h.inOrder() {
		e := w.Entries[id]
		hd := e.Attrs["handle"]
		class := e.Attrs["class"]
		nm := Named{Source: e.Attrs["source"], UID: e.Attrs["uid"], Class: class, ID: id, Handle: hd}
		if p := w.Entries[e.In]; discovered(p, "") {
			nm.In = p.Attrs["handle"]
		}
		out.Names = append(out.Names, nm)
		if old, was := before[id]; !was {
			out.Added = append(out.Added, hd)
		} else if old != hd {
			out.Renamed = append(out.Renamed, [2]string{old, hd})
		}
		h.worldWatches(id) // what the world sees happen to it (climate.go)
	}
	h.gen++
	return out, nil
}

// inOrder: the discovered entries in naming order: floors, rooms, devices, settings, each by source and by its place
// in its provider's list.
func (h *Home) inOrder() []string {
	rank := func(e *sw.Entry) int {
		switch {
		case e.Attrs["class"] == classFloor:
			return 0
		case e.Attrs["class"] == classRoom:
			return 1
		case e.Kind == sw.KDevice:
			return 2
		}
		return 3
	}
	var ids []string
	for id, e := range h.W.Entries {
		if e.Attrs["uid"] != "" {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := h.W.Entries[ids[i]], h.W.Entries[ids[j]]
		if ra, rb := rank(a), rank(b); ra != rb {
			return ra < rb
		}
		if a.Attrs["source"] != b.Attrs["source"] {
			return a.Attrs["source"] < b.Attrs["source"]
		}
		if a.Attrs["order"] != b.Attrs["order"] {
			return a.Attrs["order"] < b.Attrs["order"]
		}
		return a.Attrs["uid"] < b.Attrs["uid"]
	})
	return ids
}

// rename gives every discovered thing its handle anew (a pure function of what is discovered, in naming order), and
// returns the naming's findings. The floor is in a room's handle only where the home has more than one floor.
func (h *Home) rename() []string {
	w := h.W
	var nm namer
	floors := 0
	for _, e := range w.Entries {
		if discovered(e, classFloor) {
			floors++
		}
	}
	for _, id := range h.inOrder() {
		e := w.Entries[id]
		parent := w.Entries[e.In]
		switch {
		case e.Attrs["class"] == classFloor:
			e.Attrs["handle"] = nm.floor(e.Name)
		case e.Attrs["class"] == classRoom:
			fl := ""
			if floors > 1 && discovered(parent, classFloor) {
				fl = parent.Attrs["handle"]
			}
			e.Attrs["handle"] = nm.room(e.Name, fl)
		case e.Kind == sw.KDevice:
			room, area := "", ""
			if discovered(parent, classRoom) {
				room, area = parent.Attrs["handle"], parent.Name
			}
			e.Attrs["handle"] = nm.device(e.Name, room, area, e.Attrs["class"])
		default:
			dev, devSaid := "device", ""
			if parent != nil {
				dev, devSaid = parent.Attrs["handle"], parent.Name
			}
			e.Attrs["handle"] = nm.setting(e.Name, dev, devSaid)
		}
	}
	return nm.findings
}

// cat declares id.name as a categorical over VALUES when it is not one already; with none (or one) it is an open
// value: what was last read or commanded, whatever it is (a level, a number setting).
func (h *Home) cat(id, name string, values []string) {
	v := h.W.Var(id, name)
	if v != nil && strings.Join(v.Values, "\x00") == strings.Join(values, "\x00") {
		return
	}
	if len(values) < 2 {
		if v == nil || len(v.Values) >= 2 {
			nv := h.W.Declare(id, name, sw.VCat, nil, sw.Belief{})
			nv.Values = nil
		}
		return
	}
	h.W.Declare(id, name, sw.VCat, append([]string(nil), values...), nil)
}

var playback = []string{"playing", "paused", "idle"}
var motion = []string{"open", "shut"}

// declare gives a device the variables of what it can do.
func (h *Home) declare(e *sw.Entry, d DDevice) {
	if e.Vars["reach"] == nil {
		h.W.Declare(e.ID, "reach", sw.VOdds, nil, nil)
	}
	for _, c := range d.Can {
		switch c {
		case "power":
			h.cat(e.ID, "power", onoff)
		case "motion":
			h.cat(e.ID, "motion", motion)
		case "playback":
			h.cat(e.ID, "playback", playback)
		}
	}
	for n := range d.Levels {
		h.cat(e.ID, n, nil)
	}
	for n, o := range d.Modes {
		h.cat(e.ID, n, o.Options)
	}
	// a reading of its own (a window's contact: window_open), neither a capability nor a mode: its values are what its
	// read row gives. A reading a capability or a mode declares keeps theirs.
	for _, n := range allKeys(d.Read) {
		if _, mode := d.Modes[n]; !slices.Contains(d.Can, n) && !mode {
			h.cat(e.ID, n, readValues(d.Read[n]))
		}
	}
}

// readValues: the values a read row gives, each once, in order.
func readValues(r map[string]string) []string {
	var out []string
	for _, k := range allKeys(r) {
		if v := r[k]; !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// norm: a value as it is compared: a number in its shortest form ("23.0" is "23"), a list or a record (a colour's
// three numbers) as compact JSON, anything else as it is.
func norm(v string) string {
	v = strings.TrimSpace(v)
	if z, err := strconv.ParseFloat(v, 64); err == nil {
		return strconv.FormatFloat(z, 'f', -1, 64)
	}
	if strings.HasPrefix(v, "[") || strings.HasPrefix(v, "{") {
		var x any
		if json.Unmarshal([]byte(v), &x) == nil {
			if b, err := json.Marshal(x); err == nil {
				return string(b)
			}
		}
	}
	return v
}

func open(v *sw.Var) bool { return v != nil && v.Kind == sw.VCat && len(v.Values) < 2 }

// setOpen writes an open value outright: what the device says it is set to, or what it was commanded to.
func (h *Home) setOpen(id, name, value string, s sw.Source, now float64) {
	v := h.W.Var(id, name)
	v.Values = []string{value}
	h.W.SetCat(id, name, sw.Belief{value: 1}, s, now)
	v.Unsure = false
}

// level folds an open value's reading in, through a pending command's grace (as reading does a categorical's).
func (h *Home) level(id, name, value string, s sw.Source, now float64) {
	value = norm(value)
	k := sw.Key(id, name)
	if pd := h.pend[k]; pd != nil {
		if value == pd.value && h.late(k) && now < pd.deadline {
			pd.held = value
		} else if value == pd.value && !h.late(k) {
			delete(h.pend, k)
			h.end(k, pd.value, Confirmed, now)
		} else if now < pd.deadline {
			pd.held = value
			return
		} else {
			if value == pd.value {
				h.W.Surprised("probabilistic", k, fmt.Sprintf("commanded %s, no newer reading after %.0f s", pd.value, h.P.Grace), now)
			} else {
				h.W.Surprised("probabilistic", k, fmt.Sprintf("commanded %s, reads %s after %.0f s", pd.value, value, h.P.Grace), now)
			}
			delete(h.pend, k)
			h.end(k, pd.value, Expired, now)
		}
	}
	h.setOpen(id, name, value, s, now)
}

// text: a state's or an attribute's value as words ("" none).
func text(st *HAState, from string) string {
	if from == "" {
		return st.State
	}
	switch x := st.Attributes[from].(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

// foundState folds a discovered device's or setting's state in.
func (h *Home) foundState(id string, st *HAState, now float64) {
	e := h.W.Entries[id]
	if e == nil {
		return
	}
	was, known := h.answered(id)
	ok := h.reach(id, st, now)
	h.foundReach(id, was, known, ok, now)
	if !ok {
		return
	}
	if e.Attrs["class"] == classSetting {
		if v := h.W.Var(id, "value"); open(v) {
			h.level(id, "value", st.State, src(st), now)
		} else if in(v.Values, st.State) {
			h.reading(id, "value", st.State, src(st), now)
		}
		return
	}
	hers := h.waiting(id) // a command of hers on any of it: what the reading says is her deed's, side effects too
	var read map[string]map[string]string
	json.Unmarshal([]byte(e.Attrs["read"]), &read)
	for _, name := range allKeys(read) {
		v := h.W.Var(id, name)
		if v == nil {
			continue
		}
		val, ok := read[name][st.State]
		if !ok {
			val = read[name]["*"]
		}
		if in(v.Values, val) {
			was, known := h.lastRead(id, name)
			h.reading(id, name, val, src(st), now)
			h.foundChange(id, name, val, was, known, hers, now)
		}
	}
	var levels map[string]Bounds
	json.Unmarshal([]byte(e.Attrs["levels"]), &levels)
	for _, name := range allKeys(levels) {
		if x := text(st, levels[name].From); x != "" {
			if _, err := strconv.ParseFloat(x, 64); err == nil {
				h.level(id, name, x, src(st), now)
			}
		}
	}
	var modes map[string]Options
	json.Unmarshal([]byte(e.Attrs["modes"]), &modes)
	for _, name := range allKeys(modes) {
		x := text(st, modes[name].From)
		switch v := h.W.Var(id, name); {
		case v == nil || x == "":
		case open(v) && len(modes[name].Options) < 2: // a mode with no options listed: whatever it is read as
			h.level(id, name, x, src(st), now)
		case in(modes[name].Options, x):
			h.reading(id, name, x, src(st), now)
		}
	}
}

func in(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// foundIngest routes a state to the discovered thing it is read from. → whether one took it.
func (h *Home) foundIngest(st *HAState, now float64) bool {
	x := h.wired()
	if id := x.radar[st.EntityID]; id != "" {
		h.radarReading(id, st, now)
		return true
	}
	for _, m := range x.measured[st.EntityID] { // a device's measure of its room: the room's reading (then its own state)
		c := *st
		c.State = text(st, m[2])
		r := h.P.TempR
		if m[1] == "humidity" {
			r = h.P.RhR
		}
		h.gauss(m[0], m[1], &c, r, now)
	}
	if a, ok := x.air[st.EntityID]; ok {
		r := h.P.TempR
		if a[1] == "humidity" {
			r = h.P.RhR
		}
		h.gauss(a[0], a[1], st, r, now)
		return true
	}
	if id := x.entity[st.EntityID]; id != "" {
		h.foundState(id, st, now)
		return true
	}
	return false
}

// foundTick is the discovered things' part of the boundary step: a room's presence falls while its sensor says
// nobody, and a categorical nothing can read forgets.
func (h *Home) foundTick(dt, now float64) {
	w := h.W
	vac := h.M.th("vacant_after_s", h.P.Vacate)
	rate := (h.P.OnLogit - sw.LogOdds(0.3)) / vac
	for _, id := range sortedEntries(w) {
		e := w.Entries[id]
		switch {
		case discovered(e, classRoom):
			if rd := h.radar[id]; rd != nil && !rd.on && h.feedUp {
				w.ObserveOdds(id, "presence", -rate*dt, sw.Source{Kind: "sensor", Who: "radar"}, now)
			}
			if v := e.Vars["temperature"]; v != nil {
				v.G.Predict(dt, h.P.TempQ)
			}
			if v := e.Vars["humidity"]; v != nil {
				v.G.Predict(dt, h.P.RhQ)
			}
		case isDevice(e):
			for _, n := range allKeys(e.Vars) {
				v := e.Vars[n]
				if n == "power" || v.Kind != sw.VCat || len(v.Values) < 2 { // power: the devices' common loop has it
					continue
				}
				if v.Unsure || !h.up(id) {
					w.Relax(id, n, dt, h.P.Half)
				}
			}
		}
	}
}

// foundPhrase words a discovered thing's variable for the lines her model reads.
func (h *Home) foundPhrase(e *sw.Entry, name string) (sw.Phrase, bool) {
	if name == "reach" {
		return sw.Phrase{}, false
	}
	who := h.deviceWhose(e.ID, e.Name)
	switch {
	case e.Attrs["class"] == classSetting:
		if p := h.W.Entries[e.In]; p != nil {
			who = p.Name + " " + e.Name
		}
		return sw.Phrase{Subject: who}, true
	case name == "power":
		return sw.Phrase{Subject: who}, true
	}
	n := strings.ReplaceAll(name, "_", " ")
	var levels map[string]Bounds
	json.Unmarshal([]byte(e.Attrs["levels"]), &levels)
	if _, ok := levels[name]; ok { // a level the device takes (what a set changes: target): its own setting, never a
		// reading of the place around it (the Fire, 2026-12-16: a thermostat's target, 83, was read as the room's
		// temperature, and her task set it higher for a room it took as cold)
		return sw.Phrase{Subject: who + " " + n + " setting"}, true
	}
	return sw.Phrase{Subject: who + " " + n}, true
}

// Thing is a discovered device or setting as State reads it.
type Thing struct {
	Kind string            // its kind ("setting": a setting)
	In   string            // the handle of its room (a setting: of its device), "" none
	Vars map[string]string // what each of its variables most likely is
	OK   bool              // it is read and reachable
}

// foundState is the discovered part of State: the things by handle, and the rooms' presence by handle.
func (h *Home) foundInto(s *State) {
	w := h.W
	for _, id := range h.inOrder() {
		e := w.Entries[id]
		hd := e.Attrs["handle"]
		switch {
		case e.Attrs["class"] == classFloor:
		case e.Attrs["class"] == classRoom:
			s.Presence[hd] = ""
			if e.Attrs["radar"] != "" && h.radar[id] != nil {
				s.Presence[hd] = "empty"
				if sw.P(w.Var(id, "presence").Odds) >= 0.5 {
					s.Presence[hd] = "occupied"
				}
			}
			if v, known := h.gaussKnown(id, "temperature"); known {
				c := &Climate{C: math.Round(v.G.Mean*10) / 10}
				if hv, ok := h.humidityKnown(id); ok {
					x := math.Round(hv.G.Mean)
					c.RH = &x
				}
				s.Climate[hd] = c // as a mapped room's: a room's climate is its temperature, with its humidity if read
			}
		default:
			t := Thing{Kind: e.Attrs["class"], Vars: map[string]string{}}
			if p := w.Entries[e.In]; discovered(p, "") {
				t.In = p.Attrs["handle"]
			}
			r := w.Var(id, "reach")
			t.OK = r != nil && r.Src.Kind != "prior" && sw.P(r.Odds) >= 0.5 && h.up(id)
			for _, n := range allKeys(e.Vars) {
				v := e.Vars[n]
				if n == "reach" || v.Kind != sw.VCat || v.Src.Kind == "prior" {
					continue
				}
				if top, p := v.Top(); p > 0.5 {
					t.Vars[n] = top
				}
			}
			if s.Found == nil {
				s.Found = map[string]Thing{}
			}
			s.Found[hd] = t
		}
	}
}

// joinedAttrs: what a provider that joins another's room may bring to it (its sensors), each with who brought it
// (KEY_by), so the room's own provider keeps it when it lists the room again.
var joinedAttrs = []string{"radar", "thermo", "hygro"}
