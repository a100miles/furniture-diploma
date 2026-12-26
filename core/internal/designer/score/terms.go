package score

import (
	"fmt"
	"math"
)

// termDef is one row of the table of spec/solver.md, section 6.
type termDef struct {
	id     string
	fam    int
	weight float64
	eval   func(s *Scorer, c *call) (value float64, applicable bool)
	note   func(f *facts, applicable bool) string
}

// terms lists the terms in the order of the spec table.
var terms = [nTerms]termDef{
	{"utility", famFunction, 3, (*Scorer).utility, noteUtility},
	{"relations", famFunction, 2, (*Scorer).relations, noteRelations},
	{"openness", famComfort, 2, (*Scorer).openness, noteOpenness},
	{"walkway", famComfort, 2, (*Scorer).walkway, noteWalkway},
	{"door_clearance", famComfort, 1, (*Scorer).doorClearance, noteDoorClearance},
	{"snap", famDesign, 2, (*Scorer).snap, noteSnap},
	{"slivers", famDesign, 2, (*Scorer).slivers, noteSlivers},
	{"proportion", famDesign, 1, (*Scorer).proportion, noteProportion},
	{"prefer", famDesign, 2, (*Scorer).prefer, notePrefer},
	{"balance", famDesign, 1, (*Scorer).balance, noteBalance},
	{"taste", famStyle, 2, (*Scorer).taste, noteTaste},
	{"coherence", famStyle, 1, (*Scorer).coherence, noteCoherence},
	{"budget_use", famStyle, 1, (*Scorer).budgetUse, noteBudgetUse},
	{"near", famWishes, 1, (*Scorer).nearWish, noteNearWish},
}

// nTerms is the number of rows of terms; a test checks that the table is full.
const nTerms = 14

// facts are the measured numbers the terms leave behind for their notes.
type facts struct {
	placed, maxItems                              int     // utility
	utility                                       float64 // utility
	relDone, relFull                              int     // relations: evaluated, fully satisfied
	footprintShare                                float64 // openness
	roomAreaM2                                    float64 // openness
	reachable, withAccess                         int     // walkway
	walkwayMM                                     int
	nDoors                                        int     // door_clearance
	nearestDoorMM                                 float64 // distance of the closest item to the tightest door; -1 when none
	snapNodes, snapFull, snapPartial, snapLattice int
	gaps, slivers                                 int
	anchors                                       int
	propMin, propMax                              float64
	hinted, hintFull                              int
	hintMean                                      float64
	centroidOffMM                                 float64
	style                                         Style
	wished                                        int     // near: nodes with a wished position
	wishDistMM                                    float64 // near: mean distance to it
}

// utility: sum over slots of utility * placed / count_max, divided by the sum
// of the utilities. Not applicable when no slot has a utility.
func (s *Scorer) utility(*call) (float64, bool) {
	var num, den float64
	for i, sl := range s.slots {
		if sl.CountMax <= 0 {
			continue
		}
		placed := min(s.placed[i], sl.CountMax)
		s.f.placed += placed
		s.f.maxItems += sl.CountMax
		num += sl.Utility * float64(placed) / float64(sl.CountMax)
		den += sl.Utility
	}
	if den <= 0 {
		return 0, false
	}
	s.f.utility = num / den
	return s.f.utility, true
}

func noteUtility(f *facts, ok bool) string {
	if !ok {
		return "no slot has a positive utility"
	}
	return fmt.Sprintf("%d of %d slot items placed, utility %.2f", f.placed, f.maxItems, f.utility)
}

// nearWish: mean over the nodes whose role is in Brief.Near of
// 1 - ramp(d, 0, 3000), d being the distance from the node centre to the point.
func (s *Scorer) nearWish(*call) (float64, bool) {
	if len(s.near) == 0 {
		return 0, false
	}
	var sum float64
	for _, ni := range s.nodes {
		p, ok := s.near[ni.n.Role]
		if !ok {
			continue
		}
		d := math.Hypot(float64(ni.n.Pose.XMM-p.X), float64(ni.n.Pose.ZMM-p.Z))
		s.f.wished++
		s.f.wishDistMM += d
		sum += 1 - ramp(d, 0, 3000)
	}
	if s.f.wished == 0 {
		return 0, false
	}
	s.f.wishDistMM /= float64(s.f.wished)
	return sum / float64(s.f.wished), true
}

func noteNearWish(f *facts, ok bool) string {
	if !ok {
		return "no item has a wished position"
	}
	return fmt.Sprintf("%d items with a wished position, on average %.0f mm from it", f.wished, f.wishDistMM)
}

// openness: ramp(1 - footprint area / room area, 0.45, 0.70). Footprints are
// bounding boxes, so overlapping items are counted twice.
func (s *Scorer) openness(*call) (float64, bool) {
	if s.roomArea <= 0 {
		return 0, false
	}
	var area float64
	for _, ni := range s.nodes {
		area += float64(ni.n.DimsMM[0]) * float64(ni.n.DimsMM[1])
	}
	s.f.footprintShare = area / s.roomArea
	s.f.roomAreaM2 = s.roomArea / 1e6
	return ramp(1-s.f.footprintShare, 0.45, 0.70), true
}

func noteOpenness(f *facts, ok bool) string {
	if !ok {
		return "room has no area"
	}
	return fmt.Sprintf("free floor %.0f%% of %.1f m2", 100*(1-f.footprintShare), f.roomAreaM2)
}

// doorClearance: mean over doors of ramp(d, 600, 1200), d being the distance
// from the centre of the door opening to the nearest footprint (infinite when
// nothing is placed). Not applicable without doors.
func (s *Scorer) doorClearance(*call) (float64, bool) {
	if len(s.doors) == 0 {
		return 0, false
	}
	s.f.nDoors, s.f.nearestDoorMM = len(s.doors), -1
	var sum float64
	for _, d := range s.doors {
		near := math.Inf(1)
		for _, ni := range s.nodes {
			near = math.Min(near, ni.b.distTo(d.x, d.z))
		}
		sum += ramp(near, 600, 1200)
		if !math.IsInf(near, 1) && (s.f.nearestDoorMM < 0 || near < s.f.nearestDoorMM) {
			s.f.nearestDoorMM = near
		}
	}
	return sum / float64(len(s.doors)), true
}

func noteDoorClearance(f *facts, ok bool) string {
	switch {
	case !ok:
		return "room has no doors"
	case f.nearestDoorMM < 0:
		return fmt.Sprintf("doors: %d, no item placed", f.nDoors)
	}
	return fmt.Sprintf("doors: %d, nearest item %.0f mm from a door centre", f.nDoors, f.nearestDoorMM)
}

// balance: 1 - ramp(dist, 0, 0.35 * half diagonal of the room bounds), where
// dist is the distance from the centre of the room bounds to the centroid of
// the footprints weighted by w * d * h.
func (s *Scorer) balance(*call) (float64, bool) {
	var sx, sz, sw float64
	for _, ni := range s.nodes {
		w := float64(ni.n.DimsMM[0]) * float64(ni.n.DimsMM[1]) * float64(ni.n.DimsMM[2])
		sx += w * float64(ni.n.Pose.XMM)
		sz += w * float64(ni.n.Pose.ZMM)
		sw += w
	}
	if sw <= 0 || s.halfDiag <= 0 {
		return 0, false
	}
	s.f.centroidOffMM = math.Hypot(sx/sw-s.cx, sz/sw-s.cz)
	return 1 - ramp(s.f.centroidOffMM, 0, 0.35*s.halfDiag), true
}

func noteBalance(f *facts, ok bool) string {
	if !ok {
		return "no item with volume placed"
	}
	return fmt.Sprintf("mass centroid %.0f mm from the room centre", f.centroidOffMM)
}

// taste, coherence and budget_use are supplied after product assignment.
func (s *Scorer) taste(c *call) (float64, bool) {
	if c.style == nil {
		return 0, false
	}
	s.f.style = *c.style
	return c.style.Taste, true
}

func (s *Scorer) coherence(c *call) (float64, bool) {
	if c.style == nil {
		return 0, false
	}
	return c.style.Coherence, true
}

func (s *Scorer) budgetUse(c *call) (float64, bool) {
	if c.style == nil {
		return 0, false
	}
	return c.style.BudgetUse, true
}

const noStyle = "products not assigned yet"

func noteTaste(f *facts, ok bool) string {
	if !ok {
		return noStyle
	}
	return fmt.Sprintf("mean unary score %.2f", clamp01(f.style.Taste))
}

func noteCoherence(f *facts, ok bool) string {
	if !ok {
		return noStyle
	}
	return fmt.Sprintf("set coherence %.2f", clamp01(f.style.Coherence))
}

func noteBudgetUse(f *facts, ok bool) string {
	if !ok {
		return noStyle
	}
	return fmt.Sprintf("budget use score %.2f", clamp01(f.style.BudgetUse))
}
