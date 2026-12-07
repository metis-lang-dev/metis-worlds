package home

import (
	"fmt"
	"strconv"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// ── machine: how warm the machine she runs on is ──
//
// A provider reads the machine's temperature (a Raspberry Pi in a closed office, a PC) and its limit, the person's
// setting on that provider (the maintainer, 2026-12-07). It is hers, not a room's: a variable of her own entry, never a
// room's thermometer. The port overheating is the probability that the machine is past its limit now; the rules read
// it as an occasion (a hazard: said at once, quiet or not). A log with no machine event replays to the same world.

// Machine is the machine's temperature (°C), MachineLimit the provider's limit for it, both on Self.
const (
	Machine      = "machine_c"
	MachineLimit = "machine_limit_c"
)

const (
	machineR = 1.0  // a sensor's noise variance (°C²)
	machineQ = 0.02 // its drift per second (°C²/s): a minute without a reading makes it 1.1 °C less sure
)

// SetMachine: the machine is at C °C by REF (the sensor), against LIMIT (0: none set, the last stays).
func (h *Home) SetMachine(c, limit float64, ref string, now float64) error {
	if c < -40 || c > 150 || limit < 0 || limit > 150 {
		return fmt.Errorf("home: machine %.1f °C, limit %.1f: out of range", c, limit)
	}
	h.W.Lock()
	defer h.W.Unlock()
	w := h.W
	if w.Entries[Self] == nil {
		w.Add(&sw.Entry{ID: Self, Kind: sw.KAgent, Name: "Nina"})
	}
	if w.Var(Self, Machine) == nil {
		w.Declare(Self, Machine, sw.VGauss, nil, nil)
	}
	v := w.Var(Self, Machine)
	if v.G.Known {
		v.G.Predict(now-v.At, machineQ)
	}
	w.ObserveGauss(Self, Machine, c, machineR, 0, sw.Source{Kind: "sensor", Who: ref}, now)
	if limit > 0 {
		if w.Var(Self, MachineLimit) == nil {
			w.Declare(Self, MachineLimit, sw.VGauss, nil, nil)
		}
		l := w.Var(Self, MachineLimit)
		l.G = sw.Gauss{Known: true, Mean: limit, Var: 0}
		l.Src, l.At = sw.Source{Kind: "config", Who: ref}, now
	}
	return nil
}

// machinePort: overheating, the probability that the machine is past its limit. No key until both are known.
func (h *Home) machinePort() {
	w := h.W
	h.B.Offer(&sw.Port{Name: "overheating", Keys: func() [][]string {
		if _, _, ok := h.machine(); !ok {
			return nil
		}
		return [][]string{{}}
	}, Src: func([]string) sw.Source {
		if v := w.Var(Self, Machine); v != nil {
			return v.Src
		}
		return sw.Source{}
	}, P: func([]string) (float64, bool) { return h.overheating() }})
}

// Machine: the machine's temperature and its limit now, and whether both are known (the lock is taken).
func (h *Home) Machine() (c, limit float64, ok bool) {
	h.W.Lock()
	defer h.W.Unlock()
	return h.machine()
}

// Overheating: the probability that the machine is past its limit now (the lock is taken).
func (h *Home) Overheating() (float64, bool) {
	h.W.Lock()
	defer h.W.Unlock()
	return h.overheating()
}

func (h *Home) machine() (float64, float64, bool) {
	v, l := h.W.Var(Self, Machine), h.W.Var(Self, MachineLimit)
	if v == nil || l == nil || !v.G.Known || !l.G.Known {
		return 0, 0, false
	}
	return v.G.Mean, l.G.Mean, true
}

func (h *Home) overheating() (float64, bool) {
	v, l := h.W.Var(Self, Machine), h.W.Var(Self, MachineLimit)
	if v == nil || l == nil || !v.G.Known || !l.G.Known {
		return 0, false
	}
	return 1 - v.G.PBelow(l.G.Mean), true
}

// machinePhrase: her own line for it ("" none).
func (h *Home) machinePhrase() string {
	c, limit, ok := h.machine()
	if !ok {
		return ""
	}
	s := "the machine I run on is at " + strconv.FormatFloat(c, 'f', 0, 64) + " °C (its limit " +
		strconv.FormatFloat(limit, 'f', 0, 64) + " °C)"
	if p, _ := h.overheating(); p >= 0.5 {
		s += ": it is overheating"
	}
	return s
}
