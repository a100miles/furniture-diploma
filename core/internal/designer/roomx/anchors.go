package roomx

import "github.com/a100miles/furniture-diploma/core/internal/designer/model"

// Snap labels record why an anchor was chosen (spec/conventions.md, section
// 3). They do not affect the pose.
const (
	SnapCornerStart   = "corner_start"
	SnapCornerEnd     = "corner_end"
	SnapWallCenter    = "wall_center"
	SnapSegmentCenter = "segment_center"
	SnapWindowCenter  = "window_center"
	SnapOpeningEdge   = "opening_edge"
	SnapBesideNode    = "beside_node"
	SnapLattice       = "lattice"
)

// LatticeStepMM is the spacing of the fallback lattice (section 3).
const LatticeStepMM = 100

// Anchor is one position of an item along a wall: the coordinate AnchorMM,
// which part of the item sits on it (Align) and why it was chosen (Snap).
type Anchor struct {
	AnchorMM int
	Align    string
	Snap     string
}

// leftEdge is the coordinate of the item's left edge for an anchor, which is
// what makes two anchors the same pose.
func (a Anchor) leftEdge(widthMM int) int {
	switch a.Align {
	case model.AlignCenter:
		return a.AnchorMM - widthMM/2
	case model.AlignEnd:
		return a.AnchorMM - widthMM
	}
	return a.AnchorMM
}

// WallAnchors returns the anchors for an item of the given width on a wall,
// in the order of the table in spec/solver.md, section 3: for every free
// segment that is wide enough, flush to its start, flush to its end, centred
// on it, centred on each window inside it, and the 100 mm lattice. Anchors
// that give the same pose are merged, keeping the first. An unknown wall or a
// width that is not positive gives no anchors.
func (a Analysis) WallAnchors(wall, widthMM int) []Anchor {
	if wall < 0 || wall >= len(a.Walls) || widthMM <= 0 {
		return nil
	}
	var out []Anchor
	seen := map[int]bool{}
	add := func(an Anchor) {
		if edge := an.leftEdge(widthMM); !seen[edge] {
			seen[edge] = true
			out = append(out, an)
		}
	}
	length := a.WallLengthMM(wall)
	for _, s := range a.Segments {
		if s.Wall != wall || s.ToMM-s.FromMM < widthMM {
			continue
		}
		a.segmentAnchors(s, length, widthMM, add)
	}
	return out
}

// segmentAnchors emits the anchors of one segment in table order.
func (a Analysis) segmentAnchors(s Segment, wallLength, w int, add func(Anchor)) {
	start, end := SnapOpeningEdge, SnapOpeningEdge
	if s.FromMM == 0 {
		start = SnapCornerStart
	}
	if s.ToMM == wallLength {
		end = SnapCornerEnd
	}
	middle := SnapSegmentCenter
	if s.FromMM == 0 && s.ToMM == wallLength {
		middle = SnapWallCenter
	}
	add(Anchor{s.FromMM, model.AlignStart, start})
	add(Anchor{s.ToMM, model.AlignEnd, end})
	add(Anchor{(s.FromMM + s.ToMM) / 2, model.AlignCenter, middle})
	for _, win := range a.Windows {
		if win.Wall == s.Wall && win.CenterMM-w/2 >= s.FromMM && win.CenterMM+w/2 <= s.ToMM {
			add(Anchor{win.CenterMM, model.AlignCenter, SnapWindowCenter})
		}
	}
	for at := s.FromMM + LatticeStepMM; at+w <= s.ToMM; at += LatticeStepMM {
		add(Anchor{at, model.AlignStart, SnapLattice})
	}
}
