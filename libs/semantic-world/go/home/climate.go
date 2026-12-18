package home

import (
	"encoding/json"
	"strings"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// ── a discovered room's climate, and what the world sees happen besides a room's presence ──
//
// A provider names a room's own readings as it names its presence sensor: the thermometer and the hygrometer in it
// (DRoom.Temperature, DRoom.Humidity). The world reads them as it reads a mapped room's: a Gaussian each, wandering
// between readings, unknown once it has wandered too far. What the rules see of them is the frame's
// subject_climate(C): of the rooms where the subject is, how likely any of them is cold, warm or humid, by the home's
// thresholds (or a person's goal for the room).
//
// The world says what happened, with its subject, at a settle (Out.Occurred):
//
//	a room      vacated, entered         its presence (the world's own watches; a room with a presence sensor)
//	            got_cold, got_warm,      its temperature or humidity crossed the home's threshold (the world's own
//	            got_humid                watches, the threshold's band their hysteresis; a room with the reading)
//	a device    lost, back               it stopped answering, it answers again (read as it is said: unavailable
//	                                     makes every belief of it unsure, its reach too, and a watch reads nothing
//	                                     unsure)
//	            turned_on, turned_off,   someone else changed it: a reading that differs from the last one read,
//	            opened, shut, played,    with no command of hers waiting on it. A change she ordered is a receipt,
//	            paused, stopped          not an occurrence; neither is the first reading, nor one after the device
//	                                     was away or her command went unconfirmed (what it was is not known then)
//
// An occurrence is a moment, not a level: each is said once, at the settle after it happened.

// Climates are what a room's climate can be, as the frame reads it.
var Climates = []string{"cold", "warm", "humid"}

// changed: a device variable's new reading → the occurrence it is when someone else made it so.
var changed = map[[2]string]string{
	{"power", "on"}: "turned_on", {"power", "off"}: "turned_off",
	{"motion", "open"}: "opened", {"motion", "shut"}: "shut",
	{"playback", "playing"}: "played", {"playback", "paused"}: "paused", {"playback", "idle"}: "stopped",
}

// climateWatch: a room's occurrence → its variable, which side of the threshold, the threshold's name, and its
// default level and hysteresis (the map's thresholds: [on, off]; one value: the default hysteresis around it).
var climateWatch = map[string]struct {
	variable, side, th string
	level, margin      float64
}{
	"got_cold":  {"temperature", "below", "room_cold_c", 19, 0.5},
	"got_warm":  {"temperature", "above", "room_warm_c", 26, 0.5},
	"got_humid": {"humidity", "above", "humid_pct", 65, 3},
}

// band: a threshold as a watch takes it: the middle of its two values and half their gap; one value: it, and MARGIN.
func (m *Map) band(name string, def, margin float64) (level, mg float64) {
	var v []float64
	if json.Unmarshal(m.Thresholds[name], &v) != nil || len(v) == 0 {
		return def, margin
	}
	if len(v) == 1 || v[0] == v[1] {
		return v[0], margin
	}
	lo, hi := v[0], v[1]
	if lo > hi {
		lo, hi = hi, lo
	}
	return (lo + hi) / 2, (hi - lo) / 2
}

// climate: how likely ROOM is C (cold, warm, humid), and whether it is known: by the home's thresholds, or from a
// person's goal for the room by the goal's margin. A mapped room's ports and a subject's frame read it alike.
func (h *Home) climate(room, c string) (float64, bool) {
	w, m := h.W, h.M
	switch c {
	case "cold", "warm":
		v, ok := h.gaussKnown(room, "temperature")
		if !ok {
			return 0, false
		}
		below := c == "cold"
		at := m.th("room_warm_c", 26)
		if below {
			at = m.th("room_cold_c", 19)
		}
		if g, ok := w.Goal(room, "temperature"); ok { // under the goal or over it by the margin
			if at = g + m.th("goal_margin_c", 1); below {
				at = g - m.th("goal_margin_c", 1)
			}
		}
		p := v.G.PBelow(at)
		if !below {
			p = 1 - p
		}
		return p, true
	case "humid":
		v, ok := h.humidityKnown(room)
		if !ok {
			return 0, false
		}
		at := m.th("humid_pct", 65)
		if g, ok := w.Goal(room, "humidity"); ok {
			at = g + m.th("goal_margin_pct", 5)
		}
		return 1 - v.G.PBelow(at), true
	}
	return 0, false
}

// worldWatches sets the world's own watches on a discovered room, and takes off those it no longer has the reading
// for: its presence, its climate.
func (h *Home) worldWatches(id string) {
	w := h.W
	e := w.Entries[id]
	set := func(what string, ok bool, wt sw.Watch) {
		slot := what + ":" + id
		if !ok {
			w.Watches.Cancel(worldOwner, slot)
			return
		}
		if old, had := w.Watches.Get(worldOwner, slot); had && old.Key == wt.Key && old.Level == wt.Level && old.Margin == wt.Margin {
			return
		}
		wt.Owner, wt.Slot = worldOwner, slot
		w.Watches.Set(wt)
	}
	if discovered(e, classRoom) {
		sensed := e.Attrs["radar"] != ""
		set("vacated", sensed, sw.Watch{Subject: "someone in the " + e.Name, Key: sw.Key(id, "presence"), To: "no", Margin: 0.2})
		set("entered", sensed, sw.Watch{Subject: "someone in the " + e.Name, Key: sw.Key(id, "presence"), To: "yes", Margin: 0.2})
		for _, what := range allKeys(climateWatch) {
			c := climateWatch[what]
			level, margin := h.M.band(c.th, c.level, c.margin)
			reads := e.Attrs["thermo"] != ""
			if c.variable == "humidity" {
				reads = e.Attrs["hygro"] != ""
			}
			reads = reads || h.wired().reads[sw.Key(id, c.variable)] // a device's measure of it (wiring: measured)
			set(what, reads, sw.Watch{Subject: "the " + e.Name + "'s " + c.variable, Key: sw.Key(id, c.variable),
				Thresh: c.side, Level: level, Margin: margin, To: "in"})
		}
	}
}

// lastRead: what VARIABLE of a discovered device was last read as, when that is known: a sensor's reading, not a
// command's prediction, more likely than not, and not unsure (away, or its command unconfirmed).
func (h *Home) lastRead(id, variable string) (string, bool) {
	v := h.W.Var(id, variable)
	if v == nil || v.Kind != sw.VCat || v.Unsure || v.Src.Kind != "sensor" {
		return "", false
	}
	top, p := v.Top()
	return top, p > 0.5
}

// waiting: whether a command of hers waits on any of the device's variables (a player she told to play turns on;
// a light she set the brightness of turns on: neither is someone else's change).
func (h *Home) waiting(id string) bool {
	if h.slotHers { // her command on her map's name for the device this reading is of
		return true
	}
	for k := range h.pend {
		if strings.HasPrefix(k, id+".") {
			return true
		}
	}
	return false
}

// foundChange: a discovered device's reading VALUE of VARIABLE, about to be folded in; WAS what was last read and
// whether it was known; HERS whether a command of hers waited on the device. Someone else's change is an occurrence.
func (h *Home) foundChange(id, variable, value, was string, known, hers bool, now float64) {
	what, ok := changed[[2]string{variable, value}]
	if !ok || hers || !known || was == value {
		return
	}
	h.happened = append(h.happened, Occurrence{What: what, Subject: Selection{Device: h.W.Entries[id].Attrs["handle"]}, At: now})
}

// answered: whether a discovered device was last read as answering, and whether that is known (read at all).
func (h *Home) answered(id string) (yes, known bool) {
	v := h.W.Var(id, "reach")
	if v == nil || v.Src.Kind == "prior" {
		return false, false
	}
	return sw.P(v.Odds) >= 0.5, true
}

// foundReach: a discovered device that answered and does not now, or did not and does now, is an occurrence.
func (h *Home) foundReach(id string, was, known, now bool, at float64) {
	if !known || was == now || !isDevice(h.W.Entries[id]) {
		return
	}
	what := "lost"
	if now {
		what = "back"
	}
	h.happened = append(h.happened, Occurrence{What: what, Subject: Selection{Device: h.W.Entries[id].Attrs["handle"]}, At: at})
}
