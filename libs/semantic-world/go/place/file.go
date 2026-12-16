package place

import (
	"encoding/json"
	"fmt"
	"sort"
)

// File is a building's map as it is saved and sent (the floor editor's, the converter's, map_seen's and map_edit's),
// agreed with codex 2026-12-17 (s-e5c5ec2d): snake_case; a level's rows as strings of cell characters; a cell
// [x, y] from zero (y grows down) on a level given by its index; no passages (they are read off the grid). Keys this
// package does not know (the editor's own, under "editor") are ignored.
//
// Cell characters: '.' floor, '#' corridor (a hallway drawn one cell wide), '+' door (its gate says open and its
// way; a door with no gate is shut), '<' a stair's or a lift's landing, '|' and '-' wall, ' ' nothing.
type File struct {
	Levels []FileLevel `json:"levels"`
	Zones  []FileZone  `json:"zones,omitempty"`
	Spaces []FileSpace `json:"spaces,omitempty"`
	Gates  []FileGate  `json:"gates,omitempty"`
	Links  []FileLink  `json:"links,omitempty"`
	Marks  []FileMark  `json:"marks,omitempty"`
	Holds  []Holds     `json:"holds,omitempty"`
}

type FileLevel struct {
	Storey        string   `json:"storey"`
	MetresPerCell float64  `json:"metres_per_cell,omitempty"` // 1 (0: 1); a level with no scale has no distances
	Rows          []string `json:"rows"`
}

type FileZone struct {
	ID     string   `json:"id"`
	PartOf string   `json:"part_of,omitempty"`
	Class  string   `json:"class,omitempty"`
	Name   string   `json:"name,omitempty"`
	Words  []string `json:"words,omitempty"`
}

type FileSpace struct {
	ID    string   `json:"id"`
	Level int      `json:"level"`
	Cells [][2]int `json:"cells"`
}

type FileGate struct {
	ID       string  `json:"id"`
	Level    int     `json:"level"`
	At       [2]int  `json:"at"`
	Open     bool    `json:"open"`
	Way      *[2]int `json:"way,omitempty"` // one way only: the step it lets through
	StepFree bool    `json:"step_free,omitempty"`
}

type FileAt struct {
	Level int    `json:"level"`
	At    [2]int `json:"at"`
}

type FileLink struct {
	ID       string `json:"id"`
	Kind     string `json:"kind,omitempty"` // lift, stair
	A        FileAt `json:"a"`
	B        FileAt `json:"b"`
	Seconds  int    `json:"seconds,omitempty"`
	StepFree bool   `json:"step_free,omitempty"` // a lift, as checked; a stair never
}

type FileMark struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"` // meeting_point, checkpoint, exit_point, landmark
	Level int    `json:"level"`
	At    [2]int `json:"at"`
	Name  string `json:"name,omitempty"`
}

// Holds: a unit (a team) occupies a space or a whole storey, never a person (the user, 2026-12-16).
type Holds struct {
	Unit  string  `json:"unit"`
	Zone  string  `json:"zone"`
	From  float64 `json:"from,omitempty"`  // Unix seconds; 0: open-ended
	Until float64 `json:"until,omitempty"` // likewise
}

// Mark is a named point on a cell.
type Mark struct {
	ID, Kind, Name string
	At             Pos
}

var cellOf = map[rune]Kind{'.': Floor, '#': Corridor, '+': Door, '<': Stairs, '|': Wall, '-': Wall, ' ': Void}

// ReadMap: a File's JSON as a Map, indexed and checked (Index's refusals; an unknown cell character; a position off
// its level).
func ReadMap(data []byte) (*Map, error) {
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("place: %w", err)
	}
	return f.Map()
}

// Map: the File as a Map, indexed and checked.
func (f *File) Map() (*Map, error) {
	m := &Map{}
	for i, fl := range f.Levels {
		w := 0
		for _, r := range fl.Rows {
			if n := len([]rune(r)); n > w {
				w = n
			}
		}
		lv := Level{Storey: fl.Storey, W: w, H: len(fl.Rows), Cells: make([]Kind, w*len(fl.Rows))}
		for y, r := range fl.Rows {
			for x, ch := range []rune(r) {
				k, ok := cellOf[ch]
				if !ok {
					return nil, fmt.Errorf("place: level %d, cell [%d, %d]: %q is no cell", i, x, y, ch)
				}
				lv.Cells[y*w+x] = k
			}
		}
		m.Levels = append(m.Levels, lv)
	}
	pos := func(what string, l int, at [2]int) (Pos, error) {
		if l < 0 || l >= len(m.Levels) || at[0] < 0 || at[1] < 0 || at[0] >= m.Levels[l].W || at[1] >= m.Levels[l].H {
			return Pos{}, fmt.Errorf("place: %s: [%d, %d] is off level %d", what, at[0], at[1], l)
		}
		return Pos{l, at[0], at[1]}, nil
	}
	for _, z := range f.Zones {
		m.Zones = append(m.Zones, Zone{ID: z.ID, PartOf: z.PartOf, Class: z.Class})
	}
	for _, s := range f.Spaces {
		sp := Space{ID: s.ID}
		for _, c := range s.Cells {
			p, err := pos("space "+s.ID, s.Level, c)
			if err != nil {
				return nil, err
			}
			sp.Cells = append(sp.Cells, p)
		}
		m.Spaces = append(m.Spaces, sp)
	}
	for _, g := range f.Gates {
		p, err := pos("gate "+g.ID, g.Level, g.At)
		if err != nil {
			return nil, err
		}
		gt := Gate{ID: g.ID, At: p, Open: g.Open, StepFree: g.StepFree}
		if g.Way != nil {
			gt.Way = *g.Way
		}
		m.Gates = append(m.Gates, gt)
	}
	for _, k := range f.Links {
		a, err := pos("link "+k.ID, k.A.Level, k.A.At)
		if err != nil {
			return nil, err
		}
		b, err := pos("link "+k.ID, k.B.Level, k.B.At)
		if err != nil {
			return nil, err
		}
		m.Links = append(m.Links, Link{ID: k.ID, A: a, B: b, Seconds: k.Seconds, StepFree: k.StepFree})
	}
	for _, mk := range f.Marks {
		p, err := pos("mark "+mk.ID, mk.Level, mk.At)
		if err != nil {
			return nil, err
		}
		m.Marks = append(m.Marks, Mark{ID: mk.ID, Kind: mk.Kind, Name: mk.Name, At: p})
	}
	m.Holds = append(m.Holds, f.Holds...)
	if err := m.Index(); err != nil {
		return nil, fmt.Errorf("place: %w", err)
	}
	return m, nil
}

// Cells: the cells of a zone (a space's own, a storey's every free cell, and those of each zone that lies in it), or
// of a mark; sorted. None: no such place.
func (m *Map) Cells(id string) []Pos {
	for _, mk := range m.Marks {
		if mk.ID == id {
			return []Pos{mk.At}
		}
	}
	var out []Pos
	for _, s := range m.Spaces {
		if s.ID == id || contains(m.LiesIn(s.ID), id) {
			out = append(out, s.Cells...)
		}
	}
	for l, lv := range m.Levels {
		if lv.Storey != id {
			continue
		}
		for y := 0; y < lv.H; y++ {
			for x := 0; x < lv.W; x++ {
				if lv.at(x, y).Free() {
					out = append(out, Pos{l, x, y})
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].less(out[j]) })
	return out
}

func contains[T comparable](xs []T, x T) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}
