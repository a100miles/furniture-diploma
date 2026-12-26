package assign

import "math"

// table is the dynamic-programming table of a multiple-choice knapsack.
// Row i holds, for every budget b in steps, the best total score and its
// exact cost for items i..n-1 using at most b steps; row n is all zeros.
// Scores are -Inf where no choice fits.
type table struct {
	width int // capacity + 1
	val   []float64
	price []int
}

func (t table) feasible(row, b int) bool { return !math.IsInf(t.val[row*t.width+b], -1) }

// better orders solutions by score, then by the lower exact cost.
func better(v1 float64, p1 int, v2 float64, p2 int) bool {
	if math.Abs(v1-v2) <= eps {
		return p1 < p2
	}
	return v1 > v2
}

// table builds the dynamic program for the given option scores, O(items *
// options * capacity). The inner loop is the hot path of the whole solver, so
// it works on row slices and starts at the first budget where the next row is
// feasible (rows are non-decreasing in feasibility).
func (in instance) table(score [][]float64) table {
	n, w := len(in.units), in.capacity+1
	t := table{width: w, val: make([]float64, (n+1)*w), price: make([]int, (n+1)*w)}
	for i := n - 1; i >= 0; i-- {
		curV, curP := t.val[i*w:(i+1)*w], t.price[i*w:(i+1)*w]
		nextV, nextP := t.val[(i+1)*w:(i+2)*w], t.price[(i+1)*w:(i+2)*w]
		for b := range curV {
			curV[b] = math.Inf(-1)
		}
		first := 0
		for first < w && math.IsInf(nextV[first], -1) {
			first++
		}
		for j, u := range in.units[i] {
			s, c := score[i][j], in.cost[i][j]
			for k := first; k+u < w; k++ {
				b := k + u
				v, p := nextV[k]+s, nextP[k]+c
				if cv := curV[b]; v > cv+eps || (v >= cv-eps && p < curP[b]) {
					curV[b], curP[b] = v, p
				}
			}
		}
	}
	return t
}

// pick walks the table forward from the full budget. At each item it takes
// the first option that attains the best (score, cost), which makes the
// choice vector the lexicographically smallest among the optima.
func (in instance) pick(t table, score [][]float64) []int {
	choice := make([]int, len(in.units))
	b := in.capacity
	for i := range choice {
		best, bestV, bestP := -1, 0.0, 0
		for j, u := range in.units[i] {
			if u > b || !t.feasible(i+1, b-u) {
				continue
			}
			v := t.val[(i+1)*t.width+b-u] + score[i][j]
			p := t.price[(i+1)*t.width+b-u] + in.cost[i][j]
			if best < 0 || better(v, p, bestV, bestP) {
				best, bestV, bestP = j, v, p
			}
		}
		choice[i] = best
		b -= in.units[i][best]
	}
	return choice
}
