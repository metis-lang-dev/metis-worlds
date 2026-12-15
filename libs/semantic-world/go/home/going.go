package home

import (
	"maps"
	"slices"
	"sort"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// ── what goes on in a place: her rules' family going_on | still ──
//
// For each class a device keeps and each place the world knows, exactly one of going_on(J, S) and still(J, S) holds
// (nina-narratives ontology/behavior/influence: family going). Her rules read it with $ and never take it: her own
// begin waits for still, and "everything off here" asks only what goes on. Going on is what a device or a sensor
// there reports; anything else is still. A person's word that something goes on (cooking, with no device) stays a
// word (at), never a row of the family.

// Going is one row of the family in a place: a class a device keeps, and whether one goes on there now.
type Going struct {
	Class string `json:"class"`
	On    bool   `json:"on"`
}

// Sign is one of a device's readings that reports a class going on when it reads on (or playing): the host's, from
// its ports (a device's own power for the classes its port acts on it as; a port's sensor that signs a class, read as
// the device's reading of that name: a unit's heater, a window's contact).
type Sign struct {
	Class, Reading string
}

// Going: the family's rows in a place: the room or floor SEL names, else the whole home (her "here" when she does not
// know which room she is in: a class goes on here when it goes on in any room); a room by its id too. Its devices are
// the home map's (a ventilation unit) as well as those discovered. KEPT: her classes a device keeps
// (nina-narratives activity: kept). Each has a row in a place the world knows: it goes on there when one of its
// devices' signs reads on, and it is still otherwise, device or not (not going on is a fact of the place). SIGNS is the
// host's, from its ports. A place the world does not know has no rows. → in the classes' order.
func (h *Home) Going(sel Selection, kept []string, signs func(Selected) []Sign) []Going {
	h.W.Lock()
	defer h.W.Unlock()
	var ids []string
	device := func(e *sw.Entry) bool { return e != nil && e.Kind == sw.KDevice } // discovered, or the home map's (a unit)
	if r := h.W.Entries[sel.Room]; r != nil && r.Kind == sw.KPlace && sel.Room != "home" || sel.Room == "" && sel.Floor == "" {
		for _, id := range slices.Sorted(maps.Keys(h.W.Entries)) { // a room by its id (a question's frame), or the home
			if e := h.W.Entries[id]; device(e) && (sel.Room == "" || e.In == sel.Room) {
				ids = append(ids, id)
			}
		}
	} else {
		f := h.resolve(Selection{Room: sel.Room, Floor: sel.Floor, Home: sel.Room == "" && sel.Floor == ""})
		if f.Scope == "none" {
			return nil
		}
		ids = f.ids
	}
	on := map[string]bool{}
	for _, id := range ids {
		e := h.W.Entries[id]
		for _, s := range signs(selectedOf(e)) {
			if h.is(e, s.Reading, "on") || h.is(e, s.Reading, "playing") {
				on[s.Class] = true
			}
		}
	}
	out := make([]Going, 0, len(kept))
	for _, c := range kept {
		out = append(out, Going{c, on[c]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Class < out[j].Class })
	return slices.CompactFunc(out, func(a, b Going) bool { return a.Class == b.Class })
}

// selectedOf: a device as a selection names it.
func selectedOf(e *sw.Entry) Selected {
	a := e.Attrs
	return Selected{Handle: a["handle"], Entity: a["entity"], DeviceClass: a["device_class"], Kind: a["class"]}
}
