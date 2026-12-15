package home

import "sort"

// ── what goes on in a place: her rules' family going_on | still ──
//
// For each class a port acts on and each place with a device of that kind, exactly one of going_on(J, S) and
// still(J, S) holds (nina-narratives ontology/behavior/influence: family going). Her rules read it with $ and never
// take it: her own begin waits for still (so already, else), and "everything off here" asks only what goes on. The
// world gives it from its devices' own readings and nothing else: a person's word that something goes on (cooking,
// with no device) stays a word (at), never a row of the family.

// Going is one row of the family in a place: a class a port acts on there, and whether one goes on now.
type Going struct {
	Class string `json:"class"`
	On    bool   `json:"on"`
}

// Going: the family's rows in a place: the room or floor SEL names, else the whole home (her "here" when she does not
// know which room she is in: a class goes on here when it goes on in any room). CLASSES is the host's, from
// its ports: the classes a port acts on for a device (none: the device gives no row). A class goes on there when
// one of its devices is read on (its power on, or playing); it is still when every one of its devices is read off.
// A class none of whose devices is read yet, and that none read on, gives no row: the world does not know. → in the
// classes' order.
func (h *Home) Going(sel Selection, classes func(Selected) []string) []Going {
	h.W.Lock()
	defer h.W.Unlock()
	on, read := map[string]bool{}, map[string]bool{}
	unread := map[string]bool{}
	where := Selection{Room: sel.Room, Floor: sel.Floor, Home: sel.Room == "" && sel.Floor == ""}
	for _, id := range h.resolve(where).ids {
		e := h.W.Entries[id]
		a := e.Attrs
		cs := classes(Selected{Handle: a["handle"], Entity: a["entity"], DeviceClass: a["device_class"]})
		goes := h.is(e, "power", "on") || h.is(e, "playback", "playing")
		known := goes || h.is(e, "power", "off") || h.is(e, "playback", "idle") || h.is(e, "playback", "paused")
		for _, c := range cs {
			switch {
			case goes:
				on[c] = true
			case known:
				read[c] = true
			default:
				unread[c] = true
			}
		}
	}
	var out []Going
	for c := range on {
		out = append(out, Going{c, true})
	}
	for c := range read {
		if !on[c] && !unread[c] {
			out = append(out, Going{c, false})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Class < out[j].Class })
	return out
}
