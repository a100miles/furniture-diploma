// Package model holds the shared data types of the designer engine and the
// canonical geometric conventions (spec/conventions.md). Every other package
// builds on these; do not re-derive the conventions elsewhere.
//
// Conventions in one place:
//   - Lengths are integer millimetres. Rotation is integer degrees.
//   - Floor plane axes: x to the right, z towards the viewer (down in plan view).
//   - Rotation 0 means the item's front faces +z; it equals three.js rotation.y,
//     so the front direction is (sin r, cos r) and 90 degrees faces +x.
//   - Item local frame: +z is the front, +x is the right-hand side as seen by
//     someone standing in front of the item and facing it.
//     world = pos + lx*(cos r, -sin r) + lz*(sin r, cos r).
//   - Room polygon vertices are ordered so that for edge direction (dx, dz)
//     the inward normal is (-dz, dx). Wall i is the edge from vertex i to
//     vertex i+1; offsets along a wall are measured from vertex i.
package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

// Vec is a point or a vector in the floor plane, integer millimetres.
// JSON form: [x, z].
type Vec struct{ X, Z int }

func (v Vec) MarshalJSON() ([]byte, error) { return json.Marshal([2]int{v.X, v.Z}) }

func (v *Vec) UnmarshalJSON(b []byte) error {
	var a [2]int
	if err := json.Unmarshal(b, &a); err != nil {
		return fmt.Errorf("vec must be [x, z]: %w", err)
	}
	v.X, v.Z = a[0], a[1]
	return nil
}

// Rect is an axis-aligned rectangle with X0 < X1 and Z0 < Z1.
// JSON form: [x0, z0, x1, z1]. Used both in world and in item-local frames.
type Rect struct{ X0, Z0, X1, Z1 int }

func (r Rect) MarshalJSON() ([]byte, error) { return json.Marshal([4]int{r.X0, r.Z0, r.X1, r.Z1}) }

func (r *Rect) UnmarshalJSON(b []byte) error {
	var a [4]int
	if err := json.Unmarshal(b, &a); err != nil {
		return fmt.Errorf("rect must be [x0, z0, x1, z1]: %w", err)
	}
	r.X0, r.Z0, r.X1, r.Z1 = a[0], a[1], a[2], a[3]
	return nil
}

// Quad is a rectangle in world space after rotation: four corners in the
// order (x0,z0), (x1,z0), (x1,z1), (x0,z1) of the local rectangle.
type Quad [4][2]float64

// Pose is the position of the centre of an item's bounding box and its rotation.
type Pose struct {
	XMM    int `json:"x_mm"`
	ZMM    int `json:"z_mm"`
	RotDeg int `json:"rot_deg"`
}

// NormRot maps any angle to [0, 360).
func NormRot(deg int) int { return ((deg % 360) + 360) % 360 }

// IsCardinal reports whether the rotation is a multiple of 90 degrees.
func IsCardinal(deg int) bool { return NormRot(deg)%90 == 0 }

// FrontDir returns the unit vector the item's front faces.
func FrontDir(rotDeg int) (fx, fz float64) {
	switch NormRot(rotDeg) {
	case 0:
		return 0, 1
	case 90:
		return 1, 0
	case 180:
		return 0, -1
	case 270:
		return -1, 0
	}
	r := float64(rotDeg) * math.Pi / 180
	return math.Sin(r), math.Cos(r)
}

// RotForNormal returns the rotation whose front direction is (nx, nz).
// For axis-aligned normals the result is exactly 0, 90, 180 or 270.
func RotForNormal(nx, nz float64) int {
	return NormRot(int(math.Round(math.Atan2(nx, nz) * 180 / math.Pi)))
}

// LocalToWorld maps a point of the item-local frame to the world.
func LocalToWorld(p Pose, lx, lz float64) (x, z float64) {
	fx, fz := FrontDir(p.RotDeg) // (sin r, cos r)
	// local x axis is (cos r, -sin r) = (fz, -fx)
	return float64(p.XMM) + lx*fz + lz*fx, float64(p.ZMM) - lx*fx + lz*fz
}

// MirrorRect mirrors a local rectangle across the local z axis (x -> -x).
func MirrorRect(r Rect) Rect { return Rect{-r.X1, r.Z0, -r.X0, r.Z1} }

// WorldQuad transforms a local rectangle to world space.
func WorldQuad(p Pose, local Rect) Quad {
	var q Quad
	corners := [4][2]int{{local.X0, local.Z0}, {local.X1, local.Z0}, {local.X1, local.Z1}, {local.X0, local.Z1}}
	for i, c := range corners {
		q[i][0], q[i][1] = LocalToWorld(p, float64(c[0]), float64(c[1]))
	}
	return q
}

// WorldAABB transforms a local rectangle to an exact integer world rectangle.
// ok is false when the rotation is not a multiple of 90 degrees.
func WorldAABB(p Pose, local Rect) (r Rect, ok bool) {
	var ax, az, bx, bz int
	switch NormRot(p.RotDeg) {
	case 0:
		ax, az, bx, bz = local.X0, local.Z0, local.X1, local.Z1
	case 90: // (lx, lz) -> (lz, -lx)
		ax, az, bx, bz = local.Z0, -local.X1, local.Z1, -local.X0
	case 180: // (lx, lz) -> (-lx, -lz)
		ax, az, bx, bz = -local.X1, -local.Z1, -local.X0, -local.Z0
	case 270: // (lx, lz) -> (-lz, lx)
		ax, az, bx, bz = -local.Z1, local.X0, -local.Z0, local.X1
	default:
		return Rect{}, false
	}
	return Rect{p.XMM + ax, p.ZMM + az, p.XMM + bx, p.ZMM + bz}, true
}

// BBoxLocal is the local bounding box of an item with footprint w x d.
// Dimensions must be even numbers of millimetres so the centre is integral.
func BBoxLocal(w, d int) Rect { return Rect{-w / 2, -d / 2, w / 2, d / 2} }

// Side names a side of an item's bounding box in its local frame.
const (
	SideFront = "front" // local +z
	SideBack  = "back"  // local -z
	SideRight = "right" // local +x: the right as seen from the front, facing the item
	SideLeft  = "left"  // local -x
)

// SideRectLocal returns the rectangle of the given depth attached to one side
// of the bounding box w x d, spanning the full length of that side.
func SideRectLocal(w, d int, side string, depth int) (Rect, error) {
	b := BBoxLocal(w, d)
	switch side {
	case SideFront:
		return Rect{b.X0, b.Z1, b.X1, b.Z1 + depth}, nil
	case SideBack:
		return Rect{b.X0, b.Z0 - depth, b.X1, b.Z0}, nil
	case SideRight:
		return Rect{b.X1, b.Z0, b.X1 + depth, b.Z1}, nil
	case SideLeft:
		return Rect{b.X0 - depth, b.Z0, b.X0, b.Z1}, nil
	}
	return Rect{}, fmt.Errorf("unknown side %q", side)
}

// WallFrame describes one wall of a room.
type WallFrame struct {
	Index        int
	Origin       Vec     // vertex i
	End          Vec     // vertex i+1
	DirX, DirZ   float64 // unit direction from Origin to End
	NormX, NormZ float64 // unit inward normal = (-DirZ, DirX)
	LengthMM     float64
	AxisAligned  bool
	RotDeg       int // rotation of an item whose back is against this wall
}

// SignedArea2 returns twice the signed area of the polygon (shoelace in x, z).
// It is positive for the vertex order required by the conventions.
func SignedArea2(poly []Vec) int {
	s := 0
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		s += a.X*b.Z - b.X*a.Z
	}
	return s
}

// Normalize returns the room with vertices in the canonical order, reversing
// them when needed. Wall and opening indices refer to the normalized order, so
// call this once when a room enters the system and never afterwards.
func (r Room) Normalize() (Room, error) {
	if len(r.Polygon) < 3 {
		return r, errors.New("room polygon needs at least 3 vertices")
	}
	a := SignedArea2(r.Polygon)
	if a == 0 {
		return r, errors.New("room polygon has zero area")
	}
	if a < 0 {
		rev := make([]Vec, len(r.Polygon))
		for i, v := range r.Polygon {
			rev[len(r.Polygon)-1-i] = v
		}
		r.Polygon = rev
	}
	return r, nil
}

// Wall returns the frame of wall i (edge from vertex i to vertex i+1).
func (r Room) Wall(i int) WallFrame {
	n := len(r.Polygon)
	a, b := r.Polygon[i%n], r.Polygon[(i+1)%n]
	dx, dz := float64(b.X-a.X), float64(b.Z-a.Z)
	l := math.Hypot(dx, dz)
	w := WallFrame{Index: i % n, Origin: a, End: b, LengthMM: l, AxisAligned: a.X == b.X || a.Z == b.Z}
	if l > 0 {
		w.DirX, w.DirZ = dx/l, dz/l
	}
	w.NormX, w.NormZ = -w.DirZ, w.DirX
	w.RotDeg = RotForNormal(w.NormX, w.NormZ)
	return w
}

// Walls returns all wall frames.
func (r Room) Walls() []WallFrame {
	out := make([]WallFrame, len(r.Polygon))
	for i := range r.Polygon {
		out[i] = r.Wall(i)
	}
	return out
}

// Bounds returns the bounding rectangle of the room polygon.
func (r Room) Bounds() Rect {
	b := Rect{math.MaxInt, math.MaxInt, math.MinInt, math.MinInt}
	for _, v := range r.Polygon {
		b.X0, b.Z0 = min(b.X0, v.X), min(b.Z0, v.Z)
		b.X1, b.Z1 = max(b.X1, v.X), max(b.Z1, v.Z)
	}
	return b
}

// IsRectilinear reports whether every wall is axis-aligned.
func (r Room) IsRectilinear() bool {
	for i := range r.Polygon {
		if !r.Wall(i).AxisAligned {
			return false
		}
	}
	return true
}
