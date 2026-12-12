package home

import (
	"fmt"
	"sort"
)

// Receipts: what became of each numbered command. Off unless Home.Receipts is set before the first event; off, the
// world, its hash and its snapshot are the bytes they were before there were any.
//
// A command's number is its event's seq in the host's log (Event.Seq): the same on a replay, and unique after a
// restart. A command with no number, as from a snapshot taken while they were off, gets no receipt.
//
// A reading confirms only when its own time (HAState.Updated) is later than the command's: an equal value alone may
// be the late echo of an earlier command. Clocks differ between devices, and a late echo can still carry a later
// time, so this makes a false receipt rarer. It is not proof.
type Receipt struct {
	Seq   int64  // the command's number: the only way to match it to its act
	Key   string // its variable: a check, never another way to match
	Value string
	End   string // Confirmed | Expired | Replaced
	At    float64
}

const (
	Confirmed = "confirmed" // a reading from after the command has its value
	Expired   = "expired"   // none did within the grace: a surprise
	Replaced  = "replaced"  // another command took its place: what it did is not known, and that is no surprise
	Refused   = "refused"   // its provider did not take it: nothing happened (the variable as before it)
)

// sentCmd: a pending command's number, and when it was sent.
type sentCmd struct {
	Seq int64
	At  float64
}

// end gives the command that waits on k its receipt, when it has a number.
func (h *Home) end(k, value, how string, now float64) {
	if c, ok := h.sent[k]; ok {
		h.receipts = append(h.receipts, Receipt{c.Seq, k, value, how, now})
		delete(h.sent, k)
	}
}

// late: a numbered command waits on k, and the reading folded in now is not from after it.
func (h *Home) late(k string) bool {
	c, ok := h.sent[k]
	return ok && h.readAt <= c.At // also when it has no time
}

// sentText: the numbers, for the hash (nothing while there are none).
func (h *Home) sentText() (out string) {
	ks := make([]string, 0, len(h.sent))
	for k := range h.sent {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for _, k := range ks {
		out += fmt.Sprintf("Q %s %d %v\n", k, h.sent[k].Seq, h.sent[k].At)
	}
	return out
}
