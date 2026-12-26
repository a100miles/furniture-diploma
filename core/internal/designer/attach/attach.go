package attach

import (
	"fmt"
	"math"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// PoseOf computes the pose of one node from its attachment.
// ref is the already-posed reference node for the kinds beside, front_of and
// opposite, and must be nil for wall and free.
//
// All arithmetic is done in float64, which is exact for the integer inputs of
// axis-aligned rooms and cardinal references; the result is rounded to the
// nearest millimetre, half away from zero.
func PoseOf(room model.Room, n model.Node, ref *model.Node) (model.Pose, error) {
	if err := checkRef(n, ref); err != nil {
		return model.Pose{}, err
	}
	a := n.Attach
	switch a.Kind {
	case model.AttachWall:
		return wallPose(room, n)
	case model.AttachBeside:
		return besidePose(n, *ref)
	case model.AttachFrontOf:
		return frontOfPose(n, *ref)
	case model.AttachOpposite:
		return oppositePose(room, n, *ref)
	case model.AttachFree:
		return model.Pose{XMM: a.XMM, ZMM: a.ZMM, RotDeg: model.NormRot(a.RotDeg)}, nil
	}
	return model.Pose{}, fmt.Errorf("node %q: unknown attachment kind %q", n.ID, a.Kind)
}

// hasRef reports whether the attachment kind depends on a reference node.
func hasRef(kind string) bool {
	return kind == model.AttachBeside || kind == model.AttachFrontOf || kind == model.AttachOpposite
}

// checkRef rejects a reference node that is missing for a relative kind or
// given for an absolute one, so a caller cannot silently pass the wrong node.
func checkRef(n model.Node, ref *model.Node) error {
	switch {
	case hasRef(n.Attach.Kind) && ref == nil:
		return fmt.Errorf("node %q: %s attachment needs a reference node", n.ID, n.Attach.Kind)
	case !hasRef(n.Attach.Kind) && ref != nil:
		return fmt.Errorf("node %q: %s attachment takes no reference node", n.ID, n.Attach.Kind)
	}
	return nil
}

// roundMM rounds to the nearest millimetre, half away from zero.
func roundMM(v float64) int { return int(math.Round(v)) }

// size returns the width (along the wall) and depth of the node as floats.
func size(n model.Node) (w, d float64) { return float64(n.DimsMM[0]), float64(n.DimsMM[1]) }

// wallFrame returns the frame of wall i or an error naming the node.
func wallFrame(room model.Room, n model.Node, i int) (model.WallFrame, error) {
	if i < 0 || i >= len(room.Polygon) {
		return model.WallFrame{}, fmt.Errorf("node %q: wall index %d out of range [0, %d)", n.ID, i, len(room.Polygon))
	}
	wf := room.Wall(i)
	if wf.LengthMM == 0 {
		return model.WallFrame{}, fmt.Errorf("node %q: wall %d has zero length", n.ID, i)
	}
	return wf, nil
}

// checkOnWall rejects an item whose back would reach past either end of the
// wall. The pose formulas work on the infinite line through the wall, so
// without this check an item could be "attached" to the extension of a wall
// and stand in the middle of an L-shaped room.
func checkOnWall(n model.Node, wf model.WallFrame, s float64) error {
	half := float64(n.DimsMM[0]) / 2
	if s-half < 0 || s+half > wf.LengthMM {
		return fmt.Errorf("node %q: spans %.0f..%.0f mm along wall %d, which is %.0f mm long",
			n.ID, s-half, s+half, wf.Index, wf.LengthMM)
	}
	return nil
}

// onWall returns the pose of an item whose centre is s along the wall from its
// first vertex and t in front of the wall, with its back to the wall.
func onWall(wf model.WallFrame, s, t float64) model.Pose {
	return model.Pose{
		XMM:    roundMM(float64(wf.Origin.X) + wf.DirX*s + wf.NormX*t),
		ZMM:    roundMM(float64(wf.Origin.Z) + wf.DirZ*s + wf.NormZ*t),
		RotDeg: wf.RotDeg,
	}
}

// wallPose puts the item's back on the wall. The anchor names a line across
// the wall and align says which part of the item sits on it, so the anchor
// does not depend on the item's width.
func wallPose(room model.Room, n model.Node) (model.Pose, error) {
	a := n.Attach
	w, d := size(n)
	var shift float64
	switch a.Align {
	case "", model.AlignStart:
		shift = w / 2
	case model.AlignCenter:
		shift = 0
	case model.AlignEnd:
		shift = -w / 2
	default:
		return model.Pose{}, fmt.Errorf("node %q: invalid wall align %q (want start, center or end)", n.ID, a.Align)
	}
	wf, err := wallFrame(room, n, a.Wall)
	if err != nil {
		return model.Pose{}, err
	}
	s := float64(a.AnchorMM) + shift
	if err := checkOnWall(n, wf, s); err != nil {
		return model.Pose{}, err
	}
	return onWall(wf, s, float64(a.GapMM)+d/2), nil
}

// inRefFrame places the node's centre at local point (lx, lz) of the reference
// and gives it the reference's rotation shifted by turn degrees.
func inRefFrame(ref model.Node, lx, lz float64, turn int) model.Pose {
	x, z := model.LocalToWorld(ref.Pose, lx, lz)
	return model.Pose{XMM: roundMM(x), ZMM: roundMM(z), RotDeg: model.NormRot(ref.Pose.RotDeg + turn)}
}

// besidePose puts the node next to the reference on its left or right.
// The align picks which edge of the two bounding boxes line up.
func besidePose(n, ref model.Node) (model.Pose, error) {
	a := n.Attach
	w, d := size(n)
	wR, dR := size(ref)
	gap := float64(a.GapMM)

	var lx float64
	switch a.Side {
	case model.SideRight:
		lx = wR/2 + gap + w/2
	case model.SideLeft:
		lx = -(wR/2 + gap + w/2)
	default:
		return model.Pose{}, fmt.Errorf("node %q: invalid beside side %q (want left or right)", n.ID, a.Side)
	}
	var lz float64
	switch a.Align {
	case "", model.AlignBack:
		lz = -dR/2 + d/2
	case model.AlignFront:
		lz = dR/2 - d/2
	case model.AlignCenter:
		lz = 0
	default:
		return model.Pose{}, fmt.Errorf("node %q: invalid beside align %q (want back, front or center)", n.ID, a.Align)
	}
	return inRefFrame(ref, lx, lz, 0), nil
}

// frontOfPose puts the node in front of the reference, shifted sideways by the
// offset. With facing "ref" the node turns to look back at the reference.
func frontOfPose(n, ref model.Node) (model.Pose, error) {
	a := n.Attach
	_, d := size(n)
	_, dR := size(ref)
	var turn int
	switch a.Facing {
	case "", model.FacingSame:
		turn = 0
	case model.FacingRef:
		turn = 180
	default:
		return model.Pose{}, fmt.Errorf("node %q: invalid front_of facing %q (want same or ref)", n.ID, a.Facing)
	}
	return inRefFrame(ref, float64(a.OffsetMM), dR/2+float64(a.GapMM)+d/2, turn), nil
}

// oppositePose puts the node against a wall that faces the reference, centred
// on the reference's axis (plus the offset) measured along that wall.
func oppositePose(room model.Room, n, ref model.Node) (model.Pose, error) {
	a := n.Attach
	_, d := size(n)
	wf, err := wallFrame(room, n, a.Wall)
	if err != nil {
		return model.Pose{}, err
	}
	fx, fz := model.FrontDir(ref.Pose.RotDeg)
	if fx*wf.NormX+fz*wf.NormZ >= 0 {
		return model.Pose{}, fmt.Errorf("node %q: wall %d does not face reference %q", n.ID, a.Wall, a.Ref)
	}
	s := float64(ref.Pose.XMM-wf.Origin.X)*wf.DirX + float64(ref.Pose.ZMM-wf.Origin.Z)*wf.DirZ + float64(a.OffsetMM)
	if err := checkOnWall(n, wf, s); err != nil {
		return model.Pose{}, err
	}
	return onWall(wf, s, float64(a.GapMM)+d/2), nil
}

// Order returns the indices of g.Nodes in a valid evaluation order
// (deterministic: among independent nodes keep the original order).
func Order(g *model.Graph) ([]int, error) {
	order, _, err := plan(g)
	return order, err
}

// plan returns the evaluation order and, per node, the index of its reference
// node (-1 when it has none). Each step takes the lowest-index node whose
// reference is already placed, which keeps independent nodes in slice order.
func plan(g *model.Graph) (order, refs []int, err error) {
	index := make(map[string]int, len(g.Nodes))
	for i, n := range g.Nodes {
		if _, dup := index[n.ID]; dup {
			return nil, nil, fmt.Errorf("node %q: duplicate node id", n.ID)
		}
		index[n.ID] = i
	}
	refs = make([]int, len(g.Nodes))
	for i, n := range g.Nodes {
		refs[i] = -1
		if !hasRef(n.Attach.Kind) {
			continue
		}
		j, ok := index[n.Attach.Ref]
		if !ok {
			return nil, nil, fmt.Errorf("node %q: reference %q does not exist", n.ID, n.Attach.Ref)
		}
		refs[i] = j
	}

	done := make([]bool, len(g.Nodes))
	for len(order) < len(g.Nodes) {
		next := -1
		for i := range g.Nodes {
			if !done[i] && (refs[i] < 0 || done[refs[i]]) {
				next = i
				break
			}
		}
		if next < 0 {
			return nil, nil, cycleError(g, refs, done)
		}
		done[next] = true
		order = append(order, next)
	}
	return order, refs, nil
}

// cycleError names a node that lies on a reference cycle. Every unplaced node
// has an unplaced reference, so following references from any of them must
// enter a cycle.
func cycleError(g *model.Graph, refs []int, done []bool) error {
	cur := 0
	for done[cur] {
		cur++
	}
	seen := make(map[int]bool)
	for !seen[cur] {
		seen[cur] = true
		cur = refs[cur]
	}
	return fmt.Errorf("node %q: reference cycle", g.Nodes[cur].ID)
}

// Derive computes the pose of every node of the graph in dependency order
// (references before dependents) and stores it in g.Nodes[i].Pose.
// It returns an error for an unknown kind, a missing reference, a reference
// cycle, a wall index out of range, or an invalid align/side/facing value.
// On error the graph is left unchanged.
func Derive(g *model.Graph) error {
	order, refs, err := plan(g)
	if err != nil {
		return err
	}
	// Work on a copy so a failure halfway leaves the graph untouched.
	posed := make([]model.Node, len(g.Nodes))
	copy(posed, g.Nodes)
	for _, i := range order {
		var ref *model.Node
		if refs[i] >= 0 {
			ref = &posed[refs[i]]
		}
		pose, err := PoseOf(g.Room, posed[i], ref)
		if err != nil {
			return err
		}
		posed[i].Pose = pose
	}
	for i := range g.Nodes {
		g.Nodes[i].Pose = posed[i].Pose
	}
	return nil
}
