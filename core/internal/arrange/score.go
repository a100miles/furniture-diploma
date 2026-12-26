package arrange

import (
	"math"
	"slices"
)

// walkway is the depth kept free in front of a piece.
const walkway = .6

// order places the pieces that define a room first, then those that relate to them.
var order = []string{"bed", "sofa", "wardrobe", "desk", "tv_stand", "bookshelf", "nightstand", "coffee_table", "armchair", "office_chair"}

var againstWall = map[string]bool{"sofa": true, "bed": true, "wardrobe": true, "bookshelf": true, "tv_stand": true, "desk": true, "nightstand": true}

// anchor is a piece that already has its place, in the solver's convention.
type anchor struct {
	Piece
	spot
	rect Rect
}

func anchored(p Placed) anchor {
	s := spot{p.X, p.Z, Flip(p.Rotation)}
	return anchor{p.Piece, s, footprint(p.Width, p.Depth, s)}
}

func first(placed []anchor, category string) *anchor {
	for i := range placed {
		if placed[i].Category == category {
			return &placed[i]
		}
	}
	return nil
}

// facing is 1 when s faces the point and -1 when it faces away.
func facing(s spot, x, z float64) float64 {
	fx, fz := front(s.rot)
	dx, dz := x-s.x, z-s.z
	n := math.Hypot(dx, dz)
	if n == 0 {
		n = 1
	}
	return (fx*dx + fz*dz) / n
}

func frontZone(r Rect, rot int, depth float64) Rect {
	fx, fz := front(rot)
	switch {
	case fz > 0:
		return Rect{r.X0, r.Z1, r.X1, r.Z1 + depth}
	case fz < 0:
		return Rect{r.X0, r.Z0 - depth, r.X1, r.Z0}
	case fx > 0:
		return Rect{r.X1, r.Z0, r.X1 + depth, r.Z1}
	default:
		return Rect{r.X0 - depth, r.Z0, r.X0, r.Z1}
	}
}

// rules scores a legal position by interior design guidelines (Merrell et al.
// 2011; Yu et al. 2011). gaps holds the distances the relations aim for.
func rules(p Piece, s spot, r Rect, room *Room, placed []anchor, doors []Rect, gaps gaps) float64 {
	v := 0.
	cx, cz := room.Width/2, room.Length/2
	zone := frontZone(r, s.rot, walkway)
	blocked := !zone.Inside(room)
	for i := 0; i < len(placed) && !blocked; i++ {
		blocked = zone.Intersects(placed[i].rect)
	}
	if blocked {
		v -= 2
	}
	for _, d := range doors {
		v += min(math.Hypot(s.x-(d.X0+d.X1)/2, s.z-(d.Z0+d.Z1)/2), 3) * .3
	}
	sideways := s.rot%180 != 0
	switch p.Category {
	case "bed", "sofa":
		// The middle of a long wall, facing into the room.
		along, wall := s.x, room.Width
		if sideways {
			along, wall = s.z, room.Length
		}
		v += 2*facing(s, cx, cz) - math.Abs(along-wall/2) + .5*wall
	case "tv_stand":
		if sofa := first(placed, "sofa"); sofa != nil {
			v += 3*facing(s, sofa.x, sofa.z) + 3*facing(sofa.spot, s.x, s.z)
			v -= math.Abs(math.Hypot(s.x-sofa.x, s.z-sofa.z) - gaps.tvSofa)
		}
	case "coffee_table":
		if sofa := first(placed, "sofa"); sofa != nil {
			fx, fz := front(sofa.rot)
			reach := sofa.Depth/2 + gaps.coffeeTable + p.Depth/2
			v -= 3 * math.Hypot(s.x-(sofa.x+fx*reach), s.z-(sofa.z+fz*reach))
			if s.rot%180 == sofa.rot%180 {
				v++
			}
		} else {
			v -= math.Hypot(s.x-cx, s.z-cz)
		}
	case "armchair":
		if table := first(placed, "coffee_table"); table != nil {
			v += 2*facing(s, table.x, table.z) - 2*math.Abs(math.Hypot(s.x-table.x, s.z-table.z)-gaps.armchair)
		} else if sofa := first(placed, "sofa"); sofa != nil {
			v += 2*facing(s, sofa.x, sofa.z) - 2*math.Abs(math.Hypot(s.x-sofa.x, s.z-sofa.z)-ruleGaps.armchair)
		}
	case "nightstand":
		if bed := first(placed, "bed"); bed != nil {
			fx, fz := front(bed.rot)
			side, back := bed.Width/2+p.Width/2+gaps.nightstand, -(bed.Depth/2 - p.Depth/2)
			near := math.Inf(1)
			for _, k := range []float64{-1, 1} {
				near = min(near, math.Hypot(s.x-(bed.x-fz*side*k+fx*back), s.z-(bed.z+fx*side*k+fz*back)))
			}
			v -= 3 * near
			if s.rot == bed.rot {
				v++
			}
		}
	case "office_chair":
		if desk := first(placed, "desk"); desk != nil {
			fx, fz := front(desk.rot)
			reach := desk.Depth/2 + p.Depth/2 + .05
			v += 2*facing(s, desk.x, desk.z) - 3*math.Hypot(s.x-(desk.x+fx*reach), s.z-(desk.z+fz*reach))
		}
	case "wardrobe", "bookshelf":
		// Near a corner keeps the middle of the room open.
		v -= .5 * math.Hypot(min(s.x, room.Width-s.x), min(s.z, room.Length-s.z))
	}
	return v
}

// Known reports whether the solver has rules for a category.
func Known(category string) bool { return slices.Contains(order, category) }
