package home

import (
	"slices"
	"testing"
)

// The names a room's lights are called by, as a selection's exception (Nina's scenes: "good night, but leave the
// living room lights on"). A leading article is no part of a name; a kind's plural after a room's words calls every
// thing of the kind in the room, and all of them are meant, so several are no question (adhoc-to-rules H3). The
// singular stays the room's only one of the kind. CONTROLS: a kind the room has none of, a plural that is no kind
// ("lamps": the kind is light), and a name nothing here has.
func TestTheNamesARoomsLightsAreCalledBy(t *testing.T) {
	h := found(t)
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(house())})
	both := []string{"ground_kitchen_ceiling_light", "ground_kitchen_counter_lamp"}
	for _, c := range []struct {
		name string
		want []string
		all  bool
	}{
		{"living room", []string{"ground_living_room"}, false},
		{"the living room", []string{"ground_living_room"}, false},
		{"living room light", []string{"ground_living_room_light"}, false},
		{"the living room light", []string{"ground_living_room_light"}, false},
		{"living room lights", []string{"ground_living_room_light"}, true},
		{"The Living Room Lights", []string{"ground_living_room_light"}, true},
		{"the kitchen lights", both, true},
		{"kitchen lights", both, true},
		{"the kitchen", []string{"ground_kitchen"}, false},
		{"the counter lamp", []string{"ground_kitchen_counter_lamp"}, false},
		{"bedroom lights", []string{"upper_bedroom_lamp"}, true},
		{"upstairs bedroom lights", []string{"upper_bedroom_lamp"}, true},
		{"kitchen switches", []string{"ground_kitchen_switch"}, true},
		{"kitchen light", nil, false}, // two of them: the singular names neither
		{"the living room shades", []string{"ground_living_room_blind"}, true},
		{"bedroom lamps", nil, false},     // CONTROL: lamp is no kind here (the bedroom's lamp is a light)
		{"kitchen players", nil, false},   // CONTROL: the kitchen has none
		{"the garage lights", nil, false}, // CONTROL: no garage
		{"the", nil, false},               // CONTROL: an article alone
	} {
		got, all := h.Calls(c.name)
		if !slices.Equal(got, c.want) || all != c.all {
			t.Errorf("%q calls %v (all %v), want %v (all %v)", c.name, got, all, c.want, c.all)
		}
		if one := h.Called(c.name); !slices.Equal(one, c.want) {
			t.Errorf("%q: Called %v, Calls %v", c.name, one, got)
		}
	}
	// a selection's exception leaves out all a plural calls: the ground floor's lights but the kitchen's are the
	// living room's
	f := apply(t, h, Event{At: 5, Kind: "focus", Member: "home", Sel: &Selection{Floor: "ground", Kind: "light", Except: []string{"the kitchen lights"}}})
	if !slices.Equal(f.Subject.Members, []string{"ground_living_room_light"}) {
		t.Fatalf("all but the kitchen lights: %+v", f.Subject)
	}
	// CONTROL: an ambiguous singular leaves none out, as before
	f = apply(t, h, Event{At: 6, Kind: "focus", Member: "home", Sel: &Selection{Floor: "ground", Kind: "light", Except: []string{"kitchen light"}}})
	if len(f.Subject.Members) != 3 {
		t.Fatalf("all but an unknown: %+v", f.Subject)
	}
}

// A kind's plural as the device a request names ("make the living room lights brighter", claudia's live suite
// 2026-12-16: it named nothing, and her request was refused) is the room's devices of that kind, the room narrowed to
// the kind. CONTROLS: a kind given that is not the plural's names nothing; an ambiguous singular and a plural of a
// kind the room lacks name nothing; a device by its own name is still that device alone.
func TestAPluralNamesTheRoomsDevicesOfItsKind(t *testing.T) {
	h := found(t)
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(house())})
	for i, c := range []struct {
		sel   Selection
		want  []string
		scope string
	}{
		{Selection{Device: "the kitchen lights"}, []string{"ground_kitchen_ceiling_light", "ground_kitchen_counter_lamp"}, "room"},
		{Selection{Device: "living room lights", Kind: "light"}, []string{"ground_living_room_light"}, "device"}, // its one light: found by name
		{Selection{Device: "the counter lamp"}, []string{"ground_kitchen_counter_lamp"}, "device"},
		{Selection{Device: "kitchen lights", Kind: "switch"}, nil, "none"}, // CONTROL: another kind
		{Selection{Device: "kitchen light"}, nil, "none"},                  // CONTROL: two of them, the singular
		{Selection{Device: "kitchen players"}, nil, "none"},                // CONTROL: none of the kind there
		{Selection{Device: "the kitchen", Kind: "light"}, []string{"ground_kitchen_ceiling_light", "ground_kitchen_counter_lamp"}, "room"},
		{Selection{Device: "the garage", Kind: "light"}, nil, "none"}, // CONTROL: no garage
	} {
		sel := c.sel
		f := apply(t, h, Event{At: float64(10 + i), Kind: "focus", Member: "home", Sel: &sel})
		if !slices.Equal(f.Subject.Members, c.want) || f.Subject.Scope != c.scope {
			t.Errorf("%+v: %v (%s), want %v (%s)", c.sel, f.Subject.Members, f.Subject.Scope, c.want, c.scope)
		}
	}
}
