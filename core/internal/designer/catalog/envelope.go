package catalog

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// BuildEnvelopes groups the candidates of one slot into at most maxEnvelopes
// size classes (D4). Rect and L products never share an envelope, so when
// both kinds are present there are at least two envelopes even if
// maxEnvelopes is 1 (dropping a kind would silently lose products).
// Within a kind the partition of products sorted by width into contiguous
// groups is optimal: it minimises the footprint area wasted between each
// product and its envelope. Envelope ids are "<slot id>#<n>", n counting from
// 0 in ascending width; Members index into cands.
func BuildEnvelopes(slot model.Slot, cands []model.Candidate, maxEnvelopes int) []model.Envelope {
	if len(cands) == 0 {
		return nil
	}
	byKind := map[string][]int{}
	for i, c := range cands {
		kind := shapeKind(c.Product)
		byKind[kind] = append(byKind[kind], i)
	}
	kinds := make([]string, 0, len(byKind))
	for k := range byKind {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)

	var envs []model.Envelope
	for i, share := range kindShares(kinds, byKind, maxEnvelopes) {
		envs = append(envs, kindEnvelopes(slot, cands, byKind[kinds[i]], kinds[i], share)...)
	}
	sort.SliceStable(envs, func(a, b int) bool {
		if envs[a].DimsMM[0] != envs[b].DimsMM[0] {
			return envs[a].DimsMM[0] < envs[b].DimsMM[0]
		}
		if envs[a].DimsMM[1] != envs[b].DimsMM[1] {
			return envs[a].DimsMM[1] < envs[b].DimsMM[1]
		}
		return envs[a].ShapeKind < envs[b].ShapeKind
	})
	for i := range envs {
		envs[i].ID = fmt.Sprintf("%s#%d", slot.ID, i)
	}
	return envs
}

func shapeKind(p model.Product) string {
	if p.Shape.Kind == "" {
		return model.ShapeRect
	}
	return p.Shape.Kind
}

// kindShares splits maxEnvelopes over the kinds in proportion to their
// candidate counts, at least 1 each. After the one-each start, every further
// envelope goes to the kind furthest below its proportional quota (ties to
// the earlier kind).
func kindShares(kinds []string, byKind map[string][]int, maxEnvelopes int) []int {
	total := 0
	for _, k := range kinds {
		total += len(byKind[k])
	}
	shares := make([]int, len(kinds))
	for i := range shares {
		shares[i] = 1
	}
	for spare := maxEnvelopes - len(kinds); spare > 0; spare-- {
		neediest, deficit := 0, math.Inf(-1)
		for i, k := range kinds {
			quota := float64(maxEnvelopes) * float64(len(byKind[k])) / float64(total)
			if d := quota - float64(shares[i]); d > deficit {
				neediest, deficit = i, d
			}
		}
		shares[neediest]++
	}
	return shares
}

// kindEnvelopes partitions the candidates idx (all of one kind) into at most
// share envelopes.
func kindEnvelopes(slot model.Slot, cands []model.Candidate, idx []int, kind string, share int) []model.Envelope {
	sorted := append([]int{}, idx...)
	sort.SliceStable(sorted, func(a, b int) bool {
		pa, pb := cands[sorted[a]].Product, cands[sorted[b]].Product
		if pa.DimsMM[0] != pb.DimsMM[0] {
			return pa.DimsMM[0] < pb.DimsMM[0]
		}
		return pa.DimsMM[1] < pb.DimsMM[1]
	})
	feet := make([][2]int, len(sorted))
	for i, ci := range sorted {
		feet[i] = [2]int{cands[ci].Product.DimsMM[0], cands[ci].Product.DimsMM[1]}
	}
	var envs []model.Envelope
	for _, g := range partition(feet, share) {
		envs = append(envs, newEnvelope(slot, cands, sorted[g[0]:g[1]], kind))
	}
	return envs
}

// partition splits footprints (sorted by width, then depth) into at most k
// contiguous groups, returned as [start, end) ranges, minimising the total
// wasted area. Products with the same footprint are never separated, so there
// are at most as many groups as distinct footprints. The result is exact
// dynamic programming, O(k n^2).
func partition(feet [][2]int, k int) [][2]int {
	n := len(feet)
	cut := make([]bool, n+1) // a group may start or end at i
	cut[0], cut[n] = true, true
	distinct := 1
	for i := 1; i < n; i++ {
		if feet[i] != feet[i-1] {
			cut[i] = true
			distinct++
		}
	}
	k = min(k, distinct)

	const inf = math.MaxInt
	// best[g][i]: least waste of the first i products in g groups.
	best := make([][]int, k+1)
	from := make([][]int, k+1)
	for g := range best {
		best[g] = make([]int, n+1)
		from[g] = make([]int, n+1)
		for i := range best[g] {
			best[g][i] = inf
		}
	}
	best[0][0] = 0
	for g := 1; g <= k; g++ {
		for end := 1; end <= n; end++ {
			if !cut[end] {
				continue
			}
			maxD, area := 0, 0
			for start := end - 1; start >= 0; start-- {
				maxD = max(maxD, feet[start][1])
				area += feet[start][0] * feet[start][1]
				if !cut[start] || best[g-1][start] == inf {
					continue
				}
				waste := (end-start)*feet[end-1][0]*maxD - area
				if total := best[g-1][start] + waste; total < best[g][end] {
					best[g][end], from[g][end] = total, start
				}
			}
		}
	}
	// More groups never waste more, so exactly k groups are optimal.
	groups := make([][2]int, k)
	for end, g := n, k; g > 0; g-- {
		start := from[g][end]
		groups[g-1] = [2]int{start, end}
		end = start
	}
	return groups
}

func newEnvelope(slot model.Slot, cands []model.Candidate, members []int, kind string) model.Envelope {
	env := model.Envelope{SlotID: slot.ID, ShapeKind: kind, MinPriceKZT: math.MaxInt}
	for _, ci := range members {
		c := cands[ci]
		for d := range env.DimsMM {
			env.DimsMM[d] = max(env.DimsMM[d], c.Product.DimsMM[d])
		}
		env.MinPriceKZT = min(env.MinPriceKZT, c.Product.PriceKZT)
		env.BestUnary = max(env.BestUnary, c.Unary)
		env.Members = append(env.Members, ci)
		if !slices.Contains(env.Types, c.Product.Type) {
			env.Types = append(env.Types, c.Product.Type)
		}
	}
	sort.Ints(env.Members)
	sort.Strings(env.Types)
	for d := 0; d < 2; d++ {
		env.DimsMM[d] += env.DimsMM[d] % 2
	}
	return env
}
