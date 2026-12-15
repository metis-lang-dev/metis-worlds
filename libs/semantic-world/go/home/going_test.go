package home

import (
	"reflect"
	"strings"
	"testing"
)

// The family going_on | still in a place, from its devices' readings only: a class goes on where one of its devices
// is on, and is still where every one is read off. CONTROLS: a device nobody has read gives no row; a lamp on in
// another room is not this room's; a person's word that cooking goes on makes no row; a device whose kind no port
// acts on gives none.
func TestWhatGoesOnInAPlaceIsTheFamilyOfItsDevices(t *testing.T) {
	h := found(t)
	d := house()
	d.Devices = append(d.Devices, DDevice{UID: "d10", Name: "Dryer", Room: "a1", Kind: "dehumidifier",
		Entity: "humidifier.kitchen_dryer", Class: "dehumidifier", Can: []string{"power"},
		Read: map[string]map[string]string{"power": {"off": "off", "*": "on"}}})
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(d)})
	classes := func(s Selected) []string { // the host's, from its ports (a switch: none here)
		switch {
		case strings.HasPrefix(s.Entity, "light."):
			return []string{"lighting"}
		case s.DeviceClass == "dehumidifier":
			return []string{"dehumidifying"}
		}
		return nil
	}
	if got := h.Going(Selection{Room: "kitchen"}, classes); len(got) != 0 {
		t.Fatalf("CONTROL: nothing read yet, and the world gives %+v", got)
	}
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st("light.counter", "on"))})
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st("humidifier.kitchen_dryer", "off"))})
	if got, want := h.Going(Selection{Room: "kitchen"}, classes), []Going{{"dehumidifying", false}, {"lighting", true}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the kitchen: %+v, want %+v", got, want)
	}
	apply(t, h, Event{At: 3, Kind: "ha_state", HA: ptr(st("light.living", "on"))})
	apply(t, h, Event{At: 3, Kind: "ha_state", HA: ptr(st("light.counter", "off"))})
	if got, want := h.Going(Selection{Room: "kitchen"}, classes), []Going{{"dehumidifying", false}}; !reflect.DeepEqual(got, want) {
		t.Errorf("CONTROL: the counter lamp off and the ceiling light not read: %+v, want %+v", got, want)
	}
	if got, want := h.Going(Selection{Room: "living room"}, classes), []Going{{"lighting", true}}; !reflect.DeepEqual(got, want) {
		t.Errorf("CONTROL: the living room's lamp is its own: %+v, want %+v", got, want)
	}
	if got, want := h.Going(Selection{}, classes), []Going{{"dehumidifying", false}, {"lighting", true}}; !reflect.DeepEqual(got, want) {
		t.Errorf("the whole home (no place said): a lamp on in any room is lighting going on: %+v, want %+v", got, want)
	}
	apply(t, h, Event{At: 4, Kind: "ha_state", HA: ptr(st("light.kitchen_ceiling", "off"))})
	apply(t, h, Event{At: 4, Kind: "ha_state", HA: ptr(st("switch.kitchen", "on"))})
	h.W.Lock()
	said := 0
	for id, e := range h.W.Entries {
		if e.Name == "Kitchen" && e.Attrs["class"] == classRoom {
			if _, err := h.W.Tell("p1", id, "going_cooking", "here", "", 0, 4); err != nil {
				t.Fatal(err)
			}
			said++
		}
	}
	h.W.Unlock()
	if said != 1 {
		t.Fatalf("the kitchen was told %d times", said)
	}
	if got, want := h.Going(Selection{Room: "kitchen"}, classes), []Going{{"dehumidifying", false}, {"lighting", false}}; !reflect.DeepEqual(got, want) {
		t.Errorf("every lamp read off, cooking said, the switch on: %+v, want %+v", got, want)
	}
}
