package solve

import (
	"slices"
	"sort"

	"github.com/a100miles/furniture-diploma/core/internal/designer/attach"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// decision is one instance to decide: place it or skip it.
type decision struct{ slot, inst int }

// state is a partial structure: the decisions made so far, as a chain.
type state struct {
	parent *state
	placed *item // nil when the instance was skipped
	slot   int   // the decision that produced the state
	inst   int
	items  []*item // all items in program order; set when the state is selected
	score  float64
	cost   int    // sum of the minimum prices of the placed envelopes
	key    string // canonical text of the last decision
	rank   int    // position among the states of its level in canonical order
	sig    string // signature, see signaturePart
}

// decisions lists the instances to decide in decision order: the slots in
// the order of p.order, the instances of a slot in order. Instances below
// from[slot] are already placed.
func (p *problem) decisions(from func(slot int) int) []decision {
	var out []decision
	for _, si := range p.order {
		for inst := from(si); inst < p.slots[si].slot.CountMax; inst++ {
			out = append(out, decision{si, inst})
		}
	}
	return out
}

// bounds returns, for every position i of the decision list, the lowest total
// price of the required instances from i on, each at the cheapest envelope of
// its slot: the admissible budget bound of spec/solver.md, section 5, step 2.
func (p *problem) bounds(decs []decision) []int {
	b := make([]int, len(decs)+1)
	for i := len(decs) - 1; i >= 0; i-- {
		b[i] = b[i+1]
		if d := decs[i]; d.inst < p.slots[d.slot].minCount {
			b[i] += p.slots[d.slot].cheapest
		}
	}
	return b
}

// beam runs the niched beam search over the decisions, starting from the
// given items, and returns the states left after the last decision in
// canonical order. It returns nothing when the budget bound rules out every
// state or when a required instance has no valid placement.
func (p *problem) beam(start []*item, decs []decision, width int) []*state {
	root := &state{items: start, sig: p.partialSignature(start), score: p.scoreItems(start)}
	for _, it := range start {
		root.cost += it.cost
	}
	bound := p.bounds(decs)
	if budget := p.in.Brief.BudgetKZT; budget > 0 && root.cost+bound[0] > budget {
		return nil
	}
	frontier := []*state{root}
	for i, d := range decs {
		var children []*state
		for _, st := range frontier {
			children = p.expand(children, st, d, bound[i+1])
		}
		if frontier = p.selectBeam(children, width); len(frontier) == 0 {
			return nil
		}
	}
	return frontier
}

// expand appends the children of a state for one decision: every locally
// valid placement, and the skip when the instance may be skipped.
func (p *problem) expand(children []*state, st *state, d decision, nextBound int) []*state {
	p.stats.Expanded++
	slot := p.slots[d.slot].slot
	if d.inst > 0 && findInstance(st.items, d.slot, d.inst-1) == nil {
		return append(children, skipChild(st, slot, d)) // an earlier instance was skipped
	}
	nodes := make([]model.Node, len(st.items))
	for i, it := range st.items {
		nodes[i] = it.node
	}
	for _, ei := range p.envelopesFor(st.items, d) {
		children = p.placements(children, st, d, ei, nodes, nextBound)
	}
	if d.inst >= p.slots[d.slot].minCount {
		children = append(children, skipChild(st, slot, d))
	}
	return children
}

// envelopesFor returns the envelopes an instance may use: all of them for the
// first instance of a slot, the envelope of the first instance otherwise.
func (p *problem) envelopesFor(items []*item, d decision) []int {
	if d.inst == 0 {
		all := make([]int, len(p.slots[d.slot].envs))
		for i := range all {
			all[i] = i
		}
		return all
	}
	return []int{findInstance(items, d.slot, 0).envIdx}
}

func skipChild(st *state, slot model.Slot, d decision) *state {
	return &state{parent: st, slot: d.slot, inst: d.inst, items: st.items, score: st.score, cost: st.cost,
		key: skipKey(slot.ID, d.inst)}
}

// placements appends a child for every locally valid candidate of one
// envelope. Candidates that give the same pose are tried once, the first in
// option order, because validity depends on the pose alone.
func (p *problem) placements(children []*state, st *state, d decision, ei int, nodes []model.Node, nextBound int) []*state {
	info := &p.slots[d.slot]
	e := &info.envs[ei]
	cost := st.cost + e.env.MinPriceKZT
	if budget := p.in.Brief.BudgetKZT; budget > 0 && cost+nextBound > budget {
		return children
	}
	proto := model.Node{ID: nodeID(info.slot.ID, d.inst), Slot: info.slot.ID, Role: info.slot.Role,
		Envelope: e.env.ID, Types: e.env.Types, DimsMM: e.env.DimsMM}
	at := insertPosition(st.items, d)
	clear(p.seen)
	for _, pr := range p.proposals(st.items, info.slot, e) {
		n := proto
		n.Attach = pr.att
		var ref *model.Node
		if pr.ref != nil {
			ref = &pr.ref.node
		}
		pose, err := attach.PoseOf(p.in.Room, n, ref)
		if err != nil {
			continue
		}
		poseKey := [3]int{pose.XMM, pose.ZMM, pose.RotDeg}
		if _, dup := p.seen[poseKey]; dup {
			continue
		}
		p.seen[poseKey] = struct{}{}
		n.Pose = pose
		b, ok := p.locallyValid(st.items, &n, &e.profile)
		if !ok {
			continue
		}
		p.stats.LocallyValid++
		it := &item{node: n, slot: d.slot, inst: d.inst, envIdx: ei, cost: e.env.MinPriceKZT, body: b}
		p.scoreBuf = append(append(append(p.scoreBuf[:0], nodes[:at]...), n), nodes[at:]...)
		children = append(children, &state{parent: st, placed: it, slot: d.slot, inst: d.inst, cost: cost,
			score: p.scoreNodes(p.scoreBuf), key: encodeNode(&n)})
	}
	return children
}

// insertPosition is the index at which an item of the decision belongs in a
// list in program order.
func insertPosition(items []*item, d decision) int {
	probe := item{slot: d.slot, inst: d.inst}
	i, _ := slices.BinarySearchFunc(items, &probe, compareItems)
	return i
}

// insertItem returns a copy of items with it inserted at position at.
func insertItem(items []*item, at int, it *item) []*item {
	out := make([]*item, 0, len(items)+1)
	out = append(append(append(out, items[:at]...), it), items[at:]...)
	return out
}

// selectBeam keeps the best states: at most width, at most NicheCap per
// signature while other signatures still compete for the width. States are
// ranked by score, then in canonical order (spec/solver.md, section 5, step 3).
// The cap protects variety; it must not waste width, so when the capped pass
// leaves room the best of the states it passed over fill the rest. The
// survivors are returned in canonical order with their items set and their
// ranks assigned.
func (p *problem) selectBeam(children []*state, width int) []*state {
	sort.Slice(children, func(i, j int) bool {
		a, b := children[i], children[j]
		if a.score != b.score {
			return a.score > b.score
		}
		return canonicalLess(a, b)
	})
	perSignature := map[string]int{}
	var kept, passed []*state
	for _, c := range children {
		c.sig = p.signatureOfChild(c)
		if perSignature[c.sig] >= p.opt.NicheCap {
			passed = append(passed, c)
			continue
		}
		perSignature[c.sig]++
		kept = append(kept, c)
		if len(kept) == width {
			break
		}
	}
	for _, c := range passed {
		if len(kept) == width {
			break
		}
		kept = append(kept, c)
	}
	sort.Slice(kept, func(i, j int) bool { return canonicalLess(kept[i], kept[j]) })
	for i, c := range kept {
		c.rank = i
		if c.placed != nil {
			c.items = insertItem(c.parent.items, insertPosition(c.parent.items, decision{c.slot, c.inst}), c.placed)
		}
	}
	return kept
}

// canonicalLess is the lexicographic order of the decision lists of two
// states of one level: their parents' order first, then the last decision.
func canonicalLess(a, b *state) bool {
	if a.parent.rank != b.parent.rank {
		return a.parent.rank < b.parent.rank
	}
	return a.key < b.key
}

// signatureOfChild extends the parent's signature with the child's decision
// when it concerns an anchor slot.
func (p *problem) signatureOfChild(c *state) string {
	s := p.slots[c.slot].slot
	if !s.Anchor {
		return c.parent.sig
	}
	return c.parent.sig + signaturePart(s.ID, c.inst, c.placed)
}
