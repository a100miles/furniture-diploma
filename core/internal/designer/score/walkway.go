package score

import (
	"fmt"

	"github.com/a100miles/furniture-diploma/core/internal/designer/geom"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// walkway: the share of the nodes that have access zones and are accessible
// from every door for a walker of the preferred walkway width (ergonomics
// "walkway"). It uses the circulation grid of rule H6 and is computed only by
// Full. Not applicable in a room without doors (or one the grid cannot
// handle) and when no node has access zones.
func (s *Scorer) walkway(c *call) (float64, bool) {
	if !c.full || s.grid == nil {
		return 0, false
	}
	s.grid.Reset()
	for _, ni := range s.nodes {
		if ni.n.BottomMM < s.clearHeightMM {
			s.grid.Block(geom.WorldShape(ni.n.Pose, model.BBoxLocal(ni.n.DimsMM[0], ni.n.DimsMM[1])))
		}
	}
	s.grid.Build()

	zones := make([][]geom.Shape, len(s.nodes))
	s.access = s.access[:0]
	withAccess := 0
	for i, ni := range s.nodes {
		body := model.Body{DimsMM: ni.n.DimsMM, Pose: ni.n.Pose}
		for _, a := range s.accessZones(ni.n.Types) {
			if sh, ok := geom.SideShape(body, a.Side, a.DepthMM); ok {
				zones[i] = append(zones[i], sh)
			}
		}
		s.access = append(s.access, len(zones[i]) > 0)
		if len(zones[i]) > 0 {
			withAccess++
		}
	}
	if withAccess == 0 {
		return 0, false
	}
	for _, d := range s.doors {
		reached := d.seedOK && s.grid.Flood(d.seed, &s.reach)
		for i := range s.nodes {
			if s.access[i] && !(reached && s.reachesAny(zones[i])) {
				s.access[i] = false
			}
		}
	}
	for i := range s.nodes {
		if s.access[i] {
			s.f.reachable++
		}
	}
	s.f.withAccess, s.f.walkwayMM = withAccess, s.walkwayMM
	return float64(s.f.reachable) / float64(withAccess), true
}

func (s *Scorer) reachesAny(shapes []geom.Shape) bool {
	for _, sh := range shapes {
		if s.grid.Accessible(&s.reach, sh) {
			return true
		}
	}
	return false
}

func noteWalkway(f *facts, ok bool) string {
	if !ok {
		return "not computed: no door, no access zone or partial search"
	}
	return fmt.Sprintf("%d of %d items with access zones reachable from every door with a %d mm walker",
		f.reachable, f.withAccess, f.walkwayMM)
}

// accessZones merges the access zones of the types of a node conservatively
// (spec/solver.md, section 2): the sides present in every type with a profile,
// at the minimum depth. Types without a profile are ignored. Results are cached.
func (s *Scorer) accessZones(types []string) []model.AccessZone {
	key := signature(types)
	if z, ok := s.accessCache[key]; ok {
		return z
	}
	var merged []model.AccessZone
	first := true
	for _, t := range types {
		p, ok := s.kb.Profile(t)
		if !ok {
			continue
		}
		if first {
			merged, first = p.Access, false
			continue
		}
		kept := merged[:0]
		for _, m := range merged {
			for _, a := range p.Access {
				if a.Side == m.Side {
					m.DepthMM = min(m.DepthMM, a.DepthMM)
					kept = append(kept, m)
					break
				}
			}
		}
		merged = kept
	}
	s.accessCache[key] = merged
	return merged
}
