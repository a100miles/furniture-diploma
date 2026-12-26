package engine

import (
	"fmt"
	"strings"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/attach"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/score"
)

// labelDesigner is a designer for a 4000 x 3500 mm room (14 m2) and nothing else.
func labelDesigner() *designer { return &designer{room: testRoom(4000, 3500)} }

// fakeDesign has n nodes of the given role and width, each w x 500 mm.
func fakeDesign(total int, nodes ...model.Node) design {
	return design{graph: model.Graph{Nodes: nodes}, totalKZT: total}
}

func box(role string, w, d int) model.Node {
	return model.Node{ID: fmt.Sprintf("%s-%d-%d", role, w, d), Role: role, DimsMM: [3]int{w, d, 1000}}
}

func TestLabels(t *testing.T) {
	d := labelDesigner()
	best := fakeDesign(1000000, box("bed", 1600, 2000), box("wardrobe", 1000, 600))
	cases := []struct {
		name  string
		other design
		want  string
	}{
		{"more open floor", fakeDesign(1000000, box("bed", 1400, 1800), box("wardrobe", 1000, 600)), "More open floor"},
		{"cheaper", fakeDesign(880000, box("bed", 1600, 2000), box("wardrobe", 1000, 600)), "Saves 120 000 KZT"},
		{"rounded to thousands", fakeDesign(949600, box("bed", 1600, 2000), box("wardrobe", 1000, 600)), "Saves 50 000 KZT"},
		{"more furniture", fakeDesign(1000000, box("bed", 1600, 2000), box("wardrobe", 1000, 600), box("desk", 100, 100)), "More furniture"},
		{"more storage", fakeDesign(1000000, box("bed", 1600, 2000), box("wardrobe", 1300, 600)), "More storage"},
		{"nothing", fakeDesign(990000, box("bed", 1600, 2000), box("wardrobe", 1000, 600)), "Alternative layout"},
	}
	for _, c := range cases {
		if got := d.labelOf(best, c.other, 1); got != c.want {
			t.Errorf("%s: label %q, want %q", c.name, got, c.want)
		}
	}
	if got := d.labelOf(best, best, 0); got != "Best overall" {
		t.Errorf("first label %q", got)
	}
}

func TestLabelPicksLargestRelativeGain(t *testing.T) {
	d := labelDesigner()
	best := fakeDesign(1000000, box("bed", 1600, 2000), box("wardrobe", 1000, 600))
	// 10 % cheaper and 30 % more storage: storage wins.
	other := fakeDesign(900000, box("bed", 1600, 2000), box("wardrobe", 1300, 600))
	if got := d.labelOf(best, other, 1); got != "More storage" {
		t.Errorf("label %q", got)
	}
	// 40 % cheaper and 30 % more storage: the price wins.
	other.totalKZT = 600000
	if got := d.labelOf(best, other, 1); got != "Saves 400 000 KZT" {
		t.Errorf("label %q", got)
	}
}

func TestMoney(t *testing.T) {
	for in, want := range map[int]string{0: "0", 999: "999", 1000: "1 000", 1234567: "1 234 567", -45000: "-45 000"} {
		if got := Money(in); got != want {
			t.Errorf("Money(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestFactsCarryMeasuredNumbers(t *testing.T) {
	req := testRequest("bedroom")
	resp := mustDesign(t, req)
	p := resp.Proposals[0]
	byNode := map[string][]Fact{}
	for _, f := range p.Facts {
		byNode[f.Node] = append(byNode[f.Node], f)
	}
	for _, it := range p.Items {
		var text string
		for _, f := range byNode[it.Node] {
			if f.Kind == FactProduct {
				text = f.Text
			}
		}
		share := fmt.Sprintf("%.1f%% of the budget", 100*float64(it.PriceKZT)/float64(req.Brief.BudgetKZT))
		for _, part := range []string{it.Name, Money(it.PriceKZT) + " KZT", sizeCM(it.DimsMM) + " cm", share} {
			if !strings.Contains(text, part) {
				t.Errorf("product fact of %s lacks %q: %q", it.Node, part, text)
			}
		}
		if len(byNode[it.Node]) < 2 {
			t.Errorf("%s has no placement fact", it.Node)
		}
	}
	var budget, scores, skipped int
	for _, f := range p.Facts {
		switch f.Kind {
		case FactBudget:
			budget++
			want := fmt.Sprintf("Total %s KZT of the %s KZT budget, %s KZT left.", Money(p.TotalKZT), Money(req.Brief.BudgetKZT), Money(req.Brief.BudgetKZT-p.TotalKZT))
			if f.Text != want {
				t.Errorf("budget fact %q, want %q", f.Text, want)
			}
		case FactScore:
			scores++
		case FactSkipped:
			skipped++
		}
	}
	applicable := 0
	for _, term := range p.Score.Terms {
		if term.Applicable {
			applicable++
		}
	}
	optionalEmpty := 0
	for _, s := range p.Graph.Slots {
		if !s.Required && countNodes(p.Graph, s.ID) == 0 {
			optionalEmpty++
		}
	}
	if budget != 1 || scores != applicable || skipped != optionalEmpty {
		t.Errorf("fact counts: budget %d, score %d (want %d), skipped %d (want %d)", budget, scores, applicable, skipped, optionalEmpty)
	}
	for _, f := range p.Facts {
		if strings.Contains(f.Text, "—") {
			t.Errorf("em dash in %q", f.Text)
		}
	}
}

func TestPlacementTemplates(t *testing.T) {
	room := testRoom(4000, 3500)
	room, _ = room.Normalize()
	g := model.Graph{Room: room, Nodes: []model.Node{
		{ID: "sofa", Role: "sofa", DimsMM: [3]int{2000, 900, 850}, Attach: model.Attachment{Kind: model.AttachWall, Wall: 0, AnchorMM: 2000, Align: model.AlignCenter, Snap: "wall_center"}},
		{ID: "ward", Role: "wardrobe", DimsMM: [3]int{1000, 600, 2200}, Attach: model.Attachment{Kind: model.AttachWall, Wall: 1, AnchorMM: 3500, Align: model.AlignEnd, Snap: "corner_end"}},
		{ID: "tv", Role: "tv_stand", DimsMM: [3]int{1400, 400, 500}, Attach: model.Attachment{Kind: model.AttachOpposite, Ref: "sofa", Wall: 2}},
		{ID: "ns", Role: "nightstand", DimsMM: [3]int{450, 400, 500}, Attach: model.Attachment{Kind: model.AttachBeside, Ref: "sofa", Side: "left"}},
		{ID: "ct", Role: "coffee_table", DimsMM: [3]int{1000, 600, 450}, Attach: model.Attachment{Kind: model.AttachFrontOf, Ref: "sofa", GapMM: 400}},
		{ID: "ch", Role: "office_chair", DimsMM: [3]int{550, 550, 900}, Attach: model.Attachment{Kind: model.AttachFrontOf, Ref: "ct", Facing: model.FacingRef}},
		{ID: "sh", Role: "shelving", DimsMM: [3]int{800, 350, 1800}, Attach: model.Attachment{Kind: model.AttachWall, Wall: 3, AnchorMM: 700, Align: model.AlignStart, Snap: "lattice"}},
	}}
	if err := attach.Derive(&g); err != nil {
		t.Fatal(err)
	}
	d := &designer{room: room}
	names := nodeNames(g.Nodes)
	want := map[string]string{
		"sofa": "Sofa is centred on the 4.00 m wall 0, opposite the door.",
		"ward": "Wardrobe stands in the corner of wall 1 (3.50 m).",
		"tv":   "TV stand faces the sofa from the opposite wall 2, 2.2 m away.",
		"ns":   "Nightstand stands beside the sofa on its left.",
		"ct":   "Coffee table stands 400 mm in front of the sofa.",
		"ch":   "Office chair faces the coffee table, touching its edge.",
		"sh":   "Shelving stands against wall 3, 700 mm from its first corner.",
	}
	for _, n := range g.Nodes {
		_, text := d.placement(n, g, names)
		if text != want[n.ID] {
			t.Errorf("%s: %q, want %q", n.ID, text, want[n.ID])
		}
	}
}

// fakeScored is a design with a quality, a price and nodes of main roles.
func fakeScored(total float64, price int, x int) design {
	n := model.Node{ID: "bed/0", Role: "bed", Pose: model.Pose{XMM: x}, Slot: "bed"}
	return design{
		graph: model.Graph{Slots: []model.Slot{{ID: "bed", Anchor: true}}, Nodes: []model.Node{n}},
		score: score.Breakdown{Total: total}, totalKZT: price, key: fmt.Sprint(x),
		print: fingerprintOf(model.Graph{Slots: []model.Slot{{ID: "bed", Anchor: true}}, Nodes: []model.Node{n}}, func(s string) string { return s }),
	}
}

func TestSelectionRules(t *testing.T) {
	designs := []design{
		fakeScored(0.80, 500, 1000), // best
		fakeScored(0.79, 400, 1200), // within 300 mm of the best: refused
		fakeScored(0.78, 450, 2000), // qualifies
		fakeScored(0.50, 300, 3000), // too far below the best quality
		fakeScored(0.80, 600, 1000), // same quality, dearer, same place: loses the tie
	}
	got := selectDesigns(designs, 3)
	if len(got) != 2 || got[0].totalKZT != 500 || got[1].totalKZT != 450 {
		t.Fatalf("selected %+v", got)
	}
	if selectDesigns(nil, 3) != nil {
		t.Error("selection from nothing")
	}
}

func TestDistance(t *testing.T) {
	g := func(wall int, product string) fingerprint {
		n := model.Node{ID: "n", Slot: "bed", Product: product, Attach: model.Attachment{Kind: model.AttachWall, Wall: wall}}
		return fingerprintOf(model.Graph{Slots: []model.Slot{{ID: "bed", Anchor: true}}, Nodes: []model.Node{n}}, func(s string) string { return s })
	}
	if d := distance(g(0, "a"), g(0, "a")); d != 0 {
		t.Errorf("identical designs at distance %v", d)
	}
	if d := distance(g(0, "a"), g(1, "b")); d != 1 {
		t.Errorf("fully different designs at distance %v", d)
	}
	if d := distance(g(0, "a"), g(0, "b")); d != 0.2 {
		t.Errorf("different products only: %v", d)
	}
}

func TestLabelsAreNotRepeated(t *testing.T) {
	d := labelDesigner()
	best := fakeDesign(1000000, box("bed", 1600, 2000), box("wardrobe", 1000, 600))
	// 10 % cheaper and 30 % more storage: two advantages to choose from.
	other := fakeDesign(900000, box("bed", 1600, 2000), box("wardrobe", 1300, 600))
	first := d.labelAvoiding(best, other, 1, map[string]bool{})
	second := d.labelAvoiding(best, other, 2, map[string]bool{first: true})
	if first == second {
		t.Errorf("two proposals share the label %q", first)
	}
	// With every advantage and the plain fallback taken, the fallback is numbered.
	all := map[string]bool{labelAlternate: true}
	for _, a := range d.advantages(best, other) {
		all[a.label] = true
	}
	if got := d.labelAvoiding(best, other, 2, all); got != "Alternative layout 3" {
		t.Errorf("got %q", got)
	}
}
