package home

import (
	"strings"
	"testing"
)

// What the person lets her bring up by herself is her own setting, kept on her entry: urgent and off are quiet. It
// replays, a strain beside it is not confused with it, and a level that is none of hers is refused.
func TestQuietIsThePersonsNarrationSetting(t *testing.T) {
	h := wired(t)
	before := h.Hash()
	if _, known := h.Quiet(); known {
		t.Fatal("quiet known before anybody set it")
	}
	apply := func(e Event) {
		t.Helper()
		if _, err := h.Apply(e); err != nil {
			t.Fatal(err)
		}
	}
	apply(Event{At: 10, Kind: "strain", ID: "voice", Value: "busy", Ref: "503"})
	apply(Event{At: 20, Kind: "narration", Value: "urgent", Ref: "settings"})
	if p, known := h.Quiet(); !known || p != 1 {
		t.Fatalf("urgent only: %v %v", p, known)
	}
	if h.Hash() == before {
		t.Fatal("the setting is not in the world's hash")
	}
	apply(Event{At: 30, Kind: "narration", Value: "important", Ref: "settings"})
	if p, _ := h.Quiet(); p != 0 {
		t.Fatalf("important things: quiet %v", p)
	}
	apply(Event{At: 40, Kind: "narration", Value: "off", Ref: "a turn"})
	if p, _ := h.Quiet(); p != 1 {
		t.Fatalf("off: quiet %v", p)
	}
	if _, err := h.Apply(Event{At: 50, Kind: "narration", Value: "hush"}); err == nil {
		t.Fatal("a level that is none of hers was taken")
	}
	again := wired(t)
	for _, e := range []Event{{At: 10, Kind: "strain", ID: "voice", Value: "busy", Ref: "503"},
		{At: 20, Kind: "narration", Value: "urgent", Ref: "settings"}, {At: 30, Kind: "narration", Value: "important", Ref: "settings"},
		{At: 40, Kind: "narration", Value: "off", Ref: "a turn"}} {
		if _, err := again.Apply(e); err != nil {
			t.Fatal(err)
		}
	}
	if again.Hash() != h.Hash() {
		t.Fatal("a replay is another world")
	}
	for _, l := range h.Lines(40) {
		if l.Text != "" && (strings.Contains(l.Text, "strain") || strings.Contains(l.Text, "narration: busy")) {
			t.Fatalf("the setting phrased as a strain: %q", l.Text)
		}
	}
}

// Do-not-disturb is another source of the same quiet: the person's switch or their phone's. Either asks it.
func TestDoNotDisturbAsksQuietToo(t *testing.T) {
	h := wired(t)
	apply := func(e Event) {
		t.Helper()
		if _, err := h.Apply(e); err != nil {
			t.Fatal(err)
		}
	}
	apply(Event{At: 10, Kind: "narration", Value: "info", Ref: "settings"})
	if p, _ := h.Quiet(); p != 0 {
		t.Fatalf("anything worth saying: quiet %v", p)
	}
	apply(Event{At: 20, Kind: "dnd", Value: "on", Ref: "phone"})
	if p, _ := h.Quiet(); p != 1 {
		t.Fatalf("do not disturb: quiet %v", p)
	}
	apply(Event{At: 30, Kind: "dnd", Value: "off", Ref: "phone"})
	if p, _ := h.Quiet(); p != 0 {
		t.Fatalf("do not disturb off: quiet %v", p)
	}
	if _, err := h.Apply(Event{At: 40, Kind: "dnd", Value: "maybe"}); err == nil {
		t.Fatal("neither on nor off, taken")
	}
	for _, l := range h.Lines(50) {
		if strings.Contains(l.Text, "strain") || (strings.Contains(l.Key, "dnd") && strings.Contains(l.Text, "busy")) {
			t.Fatalf("do-not-disturb read as a strain: %s", l.Text)
		}
	}
}
