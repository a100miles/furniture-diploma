package solve

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// encodeNode is the canonical encoding of a node: its id, envelope and every
// field of its attachment. Two nodes with the same encoding are the same
// decision. It is also the text ties between states are broken by.
func encodeNode(n *model.Node) string {
	a := &n.Attach
	return fmt.Sprintf("%s=%s|%s|%d|%d|%s|%d|%s|%s|%s|%d|%s|%d|%d|%d",
		n.ID, n.Envelope, a.Kind, a.Wall, a.AnchorMM, a.Align, a.GapMM, a.Snap,
		a.Ref, a.Side, a.OffsetMM, a.Facing, a.XMM, a.ZMM, a.RotDeg)
}

// skipKey is the canonical text of a skipped instance.
func skipKey(slotID string, inst int) string { return nodeID(slotID, inst) + "=skip" }

// encodeItems is the canonical encoding of a structure: the encodings of its
// nodes in id order. Skipped instances are the ones that are missing.
func encodeItems(items []*item) string {
	parts := make([]string, len(items))
	for i, it := range items {
		parts[i] = encodeNode(&it.node)
	}
	slices.Sort(parts)
	return strings.Join(parts, ";")
}

// signaturePart is one entry of a signature (spec/solver.md, section 5, step
// 3): the slot instance and the wall it is attached to, or "-" when it is
// skipped. A placed instance that is not attached to a wall has no entry.
func signaturePart(slotID string, inst int, it *item) string {
	switch {
	case it == nil:
		return slotID + "/" + strconv.Itoa(inst) + "@-;"
	case it.attachedToWall():
		return slotID + "/" + strconv.Itoa(inst) + "@" + strconv.Itoa(it.node.Attach.Wall) + ";"
	}
	return ""
}

// signatureOf is the signature of a complete set of items: the entries of
// every instance of every anchor slot, in decision order.
func (p *problem) signatureOf(items []*item) string {
	var sb strings.Builder
	for _, si := range p.order {
		s := p.slots[si].slot
		if !s.Anchor {
			continue
		}
		for inst := 0; inst < s.CountMax; inst++ {
			sb.WriteString(signaturePart(s.ID, inst, findInstance(items, si, inst)))
		}
	}
	return sb.String()
}

// partialSignature is the signature of the items that are placed, used as
// the start of the signature of a state.
func (p *problem) partialSignature(items []*item) string {
	var sb strings.Builder
	for _, it := range items {
		if s := p.slots[it.slot].slot; s.Anchor {
			sb.WriteString(signaturePart(s.ID, it.inst, it))
		}
	}
	return sb.String()
}

// findInstance returns the item of an instance, or nil. Items are in program
// order, but a linear scan is as fast as a search for the sizes in play.
func findInstance(items []*item, slot, inst int) *item {
	for _, it := range items {
		if it.slot == slot && it.inst == inst {
			return it
		}
	}
	return nil
}
