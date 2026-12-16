package home

import (
	"strings"
	"testing"
)

// Two providers name one room: one only by its devices' room_name (a ventilation plugin), the other as a room with
// its thermometer (a sensor plugin). Whichever comes first, the room they share has the climate its thermometer
// reads, and a reading of it is taken. Pascal, 2026-12-16: the ventilation plugin first made "bedroom" by name with
// presence only; the sensor plugin's bedroom joined it with its thermometer and no temperature, and her next start
// panicked on the reading ("semworld: no variable bedroom.temperature").
func ventByName() Discovered {
	return Discovered{Source: "vent", Devices: []DDevice{{UID: "vent_1", Name: "vent", RoomName: "bedroom", Kind: "fan",
		Entity: "fan.vent_1", Can: []string{"power"}}}}
}

func sensorRoom() Discovered {
	return Discovered{Source: "sensors", Rooms: []DRoom{{UID: "bedroom", Name: "bedroom",
		Temperature: "sensor.bed_t", Humidity: "sensor.bed_h"}}}
}

func climateOf(t *testing.T, h *Home, room string) (float64, float64) {
	t.Helper()
	c := h.State().Climate[room]
	if c == nil || c.RH == nil {
		t.Fatalf("%s has no climate: %+v", room, c)
	}
	return c.C, *c.RH
}

func TestARoomTwoProvidersShareReadsItsThermometerInEitherOrder(t *testing.T) {
	for _, order := range [][]Discovered{{ventByName(), sensorRoom()}, {sensorRoom(), ventByName()}} {
		h := found(t)
		for i, d := range order {
			apply(t, h, Event{At: float64(1 + i), Kind: "discovered", Home: ptr(d)})
		}
		apply(t, h, Event{At: 3, Kind: "ha_state", HA: ptr(st("sensor.bed_t", "21"))})
		apply(t, h, Event{At: 3, Kind: "ha_state", HA: ptr(st("sensor.bed_h", "40"))})
		apply(t, h, Event{At: 4, Kind: "settle"})
		var rooms []string
		for id, e := range h.W.Entries {
			if e.Attrs["thermo"] == "sensor.bed_t" {
				rooms = append(rooms, id)
			}
		}
		if len(rooms) != 1 {
			t.Fatalf("%s first: the thermometer is in %v", order[0].Source, rooms)
		}
		if c, rh := climateOf(t, h, rooms[0]); c != 21 || rh != 40 {
			t.Fatalf("%s first: %s reads %v °C %v %%", order[0].Source, rooms[0], c, rh)
		}
	}
}

// The same, replayed onto a snapshot taken before the discoveries (her start: the snapshot, then what came after
// it): restore then replay is the live world.
func TestARoomTwoProvidersShareReplaysOntoASnapshot(t *testing.T) {
	h := found(t)
	b, err := h.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	evs := []Event{{At: 1, Kind: "discovered", Home: ptr(ventByName())}, {At: 2, Kind: "discovered", Home: ptr(sensorRoom())},
		{At: 3, Kind: "ha_state", HA: ptr(st("sensor.bed_t", "21"))}, {At: 3, Kind: "ha_state", HA: ptr(st("sensor.bed_h", "40"))},
		{At: 4, Kind: "settle"}}
	for _, ev := range evs {
		apply(t, h, ev)
	}
	r := found(t)
	if err := r.Restore(b); err != nil {
		t.Fatal(err)
	}
	for _, ev := range evs {
		apply(t, r, ev)
	}
	if r.Hash() != h.Hash() {
		t.Fatal("restored and replayed, the world is not the live one")
	}
	if c, rh := climateOf(t, r, "bedroom"); c != 21 || rh != 40 {
		t.Fatalf("replayed, the bedroom reads %v °C %v %%", c, rh)
	}
}

// An event the world cannot take is an error of Apply, never a panic: her start counts it as failed and goes on.
// CONTROL: a room whose thermometer is wired and whose temperature is taken away.
func TestAnEventTheWorldCannotTakeIsAnErrorNotAPanic(t *testing.T) {
	h := found(t)
	apply(t, h, Event{At: 1, Kind: "discovered", Home: ptr(sensorRoom())})
	delete(h.W.Entries["bedroom"].Vars, "temperature")
	_, err := h.Apply(Event{At: 2, Kind: "ha_state", HA: ptr(st("sensor.bed_t", "21"))})
	if err == nil || !strings.Contains(err.Error(), "bedroom.temperature") {
		t.Fatalf("the error is %v", err)
	}
	if _, err := h.Apply(Event{At: 3, Kind: "settle"}); err != nil {
		t.Fatalf("after it the world goes on: %v", err)
	}
}
