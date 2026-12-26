package score

import (
	"fmt"
	"math"
	"slices"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// onWall reports whether the node's back stands on a wall of the room.
func (s *Scorer) onWall(n *model.Node) bool {
	k := n.Attach.Kind
	return (k == model.AttachWall || k == model.AttachOpposite) && n.Attach.Wall >= 0 && n.Attach.Wall < len(s.walls)
}

// snap: mean over the nodes attached by wall or opposite of how clean their
// position is. Full for a corner, wall centre, window centre or beside a
// neighbour, and for an opposite node with offset 0; 0.6 for an opening edge,
// a segment centre and an opposite node with an offset; 0.2 for the lattice.
// Nodes with another label (manual, unknown, empty) are not counted.
func (s *Scorer) snap(*call) (float64, bool) {
	var sum float64
	for _, ni := range s.nodes {
		n := ni.n
		v, ok := snapValue(n)
		if !ok || !s.onWall(n) {
			continue
		}
		sum += v
		s.f.snapNodes++
		switch {
		case v >= 1:
			s.f.snapFull++
		case v >= 0.6:
			s.f.snapPartial++
		default:
			s.f.snapLattice++
		}
	}
	if s.f.snapNodes == 0 {
		return 0, false
	}
	return sum / float64(s.f.snapNodes), true
}

func snapValue(n *model.Node) (float64, bool) {
	if n.Attach.Kind == model.AttachOpposite {
		if n.Attach.OffsetMM == 0 {
			return 1, true
		}
		return 0.6, true
	}
	switch n.Attach.Snap {
	case "corner_start", "corner_end", "wall_center", "window_center", "beside_node":
		return 1, true
	case "opening_edge", "segment_center":
		return 0.6, true
	case "lattice":
		return 0.2, true
	}
	return 0, false
}

func noteSnap(f *facts, ok bool) string {
	if !ok {
		return "no wall item with a snap label"
	}
	return fmt.Sprintf("%d wall items: clean %d, partial (0.6) %d, lattice (0.2) %d",
		f.snapNodes, f.snapFull, f.snapPartial, f.snapLattice)
}

// wallItem is the interval a wall-attached footprint occupies along its wall.
type wallItem struct {
	wall   int
	s0, s1 float64
}

// slivers: along every wall, the gaps between consecutive wall-attached
// footprints and between them and the ends of their free segment. A gap in the
// open interval (50, 300) mm is a sliver. value = 1 - slivers / gaps. Only gaps
// of positive length count, so items that touch each other or a corner make no
// gap; not applicable with no gaps.
func (s *Scorer) slivers(*call) (float64, bool) {
	s.items = s.items[:0]
	for _, ni := range s.nodes {
		if !s.onWall(ni.n) {
			continue
		}
		w := &s.walls[ni.n.Attach.Wall]
		s0, s1 := math.Inf(1), math.Inf(-1)
		for _, c := range [4][2]float64{{ni.b.x0, ni.b.z0}, {ni.b.x1, ni.b.z0}, {ni.b.x1, ni.b.z1}, {ni.b.x0, ni.b.z1}} {
			t := (c[0]-float64(w.Origin.X))*w.DirX + (c[1]-float64(w.Origin.Z))*w.DirZ
			s0, s1 = math.Min(s0, t), math.Max(s1, t)
		}
		s.items = append(s.items, wallItem{ni.n.Attach.Wall, s0, s1})
	}
	slices.SortFunc(s.items, func(a, b wallItem) int {
		switch {
		case a.wall != b.wall:
			return a.wall - b.wall
		case a.s0 != b.s0:
			return cmpFloat(a.s0, b.s0)
		}
		return cmpFloat(a.s1, b.s1)
	})
	for wi := range s.walls {
		for _, seg := range s.segments[wi] {
			s.segmentGaps(wi, seg)
		}
	}
	if s.f.gaps == 0 {
		return 0, false
	}
	return 1 - float64(s.f.slivers)/float64(s.f.gaps), true
}

// segmentGaps counts the gaps of the items of wall wi whose centre lies in seg.
func (s *Scorer) segmentGaps(wi int, seg segment) {
	cursor, any := seg.a, false
	for _, it := range s.items {
		if it.wall != wi {
			continue
		}
		if mid := (it.s0 + it.s1) / 2; mid < seg.a || mid > seg.b {
			continue
		}
		s.countGap(it.s0 - cursor)
		cursor, any = math.Max(cursor, it.s1), true
	}
	if any {
		s.countGap(seg.b - cursor)
	}
}

func (s *Scorer) countGap(g float64) {
	if g <= 0 {
		return
	}
	s.f.gaps++
	if g > 50 && g < 300 {
		s.f.slivers++
	}
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func noteSlivers(f *facts, ok bool) string {
	if !ok {
		return "no gaps along walls"
	}
	return fmt.Sprintf("%d of %d wall gaps are slivers (50-300 mm)", f.slivers, f.gaps)
}

// proportion: mean over the anchor-slot nodes attached to a wall of the value
// of width / wall length: 1 inside [0.35, 0.75], falling linearly to 0 at 0.15
// and at 1.0.
func (s *Scorer) proportion(*call) (float64, bool) {
	var sum float64
	s.f.propMin, s.f.propMax = math.Inf(1), math.Inf(-1)
	for _, ni := range s.nodes {
		if ni.slot < 0 || !s.slots[ni.slot].Anchor || !s.onWall(ni.n) {
			continue
		}
		l := s.walls[ni.n.Attach.Wall].LengthMM
		if l <= 0 {
			continue
		}
		x := float64(ni.n.DimsMM[0]) / l
		switch {
		case x < 0.35:
			sum += ramp(x, 0.15, 0.35)
		case x > 0.75:
			sum += ramp(x, 1.0, 0.75)
		default:
			sum++
		}
		s.f.anchors++
		s.f.propMin, s.f.propMax = math.Min(s.f.propMin, x), math.Max(s.f.propMax, x)
	}
	if s.f.anchors == 0 {
		return 0, false
	}
	return sum / float64(s.f.anchors), true
}

func noteProportion(f *facts, ok bool) string {
	if !ok {
		return "no anchor item on a wall"
	}
	return fmt.Sprintf("anchors: %d, width / wall length from %.2f to %.2f", f.anchors, f.propMin, f.propMax)
}

// Bits of a hint mask and the groups of attachment kinds that share options.
const (
	hintWallCenter = 1 << iota
	hintCorner
	hintNearWindow
	hintAwayFromDoor
)

const (
	groupWall = iota // wall and opposite
	groupBeside
	groupFrontOf
	nHintGroups
)

// kindGroup maps an attachment kind to its hint group; ok is false for free.
func kindGroup(kind string) (int, bool) {
	switch kind {
	case model.AttachWall, model.AttachOpposite:
		return groupWall, true
	case model.AttachBeside:
		return groupBeside, true
	case model.AttachFrontOf:
		return groupFrontOf, true
	}
	return 0, false
}

// slotHints finds, for every slot and attachment group, the prefer hints of
// the first place option of that group in slot order.
func slotHints(slots []model.Slot) [][nHintGroups]uint8 {
	out := make([][nHintGroups]uint8, len(slots))
	for i, sl := range slots {
		var seen [nHintGroups]bool
		for _, o := range sl.Place {
			g, ok := kindGroup(o.Kind)
			if !ok || seen[g] {
				continue
			}
			seen[g] = true
			for _, h := range o.Prefer {
				switch h {
				case "wall_center":
					out[i][g] |= hintWallCenter
				case "corner":
					out[i][g] |= hintCorner
				case "near_window":
					out[i][g] |= hintNearWindow
				case "away_from_door":
					out[i][g] |= hintAwayFromDoor
				}
			}
		}
	}
	return out
}

// prefer: mean over nodes of the best-satisfied hint among the prefer hints
// of the place option they use. Nodes without hints are not counted, and a
// near_window or away_from_door hint is dropped in a room without windows or
// doors, as it cannot be satisfied there.
func (s *Scorer) prefer(*call) (float64, bool) {
	var sum float64
	for _, ni := range s.nodes {
		g, ok := kindGroup(ni.n.Attach.Kind)
		if !ok || ni.slot < 0 {
			continue
		}
		v, ok := s.hintValue(&ni, s.hints[ni.slot][g])
		if !ok {
			continue
		}
		sum += v
		s.f.hinted++
		if v >= 1-1e-9 {
			s.f.hintFull++
		}
	}
	if s.f.hinted == 0 {
		return 0, false
	}
	s.f.hintMean = sum / float64(s.f.hinted)
	return s.f.hintMean, true
}

// hintValue is the best value of the hints in mask for one node.
func (s *Scorer) hintValue(ni *nodeInfo, mask uint8) (float64, bool) {
	best, found := 0.0, false
	take := func(v float64) {
		if !found || v > best {
			best, found = v, true
		}
	}
	snap := ni.n.Attach.Snap
	if mask&hintWallCenter != 0 {
		take(b2f(snap == "wall_center"))
	}
	if mask&hintCorner != 0 {
		take(b2f(snap == "corner_start" || snap == "corner_end"))
	}
	if mask&hintNearWindow != 0 {
		if v, ok := s.nearWindow(ni.b); ok {
			take(v)
		}
	}
	if mask&hintAwayFromDoor != 0 && len(s.doors) > 0 {
		d := math.Inf(1)
		for _, dr := range s.doors {
			d = math.Min(d, math.Hypot(float64(ni.n.Pose.XMM)-dr.x, float64(ni.n.Pose.ZMM)-dr.z))
		}
		take(ramp(d, 1000, 2500))
	}
	return best, found
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func notePrefer(f *facts, ok bool) string {
	if !ok {
		return "no placed item has a preference hint"
	}
	return fmt.Sprintf("items with hints: %d, fully satisfied: %d, mean %.2f", f.hinted, f.hintFull, f.hintMean)
}
