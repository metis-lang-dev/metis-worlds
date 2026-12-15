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
