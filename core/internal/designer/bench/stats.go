package bench

import (
	"math"
	"math/big"
	"slices"
)

// SignTest is the exact two-sided sign test on n discordant pairs of which k
// are in the smaller group: p = min(1, 2 * sum_{i=0..k} C(n, i) / 2^n). Without
// discordant pairs there is no evidence either way and p is 1.
func SignTest(n, k int) float64 {
	if n <= 0 {
		return 1
	}
	k = min(k, n-k)
	sum := new(big.Int)
	for i := 0; i <= k; i++ {
		sum.Add(sum, new(big.Int).Binomial(int64(n), int64(i)))
	}
	p := new(big.Rat).SetFrac(sum.Lsh(sum, 1), new(big.Int).Lsh(big.NewInt(1), uint(n)))
	f, _ := p.Float64()
	return min(f, 1)
}

// Mean is the arithmetic mean, 0 for no values.
func Mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}

// Percentile is the nearest-rank percentile (0 < p <= 100) of the values, 0
// for no values. The median is Percentile(xs, 50).
func Percentile(xs []float64, p float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sorted := slices.Clone(xs)
	slices.Sort(sorted)
	rank := int(math.Ceil(p * float64(len(sorted)) / 100))
	return sorted[min(max(rank, 1), len(sorted))-1]
}
