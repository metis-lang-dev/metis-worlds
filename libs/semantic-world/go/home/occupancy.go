package home

import (
	"fmt"
	"math"
	"strconv"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// ── occupancy: how many people are in a room, and how sure ──
//
// nina-narratives methodology/OFFICE-SENSING.md 3.1 (s-4de01fc6). Anonymous: a filter over the count N in 0..OccMax
// of a room. Its evidence: the room's radar, a presence signal and not a count (on is likely with anybody there,
// and hardly more likely with a second); and the counts a scanner posts for the room (event count: the Bluetooth
// devices in the room's band, the addresses answering on the office network), each a Poisson of the room's own
// furniture and so many devices a person. The world is given counts only, never an address. Between readings,
// birth and death: each person leaves at a rate, arrivals come at a rate. Out: the ports occupied (P(N>=1)),
// company (P(N>=2)) and count_sure (one less the normalised entropy), which a premises' contract quantises (nobody,
// maybe_someone, someone; alone_or_none, maybe_several, several; unsure, sure). The plain rule to beat stays beside
// it: the port present, the radar's own belief.
//
// The furniture is learned, not given: a count while the radar has seen nobody for OccQuiet is the room's furniture
// (a belief of its own, which drifts slowly), and until it is known that count is no evidence of N. All its state is
// the world's variables (the snapshot is unchanged), and a room is counted from its first count event: a home with
// no scanner has no occupancy, and a log with no count event replays to the same world.

// Occupancy is the variable on a room: the belief over how many people are in it.
const Occupancy = "occupancy"

// OccMax is the most people a room's count holds (a prior: the office's; more are counted as OccMax).
const OccMax = 12

// The count sources a scanner posts (event count's ref), each with its furniture's variable on the room.
var countSources = map[string]string{"bluetooth": "furniture_bluetooth", "network": "furniture_network"}

// OccParams are the filter's priors (OFFICE-SENSING.md marks each a prior, to be replaced by calibration on the
// premises' own hand counts, 3.6; none comes from a story).
type OccParams struct {
	Arrive     float64            // arrivals a second (lambda), flat over the day until habit learns it (3.5)
	Leave      float64            // a person's leaving a second (mu)
	RadarFalse float64            // P(radar on | nobody)
	RadarMiss  float64            // P(radar off | one person); each further person misses a third as often
	PerPerson  map[string]float64 // devices a person brings, by count source
	Quiet      float64            // s of the radar seeing nobody after which a count is the furniture
	Drift      float64            // the furniture's wander (devices² / s)
	Period     float64            // s: the radar's state weighs as one look this often (its readings' correlation)
}

// DefaultOcc: an arrival every half hour, a two hours' stay, the radar's 0.02 / 0.15 of the design, one device a
// person on each source, half an hour's quiet. The radar's state is one look every five minutes, not one every
// 10 s step as the design multiplies it: a still person stays missed, and its readings are not independent. Taken
// as one every 10 s, its P(on | N) rising with N (0.85, 0.95 ...) alone made one person in the room three within
// ten minutes (0.95 / 0.85 sixty times over), whatever the counts said.
var DefaultOcc = OccParams{Arrive: 1.0 / 1800, Leave: 1.0 / 7200, RadarFalse: 0.02, RadarMiss: 0.15,
	PerPerson: map[string]float64{"bluetooth": 1, "network": 1}, Quiet: 1800, Drift: 1e-4, Period: 300}

func occValues() []string {
	out := make([]string, OccMax+1)
	for n := range out {
		out[n] = strconv.Itoa(n)
	}
	return out
}

// occVec: the belief as P(N=n) for n in 0..OccMax.
func occVec(v *sw.Var) []float64 {
	p := make([]float64, OccMax+1)
	for n := range p {
		p[n] = v.Cat[strconv.Itoa(n)]
	}
	return p
}

func occBelief(p []float64) sw.Belief {
	total := 0.0
	for _, x := range p {
		total += x
	}
	b := sw.Belief{}
	for n, x := range p {
		b[strconv.Itoa(n)] = math.Round(x/total*1e6) / 1e6
	}
	return b
}

// Count: the scanner counted N of a source (bluetooth: devices in the room's band; network: addresses answering) in
// ROOM. The first count of a room starts its occupancy.
func (h *Home) Count(room, source string, n int, now float64) error {
	furn, ok := countSources[source]
	if !ok {
		return fmt.Errorf("home: count of %q: a source is one of bluetooth, network", source)
	}
	if n < 0 {
		return fmt.Errorf("home: count %d: not a count", n)
	}
	h.W.Lock()
	defer h.W.Unlock()
	w := h.W
	if e := w.Entries[room]; e == nil || e.Kind != sw.KPlace || room == "home" {
		return fmt.Errorf("home: count in %q: no room of the map", room)
	}
	if w.Var(room, Occupancy) == nil {
		w.Declare(room, Occupancy, sw.VCat, occValues(), nil)
	}
	if w.Var(room, furn) == nil {
		w.Declare(room, furn, sw.VGauss, nil, nil)
	}
	src := sw.Source{Kind: "sensor", Who: source}
	if rd := h.radar[room]; rd != nil && !rd.on && h.feedUp && now-rd.since >= h.occ().Quiet {
		// nobody for a while: what is counted is the room's own (Poisson: its variance its mean)
		w.ObserveGauss(room, furn, float64(n), math.Max(1, float64(n)), 1e9, src, now)
		return nil
	}
	f := w.Var(room, furn)
	if !f.G.Known {
		return nil // no evidence of N until the room's furniture is known
	}
	per := h.occ().PerPerson[source]
	v := w.Var(room, Occupancy)
	p := occVec(v)
	for k := range p {
		mean := math.Max(0.1, f.G.Mean+per*float64(k))
		p[k] *= math.Exp(float64(n)*math.Log(mean) - mean - lgamma(float64(n)+1))
	}
	w.SetCat(room, Occupancy, occBelief(p), src, now)
	return nil
}

func (h *Home) occ() OccParams {
	if h.Occ.Period == 0 {
		return DefaultOcc
	}
	return h.Occ
}

func lgamma(x float64) float64 {
	l, _ := math.Lgamma(x)
	return l
}

// occTick: over DT, birth and death, then the radar's state weighed as DT/Period looks (at most six: a long gap is
// not a long look), for each room counted. The furniture wanders.
func (h *Home) occTick(dt, now float64) {
	w, o := h.W, h.occ()
	for _, r := range keys(h.M.Rooms) {
		v := w.Var(r, Occupancy)
		if v == nil {
			continue
		}
		for _, furn := range countSources {
			if f := w.Var(r, furn); f != nil && f.G.Known {
				f.G.Predict(dt, o.Drift)
			}
		}
		p := occPredict(occVec(v), dt, o)
		src := v.Src
		if rd := h.radar[r]; rd != nil && h.feedUp {
			weigh := math.Min(dt/o.Period, 6)
			for n := range p {
				on := 1 - o.RadarMiss*math.Pow(1.0/3, float64(n-1))
				if n == 0 {
					on = o.RadarFalse
				}
				if !rd.on {
					on = 1 - on
				}
				p[n] *= math.Pow(on, weigh)
			}
			src = sw.Source{Kind: "sensor", Who: "radar"}
		}
		w.SetCat(r, Occupancy, occBelief(p), src, now)
	}
}

// occPredict: who is still here after DT (each stays with exp(-Leave·dt)) and who came (Poisson Arrive·dt); more
// than OccMax are OccMax.
func occPredict(p []float64, dt float64, o OccParams) []float64 {
	stay, come := math.Exp(-o.Leave*dt), o.Arrive*dt
	arrive := make([]float64, OccMax+1)
	for a := range arrive {
		arrive[a] = math.Exp(float64(a)*math.Log(math.Max(come, 1e-300)) - come - lgamma(float64(a)+1))
	}
	out := make([]float64, OccMax+1)
	for n, pn := range p {
		if pn == 0 {
			continue
		}
		for k := 0; k <= n; k++ { // k of the n stay
			keep := math.Exp(lgamma(float64(n)+1)-lgamma(float64(k)+1)-lgamma(float64(n-k)+1)) *
				math.Pow(stay, float64(k)) * math.Pow(1-stay, float64(n-k))
			left := 1.0
			for a := 0; a+k < OccMax; a++ {
				out[a+k] += pn * keep * arrive[a]
				left -= arrive[a]
			}
			out[OccMax] += pn * keep * math.Max(0, left)
		}
	}
	return out
}

// OccupancyOf: P(N=0), P(N>=2) and how sure (one less the entropy over log(OccMax+1)) in ROOM, and whether it is
// counted at all (the lock is taken).
func (h *Home) OccupancyOf(room string) (none, several, sure float64, ok bool) {
	h.W.Lock()
	defer h.W.Unlock()
	return h.occupancy(room)
}

func (h *Home) occupancy(room string) (none, several, sure float64, ok bool) {
	v := h.W.Var(room, Occupancy)
	if v == nil || v.Src.Kind == "prior" {
		return 0, 0, 0, false
	}
	p := occVec(v)
	ent := 0.0
	for n, x := range p {
		if n >= 2 {
			several += x
		}
		if x > 0 {
			ent -= x * math.Log(x)
		}
	}
	return p[0], several, 1 - ent/math.Log(OccMax+1), true
}

// occPorts: occupied, company and count_sure, at each room counted.
func (h *Home) occPorts() {
	w := h.W
	counted := func() [][]string {
		var out [][]string
		for _, r := range keys(h.M.Rooms) {
			if v := w.Var(r, Occupancy); v != nil && v.Src.Kind != "prior" {
				out = append(out, []string{r})
			}
		}
		return out
	}
	src := func(a []string) sw.Source {
		if v := w.Var(a[0], Occupancy); v != nil {
			return v.Src
		}
		return sw.Source{}
	}
	port := func(name string, of func(none, several, sure float64) float64) {
		h.B.Offer(&sw.Port{Name: name, Keys: counted, Src: src, P: func(a []string) (float64, bool) {
			none, several, sure, ok := h.occupancy(a[0])
			return of(none, several, sure), ok
		}})
	}
	port("occupied", func(none, _, _ float64) float64 { return 1 - none })
	port("company", func(_, several, _ float64) float64 { return several })
	port("count_sure", func(_, _, sure float64) float64 { return sure })
}
