package home

import (
	"strings"
	"testing"
)

// The owner's phone near: heard, she is sure; unheard, she is less so (one half after a minute), and the port
// owner_near says it. A world never told has none; a phone long gone stops changing the world.
func TestTheOwnersPhoneNearFadesWhenNoLongerHeard(t *testing.T) {
	h := wired(t)
	h.Settle(100)
	if _, ok := h.OwnerNearP(); ok {
		t.Fatal("near known before the phone was heard")
	}
	if _, err := h.Apply(Event{At: 100, Kind: "near", Value: "-62", Ref: "the owner's phone"}); err != nil {
		t.Fatal(err)
	}
	if p, _ := h.OwnerNearP(); p < 0.9 {
		t.Fatalf("heard: %v", p)
	}
	h.Settle(130)
	if p, _ := h.OwnerNearP(); p < 0.6 || p > 0.9 {
		t.Fatalf("unheard 30 s: %v", p)
	}
	h.Settle(160)
	if p, _ := h.OwnerNearP(); p < 0.45 || p > 0.55 {
		t.Fatalf("unheard a minute: %v, want one half", p)
	}
	h.Settle(1000)
	p, _ := h.OwnerNearP()
	if p < 0.04 || p > 0.06 {
		t.Fatalf("unheard long: %v, want the floor 0.05", p)
	}
	at := h.W.Var(Self, OwnerNear).At
	h.Settle(2000)
	if h.W.Var(Self, OwnerNear).At != at {
		t.Fatal("a phone long gone keeps changing the world")
	}
	if _, err := h.Apply(Event{At: 2010, Kind: "near", Value: "-70", Ref: "the owner's phone"}); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range h.Lines(2010) {
		found = found || strings.Contains(l.Text, "the owner's phone: near")
	}
	if !found {
		t.Fatalf("her line: %+v", h.Lines(2010))
	}
	for _, bad := range []Event{{At: 2020, Kind: "near", Value: "close", Ref: "x"}, {At: 2020, Kind: "near", Value: "-60"}} {
		if _, err := h.Apply(bad); err == nil {
			t.Fatalf("taken: %+v", bad)
		}
	}
}
