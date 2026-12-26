package catalog

import (
	"sort"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// collapseFamilies keeps one candidate per family_id (the first in canonical
// order: highest unary, then cheaper, then smaller id), so colour variants
// cannot fill a shortlist. A product without a family stands for itself.
func collapseFamilies(cands []model.Candidate) []model.Candidate {
	sortCandidates(cands)
	seen := make(map[string]bool, len(cands))
	out := cands[:0]
	for _, c := range cands {
		key := c.Product.FamilyID
		if key == "" {
			key = c.Product.ID
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, c)
	}
	return out
}

// stratify picks at most n candidates and returns them in canonical order.
// It first secures the cheapest and the smallest-footprint candidate, which
// the unary score alone would drop (it rises with price), then fills up
// round-robin from nine bins (width tercile x price tercile), each taken in
// canonical order. cands must already be in canonical order.
func stratify(cands []model.Candidate, n int) []model.Candidate {
	if len(cands) <= n {
		return append([]model.Candidate{}, cands...)
	}
	picked := make([]bool, len(cands))
	count := 0
	take := func(i int) {
		if !picked[i] && count < n {
			picked[i] = true
			count++
		}
	}
	take(extreme(cands, func(a, b model.Product) bool { return a.PriceKZT < b.PriceKZT }))
	take(extreme(cands, func(a, b model.Product) bool { return a.DimsMM[0]*a.DimsMM[1] < b.DimsMM[0]*b.DimsMM[1] }))

	bins := tercileBins(cands)
	for progress := true; count < n && progress; {
		progress = false
		for b := range bins {
			for len(bins[b]) > 0 && picked[bins[b][0]] {
				bins[b] = bins[b][1:]
			}
			if len(bins[b]) > 0 {
				take(bins[b][0])
				bins[b] = bins[b][1:]
				progress = true
			}
		}
	}
	out := make([]model.Candidate, 0, count)
	for i, c := range cands {
		if picked[i] {
			out = append(out, c)
		}
	}
	return out
}

// extreme returns the index of the candidate that is smallest under less.
// Ties go to the earlier candidate in canonical order.
func extreme(cands []model.Candidate, less func(a, b model.Product) bool) int {
	best := 0
	for i := 1; i < len(cands); i++ {
		if less(cands[i].Product, cands[best].Product) {
			best = i
		}
	}
	return best
}

// tercileBins assigns every candidate to one of nine bins (width tercile * 3
// + price tercile) by rank, and returns for each bin the candidate indices in
// canonical order.
func tercileBins(cands []model.Candidate) [9][]int {
	byWidth := rankTercile(cands, func(p model.Product) int { return p.DimsMM[0] })
	byPrice := rankTercile(cands, func(p model.Product) int { return p.PriceKZT })
	var bins [9][]int
	for i := range cands {
		b := byWidth[i]*3 + byPrice[i]
		bins[b] = append(bins[b], i)
	}
	return bins
}

// rankTercile returns for each candidate 0, 1 or 2 by the rank of key(p),
// ties broken by position, so the three groups have equal size within one.
func rankTercile(cands []model.Candidate, key func(model.Product) int) []int {
	order := make([]int, len(cands))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		return key(cands[order[a]].Product) < key(cands[order[b]].Product)
	})
	out := make([]int, len(cands))
	for rank, i := range order {
		out[i] = rank * 3 / len(cands)
	}
	return out
}
