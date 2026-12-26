// Package rules is the validator of the designer engine: the single authority
// on whether a room layout is valid. It checks the hard rules H1-H8 of
// spec/validator.md and a second implementation must return the same
// violations for the fixtures in spec/fixtures/validator.
//
// Malformed input never panics. Elements that cannot be interpreted are
// skipped: openings on a wall that does not exist, zones and access entries
// with an unknown side or a non-positive depth, rectangles without area. A
// polygon with fewer than three vertices contains nothing, so every body
// violates H1, and H6 reports unsupported_room.
package rules

import (
	"sort"
	"strings"

	"github.com/a100miles/furniture-diploma/core/internal/designer/geom"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// Validate checks hard rules H1-H8 of spec/validator.md.
// It returns the violations sorted by rule, then by nodes joined with ",".
// An empty result means the scene is valid. The room polygon must already be
// in the normalized vertex order (model.Room.Normalize).
func Validate(in model.ValidationInput) []model.Violation {
	s := newScene(in)
	var out []model.Violation
	out = append(out, s.insideRoom()...)
	out = append(out, s.noOverlap()...)
	out = append(out, s.doorSwing()...)
	out = append(out, s.windowZone()...)
	out = append(out, s.useZones()...)
	out = append(out, s.circulation()...)
	out = append(out, s.budget()...)
	out = append(out, s.delivery()...)
	return finalize(out)
}

// scene is the input with the per-body geometry computed once.
type scene struct {
	room      model.Room
	cfg       model.ValidatorConfig
	bodies    []sceneBody
	budgetKZT *int
}

type sceneBody struct {
	model.Body
	foot []geom.Shape
	top  int // bottom_mm + h
}

func newScene(in model.ValidationInput) *scene {
	s := &scene{room: in.Room, cfg: in.Config.WithDefaults(), budgetKZT: in.BudgetKZT}
	s.bodies = make([]sceneBody, len(in.Bodies))
	for i, b := range in.Bodies {
		s.bodies[i] = sceneBody{Body: b, foot: geom.Footprint(b), top: b.BottomMM + b.DimsMM[2]}
	}
	return s
}

// doorHeight is the height of a door: its own, or the configured default.
func (s *scene) doorHeight(o model.Opening) int {
	if o.HeightMM > 0 {
		return o.HeightMM
	}
	return s.cfg.DoorHeightMM
}

// violation builds a violation with sorted nodes.
func violation(rule, detail string, nodes ...string) model.Violation {
	n := append([]string{}, nodes...)
	sort.Strings(n)
	return model.Violation{Rule: rule, Nodes: n, Detail: detail}
}

func doorNode(i int) string   { return "door:" + itoa(i) }
func windowNode(i int) string { return "window:" + itoa(i) }

// finalize removes duplicate violations and sorts the list by rule, then by
// nodes joined with ",", then by detail so the order is fully determined.
func finalize(vs []model.Violation) []model.Violation {
	type key struct{ rule, nodes, detail string }
	seen := make(map[key]bool, len(vs))
	out := make([]model.Violation, 0, len(vs))
	for _, v := range vs {
		k := key{v.Rule, strings.Join(v.Nodes, ","), v.Detail}
		if !seen[k] {
			seen[k] = true
			out = append(out, v)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Rule != b.Rule {
			return a.Rule < b.Rule
		}
		if an, bn := strings.Join(a.Nodes, ","), strings.Join(b.Nodes, ","); an != bn {
			return an < bn
		}
		return a.Detail < b.Detail
	})
	return out
}
