package arrange

import (
	"cmp"
	"fmt"
	"math"
	"slices"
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

// crosses tells whether the straight line between two points passes through r.
func (r Rect) crosses(x0, z0, x1, z1 float64) bool {
	low, high := 0., 1.
	for _, side := range [2][4]float64{{x0, x1 - x0, r.X0, r.X1}, {z0, z1 - z0, r.Z0, r.Z1}} {
		from, by, a, b := side[0], side[1], side[2], side[3]
		if math.Abs(by) < eps {
			if from <= a || from >= b {
				return false
			}
			continue
		}
		t0, t1 := (a-from)/by, (b-from)/by
		low, high = max(low, min(t0, t1)), min(high, max(t0, t1))
	}
	return low < high-eps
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

// PartitionWidth is the thickness of a wall inside a room.
const PartitionWidth = .1

// Partition is a wall inside the room, along x or z. At is its middle line on
// the other axis. From, To and the centres of its doors are measured along it.
type Partition struct {
	Along string  `json:"along"`
	At    float64 `json:"at"`
	From  float64 `json:"from"`
	To    float64 `json:"to"`
	Doors []Gap   `json:"doors"`
}

// Gap is a doorway in a partition.
type Gap struct {
	Offset float64 `json:"offset"`
	Width  float64 `json:"width"`
}

func (p Partition) strip(from, to, half float64) Rect {
	if p.Along == "x" {
		return Rect{from, p.At - half, to, p.At + half}
	}
	return Rect{p.At - half, from, p.At + half, to}
}

// solids are the parts of the wall between its doorways.
func (p Partition) solids() []Rect {
	var out []Rect
	doors := slices.Clone(p.Doors)
	slices.SortFunc(doors, func(a, b Gap) int { return cmp.Compare(a.Offset, b.Offset) })
	at := p.From
	for _, d := range append(doors, Gap{Offset: p.To}) {
		if end := d.Offset - d.Width/2; end-at > eps {
			out = append(out, p.strip(at, end, PartitionWidth/2))
		}
		at = d.Offset + d.Width/2
	}
	return out
}

// Room is a rectangular room.
type Room struct {
	Width   float64     `json:"width"`
	Length  float64     `json:"length"`
	Height  float64     `json:"height"`
	Doors   []Opening   `json:"doors"`
	Windows []Window    `json:"windows"`
	Open    []Opening   `json:"open"` // edges without a wall
	Walls   []Partition `json:"walls"`
}

// partitions are the solid parts of the walls inside the room, as things that
// stand in it: pieces go around them and line up along them.
func (room *Room) partitions() []anchor {
	var out []anchor
	for _, w := range room.Walls {
		for _, r := range w.solids() {
			out = append(out, anchor{Piece{Category: Notch, Width: r.X1 - r.X0, Depth: r.Z1 - r.Z0, Height: room.Height},
				spot{(r.X0 + r.X1) / 2, (r.Z0 + r.Z1) / 2, 0}, r})
		}
	}
	return out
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
	// A door in a partition needs its square on both sides.
	for _, w := range room.Walls {
		for _, d := range w.Doors {
			out = append(out, w.strip(d.Offset-d.Width/2, d.Offset+d.Width/2, PartitionWidth/2+d.Width))
		}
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
	walls := room.partitions()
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
		if slices.ContainsFunc(walls, func(w anchor) bool { return r.Intersects(w.rect) }) {
			problems = append(problems, fmt.Sprintf("%s: stands in a wall", p.ID))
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
