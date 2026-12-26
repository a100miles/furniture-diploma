package assign

import (
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"slices"
	"testing"
)

// randomProblem builds a small instance. Unary values are multiples of 0.25
// so that exact ties occur often.
func randomProblem(rng *rand.Rand, maxItems, maxOptions int) Problem {
	p := Problem{StepKZT: 1000 * (1 + rng.Intn(3))}
	for i := 0; i < 1+rng.Intn(maxItems); i++ {
		item := Item{NodeIDs: make([]string, 1+rng.Intn(2))}
		if rng.Intn(3) == 0 {
			item.Weight = 0.5 + float64(rng.Intn(4))*0.5
		}
		for j := 0; j < 1+rng.Intn(maxOptions); j++ {
			item.Options = append(item.Options, Option{
				ProductID: fmt.Sprintf("p%d-%d", i, j),
				PriceKZT:  500 * (1 + rng.Intn(40)),
				Unary:     float64(rng.Intn(5)) / 4,
			})
		}
		p.Items = append(p.Items, item)
	}
	p.BudgetKZT = 500 * (10 + rng.Intn(120))
	return p
}

// bruteForce enumerates every choice and applies the same rules as Solve:
// feasibility by rounded-up step costs, then best score, lower cost, smaller
// choice vector.
func bruteForce(p Problem) (best []int, ok bool) {
	in, valid := newInstance(withDefaults(p))
	if !valid {
		return nil, false
	}
	n := len(p.Items)
	choice := make([]int, n)
	var bestV float64
	var bestP int
	var walk func(i, units int, v float64, price int)
	walk = func(i, units int, v float64, price int) {
		if units > in.capacity {
			return
		}
		if i == n {
			if best == nil || better(v, price, bestV, bestP) {
				best, bestV, bestP = slices.Clone(choice), v, price
			}
			return
		}
		for j := range in.units[i] {
			choice[i] = j
			walk(i+1, units+in.units[i][j], v+in.score[i][j], price+in.cost[i][j])
		}
	}
	walk(0, 0, 0, 0)
	return best, best != nil
}

func withDefaults(p Problem) Problem {
	if p.StepKZT <= 0 {
		p.StepKZT = defaultStepKZT
	}
	return p
}

func TestMatchesBruteForce(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	feasible := 0
	for trial := 0; trial < 3000; trial++ {
		p := randomProblem(rng, 5, 5)
		want, ok := bruteForce(p)
		got := Solve(p)
		if got.Feasible != ok {
			t.Fatalf("trial %d: feasible = %v, brute force says %v", trial, got.Feasible, ok)
		}
		if !ok {
			continue
		}
		feasible++
		if !reflect.DeepEqual(got.Choice, want) {
			t.Fatalf("trial %d: choice %v, brute force %v", trial, got.Choice, want)
		}
	}
	if feasible < 1000 {
		t.Errorf("only %d feasible instances, test is too weak", feasible)
	}
}

func TestBudgetIsNeverExceeded(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	for trial := 0; trial < 1000; trial++ {
		p := randomProblem(rng, 8, 8)
		p.Lambda = float64(rng.Intn(3)) * 0.3
		for i := range p.Items {
			for j := range p.Items[i].Options {
				p.Items[i].Options[j].Attr = []float32{rng.Float32(), rng.Float32() - 0.5, rng.Float32() - 0.5}
			}
		}
		res := Solve(p)
		if !res.Feasible {
			continue
		}
		if res.TotalKZT > p.BudgetKZT {
			t.Fatalf("trial %d: total %d exceeds budget %d", trial, res.TotalKZT, p.BudgetKZT)
		}
		sum := 0
		for i, j := range res.Choice {
			sum += p.Items[i].Options[j].PriceKZT * len(p.Items[i].NodeIDs)
		}
		if sum != res.TotalKZT {
			t.Fatalf("trial %d: TotalKZT %d, real sum %d", trial, res.TotalKZT, sum)
		}
	}
}

func TestInfeasible(t *testing.T) {
	opt := func(price int) []Option { return []Option{{PriceKZT: price, Unary: 0.5}} }
	cases := map[string]Problem{
		"item without options":      {Items: []Item{{Options: opt(1000)}, {}}, BudgetKZT: 100000},
		"cheapest sets too dear":    {Items: []Item{{Options: opt(60000)}, {Options: opt(50000)}}, BudgetKZT: 100000},
		"negative budget":           {Items: []Item{{Options: opt(1000)}}, BudgetKZT: -1},
		"rounding up breaks fit":    {Items: []Item{{Options: opt(1500)}, {Options: opt(1500)}}, BudgetKZT: 3000},
		"count multiplies the cost": {Items: []Item{{NodeIDs: []string{"a", "b"}, Options: opt(60000)}}, BudgetKZT: 100000},
	}
	for name, p := range cases {
		res := Solve(p)
		if res.Feasible || res.Choice != nil || res.Frontier != nil {
			t.Errorf("%s: want infeasible, got %+v", name, res)
		}
	}
}

func TestCountMultipliesCost(t *testing.T) {
	p := Problem{
		BudgetKZT: 100000,
		Items: []Item{{NodeIDs: []string{"n1", "n2"}, Options: []Option{
			{ProductID: "dear", PriceKZT: 60000, Unary: 0.9},
			{ProductID: "cheap", PriceKZT: 40000, Unary: 0.4},
		}}},
	}
	res := Solve(p)
	if !res.Feasible || res.Choice[0] != 1 || res.TotalKZT != 80000 {
		t.Errorf("got %+v, want the cheap option at 80000", res)
	}
}

func TestTiesPreferLowerCostThenSmallerChoice(t *testing.T) {
	p := Problem{
		BudgetKZT: 100000,
		Items: []Item{{Options: []Option{
			{PriceKZT: 30000, Unary: 0.5},
			{PriceKZT: 20000, Unary: 0.5},
			{PriceKZT: 20000, Unary: 0.5},
		}}},
	}
	if got := Solve(p).Choice; !reflect.DeepEqual(got, []int{1}) {
		t.Errorf("choice = %v, want [1]", got)
	}
}

func TestDeterministic(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	p := randomProblem(rng, 8, 8)
	p.Lambda = 0.4
	for i := range p.Items {
		for j := range p.Items[i].Options {
			p.Items[i].Options[j].Attr = []float32{rng.Float32(), rng.Float32()}
		}
	}
	first := Solve(p)
	for i := 0; i < 5; i++ {
		if got := Solve(p); !reflect.DeepEqual(got, first) {
			t.Fatalf("run %d differs", i)
		}
	}
}

func TestCoherenceNeverLowersObjective(t *testing.T) {
	rng := rand.New(rand.NewSource(4))
	improved := 0
	for trial := 0; trial < 500; trial++ {
		p := randomProblem(rng, 6, 6)
		for i := range p.Items {
			for j := range p.Items[i].Options {
				if rng.Intn(5) > 0 {
					p.Items[i].Options[j].Attr = []float32{rng.Float32() - 0.5, rng.Float32() - 0.5, rng.Float32() - 0.5}
				}
			}
		}
		p.Lambda = 0.1 + rng.Float64()
		base := p
		base.Lambda = 0
		unary := Solve(base)
		with := Solve(p)
		if with.Feasible != unary.Feasible {
			t.Fatalf("trial %d: feasibility differs", trial)
		}
		if !with.Feasible {
			continue
		}
		in, _ := newInstance(withDefaults(p))
		floor := in.evaluate(unary.Choice).Objective
		if with.Objective < floor-1e-9 {
			t.Fatalf("trial %d: objective %v below the unary optimum's %v", trial, with.Objective, floor)
		}
		if with.Objective > floor+1e-9 {
			improved++
		}
	}
	if improved == 0 {
		t.Error("coherence never improved anything; test is too weak")
	}
}

func TestLambdaZeroIsUnaryOptimum(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	for trial := 0; trial < 200; trial++ {
		p := randomProblem(rng, 5, 5)
		for i := range p.Items {
			for j := range p.Items[i].Options {
				p.Items[i].Options[j].Attr = []float32{rng.Float32(), rng.Float32()}
			}
		}
		want, ok := bruteForce(p)
		got := Solve(p)
		if ok != got.Feasible || (ok && !reflect.DeepEqual(got.Choice, want)) {
			t.Fatalf("trial %d: %v vs %v", trial, got.Choice, want)
		}
	}
}

func TestCoherencePicksMatchingColours(t *testing.T) {
	warm, cool := []float32{0.2, 0.8, 0.6}, []float32{0.2, -0.8, -0.6}
	p := Problem{
		BudgetKZT: 1000000,
		Lambda:    0.5,
		Items: []Item{
			{Options: []Option{{ProductID: "sofa-warm", PriceKZT: 300000, Unary: 0.6, Attr: warm}}},
			{Options: []Option{{ProductID: "rug-warm", PriceKZT: 50000, Unary: 0.6, Attr: warm}}},
			{Options: []Option{
				{ProductID: "table-cool", PriceKZT: 100000, Unary: 0.62, Attr: cool},
				{ProductID: "table-warm", PriceKZT: 100000, Unary: 0.6, Attr: warm},
			}},
		},
	}
	pure := p
	pure.Lambda = 0
	if got := Solve(pure).Choice; !reflect.DeepEqual(got, []int{0, 0, 0}) {
		t.Fatalf("unary optimum = %v, the example needs it to mismatch", got)
	}
	res := Solve(p)
	if !reflect.DeepEqual(res.Choice, []int{0, 0, 1}) {
		t.Errorf("choice = %v, want the warm table [0 0 1]", res.Choice)
	}
	if math.Abs(res.Coherence-1) > 1e-6 {
		t.Errorf("coherence = %v, want 1", res.Coherence)
	}
	if want := res.Unary + p.Lambda*res.Coherence*3; math.Abs(res.Objective-want) > 1e-9 {
		t.Errorf("objective = %v, want %v", res.Objective, want)
	}
}

func TestCoherenceZeroWithFewerThanTwoAttrs(t *testing.T) {
	p := Problem{BudgetKZT: 10000, Lambda: 1, Items: []Item{
		{Options: []Option{{PriceKZT: 1000, Unary: 0.5, Attr: []float32{1, 0}}}},
		{Options: []Option{{PriceKZT: 1000, Unary: 0.5}}},
	}}
	if res := Solve(p); res.Coherence != 0 || res.Objective != res.Unary {
		t.Errorf("got %+v", res)
	}
}

func TestFrontier(t *testing.T) {
	rng := rand.New(rand.NewSource(6))
	for trial := 0; trial < 200; trial++ {
		p := randomProblem(rng, 5, 5)
		res := Solve(p)
		if !res.Feasible {
			continue
		}
		f := res.Frontier
		if len(f) == 0 || len(f) > maxFrontierSize {
			t.Fatalf("trial %d: %d frontier points", trial, len(f))
		}
		for i := 1; i < len(f); i++ {
			if f[i].Unary < f[i-1].Unary-eps || f[i].BudgetKZT < f[i-1].BudgetKZT {
				t.Fatalf("trial %d: frontier decreases at %d: %v", trial, i, f)
			}
		}
		last := f[len(f)-1]
		if last.BudgetKZT != p.BudgetKZT || math.Abs(last.Unary-res.Unary) > 1e-9 {
			t.Fatalf("trial %d: last point %+v, optimum %v at %d", trial, last, res.Unary, p.BudgetKZT)
		}
	}
}

func TestFrontierIsCappedOnLargeBudgets(t *testing.T) {
	p := Problem{BudgetKZT: 5000000, Items: []Item{{Options: []Option{
		{PriceKZT: 100000, Unary: 0.3}, {PriceKZT: 2000000, Unary: 0.9},
	}}}}
	res := Solve(p)
	if len(res.Frontier) != maxFrontierSize {
		t.Fatalf("got %d points, want %d", len(res.Frontier), maxFrontierSize)
	}
	if res.Frontier[0].Unary != 0.3 || res.Frontier[len(res.Frontier)-1].Unary != 0.9 {
		t.Errorf("frontier = %v ... %v", res.Frontier[0], res.Frontier[len(res.Frontier)-1])
	}
}

func TestNoItems(t *testing.T) {
	res := Solve(Problem{BudgetKZT: 1000})
	if !res.Feasible || len(res.Choice) != 0 || res.TotalKZT != 0 {
		t.Errorf("got %+v", res)
	}
}

func TestWeightScalesUnary(t *testing.T) {
	p := Problem{BudgetKZT: 100000, Items: []Item{
		{Weight: 3, Options: []Option{{PriceKZT: 10000, Unary: 0.3}, {PriceKZT: 80000, Unary: 0.7}}},
		{Options: []Option{{PriceKZT: 10000, Unary: 0.3}, {PriceKZT: 80000, Unary: 0.9}}},
	}}
	res := Solve(p)
	if !reflect.DeepEqual(res.Choice, []int{1, 0}) {
		t.Errorf("choice = %v, want the heavy item to take the budget", res.Choice)
	}
}

func benchProblem(lambda float64) Problem {
	rng := rand.New(rand.NewSource(42))
	p := Problem{BudgetKZT: 5000 * 1000, Lambda: lambda}
	for i := 0; i < 12; i++ {
		item := Item{NodeIDs: []string{fmt.Sprint(i)}}
		for j := 0; j < 60; j++ {
			item.Options = append(item.Options, Option{
				PriceKZT: 20000 + rng.Intn(600000),
				Unary:    rng.Float64(),
				Attr:     []float32{rng.Float32() - 0.5, rng.Float32() - 0.5, rng.Float32() - 0.5},
			})
		}
		p.Items = append(p.Items, item)
	}
	return p
}

func BenchmarkSolveUnary12x60x5000(b *testing.B) {
	p := benchProblem(0)
	for i := 0; i < b.N; i++ {
		Solve(p)
	}
}

func BenchmarkSolveCoherence12x60x5000(b *testing.B) {
	p := benchProblem(0.3)
	for i := 0; i < b.N; i++ {
		Solve(p)
	}
}

func TestSolveTightAcceptsAnExactBudget(t *testing.T) {
	item := func(prices ...int) Item {
		var it Item
		for _, p := range prices {
			it.Options = append(it.Options, Option{PriceKZT: p, Unary: 0.5})
		}
		return it
	}
	p := Problem{Items: []Item{item(9000, 1490), item(1490)}, BudgetKZT: 2980}
	if Solve(p).Feasible {
		t.Fatal("the coarse step must not fit, or the test shows nothing")
	}
	res := SolveTight(p)
	if !res.Feasible || res.TotalKZT != 2980 || res.Choice[0] != 1 {
		t.Fatalf("got %+v, want the cheapest set at exactly the budget", res)
	}
	p.BudgetKZT = 2970
	if res := SolveTight(p); res.Feasible {
		t.Fatalf("got %+v, want infeasible below the cheapest set", res)
	}
}
