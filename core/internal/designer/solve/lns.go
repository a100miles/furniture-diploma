package solve

import (
	"fmt"
	"math/rand"
	"slices"
	"sort"
)

// removal is one move of the large neighbourhood search: the items to take
// out and the instances to decide again.
type removal struct {
	gone []bool
	redo []decision
	key  string // identifies the move, so a leaf does not repeat it
}

// improve is the large neighbourhood search (spec/solver.md, section 5, step
// 6). For each of the best leaves it repeatedly removes a group or two nodes,
// decides the freed instances again with the rest locked, and keeps the result
// when it is valid and scores higher.
func (p *problem) improve(pl *pool) error {
	rng := rand.New(rand.NewSource(p.opt.Seed))
	top := pl.ranked()
	top = top[:min(len(top), p.opt.LNSTop)]
	for _, cur := range top {
		tried := map[string]bool{}
		for range p.opt.LNSIters {
			rm, ok := p.chooseRemoval(cur.items, rng)
			if !ok || tried[rm.key] {
				continue
			}
			tried[rm.key] = true
			next, ok, err := p.reinsert(cur, rm)
			if err != nil {
				return err
			}
			if ok {
				pl.add(next)
				cur = next
				p.stats.LNSAccepted++
				clear(tried)
			}
		}
	}
	return nil
}

// none marks a slot that a removal leaves alone.
const none = -1

// chooseRemoval draws a move: all slots of a group that has no locked node,
// or two unlocked nodes, plus everything that depends on them. It reports false
// when the draw is unusable, either because there is nothing to remove or
// because a locked node depends on a removed one. The generator is consumed
// in the same way whatever the outcome of the draw.
func (p *problem) chooseRemoval(items []*item, rng *rand.Rand) (removal, bool) {
	byGroup := rng.Intn(2) == 0
	redoFrom := make([]int, len(p.slots)) // first instance to decide again, per slot
	for i := range redoFrom {
		redoFrom[i] = none
	}
	var seeds []int
	if groups := p.freeGroups(items); byGroup && len(groups) > 0 {
		group := groups[rng.Intn(len(groups))]
		for si, s := range p.slots {
			if s.slot.Group == group {
				redoFrom[si] = 0
			}
		}
		for i, it := range items {
			if redoFrom[it.slot] == 0 {
				seeds = append(seeds, i)
			}
		}
	} else {
		seeds = twoOf(p.unlocked(items), rng)
	}
	if len(seeds) == 0 {
		return removal{}, false
	}
	gone := closure(items, seeds)
	if touchesLocked(items, gone) {
		return removal{}, false
	}
	return p.newRemoval(items, gone, redoFrom), true
}

// twoOf picks two distinct elements at random, or the only one there is.
func twoOf(idx []int, rng *rand.Rand) []int {
	if len(idx) == 0 {
		return nil
	}
	a := rng.Intn(len(idx))
	if len(idx) == 1 {
		return []int{idx[a]}
	}
	b := rng.Intn(len(idx) - 1)
	if b >= a {
		b++
	}
	return []int{idx[a], idx[b]}
}

// freeGroups lists, in program order, the groups that have at least one node
// and no locked node.
func (p *problem) freeGroups(items []*item) []string {
	var out []string
	for _, s := range p.slots {
		g := s.slot.Group
		if g == "" || slices.Contains(out, g) {
			continue
		}
		used, locked := false, false
		for _, it := range items {
			if p.slots[it.slot].slot.Group == g {
				used = true
				locked = locked || it.fixed
			}
		}
		if used && !locked {
			out = append(out, g)
		}
	}
	return out
}

// unlocked returns the indices of the items that are not locked.
func (p *problem) unlocked(items []*item) []int {
	var out []int
	for i, it := range items {
		if !it.fixed {
			out = append(out, i)
		}
	}
	return out
}

// touchesLocked reports whether a locked item is marked.
func touchesLocked(items []*item, gone []bool) bool {
	for i, it := range items {
		if gone[i] && it.fixed {
			return true
		}
	}
	return false
}

// newRemoval completes a removal: every slot that lost an instance is decided
// again from its first lost instance on.
func (p *problem) newRemoval(items []*item, gone []bool, redoFrom []int) removal {
	for i, it := range items {
		if gone[i] && (redoFrom[it.slot] == none || it.inst < redoFrom[it.slot]) {
			redoFrom[it.slot] = it.inst
		}
	}
	redo := p.decisions(func(slot int) int {
		if redoFrom[slot] == none {
			return p.slots[slot].slot.CountMax
		}
		return redoFrom[slot]
	})
	return removal{gone: gone, redo: redo, key: fmt.Sprint(redo)}
}

// reinsert decides the freed instances again with a beam of lnsBeam states
// and returns the best result that is valid and scores higher than the
// current structure. Results are tried best first, so the validator runs about
// once per move.
func (p *problem) reinsert(cur found, rm removal) (found, bool, error) {
	finals := p.beam(without(cur.items, rm.gone), rm.redo, lnsBeam)
	sort.SliceStable(finals, func(i, j int) bool { return finals[i].score > finals[j].score })
	for _, f := range finals {
		if f.score <= cur.structure.Score {
			break
		}
		g, vs, err := p.resolve(f.items)
		if err != nil {
			return found{}, false, err
		}
		if len(vs) == 0 {
			return p.newFound(f.items, g), true, nil
		}
	}
	return found{}, false, nil
}
