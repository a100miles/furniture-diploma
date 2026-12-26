package shop

import (
	"slices"
	"testing"
)

func demo(t *testing.T) *Catalogue {
	t.Helper()
	c, err := Demo()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func query(change func(*Query)) Query {
	q := Query{Width: 4, Length: 3.5, Style: "scandinavian", Budget: 600_000, Categories: RoomTypes["living_room"], Top: 3}
	if change != nil {
		change(&q)
	}
	return q
}

func TestRecommendationsKeepHardLimitsAndGiveReasons(t *testing.T) {
	q := query(nil)
	for _, c := range demo(t).Recommend(q).Categories {
		if len(c.Options) == 0 || len(c.Options) > q.Top {
			t.Errorf("%s: %d options", c.Category, len(c.Options))
		}
		for _, o := range c.Options {
			if o.Item.Category != c.Category || o.Item.Price > q.Budget || !fits(o.Item, q) {
				t.Errorf("%s breaks a limit", o.Item.ID)
			}
			if len(o.Reasons) != 3 || slices.Contains(o.Reasons, "") || o.Score < 0 || o.Score > 1 {
				t.Errorf("%s: score %v, reasons %q", o.Item.ID, o.Score, o.Reasons)
			}
		}
	}
}

func TestStyleMatchRanksFirst(t *testing.T) {
	sofa := demo(t).Recommend(query(nil)).Categories[0].Options[0]
	if !slices.Contains(sofa.Item.Styles, "scandinavian") || sofa.Reasons[0] != "Matches your scandinavian style" {
		t.Errorf("got %+v", sofa)
	}
}

func TestBundleFollowsTheBudget(t *testing.T) {
	// The cheapest complete living room of the demo catalogue costs 465 000.
	got := demo(t).Recommend(query(func(q *Query) { q.Budget = 500_000 }))
	if !got.WithinBudget || got.BundlePrice > 500_000 || len(got.Bundle) != 5 {
		t.Errorf("possible budget: %+v", got.Bundle)
	}
	got = demo(t).Recommend(query(func(q *Query) { q.Budget = 300_000 }))
	if got.WithinBudget || got.BundlePrice <= 300_000 {
		t.Errorf("impossible budget: %d", got.BundlePrice)
	}
}

func TestLargePiecesAreLeftOutOfSmallRooms(t *testing.T) {
	corner, ok := demo(t).Get("sofa-brick-corner")
	if !ok || fits(corner, Query{Width: 2.2, Length: 2.5}) {
		t.Error("the corner sofa does not fit")
	}
}

func TestStoreRows(t *testing.T) {
	r := row{Store: "mebel_kz", ExternalID: "368356", Category: "sofa", Name: "Диван прямой Слипсон Букле Молочный",
		Width: 220, Depth: 110, Height: 95, Price: 558820, Color: "Бежевый"}
	got := r.item()
	if got.ID != "mebel_kz-368356" || got.Width != 2.2 || got.Depth != 1.1 || got.Height != .95 || got.Color != "#d8c3a5" || !got.AgainstWall {
		t.Errorf("got %+v", got)
	}
	r.Color = ""
	if c := r.item().Color; c != "#cccccc" {
		t.Errorf("unknown colour became %s", c)
	}
	for name, want := range map[string][]string{
		r.Name: {"scandinavian", "minimalist"},
		"Стеллаж Кимбол Дуб Барбера/Черный": {"scandinavian", "loft"},
		"Кресло Нолан": {"modern"},
	} {
		if got := guessStyles(name); !slices.Equal(got, want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestCommittedStoreCatalogueLoads(t *testing.T) {
	c, err := Load("../../../pipeline/data/mebel_kz.json")
	if err != nil {
		t.Fatal(err)
	}
	if c.Len() < 1000 || len(c.byID) != c.Len() {
		t.Errorf("%d products, %d ids", c.Len(), len(c.byID))
	}
	for _, want := range []string{"sofa", "bed", "wardrobe", "desk"} {
		if !slices.Contains(c.Categories(), want) {
			t.Errorf("no %s", want)
		}
	}
}

func TestMoneyIsGrouped(t *testing.T) {
	for v, want := range map[float64]string{5: "5 ₸", 999: "999 ₸", 1000: "1 000 ₸", 1234567.4: "1 234 567 ₸"} {
		if got := kzt(v); got != want {
			t.Errorf("%v: %q", v, got)
		}
	}
}
