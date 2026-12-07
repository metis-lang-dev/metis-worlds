package home

import (
	"strings"
	"testing"
)

// The machine she runs on: its temperature is hers (never a room's), against the provider's limit; overheating is
// the probability that it is past it. A world never told has no such port, and keeps its hash.
func TestTheMachinesTemperatureIsHersAndOverheatingIsPastItsLimit(t *testing.T) {
	h := wired(t)
	before := h.Hash()
	if _, ok := h.Overheating(); ok {
		t.Fatal("overheating known before any reading")
	}
	if _, err := h.Apply(Event{At: 100, Kind: "machine", Value: "61.5", Ref: "cpu-thermal", Limit: 75}); err != nil {
		t.Fatal(err)
	}
	if h.Hash() == before {
		t.Fatal("the reading is not in the world's hash")
	}
	if p, ok := h.Overheating(); !ok || p > 0.01 {
		t.Fatalf("61.5 against 75: %v %v", p, ok)
	}
	for i, c := range []string{"74", "79", "81", "82"} {
		if _, err := h.Apply(Event{At: 130 + 30*float64(i), Kind: "machine", Value: c, Ref: "cpu-thermal"}); err != nil {
			t.Fatal(err)
		}
	}
	if p, _ := h.Overheating(); p < 0.9 {
		t.Fatalf("past its limit: %v", p)
	}
	found := false
	for _, l := range h.Lines(250) {
		if strings.Contains(l.Text, "overheating") && strings.Contains(l.Text, "limit 75") {
			found = true
		}
		if !strings.HasPrefix(l.Key, Self+".") && strings.Contains(l.Text, "82") {
			t.Fatalf("not hers, the machine's temperature: %s %s", l.Key, l.Text)
		}
	}
	if !found {
		t.Fatalf("her line: %+v", h.Lines(250))
	}
	if _, err := h.Apply(Event{At: 300, Kind: "machine", Value: "hot", Ref: "cpu-thermal"}); err == nil {
		t.Fatal("not a temperature, taken")
	}
}
