package home

import (
	"fmt"
	"strings"
)

// A discovered home's handles: the one name each floor, room, device and setting is called by, built from where it
// is and what it is, in the provider's own words (nina-narratives methodology/HOME-MODEL.md §4):
//
//	room    := [floor "_"] area              upper_bedroom
//	device  := room "_" device               upper_bedroom_lamp        (a device with no room: the device part alone)
//	setting := device "_" entity             ground_living_room_diffuser_intensity
//
// Nothing is numbered and no pool is bound. The world gives the handles, because it is the one place where every
// provider's discovery meets and a handle must be one thing across all of them. A handle is derived, never an
// identity: an entry's identity is its provider's own id (uid), so a thing renamed at its provider keeps its entry,
// its beliefs and its watches, and takes a new handle.

// fold: letters to their plain Latin ones (no dependency for Unicode decomposition: the common Latin letters).
var fold = func() map[rune]string {
	m := map[rune]string{'ß': "ss", 'æ': "ae", 'Æ': "ae", 'œ': "oe", 'Œ': "oe", 'ø': "o", 'Ø': "o", 'đ': "d", 'Đ': "d",
		'ł': "l", 'Ł': "l", 'þ': "th", 'Þ': "th", 'ð': "d", 'Ð': "d", 'ı': "i", 'ĳ': "ij", 'Ĳ': "ij", 'ŉ': "n"}
	for plain, set := range map[string]string{
		"a": "àáâãäåāăąǎÀÁÂÃÄÅĀĂĄǍ", "c": "çćĉċčÇĆĈĊČ", "d": "ďĎ", "e": "èéêëēĕėęěÈÉÊËĒĔĖĘĚ", "g": "ĝğġģĜĞĠĢ",
		"h": "ĥħĤĦ", "i": "ìíîïĩīĭįǐÌÍÎÏĨĪĬĮİǏ", "j": "ĵĴ", "k": "ķĶ", "l": "ĺļľŀĹĻĽĿ", "n": "ñńņňÑŃŅŇ",
		"o": "òóôõöōŏőǒÒÓÔÕÖŌŎŐǑ", "r": "ŕŗřŔŖŘ", "s": "śŝşšșŚŜŞŠȘ", "t": "ţťŧțŢŤŦȚ", "u": "ùúûüũūŭůűųǔÙÚÛÜŨŪŬŮŰŲǓ",
		"w": "ŵŴ", "y": "ýÿŷÝŸŶ", "z": "źżžŹŻŽ"} {
		for _, r := range set {
			m[r] = plain
		}
	}
	return m
}()

// part: one part of a handle: TEXT in lower-case plain letters and digits, every run of anything else one '_'. An
// empty part is its type's WORD ("room", "device", …).
func part(text, word string) string {
	var b strings.Builder
	gap := false
	for _, r := range text {
		s := string(r)
		if f, ok := fold[r]; ok {
			s = f
		}
		for _, c := range strings.ToLower(s) {
			if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
				if gap && b.Len() > 0 {
					b.WriteByte('_')
				}
				gap = false
				b.WriteRune(c)
			} else {
				gap = true
			}
		}
	}
	if b.Len() == 0 {
		return word
	}
	return b.String()
}

// without: S without the words of LEAD at its front ("living_room" off "living_room_light" → "light"); S when they
// are not there; "" when nothing is left.
func without(lead, s string) string {
	if s == lead {
		return ""
	}
	if lead != "" && strings.HasPrefix(s, lead+"_") {
		return s[len(lead)+1:]
	}
	return s
}

// namer gives the handles of one naming pass: unique across every type. Two things that come to one handle are a
// finding: the second takes _2, in the order the things are named (a provider's own order).
type namer struct {
	taken    map[string]string // handle → what took it ("room Kitchen")
	findings []string
}

func (n *namer) give(name, what string) string {
	if n.taken == nil {
		n.taken = map[string]string{}
	}
	if _, ok := n.taken[name]; !ok {
		n.taken[name] = what
		return name
	}
	i := 2
	for ; n.taken[fmt.Sprintf("%s_%d", name, i)] != ""; i++ {
	}
	got := fmt.Sprintf("%s_%d", name, i)
	n.findings = append(n.findings, fmt.Sprintf("%s and %s come to the same name %s: the second is %s (name one of them apart at its provider)",
		n.taken[name], what, name, got))
	n.taken[got] = what
	return got
}

func (n *namer) floor(said string) string { return n.give(part(said, "floor"), "floor "+said) }

// room: FLOOR is the floor's handle, or "" (a home of one floor, or an area on none).
func (n *namer) room(said, floor string) string {
	a := part(said, "room")
	if floor != "" {
		if a = without(floor, a); a == "" {
			a = "room"
		}
		a = floor + "_" + a
	}
	return n.give(a, "room "+said)
}

// device: ROOM is the room's handle ("" none), AREA the room's own words (a device's name often repeats them:
// "Living room light" in Living room), KIND the word for a device named exactly as its room.
func (n *namer) device(said, room, area, kind string) string {
	d := part(said, "device")
	if room == "" {
		return n.give(d, "device "+said)
	}
	a := part(area, "room")
	d = without(room, d)                // the whole room's handle ("upper_bedroom_light" on the upper floor)
	for d != "" && without(a, d) != d { // or the area's alone, as often as it is said ("Garage garage door")
		d = without(a, d)
	}
	if d == "" {
		d = kind
	}
	return n.give(room+"_"+d, "device "+said)
}

// setting: SAID is the setting's own name ("Intensity") or its full one ("Living room diffuser Intensity").
func (n *namer) setting(said, device, deviceSaid string) string {
	e := without(part(deviceSaid, "device"), part(said, "setting"))
	if e == "" {
		e = "setting"
	}
	return n.give(device+"_"+e, "setting "+said+" of "+device)
}
