package home

import (
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

func fp(x float64) *float64 { return &x }

// house: a home of two floors as a provider finds it.
func house() Discovered {
	onoff := map[string]map[string]string{"power": {"off": "off", "*": "on"}}
	return Discovered{Source: "ha",
		Floors: []DFloor{{UID: "f0", Name: "Ground"}, {UID: "f1", Name: "Upper", Words: []string{"upstairs"}}},
		Rooms: []DRoom{
			{UID: "a1", Name: "Kitchen", Floor: "f0", Presence: "binary_sensor.kitchen_presence"},
			{UID: "a2", Name: "Living room", Floor: "f0", Presence: "binary_sensor.living_presence"},
			{UID: "a3", Name: "Bedroom", Floor: "f1", Temperature: "sensor.bedroom_temperature", Humidity: "sensor.bedroom_humidity"},
		},
		Devices: []DDevice{
			{UID: "d1", Name: "Kitchen ceiling light", Room: "a1", Kind: "light", Entity: "light.kitchen_ceiling", Can: []string{"power", "level"},
				Read: onoff, Levels: map[string]Bounds{"brightness": {Min: fp(0), Max: fp(100), From: "brightness_pct"}}},
			{UID: "d2", Name: "Counter lamp", Room: "a1", Kind: "light", Entity: "light.counter", Can: []string{"power"}, Read: onoff},
			{UID: "d3", Name: "Kitchen", Room: "a1", Kind: "switch", Entity: "switch.kitchen", Can: []string{"power"}, Read: onoff},
			{UID: "d4", Name: "Living room light", Room: "a2", Kind: "light", Entity: "light.living", Can: []string{"power"}, Read: onoff},
			{UID: "d5", Name: "Blind", Room: "a2", Kind: "shade", Entity: "cover.living_blind", Can: []string{"motion", "halt", "level"},
				Read:   map[string]map[string]string{"motion": {"open": "open", "opening": "open", "closed": "shut", "closing": "shut"}},
				Levels: map[string]Bounds{"position": {Min: fp(0), Max: fp(100), From: "current_position"}}},
			{UID: "d6", Name: "Speaker", Room: "a2", Kind: "player", Entity: "media_player.living", Can: []string{"power", "playback", "halt"},
				Read: map[string]map[string]string{"power": {"off": "off", "standby": "off", "*": "on"},
					"playback": {"playing": "playing", "paused": "paused", "*": "idle"}}},
			{UID: "d7", Name: "Thermostat", Room: "a3", Kind: "climate", Entity: "climate.bedroom", Can: []string{"power", "level", "mode"},
				Read:   map[string]map[string]string{"power": {"off": "off", "*": "on"}},
				Levels: map[string]Bounds{"temperature": {Min: fp(7), Max: fp(30), From: "temperature"}},
				Modes:  map[string]Options{"hvac_mode": {Options: []string{"off", "heat", "auto"}}, "colour": {From: "rgb"}},
				Settings: []DSetting{{UID: "s1", Name: "Thermostat Eco offset", Entity: "number.bedroom_eco", Min: fp(0), Max: fp(5)},
					{UID: "s2", Name: "Display", Entity: "select.bedroom_display", Options: []string{"dim", "bright"}}}},
			{UID: "d8", Name: "Lamp", Room: "a3", Kind: "light", Entity: "light.bedroom_lamp", Can: []string{"power"}, Read: onoff},
			{UID: "d9", Name: "Doorbell chime", Kind: "switch", Entity: "switch.chime", Can: []string{"power"}, Read: onoff},
		}}
}

// frame is a package's manifest over the frame's ports.
func frame() *sw.Manifest {
	q := func(port string) sw.LevelSpec {
		return sw.LevelSpec{From: map[string]string{"belief": port}, At: []float64{0.01, 0.99}, Names: []string{"none", "some", "all"}}
	}
	n := func(port string) sw.LevelSpec {
		return sw.LevelSpec{From: map[string]string{"belief": port}, At: []float64{0.25, 0.75}, Names: []string{"none", "one", "many"}}
	}
	return &sw.Manifest{Name: "home", Levels: map[string]sw.LevelSpec{
		"scope": {From: map[string]string{"belief": "subject_scope"}, At: []float64{0.5}, Names: []string{"no", "yes"}},
		"size":  n("subject_size"), "holds": n("subject_holds"), "can": q("subject_can"), "so": q("subject_so"),
		"reach": q("subject_reach"), "fits": q("subject_fits"), "is": q("subject_is"), "marked": q("subject_marked"),
		"presence": {From: map[string]string{"belief": "subject_presence"}, At: []float64{0.3, 0.7}, Names: []string{"vacant", "unsure", "occupied"}},
		"climate":  {From: map[string]string{"belief": "subject_climate"}, At: []float64{0.5}, Names: []string{"no", "yes"}},
	}}
}

func found(t *testing.T) *Home {
	t.Helper()
	h := New(&Map{}, DefaultParams)
	if err := h.B.Join(frame()); err != nil {
		t.Fatal(err)
	}
	return h
}

func apply(t *testing.T, h *Home, ev Event) Out {
	t.Helper()
	out, err := h.Apply(ev)
	if err != nil {
		t.Fatalf("%s: %v", ev.Kind, err)
	}
	return out
}

// atoms: the member's level atoms after its lines are applied to what it held.
type marking map[string]bool

func (m marking) take(lines []string) {
	for _, l := range lines {
		a := strings.TrimSuffix(l[1:], " 1")
		if l[0] == '+' {
			m[a] = true
		} else {
			delete(m, a)
		}
	}
}

func (m marking) has(t *testing.T, atoms ...string) {
	t.Helper()
	for _, a := range atoms {
		if want := !strings.HasPrefix(a, "!"); m[strings.TrimPrefix(a, "!")] != want {
			var all []string
			for k := range m {
				all = append(all, k)
			}
			t.Fatalf("%s: the member holds %v", a, all)
		}
	}
}

func handles(f *Found) []string {
	var out []string
	for _, n := range f.Names {
		out = append(out, n.Handle)
	}
	return out
}

func TestAHomeIsNamedAsItIsFound(t *testing.T) {
	h := found(t)
	f := apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(house())}).Found
	want := []string{"ground", "upper", "ground_kitchen", "ground_living_room", "upper_bedroom",
		"ground_kitchen_ceiling_light", "ground_kitchen_counter_lamp", "ground_kitchen_switch", "ground_living_room_light",
		"ground_living_room_blind", "ground_living_room_speaker", "upper_bedroom_thermostat", "upper_bedroom_lamp", "doorbell_chime",
		"upper_bedroom_thermostat_eco_offset", "upper_bedroom_thermostat_display"}
	if got := handles(f); !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
	if len(f.Findings) != 0 || len(f.Added) != len(want) {
		t.Fatalf("%+v", f)
	}
	// the same home again changes nothing
	hash := h.Hash()
	f = apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(house())}).Found
	if h.Hash() != hash || len(f.Added)+len(f.Removed)+len(f.Renamed) != 0 {
		t.Fatalf("a home found again changed the world: %+v", f)
	}
}

func ptr[T any](x T) *T { return &x }

func TestARenamedDeviceKeepsWhatIsKnownOfIt(t *testing.T) {
	h := found(t)
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(house())})
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st("light.counter", "on"))})
	d := house()
	d.Devices[1].Name = "Worktop lamp"                  // renamed at its provider
	d.Devices[3].Room = "a3"                            // the living room light moved upstairs
	d.Devices = append(d.Devices[:7], d.Devices[8:]...) // the bedroom lamp is gone
	d.Devices = append(d.Devices, DDevice{UID: "d10", Name: "Kitchen ceiling light", Room: "a1", Kind: "light", Entity: "light.second", Can: []string{"power"}})
	f := apply(t, h, Event{At: 3, Kind: "discovered", Home: &d}).Found
	if !reflect.DeepEqual(f.Renamed, [][2]string{{"ground_kitchen_counter_lamp", "ground_kitchen_worktop_lamp"}, {"ground_living_room_light", "upper_bedroom_living_room_light"}}) {
		t.Fatalf("renamed %v", f.Renamed)
	}
	if !reflect.DeepEqual(f.Removed, []string{"upper_bedroom_lamp"}) || !reflect.DeepEqual(f.Added, []string{"ground_kitchen_ceiling_light_2"}) {
		t.Fatalf("removed %v, added %v", f.Removed, f.Added)
	}
	if len(f.Findings) != 1 || !strings.Contains(f.Findings[0], "come to the same name") {
		t.Fatalf("%v", f.Findings)
	}
	if got := h.State().Found["ground_kitchen_worktop_lamp"]; got.Vars["power"] != "on" || !got.OK || got.In != "ground_kitchen" {
		t.Fatalf("the renamed lamp: %+v", got)
	}
	if _, still := h.State().Found["upper_bedroom_lamp"]; still {
		t.Fatal("a device its provider no longer lists is still there")
	}
}

func TestEveryKindIsReadByWhatItCanDo(t *testing.T) {
	h := found(t)
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(house())})
	for _, s := range []HAState{st("light.kitchen_ceiling", "on", "brightness_pct", 40.0), st("cover.living_blind", "closed", "current_position", 0.0),
		st("media_player.living", "playing"), st("climate.bedroom", "heat", "temperature", 21.5, "rgb", []any{10.0, 20.0, 30.0}), st("number.bedroom_eco", "2.0"),
		st("select.bedroom_display", "dim"), st("switch.chime", "unavailable")} {
		apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(s)})
	}
	got := h.State().Found
	for hd, want := range map[string]map[string]string{
		"ground_kitchen_ceiling_light":        {"power": "on", "brightness": "40"},
		"ground_living_room_blind":            {"motion": "shut", "position": "0"},
		"ground_living_room_speaker":          {"power": "on", "playback": "playing"},
		"upper_bedroom_thermostat":            {"power": "on", "temperature": "21.5", "hvac_mode": "heat", "colour": "[10,20,30]"},
		"upper_bedroom_thermostat_eco_offset": {"value": "2"},
		"upper_bedroom_thermostat_display":    {"value": "dim"},
	} {
		if !reflect.DeepEqual(got[hd].Vars, want) || !got[hd].OK {
			t.Fatalf("%s: %+v", hd, got[hd])
		}
	}
	if got["doorbell_chime"].OK || got["ground_kitchen_counter_lamp"].OK {
		t.Fatal("an unavailable device, and one never read, answer")
	}
	if l := line(h, 3, "ground_kitchen_ceiling_light.brightness"); !strings.HasPrefix(l, "Kitchen ceiling light brightness setting: 40 (sure, sensor") {
		t.Fatalf("%q", l)
	}
}

// read: every device of the house answers, off (shut, idle).
func read(t *testing.T, h *Home, at float64) {
	t.Helper()
	for e, s := range map[string]string{"light.kitchen_ceiling": "off", "light.counter": "off", "switch.kitchen": "off", "light.living": "off",
		"cover.living_blind": "closed", "media_player.living": "idle", "climate.bedroom": "off", "light.bedroom_lamp": "off", "switch.chime": "off",
		"number.bedroom_eco": "1", "select.bedroom_display": "dim"} {
		apply(t, h, Event{At: at, Kind: "ha_state", HA: ptr(st(e, s))})
	}
}

func TestTheFrameIsTheSubjectInClosedWords(t *testing.T) {
	h := found(t)
	m := marking{}
	if out := apply(t, h, Event{At: 0, Kind: "settle"}); len(out.Lines["home"]) != 0 {
		t.Fatalf("a world with no home has a frame: %v", out.Lines)
	}
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(house())})
	read(t, h, 2)
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st("light.counter", "on"))})
	m.take(apply(t, h, Event{At: 3, Kind: "settle"}).Lines["home"])
	if len(m) != 0 {
		t.Fatalf("with no subject the member holds %v", m)
	}
	// one device, by its handle
	out := apply(t, h, Event{At: 4, Kind: "focus", Member: "home", Sel: &Selection{Device: "ground_kitchen_counter_lamp"}})
	m.take(out.Lines["home"])
	if out.Subject.Scope != "device" || !reflect.DeepEqual(out.Subject.Members, []string{"ground_kitchen_counter_lamp"}) {
		t.Fatalf("%+v", out.Subject)
	}
	m.has(t, "scope(yes, device)", "scope(no, room)", "size(one)", "holds(one, light)", "holds(none, shade)", "can(all, turn_on)", "can(none, open)",
		"so(all, turn_on)", "so(none, turn_off)", "reach(all, turn_off)", "is(all, on, light)", "is(none, on, switch)", "!presence(vacant)",
		"marked(none, turn_off)", "!so(none, open)", "fits(all, turn_on)")
	// by the words it is called by, and a room's only device of a kind by the room and the kind
	for words, hd := range map[string]string{"Counter lamp": "ground_kitchen_counter_lamp", "kitchen switch": "ground_kitchen_switch",
		"upstairs bedroom thermostat": "upper_bedroom_thermostat", "thermostat eco offset": "upper_bedroom_thermostat_eco_offset"} {
		out := apply(t, h, Event{At: 4, Kind: "focus", Member: "home", Sel: &Selection{Device: words}})
		m.take(out.Lines["home"])
		if out.Subject.Name != hd {
			t.Fatalf("%q is %+v", words, out.Subject)
		}
	}
	// a name this home does not have: the subject is none, and holds nothing
	m.take(apply(t, h, Event{At: 4, Kind: "focus", Member: "home", Sel: &Selection{Device: "garage door"}}).Lines["home"])
	m.has(t, "scope(yes, none)", "size(none)", "can(none, turn_on)", "!so(none, turn_on)", "!reach(none, turn_on)")
	// a room: by kind
	m.take(apply(t, h, Event{At: 5, Kind: "focus", Member: "home", Sel: &Selection{Room: "kitchen"}}).Lines["home"])
	m.has(t, "scope(yes, room)", "size(many)", "holds(many, light)", "holds(one, switch)", "is(some, on, light)", "is(none, on, switch)",
		"can(all, turn_off)", "so(some, turn_off)", "can(none, play)")
	// a floor, narrowed to a kind, with an exception
	f := apply(t, h, Event{At: 5, Kind: "focus", Member: "home", Sel: &Selection{Floor: "ground", Kind: "light", Except: []string{"living room"}}})
	m.take(f.Lines["home"])
	if !reflect.DeepEqual(f.Subject.Members, []string{"ground_kitchen_ceiling_light", "ground_kitchen_counter_lamp"}) {
		t.Fatalf("%+v", f.Subject)
	}
	// an exception by a room's name that its only switch answers to too is the room (Nina's gate asks before a
	// selection whether a name calls one thing: Called)
	f = apply(t, h, Event{At: 5, Kind: "focus", Member: "home", Sel: &Selection{Floor: "ground", Except: []string{"kitchen"}}})
	m.take(f.Lines["home"])
	if slices.Contains(f.Subject.Members, "ground_kitchen_switch") || slices.Contains(f.Subject.Members, "ground_kitchen_counter_lamp") {
		t.Fatalf("all but the kitchen: %+v", f.Subject)
	}
	for name, want := range map[string][]string{"kitchen": {"ground_kitchen"}, "Counter lamp": {"ground_kitchen_counter_lamp"},
		"living room": {"ground_living_room"}, "garage door": nil} {
		if got := h.Called(name); !slices.Equal(got, want) {
			t.Fatalf("%q calls %v, want %v", name, got, want)
		}
	}
	// a value: whether it fits the device's own bounds
	m.take(apply(t, h, Event{At: 6, Kind: "focus", Member: "home", Sel: &Selection{Device: "upper_bedroom_thermostat"}, Var: "temperature", Value: "45"}).Lines["home"])
	m.has(t, "can(all, set)", "fits(none, set)")
	m.take(apply(t, h, Event{At: 6, Kind: "focus", Member: "home", Sel: &Selection{Device: "upper_bedroom_thermostat"}, Var: "temperature", Value: "21"}).Lines["home"])
	m.has(t, "fits(all, set)", "so(none, set)")
	m.take(apply(t, h, Event{At: 6, Kind: "focus", Member: "home", Sel: &Selection{Device: "upper_bedroom_thermostat"}, Var: "tint", Value: "red"}).Lines["home"])
	m.has(t, "can(none, set)")
	// a mode with no options listed takes what its provider takes, and is compared as it is read
	apply(t, h, Event{At: 6, Kind: "ha_state", HA: ptr(st("climate.bedroom", "off", "rgb", []any{1.0, 2.0, 3.0}))})
	m.take(apply(t, h, Event{At: 6, Kind: "focus", Member: "home", Sel: &Selection{Device: "upper_bedroom_thermostat"}, Var: "colour", Value: "[1, 2, 3]"}).Lines["home"])
	m.has(t, "can(all, set)", "fits(all, set)", "so(all, set)")
	m.take(apply(t, h, Event{At: 6, Kind: "focus", Member: "home", Sel: &Selection{Device: "upper_bedroom_thermostat"}, Var: "temperature"}).Lines["home"])
	m.has(t, "can(all, set)", "fits(none, set)") // a set with no value
	// no subject: every atom is taken back
	m.take(apply(t, h, Event{At: 7, Kind: "focus", Member: "home"}).Lines["home"])
	if len(m) != 0 {
		t.Fatalf("with no subject the member holds %v", m)
	}
}

// TestAHomeWithNothingInItStillAnswers: before anything is discovered a subject is none, and the frame says so.
func TestAHomeWithNothingInItStillAnswers(t *testing.T) {
	h := found(t)
	m := marking{}
	m.take(apply(t, h, Event{At: 1, Kind: "focus", Member: "home", Sel: &Selection{Device: "lamp"}}).Lines["home"])
	m.has(t, "scope(yes, none)", "size(none)", "can(none, turn_on)")
	m.take(apply(t, h, Event{At: 2, Kind: "focus", Member: "home"}).Lines["home"])
	if len(m) != 0 {
		t.Fatalf("with no subject the member holds %v", m)
	}
}

func TestADeedIsCarriedOutOnTheSubject(t *testing.T) {
	h := found(t)
	h.Receipts = true
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(house())})
	read(t, h, 2)
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st("light.counter", "on"))})
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st("light.living", "unavailable"))})
	apply(t, h, Event{At: 2, Kind: "settle"})
	if _, err := h.Apply(Event{At: 3, Kind: "act", Member: "home", Do: &Deed{Act: "turn_on"}}); err == nil {
		t.Fatal("a deed with no subject")
	}
	apply(t, h, Event{At: 3, Kind: "focus", Member: "home", Sel: &Selection{Floor: "ground"}})
	out := apply(t, h, Event{Seq: 7, At: 3, Kind: "act", Member: "home", Do: &Deed{Act: "turn_on", Kind: "light"}, Rule: "sweep"})
	if len(out.Orders) != 1 || out.Orders[0] != (Order{ID: "ground_kitchen_ceiling_light", Handle: "ground_kitchen_ceiling_light", Entity: "light.kitchen_ceiling", Source: "ha", Kind: "light", Act: "turn_on", Var: "power"}) {
		t.Fatalf("%+v", out.Orders)
	}
	if !reflect.DeepEqual(out.Left, []Left{{Handle: "ground_kitchen_counter_lamp", Why: "already"}, {Handle: "ground_living_room_light", Why: "unreachable"}}) {
		t.Fatalf("%+v", out.Left)
	}
	if got := line(h, 3, "ground_kitchen_ceiling_light.power"); !strings.Contains(got, "on (likely, commanded, not yet confirmed") {
		t.Fatalf("%q", got)
	}
	// obeyed: a receipt; a level set and never read back: a surprise
	out = apply(t, h, Event{At: 5, Kind: "ha_state", HA: &HAState{EntityID: "light.kitchen_ceiling", State: "on", Updated: 4}})
	if len(out.Receipts) != 1 || out.Receipts[0].End != Confirmed || out.Receipts[0].Seq != 7 {
		t.Fatalf("%+v", out.Receipts)
	}
	apply(t, h, Event{At: 6, Kind: "focus", Member: "home", Sel: &Selection{Device: "ground_living_room_blind"}, Var: "position", Value: "30"})
	out = apply(t, h, Event{Seq: 8, At: 6, Kind: "act", Member: "home", Do: &Deed{Act: "set"}})
	if len(out.Orders) != 1 || out.Orders[0].What != "position" || out.Orders[0].Value != "30" {
		t.Fatalf("%+v", out.Orders)
	}
	if got := h.State().Found["ground_living_room_blind"].Vars["position"]; got != "30" {
		t.Fatalf("the position is believed %q", got)
	}
	out = apply(t, h, Event{At: 6 + DefaultParams.Grace + 1, Kind: "settle"})
	if len(out.Surprises) != 1 || !strings.Contains(out.Surprises[0].Why, "commanded 30, no reading") || len(out.Receipts) != 1 || out.Receipts[0].End != Expired {
		t.Fatalf("%+v %+v", out.Surprises, out.Receipts)
	}
	// what cannot take the act, and a value that does not fit, are left
	apply(t, h, Event{At: 30, Kind: "focus", Member: "home", Sel: &Selection{Room: "ground_living_room"}, Var: "position", Value: "130"})
	out = apply(t, h, Event{At: 30, Kind: "act", Member: "home", Do: &Deed{Act: "set"}})
	if len(out.Orders) != 0 || !reflect.DeepEqual(out.Left, []Left{{Handle: "ground_living_room_light", Why: "cannot"}, {Handle: "ground_living_room_blind", Why: "unfit"}, {Handle: "ground_living_room_speaker", Why: "cannot"}}) {
		t.Fatalf("%+v %+v", out.Orders, out.Left)
	}
}

func TestAVacatedRoomOccursAndItsMarkIsKept(t *testing.T) {
	h := found(t)
	m := marking{}
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(house())})
	read(t, h, 2)
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st("light.kitchen_ceiling", "on"))})
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st("binary_sensor.kitchen_presence", "on"))})
	// the light was read off, and is read on with no command of hers: someone turned it on (the room's presence has
	// no reading before this one: its starting point, no occurrence)
	if out := apply(t, h, Event{At: 3, Kind: "settle"}); len(out.Occurred) != 1 || out.Occurred[0].What != "turned_on" || out.Occurred[0].Subject.Device != "ground_kitchen_ceiling_light" {
		t.Fatalf("%+v", out.Occurred)
	}
	apply(t, h, Event{At: 10, Kind: "ha_state", HA: ptr(st("binary_sensor.kitchen_presence", "off"))})
	var occ []Occurrence
	for at := 20.0; at < 10+2*DefaultParams.Vacate; at += 30 {
		apply(t, h, Event{At: at, Kind: "ha_state", HA: ptr(st("light.kitchen_ceiling", "on"))}) // the light keeps answering
		occ = append(occ, apply(t, h, Event{At: at, Kind: "settle"}).Occurred...)
	}
	if len(occ) != 1 || occ[0].What != "vacated" || occ[0].Subject.Room != "ground_kitchen" || occ[0].At < 10+DefaultParams.Vacate {
		t.Fatalf("%+v", occ)
	}
	// the host brings the occurrence to the rules with its subject; the deed marks what it turned off
	m.take(apply(t, h, Event{At: 2000, Kind: "focus", Member: "home", Sel: &occ[0].Subject}).Lines["home"])
	m.has(t, "scope(yes, room)", "presence(vacant)", "is(some, on, light)", "marked(none, turn_off)")
	out := apply(t, h, Event{At: 2000, Kind: "act", Member: "home", Do: &Deed{Act: "turn_off", Kind: "light", Mark: "turn_off"}, Rule: "vacant_off"})
	if len(out.Orders) != 1 || out.Orders[0].Handle != "ground_kitchen_ceiling_light" {
		t.Fatalf("%+v", out.Orders)
	}
	apply(t, h, Event{At: 2002, Kind: "ha_state", HA: ptr(st("light.kitchen_ceiling", "off"))})
	// someone comes back: an occurrence; the frame says some are marked; the deed is narrowed to them
	apply(t, h, Event{At: 2100, Kind: "ha_state", HA: ptr(st("binary_sensor.kitchen_presence", "on"))})
	settled := apply(t, h, Event{At: 2101, Kind: "settle"})
	m.take(settled.Lines["home"]) // a settle brings the subject's frame up to date too
	back := settled.Occurred
	if len(back) != 1 || back[0].What != "entered" {
		t.Fatalf("%+v", back)
	}
	m.take(apply(t, h, Event{At: 2101, Kind: "focus", Member: "home", Sel: &back[0].Subject}).Lines["home"])
	m.has(t, "presence(occupied)", "marked(some, turn_off)", "is(none, on, light)")
	out = apply(t, h, Event{At: 2101, Kind: "act", Member: "home", Do: &Deed{Act: "turn_on", Only: "turn_off", Unmark: "turn_off"}, Rule: "welcome"})
	if len(out.Orders) != 1 || out.Orders[0].Handle != "ground_kitchen_ceiling_light" {
		t.Fatalf("%+v %+v", out.Orders, out.Left)
	}
	m.take(apply(t, h, Event{At: 2101, Kind: "focus", Member: "home", Sel: &back[0].Subject}).Lines["home"])
	m.has(t, "marked(none, turn_off)")
}

// foundDay: a day of a discovered home, as events.
func foundDay() []Event {
	d2 := house()
	d2.Devices[1].Name = "Worktop lamp"
	d2.Devices = d2.Devices[:8]
	evs := []Event{{At: 1, Kind: "discovered", Home: ptr(house())}}
	for i, e := range []string{"light.kitchen_ceiling", "light.counter", "light.living", "cover.living_blind", "climate.bedroom", "number.bedroom_eco"} {
		evs = append(evs, Event{At: 2, Kind: "ha_state", HA: ptr(st(e, []string{"on", "off", "on", "closed", "heat", "1"}[i]))})
	}
	evs = append(evs,
		Event{At: 2, Kind: "ha_state", HA: ptr(st("binary_sensor.kitchen_presence", "on"))},
		Event{At: 3, Kind: "settle"},
		Event{At: 4, Kind: "focus", Member: "home", Sel: &Selection{Room: "kitchen"}},
		Event{Seq: 3, At: 4, Kind: "act", Member: "home", Do: &Deed{Act: "turn_off", Kind: "light", Mark: "turn_off"}, Rule: "r"},
		Event{At: 5, Kind: "ha_state", HA: ptr(st("light.kitchen_ceiling", "off"))},
		Event{At: 6, Kind: "settle"},
		Event{At: 7, Kind: "focus", Member: "home", Sel: &Selection{Device: "upper_bedroom_thermostat"}, Var: "temperature", Value: "20"},
		Event{Seq: 4, At: 7, Kind: "act", Member: "home", Do: &Deed{Act: "set"}},
		Event{At: 8, Kind: "ha_state", HA: ptr(st("binary_sensor.kitchen_presence", "off"))},
		Event{At: 9, Kind: "ha_state", HA: ptr(st("sensor.bedroom_temperature", "21"))},
		Event{At: 9, Kind: "ha_state", HA: ptr(st("sensor.bedroom_humidity", "50"))},
		Event{At: 10, Kind: "settle"},
		Event{At: 12, Kind: "ha_state", HA: ptr(st("light.counter", "on"))}, // by hand: said at the next settle
		Event{At: 300, Kind: "ha_state", HA: ptr(st("sensor.bedroom_temperature", "20.5"))},
		Event{At: 300, Kind: "settle"},
		Event{At: 600, Kind: "ha_state", HA: ptr(st("sensor.bedroom_temperature", "20"))},
		Event{At: 600, Kind: "settle"},
		Event{At: 900, Kind: "ha_state", HA: ptr(st("sensor.bedroom_temperature", "19.5"))},
		Event{At: 900, Kind: "settle"},
		Event{At: 1200, Kind: "ha_state", HA: ptr(st("sensor.bedroom_temperature", "19"))},
		Event{At: 1200, Kind: "settle"},
		Event{At: 1500, Kind: "ha_state", HA: ptr(st("sensor.bedroom_temperature", "18.4"))},
		Event{At: 1500, Kind: "settle"},
		Event{At: 1800, Kind: "ha_state", HA: ptr(st("sensor.bedroom_temperature", "17.9"))},
		Event{At: 1800, Kind: "settle"}, // the room's belief wanders between settles: a reading is weighed against it

		Event{At: 31, Kind: "discovered", Home: &d2},
		Event{At: 32, Kind: "focus", Member: "home", Sel: &Selection{Home: true, Kind: "light"}},
		Event{At: 2200, Kind: "settle"},
		Event{At: 2201, Kind: "focus", Member: "home"},
		Event{At: 2202, Kind: "settle"})
	return evs
}

// TestAFoundHomeReplaysAndRestores: the same events give the same world, and a snapshot at any point continues it.
func TestAFoundHomeReplaysAndRestores(t *testing.T) {
	evs := foundDay()
	var hashes []string
	var outs []Out
	h := found(t)
	for _, ev := range evs {
		outs = append(outs, apply(t, h, ev))
		hashes = append(hashes, h.Hash())
	}
	var said []string
	for _, o := range outs {
		for _, x := range o.Occurred {
			said = append(said, x.What+" "+x.Subject.Room+x.Subject.Device)
		}
	}
	if want := []string{"turned_on ground_kitchen_counter_lamp", "vacated ground_kitchen", "got_cold upper_bedroom"}; !reflect.DeepEqual(said, want) {
		t.Fatalf("the day says %q, not %q", said, want)
	}
	for cut := 0; cut <= len(evs); cut++ {
		a := found(t)
		for _, ev := range evs[:cut] {
			apply(t, a, ev)
		}
		snap, err := a.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		r := found(t)
		if err := r.Restore(snap); err != nil {
			t.Fatalf("cut %d: %v", cut, err)
		}
		for i := cut; i < len(evs); i++ {
			out := apply(t, r, evs[i])
			if r.Hash() != hashes[i] {
				t.Fatalf("cut %d: after event %d (%s) the restored world differs", cut, i, evs[i].Kind)
			}
			if !reflect.DeepEqual(out, outs[i]) {
				t.Fatalf("cut %d: event %d's output differs:\n%+v\n%+v", cut, i, out, outs[i])
			}
		}
	}
}

// A level that takes few values is ordered, predicted and read back at the one nearest the value asked (met on a
// running Home Assistant: a fan of two speeds asked 51 % went to its nearest speed, and the world, which had
// predicted 51, was surprised by a device that had obeyed).
func TestALevelOfFewValuesIsOrderedAtItsNearest(t *testing.T) {
	two := Bounds{Min: fp(0), Max: fp(100), Takes: []float64{0, 50, 100}}
	three := Bounds{Min: fp(0), Max: fp(100), Takes: []float64{0, 33, 66, 100}} // Home Assistant's own rounding
	for _, c := range []struct {
		b        Bounds
		in, want string
	}{
		{two, "51", "50"},
		{two, "75", "100"}, // of two equally near, the greater
		{three, "40", "33"},
		{three, "90", "100"},
		{Bounds{Min: fp(16), Max: fp(30), Takes: []float64{22, 22.5, 23}}, "22.3", "22.5"},
		{Bounds{Min: fp(0), Max: fp(100)}, "51", "51"}, // any value: as asked
		{two, "130", "130"}, // out of its bounds: fits' to refuse
		{two, "half", "half"},
	} {
		if got := stepped(c.b, c.in); got != c.want {
			t.Errorf("%+v %s: %s, want %s", c.b, c.in, got, c.want)
		}
	}
	h := found(t)
	h.Receipts = true
	home := house()
	home.Devices = append(home.Devices, DDevice{UID: "dfan", Name: "Fan", Room: "a3", Kind: "fan", Entity: "fan.bedroom", Can: []string{"power", "level"},
		Read: map[string]map[string]string{"power": {"off": "off", "*": "on"}}, Levels: map[string]Bounds{"percentage": {Min: fp(0), Max: fp(100), Takes: []float64{0, 50, 100}, From: "percentage"}}})
	apply(t, h, Event{At: 1, Kind: "discovered", Home: &home})
	read(t, h, 2)
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: &HAState{EntityID: "fan.bedroom", State: "on", Attributes: map[string]any{"percentage": 100.0}}})
	apply(t, h, Event{At: 2, Kind: "settle"})
	apply(t, h, Event{At: 3, Kind: "focus", Member: "home", Sel: &Selection{Device: "upper_bedroom_fan"}, Var: "percentage", Value: "51"})
	out := apply(t, h, Event{Seq: 5, At: 3, Kind: "act", Member: "home", Do: &Deed{Act: "set"}})
	if len(out.Orders) != 1 || out.Orders[0].Value != "50" {
		t.Fatalf("%+v %+v", out.Orders, out.Left)
	}
	out = apply(t, h, Event{At: 5, Kind: "ha_state", HA: &HAState{EntityID: "fan.bedroom", State: "on", Attributes: map[string]any{"percentage": 50.0}, Updated: 4}})
	if len(out.Receipts) != 1 || out.Receipts[0].End != Confirmed || len(out.Surprises) != 0 {
		t.Fatalf("%+v %+v", out.Receipts, out.Surprises)
	}
	// asked again, at a value of the same step: it is already so
	apply(t, h, Event{At: 6, Kind: "focus", Member: "home", Sel: &Selection{Device: "upper_bedroom_fan"}, Var: "percentage", Value: "60"})
	out = apply(t, h, Event{At: 6, Kind: "act", Member: "home", Do: &Deed{Act: "set"}})
	if len(out.Orders) != 0 || !reflect.DeepEqual(out.Left, []Left{{Handle: "upper_bedroom_fan", Why: "already"}}) {
		t.Fatalf("%+v %+v", out.Orders, out.Left)
	}
}

// A discovered room's thermometer and hygrometer are the room's readings: in the state, in the frame of a subject
// there, and the world says when the room got cold, warm or humid (once per crossing, the threshold's band its
// hysteresis). A room with no reading has no such watch; a rediscovery without it takes the watch off.
func TestADiscoveredRoomHasItsClimate(t *testing.T) {
	if l, m := (&Map{Thresholds: map[string]json.RawMessage{"room_cold_c": json.RawMessage("[19, 20]")}}).band("room_cold_c", 19, 0.5); l != 19.5 || m != 0.5 {
		t.Fatalf("a band [19, 20] is %v ± %v", l, m)
	}
	if l, m := (&Map{}).band("humid_pct", 65, 3); l != 65 || m != 3 {
		t.Fatalf("no band: %v ± %v", l, m)
	}
	h := found(t)
	fm := marking{}
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(house())})
	var slots []string
	for _, w := range h.W.Watches.Of(worldOwner) {
		if strings.HasPrefix(w.Slot, "got_") {
			slots = append(slots, w.Slot)
		}
	}
	if want := []string{"got_cold:upper_bedroom", "got_humid:upper_bedroom", "got_warm:upper_bedroom"}; !reflect.DeepEqual(slots, want) {
		t.Fatalf("the climate watches are %v", slots)
	}
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st("sensor.bedroom_temperature", "21"))})
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st("sensor.bedroom_humidity", "50"))})
	apply(t, h, Event{At: 3, Kind: "settle"})
	if c := h.State().Climate["upper_bedroom"]; c == nil || c.C != 21 || c.RH == nil || *c.RH != 50 {
		t.Fatalf("the bedroom's climate is %+v", c)
	}
	if _, ok := h.State().Climate["ground_kitchen"]; ok {
		t.Fatal("the kitchen has no thermometer")
	}
	// a subject in the room: its frame says how the room is
	fm.take(apply(t, h, Event{At: 3, Kind: "focus", Member: "home", Sel: &Selection{Device: "upper_bedroom_thermostat"}}).Lines["home"])
	fm.has(t, "climate(no, cold)", "climate(no, warm)", "climate(no, humid)")
	fm.take(apply(t, h, Event{At: 3, Kind: "focus", Member: "home"}).Lines["home"])
	// it cools by a quarter of a degree every five minutes, then warms again, then cools again; the air gets damp
	var occ []Occurrence
	at := 3.0
	step := func(temp, rh float64) {
		at += 300
		apply(t, h, Event{At: at, Kind: "ha_state", HA: ptr(st("sensor.bedroom_temperature", strconv.FormatFloat(temp, 'f', -1, 64)))})
		apply(t, h, Event{At: at, Kind: "ha_state", HA: ptr(st("sensor.bedroom_humidity", strconv.FormatFloat(rh, 'f', -1, 64)))})
		occ = append(occ, apply(t, h, Event{At: at, Kind: "settle"}).Occurred...)
	}
	for x := 20.75; x >= 18; x -= 0.25 {
		step(x, 50)
	}
	if len(occ) != 1 || occ[0].What != "got_cold" || occ[0].Subject.Room != "upper_bedroom" {
		t.Fatalf("cooling to 18: %+v", occ)
	}
	fm.take(apply(t, h, Event{At: at, Kind: "focus", Member: "home", Sel: &Selection{Floor: "upper"}}).Lines["home"])
	fm.has(t, "climate(yes, cold)", "climate(no, humid)")
	fm.take(apply(t, h, Event{At: at, Kind: "focus", Member: "home"}).Lines["home"])
	occ = nil
	for _, x := range []float64{18.25, 18.5, 18.75, 19, 19.25, 19} { // inside the band: still cold, said once
		step(x, 50)
	}
	if len(occ) != 0 {
		t.Fatalf("inside the band: %+v", occ)
	}
	for _, x := range []float64{19.25, 19.5, 19.75, 20, 19.75, 19.5, 19.25, 19, 18.75, 18.5, 18.25} { // out of it, and back
		step(x, 50)
	}
	if len(occ) != 1 || occ[0].What != "got_cold" {
		t.Fatalf("warmed past the band and cooled again: %+v", occ)
	}
	occ = nil
	for rh := 52.0; rh <= 74; rh += 2 {
		step(18.25, rh)
	}
	if len(occ) != 1 || occ[0].What != "got_humid" || occ[0].Subject.Room != "upper_bedroom" {
		t.Fatalf("damp: %+v", occ)
	}
	// the provider no longer lists the bedroom's thermometer: its temperature watches go, the humidity's stays
	d := house()
	d.Rooms[2].Temperature = ""
	apply(t, h, Event{At: at + 1, Kind: "discovered", Home: &d})
	slots = nil
	for _, w := range h.W.Watches.Of(worldOwner) {
		if strings.HasPrefix(w.Slot, "got_") {
			slots = append(slots, w.Slot)
		}
	}
	if !reflect.DeepEqual(slots, []string{"got_humid:upper_bedroom"}) {
		t.Fatalf("after the thermometer went: %v", slots)
	}
	apply(t, h, Event{At: at + 2, Kind: "ha_state", HA: ptr(st("sensor.bedroom_temperature", "30"))}) // no longer read
	if c := h.State().Climate["upper_bedroom"]; c == nil || c.C == 30 {
		t.Fatalf("a thermometer no longer listed is read: %+v", c)
	}
}

// Someone else's change to a device is an occurrence, with the device as its subject; a change she ordered is a
// receipt, not an occurrence; so is nothing about a device she ordered and that did not move, nor the first reading,
// nor one after the device was away. A device that stops answering, and answers again, is one too.
func TestSomeoneElsesChangeIsAnOccurrence(t *testing.T) {
	h := found(t)
	h.Receipts = true
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(house())})
	read(t, h, 2)
	said := func(at float64) []string {
		var out []string
		for _, o := range apply(t, h, Event{At: at, Kind: "settle"}).Occurred {
			out = append(out, o.What+" "+o.Subject.Device+o.Subject.Room)
		}
		return out
	}
	if got := said(3); got != nil {
		t.Fatalf("the first readings: %q", got)
	}
	apply(t, h, Event{At: 4, Kind: "ha_state", HA: ptr(st("light.living", "on"))})
	apply(t, h, Event{At: 4, Kind: "ha_state", HA: ptr(st("cover.living_blind", "opening"))})
	apply(t, h, Event{At: 4, Kind: "ha_state", HA: ptr(st("media_player.living", "playing"))})
	apply(t, h, Event{At: 4, Kind: "ha_state", HA: ptr(st("light.living", "on"))}) // the same again: nothing new
	if got, want := said(5), []string{"turned_on ground_living_room_light", "opened ground_living_room_blind", "played ground_living_room_speaker"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("by hand: %q", got)
	}
	// hers: the counter lamp on, read back
	apply(t, h, Event{At: 6, Kind: "focus", Member: "home", Sel: &Selection{Device: "ground_kitchen_counter_lamp"}})
	apply(t, h, Event{Seq: 1, At: 6, Kind: "act", Member: "home", Do: &Deed{Act: "turn_on"}, Rule: "go"})
	apply(t, h, Event{At: 7, Kind: "ha_state", HA: &HAState{EntityID: "light.counter", State: "on", Updated: 7}})
	if got := said(8); got != nil {
		t.Fatalf("her own deed, read back: %q", got)
	}
	// hers, with a side effect: the speaker, off, told to play, is read playing and on (its power was not ordered)
	apply(t, h, Event{At: 8, Kind: "ha_state", HA: ptr(st("media_player.living", "off"))})
	said(8)
	apply(t, h, Event{At: 8, Kind: "focus", Member: "home", Sel: &Selection{Device: "ground_living_room_speaker"}})
	apply(t, h, Event{Seq: 9, At: 8, Kind: "act", Member: "home", Do: &Deed{Act: "play"}, Rule: "go"})
	apply(t, h, Event{At: 8, Kind: "focus", Member: "home"})
	apply(t, h, Event{At: 8.5, Kind: "ha_state", HA: &HAState{EntityID: "media_player.living", State: "playing", Updated: 8.5}})
	if got := said(8.5); got != nil {
		t.Fatalf("her deed's side effect: %q", got)
	}
	// hers, and the lamp does not move: past the grace, unsure; the next reading says nothing of a change
	apply(t, h, Event{At: 9, Kind: "focus", Member: "home", Sel: &Selection{Device: "upper_bedroom_lamp"}})
	apply(t, h, Event{Seq: 2, At: 9, Kind: "act", Member: "home", Do: &Deed{Act: "turn_on"}, Rule: "go"})
	apply(t, h, Event{At: 9, Kind: "focus", Member: "home"})
	said(9 + DefaultParams.Grace + 1)
	apply(t, h, Event{At: 30, Kind: "ha_state", HA: ptr(st("light.bedroom_lamp", "off"))})
	if got := said(31); got != nil {
		t.Fatalf("after her unconfirmed command: %q", got)
	}
	apply(t, h, Event{At: 32, Kind: "ha_state", HA: ptr(st("light.bedroom_lamp", "on"))}) // now someone turns it on
	if got := said(33); !reflect.DeepEqual(got, []string{"turned_on upper_bedroom_lamp"}) {
		t.Fatalf("by hand after: %q", got)
	}
	// away and back, changed meanwhile: lost, back, and no guess at what happened while it was away
	apply(t, h, Event{At: 40, Kind: "ha_state", HA: ptr(st("light.bedroom_lamp", "unavailable"))})
	if got := said(41); !reflect.DeepEqual(got, []string{"lost upper_bedroom_lamp"}) {
		t.Fatalf("unavailable: %q", got)
	}
	apply(t, h, Event{At: 50, Kind: "ha_state", HA: ptr(st("light.bedroom_lamp", "off"))})
	if got := said(51); !reflect.DeepEqual(got, []string{"back upper_bedroom_lamp"}) {
		t.Fatalf("back: %q", got)
	}
	// an occurrence's subject is a subject like any: its frame
	fm := marking{}
	fm.take(apply(t, h, Event{At: 52, Kind: "focus", Member: "home", Sel: &Selection{Device: "ground_living_room_speaker"}}).Lines["home"])
	fm.has(t, "scope(yes, device)", "is(all, playing, player)")
}

// A selection resolved names its devices with their entities and their provider's device classes (her host declares
// each one's kind by them), and sets no member's focus. Two unrelated kinds in one room: the kitchen's lights and its
// dehumidifier. CONTROLS: what the selection leaves out (a kind, an exception) is not named; a device with no device
// class has none.
func TestASelectionIsResolvedWithEachDevicesClass(t *testing.T) {
	h := found(t)
	d := house()
	d.Devices = append(d.Devices, DDevice{UID: "d10", Name: "Dryer", Room: "a1", Kind: "dehumidifier",
		Entity: "humidifier.kitchen_dryer", Class: "dehumidifier", Can: []string{"power"},
		Read: map[string]map[string]string{"power": {"off": "off", "*": "on"}}})
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(d)})
	got := h.Resolve(Selection{Room: "kitchen"})
	want := []Selected{{Handle: "ground_kitchen_ceiling_light", Entity: "light.kitchen_ceiling", DeviceClass: "", Kind: "light"}, {Handle: "ground_kitchen_counter_lamp", Entity: "light.counter", DeviceClass: "", Kind: "light"},
		{Handle: "ground_kitchen_switch", Entity: "switch.kitchen", DeviceClass: "", Kind: "switch"}, {Handle: "ground_kitchen_dryer", Entity: "humidifier.kitchen_dryer", DeviceClass: "dehumidifier", Kind: "dehumidifier"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("kitchen: %+v", got)
	}
	if h.focus != nil {
		t.Errorf("CONTROL: resolving set a focus: %+v", h.focus)
	}
	if got := h.Resolve(Selection{Room: "kitchen", Kind: "dehumidifier"}); len(got) != 1 || got[0].DeviceClass != "dehumidifier" {
		t.Errorf("CONTROL: the kitchen's dehumidifiers: %+v", got)
	}
	if got := h.Resolve(Selection{Room: "kitchen", Except: []string{"dryer"}}); len(got) != 3 {
		t.Errorf("CONTROL: all but the dryer: %+v", got)
	}
}

// TestASirenAndAnAlarmAreKindsOfTheirOwn: Home Assistant's siren and alarm_control_panel are kinds the frame says
// (the person's "the siren", "the alarm"), each with acts of its own: a siren is sounded and silenced, an alarm armed
// and disarmed (armed in any way is on, disarmed off), and nothing else reaches either. CONTROL: a room's turn_off
// reaches its lamp, never its alarm or its siren; sound and arm reach no lamp; a disarmed alarm is not on.
func TestASirenAndAnAlarmAreKindsOfTheirOwn(t *testing.T) {
	h := found(t)
	m := marking{}
	armed := map[string]map[string]string{"power": {"disarmed": "off", "*": "on"}}
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(Discovered{Source: "ha",
		Rooms: []DRoom{{UID: "a1", Name: "Hall"}},
		Devices: []DDevice{
			{UID: "s1", Name: "Hall siren", Room: "a1", Kind: "siren", Entity: "siren.hall", Can: []string{"power"},
				Read: map[string]map[string]string{"power": {"off": "off", "*": "on"}}},
			{UID: "p1", Name: "House alarm", Room: "a1", Kind: "alarm", Entity: "alarm_control_panel.house", Can: []string{"power"}, Read: armed},
			{UID: "l1", Name: "Hall lamp", Room: "a1", Kind: "light", Entity: "light.hall", Can: []string{"power"},
				Read: map[string]map[string]string{"power": {"off": "off", "*": "on"}}},
		}})})
	for e, s := range map[string]string{"siren.hall": "off", "alarm_control_panel.house": "armed_away", "light.hall": "on"} {
		apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st(e, s))})
	}
	m.take(apply(t, h, Event{At: 3, Kind: "focus", Member: "home", Sel: &Selection{Room: "hall"}}).Lines["home"])
	m.has(t, "holds(one, siren)", "holds(one, alarm)", "holds(one, light)", "is(all, on, alarm)", "is(none, on, siren)",
		"can(some, turn_off)", "can(some, disarm)", "can(some, sound)")
	m.take(apply(t, h, Event{At: 3, Kind: "focus", Member: "home", Sel: &Selection{Room: "hall", Kind: "alarm"}}).Lines["home"])
	m.has(t, "size(one)", "can(all, disarm)", "can(all, arm)", "so(all, arm)", "so(none, disarm)", "can(none, turn_off)", "can(none, turn_on)",
		"can(none, sound)")
	m.take(apply(t, h, Event{At: 3, Kind: "focus", Member: "home", Sel: &Selection{Room: "hall", Kind: "siren"}}).Lines["home"])
	m.has(t, "size(one)", "can(all, sound)", "can(none, turn_on)", "can(none, arm)")
	m.take(apply(t, h, Event{At: 3, Kind: "focus", Member: "home", Sel: &Selection{Room: "hall", Kind: "light"}}).Lines["home"])
	m.has(t, "can(all, turn_off)", "can(none, sound)", "can(none, disarm)")
	apply(t, h, Event{At: 4, Kind: "ha_state", HA: ptr(st("alarm_control_panel.house", "disarmed"))})
	m.take(apply(t, h, Event{At: 5, Kind: "focus", Member: "home", Sel: &Selection{Room: "hall"}}).Lines["home"])
	m.has(t, "is(none, on, alarm)")
}

// TestARoomsEverythingOffNeverDisarmsItsAlarm: an order for a whole room is carried on every device that takes it, and
// an alarm and a siren take only their own acts. CONTROL: the lamp beside them is turned off.
func TestARoomsEverythingOffNeverDisarmsItsAlarm(t *testing.T) {
	h := found(t)
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(Discovered{Source: "ha",
		Rooms: []DRoom{{UID: "a1", Name: "Hall"}},
		Devices: []DDevice{
			{UID: "s1", Name: "Hall siren", Room: "a1", Kind: "siren", Entity: "siren.hall", Can: []string{"power"},
				Read: map[string]map[string]string{"power": {"off": "off", "*": "on"}}},
			{UID: "p1", Name: "House alarm", Room: "a1", Kind: "alarm", Entity: "alarm_control_panel.house", Can: []string{"power"},
				Read: map[string]map[string]string{"power": {"disarmed": "off", "*": "on"}}},
			{UID: "l1", Name: "Hall lamp", Room: "a1", Kind: "light", Entity: "light.hall", Can: []string{"power"},
				Read: map[string]map[string]string{"power": {"off": "off", "*": "on"}}},
		}})})
	for e, s := range map[string]string{"siren.hall": "on", "alarm_control_panel.house": "armed_away", "light.hall": "on"} {
		apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st(e, s))})
	}
	apply(t, h, Event{At: 3, Kind: "focus", Member: "home", Sel: &Selection{Room: "hall"}})
	out := apply(t, h, Event{At: 4, Kind: "act", Member: "home", Rule: "off", Do: &Deed{Act: "turn_off"}})
	var on []string
	for _, o := range out.Orders {
		on = append(on, o.Entity)
	}
	if !slices.Equal(on, []string{"light.hall"}) {
		t.Fatalf("a room's turn_off went to %v, want the lamp alone", on)
	}
}

// A DEVICE'S LEVEL IS ITS SETTING, NEVER THE ROOM'S READING (the Fire, 2026-12-16: a thermostat's target, 83, was
// read as "Living room heating temperature: 83 (sure, sensor)", and her task, taking the room as cold, set it to 85).
// A level a device takes is worded as that device's setting. CONTROL: the room's own thermometer, in the same room,
// is still the room's temperature, at its own value, untouched by the thermostat's target.
func TestADevicesLevelIsItsSetting(t *testing.T) {
	h := found(t)
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(house())})
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st("climate.bedroom", "heat", "temperature", 28.0))})
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st("sensor.bedroom_temperature", "17.0"))})
	l := line(h, 3, "upper_bedroom_thermostat.temperature")
	if !strings.HasPrefix(l, "Thermostat temperature setting: 28 (sure") {
		t.Errorf("the thermostat's target: %q", l)
	}
	v, known := h.gaussKnown("upper_bedroom", "temperature")
	if !known || math.Abs(v.G.Mean-17) > 0.5 {
		t.Errorf("CONTROL: the bedroom's thermometer: %+v (known %v), want 17, not the thermostat's 28", v, known)
	}
}

// A DEVICE'S MEASURE OF ITS ROOM IS THE ROOM'S READING WHERE IT HAS NO SENSOR OF ITS OWN (the Fire, 2026-12-16: the
// living room had a thermostat and no thermometer; comfort said "no thermometer", and her task went to the setting).
// A thermostat that measures its room (Home Assistant's current_temperature, declared by its provider as Measures)
// gives the room its temperature, and comfort knows whether it is cold there. Its setting stays its setting: the
// room is 18, not the 28 it is set to. CONTROL: the bedroom has a thermometer of its own, and it wins: the bedroom's
// thermostat measuring 23 leaves it at the thermometer's 17. And a room with neither stays unread.
func TestADevicesMeasureIsItsRoomsReadingWhereItHasNoSensor(t *testing.T) {
	h := found(t)
	d := house()
	for i, dev := range d.Devices {
		if dev.Entity == "climate.bedroom" {
			d.Devices[i].Measures = map[string]string{"temperature": "current_temperature"}
		}
	}
	d.Devices = append(d.Devices, DDevice{UID: "d20", Name: "Heating", Room: "a2", Kind: "climate", Entity: "climate.living",
		Can: []string{"power", "level"}, Read: map[string]map[string]string{"power": {"off": "off", "*": "on"}},
		Levels:   map[string]Bounds{"temperature": {Min: fp(7), Max: fp(30), From: "temperature"}},
		Measures: map[string]string{"temperature": "current_temperature"}})
	apply(t, h, Event{At: 1, Kind: "discovered", Home: &d})
	if _, known := h.gaussKnown("ground_kitchen", "temperature"); known {
		t.Fatal("CONTROL: a room with no thermometer and no thermostat has a temperature before any reading")
	}
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st("climate.living", "heat", "temperature", 28.0, "current_temperature", 18.0))})
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st("climate.bedroom", "heat", "temperature", 21.5, "current_temperature", 23.0))})
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st("sensor.bedroom_temperature", "17.0"))})
	v, known := h.gaussKnown("ground_living_room", "temperature")
	if !known || math.Abs(v.G.Mean-18) > 0.5 {
		t.Fatalf("the living room by its thermostat's measure: %+v (known %v), want 18", v, known)
	}
	if _, ok := h.climate("ground_living_room", "cold"); !ok {
		t.Error("comfort cannot tell whether the living room is cold")
	}
	if l := line(h, 3, "ground_living_room_heating.temperature"); !strings.HasPrefix(l, "Heating temperature setting: 28") {
		t.Errorf("the thermostat's setting: %q", l)
	}
	if v, _ := h.gaussKnown("upper_bedroom", "temperature"); v == nil || math.Abs(v.G.Mean-17) > 0.5 {
		t.Errorf("CONTROL: the bedroom's own thermometer: %+v, want 17, not its thermostat's 23", v)
	}
	if _, known := h.gaussKnown("ground_kitchen", "temperature"); known {
		t.Error("CONTROL: the kitchen, with neither, has a temperature")
	}
}

// The home's only device of a kind is called by the kind: "disarm the alarm system" is the house alarm (claudia's live
// suite, 2026-12-16, alarm1b: it named nothing, and the person was told there is no such thing here). The kind's word
// alone, or with one word that calls nothing here. CONTROLS: a word that calls something (a room's: "the garage
// alarm" with a garage) names nothing; another kind given names nothing; with two alarms the kind names neither.
func TestTheHomesOnlyDeviceOfAKindIsCalledByIt(t *testing.T) {
	armed := map[string]map[string]string{"power": {"disarmed": "off", "*": "on"}}
	home := func(alarms int) *Home {
		h := found(t)
		d := Discovered{Source: "ha", Rooms: []DRoom{{UID: "a1", Name: "Hall"}, {UID: "a2", Name: "Garage"}},
			Devices: []DDevice{{UID: "p1", Name: "House alarm", Room: "a1", Kind: "alarm", Entity: "alarm_control_panel.house", Can: []string{"power"}, Read: armed},
				{UID: "l1", Name: "Hall lamp", Room: "a1", Kind: "light", Entity: "light.hall", Can: []string{"power"},
					Read: map[string]map[string]string{"power": {"off": "off", "*": "on"}}}}}
		if alarms == 2 {
			d.Devices = append(d.Devices, DDevice{UID: "p2", Name: "Shed alarm", Room: "a2", Kind: "alarm", Entity: "alarm_control_panel.shed", Can: []string{"power"}, Read: armed})
		}
		apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(d)})
		return h
	}
	one, two := home(1), home(2)
	for i, c := range []struct {
		h    *Home
		sel  Selection
		want []string
	}{
		{one, Selection{Device: "the alarm system", Kind: "alarm"}, []string{"hall_house_alarm"}},
		{one, Selection{Device: "alarm system"}, []string{"hall_house_alarm"}},
		{one, Selection{Device: "the alarm"}, []string{"hall_house_alarm"}},
		{one, Selection{Device: "the garage alarm"}, nil},                // CONTROL: the garage is a room here
		{one, Selection{Device: "the alarm system", Kind: "light"}, nil}, // CONTROL: another kind
		{one, Selection{Device: "the alarm system panel"}, nil},          // CONTROL: more than one word more
		{two, Selection{Device: "the alarm system"}, nil},                // CONTROL: two alarms
	} {
		sel := c.sel
		f := apply(t, c.h, Event{At: float64(10 + i), Kind: "focus", Member: "home", Sel: &sel})
		if !slices.Equal(f.Subject.Members, c.want) {
			t.Errorf("%d %+v: %v, want %v", i, c.sel, f.Subject.Members, c.want)
		}
	}
}

// A level said from where it is now ("make the kitchen light brighter": the live suite's glow1, 2026-12-16, had no
// value to give): "more" and "less" move a fifth of its range, "+N" and "-N" its own units, "+N%" of its range, all
// clamped to its bounds. CONTROLS: at its top, "more" is already so; a level not read yet takes none (unfit); an
// absolute value is itself.
func TestALevelSaidFromWhereItIs(t *testing.T) {
	h := found(t)
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(house())})
	at := 2.0
	set := func(value string) ([]Order, []Left) {
		at++
		apply(t, h, Event{At: at, Kind: "focus", Member: "home", Sel: &Selection{Device: "ground_kitchen_ceiling_light"}, Var: "brightness", Value: value})
		out := apply(t, h, Event{At: at, Kind: "act", Member: "home", Do: &Deed{Act: "set"}})
		return out.Orders, out.Left
	}
	read := func(pct float64) {
		at += DefaultParams.Grace + 1 // past the last order's grace: the reading is what it is
		r := st("light.kitchen_ceiling", "on", "brightness_pct", pct)
		r.Updated = at // a reading of its own (the same state again is no news)
		apply(t, h, Event{At: at, Kind: "ha_state", HA: &r})
	}
	if o, l := set("more"); len(o) != 0 || !reflect.DeepEqual(l, []Left{{Handle: "ground_kitchen_ceiling_light", Why: "unreachable"}}) && !reflect.DeepEqual(l, []Left{{Handle: "ground_kitchen_ceiling_light", Why: "unfit"}}) {
		t.Errorf("CONTROL: not read yet, more: %+v %+v", o, l)
	}
	for _, c := range []struct {
		now   float64
		value string
		want  string
	}{{40, "more", "60"}, {40, "less", "20"}, {40, "+10", "50"}, {40, "-50%", "0"}, {90, "more", "100"}, {40, "75", "75"}} {
		read(c.now)
		if o, l := set(c.value); len(o) != 1 || o[0].Value != c.want {
			t.Errorf("at %v, %q: %+v %+v, want %s", c.now, c.value, o, l, c.want)
		}
	}
	read(100)
	if o, l := set("more"); len(o) != 0 || !reflect.DeepEqual(l, []Left{{Handle: "ground_kitchen_ceiling_light", Why: "already"}}) {
		t.Errorf("CONTROL: at its top, more: %+v %+v", o, l)
	}
}

// One device, two names: her map's slot and the provider's discovered device read the same entity. Her command on
// the slot is hers on the discovered one too: its reading is no one else's change (revisor's Pascal check,
// 2026-12-18: her own ON of the living room unit was noticed as "Someone turned it on", the discovered twin having no
// command of its own waiting). A light (its entity) and a unit (its prefix's fans) alike. CONTROL: a change with no
// command of hers on either name is still someone else's.
func TestHerCommandOnTheMapsSlotIsHersOnItsTwin(t *testing.T) {
	m, err := LoadMap("../testdata/home.wired.map.json")
	if err != nil {
		t.Fatal(err)
	}
	h := New(m, DefaultParams)
	if err := h.B.Join(frame()); err != nil {
		t.Fatal(err)
	}
	onoff := map[string]map[string]string{"power": {"off": "off", "*": "on"}}
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(Discovered{Source: "p", Rooms: []DRoom{{UID: "a1", Name: "Lab"}},
		Devices: []DDevice{{UID: "d1", Name: "Lab lamp", Room: "a1", Kind: "light", Entity: "light.lab", Can: []string{"power"}, Read: onoff},
			{UID: "d2", Name: "Lab unit", Room: "a1", Kind: "fan", Entity: "fan.lab_supply_fan", Can: []string{"power"}, Read: onoff}}})})
	for _, e := range []string{"light.lab", "fan.lab_supply_fan", "fan.lab_extract_fan"} {
		apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st(e, "off"))})
	}
	apply(t, h, Event{At: 3, Kind: "settle"})
	said := func(at float64) (out []string) {
		for _, o := range apply(t, h, Event{At: at, Kind: "settle"}).Occurred {
			out = append(out, o.What+" "+o.Subject.Device)
		}
		return out
	}
	for _, id := range []string{"l3", "u2"} { // her commands, on the map's names
		apply(t, h, Event{At: 4, Seq: 9, Kind: "command", ID: id, Var: "power", Value: "on"})
	}
	for _, e := range []string{"light.lab", "fan.lab_supply_fan", "fan.lab_extract_fan"} {
		apply(t, h, Event{At: 5, Kind: "ha_state", HA: ptr(st(e, "on"))})
	}
	if got := said(6); len(got) != 0 {
		t.Errorf("her own commands noticed as someone else's: %v", got)
	}
	// CONTROL: switched off with no command of hers
	for _, e := range []string{"light.lab", "fan.lab_supply_fan", "fan.lab_extract_fan"} {
		apply(t, h, Event{At: 60, Kind: "ha_state", HA: ptr(st(e, "off"))})
	}
	if got := said(61); len(got) != 2 {
		t.Errorf("CONTROL: someone else's change not noticed: %v", got)
	}
}
