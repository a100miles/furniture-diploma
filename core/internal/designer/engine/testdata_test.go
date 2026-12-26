package engine

import (
	"fmt"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/catalog"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/rules"
	"github.com/a100miles/furniture-diploma/core/internal/designer/scene"
)

// roleOfType is the role of every type used by the synthetic catalogue
// (spec/taxonomy.json).
var roleOfType = map[string]string{
	"bed.double": "bed", "bed.single": "bed", "nightstand.floor": "nightstand",
	"wardrobe.hinged": "wardrobe", "wardrobe.sliding": "wardrobe", "dresser": "dresser",
	"desk.standard": "desk", "office_chair": "office_chair", "tv_stand.floor": "tv_stand",
	"sofa.straight": "sofa", "coffee_table": "coffee_table", "armchair": "armchair",
	"shelving.open": "shelving", "cabinet.display": "shelving",
}

// testProduct builds a catalogue entry of the given type. Every product is its
// own family unless family says otherwise, and has a colour so that
// coherence can be computed.
func testProduct(typ, name string, w, d, h, price int, family, colour string) model.Product {
	id := fmt.Sprintf("test-%s-%d", typ, price)
	if family == "" {
		family = id
	}
	return model.Product{
		ID: id, Store: "test", ExternalID: id, Name: name, URL: "https://example.test/" + id,
		Category: "furniture", SourceCategory: "furniture", Type: typ, Role: roleOfType[typ],
		DimsMM: [3]int{w, d, h}, PriceKZT: price, ColorHex: colour, FamilyID: family,
		Shape: model.Shape{Kind: model.ShapeRect},
	}
}

// testProducts is a small catalogue with a few sizes and prices per role.
func testProducts() []model.Product {
	return []model.Product{
		testProduct("bed.double", "Bed Oslo 140", 1600, 2100, 1000, 180000, "", "#d8c8b0"),
		testProduct("bed.double", "Bed Oslo 160", 1800, 2100, 1000, 250000, "", "#d8c8b0"),
		testProduct("bed.single", "Bed Solo 90", 1000, 2000, 900, 90000, "", "#d8c8b0"),
		testProduct("nightstand.floor", "Nightstand Mini", 450, 400, 500, 25000, "", "#d8c8b0"),
		testProduct("nightstand.floor", "Nightstand Wide", 500, 400, 550, 35000, "", "#c8b8a0"),
		testProduct("wardrobe.hinged", "Wardrobe Nord 100", 1000, 550, 2200, 150000, "", "#e8e8e8"),
		testProduct("wardrobe.hinged", "Wardrobe Nord 160", 1600, 600, 2200, 230000, "", "#e8e8e8"),
		testProduct("wardrobe.sliding", "Wardrobe Slide 180", 1800, 600, 2300, 260000, "", "#e8e8e8"),
		testProduct("dresser", "Dresser Home", 1000, 450, 850, 90000, "", "#d8c8b0"),
		testProduct("desk.standard", "Desk Work 120", 1200, 600, 750, 70000, "", "#c8b8a0"),
		testProduct("desk.standard", "Desk Work 140", 1400, 700, 750, 95000, "", "#c8b8a0"),
		testProduct("office_chair", "Chair Task", 550, 550, 900, 40000, "", "#303030"),
		testProduct("office_chair", "Chair Boss", 600, 600, 950, 60000, "", "#303030"),
		testProduct("tv_stand.floor", "TV Unit 140", 1400, 400, 500, 60000, "", "#d8c8b0"),
		testProduct("tv_stand.floor", "TV Unit 180", 1800, 400, 550, 85000, "", "#d8c8b0"),
		testProduct("sofa.straight", "Sofa Cloud 200", 2000, 900, 850, 220000, "", "#a0a8b0"),
		testProduct("sofa.straight", "Sofa Cloud 220", 2200, 950, 850, 300000, "", "#a0a8b0"),
		testProduct("coffee_table", "Coffee Table Round", 1000, 600, 450, 40000, "", "#d8c8b0"),
		testProduct("armchair", "Armchair Cosy", 800, 800, 850, 90000, "", "#a0a8b0"),
		testProduct("shelving.open", "Shelf Tall", 800, 350, 1800, 45000, "", "#d8c8b0"),
		testProduct("cabinet.display", "Display Case", 900, 400, 1900, 80000, "", "#d8c8b0"),
	}
}

func testSource() catalog.Source { return catalog.NewFileSource(testProducts()) }

func testKB(t testing.TB) *kb.KB {
	t.Helper()
	k, err := kb.Default()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// testRoom is a rectangle with an inward door on wall 2 and a window on wall 0.
func testRoom(w, l int) model.Room {
	return model.Room{
		Polygon:  []model.Vec{{X: 0, Z: 0}, {X: w, Z: 0}, {X: w, Z: l}, {X: 0, Z: l}},
		HeightMM: 2700,
		Openings: []model.Opening{
			{Kind: model.OpeningDoor, Wall: 2, OffsetMM: 600, WidthMM: 900, Opens: "in"},
			{Kind: model.OpeningWindow, Wall: 0, OffsetMM: w / 2, WidthMM: 1400, SillMM: 850},
		},
	}
}

// testRequest is the request of one purpose in a room that suits it.
func testRequest(purpose string) Request {
	switch purpose {
	case "living_room":
		return Request{Room: testRoom(5500, 4500), Brief: model.Brief{Purpose: purpose, Occupants: 3, Activities: []string{"tv"}, BudgetKZT: 1500000}}
	case "office":
		return Request{Room: testRoom(4200, 3200), Brief: model.Brief{Purpose: purpose, Occupants: 1, BudgetKZT: 700000}}
	}
	return Request{Room: testRoom(4200, 3600), Brief: model.Brief{Purpose: purpose, Occupants: 2, Activities: []string{"work"}, BudgetKZT: 1000000}}
}

func mustDesign(t testing.TB, req Request) Response {
	t.Helper()
	resp, err := Design(req, testKB(t), testSource())
	if err != nil {
		t.Fatalf("Design: %v", err)
	}
	return resp
}

// violationsOf validates a proposal with its own conversion to bodies, not
// through the engine's code: profile per node, real prices, the budget.
func violationsOf(t testing.TB, k *kb.KB, p Proposal, budget int) []model.Violation {
	t.Helper()
	price := map[string]int{}
	for _, it := range p.Items {
		price[it.Node] = it.PriceKZT
	}
	in := model.ValidationInput{Room: p.Graph.Room, BudgetKZT: &budget}
	for _, n := range p.Graph.Nodes {
		prof, err := scene.Profile(k, n.Types)
		if err != nil {
			t.Fatalf("node %s: %v", n.ID, err)
		}
		b := scene.Body(n, prof)
		b.PriceKZT = price[n.ID]
		in.Bodies = append(in.Bodies, b)
	}
	return rules.Validate(in)
}
