package home

import (
	"strings"
	"testing"
)

// A device is kept only once its person linked it to themselves; what it is seen at follows its latest level; a
// constellation is a person's devices seen lately; taking the link back forgets the device with what it saw. Nothing
// of a device is said in her lines.
func TestOnlyALinkedDeviceIsKeptAndForgettingItForgetsAll(t *testing.T) {
	h := wired(t)
	before := h.Hash()
	apply := func(e Event) error { _, err := h.Apply(e); return err }
	if err := apply(Event{At: 1, Kind: "seen", ID: "k1", Value: "-60", Ref: "ble"}); err == nil {
		t.Fatal("a device nobody linked was kept")
	}
	if h.Hash() != before {
		t.Fatal("an unlinked device changed the world")
	}
	if err := apply(Event{At: 2, Kind: "link", Person: "the person", ID: "k1", Value: "person_ana", Ref: "turn 7"}); err != nil {
		t.Fatal(err)
	}
	for i, v := range []string{"-80", "-78", "-62", "-60", "-59"} {
		if err := apply(Event{At: 10 + float64(i)*10, Kind: "seen", ID: "k1", Value: v, Ref: "ble"}); err != nil {
			t.Fatal(err)
		}
	}
	c := h.Constellation(60, 120)
	if len(c["person_ana"]) != 1 || c["person_ana"][0].RSSI < -66 {
		t.Fatalf("Ana's phone, near now: %+v", c)
	}
	if len(h.Constellation(400, 120)) != 0 {
		t.Fatal("seen long ago is not here")
	}
	if err := apply(Event{At: 70, Kind: "seen", ID: "k1", Value: "loud"}); err == nil {
		t.Fatal("a reading that is no RSSI")
	}
	for _, l := range h.Lines(60) {
		if strings.Contains(l.Text, "device") || strings.Contains(l.Text, "rssi") || strings.Contains(l.Text, "dBm") {
			t.Fatalf("a device in her lines: %q", l.Text)
		}
	}
	if err := apply(Event{At: 80, Kind: "link", Person: "the person", ID: "k1", Ref: "turn 9"}); err != nil {
		t.Fatal(err)
	}
	if h.W.Entries[DevicePrefix+"k1"] != nil || len(h.Constellation(80, 1e9)) != 0 {
		t.Fatal("not forgotten")
	}
	if err := apply(Event{At: 90, Kind: "seen", ID: "k1", Value: "-60", Ref: "ble"}); err == nil {
		t.Fatal("seen again after it was forgotten")
	}
}
