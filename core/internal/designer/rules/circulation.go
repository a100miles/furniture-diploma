package rules

import (
	"github.com/a100miles/furniture-diploma/core/internal/designer/geom"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

const detailDoorBlocked = "door_blocked"

// circulation is H6: a person of walkway width must be able to walk from
// every door to the access zones of the bodies that have any. A room that is
// not rectilinear (or has an invalid grid configuration) yields a single
// violation without nodes whose detail names the reason. A room without doors
// has no circulation violations.
func (s *scene) circulation() []model.Violation {
	if len(s.room.Polygon) < 3 || !s.room.IsRectilinear() {
		return []model.Violation{violation(model.RuleCirculation, geom.ErrUnsupportedRoom.Error())}
	}
	doors := s.circulationDoors()
	if len(doors) == 0 {
		return nil
	}
	grid, err := geom.NewGrid(s.room, s.cfg)
	if err != nil {
		return []model.Violation{violation(model.RuleCirculation, err.Error())}
	}
	s.blockGrid(grid)

	access := s.accessShapes()
	var reach geom.Reach
	var out []model.Violation
	for _, d := range doors {
		seed, ok := s.seedRect(d)
		if !ok {
			continue
		}
		if !grid.Flood(seed, &reach) {
			out = append(out, violation(model.RuleCirculation, detailDoorBlocked, doorNode(d.index)))
			continue
		}
		for bi, shapes := range access {
			if !reachesAny(grid, &reach, shapes) {
				out = append(out, violation(model.RuleCirculation, "", s.bodies[bi].ID, doorNode(d.index)))
			}
		}
	}
	return out
}

// door is a door of the room that stands on an existing wall.
type door struct {
	index int
	wall  model.WallFrame
	open  model.Opening
}

// circulationDoors lists the doors on existing walls, in opening order.
func (s *scene) circulationDoors() []door {
	var out []door
	for i, o := range s.room.Openings {
		if o.Kind != model.OpeningDoor {
			continue
		}
		if w, ok := geom.WallOf(s.room, o.Wall); ok {
			out = append(out, door{index: i, wall: w, open: o})
		}
	}
	return out
}

// seedRect is the rectangle in which the walker stands in the doorway: along
// the wall it spans the opening, widened to at least the walker size, plus one
// cell on each side; along the normal it reaches one walker plus one cell in.
// The grid configuration must be valid.
func (s *scene) seedRect(d door) (model.Rect, bool) {
	g := s.cfg.GridMM
	walker := (s.cfg.WalkwayMM + g - 1) / g * g
	m := max(d.open.WidthMM, walker)
	strip, ok := geom.WallStrip(d.wall, d.open.OffsetMM, m+2*g, walker+g)
	return strip.R, ok
}

// blockGrid blocks the obstacles and the bodies that a person cannot walk under.
func (s *scene) blockGrid(grid *geom.Grid) {
	for _, o := range s.room.Obstacles {
		if !o.Walkable && o.BottomMM < s.cfg.ClearHeightMM {
			grid.Block(geom.ExactShape(o.Rect))
		}
	}
	grid.Freeze()
	for _, b := range s.bodies {
		if b.BottomMM < s.cfg.ClearHeightMM {
			for _, f := range b.foot {
				grid.Block(f)
			}
		}
	}
	grid.Build()
}

// accessShapes maps the index of every body with at least one usable access
// zone to the world shapes of its access zones.
func (s *scene) accessShapes() map[int][]geom.Shape {
	out := map[int][]geom.Shape{}
	for i, b := range s.bodies {
		for _, a := range b.Access {
			if shape, ok := geom.SideShape(b.Body, a.Side, a.DepthMM); ok {
				out[i] = append(out[i], shape)
			}
		}
	}
	return out
}

func reachesAny(grid *geom.Grid, r *geom.Reach, shapes []geom.Shape) bool {
	for _, sh := range shapes {
		if grid.Accessible(r, sh) {
			return true
		}
	}
	return false
}
