package semworld

// A member's subject and its deed (metis-worlds DESIGN.md §11): which part of the domain a matter is about, as the
// world resolved it, and what a rule decided about it: the orders to the providers and what was left, with why. A
// home's subject is a device, a room, a floor or the home; another domain names its own parts in the same fields.

// Selection is which part of the domain (a home's, a cabin's) a subject is: the first of device, room, floor, home that is given. A name is a
// handle, or the words a thing is called by, when they are one thing's.
type Selection struct {
	Device string   `json:"device,omitempty"` // a device or a setting
	Room   string   `json:"room,omitempty"`
	Floor  string   `json:"floor,omitempty"`
	Home   bool     `json:"home,omitempty"`
	Kind   string   `json:"kind,omitempty"`   // only its devices of this kind
	Except []string `json:"except,omitempty"` // rooms and devices left out
}

// Empty: nothing is named.
func (s Selection) Empty() bool { return s.Device == "" && s.Room == "" && s.Floor == "" && !s.Home }

// Subject is a member's subject: the selection, and for an act that sets something, what and to which value.
type Subject struct {
	Member string    `json:"member"`
	Sel    Selection `json:"sel"`
	What   string    `json:"what,omitempty"`  // the level's, the mode's name
	Value  string    `json:"value,omitempty"` // the value asked for
}

// Framed is a subject as the world resolved it.
type Framed struct {
	Scope   string   `json:"scope"`
	Name    string   `json:"name,omitempty"`    // the handle of what was named ("" the home, or nothing found)
	Members []string `json:"members,omitempty"` // its devices (or its setting), by handle
	IDs     []string `json:"-"`                 // its devices by the world's ids (the domain's own: never kept)
}

// Deed is what a rule decided about its member's subject.
type Deed struct {
	Act    string `json:"act,omitempty"`    // "": only the mark
	Kind   string `json:"kind,omitempty"`   // only the subject's devices of this kind
	Only   string `json:"only,omitempty"`   // only those the member marked with this act
	What   string `json:"what,omitempty"`   // the subject's, when not given
	Value  string `json:"value,omitempty"`  // the subject's, when not given
	Mark   string `json:"mark,omitempty"`   // mark what the deed gave an order with this act (its own, as a rule)
	Unmark string `json:"unmark,omitempty"` // take this act's mark off what is now as the deed leaves it
}

// Order is one device's part of a deed: what its provider is asked.
type Order struct {
	ID     string `json:"id"`
	Handle string `json:"handle"`
	Entity string `json:"entity"`
	Source string `json:"source"`
	Kind   string `json:"kind"`
	Act    string `json:"act"`
	What   string `json:"what,omitempty"`  // set: the level's, the mode's name ("value": a setting's)
	Value  string `json:"value,omitempty"` // set: the value
	Var    string `json:"var,omitempty"`   // the variable its command waits on ("" none): a refusal names it
}

// Left is a device of the subject a deed did not act on, and why: cannot | unreachable | already | unfit.
type Left struct {
	Handle string `json:"handle"`
	Why    string `json:"why"`
}

// Occurrence is something the world saw happen, and what it is about.
type Occurrence struct {
	What    string    `json:"what"`
	Subject Selection `json:"subject"`
	At      float64   `json:"at"`
}

// Selected is one part a selection names: its handle, its provider's entity and that provider's device class.
type Selected struct {
	Handle, Entity, DeviceClass string
	Kind                        string // the world's class of the part (a home's light, tv, unit; a discovered one's kind)
}

// Going is one row of the family in a place: a class a part keeps, and whether one goes on there now.
type Going struct {
	Class string `json:"class"`
	On    bool   `json:"on"`
}

// Sign is one of a part's readings that reports a class going on when it reads on (or playing): the host's, from
// its ports (a part's own power for the classes its port acts on it as; a port's sensor that signs a class, read as
// the part's reading of that name: a unit's heater, a window's contact).
type Sign struct {
	Class, Reading string
}

// Sighting is one linked device of a person's (a phone) as last seen.
type Sighting struct {
	Device string  `json:"device"` // its entry
	Of     string  `json:"of"`     // whose
	RSSI   float64 `json:"rssi"`   // dBm, its level now
	At     float64 `json:"at"`
}

// DevicePrefix names a person's linked device's entry; DeviceOf the statement that links it to them.
const (
	DevicePrefix = "device_"
	DeviceOf     = "of"
)
