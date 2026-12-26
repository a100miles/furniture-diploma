// Package geom is the geometry kernel of the designer engine: world-space
// footprints, overlap and inside-room tests, wall strips and the circulation
// grid of rule H6. It implements spec/validator.md; the rules package only
// decides which of these tests to run.
//
// Exactness: shapes with a rotation that is a multiple of 90 degrees are
// integer rectangles and every test on them uses exact integer comparisons.
// Other shapes are float64 quads and use the 0.5 mm tolerance of the spec.
package geom

import (
	"math"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// Tolerance is the slack in millimetres of every float64 test: two quads
// overlap only when they penetrate each other by more than this on every
// axis, and a quad is inside the room even when it pokes out by up to this.
const Tolerance = 0.5

// Shape is a convex piece of floor in world space. When Exact is set the
// shape is the integer rectangle R; otherwise it is the quad Q, whose corners
// follow the order of model.Quad (counter-clockwise in the x, z plane).
type Shape struct {
	Exact bool
	R     model.Rect
	Q     model.Quad
}

// ExactShape wraps a world rectangle.
func ExactShape(r model.Rect) Shape { return Shape{Exact: true, R: r} }

// WorldShape transforms a local rectangle by a pose. The result is exact when
// the rotation is a multiple of 90 degrees.
func WorldShape(p model.Pose, local model.Rect) Shape {
	if r, ok := model.WorldAABB(p, local); ok {
		return ExactShape(r)
	}
	return Shape{Q: model.WorldQuad(p, local)}
}

// Footprint returns the world shapes of a body: one per local rectangle,
// mirrored if the body says so. Rectangles without area are dropped.
func Footprint(b model.Body) []Shape {
	local := b.LocalRects()
	out := make([]Shape, 0, len(local))
	for _, r := range local {
		if !IsEmpty(r) {
			out = append(out, WorldShape(b.Pose, r))
		}
	}
	return out
}

// SideShape returns the world shape of the side rectangle of the given depth
// on one side of the body's bounding box. It is used for use zones (H5) and
// access zones (H6). ok is false for an unknown side, a depth that is not
// positive or a body without area, so malformed profile entries are skipped.
func SideShape(b model.Body, side string, depth int) (s Shape, ok bool) {
	if depth <= 0 {
		return Shape{}, false
	}
	r, err := model.SideRectLocal(b.DimsMM[0], b.DimsMM[1], side, depth)
	if err != nil || IsEmpty(r) {
		return Shape{}, false
	}
	return WorldShape(b.Pose, r), true
}

// IsEmpty reports whether the rectangle has no area.
func IsEmpty(r model.Rect) bool { return r.X0 >= r.X1 || r.Z0 >= r.Z1 }

// Quad returns the corners of the shape as a quad.
func (s Shape) Quad() model.Quad {
	if !s.Exact {
		return s.Q
	}
	x0, z0, x1, z1 := float64(s.R.X0), float64(s.R.Z0), float64(s.R.X1), float64(s.R.Z1)
	return model.Quad{{x0, z0}, {x1, z0}, {x1, z1}, {x0, z1}}
}

// Bounds returns the axis-aligned bounding box of the shape.
func (s Shape) Bounds() (x0, z0, x1, z1 float64) {
	if s.Exact {
		return float64(s.R.X0), float64(s.R.Z0), float64(s.R.X1), float64(s.R.Z1)
	}
	x0, z0 = math.Inf(1), math.Inf(1)
	x1, z1 = math.Inf(-1), math.Inf(-1)
	for _, c := range s.Q {
		x0, x1 = math.Min(x0, c[0]), math.Max(x1, c[0])
		z0, z1 = math.Min(z0, c[1]), math.Max(z1, c[1])
	}
	return x0, z0, x1, z1
}
