package home

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/place"
)

// The invented office as a File (no place is anybody's): the mill's ground floor (reception with the desk's mark,
// the lift and a stair) and first floor (the green hall, cedar 214 behind its door, a meeting point), and the barn's
// birch 214.
const officeJSON = `{
 "levels": [
  {"storey": "mill_g",  "rows": ["......#<", "......#<"]},
  {"storey": "mill_l1", "rows": ["<####+..", "<     .."]},
  {"storey": "barn_g",  "rows": ["..+#", ".."]}
 ],
 "zones": [
  {"id": "office_site", "class": "site"},
  {"id": "mill", "part_of": "office_site", "class": "building"}, {"id": "barn", "part_of": "office_site", "class": "building"},
  {"id": "mill_g", "part_of": "mill", "class": "storey"}, {"id": "mill_l1", "part_of": "mill", "class": "storey"},
  {"id": "barn_g", "part_of": "barn", "class": "storey"},
  {"id": "reception", "part_of": "mill_g", "class": "space"}, {"id": "green_hall", "part_of": "mill_l1", "class": "space"},
  {"id": "cedar_214", "part_of": "mill_l1", "class": "space"}, {"id": "birch_214", "part_of": "barn_g", "class": "space"}
 ],
 "spaces": [
  {"id": "reception", "level": 0, "cells": [[0,0],[1,0],[2,0],[3,0],[4,0],[5,0],[0,1],[1,1],[2,1],[3,1],[4,1],[5,1]]},
  {"id": "green_hall", "level": 1, "cells": [[1,0],[2,0],[3,0],[4,0]]},
  {"id": "cedar_214", "level": 1, "cells": [[6,0],[7,0],[6,1],[7,1]]},
  {"id": "birch_214", "level": 2, "cells": [[0,0],[1,0],[0,1],[1,1]]}
 ],
 "gates": [{"id": "cedar_door", "level": 1, "at": [5,0], "open": true, "step_free": true},
           {"id": "birch_door", "level": 2, "at": [2,0], "open": true}],
 "links": [{"id": "lift", "kind": "lift", "a": {"level": 0, "at": [7,0]}, "b": {"level": 1, "at": [0,0]}, "seconds": 20, "step_free": true},
           {"id": "stair", "kind": "stair", "a": {"level": 0, "at": [7,1]}, "b": {"level": 1, "at": [0,1]}, "seconds": 40}],
 "marks": [{"id": "desk", "kind": "landmark", "level": 0, "at": [1,1], "name": "the desk"},
           {"id": "cedar_meet", "kind": "meeting_point", "level": 1, "at": [3,0], "name": "the green sofa"}],
 "editor": {"anything": "the editor's own, ignored"}
}`

func office(t *testing.T) *place.File {
	t.Helper()
	var f place.File
	if err := json.Unmarshal([]byte(officeJSON), &f); err != nil {
		t.Fatal(err)
	}
	return &f
}

func applyOK(t *testing.T, h *Home, ev Event) Out {
	t.Helper()
	out, err := h.Apply(ev)
	if err != nil {
		t.Fatalf("%s: %v", ev.Kind, err)
	}
	return out
}

func newPlaceHome(t *testing.T) *Home {
	t.Helper()
	m, err := LoadMap("../testdata/home.map.json")
	if err != nil {
		t.Fatal(err)
	}
	return New(m, DefaultParams)
}

func toCedar(aud string) *WayAsk {
	return &WayAsk{Member: "office", From: "desk", To: []string{"cedar_214"}, Audience: aud}
}

// a converted plan alone: a way, unsure, the place not sure; a walk over the same map: passable and sure. The frame
// has only its closed keys; the steps ride the lift (the quicker) and leave the storey.
func TestAPlanThenAWalk(t *testing.T) {
	h := newPlaceHome(t)
	applyOK(t, h, Event{At: 1, Kind: "map_seen", Person: "converter plan-3", Trust: place.TrustPlan, Map: office(t)})
	o := applyOK(t, h, Event{At: 2, Kind: "way", Way: toCedar("visitor")}).Way
	if o == nil || o.Frame["way_state"] != "way_unsure" || o.Frame["place_sure"] != "no" || o.Weak == "" {
		t.Fatalf("plan alone: %+v", o)
	}
	o = applyOK(t, h, Event{At: 3, Kind: "map_seen", Person: "walk 1", Trust: place.TrustWalk, Map: office(t)}).Way
	f := o.Frame
	if f["way_state"] != "way_passable" || f["place_sure"] != "yes" || f["place_found"] != "one" || f["way_admits"] != "yes" ||
		f["way_ends"] != "place" || f["way_leaves"] != "storey" || f["way_step_free"] != "yes" {
		t.Fatalf("after the walk: %v", f)
	}
	keys := map[string]bool{"way_state": true, "way_admits": true, "way_ends": true, "way_step_free": true, "way_leaves": true, "place_found": true, "place_sure": true}
	for k := range f {
		if !keys[k] {
			t.Fatalf("a key outside the frame: %s", k)
		}
	}
	rode := ""
	for _, p := range o.Points {
		rode += p.Link
	}
	if rode != "lift" {
		t.Fatalf("not by the lift: %+v", o.Points)
	}
}

// the lift told closed: the held way goes round by the stair at once (map_told gives the way again), step-free no
// longer known; asked step-free, the only way is the closed lift: blocked, the lift named (she says so, gives no way).
// Its closure run out, the lift as believed before (staff's edit: sure), ridden again; told closed for good, then
// told open, the lift.
func TestTheLiftOutage(t *testing.T) {
	h := newPlaceHome(t)
	applyOK(t, h, Event{At: 1, Kind: "map_edit", Person: "facilities", Map: office(t)})
	applyOK(t, h, Event{At: 2, Kind: "way", Way: toCedar("visitor")})
	o := applyOK(t, h, Event{At: 3, Kind: "map_told", Person: "facilities", ID: "lift", Var: "closed", Value: "true", Until: 3600}).Way
	if o == nil || o.Frame["way_state"] != "way_passable" || o.Frame["way_step_free"] != "unknown" || !strings.Contains(pts(o), "stair") {
		t.Fatalf("closed: %+v %s", o.Frame, pts(o))
	}
	sf := *toCedar("visitor")
	sf.StepFree = true
	o = applyOK(t, h, Event{At: 4, Kind: "way", Way: &sf}).Way
	if o.Frame["way_state"] != "way_blocked" || o.Weak != "link lift" {
		t.Fatalf("step-free while the lift is closed: %v", o.Frame)
	}
	o = applyOK(t, h, Event{At: 4000, Kind: "way", Way: toCedar("visitor")}).Way
	if o.Frame["way_state"] != "way_passable" || !strings.Contains(pts(o), "lift") {
		t.Fatalf("the closure run out: %v %s", o.Frame, pts(o))
	}
	applyOK(t, h, Event{At: 4001, Kind: "map_told", Person: "facilities", ID: "lift", Var: "closed", Value: "true"})
	o = applyOK(t, h, Event{At: 4002, Kind: "map_told", Person: "facilities", ID: "lift", Var: "closed", Value: "false"}).Way
	if o.Frame["way_state"] != "way_passable" || !strings.Contains(pts(o), "lift") || o.Frame["way_step_free"] != "yes" {
		t.Fatalf("open again: %v %s", o.Frame, pts(o))
	}
}

func pts(o *WayOut) string {
	var s []string
	for _, p := range o.Points {
		s = append(s, p.What+p.Link)
	}
	return strings.Join(s, " ")
}

// 214 in two buildings: many, no way, she asks which; one of them: one, and no way drawn between the buildings
// (outside is not the grid's: slice 7's links), so none: reception.
func Test214InTwoBuildings(t *testing.T) {
	h := newPlaceHome(t)
	applyOK(t, h, Event{At: 1, Kind: "map_edit", Person: "facilities", Map: office(t)})
	o := applyOK(t, h, Event{At: 2, Kind: "way", Way: &WayAsk{From: "desk", To: []string{"cedar_214", "birch_214"}, Audience: "visitor"}}).Way
	if o.Frame["place_found"] != "many" || o.Cells != nil {
		t.Fatalf("two: %+v", o)
	}
	o = applyOK(t, h, Event{At: 3, Kind: "way", Way: &WayAsk{From: "desk", To: []string{"birch_214"}, Audience: "visitor"}}).Way
	if o.Frame["place_found"] != "one" || o.Frame["way_state"] != "way_none" {
		t.Fatalf("birch's: %v", o.Frame)
	}
}

// a door only for employees: a visitor has a way that is not theirs (to the meeting point instead); an employee goes.
// A level not shown to visitors: its places are none to them. A meeting point ends a way as one.
func TestOnlyForEmployees(t *testing.T) {
	h := newPlaceHome(t)
	applyOK(t, h, Event{At: 1, Kind: "map_edit", Person: "facilities", Map: office(t)})
	applyOK(t, h, Event{At: 2, Kind: "map_told", Person: "facilities", ID: "cedar_door", Var: "open_to", Value: `["employee"]`})
	if o := applyOK(t, h, Event{At: 3, Kind: "way", Way: toCedar("visitor")}).Way; o.Frame["way_admits"] != "no" {
		t.Fatalf("visitor: %v", o.Frame)
	}
	if o := applyOK(t, h, Event{At: 4, Kind: "way", Way: toCedar("employee")}).Way; o.Frame["way_admits"] != "yes" {
		t.Fatalf("employee: %v", o.Frame)
	}
	meet := &WayAsk{From: "desk", To: []string{"cedar_meet"}, Audience: "visitor"}
	if o := applyOK(t, h, Event{At: 5, Kind: "way", Way: meet}).Way; o.Frame["way_ends"] != "meeting_point" || o.Frame["way_admits"] != "yes" {
		t.Fatalf("the meeting point: %v", o.Frame)
	}
	applyOK(t, h, Event{At: 6, Kind: "map_told", Person: "facilities", ID: "mill_l1", Var: "shown", Value: "false"})
	if o := applyOK(t, h, Event{At: 7, Kind: "way", Way: toCedar("visitor")}).Way; o.Frame["place_found"] != "none" {
		t.Fatalf("a level not shown: %v", o.Frame)
	}
}

// refused: an unknown id, a map that does not check, a seen map with no source. Nothing changes.
func TestRefused(t *testing.T) {
	h := newPlaceHome(t)
	applyOK(t, h, Event{At: 1, Kind: "map_edit", Person: "facilities", Map: office(t)})
	before := h.Hash()
	bad := office(t)
	bad.Gates[0].At = [2]int{0, 0} // not a door
	for _, ev := range []Event{
		{At: 2, Kind: "map_told", Person: "x", ID: "nowhere", Var: "closed", Value: "true"},
		{At: 2, Kind: "map_seen", Person: "plan", Map: bad},
		{At: 2, Kind: "map_seen", Map: office(t)},
	} {
		if _, err := h.Apply(ev); err == nil {
			t.Fatalf("taken: %+v", ev)
		}
	}
	if h.Hash() != before {
		t.Fatal("a refusal changed the world")
	}
}

// the map, its beliefs, what is told and the way survive a snapshot (the same hash) and a replay (the same hashes);
// a world with no map: a way asked and cleared leaves its hash as it was.
func TestSnapshotAndReplay(t *testing.T) {
	evs := []Event{
		{At: 1, Kind: "map_seen", Person: "plan", Trust: place.TrustPlan, Map: office(t)},
		{At: 2, Kind: "map_told", Person: "facilities", ID: "lift", Var: "closed", Value: "true", Until: 100},
		{At: 3, Kind: "map_told", Person: "facilities", ID: "cedar_door", Var: "open_to", Value: `["employee"]`},
		{At: 4, Kind: "way", Way: toCedar("employee")},
	}
	run := func() (*Home, []string) {
		h := newPlaceHome(t)
		var hs []string
		for _, ev := range evs {
			applyOK(t, h, ev)
			hs = append(hs, h.Hash())
		}
		return h, hs
	}
	h, a := run()
	_, b := run()
	if strings.Join(a, " ") != strings.Join(b, " ") {
		t.Fatalf("replay: %v %v", a, b)
	}
	snap, err := h.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	r := newPlaceHome(t)
	if err := r.Restore(snap); err != nil {
		t.Fatal(err)
	}
	if r.Hash() != h.Hash() {
		t.Fatal("restored: another hash")
	}
	o1 := applyOK(t, h, Event{At: 5, Kind: "way", Way: toCedar("employee")}).Way
	o2 := applyOK(t, r, Event{At: 5, Kind: "way", Way: toCedar("employee")}).Way
	if pts(o1) != pts(o2) || o1.Frame["way_state"] != o2.Frame["way_state"] {
		t.Fatalf("restored: another way: %s / %s", pts(o1), pts(o2))
	}
	plain := newPlaceHome(t)
	before := plain.Hash()
	applyOK(t, plain, Event{At: 1, Kind: "way", Way: &WayAsk{}})
	if plain.Hash() != before || plain.place != nil {
		t.Fatal("no map: the hash moved")
	}
}
