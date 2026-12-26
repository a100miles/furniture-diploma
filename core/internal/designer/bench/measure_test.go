package bench

import (
	"math"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/engine"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

func TestViolationsAreComputedByTheBenchmark(t *testing.T) {
	env := testEnv(t)
	c := testCase(rectRoom(5000, 4000), bedroomBrief, 900000)
	out, err := env.Design(Joint, c)
	if err != nil || len(out.Resp.Proposals) == 0 {
		t.Fatalf("joint: %v, %d proposals", err, len(out.Resp.Proposals))
	}
	p := out.Resp.Proposals[0]
	vs, err := Violations(env.KB, p, c.Budget)
	if err != nil || len(vs) != 0 {
		t.Fatalf("a proposal of the engine should be valid: %v %v", vs, err)
	}
	row, err := env.Measure(c, Joint, out)
	if err != nil || !row.Valid || row.Violation != "" {
		t.Fatalf("row %+v (%v)", row, err)
	}

	// The same proposal with the second item on top of the first: the
	// benchmark must see the overlap although the engine's flags say complete.
	broken := p
	broken.Graph.Nodes = append([]model.Node{}, p.Graph.Nodes...)
	broken.Graph.Nodes[1].Pose = broken.Graph.Nodes[0].Pose
	vs, err = Violations(env.KB, broken, c.Budget)
	if err != nil {
		t.Fatal(err)
	}
	if !hasRule(vs, model.RuleNoOverlap) {
		t.Errorf("the overlap was not found: %v", vs)
	}
	// And over the budget.
	if vs, _ = Violations(env.KB, p, p.TotalKZT-1); !hasRule(vs, model.RuleBudget) {
		t.Errorf("the budget violation was not found: %v", vs)
	}
	out.Resp.Proposals = []engine.Proposal{p, broken}
	row, err = env.Measure(c, Joint, out)
	if err != nil || row.Valid || row.Violation == "" {
		t.Errorf("a broken second proposal must make the case invalid: %+v (%v)", row, err)
	}
}

func hasRule(vs []model.Violation, rule string) bool {
	for _, v := range vs {
		if v.Rule == rule {
			return true
		}
	}
	return false
}

func TestMeasureFillsTheRowFromTheBestProposal(t *testing.T) {
	env := testEnv(t)
	c := testCase(rectRoom(5000, 4000), bedroomBrief, 900000)
	out, err := env.Design(Joint, c)
	if err != nil {
		t.Fatal(err)
	}
	row, err := env.Measure(c, Joint, out)
	if err != nil {
		t.Fatal(err)
	}
	best := out.Resp.Proposals[0]
	if !row.Complete || row.Proposals != len(out.Resp.Proposals) || row.Points != best.Points || row.Items != len(best.Items) || row.TotalKZT != best.TotalKZT {
		t.Errorf("row %+v does not match proposal %d points, %d items", row, best.Points, len(best.Items))
	}
	if row.Function != best.Score.Families["function"] || row.StyleValue != best.Score.Families["style_value"] || row.Utility <= 0 || row.Utility > 1 {
		t.Errorf("families or utility: %+v", row)
	}
	if row.Diversity <= 0 || row.Diversity > 1 || row.Structures == 0 || row.Search.Expanded == 0 {
		t.Errorf("diversity %v, structures %d, search %+v", row.Diversity, row.Structures, row.Search)
	}
	if row.Room != "test-room" || row.Method != Joint || row.Level != "1.5" || row.BudgetKZT != 900000 {
		t.Errorf("identity of the row: %+v", row)
	}
}

func TestBestProposalPrefersTheCompleteOne(t *testing.T) {
	incomplete := engine.Proposal{Label: "a", Complete: false}
	complete := engine.Proposal{Label: "b", Complete: true}
	if p, ok := bestProposal([]engine.Proposal{incomplete, complete}); !ok || p.Label != "b" {
		t.Errorf("got %v", p.Label)
	}
	if p, ok := bestProposal([]engine.Proposal{incomplete}); !ok || p.Label != "a" {
		t.Errorf("got %v", p.Label)
	}
	if _, ok := bestProposal(nil); ok {
		t.Error("no proposals, no best")
	}
}

// layoutProposal is a proposal with a bed on a wall and a wardrobe on a wall.
func layoutProposal(bedWall, wardrobeWall int, bed, wardrobe string) engine.Proposal {
	wall := func(i int) model.Attachment { return model.Attachment{Kind: model.AttachWall, Wall: i} }
	return engine.Proposal{Graph: model.Graph{
		Slots: []model.Slot{{ID: "bed", Anchor: true}, {ID: "wardrobe"}},
		Nodes: []model.Node{
			{ID: "bed/0", Slot: "bed", Product: bed, Attach: wall(bedWall)},
			{ID: "wardrobe/0", Slot: "wardrobe", Product: wardrobe, Attach: wall(wardrobeWall)},
		},
	}}
}

func TestDiversityIsTheMeanPairwiseDistance(t *testing.T) {
	family := func(id string) string { return id }
	a := layoutProposal(0, 1, "b1", "w1")
	b := layoutProposal(1, 1, "b1", "w2")
	c := layoutProposal(0, 1, "b1", "w1")
	// The anchor wall differs: 0.5. Layouts {bed|wall|0, wardrobe|wall|1} and
	// {bed|wall|1, wardrobe|wall|1} share 1 of 3 keys: 0.3 * 2/3. Families
	// {b1, w1} and {b1, w2} share 1 of 3: 0.2 * 2/3.
	ab := 0.5 + 0.3*2.0/3 + 0.2*2.0/3
	if got := engine.Distance(a, b, family); math.Abs(got-ab) > 1e-12 {
		t.Fatalf("Distance(a, b) = %v, want %v", got, ab)
	}
	if got := engine.Distance(a, c, family); got != 0 {
		t.Errorf("identical layouts are %v apart", got)
	}
	if got, want := Diversity([]engine.Proposal{a, b, c}, family), 2*ab/3; math.Abs(got-want) > 1e-12 {
		t.Errorf("Diversity of three = %v, want %v", got, want)
	}
	if Diversity([]engine.Proposal{a}, family) != 0 || Diversity(nil, family) != 0 {
		t.Error("fewer than two proposals give 0")
	}
}
