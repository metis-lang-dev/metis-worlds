package home

import "testing"

// A command its provider refused (Tuya's cloud: 2001; Pascal, 2026-12-12) is taken back: nothing happened, so the
// lamp is believed as it was before the command, the command ends refused and waits no more, the grace passes with
// no surprise; the same command again is no "already so". Two commands in a row, the second refused: as before both.
func TestARefusedCommandLeavesTheVariableAsBefore(t *testing.T) {
	r := newRcpt(t)
	r.read(1, "on", 1)
	before := *r.h.W.Var("l3", "power")
	seq := r.cmd(2, "off")
	if r.h.W.Var("l3", "power").P("off") < 0.5 {
		t.Fatal("CONTROL: the command is not believed")
	}
	r.apply(Event{At: 2.5, Kind: "refused", ID: "l3", Var: "power"})
	v := r.h.W.Var("l3", "power")
	if v.P("on") != before.P("on") || v.Src != before.Src || v.At != before.At || r.h.pend["l3.power"] != nil {
		t.Fatalf("after the refusal: %+v (before %+v), waits %v", *v, before, r.h.pend["l3.power"] != nil)
	}
	r.settle(2 + r.h.P.Grace + 1)
	r.want("refused", 0, fmtRcpt(seq, "l3.power=off refused"))
	r.cmd(10, "off")
	r.cmd(11, "on")
	r.apply(Event{At: 11.5, Kind: "refused", ID: "l3", Var: "power"})
	if v := r.h.W.Var("l3", "power"); v.P("on") != before.P("on") || v.Src != before.Src {
		t.Fatalf("two commands, the second refused: %+v", *v)
	}
	r.apply(Event{At: 12, Kind: "refused", ID: "l3", Var: "power"}) // nothing waits: nothing
}

func fmtRcpt(seq int64, rest string) string { return itoa(seq) + " " + rest }

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}
