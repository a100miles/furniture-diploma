package geom

import (
	"math"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

type point = [2]float64

// InsideRoom implements the inside-room test of spec/validator.md for one
// shape against the room polygon:
//
//	(a) every corner is inside the polygon or on its boundary;
//	(b) no polygon vertex lies strictly inside the shape;
//	(c) no shape edge properly crosses a polygon edge;
//	(d) the centre of the shape is inside the polygon or on its boundary.
//
// (d) catches a shape that exactly fills a pocket outside the room, such as
// the slot of a U-shaped room: all its corners are polygon vertices, so (a),
// (b) and (c) alone would accept it.
//
// Exact shapes use tolerance 0 (all values are integers below 2^53, so the
// float64 arithmetic is exact); quads use Tolerance. A polygon with fewer than
// three vertices contains nothing.
func InsideRoom(poly []model.Vec, s Shape) bool {
	n := len(poly)
	if n < 3 {
		return false
	}
	eps := 0.0
	if !s.Exact {
		eps = Tolerance
	}
	q := s.Quad()
	for _, c := range q {
		if !pointInPolygon(poly, c, eps) {
			return false
		}
	}
	centre := point{(q[0][0] + q[2][0]) / 2, (q[0][1] + q[2][1]) / 2}
	if !pointInPolygon(poly, centre, eps) {
		return false
	}
	for _, v := range poly {
		if strictlyInside(q, point{float64(v.X), float64(v.Z)}, eps) {
			return false
		}
	}
	for i := range q {
		a, b := q[i], q[(i+1)%4]
		for j := range poly {
			c, d := poly[j], poly[(j+1)%n]
			if properCross(a, b, point{float64(c.X), float64(c.Z)}, point{float64(d.X), float64(d.Z)}, eps) {
				return false
			}
		}
	}
	return true
}

// side classifies p against the directed line a->b: +1 when p is on the left
// (inward for a counter-clockwise polygon) by more than eps millimetres, -1
// when on the right by more than eps, 0 otherwise. Comparing the cross product
// with eps*|ab| avoids a division and stays exact for eps = 0.
func side(a, b, p point, eps float64) int {
	ex, ez := b[0]-a[0], b[1]-a[1]
	cross := ex*(p[1]-a[1]) - ez*(p[0]-a[0])
	lim := eps * math.Hypot(ex, ez)
	switch {
	case cross > lim:
		return 1
	case cross < -lim:
		return -1
	}
	return 0
}

// onSegment reports whether p is within eps of the segment a-b.
func onSegment(a, b, p point, eps float64) bool {
	if side(a, b, p, eps) != 0 {
		return false
	}
	ex, ez := b[0]-a[0], b[1]-a[1]
	dot := ex*(p[0]-a[0]) + ez*(p[1]-a[1])
	l2 := ex*ex + ez*ez
	slack := eps * math.Hypot(ex, ez)
	return dot >= -slack && dot <= l2+slack
}

// pointInPolygon reports whether p is inside the polygon or on its boundary.
func pointInPolygon(poly []model.Vec, p point, eps float64) bool {
	winding := 0
	for i := range poly {
		a := point{float64(poly[i].X), float64(poly[i].Z)}
		b := point{float64(poly[(i+1)%len(poly)].X), float64(poly[(i+1)%len(poly)].Z)}
		if onSegment(a, b, p, eps) {
			return true
		}
		if a[1] <= p[1] {
			if b[1] > p[1] && side(a, b, p, 0) > 0 {
				winding++
			}
		} else if b[1] <= p[1] && side(a, b, p, 0) < 0 {
			winding--
		}
	}
	return winding != 0
}

// strictlyInside reports whether p is inside the convex quad by more than eps
// from every edge.
func strictlyInside(q model.Quad, p point, eps float64) bool {
	for i := range q {
		if side(q[i], q[(i+1)%4], p, eps) <= 0 {
			return false
		}
	}
	return true
}

// properCross reports whether segments a-b and c-d cross at a point that is
// interior to both, i.e. each segment has its ends strictly on opposite sides
// of the other.
func properCross(a, b, c, d point, eps float64) bool {
	return side(a, b, c, eps)*side(a, b, d, eps) < 0 && side(c, d, a, eps)*side(c, d, b, eps) < 0
}
