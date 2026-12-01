package home

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// rcpt: a home with receipts, its events numbered as a host's log numbers them.
type rcpt struct {
	t   *testing.T
	h   *Home
	seq int64
	log []Event
	got []string
}

func newRcpt(t *testing.T) *rcpt {
	h := wired(t)
	h.Settle(0) // the first only starts the clock
	h.Receipts = true
	return &rcpt{t: t, h: h}
}

func (r *rcpt) apply(e Event) int64 {
	r.t.Helper()
	r.seq++
	e.Seq = r.seq
	r.log = append(r.log, e)
	out, err := r.h.Apply(e)
	if err != nil {
		r.t.Fatal(err)
	}
	for _, x := range out.Receipts {
		r.got = append(r.got, fmt.Sprintf("%d %s=%s %s", x.Seq, x.Key, x.Value, x.End))
	}
	return r.seq
}

func (r *rcpt) cmd(at float64, v string) int64 {
	return r.apply(Event{At: at, Kind: "command", ID: "l3", Var: "power", Value: v})
}

// read: the lamp reads s, arriving at AT, taken at TAKEN (0: it does not say).
func (r *rcpt) read(at float64, s string, taken float64) {
	x := st("light.lab", s)
	x.Updated = taken
	r.apply(Event{At: at, Kind: "ha_state", HA: &x})
}

func (r *rcpt) settle(at float64) { r.apply(Event{At: at, Kind: "settle"}) }

func (r *rcpt) want(what string, surprises int, want ...string) {
	r.t.Helper()
	if strings.Join(r.got, "; ") != strings.Join(want, "; ") || len(r.h.W.Surprises) != surprises {
		r.t.Errorf("%s: receipts %q, want %q; %d surprises, want %d: %+v", what, r.got, want, len(r.h.W.Surprises), surprises, r.h.W.Surprises)
	}
}

func TestACommandsReceipt(t *testing.T) {
	for _, c := range []struct {
		what      string
		do        func(r *rcpt)
		surprises int
		want      []string
	}{
		{"a newer reading confirms", func(r *rcpt) { r.cmd(2, "on"); r.read(3, "on", 2.5); r.settle(40) }, 0, []string{"1 l3.power=on confirmed"}},
		{"it waits inside the grace", func(r *rcpt) { r.cmd(2, "on"); r.settle(5) }, 0, nil},
		{"no reading", func(r *rcpt) { r.cmd(2, "on"); r.settle(40) }, 1, []string{"1 l3.power=on expired"}},
		{"a different reading", func(r *rcpt) { r.cmd(2, "on"); r.read(3, "off", 2.5); r.settle(40) }, 1, []string{"1 l3.power=on expired"}},
		{"a different reading after the grace", func(r *rcpt) { r.cmd(2, "on"); r.read(40, "off", 39) }, 1, []string{"1 l3.power=on expired"}},
		{"different, then obeyed", func(r *rcpt) { r.cmd(2, "on"); r.read(3, "off", 2.5); r.read(4, "on", 3.5); r.settle(40) }, 0, []string{"1 l3.power=on confirmed"}},
		{"replaced by the opposite", func(r *rcpt) { r.cmd(2, "on"); r.cmd(3, "off"); r.read(4, "off", 3.5); r.settle(40) }, 0,
			[]string{"1 l3.power=on replaced", "2 l3.power=off confirmed"}},
		{"replaced by the same", func(r *rcpt) { r.cmd(2, "on"); r.cmd(3, "on"); r.read(4, "on", 3.5); r.settle(40) }, 0,
			[]string{"1 l3.power=on replaced", "2 l3.power=on confirmed"}},
		{"on, off, on, and the late echo of the first", func(r *rcpt) {
			r.cmd(2, "on")
			r.cmd(3, "off")
			r.cmd(4, "on")
			r.read(5, "on", 2.5)
			r.settle(40)
		}, 1, []string{"1 l3.power=on replaced", "2 l3.power=off replaced", "3 l3.power=on expired"}},
		{"the same, and then a newer one", func(r *rcpt) {
			r.cmd(2, "on")
			r.cmd(3, "off")
			r.cmd(4, "on")
			r.read(5, "on", 2.5)
			r.read(6, "on", 5.5)
			r.settle(40)
		}, 0, []string{"1 l3.power=on replaced", "2 l3.power=off replaced", "3 l3.power=on confirmed"}},
		{"an old reading of the same value", func(r *rcpt) { r.cmd(2, "on"); r.read(3, "on", 1); r.settle(40) }, 1, []string{"1 l3.power=on expired"}},
		{"an old reading that comes after the grace", func(r *rcpt) { r.cmd(2, "on"); r.read(40, "on", 1) }, 1, []string{"1 l3.power=on expired"}},
		{"a reading from the same moment", func(r *rcpt) { r.cmd(2, "on"); r.read(3, "on", 2); r.settle(40) }, 1, []string{"1 l3.power=on expired"}},
		{"a reading with no time", func(r *rcpt) { r.cmd(2, "on"); r.read(3, "on", 0); r.settle(40) }, 1, []string{"1 l3.power=on expired"}},
		{"one receipt for each, and no second", func(r *rcpt) {
			r.cmd(2, "on")
			r.read(3, "on", 2.5)
			r.read(4, "on", 3.5)
			r.settle(40)
			r.settle(80)
		}, 0, []string{"1 l3.power=on confirmed"}},
	} {
		t.Run(c.what, func(t *testing.T) {
			r := newRcpt(t)
			c.do(r)
			r.want(c.what, c.surprises, c.want...)
			if len(r.h.sent) != len(r.h.pend) {
				t.Errorf("%d numbers, %d commands wait", len(r.h.sent), len(r.h.pend))
			}
		})
	}
}

// An old reading is no receipt, and the world may still believe it.
func TestAnOldReadingIsStillBelieved(t *testing.T) {
	r := newRcpt(t)
	r.cmd(2, "on")
	r.read(3, "on", 1)
	if v := r.h.W.Var("l3", "power"); v.Src.Kind != "sensor" || len(r.got) != 0 || r.h.pend["l3.power"] == nil {
		t.Errorf("source %s, receipts %q, waits %v", v.Src.Kind, r.got, r.h.pend["l3.power"] != nil)
	}
}

// Off, and for a command with no number, a reading confirms as it always did, and there is no receipt.
func TestNoReceiptWhenOffOrWithNoNumber(t *testing.T) {
	for _, on := range []bool{false, true} {
		r := newRcpt(t)
		r.h.Receipts = on
		e := Event{At: 2, Kind: "command", ID: "l3", Var: "power", Value: "on"}
		if !on {
			e.Seq = 7
		}
		if _, err := r.h.Apply(e); err != nil {
			t.Fatal(err)
		}
		r.read(3, "on", 1)
		r.settle(40)
		r.want(fmt.Sprintf("receipts on %v", on), 0)
	}
}

func TestAReplayGivesTheSameReceipts(t *testing.T) {
	r := newRcpt(t)
	r.cmd(2, "on")
	r.cmd(3, "off")
	r.read(4, "off", 3.5)
	r.cmd(10, "on")
	r.settle(60)
	r.cmd(70, "off")
	again := newRcpt(t)
	for _, e := range r.log {
		again.apply(e)
	}
	if !reflect.DeepEqual(r.got, again.got) || len(r.got) != 3 || r.h.Hash() != again.h.Hash() {
		t.Errorf("%q, then %q; hashes %s %s", r.got, again.got, r.h.Hash(), again.h.Hash())
	}
}

// A restart in between: the number is in the snapshot, so the command still gets its receipt. The hash has it too.
func TestANumberOutlivesARestart(t *testing.T) {
	r := newRcpt(t)
	r.cmd(1, "off")
	n := r.cmd(2, "on")
	r.got = nil
	snap, err := r.h.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	back := newRcpt(t)
	back.seq = r.seq
	if err := back.h.Restore(snap); err != nil || back.h.Hash() != r.h.Hash() {
		t.Fatalf("restored: %v, hashes %s %s", err, back.h.Hash(), r.h.Hash())
	}
	if back.h.Hash() == back.h.hash(false) {
		t.Error("the number is not in the hash")
	}
	back.read(3, "on", 2.5)
	back.want("after a restart", 0, fmt.Sprintf("%d l3.power=on confirmed", n))

	// turned off again: the snapshot is still read, and its command confirms as it always did
	off := newRcpt(t)
	off.h.Receipts = false
	if err := off.h.Restore(snap); err != nil || len(off.h.sent) != 0 {
		t.Fatalf("restored with them off: %v, %d numbers", err, len(off.h.sent))
	}
	off.read(3, "on", 0)
	off.want("off", 0)
}

// Turned on over a snapshot from before: its command has no number, and gets no receipt; the next one does.
func TestAnOldSnapshotsCommandGetsNoReceipt(t *testing.T) {
	old := newRcpt(t)
	old.h.Receipts = false
	old.cmd(2, "on")
	snap, err := old.h.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	r := newRcpt(t)
	r.seq = old.seq
	if err := r.h.Restore(snap); err != nil {
		t.Fatal(err)
	}
	r.read(3, "on", 0)
	r.want("its command", 0)
	n := r.cmd(10, "off")
	r.read(11, "off", 10.5)
	r.want("the next", 0, fmt.Sprintf("%d l3.power=off confirmed", n))
}
