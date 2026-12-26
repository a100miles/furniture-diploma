package assign

import (
	"math"
)

// eps is the tolerance below which two float objective values are a tie.
const eps = 1e-9

const (
	defaultStepKZT  = 1000
	defaultRounds   = 3
	maxFrontierSize = 50
	fineStepKZT     = 10 // step of SolveTight when the coarse one does not fit
)

// Option is one product that may fill an item.
type Option struct {
	ProductID string
	FamilyID  string
	PriceKZT  int
	Unary     float64   // [0, 1]
	Attr      []float32 // may be nil
}

// Item is one decision: the product for one placed node, or for several
// nodes that must receive the same product (two nightstands). Its cost is
// the option price times len(NodeIDs).
type Item struct {
	NodeIDs []string
	Weight  float64 // importance of the item in the objective, default 1 when 0
	Options []Option
}

// Problem is a budgeted assignment.
type Problem struct {
	Items     []Item
	BudgetKZT int
	StepKZT   int     // budget discretisation, default 1000
	Lambda    float64 // weight of coherence against unary quality
	Rounds    int     // coordinate-ascent rounds, default 3
}

// FrontierPoint is the best unary sum reachable with a given budget.
type FrontierPoint struct {
	BudgetKZT int
	Unary     float64
}

// Result is the outcome of Solve.
type Result struct {
	Feasible  bool
	Choice    []int   // option index per item
	TotalKZT  int     // exact sum of real prices
	Unary     float64 // sum of weight * unary
	Coherence float64 // mean pairwise cosine similarity of the chosen Attr vectors, 0 when fewer than two items have one
	Objective float64 // Unary + Lambda * Coherence * (number of items)
	Frontier  []FrontierPoint
}

// instance is a Problem reduced to what the dynamic program needs.
type instance struct {
	p        Problem
	capacity int         // budget in steps
	units    [][]int     // cost of every option in steps, rounded up
	cost     [][]int     // exact cost of every option in KZT (price times count)
	score    [][]float64 // weight * unary of every option
}

// Solve picks one option per item. The unary part is solved exactly by
// dynamic programming over the budget in StepKZT units; costs are rounded up,
// so the real total never exceeds the budget. With Lambda > 0 the choice is
// then refined for coherence, and never ends with a lower objective than the
// pure unary optimum. Ties prefer the lower total cost, then the
// lexicographically smaller choice vector.
func Solve(p Problem) Result {
	if p.StepKZT <= 0 {
		p.StepKZT = defaultStepKZT
	}
	if p.Rounds <= 0 {
		p.Rounds = defaultRounds
	}
	in, ok := newInstance(p)
	if !ok {
		return Result{}
	}
	t := in.table(in.score)
	if !t.feasible(0, in.capacity) {
		return Result{}
	}
	choice := in.pick(t, in.score)
	res := in.evaluate(choice)
	if p.Lambda != 0 {
		res = in.refine(res)
	}
	res.Frontier = in.frontier(t)
	return res
}

// SolveTight is Solve for budgets that may only just cover the items. Solve
// rounds every cost up to the step, so it calls such a budget too small; when
// the cheapest options do fit it at their exact prices, SolveTight solves the
// problem again with a step of 10 KZT, which is slower.
func SolveTight(p Problem) Result {
	res := Solve(p)
	if res.Feasible || p.StepKZT == fineStepKZT || !p.affordable() {
		return res
	}
	p.StepKZT = fineStepKZT
	return Solve(p)
}

// affordable reports whether the cheapest options fit the budget at their
// exact prices.
func (p Problem) affordable() bool {
	total := 0
	for _, it := range p.Items {
		if len(it.Options) == 0 {
			return false
		}
		lowest := it.Options[0].PriceKZT
		for _, o := range it.Options {
			lowest = min(lowest, o.PriceKZT)
		}
		total += lowest * max(len(it.NodeIDs), 1)
	}
	return total <= p.BudgetKZT
}

// newInstance reduces the problem; it reports false when it is infeasible
// for a structural reason (negative budget or an item without options).
func newInstance(p Problem) (instance, bool) {
	in := instance{p: p, capacity: p.BudgetKZT / p.StepKZT}
	if p.BudgetKZT < 0 {
		return in, false
	}
	for _, item := range p.Items {
		if len(item.Options) == 0 {
			return in, false
		}
		count := max(len(item.NodeIDs), 1)
		weight := item.Weight
		if weight == 0 {
			weight = 1
		}
		units := make([]int, len(item.Options))
		cost := make([]int, len(item.Options))
		score := make([]float64, len(item.Options))
		for j, o := range item.Options {
			cost[j] = o.PriceKZT * count
			units[j] = (cost[j] + p.StepKZT - 1) / p.StepKZT
			score[j] = weight * o.Unary
		}
		in.units = append(in.units, units)
		in.cost = append(in.cost, cost)
		in.score = append(in.score, score)
	}
	return in, true
}

// weight returns the effective weight of item i.
func (in instance) weight(i int) float64 {
	if w := in.p.Items[i].Weight; w != 0 {
		return w
	}
	return 1
}

// evaluate computes the true quantities of a choice.
func (in instance) evaluate(choice []int) Result {
	res := Result{Feasible: true, Choice: choice}
	attrs := make([][]float32, 0, len(choice))
	for i, j := range choice {
		o := in.p.Items[i].Options[j]
		res.TotalKZT += in.cost[i][j]
		res.Unary += in.weight(i) * o.Unary
		if len(o.Attr) > 0 {
			attrs = append(attrs, o.Attr)
		}
	}
	res.Coherence = meanPairwiseCosine(attrs)
	res.Objective = res.Unary + in.p.Lambda*res.Coherence*float64(len(choice))
	return res
}

// frontier samples the best unary sum for increasing budgets from the first
// dynamic-programming table, at most maxFrontierSize points, ending at the
// full budget.
func (in instance) frontier(t table) []FrontierPoint {
	first := 0
	for !t.feasible(0, first) {
		first++
	}
	span := in.capacity - first + 1
	n := min(span, maxFrontierSize)
	points := make([]FrontierPoint, n)
	for k := range points {
		b := first
		if n > 1 {
			b += k * (span - 1) / (n - 1)
		}
		points[k] = FrontierPoint{BudgetKZT: b * in.p.StepKZT, Unary: t.val[b]}
	}
	points[n-1].BudgetKZT = in.p.BudgetKZT
	return points
}

// meanPairwiseCosine is the mean cosine similarity over all pairs, 0 for
// fewer than two vectors.
func meanPairwiseCosine(attrs [][]float32) float64 {
	if len(attrs) < 2 {
		return 0
	}
	sum := 0.0
	for i := range attrs {
		for k := i + 1; k < len(attrs); k++ {
			sum += cosine(attrs[i], attrs[k])
		}
	}
	return sum / float64(len(attrs)*(len(attrs)-1)/2)
}

// cosine is the cosine similarity of two vectors; 0 when their lengths
// differ or either has no direction (a neutral colour has a zero vector).
func cosine(a, b []float32) float64 {
	if len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / math.Sqrt(na*nb)
}
