package solve

import (
	"slices"
	"sort"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// found is a valid structure with what the search needs to keep working on
// it: its items and its canonical encoding.
type found struct {
	structure Structure
	items     []*item
	enc       string
}

// pool collects the distinct valid structures found, in the order found.
type pool struct {
	list []found
	seen map[string]bool // by canonical encoding
}

func newPool() *pool { return &pool{seen: map[string]bool{}} }

// add keeps a structure unless an equal one is there.
func (pl *pool) add(f found) {
	if !pl.seen[f.enc] {
		pl.seen[f.enc] = true
		pl.list = append(pl.list, f)
	}
}

// ranked returns the structures best first: by score, ties by encoding.
func (pl *pool) ranked() []found {
	out := slices.Clone(pl.list)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].structure.Score != out[j].structure.Score {
			return out[i].structure.Score > out[j].structure.Score
		}
		return out[i].enc < out[j].enc
	})
	return out
}

// newFound packages valid items and their derived graph as a structure.
func (p *problem) newFound(items []*item, g *model.Graph) found {
	cost := 0
	for _, it := range items {
		cost += it.cost
	}
	for i := range g.Nodes {
		g.Nodes[i].Types = slices.Clone(g.Nodes[i].Types)
	}
	return found{
		structure: Structure{Graph: *g, Score: p.score(g), Signature: p.signatureOf(items), MinCostKZT: cost},
		items:     items,
		enc:       encodeItems(items),
	}
}

// settle turns the items of a leaf into a valid structure: it validates them
// and, when that fails, tries to repair them (spec/solver.md, section 5, step
// 5). ok is false for a leaf that stays invalid.
func (p *problem) settle(items []*item) (f found, ok, repaired bool, err error) {
	g, vs, err := p.resolve(items)
	if err != nil {
		return found{}, false, false, err
	}
	if len(vs) > 0 {
		if items, g, err = p.repair(items, vs); items == nil || err != nil {
			return found{}, false, false, err
		}
		repaired = true
	}
	return p.newFound(items, g), true, repaired, nil
}

// repair removes, one at a time, the removable node with the lowest slot
// utility among those the violations name, at most maxRepairs times, until the
// graph validates. It returns nil items when it fails.
func (p *problem) repair(items []*item, vs []model.Violation) ([]*item, *model.Graph, error) {
	for range maxRepairs {
		gone := p.repairVictim(items, vs)
		if gone == nil {
			return nil, nil, nil
		}
		items = without(items, gone)
		g, next, err := p.resolve(items)
		if err != nil {
			return nil, nil, err
		}
		if len(next) == 0 {
			return items, g, nil
		}
		vs = next
	}
	return nil, nil, nil
}

// repairVictim returns the removal (see closure) of the best node to give up,
// or nil when no named node can go. A node can go when it is beyond the
// required instances of its slot and nothing that depends on it is locked or
// required. The best is the one of the slot with the lowest utility; ties go to
// the smaller id.
func (p *problem) repairVictim(items []*item, vs []model.Violation) []bool {
	named := map[string]bool{}
	for _, v := range vs {
		for _, id := range v.Nodes {
			named[id] = true
		}
	}
	var best []bool
	var bestItem *item
	for i, it := range items {
		if !named[it.node.ID] {
			continue
		}
		gone := closure(items, []int{i})
		if !p.removable(items, gone) {
			continue
		}
		if bestItem == nil || p.worse(it, bestItem) {
			best, bestItem = gone, it
		}
	}
	return best
}

// worse reports whether giving up a costs less than giving up b.
func (p *problem) worse(a, b *item) bool {
	ua, ub := p.slots[a.slot].slot.Utility, p.slots[b.slot].slot.Utility
	if ua != ub {
		return ua < ub
	}
	return a.node.ID < b.node.ID
}

// closure marks the seeds and everything that must go with them: the later
// instances of the same slot (once an instance is skipped all later ones are)
// and, transitively, the nodes that refer to a removed node.
func closure(items []*item, seeds []int) []bool {
	gone := make([]bool, len(items))
	for _, s := range seeds {
		gone[s] = true
	}
	for changed := true; changed; {
		changed = false
		for i, it := range items {
			if gone[i] {
				continue
			}
			for j, g := range items {
				if gone[j] && (it.slot == g.slot && it.inst > g.inst || it.node.Attach.Ref != "" && it.node.Attach.Ref == g.node.ID) {
					gone[i], changed = true, true
					break
				}
			}
		}
	}
	return gone
}

// removable reports whether the marked items can go without breaking a
// requirement: none is locked and none is a required instance.
func (p *problem) removable(items []*item, gone []bool) bool {
	if touchesLocked(items, gone) {
		return false
	}
	for i, it := range items {
		if gone[i] && it.inst < p.slots[it.slot].minCount {
			return false
		}
	}
	return true
}

// without returns the items that are not marked.
func without(items []*item, gone []bool) []*item {
	out := make([]*item, 0, len(items))
	for i, it := range items {
		if !gone[i] {
			out = append(out, it)
		}
	}
	return out
}
