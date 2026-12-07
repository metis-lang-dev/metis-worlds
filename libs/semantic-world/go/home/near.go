package home

import (
	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// ── near: the owner's phone near her ──
//
// A Nina Pocket paired with this place is its owner's (the maintainer, 2026-12-07: "I am Groot"). Her machine's
// Bluetooth hears its code; a provider tells the world each time it is heard close enough (its own RSSI threshold).
// Not who is speaking: only that the owner is in the room, which the office takes as the approval of a lasting deed.
// Her belief fades when the phone is no longer heard: 0.95 when heard, 0.5 after a minute without it. The port
// owner_near; a log with no near event replays to the same world.

// OwnerNear is the variable on Self: her belief that the owner's phone is near.
const OwnerNear = "owner_near"

const (
	nearHeard = 0.95 // the belief when the phone is heard
	nearFade  = 60.0 // s unheard for it to fall to one half
	nearFloor = 0.05 // where the fading stops (a quiet world keeps its hash)
)

// SetNear: the owner's phone REF (the name it was paired under) heard at RSSI dBm.
func (h *Home) SetNear(rssi int, ref string, now float64) {
	h.W.Lock()
	defer h.W.Unlock()
	w := h.W
	if w.Entries[Self] == nil {
		w.Add(&sw.Entry{ID: Self, Kind: sw.KAgent, Name: "Nina"})
	}
	if w.Var(Self, OwnerNear) == nil {
		w.Declare(Self, OwnerNear, sw.VOdds, nil, nil)
	}
	v := w.Var(Self, OwnerNear)
	w.ObserveOdds(Self, OwnerNear, sw.LogOdds(nearHeard)-v.Odds, sw.Source{Kind: "sensor", Who: ref}, now)
	_ = rssi // the provider's threshold decided "close enough"; kept in its event for the log
}

// nearTick: unheard over DT, the belief falls (to one half in nearFade s), down to nearFloor.
func (h *Home) nearTick(dt, now float64) {
	v := h.W.Var(Self, OwnerNear)
	if v == nil {
		return
	}
	floor := sw.LogOdds(nearFloor)
	if v.Odds <= floor {
		return
	}
	rate := sw.LogOdds(nearHeard) / nearFade
	d := -rate * dt
	if v.Odds+d < floor {
		d = floor - v.Odds
	}
	h.W.ObserveOdds(Self, OwnerNear, d, v.Src, now)
}

// nearPort: owner_near, the probability that the owner's phone is near. No key until it was ever heard.
func (h *Home) nearPort() {
	w := h.W
	h.B.Offer(&sw.Port{Name: "owner_near", Keys: func() [][]string {
		if w.Var(Self, OwnerNear) == nil {
			return nil
		}
		return [][]string{{}}
	}, Src: func([]string) sw.Source {
		if v := w.Var(Self, OwnerNear); v != nil {
			return v.Src
		}
		return sw.Source{}
	}, P: func([]string) (float64, bool) {
		v := w.Var(Self, OwnerNear)
		if v == nil {
			return 0, false
		}
		return sw.P(v.Odds), true
	}})
}

// OwnerNearP: the probability that the owner's phone is near now, and whether it was ever heard (the lock is taken).
func (h *Home) OwnerNearP() (float64, bool) {
	h.W.Lock()
	defer h.W.Unlock()
	v := h.W.Var(Self, OwnerNear)
	if v == nil {
		return 0, false
	}
	return sw.P(v.Odds), true
}
