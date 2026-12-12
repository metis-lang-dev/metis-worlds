package home

import (
	"slices"
	"testing"
)

// Pascal, 2026-12-12: the recuperators' provider and the lights' provider each list a bedroom, by the person's name
// for it. They are one room: "the night scene, except the bedroom" left the bedroom light on only when the bedroom is
// one room, and "the bedroom" means everything in it whichever provider brought it. The provider that lists a room by
// a name another provider's room already has joins that room; its thermometer comes with it when the room has none.
func TestOneRoomOfTwoProvidersIsOneRoom(t *testing.T) {
	onoff := map[string]map[string]string{"power": {"off": "off", "*": "on"}}
	prana := Discovered{Source: "prana",
		Rooms: []DRoom{{UID: "bedroom", Name: "bedroom"}, {UID: "living room", Name: "living room"}},
		Devices: []DDevice{
			{UID: "u1", Name: "badriom", Room: "bedroom", Kind: "fan", Entity: "fan.prana_badriom", Can: []string{"power"}, Read: onoff},
			{UID: "u2", Name: "lab", Room: "living room", Kind: "fan", Entity: "fan.prana_lab", Can: []string{"power"}, Read: onoff},
		}}
	tuya := Discovered{Source: "tuya",
		Rooms: []DRoom{{UID: "bedroom", Name: "bedroom", Temperature: "sensor.tuya_bed_temperature"},
			{UID: "kitchen", Name: "kitchen", Temperature: "sensor.tuya_kitchen_temperature"}},
		Devices: []DDevice{{UID: "l1", Name: "LED ceiling", Room: "bedroom", Kind: "light", Entity: "light.tuya_l1", Can: []string{"power"}, Read: onoff}}}
	for _, order := range [][]Discovered{{prana, tuya}, {tuya, prana}} {
		h := found(t)
		for i, d := range order {
			apply(t, h, Event{At: float64(1 + i), Kind: "discovered", Home: ptr(d)})
		}
		first := order[0].Source
		if got := h.Called("bedroom"); len(got) != 1 {
			t.Fatalf("%s first: \"bedroom\" calls %v, one room wanted", first, got)
		}
		f := apply(t, h, Event{At: 5, Kind: "focus", Member: "home", Sel: &Selection{Home: true, Kind: "light", Except: []string{"bedroom"}}})
		if len(f.Subject.Members) != 0 {
			t.Fatalf("%s first: every light but the bedroom's is %v", first, f.Subject.Members)
		}
		f = apply(t, h, Event{At: 5, Kind: "focus", Member: "home", Sel: &Selection{Room: "bedroom"}})
		if len(f.Subject.Members) != 2 {
			t.Fatalf("%s first: the bedroom holds %v, its fan and its light wanted", first, f.Subject.Members)
		}
		// CONTROL: the other rooms are still each their own, and the exception still leaves out only the bedroom
		f = apply(t, h, Event{At: 5, Kind: "focus", Member: "home", Sel: &Selection{Home: true, Except: []string{"bedroom"}}})
		if len(f.Subject.Members) != 1 || !slices.ContainsFunc(f.Subject.Members, func(m string) bool { return m != "" }) {
			t.Fatalf("%s first: all but the bedroom is %v, the living room's fan wanted", first, f.Subject.Members)
		}
		for _, room := range []string{"kitchen", "living room"} {
			if got := h.Called(room); len(got) != 1 {
				t.Fatalf("%s first: %q calls %v", first, room, got)
			}
		}
		// the bedroom's thermometer, from the lights' provider, is the bedroom's
		var thermo []string
		for _, e := range h.W.Entries {
			if discovered(e, classRoom) && e.Attrs["thermo"] != "" {
				thermo = append(thermo, e.Name+"="+e.Attrs["thermo"])
			}
		}
		slices.Sort(thermo)
		if want := []string{"bedroom=sensor.tuya_bed_temperature", "kitchen=sensor.tuya_kitchen_temperature"}; !slices.Equal(thermo, want) {
			t.Fatalf("%s first: the rooms' thermometers are %v", first, thermo)
		}
		// discovered again, both: still one bedroom, nothing found gone
		for i, d := range order {
			out := apply(t, h, Event{At: float64(10 + i), Kind: "discovered", Home: ptr(d)})
			if len(out.Found.Removed) != 0 {
				t.Fatalf("%s first, again: removed %v", first, out.Found.Removed)
			}
		}
		if got := h.Called("bedroom"); len(got) != 1 {
			t.Fatalf("%s first, again: \"bedroom\" calls %v", first, got)
		}
	}
}

// A name that is one thing's handle and another thing's own name calls both: Nina's gate asks which, and a selection
// leaves neither out (before, the handle ended the search, and "all but the bedroom" left out the room alone).
func TestAHandleIsOneOfWhatANameCalls(t *testing.T) {
	onoff := map[string]map[string]string{"power": {"off": "off", "*": "on"}}
	h := found(t)
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(Discovered{Source: "ha",
		Rooms: []DRoom{{UID: "r1", Name: "Bedroom"}, {UID: "r2", Name: "Hall"}},
		Devices: []DDevice{
			{UID: "d1", Name: "Lamp", Room: "r1", Kind: "light", Entity: "light.lamp", Can: []string{"power"}, Read: onoff},
			{UID: "d2", Name: "Bedroom", Room: "r2", Kind: "switch", Entity: "switch.bedroom_heater", Can: []string{"power"}, Read: onoff},
		}})})
	got := h.Called("bedroom")
	if len(got) != 2 || got[0] != "bedroom" {
		t.Fatalf("\"bedroom\" calls %v: the room (its handle) and the hall's switch called Bedroom wanted", got)
	}
	// CONTROL: a handle no other thing's words call is that one alone
	if got := h.Called("hall"); len(got) != 1 {
		t.Fatalf("\"hall\" calls %v", got)
	}
}
