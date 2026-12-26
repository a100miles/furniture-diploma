package solve

import (
	"math"

	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/roomx"
)

// oppositeOffsetsMM are the lateral offsets tried for an item placed on the
// wall opposite a reference (spec/solver.md, section 4).
var oppositeOffsetsMM = [...]int{0, 200, -200, 400, -400}

// proposal is an attachment to try, with the placed node it refers to (nil
// for a wall attachment).
type proposal struct {
	att model.Attachment
	ref *item
}

// proposals lists the attachments of an envelope for every place option of
// its slot, in the order of the options (spec/solver.md, section 4). The
// returned slice is the problem's scratch space.
func (p *problem) proposals(items []*item, slot model.Slot, e *envInfo) []proposal {
	buf := p.props[:0]
	for _, opt := range slot.Place {
		switch opt.Kind {
		case model.AttachWall:
			buf = p.wallProposals(buf, items, e)
		case model.AttachBeside:
			buf = besideProposals(buf, items, e, opt)
		case model.AttachFrontOf:
			buf = frontOfProposals(buf, items, e, opt)
		case model.AttachOpposite:
			buf = p.oppositeProposals(buf, items, e, opt)
		}
	}
	p.props = buf
	return buf
}

func requiresWall(e *envInfo) bool { return e.profile.Wall == kb.WallRequired }

// wallAnchors returns the anchors of an item width on a wall, computed once
// per width.
func (p *problem) wallAnchors(wall, width int) []roomx.Anchor {
	key := [2]int{wall, width}
	a, ok := p.anchors[key]
	if !ok {
		a = p.room.WallAnchors(wall, width)
		p.anchors[key] = a
	}
	return a
}

func wallAttachment(wall int, a roomx.Anchor, gap int) model.Attachment {
	return model.Attachment{Kind: model.AttachWall, Wall: wall, AnchorMM: a.AnchorMM, Align: a.Align, GapMM: gap, Snap: a.Snap}
}

// wallProposals: every wall, every wall anchor, then flush against both edges
// of each item already on that wall (the neighbour anchors).
func (p *problem) wallProposals(buf []proposal, items []*item, e *envInfo) []proposal {
	gap := e.profile.BackGapMM
	for wi := range p.room.Walls {
		for _, a := range p.wallAnchors(wi, e.env.DimsMM[0]) {
			buf = append(buf, proposal{att: wallAttachment(wi, a, gap)})
		}
		for _, it := range items {
			if !it.attachedToWall() || it.node.Attach.Wall != wi {
				continue
			}
			from, to := p.alongWall(wi, it)
			buf = append(buf,
				proposal{att: wallAttachment(wi, roomx.Anchor{AnchorMM: from, Align: model.AlignEnd, Snap: roomx.SnapBesideNode}, gap)},
				proposal{att: wallAttachment(wi, roomx.Anchor{AnchorMM: to, Align: model.AlignStart, Snap: roomx.SnapBesideNode}, gap)})
		}
	}
	return buf
}

// alongWall returns the interval an item covers along a wall it stands on,
// measured from the wall's first vertex.
func (p *problem) alongWall(wall int, it *item) (from, to int) {
	w := p.room.Walls[wall]
	centre := float64(it.node.Pose.XMM-w.Origin.X)*w.DirX + float64(it.node.Pose.ZMM-w.Origin.Z)*w.DirZ
	half := float64(it.node.DimsMM[0]) / 2
	return int(math.Round(centre - half)), int(math.Round(centre + half))
}

// besideProposals: next to every placed node of the reference role, on every
// allowed side, at the lower bound of the gap range. An item that needs a wall
// may only stand beside a wall-attached reference with its back in line.
func besideProposals(buf []proposal, items []*item, e *envInfo, opt model.PlaceOption) []proposal {
	backAligned := opt.Align == "" || opt.Align == model.AlignBack
	for _, ref := range items {
		if ref.node.Role != opt.RefRole || (requiresWall(e) && !(backAligned && ref.attachedToWall())) {
			continue
		}
		for _, side := range opt.Sides {
			buf = append(buf, proposal{ref: ref, att: model.Attachment{
				Kind: model.AttachBeside, Ref: ref.node.ID, Side: side, Align: opt.Align, GapMM: opt.GapMM[0]}})
		}
	}
	return buf
}

// frontOfProposals: in front of every placed node of the reference role with
// no lateral offset, at both ends of the gap range. An item that needs a wall
// cannot be placed this way.
func frontOfProposals(buf []proposal, items []*item, e *envInfo, opt model.PlaceOption) []proposal {
	if requiresWall(e) {
		return buf
	}
	gaps := []int{opt.GapMM[0]}
	if opt.GapMM[1] != opt.GapMM[0] {
		gaps = append(gaps, opt.GapMM[1])
	}
	for _, ref := range items {
		if ref.node.Role != opt.RefRole {
			continue
		}
		for _, gap := range gaps {
			buf = append(buf, proposal{ref: ref, att: model.Attachment{
				Kind: model.AttachFrontOf, Ref: ref.node.ID, Facing: opt.Facing, GapMM: gap}})
		}
	}
	return buf
}

// oppositeProposals: on every wall that faces a placed node of the reference
// role, at each lateral offset, with the profile's back gap.
func (p *problem) oppositeProposals(buf []proposal, items []*item, e *envInfo, opt model.PlaceOption) []proposal {
	for _, ref := range items {
		if ref.node.Role != opt.RefRole {
			continue
		}
		fx, fz := model.FrontDir(ref.node.Pose.RotDeg)
		for wi, w := range p.room.Walls {
			if fx*w.NormX+fz*w.NormZ >= 0 {
				continue
			}
			for _, off := range oppositeOffsetsMM {
				buf = append(buf, proposal{ref: ref, att: model.Attachment{
					Kind: model.AttachOpposite, Wall: wi, Ref: ref.node.ID, OffsetMM: off, GapMM: e.profile.BackGapMM}})
			}
		}
	}
	return buf
}
