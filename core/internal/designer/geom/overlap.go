package geom

import (
	"math"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// RectsOverlap reports whether two integer rectangles share positive area.
// Touching edges or corners do not overlap.
func RectsOverlap(a, b model.Rect) bool {
	return a.X0 < b.X1 && b.X0 < a.X1 && a.Z0 < b.Z1 && b.Z0 < a.Z1
}

// Overlap reports whether two shapes share positive area. Two exact shapes
// are compared with integers; otherwise the separating axis test runs in
// float64 and the shapes overlap only if they penetrate by more than
// Tolerance on every axis. The test is symmetric.
func Overlap(a, b Shape) bool {
	if a.Exact && b.Exact {
		return RectsOverlap(a.R, b.R)
	}
	return quadsOverlap(a.Quad(), b.Quad(), Tolerance)
}

// AnyOverlap reports whether any shape of as overlaps b.
func AnyOverlap(as []Shape, b Shape) bool {
	for _, a := range as {
		if Overlap(a, b) {
			return true
		}
	}
	return false
}

// AnyOverlapAny reports whether any shape of as overlaps any shape of bs.
func AnyOverlapAny(as, bs []Shape) bool {
	for _, b := range bs {
		if AnyOverlap(as, b) {
			return true
		}
	}
	return false
}

// ExtentsMeet reports whether the vertical extents [bottomA, topA) and
// [bottomB, topB) intersect (2.5D rule: a wall shelf above a low chest does
// not collide with it).
func ExtentsMeet(bottomA, topA, bottomB, topB int) bool {
	return bottomA < topB && bottomB < topA
}

// quadsOverlap is the separating axis test on two convex quads. They overlap
// iff the projections intersect by more than tol on every candidate axis,
// which are the edge normals of both quads.
func quadsOverlap(a, b model.Quad, tol float64) bool {
	for _, q := range [2]model.Quad{a, b} {
		for e := 0; e < 2; e++ {
			ex, ez := q[e+1][0]-q[e][0], q[e+1][1]-q[e][1]
			l := math.Hypot(ex, ez)
			if l == 0 {
				return false
			}
			nx, nz := -ez/l, ex/l
			alo, ahi := project(a, nx, nz)
			blo, bhi := project(b, nx, nz)
			if math.Min(ahi, bhi)-math.Max(alo, blo) <= tol {
				return false
			}
		}
	}
	return true
}

func project(q model.Quad, nx, nz float64) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, c := range q {
		p := c[0]*nx + c[1]*nz
		lo, hi = math.Min(lo, p), math.Max(hi, p)
	}
	return lo, hi
}
