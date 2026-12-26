package arrange

import "math"

// Wish is one spatial preference the language model read from a request.
type Wish struct {
	Category string `json:"category"`
	Location string `json:"location"` // left_wall, right_wall, back_wall, front_wall, center, corner, near_window, away_from_door, any
	Relation string `json:"relation"` // near, beside, facing, opposite, in_front_of, away_from, none
	Target   string `json:"target"`
}

// Preferences are soft: they choose between legal positions.
type Preferences struct {
	Wishes     []Wish `json:"wishes"`
	OpenCenter bool   `json:"open_center"`
}

func (p Preferences) empty() bool { return len(p.Wishes) == 0 && !p.OpenCenter }

// flexible reports whether a wish may pull a wall piece away from the walls.
func (p Preferences) flexible(category string) bool {
	for _, w := range p.Wishes {
		if w.Category == category && (w.Location == "near_window" || w.Location == "center" || w.Relation != "none") {
			return true
		}
	}
	return false
}

func (room *Room) point(o Opening) (float64, float64) {
	switch o.Wall {
	case "back":
		return o.Offset, 0
	case "front":
		return o.Offset, room.Length
	case "left":
		return 0, o.Offset
	default:
		return room.Width, o.Offset
	}
}

// wallGap is the distance from a wall and the solver rotation that faces away from it.
func wallGap(room *Room, r Rect, location string) (gap float64, rot int, ok bool) {
	switch location {
	case "left_wall":
		return r.X0, 90, true
	case "right_wall":
		return room.Width - r.X1, 270, true
	case "back_wall":
		return r.Z0, 0, true
	case "front_wall":
		return room.Length - r.Z1, 180, true
	}
	return 0, 0, false
}

func (p Preferences) score(category string, room *Room, s spot, r Rect, placed []anchor) float64 {
	cx, cz := room.Width/2, room.Length/2
	v := 0.
	if p.OpenCenter {
		v -= 12 * max(0, min(cx, cz)*.65-r.distance(cx, cz))
	}
	for _, w := range p.Wishes {
		if w.Category != category {
			continue
		}
		if gap, rot, ok := wallGap(room, r, w.Location); ok {
			v -= 16 * gap
			if s.rot != rot {
				v -= 4
			}
		}
		switch w.Location {
		case "center":
			v -= 16 * math.Hypot(s.x-cx, s.z-cz)
		case "corner":
			v -= 12 * (min(r.X0, room.Width-r.X1) + min(r.Z0, room.Length-r.Z1))
		case "near_window", "away_from_door":
			openings, weight := room.Doors, 6.
			if w.Location == "near_window" {
				weight, openings = -10, nil
				for _, o := range room.Windows {
					openings = append(openings, o.Opening)
				}
			}
			gap := math.Inf(1)
			for _, o := range openings {
				x, z := room.point(o)
				gap = min(gap, math.Hypot(s.x-x, s.z-z))
			}
			if len(openings) > 0 {
				v += weight * gap
			}
		}
		if w.Target == "" || w.Relation == "none" {
			continue
		}
		t := first(placed, w.Target)
		if t == nil {
			continue
		}
		dx, dz := t.x-s.x, t.z-s.z
		length := math.Hypot(dx, dz)
		if length == 0 {
			length = 1
		}
		tx, tz := front(t.rot)
		faces, along, across := facing(s, t.x, t.z), -(dx*tx + dz*tz), math.Abs(dx*tz-dz*tx)
		switch w.Relation {
		case "facing":
			v += 16 * faces
		case "opposite":
			v += 12*(faces+along/length) - 5*across + min(length, 3)
		case "in_front_of":
			v += 15*along/length - 4*across - max(0, length-1.5)
		case "beside":
			v -= 10*math.Abs(along) + 5*length
		case "near":
			v -= 6 * length
		case "away_from":
			v += 6 * length
		}
	}
	return v
}

// Missed explains wall wishes that the layout could not meet.
func Missed(room *Room, items []Placed, p Preferences) []string {
	out := []string{}
	for _, w := range p.Wishes {
		for _, item := range items {
			gap, rot, ok := wallGap(room, item.Rect(), w.Location)
			if !ok || item.Category != w.Category {
				continue
			}
			if gap > .05 || againstWall[item.Category] && Flip(item.Rotation) != rot {
				out = append(out, "The "+words(item.Category)+" could not be placed as requested on the "+
					words(w.Location)+". Check the available space and openings.")
				break
			}
		}
	}
	return out
}
