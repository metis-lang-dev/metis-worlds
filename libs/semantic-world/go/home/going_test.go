package home

import (
	"reflect"
	"strings"
	"testing"
)

// The family going_on | still in a place: each class a device keeps has a row in every place the world knows. It goes
// on where one of its devices' signs reads on (a lamp's power, a window's contact for airing), and is still
// otherwise, device or not: the kitchen has no fan, and its airing is still. CONTROLS: an open window contact makes
// airing go on; a lamp on in another room is not this room's; a person's word that cooking goes on makes no row; a
// switch with no sign reports nothing; a room the world does not know has no rows.
func TestWhatGoesOnInAPlaceIsTheFamilyOfItsDevices(t *testing.T) {
	h := found(t)
	d := house()
	d.Devices = append(d.Devices, DDevice{UID: "d10", Name: "Dryer", Room: "a1", Kind: "dehumidifier",
		Entity: "humidifier.kitchen_dryer", Class: "dehumidifier", Can: []string{"power"},
		Read: map[string]map[string]string{"power": {"off": "off", "*": "on"}}},
		DDevice{UID: "d11", Name: "Kitchen window", Room: "a1", Kind: "sensor", Entity: "binary_sensor.kitchen_window",
			Class: "window", Read: map[string]map[string]string{"window_open": {"on": "on", "off": "off"}}}) // a reading only (nina-ha-plugin's discovery)
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(d)})
	kept := []string{"lighting", "dehumidifying", "airing"}
	signs := func(s Selected) []Sign { // the host's, from its ports (a switch: none here)
		out := []Sign{{Class: "airing", Reading: "window_open"}} // a port's sensor: read where a device has that reading
		switch {
		case strings.HasPrefix(s.Entity, "light."):
			out = append(out, Sign{Class: "lighting", Reading: "power"})
		case s.DeviceClass == "dehumidifier":
			out = append(out, Sign{Class: "dehumidifying", Reading: "power"})
		}
		return out
	}
	still := []Going{{Class: "airing", On: false}, {Class: "dehumidifying", On: false}, {Class: "lighting", On: false}}
	if got := h.Going(Selection{Room: "kitchen"}, kept, signs); !reflect.DeepEqual(got, still) {
		t.Fatalf("nothing reported going on: %+v, want each kept class still (airing too, with no fan)", got)
	}
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st("light.counter", "on"))})
	apply(t, h, Event{At: 2, Kind: "ha_state", HA: ptr(st("humidifier.kitchen_dryer", "off"))})
	if got, want := h.Going(Selection{Room: "kitchen"}, kept, signs), []Going{{Class: "airing", On: false}, {Class: "dehumidifying", On: false}, {Class: "lighting", On: true}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the kitchen: %+v, want %+v", got, want)
	}
	apply(t, h, Event{At: 3, Kind: "ha_state", HA: ptr(st("binary_sensor.kitchen_window", "on"))})
	if got, want := h.Going(Selection{Room: "kitchen"}, kept, signs), []Going{{Class: "airing", On: true}, {Class: "dehumidifying", On: false}, {Class: "lighting", On: true}}; !reflect.DeepEqual(got, want) {
		t.Errorf("CONTROL: the window open signs airing: %+v, want %+v", got, want)
	}
	apply(t, h, Event{At: 4, Kind: "ha_state", HA: ptr(st("binary_sensor.kitchen_window", "off"))})
	apply(t, h, Event{At: 4, Kind: "ha_state", HA: ptr(st("light.living", "on"))})
	apply(t, h, Event{At: 4, Kind: "ha_state", HA: ptr(st("light.counter", "off"))})
	if got := h.Going(Selection{Room: "kitchen"}, kept, signs); !reflect.DeepEqual(got, still) {
		t.Errorf("CONTROL: the living room's lamp on, the kitchen's off: %+v, want %+v", got, still)
	}
	if got, want := h.Going(Selection{}, kept, signs), []Going{{Class: "airing", On: false}, {Class: "dehumidifying", On: false}, {Class: "lighting", On: true}}; !reflect.DeepEqual(got, want) {
		t.Errorf("the whole home (no place said): a lamp on in any room is lighting going on: %+v, want %+v", got, want)
	}
	apply(t, h, Event{At: 5, Kind: "ha_state", HA: ptr(st("switch.kitchen", "on"))})
	h.W.Lock()
	said := 0
	for id, e := range h.W.Entries {
		if e.Name == "Kitchen" && e.Attrs["class"] == classRoom {
			if _, err := h.W.Tell("p1", id, "going_cooking", "here", "", 0, 5); err != nil {
				t.Fatal(err)
			}
			said++
		}
	}
	h.W.Unlock()
	if said != 1 {
		t.Fatalf("the kitchen was told %d times", said)
	}
	if got := h.Going(Selection{Room: "kitchen"}, append(kept, "cooking"), signs); !reflect.DeepEqual(got,
		[]Going{{Class: "airing", On: false}, {Class: "cooking", On: false}, {Class: "dehumidifying", On: false}, {Class: "lighting", On: false}}) {
		t.Errorf("CONTROL: cooking said, the switch on: %+v, want nothing going on", got)
	}
	kitchen := ""
	for id, e := range h.W.Entries {
		if e.Name == "Kitchen" && e.Attrs["class"] == classRoom {
			kitchen = id
		}
	}
	apply(t, h, Event{At: 6, Kind: "ha_state", HA: ptr(st("light.counter", "on"))})
	if got, want := h.Going(Selection{Room: kitchen}, kept, signs), []Going{{Class: "airing", On: false}, {Class: "dehumidifying", On: false}, {Class: "lighting", On: true}}; !reflect.DeepEqual(got, want) {
		t.Errorf("the kitchen by its id (%s), as a question's frame names it: %+v, want %+v", kitchen, got, want)
	}
	if got := h.Going(Selection{Room: "attic"}, kept, signs); got != nil {
		t.Errorf("CONTROL: a room the world does not know: %+v, want no rows", got)
	}
}
