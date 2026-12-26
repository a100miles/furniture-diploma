package catalog

import (
	"math"
	"math/rand"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

func shortlist(t *testing.T, products []model.Product, req Request) map[string][]model.Candidate {
	t.Helper()
	out, err := NewFileSource(products).Shortlist(req)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestHardFilters(t *testing.T) {
	ok := product("ok", "sofa", 2000, 900, 100000)
	wrongRole := product("wrong-role", "bed", 2000, 900, 100000)
	wrongType := product("wrong-type", "sofa", 2000, 900, 100000)
	wrongType.Type = "sofa.other"
	review := product("review", "sofa", 2000, 900, 100000)
	review.Flags = []string{"needs_review"}
	free := product("free", "sofa", 2000, 900, 0)
	noRole := product("no-role", "", 2000, 900, 100000)
	tooLong := product("too-long", "sofa", 4200, 900, 100000)
	tooDeep := product("too-deep", "sofa", 3200, 3400, 100000)
	rotated := product("rotated", "sofa", 900, 3900, 100000) // 3900 <= 4000 long side
	tooPricey := product("too-pricey", "sofa", 2000, 900, 700000)

	req := Request{
		Room:  rectRoom(4000, 3000),
		Brief: model.Brief{BudgetKZT: 600000},
		Slots: []model.Slot{{ID: "sofa", Role: "sofa", Types: []string{"sofa.t"}, Required: true, CountMin: 1, CountMax: 1}},
	}
	got := ids(shortlist(t, []model.Product{ok, wrongRole, wrongType, review, free, noRole, tooLong, tooDeep, rotated, tooPricey}, req)["sofa"])
	slices.Sort(got)
	if want := []string{"ok", "rotated"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestEmptyTypesMeansAnyTypeOfRole(t *testing.T) {
	a, b := product("a", "sofa", 2000, 900, 1000), product("b", "sofa", 2000, 900, 2000)
	b.Type = "sofa.other"
	req := Request{Room: rectRoom(5000, 5000), Slots: []model.Slot{{ID: "s", Role: "sofa"}}}
	if got := shortlist(t, []model.Product{a, b}, req)["s"]; len(got) != 2 {
		t.Errorf("got %d candidates, want 2", len(got))
	}
}

func TestMissingRequiredSlotGivesEmptyListNotError(t *testing.T) {
	req := Request{
		Room:  rectRoom(5000, 5000),
		Brief: model.Brief{BudgetKZT: 100000},
		Slots: []model.Slot{
			{ID: "sofa", Role: "sofa", Required: true, CountMin: 1},
			{ID: "bed", Role: "bed", Required: true, CountMin: 1},
		},
	}
	out := shortlist(t, []model.Product{product("s1", "sofa", 2000, 900, 90000)}, req)
	if len(out["bed"]) != 0 {
		t.Errorf("bed: got %d candidates", len(out["bed"]))
	}
	if len(out["sofa"]) != 1 {
		t.Errorf("a slot without products must not starve the others, got %d sofas", len(out["sofa"]))
	}
}

func TestDuplicateSlotIDIsAnError(t *testing.T) {
	req := Request{Slots: []model.Slot{{ID: "x", Role: "sofa"}, {ID: "x", Role: "bed"}}}
	if _, err := NewFileSource(nil).Shortlist(req); err == nil {
		t.Error("want error")
	}
}

// TestBudgetBoundIsAdmissible checks on random small catalogues that every
// product that is part of some affordable complete set survives the filter.
func TestBudgetBoundIsAdmissible(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	roles := []string{"sofa", "bed", "desk"}
	for trial := 0; trial < 300; trial++ {
		var products []model.Product
		var slots []model.Slot
		for i, role := range roles {
			products = append(products, randomProducts(rng, role, 1+rng.Intn(4))...)
			slots = append(slots, model.Slot{ID: role, Role: role, Required: i < 2 || rng.Intn(2) == 0, CountMin: 1 + rng.Intn(2)})
		}
		budget := 1000 * (50 + rng.Intn(500))
		req := Request{Room: rectRoom(6000, 6000), Brief: model.Brief{BudgetKZT: budget}, Slots: slots, PerSlot: 1000}
		out := shortlist(t, products, req)

		for _, id := range affordableMembers(products, slots, budget) {
			slot := id[:strings.Index(id, "-")]
			if !slices.Contains(ids(out[slot]), id) {
				t.Fatalf("trial %d: %s is in an affordable set (budget %d) but was filtered", trial, id, budget)
			}
		}
	}
}

// affordableMembers lists the products that belong to some complete set
// (one product per required slot, price times CountMin) within the budget.
// A product of an optional slot belongs to a set when the required slots
// can still be completed beside it.
func affordableMembers(products []model.Product, slots []model.Slot, budget int) []string {
	byRole := map[string][]model.Product{}
	for _, p := range products {
		byRole[p.Role] = append(byRole[p.Role], p)
	}
	var required []model.Slot
	for _, s := range slots {
		if s.Required {
			required = append(required, s)
		}
	}
	cheapestRest := func(skip string) int {
		total := 0
		for _, s := range required {
			if s.ID == skip {
				continue
			}
			m := slices.MinFunc(byRole[s.Role], func(a, b model.Product) int { return a.PriceKZT - b.PriceKZT })
			total += m.PriceKZT * s.CountMin
		}
		return total
	}
	var out []string
	for _, s := range slots {
		for _, p := range byRole[s.Role] {
			cost := p.PriceKZT
			if s.Required {
				cost *= s.CountMin
			}
			if cost+cheapestRest(s.ID) <= budget {
				out = append(out, p.ID)
			}
		}
	}
	return out
}

func TestFamilyCollapseKeepsBestOfFamily(t *testing.T) {
	cheap := product("a-cheap", "sofa", 2000, 900, 100000)
	dear := product("b-dear", "sofa", 2000, 900, 300000)
	twin := product("a-twin", "sofa", 2000, 900, 100000)
	other := product("other", "sofa", 2000, 900, 200000)
	for _, p := range []*model.Product{&cheap, &dear, &twin} {
		p.FamilyID = "shared"
	}
	req := Request{Room: rectRoom(5000, 5000), Slots: []model.Slot{{ID: "s", Role: "sofa"}}}
	got := ids(shortlist(t, []model.Product{twin, cheap, dear, other}, req)["s"])
	// Highest unary (dearest) wins its family.
	if want := []string{"b-dear", "other"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	// Equal price percentile: cheaper wins, then smaller id. Same price and
	// same role percentile give equal unary, so the smaller id decides.
	got = ids(shortlist(t, []model.Product{twin, cheap}, req)["s"])
	if want := []string{"a-cheap"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestUnaryRisesWithPricePercentileAndStaysInRange(t *testing.T) {
	var products []model.Product
	for i := 0; i < 11; i++ {
		products = append(products, product(string(rune('a'+i)), "sofa", 2000, 900, 1000*(i+1)))
	}
	req := Request{Room: rectRoom(5000, 5000), Slots: []model.Slot{{ID: "s", Role: "sofa"}}}
	got := shortlist(t, products, req)["s"]
	if got[0].Unary != 0.7 || got[len(got)-1].Unary != 0.3 {
		t.Errorf("unary range = [%v, %v], want [0.3, 0.7]", got[len(got)-1].Unary, got[0].Unary)
	}
	if !sort.SliceIsSorted(got, func(i, j int) bool { return before(got[i], got[j]) }) {
		t.Error("shortlist not in canonical order")
	}
	for i := 1; i < len(got); i++ {
		if got[i].Unary > got[i-1].Unary {
			t.Error("unary must not increase down the list")
		}
	}
}

func TestStratifyKeepsCheapestAndSmallest(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	products := randomProducts(rng, "sofa", 80)
	req := Request{Room: rectRoom(6000, 6000), Slots: []model.Slot{{ID: "s", Role: "sofa"}}, PerSlot: 6}
	got := shortlist(t, products, req)["s"]
	if len(got) != 6 {
		t.Fatalf("got %d candidates, want 6", len(got))
	}
	minPrice, minArea := products[0].PriceKZT, products[0].DimsMM[0]*products[0].DimsMM[1]
	for _, p := range products {
		minPrice = min(minPrice, p.PriceKZT)
		minArea = min(minArea, p.DimsMM[0]*p.DimsMM[1])
	}
	var hasCheapest, hasSmallest bool
	for _, c := range got {
		hasCheapest = hasCheapest || c.Product.PriceKZT == minPrice
		hasSmallest = hasSmallest || c.Product.DimsMM[0]*c.Product.DimsMM[1] == minArea
	}
	if !hasCheapest || !hasSmallest {
		t.Errorf("cheapest kept: %v, smallest kept: %v, in %v", hasCheapest, hasSmallest, ids(got))
	}
}

func TestStratifySpreadsOverWidthAndPrice(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	products := randomProducts(rng, "sofa", 90)
	req := Request{Room: rectRoom(6000, 6000), Slots: []model.Slot{{ID: "s", Role: "sofa"}}, PerSlot: 18}
	got := shortlist(t, products, req)["s"]
	sorted := slices.Clone(products)
	slices.SortFunc(sorted, func(a, b model.Product) int { return a.DimsMM[0] - b.DimsMM[0] })
	narrow, wide := sorted[29].DimsMM[0], sorted[60].DimsMM[0]
	var nNarrow, nWide int
	for _, c := range got {
		if c.Product.DimsMM[0] <= narrow {
			nNarrow++
		}
		if c.Product.DimsMM[0] >= wide {
			nWide++
		}
	}
	if nNarrow == 0 || nWide == 0 {
		t.Errorf("shortlist is not spread over widths: %d narrow, %d wide", nNarrow, nWide)
	}
}

func TestShortlistIsDeterministic(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	products := randomProducts(rng, "sofa", 100)
	req := Request{Room: rectRoom(6000, 6000), Slots: []model.Slot{{ID: "s", Role: "sofa"}}, PerSlot: 20}
	a, b := shortlist(t, products, req), shortlist(t, products, req)
	if !reflect.DeepEqual(a, b) {
		t.Error("two runs differ")
	}
}

func TestDefaultPerSlot(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	products := randomProducts(rng, "sofa", 200)
	req := Request{Room: rectRoom(6000, 6000), Slots: []model.Slot{{ID: "s", Role: "sofa"}}}
	if got := len(shortlist(t, products, req)["s"]); got != DefaultPerSlot {
		t.Errorf("got %d, want %d", got, DefaultPerSlot)
	}
}

func TestColourAttr(t *testing.T) {
	if colourAttr("") != nil || colourAttr("red") != nil || colourAttr("#zzzzzz") != nil {
		t.Error("missing or malformed colour must give nil")
	}
	cos := func(x, y string) float64 {
		a, b := colourAttr(x), colourAttr(y)
		var dot, na, nb float64
		for i := range a {
			dot += float64(a[i]) * float64(b[i])
			na += float64(a[i]) * float64(a[i])
			nb += float64(b[i]) * float64(b[i])
		}
		return dot / math.Sqrt(na*nb)
	}
	if len(colourAttr("#ffffff")) != len(colourAnchors) {
		t.Errorf("one component per anchor expected")
	}
	// Similarity must fall with distance in colour space: a colour matches
	// itself, white is closer to light grey than to graphite, and far from black.
	white, lightGrey, graphite, black, red := "#f2f2f0", "#c8c8c8", "#474a4f", "#000000", "#a8322d"
	if c := cos(white, white); c < 0.999 {
		t.Errorf("white vs white = %.3f", c)
	}
	if !(cos(white, lightGrey) > cos(white, graphite) && cos(white, graphite) > cos(white, black)) {
		t.Errorf("neutral ramp not ordered: %.3f %.3f %.3f", cos(white, lightGrey), cos(white, graphite), cos(white, black))
	}
	if c := cos(white, black); c > 0.2 {
		t.Errorf("white vs black = %.3f, want a clash", c)
	}
	if c := cos(white, red); c > 0.5 {
		t.Errorf("white vs red = %.3f, want low", c)
	}
}

func TestCandidateAttrFromColour(t *testing.T) {
	coloured := product("c", "sofa", 2000, 900, 1000)
	coloured.ColorHex = "#336699"
	plain := product("p", "sofa", 2000, 900, 2000)
	req := Request{Room: rectRoom(5000, 5000), Slots: []model.Slot{{ID: "s", Role: "sofa"}}}
	for _, c := range shortlist(t, []model.Product{coloured, plain}, req)["s"] {
		if (c.Product.ID == "c") != (c.Attr != nil) {
			t.Errorf("%s: attr = %v", c.Product.ID, c.Attr)
		}
	}
}

func TestTasteSourceRanksByTasteAndOffersOnlyRatedProducts(t *testing.T) {
	products := []model.Product{
		product("dear", "sofa", 2000, 900, 300000),
		product("nice", "sofa", 2000, 900, 100000),
		product("unrated", "sofa", 2000, 900, 200000),
	}
	src, err := NewTasteSource(products, map[string]float64{"dear": 0.2, "nice": 0.9})
	if err != nil {
		t.Fatal(err)
	}
	out, err := src.Shortlist(Request{Room: rectRoom(4000, 3000), Slots: []model.Slot{{ID: "sofa", Role: "sofa"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := ids(out["sofa"]), []string{"nice", "dear"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := out["sofa"][0].Unary; got != 0.9 {
		t.Errorf("unary = %v, want the taste score 0.9", got)
	}
	for _, bad := range []float64{-0.1, 1.1, math.NaN()} {
		if _, err := NewTasteSource(products, map[string]float64{"nice": bad}); err == nil {
			t.Errorf("score %v was accepted", bad)
		}
	}
}
