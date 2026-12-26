package solve

import (
	"fmt"
	"os"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/catalog"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/program"
)

// realCatalogPath is the enriched catalogue of the repository, relative to
// this package. Tests that need it skip when it is absent.
const realCatalogPath = "../../../../pipeline/data/mebel_kz.enriched.json"

// productSpec is a synthetic product line: a type with the sizes it comes in.
type productSpec struct {
	typ, role string
	widths    []int
	depths    []int
	height    int
	basePrice int // price of the smallest product, KZT
}

var syntheticLines = []productSpec{
	{"bed.double", "bed", []int{1400, 1600, 1800, 2000}, []int{2000, 2100, 2200}, 900, 90000},
	{"bed.single", "bed", []int{900, 1000, 1200}, []int{2000, 2100}, 900, 60000},
	{"nightstand.floor", "nightstand", []int{400, 500, 600}, []int{350, 400, 450}, 500, 12000},
	{"wardrobe.hinged", "wardrobe", []int{900, 1200, 1500, 1800, 2200, 2400}, []int{500, 600, 650}, 2200, 70000},
	{"wardrobe.sliding", "wardrobe", []int{1200, 1600, 2000, 2400}, []int{600}, 2200, 90000},
	{"dresser", "dresser", []int{800, 1000, 1200, 1400}, []int{400, 450, 500}, 850, 45000},
	{"desk.standard", "desk", []int{1000, 1200, 1400, 1600}, []int{600, 700, 800}, 750, 30000},
	{"office_chair", "office_chair", []int{500, 560, 650}, []int{500, 560, 650}, 950, 20000},
	{"sofa.straight", "sofa", []int{1600, 1900, 2200, 2400}, []int{850, 950, 1050}, 850, 110000},
	{"coffee_table", "coffee_table", []int{600, 900, 1200}, []int{500, 600, 700}, 400, 15000},
	{"tv_stand.floor", "tv_stand", []int{1000, 1400, 1800}, []int{350, 400, 450}, 500, 25000},
	{"armchair", "armchair", []int{700, 800, 900}, []int{750, 850, 900}, 800, 40000},
	{"shelving.open", "shelving", []int{600, 800, 1000}, []int{300, 350, 400}, 1800, 18000},
	{"sofa.office", "sofa", []int{1400, 1700, 2000}, []int{800, 900}, 800, 80000},
}

// syntheticProducts is a deterministic catalogue with a spread of sizes and
// prices per type, so BuildEnvelopes yields several envelopes per slot.
func syntheticProducts() []model.Product {
	var out []model.Product
	for _, l := range syntheticLines {
		i := 0
		for wi, w := range l.widths {
			for di, d := range l.depths {
				id := fmt.Sprintf("syn-%s-%d", l.typ, i)
				out = append(out, model.Product{
					ID: id, Store: "syn", ExternalID: id, Name: id, Type: l.typ, Role: l.role,
					DimsMM: [3]int{w, d, l.height}, PriceKZT: l.basePrice * (10 + 3*wi + di) / 10,
					FamilyID: "fam-" + id, Shape: model.Shape{Kind: model.ShapeRect},
				})
				i++
			}
		}
	}
	return out
}

// realisticInput builds a search input the way the engine does: program,
// shortlist and at most five envelopes per slot.
func realisticInput(tb testing.TB, products []model.Product, room model.Room, brief model.Brief) Input {
	tb.Helper()
	k := testKB(tb)
	slots, err := program.Synthesize(k, room, brief)
	if err != nil {
		tb.Fatal(err)
	}
	lists, err := catalog.NewFileSource(products).Shortlist(catalog.Request{Room: room, Brief: brief, Slots: slots})
	if err != nil {
		tb.Fatal(err)
	}
	envs := map[string][]model.Envelope{}
	for _, s := range slots {
		envs[s.ID] = catalog.BuildEnvelopes(s, lists[s.ID], 5)
	}
	return Input{Room: room, Brief: brief, Slots: slots, Envelopes: envs, KB: k, Score: testScore}
}

func bedroomRoom() model.Room {
	r := rectRoom(4000, 3500)
	r.Openings = []model.Opening{door(2, 600, 900), window(0, 2000, 1400, 850)}
	return r
}

func loadRealProducts(tb testing.TB) []model.Product {
	tb.Helper()
	if _, err := os.Stat(realCatalogPath); err != nil {
		tb.Skip("real catalogue not available: " + realCatalogPath)
	}
	products, err := catalog.LoadProducts(realCatalogPath)
	if err != nil {
		tb.Fatal(err)
	}
	return products
}

func BenchmarkSearchBedroom(b *testing.B) {
	in := realisticInput(b, syntheticProducts(), bedroomRoom(), model.Brief{Purpose: "bedroom", Occupants: 2, BudgetKZT: 900000})
	calls := 0
	score := in.Score
	in.Score = func(g *model.Graph) float64 { calls++; return score(g) }
	b.ResetTimer()
	var res Result
	for range b.N {
		calls = 0
		var err error
		if res, err = Search(in, Options{}); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(calls), "score-calls")
	b.ReportMetric(float64(len(res.Structures)), "structures")
	b.Logf("stats %+v, %d structures, %d score calls per search", res.Stats, len(res.Structures), calls)
}

func BenchmarkSearchLShapedBedroom(b *testing.B) {
	in := realisticInput(b, syntheticProducts(), lShapedRoom(), model.Brief{Purpose: "bedroom", Occupants: 2, BudgetKZT: 900000})
	b.ResetTimer()
	var res Result
	for range b.N {
		var err error
		if res, err = Search(in, Options{}); err != nil {
			b.Fatal(err)
		}
	}
	b.Logf("stats %+v, %d structures, %d slots", res.Stats, len(res.Structures), len(in.Slots))
}
