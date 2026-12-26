package rules

import (
	"slices"
	"sort"

	"github.com/a100miles/furniture-diploma/core/internal/designer/geom"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

const (
	detailZoneOutside = "zone_outside_room"
	detailAnyOfPrefix = "any_of:"
)

// useZones is H5. A zone fails when it leaves the room, overlaps a body that
// is not one of its companions, or overlaps an obstacle; only bodies and
// obstacles that start below clear_height_mm count, because a person walks
// under anything higher. Zones with the same non-empty any_of key form a
// group that is violated only when all of its zones fail.
func (s *scene) useZones() []model.Violation {
	var out []model.Violation
	for oi, owner := range s.bodies {
		groupFailed := map[string]bool{}
		for _, z := range owner.Zones {
			shape, ok := geom.SideShape(owner.Body, z.Side, z.DepthMM)
			if !ok {
				continue
			}
			outside := !geom.InsideRoom(s.room.Polygon, shape)
			intruders := s.intruders(oi, z, shape)
			failed := outside || len(intruders) > 0
			if z.AnyOf != "" {
				if prev, seen := groupFailed[z.AnyOf]; !seen || prev {
					groupFailed[z.AnyOf] = failed
				}
				continue
			}
			if outside {
				out = append(out, violation(model.RuleUseZone, detailZoneOutside, owner.ID))
			}
			for _, n := range intruders {
				out = append(out, violation(model.RuleUseZone, "", owner.ID, n))
			}
		}
		keys := make([]string, 0, len(groupFailed))
		for k := range groupFailed {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if groupFailed[k] {
				out = append(out, violation(model.RuleUseZone, detailAnyOfPrefix+k, owner.ID))
			}
		}
	}
	return out
}

// intruders lists the nodes (body ids and obstacle nodes) that make the zone
// of body oi fail.
func (s *scene) intruders(oi int, z model.Zone, zone geom.Shape) []string {
	var out []string
	for i, b := range s.bodies {
		if i != oi && b.BottomMM < s.cfg.ClearHeightMM && !slices.Contains(z.Companions, b.Role) &&
			geom.AnyOverlap(b.foot, zone) {
			out = append(out, b.ID)
		}
	}
	for _, o := range s.room.Obstacles {
		if !o.Walkable && o.BottomMM < s.cfg.ClearHeightMM && !geom.IsEmpty(o.Rect) && geom.Overlap(zone, geom.ExactShape(o.Rect)) {
			out = append(out, obstacleNode(o))
		}
	}
	return out
}
