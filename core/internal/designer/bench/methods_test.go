package bench

import (
	"slices"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/catalog"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// bedroomBrief is a brief with several optional slots of different utility:
// the nightstands (0.35), the desk (0.8), its chair (0.5), the TV stand
// (0.45), an armchair (0.25), a dresser (0.4) and shelving (0.2).
var bedroomBrief = Brief{Purpose: "bedroom", Occupants: 2, Activities: []string{"sleep", "work", "tv"}}

func bundleOf(t *testing.T, env *Env, c Case) ([]model.Slot, []entry) {
	t.Helper()
	slots, lists, err := env.shortlist(c.Room.Room, c.Request().Brief)
	if err != nil {
		t.Fatal(err)
	}
	return slots, entries(slots, lists)
}

func TestBundleSourceReturnsExactlyOneProductPerKeptSlot(t *testing.T) {
	env := testEnv(t)
	c := testCase(rectRoom(5000, 4000), bedroomBrief, 900000)
	slots, es := bundleOf(t, env, c)
	for _, m := range []Method{SeqQuality, SeqCheapest} {
		var b Bundle
		if m == SeqQuality {
			b = qualityBundle(es, c.Budget)
		} else {
			b = cheapestBundle(es, c.Budget)
		}
		got, err := bundleSource{pick: b.Pick}.Shortlist(catalog.Request{Slots: slots})
		if err != nil {
			t.Fatal(err)
		}
		kept := 0
		for _, s := range slots {
			pick, in := b.Pick[s.ID]
			switch {
			case in && (len(got[s.ID]) != 1 || got[s.ID][0].Product.ID != pick.Product.ID):
				t.Errorf("%s: slot %s returns %d candidates, want exactly %s", m, s.ID, len(got[s.ID]), pick.Product.ID)
			case !in && len(got[s.ID]) != 0:
				t.Errorf("%s: dropped slot %s returns %d candidates", m, s.ID, len(got[s.ID]))
			}
			if in {
				kept++
			}
		}
		if kept == 0 || kept+len(b.Dropped) > len(slots) {
			t.Errorf("%s: %d kept and %d dropped of %d slots", m, kept, len(b.Dropped), len(slots))
		}
	}
}

func TestSequentialRunUsesOnlyTheBundle(t *testing.T) {
	env := testEnv(t)
	c := testCase(rectRoom(5000, 4000), bedroomBrief, 900000)
	for _, m := range []Method{SeqQuality, SeqCheapest} {
		out, err := env.Design(m, c)
		if err != nil {
			t.Fatal(err)
		}
		if out.Bundle == nil || len(out.Resp.Proposals) == 0 {
			t.Fatalf("%s: bundle %v, %d proposals", m, out.Bundle, len(out.Resp.Proposals))
		}
		for _, p := range out.Resp.Proposals {
			for _, n := range p.Graph.Nodes {
				if want := out.Bundle.Pick[n.Slot].Product.ID; n.Product != want {
					t.Errorf("%s: node %s has product %s, the bundle has %s", m, n.ID, n.Product, want)
				}
			}
		}
	}
}

func TestQualityBundleNeverExceedsTheBudget(t *testing.T) {
	env := testEnv(t)
	c := testCase(rectRoom(5000, 4000), bedroomBrief, 0)
	_, es := bundleOf(t, env, c)
	feasible := 0
	for budget := 100000; budget <= 1500000; budget += 7000 {
		b := qualityBundle(es, budget)
		if !b.Feasible {
			if len(b.Pick) != 0 {
				t.Errorf("budget %d: an infeasible bundle has products", budget)
			}
			continue
		}
		feasible++
		total := 0
		for _, e := range es {
			if p, ok := b.Pick[e.slot.ID]; ok {
				total += p.Product.PriceKZT * e.count
			}
		}
		if total != b.TotalKZT || total > budget {
			t.Errorf("budget %d: bundle costs %d (reported %d)", budget, total, b.TotalKZT)
		}
	}
	if feasible == 0 {
		t.Fatal("no budget was feasible")
	}
}

func TestOptionalSlotsAreDroppedInAscendingUtility(t *testing.T) {
	env := testEnv(t)
	c := testCase(rectRoom(5000, 4000), bedroomBrief, 0)
	_, es := bundleOf(t, env, c)
	utility := map[string]float64{}
	for _, e := range es {
		utility[e.slot.ID] = e.slot.Utility
	}
	maxDropped := 0
	for budget := 250000; budget <= 1500000; budget += 5000 {
		b := qualityBundle(es, budget)
		if !b.Feasible {
			continue
		}
		maxDropped = max(maxDropped, len(b.Dropped))
		if !slices.IsSortedFunc(b.Dropped, func(a, c string) int { return compareFloat(utility[a], utility[c]) }) {
			t.Errorf("budget %d: dropped %v is not in ascending utility", budget, b.Dropped)
		}
		for _, d := range b.Dropped {
			for id := range b.Pick {
				if utility[id] < utility[d] && !isRequired(es, id) {
					t.Errorf("budget %d: %s (utility %.2f) was dropped while %s (%.2f) was kept", budget, d, utility[d], id, utility[id])
				}
			}
		}
	}
	if maxDropped < 3 {
		t.Errorf("the sweep dropped at most %d slots; it should exercise the dropping", maxDropped)
	}
}

func compareFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func isRequired(es []entry, id string) bool {
	for _, e := range es {
		if e.slot.ID == id {
			return e.slot.Required
		}
	}
	return false
}

func TestCheapestBundleTakesTheCheapestProductPerSlot(t *testing.T) {
	env := testEnv(t)
	c := testCase(rectRoom(5000, 4000), bedroomBrief, 0)
	_, es := bundleOf(t, env, c)
	b := cheapestBundle(es, 10_000_000)
	if !b.Feasible || len(b.Dropped) != 0 || len(b.Pick) != len(es) {
		t.Fatalf("with a huge budget nothing is dropped: %+v", b)
	}
	total := 0
	for _, e := range es {
		cheapest := slices.MinFunc(e.cands, func(a, c model.Candidate) int { return a.Product.PriceKZT - c.Product.PriceKZT })
		if got := b.Pick[e.slot.ID]; got.Product.PriceKZT != cheapest.Product.PriceKZT {
			t.Errorf("slot %s: %d KZT, the cheapest is %d", e.slot.ID, got.Product.PriceKZT, cheapest.Product.PriceKZT)
		}
		total += b.Pick[e.slot.ID].Product.PriceKZT * e.count
	}
	if total != b.TotalKZT {
		t.Errorf("total %d, reported %d", total, b.TotalKZT)
	}

	// A budget just under the total drops the optional slot of lowest utility.
	tight := cheapestBundle(es, total-1)
	if !tight.Feasible || len(tight.Dropped) != 1 {
		t.Fatalf("dropped %v", tight.Dropped)
	}
	lowest := ""
	for _, e := range es {
		if !e.slot.Required && (lowest == "" || e.slot.Utility <= utilityOfSlot(es, lowest)) {
			lowest = e.slot.ID
		}
	}
	if tight.Dropped[0] != lowest {
		t.Errorf("dropped %s, the lowest utility is %s", tight.Dropped[0], lowest)
	}
	// With the required slots alone over the budget the bundle stays infeasible.
	if low := cheapestBundle(es, 1000); low.Feasible || len(low.Pick) == 0 {
		t.Errorf("a budget of 1 000 KZT must give an infeasible bundle of the required slots, got %+v", low)
	}
}

func utilityOfSlot(es []entry, id string) float64 {
	for _, e := range es {
		if e.slot.ID == id {
			return e.slot.Utility
		}
	}
	return 0
}

// TestTooWideQualityWardrobeMakesTheSequentialPipelineIncomplete pins the
// mechanism of the experiment: the bundle is fixed before the geometry, and
// when the most expensive affordable wardrobe is too wide for any wall the
// sequential pipeline has no design, while the joint search places a size
// class that fits and takes a wardrobe from it.
func TestTooWideQualityWardrobeMakesTheSequentialPipelineIncomplete(t *testing.T) {
	huge := product("wardrobe.hinged", "Wardrobe 340", 3400, 600, 2200, 400000)
	env := testEnv(t, huge)
	room := rectRoom(3500, 3200) // the 3.4 m wardrobe fits the bounding box but no free wall
	c := testCase(room, Brief{Purpose: "bedroom", Occupants: 1, Activities: []string{"sleep"}}, 700000)

	quality, err := env.Design(SeqQuality, c)
	if err != nil {
		t.Fatal(err)
	}
	if got := quality.Bundle.Pick["storage.wardrobe"].Product.ID; got != huge.ID {
		t.Fatalf("the quality-first bundle should take the dearest wardrobe, took %s", got)
	}
	cheapest, err := env.Design(SeqCheapest, c)
	if err != nil {
		t.Fatal(err)
	}
	joint, err := env.Design(Joint, c)
	if err != nil {
		t.Fatal(err)
	}
	rowQ, err := env.Measure(c, SeqQuality, quality)
	if err != nil {
		t.Fatal(err)
	}
	rowC, err := env.Measure(c, SeqCheapest, cheapest)
	if err != nil {
		t.Fatal(err)
	}
	rowJ, err := env.Measure(c, Joint, joint)
	if err != nil {
		t.Fatal(err)
	}
	if rowQ.Complete || rowQ.Proposals != 0 {
		t.Errorf("seq_quality should have no design: %+v", rowQ)
	}
	if !rowJ.Complete || !rowJ.Valid {
		t.Errorf("joint should complete: %+v", rowJ)
	}
	if !rowC.Complete {
		t.Errorf("the cheapest bundle has a narrow wardrobe and should complete: %+v", rowC)
	}
	best, _ := bestProposal(joint.Resp.Proposals)
	for _, it := range best.Items {
		if it.Role == "wardrobe" && it.ProductID == huge.ID {
			t.Error("joint placed the wardrobe that cannot stand in the room")
		}
	}
}
