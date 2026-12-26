package arrange

import (
	"fmt"
	"math"
)

const eps = 1e-6

// Rect is an area on the floor.
type Rect struct{ X0, Z0, X1, Z1 float64 }

func (r Rect) Intersects(o Rect) bool {
	return r.X0 < o.X1-eps && o.X0 < r.X1-eps && r.Z0 < o.Z1-eps && o.Z0 < r.Z1-eps
}

func (r Rect) Inside(room *Room) bool {
	return r.X0 >= -eps && r.Z0 >= -eps && r.X1 <= room.Width+eps && r.Z1 <= room.Length+eps
}

func (r Rect) expand(m float64) Rect { return Rect{r.X0 - m, r.Z0 - m, r.X1 + m, r.Z1 + m} }

func (r Rect) distance(x, z float64) float64 {
	return math.Hypot(max(r.X0-x, 0, x-r.X1), max(r.Z0-z, 0, z-r.Z1))
}

// Opening is a door or an open edge: its centre and width along a wall,
// measured from the left or the back end of the wall.
type Opening struct {
	Wall   string  `json:"wall"` // back | front | left | right
	Offset float64 `json:"offset"`
	Width  float64 `json:"width"`
}

// Window keeps the strip in front of it free of anything above the sill.
type Window struct {
	Opening
	Clearance float64 `json:"clearance"`
	Sill      float64 `json:"sill"`
}

// Room is a rectangular room.
type Room struct {
	Width   float64   `json:"width"`
	Length  float64   `json:"length"`
	Height  float64   `json:"height"`
	Doors   []Opening `json:"doors"`
	Windows []Window  `json:"windows"`
	Open    []Opening `json:"open"` // edges without a wall
}

// Piece is something to place.
type Piece struct {
	ID       string  `json:"id"`
	Category string  `json:"category"`
	Width    float64 `json:"width"`
	Depth    float64 `json:"depth"`
	Height   float64 `json:"height"`
}

// Placed is a piece with its position. Rotation is the planner's.
type Placed struct {
	Piece
	X        float64 `json:"x"`
	Z        float64 `json:"z"`
	Rotation int     `json:"rotation"`
}

// Rect is the floor the piece covers.
func (p Placed) Rect() Rect { return footprint(p.Width, p.Depth, spot{p.X, p.Z, Flip(p.Rotation)}) }

// Flip converts a rotation between the planner and the solver, both ways.
func Flip(deg int) int { return ((-deg)%360 + 360) % 360 }

// spot is a candidate position in the solver's convention.
type spot struct {
	x, z float64
	rot  int
}

func size(w, d float64, rot int) (float64, float64) {
	if rot%180 == 0 {
		return w, d
	}
	return d, w
}

func footprint(w, d float64, s spot) Rect {
	sx, sz := size(w, d, s.rot)
	return Rect{s.x - sx/2, s.z - sz/2, s.x + sx/2, s.z + sz/2}
}

// front is the direction a piece faces.
func front(rot int) (float64, float64) {
	switch ((rot % 360) + 360) % 360 {
	case 0:
		return 0, 1
	case 90:
		return 1, 0
	case 180:
		return 0, -1
	default:
		return -1, 0
	}
}

// strip is the floor along part of a wall, depth deep.
func strip(room *Room, o Opening, depth float64) Rect {
	a, b := o.Offset-o.Width/2, o.Offset+o.Width/2
	switch o.Wall {
	case "back":
		return Rect{a, 0, b, depth}
	case "front":
		return Rect{a, room.Length - depth, b, room.Length}
	case "left":
		return Rect{0, a, depth, b}
	default:
		return Rect{room.Width - depth, a, room.Width, b}
	}
}

// DoorZones are the squares doors swing through.
func (room *Room) DoorZones() []Rect {
	out := make([]Rect, 0, len(room.Doors))
	for _, d := range room.Doors {
		out = append(out, strip(room, d, d.Width))
	}
	return out
}

// exclusions are the door zones and the strips of windows a piece of this
// height would cover.
func exclusions(room *Room, height float64) []Rect {
	out := room.DoorZones()
	for _, w := range room.Windows {
		if height > w.Sill {
			out = append(out, strip(room, w.Opening, w.Clearance))
		}
	}
	return out
}

// Fits is a cheap necessary condition: some orientation fits the empty room.
func Fits(room *Room, p Piece) bool {
	return p.Height <= room.Height &&
		(p.Width <= room.Width && p.Depth <= room.Length || p.Depth <= room.Width && p.Width <= room.Length)
}

// Check lists every hard rule the new pieces break.
func Check(room *Room, existing, added []Placed) []string {
	problems := []string{}
	taken := make([]Rect, 0, len(existing)+len(added))
	for _, p := range existing {
		taken = append(taken, p.Rect())
	}
	for _, p := range added {
		r := p.Rect()
		if p.Height > room.Height+eps {
			problems = append(problems, fmt.Sprintf("%s: taller than the room", p.ID))
		}
		if !r.Inside(room) {
			problems = append(problems, fmt.Sprintf("%s: outside the room", p.ID))
		}
		if hits(r, exclusions(room, p.Height)) {
			problems = append(problems, fmt.Sprintf("%s: blocks a door or window", p.ID))
		}
		if hits(r, taken) {
			problems = append(problems, fmt.Sprintf("%s: overlaps another piece", p.ID))
		}
		taken = append(taken, r)
	}
	return problems
}

func hits(r Rect, others []Rect) bool {
	for _, o := range others {
		if r.Intersects(o) {
			return true
		}
	}
	return false
}
