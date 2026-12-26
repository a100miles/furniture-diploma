package score

import (
	"fmt"
	"math"

	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// relations: mean over the knowledge-base relations whose roles are both
// present of the best value over all pairs of nodes with those roles. A
// relation that cannot be evaluated (a role missing, near_window without
// windows, symmetry without any neighbour) is skipped.
func (s *Scorer) relations(*call) (float64, bool) {
	var sum float64
	for _, r := range s.rels {
		v, ok := s.relationValue(r)
		if !ok {
			continue
		}
		sum += v
		s.f.relDone++
		if v >= 1-1e-9 {
			s.f.relFull++
		}
	}
	if s.f.relDone == 0 {
		return 0, false
	}
	return sum / float64(s.f.relDone), true
}

func noteRelations(f *facts, ok bool) string {
	if !ok {
		return "no relation has both of its roles placed"
	}
	return fmt.Sprintf("%d of %d relations fully satisfied", f.relFull, f.relDone)
}

func (s *Scorer) relationValue(r kb.Relation) (float64, bool) {
	if r.Kind == kb.RelationNearWindow {
		return s.bestNode(r.FromRole, func(ni *nodeInfo) (float64, bool) { return s.nearWindow(ni.b) })
	}
	if r.Kind == kb.RelationSymmetry {
		return s.symmetry(r)
	}
	return s.bestPair(r)
}

// bestNode returns the best value over the nodes of a role.
func (s *Scorer) bestNode(role string, value func(*nodeInfo) (float64, bool)) (float64, bool) {
	best, found := 0.0, false
	for i := range s.nodes {
		if s.nodes[i].n.Role != role {
			continue
		}
		if v, ok := value(&s.nodes[i]); ok && (!found || v > best) {
			best, found = v, true
		}
	}
	return best, found
}

// nearWindow is 1 when the box is within 1000 mm of a window strip, falling
// linearly to 0 at 3000 mm. It is not applicable in a room without windows.
func (s *Scorer) nearWindow(b box) (float64, bool) {
	if len(s.windows) == 0 {
		return 0, false
	}
	d := math.Inf(1)
	for _, w := range s.windows {
		d = math.Min(d, b.gap(w))
	}
	return ramp(d, 3000, 1000), true
}

// bestPair returns the best value of a distance or facing relation
// over all pairs of a from node and a to node.
func (s *Scorer) bestPair(r kb.Relation) (float64, bool) {
	best, found := 0.0, false
	for i := range s.nodes {
		from := &s.nodes[i]
		if from.n.Role != r.FromRole {
			continue
		}
		for j := range s.nodes {
			to := &s.nodes[j]
			if i == j || to.n.Role != r.ToRole {
				continue
			}
			var v float64
			switch r.Kind {
			case kb.RelationDistance:
				v = distanceValue(from.b.gap(to.b), float64(r.MinMM), float64(r.MaxMM))
			case kb.RelationFacing:
				v = ramp(facingCos(from.n, to.n), 0, 0.9)
			default:
				return 0, false
			}
			if !found || v > best {
				best, found = v, true
			}
		}
	}
	return best, found
}

// distanceValue is 1 inside [lo, hi], falling linearly to 0 at lo/2 and at 1.5*hi.
func distanceValue(d, lo, hi float64) float64 {
	switch {
	case d < lo:
		return ramp(d, lo/2, lo)
	case d > hi:
		return ramp(d, 1.5*hi, hi)
	}
	return 1
}

// facingCos is the cosine of the angle between the front of from and the
// direction from the centre of from to the centre of to. It is 0 when the
// centres coincide.
func facingCos(from, to *model.Node) float64 {
	fx, fz := model.FrontDir(from.Pose.RotDeg)
	dx, dz := float64(to.Pose.XMM-from.Pose.XMM), float64(to.Pose.ZMM-from.Pose.ZMM)
	l := math.Hypot(dx, dz)
	if l == 0 {
		return 0
	}
	return (fx*dx + fz*dz) / l
}

// symmetry rates, for every node of the to role, the from nodes whose centre
// lies beyond its left or right edge in its own frame: 1 with a neighbour on
// both sides, 0.5 with one. The best to node counts; without any neighbour the
// relation is not applicable.
func (s *Scorer) symmetry(r kb.Relation) (float64, bool) {
	best, found := 0.0, false
	for j := range s.nodes {
		to := &s.nodes[j]
		if to.n.Role != r.ToRole {
			continue
		}
		fx, fz := model.FrontDir(to.n.Pose.RotDeg)
		half := float64(to.n.DimsMM[0]) / 2
		var left, right bool
		for i := range s.nodes {
			from := &s.nodes[i]
			if i == j || from.n.Role != r.FromRole {
				continue
			}
			dx, dz := float64(from.n.Pose.XMM-to.n.Pose.XMM), float64(from.n.Pose.ZMM-to.n.Pose.ZMM)
			lx := dx*fz - dz*fx // local +x axis is (fz, -fx)
			right = right || lx >= half
			left = left || lx <= -half
		}
		v := 0.0
		switch {
		case left && right:
			v = 1
		case left || right:
			v = 0.5
		default:
			continue
		}
		if !found || v > best {
			best, found = v, true
		}
	}
	return best, found
}
