package score

import (
	"math"

	"github.com/a100miles/furniture-diploma/core/internal/designer/geom"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// box is the world bounding box of a footprint in millimetres.
type box struct{ x0, z0, x1, z1 float64 }

// nodeBox returns the world bounding box of a node. For rotations that are
// multiples of 90 degrees it is exact; for other rotations it is the bounds of
// the rotated quad, an over-estimate of the footprint (spec/solver.md, section 1).
func nodeBox(n *model.Node) box {
	w, d := n.DimsMM[0], n.DimsMM[1]
	if !model.IsCardinal(n.Pose.RotDeg) {
		x0, z0, x1, z1 := geom.WorldShape(n.Pose, model.BBoxLocal(w, d)).Bounds()
		return box{x0, z0, x1, z1}
	}
	if model.NormRot(n.Pose.RotDeg)%180 == 90 {
		w, d = d, w
	}
	hw, hd := float64(w)/2, float64(d)/2
	x, z := float64(n.Pose.XMM), float64(n.Pose.ZMM)
	return box{x - hw, z - hd, x + hw, z + hd}
}

// gap is the edge-to-edge distance of two boxes: 0 when they touch or overlap.
func (a box) gap(b box) float64 {
	dx := math.Max(0, math.Max(a.x0-b.x1, b.x0-a.x1))
	dz := math.Max(0, math.Max(a.z0-b.z1, b.z0-a.z1))
	return math.Hypot(dx, dz)
}

// distTo is the distance from the point (x, z) to the box: 0 inside it.
func (a box) distTo(x, z float64) float64 {
	return math.Hypot(math.Max(0, math.Max(a.x0-x, x-a.x1)), math.Max(0, math.Max(a.z0-z, z-a.z1)))
}

func (a box) area() float64 { return (a.x1 - a.x0) * (a.z1 - a.z0) }

// ramp is 0 at or below lo, 1 at or above hi and linear between; for lo > hi
// it is the mirror image (spec/solver.md, section 6). When lo == hi it is a step at hi.
func ramp(x, lo, hi float64) float64 {
	if lo == hi {
		if x >= hi {
			return 1
		}
		return 0
	}
	return math.Min(1, math.Max(0, (x-lo)/(hi-lo)))
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	return math.Min(1, math.Max(0, v))
}
