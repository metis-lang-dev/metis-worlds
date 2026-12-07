package home

import (
	"fmt"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// ── quiet: what the person lets her bring up by herself ──
//
// Her voice has one setting for it, the narration level: the lowest kind of thing she may say unasked (info:
// anything; important; urgent: only what cannot wait; off: nothing). It is the person's word, not evidence, so it is
// set outright on her own entry (like a strain, a variable of "nina") and stays until changed. Urgent and off are what
// the common assistants call do-not-disturb: quiet is asked. The port quiet is the probability of that; the rules
// read it as a reading (a greeting waits, harm passes). A log with no narration event replays to the same world.

// Narration is the variable on Self; Narrations its levels, lowest first.
const Narration = "narration"

var Narrations = []string{"info", "important", "urgent", "off"}

var narrationWords = map[string]string{
	"info":      "anything worth saying",
	"important": "important things only",
	"urgent":    "urgent things only: quiet is asked",
	"off":       "nothing: quiet is asked",
}

// SetNarration: the person set what she may bring up by herself to LEVEL (REF: where it was set: the settings
// card, a turn).
func (h *Home) SetNarration(level, ref string, now float64) error {
	known := false
	for _, l := range Narrations {
		known = known || l == level
	}
	if !known {
		return fmt.Errorf("home: narration %q is none of %v", level, Narrations)
	}
	h.W.Lock()
	defer h.W.Unlock()
	w := h.W
	if w.Entries[Self] == nil {
		w.Add(&sw.Entry{ID: Self, Kind: sw.KAgent, Name: "Nina"})
	}
	if w.Var(Self, Narration) == nil {
		w.Declare(Self, Narration, sw.VCat, Narrations, sw.Belief{"info": 1})
	}
	w.SetCat(Self, Narration, sw.Belief{level: 1}, sw.Source{Kind: "person", Ref: ref}, now)
	return nil
}

// quietPort: quiet, the probability that quiet is asked (narration urgent or off). Unknown until the person set it.
func (h *Home) quietPort() {
	w := h.W
	h.B.Offer(&sw.Port{Name: "quiet", Keys: func() [][]string {
		if w.Var(Self, Narration) == nil { // nothing set: no key (a world never told keeps its hash)
			return nil
		}
		return [][]string{{}}
	}, Src: func([]string) sw.Source {
		if v := w.Var(Self, Narration); v != nil {
			return v.Src
		}
		return sw.Source{}
	}, P: func([]string) (float64, bool) { return h.quiet() }})
}

// Quiet: the probability that quiet is asked now, and whether the person ever said (the lock is taken).
func (h *Home) Quiet() (float64, bool) {
	h.W.Lock()
	defer h.W.Unlock()
	return h.quiet()
}

func (h *Home) quiet() (float64, bool) {
	v := h.W.Var(Self, Narration)
	if v == nil {
		return 0, false
	}
	return v.P("urgent") + v.P("off"), v.Src.Kind != "prior"
}
