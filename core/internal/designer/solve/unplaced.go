package solve

import (
	"github.com/a100miles/furniture-diploma/core/internal/designer/attach"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// diagnose explains, for every required slot that the locked nodes do not
// fill, why no structure places it (spec/solver.md, section 5, step 7). It is
// only called when the search found no structure, so every such slot is
// missing from the result.
func (p *problem) diagnose() []Unplaced {
	var out []Unplaced
	overBudget := p.overBudget()
	for si, info := range p.slots {
		if info.slot.Required && p.fixedCount[si] < info.minCount {
			out = append(out, Unplaced{SlotID: info.slot.ID, Reason: p.reasonFor(si, overBudget)})
		}
	}
	return out
}

// overBudget reports whether the cheapest envelopes of all required instances
// together cost more than the budget.
func (p *problem) overBudget() bool {
	budget := p.in.Brief.BudgetKZT
	if budget <= 0 {
		return false
	}
	return p.bounds(p.mainDecisions())[0] > budget
}

// reasonFor picks the first reason that applies: the slot has no envelope,
// the budget cannot pay for the required slots, nothing of the slot is valid
// even in a room with only the locked nodes (or the slot has no place option
// at all), or it fits there but is part of no complete structure.
func (p *problem) reasonFor(si int, overBudget bool) string {
	switch {
	case len(p.in.Envelopes[p.slots[si].slot.ID]) == 0:
		return ReasonNoEnvelope
	case overBudget:
		return ReasonBudget
	case len(p.slots[si].slot.Place) == 0 || !p.fitsAlone(si):
		return ReasonNoLocalCandidate
	}
	return ReasonCrowded
}

// fitsAlone reports whether some envelope of the slot has a locally valid
// position on a wall with nothing but the locked nodes in the room. The
// positions are the wall candidates of section 4, so a slot that only has
// relative place options is probed the same way: the question is whether the
// envelope fits the room at all.
func (p *problem) fitsAlone(si int) bool {
	info := &p.slots[si]
	for ei := range info.envs {
		e := &info.envs[ei]
		n := model.Node{Role: info.slot.Role, DimsMM: e.env.DimsMM}
		for _, pr := range p.wallProposals(nil, p.fixed, e) {
			n.Attach = pr.att
			pose, err := attach.PoseOf(p.in.Room, n, nil)
			if err != nil {
				continue
			}
			n.Pose = pose
			if _, ok := p.locallyValid(p.fixed, &n, &e.profile); ok {
				return true
			}
		}
	}
	return false
}
