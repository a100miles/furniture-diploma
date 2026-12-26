package bench

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/rules"
)

// Seed generates the benchmark rooms (spec/benchmark.md, section 1).
const Seed = 20261116

// Groups of rooms. The first three are the 30 core rooms of the evaluation
// plan, the last two the stress rooms.
const (
	GroupBedroom = "bedroom"
	GroupLiving  = "living_room"
	GroupOffice  = "office"
	GroupL       = "L"
	GroupTiny    = "tiny"
)

// Geometry of the generated rooms, in millimetres.
const (
	roomHeightMM  = 2700
	stepMM        = 100  // sizes are multiples of this
	offsetStepMM  = 50   // positions of openings are multiples of this
	doorWidthMM   = 900  // the one door of every room
	windowMinMM   = 1200 // window widths, in steps of stepMM
	windowMaxMM   = 1800
	windowSillMM  = 850
	edgeMarginMM  = 100 // an opening keeps this far from the ends of its wall
	openingGapMM  = 100 // and from the other openings on the same wall
	minNotchMM    = 1000
	maxNotchMM    = 2000
	tinyAreaMM2   = 9_000_000 // a tiny room has less floor than this
	tinyMinAreaMM = 5_000_000 // and more than this, so that it is a room
	maxAttempts   = 200
)

// Brief is the part of the request that does not depend on the budget level.
type Brief struct {
	Purpose    string   `json:"purpose"`
	Occupants  int      `json:"occupants"`
	Activities []string `json:"activities,omitempty"`
}

// WithBudget completes the brief with a budget.
func (b Brief) WithBudget(kzt int) model.Brief {
	return model.Brief{Purpose: b.Purpose, Occupants: b.Occupants, Activities: b.Activities, BudgetKZT: kzt}
}

// RoomSpec is one benchmark room with its brief.
type RoomSpec struct {
	ID    string     `json:"id"`
	Group string     `json:"group"`
	Room  model.Room `json:"room"`
	Brief Brief      `json:"brief"`
}

// Core reports whether the room is one of the 30 rooms of the evaluation plan.
func (r RoomSpec) Core() bool {
	return r.Group == GroupBedroom || r.Group == GroupLiving || r.Group == GroupOffice
}

// RoomFile is the content of spec/benchmark/rooms.json.
type RoomFile struct {
	Seed  int64      `json:"seed"`
	Rooms []RoomSpec `json:"rooms"`
}

// sizeRange is a range of room sizes, both ends inclusive.
type sizeRange struct{ wLo, wHi, lLo, lHi int }

// coreSizes are the sizes of the core rooms by purpose.
var coreSizes = map[string]sizeRange{
	"bedroom":     {2500, 5000, 3000, 5000},
	"living_room": {3000, 6000, 3500, 5000},
	"office":      {2500, 4500, 3000, 4000},
}

// lSizes bound the rectangle that an L-shaped room is cut from; tinySizes
// bound a tiny room (its area is checked separately).
var (
	lSizes    = sizeRange{4000, 6000, 4000, 5500}
	tinySizes = sizeRange{2000, 3000, 2200, 3600}
)

// purposes in the order the groups are generated; the core group of a purpose
// has the name of the purpose.
var purposes = []string{"bedroom", "living_room", "office"}

// Generate returns the 42 benchmark rooms for the seed: 10 bedrooms, 10
// living rooms, 10 offices, 6 L-shaped and 6 tiny rooms, in that order.
func Generate(seed int64) ([]RoomSpec, error) {
	g := &generator{rng: rand.New(rand.NewSource(seed))}
	var out []RoomSpec
	for _, p := range purposes {
		rooms, err := g.group(p, p, 10, 0)
		if err != nil {
			return nil, err
		}
		out = append(out, rooms...)
	}
	for _, p := range purposes {
		rooms, err := g.group(GroupL, p, 2, 0)
		if err != nil {
			return nil, err
		}
		out = append(out, rooms...)
	}
	for _, p := range purposes {
		occupants := 0 // living rooms keep 2-4 occupants
		if p != "living_room" {
			occupants = 2
		}
		rooms, err := g.group(GroupTiny, p, 2, occupants)
		if err != nil {
			return nil, err
		}
		out = append(out, rooms...)
	}
	return out, nil
}

// shortName is the purpose as it appears in the ids of the stress rooms.
func shortName(purpose string) string {
	if purpose == "living_room" {
		return "living"
	}
	return purpose
}

// generator holds the random stream; every draw comes from it in a fixed
// order, so the output depends on the seed only.
type generator struct{ rng *rand.Rand }

// group generates n rooms of one purpose in one group. fixedOccupants is the
// number of occupants of every room, 0 for the default of the purpose.
func (g *generator) group(group, purpose string, n, fixedOccupants int) ([]RoomSpec, error) {
	briefs := g.briefs(purpose, n, fixedOccupants)
	out := make([]RoomSpec, n)
	for i := range out {
		room, err := g.room(group, purpose)
		if err != nil {
			return nil, fmt.Errorf("%s %s %d: %w", group, purpose, i+1, err)
		}
		out[i] = RoomSpec{ID: roomID(group, purpose, i+1), Group: group, Room: room, Brief: briefs[i]}
	}
	return out, nil
}

// roomID is "bedroom-03" for the core rooms and "L-living-1" or
// "tiny-office-2" for the stress rooms.
func roomID(group, purpose string, n int) string {
	if group == GroupL || group == GroupTiny {
		return fmt.Sprintf("%s-%s-%d", group, shortName(purpose), n)
	}
	return fmt.Sprintf("%s-%02d", shortName(purpose), n)
}

// briefs draws the briefs of n rooms of a purpose. Bedrooms and offices have
// one or two occupants (half and half), a bedroom has the activity work in
// half of the rooms and tv in 3 of 10; a living room has 2-4 occupants, tv
// always and work in 4 of 10; an office has the activity work. The counts
// scale with n, with at least one room of each kind.
func (g *generator) briefs(purpose string, n, fixedOccupants int) []Brief {
	occupants := make([]int, n)
	for i, k := range g.rng.Perm(n) {
		occupants[k] = 1 + i%2
	}
	if purpose == "living_room" {
		for i := range occupants {
			occupants[i] = 2 + g.rng.Intn(3)
		}
	}
	livingWork := g.pick(n, max(1, (n*4+5)/10)) // work in living rooms
	work, tv := g.pick(n, (n+1)/2), g.pick(n, max(1, (n*3+5)/10))
	out := make([]Brief, n)
	for i := range out {
		b := Brief{Purpose: purpose, Occupants: occupants[i]}
		if fixedOccupants > 0 {
			b.Occupants = fixedOccupants
		}
		switch purpose {
		case "bedroom":
			b.Activities = []string{"sleep"}
			if work[i] {
				b.Activities = append(b.Activities, "work")
			}
			if tv[i] {
				b.Activities = append(b.Activities, "tv")
			}
		case "living_room":
			b.Activities = []string{"tv"}
			if livingWork[i] {
				b.Activities = append(b.Activities, "work")
			}
		default:
			b.Activities = []string{"work"}
		}
		out[i] = b
	}
	return out
}

// pick marks k of n positions chosen at random.
func (g *generator) pick(n, k int) []bool {
	out := make([]bool, n)
	for _, i := range g.rng.Perm(n)[:k] {
		out[i] = true
	}
	return out
}

// room draws a room of the group until it has openings and is valid when
// empty. Only the draw that satisfies every constraint is returned.
func (g *generator) room(group, purpose string) (model.Room, error) {
	for range maxAttempts {
		var poly []model.Vec
		switch group {
		case GroupL:
			poly = g.lShape()
		case GroupTiny:
			poly = g.tinyRect()
		default:
			poly = rectangle(g.size(coreSizes[purpose]))
		}
		room := model.Room{Polygon: poly, HeightMM: roomHeightMM}
		if !g.addOpenings(&room) {
			continue
		}
		if len(rules.Validate(model.ValidationInput{Room: room})) == 0 {
			return room, nil
		}
	}
	return model.Room{}, errors.New("no room satisfies the constraints")
}

// size draws a width and a length from the range.
func (g *generator) size(r sizeRange) (w, l int) {
	return r.wLo + stepMM*g.rng.Intn((r.wHi-r.wLo)/stepMM+1), r.lLo + stepMM*g.rng.Intn((r.lHi-r.lLo)/stepMM+1)
}

// rectangle is the polygon of a w x l room in the normalized vertex order.
func rectangle(w, l int) []model.Vec {
	return []model.Vec{{X: 0, Z: 0}, {X: w, Z: 0}, {X: w, Z: l}, {X: 0, Z: l}}
}

// tinyRect draws a rectangle with a floor area under 9 m2.
func (g *generator) tinyRect() []model.Vec {
	for {
		w, l := g.size(tinySizes)
		if a := w * l; a < tinyAreaMM2 && a >= tinyMinAreaMM {
			return rectangle(w, l)
		}
	}
}

// lShape cuts a notch of 1.0-2.0 m by 1.0-2.0 m from a corner of a rectangle.
// The vertices keep the normalized order of the rectangle.
func (g *generator) lShape() []model.Vec {
	w, l := g.size(lSizes)
	nw := minNotchMM + stepMM*g.rng.Intn((maxNotchMM-minNotchMM)/stepMM+1)
	nl := minNotchMM + stepMM*g.rng.Intn((maxNotchMM-minNotchMM)/stepMM+1)
	switch g.rng.Intn(4) {
	case 0: // notch at the corner (w, 0)
		return []model.Vec{{X: 0, Z: 0}, {X: w - nw, Z: 0}, {X: w - nw, Z: nl}, {X: w, Z: nl}, {X: w, Z: l}, {X: 0, Z: l}}
	case 1: // (w, l)
		return []model.Vec{{X: 0, Z: 0}, {X: w, Z: 0}, {X: w, Z: l - nl}, {X: w - nw, Z: l - nl}, {X: w - nw, Z: l}, {X: 0, Z: l}}
	case 2: // (0, l)
		return []model.Vec{{X: 0, Z: 0}, {X: w, Z: 0}, {X: w, Z: l}, {X: nw, Z: l}, {X: nw, Z: l - nl}, {X: 0, Z: l - nl}}
	}
	// (0, 0)
	return []model.Vec{{X: nw, Z: 0}, {X: w, Z: 0}, {X: w, Z: l}, {X: 0, Z: l}, {X: 0, Z: nl}, {X: nw, Z: nl}}
}

// addOpenings gives the room one inward door and one or two windows. It
// reports false when an opening finds no place.
func (g *generator) addOpenings(room *model.Room) bool {
	door := model.Opening{Kind: model.OpeningDoor, WidthMM: doorWidthMM, Opens: "in"}
	if !g.place(room, door) {
		return false
	}
	for range 1 + g.rng.Intn(2) {
		width := windowMinMM + stepMM*g.rng.Intn((windowMaxMM-windowMinMM)/stepMM+1)
		if !g.place(room, model.Opening{Kind: model.OpeningWindow, WidthMM: width, SillMM: windowSillMM}) {
			return false
		}
	}
	return true
}

// place puts the opening on a random wall at a random offset, trying until
// it keeps clear of the wall ends and of the openings already there.
func (g *generator) place(room *model.Room, o model.Opening) bool {
	walls := room.Walls()
	for range maxAttempts {
		w := walls[g.rng.Intn(len(walls))]
		lo, hi := o.WidthMM/2+edgeMarginMM, int(w.LengthMM)-o.WidthMM/2-edgeMarginMM
		if hi < lo {
			continue
		}
		o.Wall = w.Index
		o.OffsetMM = lo + offsetStepMM*g.rng.Intn((hi-lo)/offsetStepMM+1)
		if keepsClear(room.Openings, o) {
			room.Openings = append(room.Openings, o)
			return true
		}
	}
	return false
}

// keepsClear reports whether o keeps openingGapMM from every opening on its wall.
func keepsClear(placed []model.Opening, o model.Opening) bool {
	for _, p := range placed {
		if p.Wall != o.Wall {
			continue
		}
		d := p.OffsetMM - o.OffsetMM
		if d < 0 {
			d = -d
		}
		if d < (p.WidthMM+o.WidthMM)/2+openingGapMM {
			return false
		}
	}
	return true
}

// WriteRooms writes the rooms file: one room per line, so that a change to a
// single room is a one-line diff.
func WriteRooms(path string, seed int64, rooms []RoomSpec) error {
	var b bytes.Buffer
	fmt.Fprintf(&b, "{\n  \"seed\": %d,\n  \"rooms\": [\n", seed)
	for i, r := range rooms {
		line, err := json.Marshal(r)
		if err != nil {
			return err
		}
		b.WriteString("    ")
		b.Write(line)
		if i < len(rooms)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("  ]\n}\n")
	return os.WriteFile(path, b.Bytes(), 0o644)
}

// LoadRooms reads the rooms file and rejects unknown fields.
func LoadRooms(path string) (RoomFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return RoomFile{}, err
	}
	var f RoomFile
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return RoomFile{}, fmt.Errorf("%s: %w", path, err)
	}
	return f, nil
}
