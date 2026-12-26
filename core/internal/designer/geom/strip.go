package geom

import (
	"math"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// WallOf returns the frame of wall i. ok is false when the polygon has fewer
// than three vertices, i is out of range or the wall has zero length, so
// openings on non-existent walls can be skipped.
func WallOf(room model.Room, i int) (w model.WallFrame, ok bool) {
	if len(room.Polygon) < 3 || i < 0 || i >= len(room.Polygon) {
		return model.WallFrame{}, false
	}
	w = room.Wall(i)
	return w, w.LengthMM > 0
}

// WallStrip returns the strip of an opening: the rectangle spanning the
// opening along the wall (centre offsetMM, width widthMM) and depthMM along
// the inward normal. It is the door swing area (depth = door width) and the
// window zone. The strip is exact on axis-aligned walls. Along the wall it
// spans offset -/+ ceil(width/2), so an odd width is rounded outwards by half
// a millimetre; widths are expected to be even. ok is false for a width or
// depth that is not positive.
func WallStrip(w model.WallFrame, offsetMM, widthMM, depthMM int) (s Shape, ok bool) {
	if widthMM <= 0 || depthMM <= 0 {
		return Shape{}, false
	}
	half := (widthMM + 1) / 2
	lo, hi := float64(offsetMM-half), float64(offsetMM+half)
	t := float64(depthMM)
	at := func(along, out float64) (x, z float64) {
		return float64(w.Origin.X) + w.DirX*along + w.NormX*out, float64(w.Origin.Z) + w.DirZ*along + w.NormZ*out
	}
	var q model.Quad
	q[0][0], q[0][1] = at(lo, 0)
	q[1][0], q[1][1] = at(hi, 0)
	q[2][0], q[2][1] = at(hi, t)
	q[3][0], q[3][1] = at(lo, t)
	if !w.AxisAligned {
		return Shape{Q: q}, true
	}
	b := Shape{Q: q}
	x0, z0, x1, z1 := b.Bounds()
	return ExactShape(model.Rect{
		X0: int(math.Round(x0)), Z0: int(math.Round(z0)),
		X1: int(math.Round(x1)), Z1: int(math.Round(z1)),
	}), true
}
