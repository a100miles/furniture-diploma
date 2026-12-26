package catalog

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

var testSlot = model.Slot{ID: "sofa", Role: "sofa"}

func randomCands(rng *rand.Rand, n int, withL bool) []model.Candidate {
	out := make([]model.Candidate, n)
	for i := range out {
		c := cand(fmt.Sprintf("p%d", i), 2*(300+rng.Intn(200)), 2*(150+rng.Intn(100)), 1000*(1+rng.Intn(50)), rng.Float64())
		c.Product.DimsMM[2] = 600 + 10*rng.Intn(40)
		if withL && rng.Intn(3) == 0 {
			c.Product.Shape.Kind = model.ShapeL
		}
		out[i] = c
	}
	return out
}

func TestEnvelopeMembersFit(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for trial := 0; trial < 200; trial++ {
		cands := randomCands(rng, 1+rng.Intn(60), true)
		envs := BuildEnvelopes(testSlot, cands, 1+rng.Intn(8))
		seen := make([]int, len(cands))
		for _, e := range envs {
			if e.DimsMM[0]%2 != 0 || e.DimsMM[1]%2 != 0 {
				t.Fatalf("odd envelope dims %v", e.DimsMM)
			}
			if !slices.IsSorted(e.Members) {
				t.Fatalf("members not ascending: %v", e.Members)
			}
			for _, m := range e.Members {
				seen[m]++
				p := cands[m].Product
				for d := 0; d < 3; d++ {
					if p.DimsMM[d] > e.DimsMM[d] {
						t.Fatalf("member %s dim %d = %d exceeds envelope %v", p.ID, d, p.DimsMM[d], e.DimsMM)
					}
				}
				if p.Shape.Kind != e.ShapeKind {
					t.Fatalf("member kind %s in %s envelope", p.Shape.Kind, e.ShapeKind)
				}
				if p.PriceKZT < e.MinPriceKZT || cands[m].Unary > e.BestUnary {
					t.Fatalf("envelope price/unary bound violated")
				}
			}
		}
		for i, n := range seen {
			if n != 1 {
				t.Fatalf("candidate %d is in %d envelopes", i, n)
			}
		}
	}
}

func TestEnvelopeMinPriceAndBestUnaryAreExact(t *testing.T) {
	cands := []model.Candidate{cand("a", 1000, 800, 50000, 0.4), cand("b", 1200, 800, 30000, 0.9), cand("c", 1100, 800, 40000, 0.5)}
	envs := BuildEnvelopes(testSlot, cands, 1)
	if len(envs) != 1 {
		t.Fatalf("got %d envelopes", len(envs))
	}
	e := envs[0]
	if e.MinPriceKZT != 30000 || e.BestUnary != 0.9 || e.DimsMM != [3]int{1200, 800, 800} {
		t.Errorf("envelope = %+v", e)
	}
	if !slices.Equal(e.Members, []int{0, 1, 2}) {
		t.Errorf("members = %v", e.Members)
	}
}

func TestEnvelopeSeparatesKinds(t *testing.T) {
	cands := []model.Candidate{cand("r1", 2000, 900, 1, 0), cand("r2", 2200, 900, 1, 0), cand("l1", 2600, 1700, 1, 0), cand("l2", 2800, 1700, 1, 0)}
	cands[2].Product.Shape.Kind = model.ShapeL
	cands[3].Product.Shape.Kind = model.ShapeL
	for _, max := range []int{1, 2, 4} {
		envs := BuildEnvelopes(testSlot, cands, max)
		kinds := map[string]bool{}
		for _, e := range envs {
			kinds[e.ShapeKind] = true
			for _, m := range e.Members {
				if cands[m].Product.Shape.Kind != e.ShapeKind {
					t.Errorf("max %d: kinds mixed in %s", max, e.ID)
				}
			}
		}
		if len(kinds) != 2 {
			t.Errorf("max %d: kinds = %v", max, kinds)
		}
	}
}

func TestKindSharesProportional(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	cands := randomCands(rng, 40, false)
	for i := 0; i < 8; i++ {
		cands[i].Product.Shape.Kind = model.ShapeL
	}
	envs := BuildEnvelopes(testSlot, cands, 6)
	var l, r int
	for _, e := range envs {
		if e.ShapeKind == model.ShapeL {
			l++
		} else {
			r++
		}
	}
	if len(envs) != 6 || l != 1 || r != 5 {
		t.Errorf("got %d envelopes (%d rect, %d L), want 6 (5, 1)", len(envs), r, l)
	}
}

func TestFewerCandidatesThanEnvelopes(t *testing.T) {
	cands := []model.Candidate{cand("a", 1000, 800, 1, 0), cand("b", 1000, 800, 2, 0), cand("c", 1400, 900, 3, 0)}
	envs := BuildEnvelopes(testSlot, cands, 10)
	if len(envs) != 2 {
		t.Fatalf("got %d envelopes, want one per distinct footprint (2)", len(envs))
	}
	if !slices.Equal(envs[0].Members, []int{0, 1}) || !slices.Equal(envs[1].Members, []int{2}) {
		t.Errorf("members = %v, %v", envs[0].Members, envs[1].Members)
	}
	if BuildEnvelopes(testSlot, nil, 5) != nil {
		t.Error("no candidates must give no envelopes")
	}
}

func TestEnvelopeIDsStable(t *testing.T) {
	rng := rand.New(rand.NewSource(4))
	cands := randomCands(rng, 30, true)
	a, b := BuildEnvelopes(testSlot, cands, 5), BuildEnvelopes(testSlot, cands, 5)
	for i := range a {
		if a[i].ID != fmt.Sprintf("sofa#%d", i) || a[i].ID != b[i].ID || a[i].SlotID != "sofa" {
			t.Fatalf("ids: %q %q", a[i].ID, b[i].ID)
		}
		if i > 0 && a[i].DimsMM[0] < a[i-1].DimsMM[0] {
			t.Fatalf("ids not in ascending width")
		}
	}
}

// TestPartitionIsOptimal compares the dynamic program with an exhaustive
// search over all cut sets on small inputs.
func TestPartitionIsOptimal(t *testing.T) {
	rng := rand.New(rand.NewSource(9))
	for trial := 0; trial < 500; trial++ {
		n := 1 + rng.Intn(9)
		cands := make([]model.Candidate, n)
		for i := range cands {
			cands[i] = cand(fmt.Sprintf("p%d", i), 2*(5+rng.Intn(6))*100, 2*(3+rng.Intn(4))*100, 1, 0)
		}
		k := 1 + rng.Intn(5)
		envs := BuildEnvelopes(testSlot, cands, k)

		got := 0
		for _, e := range envs {
			for _, m := range e.Members {
				p := cands[m].Product
				got += e.DimsMM[0]*e.DimsMM[1] - p.DimsMM[0]*p.DimsMM[1]
			}
		}
		if want := bruteWaste(cands, k); got != want {
			t.Fatalf("trial %d: waste %d, optimum %d", trial, got, want)
		}
	}
}

// bruteWaste tries every way to cut the width-sorted candidates into
// min(k, distinct footprints) groups, never separating equal footprints.
func bruteWaste(cands []model.Candidate, k int) int {
	sorted := slices.Clone(cands)
	slices.SortStableFunc(sorted, func(a, b model.Candidate) int {
		if a.Product.DimsMM[0] != b.Product.DimsMM[0] {
			return a.Product.DimsMM[0] - b.Product.DimsMM[0]
		}
		return a.Product.DimsMM[1] - b.Product.DimsMM[1]
	})
	n := len(sorted)
	var cuts []int
	for i := 1; i < n; i++ {
		if sorted[i].Product.DimsMM[0] != sorted[i-1].Product.DimsMM[0] || sorted[i].Product.DimsMM[1] != sorted[i-1].Product.DimsMM[1] {
			cuts = append(cuts, i)
		}
	}
	k = min(k, len(cuts)+1)
	best := -1
	for mask := 0; mask < 1<<len(cuts); mask++ {
		var chosen []int
		for b, c := range cuts {
			if mask>>b&1 == 1 {
				chosen = append(chosen, c)
			}
		}
		if len(chosen) != k-1 {
			continue
		}
		bounds := append(append([]int{0}, chosen...), n)
		waste := 0
		for g := 0; g+1 < len(bounds); g++ {
			group := sorted[bounds[g]:bounds[g+1]]
			w, d := 0, 0
			for _, c := range group {
				w, d = max(w, c.Product.DimsMM[0]), max(d, c.Product.DimsMM[1])
			}
			for _, c := range group {
				waste += w*d - c.Product.DimsMM[0]*c.Product.DimsMM[1]
			}
		}
		if best < 0 || waste < best {
			best = waste
		}
	}
	return best
}
