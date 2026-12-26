package rules

import (
	"strconv"

	"github.com/a100miles/furniture-diploma/core/internal/designer/geom"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

func itoa(i int) string { return strconv.Itoa(i) }

// insideRoom is H1: every footprint rectangle of a body must be inside the room.
func (s *scene) insideRoom() []model.Violation {
	var out []model.Violation
	for _, b := range s.bodies {
		for _, f := range b.foot {
			if !geom.InsideRoom(s.room.Polygon, f) {
				out = append(out, violation(model.RuleInsideRoom, "", b.ID))
				break
			}
		}
	}
	return out
}

// noOverlap is H2: two bodies, or a body and an obstacle, may not overlap in
// plan while their vertical extents meet.
func (s *scene) noOverlap() []model.Violation {
	var out []model.Violation
	for i, a := range s.bodies {
		for _, b := range s.bodies[i+1:] {
			if geom.ExtentsMeet(a.BottomMM, a.top, b.BottomMM, b.top) && geom.AnyOverlapAny(a.foot, b.foot) {
				out = append(out, violation(model.RuleNoOverlap, "", a.ID, b.ID))
			}
		}
		for _, o := range s.room.Obstacles {
			if geom.ExtentsMeet(a.BottomMM, a.top, o.BottomMM, o.TopMM) && s.overlapsObstacle(a, o) {
				out = append(out, violation(model.RuleNoOverlap, "", a.ID, obstacleNode(o)))
			}
		}
	}
	return out
}

func (s *scene) overlapsObstacle(b sceneBody, o model.Obstacle) bool {
	return !geom.IsEmpty(o.Rect) && geom.AnyOverlap(b.foot, geom.ExactShape(o.Rect))
}

func obstacleNode(o model.Obstacle) string { return "obstacle:" + o.ID }

// doorSwing is H3: nothing below the door height may stand in the swing strip
// of a door that opens into the room.
func (s *scene) doorSwing() []model.Violation {
	var out []model.Violation
	for i, o := range s.room.Openings {
		if o.Kind != model.OpeningDoor || (o.Opens != "" && o.Opens != "in") {
			continue
		}
		strip, ok := s.openingStrip(o, o.WidthMM)
		if !ok {
			continue
		}
		for _, b := range s.bodies {
			if b.BottomMM < s.doorHeight(o) && geom.AnyOverlap(b.foot, strip) {
				out = append(out, violation(model.RuleDoorSwing, "", b.ID, doorNode(i)))
			}
		}
	}
	return out
}

// windowZone is H4: nothing that rises above the sill may stand in the window zone.
func (s *scene) windowZone() []model.Violation {
	var out []model.Violation
	for i, o := range s.room.Openings {
		if o.Kind != model.OpeningWindow {
			continue
		}
		strip, ok := s.openingStrip(o, s.cfg.WindowZoneMM)
		if !ok {
			continue
		}
		for _, b := range s.bodies {
			if b.top > o.SillMM && geom.AnyOverlap(b.foot, strip) {
				out = append(out, violation(model.RuleWindowZone, "", b.ID, windowNode(i)))
			}
		}
	}
	return out
}

// openingStrip is the wall strip of an opening; ok is false when the opening
// is on a wall that does not exist or has no usable size.
func (s *scene) openingStrip(o model.Opening, depth int) (geom.Shape, bool) {
	w, ok := geom.WallOf(s.room, o.Wall)
	if !ok {
		return geom.Shape{}, false
	}
	return geom.WallStrip(w, o.OffsetMM, o.WidthMM, depth)
}
