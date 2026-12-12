package home

import (
	"fmt"
	"strings"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// ── the plugins her home comes through: each one's own state, and its devices' feed ──
//
// A plugin brings devices (its sensors and switches), its bridge into this world (their readings) and its link to
// a service (an account, a cloud, a hub). Each is an entry of its own here, made at its first plugin event, with two
// categoricals set outright, as the host and the plugin said (nina-live docs/design/plugin-health.md; the user,
// 2026-12-11: "if Tuya is not logged in, or a source is not present, this should be relayed: the person, the
// director, everybody knows the state of the plugin"):
//
//	module  running | starting | failed | stopped           the host's word (its supervisor): its code runs or not
//	link    well | unset | unsigned | unreachable | refused the plugin's own self-check, else the host's inference:
//	                                                         its account and service work, it was never set up
//	                                                         (no account or key given yet: no fault, nothing lapsed),
//	                                                         it needs a sign-in again, its service cannot be
//	                                                         reached, its service refuses it
//
// REF is the words that said so (the plugin's own: what failed, and what fixes it), kept as given and said in its
// line. A plugin's state does not forget back to well: a lapsed sign-in stays lapsed until a word says otherwise.
//
// Its devices: the map names each device's provider (an entry's source; an entry with none is nobody's, never a
// first provider's: the user, 2026-12-11, no double layering), and each room's thermometer's (its reading's: the room's temperature and humidity, keyed "room.variable"). While a
// provider is down (its module not running, or its link not well) its devices are feed-down, as all of them were
// when Home Assistant was the one feed: no fresh reading can come, their beliefs relax, and their lines say whose
// they are and why. Another provider's devices are untouched.
//
// The port plugin(P, K): P's probability of K in {starting, failed, stopped, unset, unsigned, unreachable, refused}; a
// running, well plugin has no atom. A world with no plugin events has no plugin entry (the same hash as before).

// PluginPrefix makes a plugin's entry ID: plugin_<name>.
const PluginPrefix = "plugin_"

// Modules and Links are a plugin's states.
var (
	Modules = []string{"running", "starting", "failed", "stopped"}
	Links   = []string{"well", "unset", "unsigned", "unreachable", "refused"}
)

var pluginWords = map[string]map[string]string{
	"module": {"running": "running", "starting": "starting", "failed": "failed: it does not run", "stopped": "stopped"},
	"link": {"well": "works", "unset": "not set up yet", "unsigned": "not signed in: it needs a sign-in",
		"unreachable": "cannot be reached", "refused": "refuses it"},
}

// pluginDown are the values of each variable that put its devices' feed down.
var pluginDown = map[string]map[string]bool{
	"module": {"starting": true, "failed": true, "stopped": true},
	"link":   {"unset": true, "unsigned": true, "unreachable": true, "refused": true},
}

type pluginErr struct{ name, variable, value string }

func (e pluginErr) Error() string {
	return fmt.Sprintf("home: plugin %q %s %q (module: %s; link: %s; a name of letters, digits, - and _)", e.name,
		e.variable, e.value, strings.Join(Modules, ", "), strings.Join(Links, ", "))
}

func pluginName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// Plugin folds one plugin event in: plugin NAME's VARIABLE (module or link) is VALUE, REF the words that said so.
func (h *Home) Plugin(name, variable, value, ref string, now float64) error {
	h.W.Lock()
	defer h.W.Unlock()
	var values []string
	switch variable {
	case "module":
		values = Modules
	case "link":
		values = Links
	}
	ok := false
	for _, v := range values {
		ok = ok || v == value
	}
	if !ok || !pluginName(name) {
		return pluginErr{name, variable, value}
	}
	id := PluginPrefix + name
	w := h.W
	if w.Entries[id] == nil {
		w.Add(&sw.Entry{ID: id, Kind: sw.KThing, Name: "the " + name + " plugin", Attrs: map[string]string{"class": "plugin", "plugin": name}})
		w.Declare(id, "module", sw.VCat, Modules, nil)
		w.Declare(id, "link", sw.VCat, Links, nil)
	}
	was := h.pluginUp(name)
	who := "host"
	if variable == "link" {
		who = name
	}
	w.SetCat(id, variable, sw.Belief{value: 1}, sw.Source{Kind: "plugin", Who: who, Ref: ref}, now)
	if was && !h.pluginUp(name) { // its devices can be read no more: what they hold is no fresh reading
		for key, p := range h.prov {
			if p != name {
				continue
			}
			if id, n, one := strings.Cut(key, "."); one { // a room's reading: that variable
				if v := w.Var(id, n); v != nil && v.Src.Kind == "sensor" {
					v.Unsure = true
				}
				continue
			}
			for _, v := range w.Entries[key].Vars {
				if v.Src.Kind == "sensor" {
					v.Unsure = true
				}
			}
		}
	}
	return nil
}

// pluginUp: plugin name's devices can be read (no word of it yet, or running and well). Holds the lock.
func (h *Home) pluginUp(name string) bool {
	e := h.W.Entries[PluginPrefix+name]
	if name == "" || e == nil {
		return true
	}
	for _, n := range []string{"module", "link"} {
		v := e.Vars[n]
		if v == nil || v.Src.Kind == "prior" {
			continue
		}
		if top, _ := v.Top(); pluginDown[n][top] {
			return false
		}
	}
	return true
}

// up: device id's feed is up (the home's feed and its provider's). Holds the lock.
func (h *Home) up(id string) bool { return h.feedUp && h.pluginUp(h.prov[id]) }

// pluginPhrase: a plugin's line ("the tuya plugin's service: not signed in: it needs a sign-in (its words)"). The
// link is not said while the module does not run: the module's line says it.
func (h *Home) pluginPhrase(e *sw.Entry, name string, v *sw.Var) (sw.Phrase, bool) {
	words := pluginWords[name]
	if words == nil {
		return sw.Phrase{}, false
	}
	if name == "link" {
		if m := e.Vars["module"]; m != nil && m.Src.Kind != "prior" {
			if top, _ := m.Top(); top != "running" {
				return sw.Phrase{}, false
			}
		}
	}
	subject := e.Name
	if name == "link" {
		subject = e.Name + "'s service"
	}
	if v.Src.Ref != "" { // the words that said so, kept as given
		said := map[string]string{}
		for k, w := range words {
			said[k] = w
		}
		top, _ := v.Top()
		said[top] = words[top] + " (" + v.Src.Ref + ")"
		words = said
	}
	return sw.Phrase{Subject: subject, Words: words}, true
}

// deviceWhose: a device's (or a room reading's, "r1.temperature") subject, with its provider named while that
// provider is down ("study light (its plugin tuya: not signed in…)"). Holds the lock.
func (h *Home) deviceWhose(id, subject string) string {
	p := h.prov[id]
	if p == "" || h.pluginUp(p) {
		return subject
	}
	e := h.W.Entries[PluginPrefix+p]
	for _, n := range []string{"module", "link"} {
		if v := e.Vars[n]; v != nil && v.Src.Kind != "prior" {
			if top, _ := v.Top(); pluginDown[n][top] {
				return fmt.Sprintf("%s (its plugin %s: %s)", subject, p, pluginWords[n][top])
			}
		}
	}
	return subject
}

// Unwell: device (or room reading) id's provider, when it is down, and the words of why: its state and the plugin's
// own words, with what fixes it ("tuya: not signed in: it needs a sign-in (its token was refused; sign in again
// on her Settings, Tuya)"). Her rules refuse a deed on such a device (it is not ok: light_missing, unit_missing);
// the host adds these words to the refusal by the device's key, never rebuilding them.
func (h *Home) Unwell(id string) (name, words string, down bool) {
	h.W.Lock()
	defer h.W.Unlock()
	p := h.prov[id]
	if p == "" || h.pluginUp(p) {
		return "", "", false
	}
	e := h.W.Entries[PluginPrefix+p]
	for _, n := range []string{"module", "link"} {
		if v := e.Vars[n]; v != nil && v.Src.Kind != "prior" {
			if top, _ := v.Top(); pluginDown[n][top] {
				words = "its plugin " + p + ": " + pluginWords[n][top]
				if v.Src.Ref != "" {
					words += " (" + v.Src.Ref + ")"
				}
				name = p
				if d := h.W.Entries[id]; d != nil {
					words = d.Name + ", " + words
				}
				return name, words, true
			}
		}
	}
	return "", "", false
}

// pluginPort: plugin(P, K), plugin P's probability of K (a state that puts its devices down).
func (h *Home) pluginPort() {
	w := h.W
	varOf := func(k string) string {
		if pluginDown["module"][k] {
			return "module"
		}
		return "link"
	}
	// no sum rule (One): a plugin's module and its link are two categoricals, and K spans both
	h.B.Offer(&sw.Port{Name: "plugin", Keys: func() [][]string {
		var out [][]string
		for _, id := range sortedEntries(w) {
			e := w.Entries[id]
			if e.Attrs["class"] != "plugin" {
				continue
			}
			for _, k := range []string{"starting", "failed", "stopped", "unset", "unsigned", "unreachable", "refused"} {
				out = append(out, []string{e.Attrs["plugin"], k})
			}
		}
		return out
	}, Src: func(a []string) sw.Source {
		if v := w.Var(PluginPrefix+a[0], varOf(a[1])); v != nil {
			return v.Src
		}
		return sw.Source{}
	}, P: func(a []string) (float64, bool) {
		v := w.Var(PluginPrefix+a[0], varOf(a[1]))
		if v == nil || v.Src.Kind == "prior" {
			return 0, false
		}
		return v.P(a[1]), true
	}})
}
