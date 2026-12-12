package home

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// ── the devices people carry: a constellation, for those who asked ──
//
// A phone or a watch near her says somebody may be here, and how near (its signal strength, RSSI). A device's
// identifier is personal data: the world keeps a device only when its person linked it to themselves (they said she
// may know them by it: a statement "of", with who said it and in which turn), and forgets it, with all it saw, when
// they take that back. A device nobody linked is never written here (the host keeps it a minute in memory, to find
// which one a person who opts in carries, and drops it). The key is the host's, opaque (a salted hash), never the
// device's own address.
//
// What is kept per linked device: its RSSI as a reading (dBm, following its latest level) and when it was last
// seen. A constellation is a person's devices seen lately; the log's seen events, beside the dialogue's turns, let
// presence and conversation be compared later.

// DevicePrefix names a linked device's entry; DeviceOf the statement that links it.
const (
	DevicePrefix = "device_"
	DeviceOf     = "of"
)

// rssi reading: noise variance (dB²) and how fast the level may wander (dB²/s).
const rssiR, rssiQ = 36.0, 4.0

// Link: PERSON (who said so, in the turn REF) links the device KEY to the entry OF (themselves); OF "" takes the link
// back and forgets the device.
func (h *Home) Link(person, key, of, ref string, now float64) error {
	if key == "" || strings.ContainsAny(key, ". ") {
		return fmt.Errorf("home: link: a device key is one word")
	}
	h.W.Lock()
	defer h.W.Unlock()
	id := DevicePrefix + key
	if e := h.W.Entries[id]; e != nil && e.Attrs["uid"] != "" {
		return fmt.Errorf("home: link: %s is a device of the home, not one a person carries", id)
	}
	if of == "" {
		delete(h.W.Entries, id) // forgotten, with what it saw
		return nil
	}
	if h.W.Entries[id] == nil {
		h.W.Add(&sw.Entry{ID: id, Kind: sw.KThing, Name: "a device"})
	}
	_, err := h.W.Tell(person, id, DeviceOf, of, ref, 0, now)
	return err
}

// Seen: the device KEY was seen at RSSI dBm (VIA: ble, lan, …). A device nobody linked is refused: nothing of it is kept.
func (h *Home) Seen(key string, rssi float64, via string, now float64) error {
	h.W.Lock()
	defer h.W.Unlock()
	id := DevicePrefix + key
	if _, ok := h.W.Told(id, DeviceOf, now); !ok {
		return fmt.Errorf("home: seen: device %s is linked to nobody", key)
	}
	if h.W.Var(id, "rssi") == nil {
		h.W.Declare(id, "rssi", sw.VGauss, nil, nil)
	}
	v := h.W.Var(id, "rssi")
	if v.G.Known {
		v.G.Predict(now-v.At, rssiQ)
	}
	h.W.ObserveGauss(id, "rssi", rssi, rssiR, 0, sw.Source{Kind: "sensor", Who: via}, now)
	return nil
}

// Sighting is one linked device as last seen.
type Sighting struct {
	Device string  `json:"device"` // its entry
	Of     string  `json:"of"`     // whose
	RSSI   float64 `json:"rssi"`   // dBm, its level now
	At     float64 `json:"at"`
}

// Constellation: the linked devices seen within the last WITHIN seconds, by person (each strongest first).
func (h *Home) Constellation(now, within float64) map[string][]Sighting {
	h.W.Lock()
	defer h.W.Unlock()
	out := map[string][]Sighting{}
	for id, e := range h.W.Entries {
		if !strings.HasPrefix(id, DevicePrefix) {
			continue
		}
		of, ok := h.W.Told(id, DeviceOf, now)
		v := e.Vars["rssi"]
		if !ok || v == nil || !v.G.Known || now-v.At > within {
			continue
		}
		out[of.Value] = append(out[of.Value], Sighting{Device: id, Of: of.Value, RSSI: v.G.Mean, At: v.At})
	}
	for _, s := range out {
		sort.Slice(s, func(i, j int) bool { return s[i].RSSI > s[j].RSSI })
	}
	return out
}

func rssiOf(v string) (float64, error) {
	x, err := strconv.ParseFloat(v, 64)
	if err != nil || x > 0 || x < -130 {
		return 0, fmt.Errorf("home: seen: %q is no RSSI (dBm, -130 to 0)", v)
	}
	return x, nil
}
