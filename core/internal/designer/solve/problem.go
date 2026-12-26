package solve

import (
	"errors"
	"fmt"
	"slices"

	"github.com/a100miles/furniture-diploma/core/internal/designer/attach"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/roomx"
	"github.com/a100miles/furniture-diploma/core/internal/designer/scene"
)

// problem is one search: the validated input plus everything derived from it
// once. It also owns the scratch buffers of the hot path, so it is not safe
// for concurrent use.
type problem struct {
	in    Input
	opt   Options
	room  roomx.Analysis
	geo   roomGeometry
	slots []slotInfo
	// slotIndex maps a slot id to its index in program order. It is only
	// used for lookups, never iterated.
	slotIndex  map[string]int
	order      []int   // slot indices in decision order: anchor slots first
	fixed      []*item // locked items in program order
	fixedCount []int   // number of locked items per slot
	stats      Stats

	anchors map[[2]int][]roomx.Anchor // wall anchors by (wall, width), a cache

	// Scratch space of the hot path.
	graph     model.Graph // handed to Score, with Nodes pointing into scoreBuf
	scoreBuf  []model.Node
	zoneBuf   []zoneShape
	failedBuf []bool
	props     []proposal
	seen      map[[3]int]struct{}
}

// slotInfo is a slot with its envelopes and their merged profiles.
type slotInfo struct {
	slot model.Slot
	// minCount is the number of instances that must be placed: count_min for
	// a required slot. An optional slot may be skipped as a whole even when
	// its count_min is 1 (a bedroom's desk), which is what makes it optional.
	minCount int
	envs     []envInfo
	cheapest int // lowest minimum price over the envelopes, 0 without any
}

type envInfo struct {
	env     model.Envelope
	profile kb.TypeProfile
}

// newProblem validates the input and precomputes everything the search shares:
// the room analysis and geometry, the slots with their envelopes' profiles and
// the locked items.
func newProblem(in Input, opt Options) (*problem, error) {
	if in.KB == nil {
		return nil, errors.New("solve: Input.KB is nil")
	}
	if in.Score == nil {
		return nil, errors.New("solve: Input.Score is nil")
	}
	opt = opt.withDefaults()
	analysis, err := roomx.Analyze(in.Room)
	if err != nil {
		return nil, fmt.Errorf("solve: %w", err)
	}
	p := &problem{
		in:      in,
		opt:     opt,
		room:    analysis,
		geo:     newRoomGeometry(in.Room, opt.Validator),
		anchors: map[[2]int][]roomx.Anchor{},
		seen:    map[[3]int]struct{}{},
	}
	p.graph = model.Graph{Room: in.Room, Brief: in.Brief, Slots: in.Slots}
	if err := p.buildSlots(); err != nil {
		return nil, err
	}
	if err := p.buildFixed(); err != nil {
		return nil, err
	}
	return p, nil
}

// buildSlots checks the slots, resolves the profile of every envelope and
// fixes the decision order: anchor slots first, then the others, each group in
// program order (section 5, step 1).
func (p *problem) buildSlots() error {
	p.slotIndex = make(map[string]int, len(p.in.Slots))
	p.fixedCount = make([]int, len(p.in.Slots))
	for i, s := range p.in.Slots {
		if _, dup := p.slotIndex[s.ID]; dup {
			return fmt.Errorf("solve: duplicate slot id %q", s.ID)
		}
		if s.CountMin < 0 || s.CountMax < s.CountMin {
			return fmt.Errorf("solve: slot %q has count [%d, %d]", s.ID, s.CountMin, s.CountMax)
		}
		p.slotIndex[s.ID] = i
		info := slotInfo{slot: s}
		if s.Required {
			info.minCount = s.CountMin
		}
		for _, e := range p.in.Envelopes[s.ID] {
			prof, err := scene.Profile(p.in.KB, e.Types)
			if err != nil {
				return fmt.Errorf("solve: envelope %q of slot %q: %w", e.ID, s.ID, err)
			}
			info.envs = append(info.envs, envInfo{env: e, profile: prof})
			if len(info.envs) == 1 || e.MinPriceKZT < info.cheapest {
				info.cheapest = e.MinPriceKZT
			}
		}
		p.slots = append(p.slots, info)
	}
	for _, anchor := range []bool{true, false} {
		for i, s := range p.in.Slots {
			if s.Anchor == anchor {
				p.order = append(p.order, i)
			}
		}
	}
	return nil
}

// buildFixed turns the locked nodes into items. They occupy the first
// instances of their slot, must be consistent with their attachments, and
// must not violate any rule on their own: adding furniture can only make that
// worse, so such an input has no solution.
func (p *problem) buildFixed() error {
	if len(p.in.Fixed) == 0 {
		return nil
	}
	ids := map[string]bool{}
	for _, n := range p.in.Fixed {
		si, ok := p.slotIndex[n.Slot]
		if !ok {
			return fmt.Errorf("solve: fixed node %q is in unknown slot %q", n.ID, n.Slot)
		}
		if n.ID == "" || ids[n.ID] {
			return fmt.Errorf("solve: fixed node id %q is empty or repeated", n.ID)
		}
		ids[n.ID] = true
		it, err := p.fixedItem(n, si, p.fixedCount[si])
		if err != nil {
			return err
		}
		p.fixedCount[si]++
		if p.fixedCount[si] > p.slots[si].slot.CountMax {
			return fmt.Errorf("solve: slot %q has %d fixed nodes, count_max is %d", n.Slot, p.fixedCount[si], p.slots[si].slot.CountMax)
		}
		p.fixed = append(p.fixed, it)
	}
	slices.SortFunc(p.fixed, compareItems)
	for si, c := range p.fixedCount {
		for inst := c; inst < p.slots[si].slot.CountMax; inst++ {
			if id := nodeID(p.slots[si].slot.ID, inst); ids[id] {
				return fmt.Errorf("solve: fixed node id %q clashes with the id of a node the search creates", id)
			}
		}
	}
	return p.checkFixed()
}

// fixedItem builds the item of a locked node. Its envelope is the one it
// names; when the shortlist does not contain it, the node's own size and types
// stand in as an envelope, so that later instances of the slot match it.
func (p *problem) fixedItem(n model.Node, si, inst int) (*item, error) {
	info := &p.slots[si]
	if len(n.Types) == 0 {
		return nil, fmt.Errorf("solve: fixed node %q has no types", n.ID)
	}
	if n.Role == "" {
		n.Role = info.slot.Role
	}
	ei := slices.IndexFunc(info.envs, func(e envInfo) bool { return n.Envelope != "" && e.env.ID == n.Envelope })
	if ei < 0 {
		prof, err := scene.Profile(p.in.KB, n.Types)
		if err != nil {
			return nil, fmt.Errorf("solve: fixed node %q: %w", n.ID, err)
		}
		id := n.Envelope
		if id == "" {
			id = info.slot.ID + "#fixed"
		}
		env := model.Envelope{ID: id, SlotID: info.slot.ID, DimsMM: n.DimsMM, ShapeKind: model.ShapeRect, Types: n.Types}
		info.envs = append(info.envs, envInfo{env: env, profile: prof})
		ei = len(info.envs) - 1
	}
	n.Envelope = info.envs[ei].env.ID
	it := &item{node: n, slot: si, inst: inst, envIdx: ei, fixed: true}
	it.body = newBody(&it.node, &info.envs[ei].profile, nil)
	return it, nil
}

// checkFixed verifies that the locked nodes agree with their attachments and
// pass the validator together.
func (p *problem) checkFixed() error {
	g := p.graphOf(p.fixed)
	if err := attach.Derive(g); err != nil {
		return fmt.Errorf("solve: fixed nodes: %w", err)
	}
	for i, it := range p.fixed {
		if g.Nodes[i].Pose != it.node.Pose {
			return fmt.Errorf("solve: fixed node %q: pose %+v does not match its attachment (%+v)", it.node.ID, it.node.Pose, g.Nodes[i].Pose)
		}
	}
	vs, err := p.validate(g)
	if err != nil {
		return err
	}
	if len(vs) > 0 {
		return fmt.Errorf("solve: the fixed nodes already break rule %s on %v", vs[0].Rule, vs[0].Nodes)
	}
	return nil
}

// nodeID is the id of an instance: "<slot id>/<instance index>".
func nodeID(slotID string, inst int) string { return fmt.Sprintf("%s/%d", slotID, inst) }
