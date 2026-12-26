package solve

import (
	"reflect"
	"strings"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

func TestNoSlots(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	in.Slots, in.Envelopes = nil, nil
	res := mustSearch(t, in, Options{})
	if len(res.Structures) != 1 || len(res.Structures[0].Graph.Nodes) != 0 || res.Unplaced != nil {
		t.Errorf("an empty program gives one empty structure: %+v", res)
	}
	if res.Structures[0].MinCostKZT != 0 || res.Structures[0].Signature != "" {
		t.Errorf("empty structure = %+v", res.Structures[0])
	}
}

func TestRequiredSlotWithoutEnvelopes(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	delete(in.Envelopes, "storage.wardrobe")
	res := mustSearch(t, in, Options{})
	if len(res.Structures) != 0 {
		t.Errorf("a required slot with no envelope has no complete structure, got %d", len(res.Structures))
	}
	// The bed fits an empty room but is in no complete structure.
	want := []Unplaced{{"sleep.bed.pair", ReasonCrowded}, {"storage.wardrobe", ReasonNoEnvelope}}
	if !reflect.DeepEqual(res.Unplaced, want) {
		t.Errorf("unplaced = %+v, want %+v", res.Unplaced, want)
	}
	// An empty list is the same as a missing one.
	in.Envelopes["storage.wardrobe"] = []model.Envelope{}
	if res = mustSearch(t, in, Options{}); !reflect.DeepEqual(res.Unplaced, want) {
		t.Errorf("unplaced = %+v", res.Unplaced)
	}
}

func TestOptionalSlotWithoutEnvelopesIsSkipped(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	delete(in.Envelopes, "sleep.nightstand.pair")
	res := mustSearch(t, in, Options{})
	if len(res.Structures) == 0 {
		t.Fatalf("no structure, unplaced %+v", res.Unplaced)
	}
	for _, s := range res.Structures {
		if has(s, "sleep.nightstand.pair/0") {
			t.Errorf("a nightstand without an envelope was placed: %v", nodeIDs(s))
		}
	}
}

func TestOptionalSlotWithCountMinOneCanBeSkipped(t *testing.T) {
	// A bedroom's desk has count [1, 1] but is optional: when the room has no
	// space for it the structure is complete without it.
	in := bedroomInput(t, rectRoom(4000, 3500))
	in.Slots = append(in.Slots, mkSlot(t, in.KB, slotSpec{"work.desk", "desk", "work", true, false, 0.8, 1, 1}))
	in.Envelopes["work.desk"] = []model.Envelope{mkEnv("work.desk", 0, 3900, 800, 750, 30000, "desk.standard")}
	res := mustSearch(t, in, Options{})
	if len(res.Structures) == 0 {
		t.Fatalf("no structure, unplaced %+v", res.Unplaced)
	}
	for _, s := range res.Structures {
		if has(s, "work.desk/0") {
			t.Errorf("a 3900 mm desk fits next to the bed in no structure: %v", nodeIDs(s))
		}
	}
}

func TestNothingFits(t *testing.T) {
	in := bedroomInput(t, rectRoom(1000, 1000))
	res := mustSearch(t, in, Options{})
	if len(res.Structures) != 0 {
		t.Fatalf("%d structures in a 1 x 1 m room", len(res.Structures))
	}
	want := []Unplaced{{"sleep.bed.pair", ReasonNoLocalCandidate}, {"storage.wardrobe", ReasonNoLocalCandidate}}
	if !reflect.DeepEqual(res.Unplaced, want) {
		t.Errorf("unplaced = %+v, want %+v", res.Unplaced, want)
	}
}

func TestCrowdedRoom(t *testing.T) {
	// Each wardrobe fits the room alone; together their zones clash.
	k := testKB(t)
	slots := []model.Slot{
		mkSlot(t, k, slotSpec{"storage.wardrobe.a", "wardrobe", "storage", false, true, 0.9, 1, 1}),
		mkSlot(t, k, slotSpec{"storage.wardrobe.b", "wardrobe", "storage", false, true, 0.9, 1, 1}),
	}
	env := func(id string) []model.Envelope {
		return []model.Envelope{mkEnv(id, 0, 1800, 600, 2200, 50000, "wardrobe.hinged")}
	}
	in := Input{Room: rectRoom(1900, 1800), Slots: slots, KB: k, Score: testScore,
		Envelopes: map[string][]model.Envelope{"storage.wardrobe.a": env("storage.wardrobe.a"), "storage.wardrobe.b": env("storage.wardrobe.b")}}
	res := mustSearch(t, in, Options{})
	want := []Unplaced{{"storage.wardrobe.a", ReasonCrowded}, {"storage.wardrobe.b", ReasonCrowded}}
	if len(res.Structures) != 0 || !reflect.DeepEqual(res.Unplaced, want) {
		t.Errorf("structures %d, unplaced %+v, want %+v", len(res.Structures), res.Unplaced, want)
	}
}

func TestBudgetBeatsOtherReasons(t *testing.T) {
	in := bedroomInput(t, rectRoom(1000, 1000))
	in.Brief.BudgetKZT = 1
	res := mustSearch(t, in, Options{})
	for _, u := range res.Unplaced {
		if u.Reason != ReasonBudget {
			t.Errorf("%s: %s, want the budget to be named first", u.SlotID, u.Reason)
		}
	}
	if len(res.Unplaced) != 2 {
		t.Errorf("unplaced = %+v", res.Unplaced)
	}
}

func TestLockedNodesFillRequiredSlots(t *testing.T) {
	// A required slot that the locked nodes fill is never reported.
	in := bedroomInput(t, rectRoom(1000, 1000))
	in.Slots = in.Slots[:1]
	in.Fixed = []model.Node{fixedBed()}
	in.Fixed[0].Attach = model.Attachment{Kind: model.AttachFree, XMM: 500, ZMM: 500}
	if _, err := Search(in, Options{}); err == nil {
		t.Fatal("the locked bed does not fit this room")
	}
	in = bedroomInput(t, rectRoom(4000, 3500))
	in.Slots = in.Slots[:1]
	in.Fixed = []model.Node{fixedBed()}
	res := mustSearch(t, in, Options{})
	if len(res.Structures) != 1 || len(res.Unplaced) != 0 {
		t.Errorf("structures %d, unplaced %+v", len(res.Structures), res.Unplaced)
	}
}

func TestSlotWithoutPlaceOptions(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	in.Slots[2].Place = nil
	res := mustSearch(t, in, Options{})
	want := []Unplaced{{"sleep.bed.pair", ReasonCrowded}, {"storage.wardrobe", ReasonNoLocalCandidate}}
	if len(res.Structures) != 0 || !reflect.DeepEqual(res.Unplaced, want) {
		t.Errorf("structures %d, unplaced %+v, want %+v", len(res.Structures), res.Unplaced, want)
	}
}

func TestDependentWithoutReferenceIsSkipped(t *testing.T) {
	// Nightstands refer to a bed; without a bed slot they have no candidates
	// and are skipped, which an optional slot allows.
	in := bedroomInput(t, rectRoom(4000, 3500))
	in.Slots = in.Slots[1:] // nightstands and wardrobe
	res := mustSearch(t, in, Options{})
	if len(res.Structures) == 0 {
		t.Fatalf("no structure, unplaced %+v", res.Unplaced)
	}
	for _, s := range res.Structures {
		if got := nodeIDs(s); !reflect.DeepEqual(got, []string{"storage.wardrobe/0"}) {
			t.Errorf("nodes = %v, want the wardrobe alone", got)
		}
	}
	// A required dependent without a reference cannot be placed.
	in.Slots[0].Required, in.Slots[0].CountMin = true, 1
	res = mustSearch(t, in, Options{})
	if len(res.Structures) != 0 {
		t.Errorf("a required nightstand with no bed has no structure, got %d", len(res.Structures))
	}
}

func TestSlotWithCountMaxZero(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	in.Slots[1].CountMax = 0
	res := mustSearch(t, in, Options{})
	if len(res.Structures) == 0 {
		t.Fatal("no structure")
	}
	for _, s := range res.Structures {
		if has(s, "sleep.nightstand.pair/0") {
			t.Error("a slot with count_max 0 has no instances")
		}
	}
}

func TestSeveralRequiredInstances(t *testing.T) {
	in := officeInput(t, rectRoom(4000, 3500))
	in.Slots[0].CountMin, in.Slots[0].CountMax = 2, 2
	in.Slots[1].CountMin, in.Slots[1].CountMax = 2, 2
	res := mustSearch(t, in, Options{})
	if len(res.Structures) == 0 {
		t.Fatalf("no structure, unplaced %+v", res.Unplaced)
	}
	for _, s := range res.Structures {
		if len(s.Graph.Nodes) < 4 {
			t.Errorf("two desks and two chairs are required: %v", nodeIDs(s))
		}
		chairs := map[string]bool{}
		for _, n := range s.Graph.Nodes {
			if n.Slot == "work.office_chair.solo" {
				chairs[n.Attach.Ref] = true
			}
		}
		if len(chairs) != 2 {
			t.Errorf("each chair stands at its own desk, got references %v", chairs)
		}
	}
}

func TestInputErrors(t *testing.T) {
	good := func() Input { return bedroomInput(t, rectRoom(4000, 3500)) }
	reversed := good()
	reversed.Room.Polygon = []model.Vec{{X: 0, Z: 0}, {X: 0, Z: 3500}, {X: 4000, Z: 3500}, {X: 4000, Z: 0}}
	diagonal := good()
	diagonal.Room.Polygon = []model.Vec{{X: 0, Z: 0}, {X: 4000, Z: 0}, {X: 4000, Z: 3000}, {X: 1000, Z: 3500}}
	noTypes := good()
	noTypes.Envelopes["storage.wardrobe"][0].Types = nil
	badType := good()
	badType.Envelopes["storage.wardrobe"][0].Types = []string{"nope"}
	dup := good()
	dup.Slots[1].ID = dup.Slots[0].ID
	badCount := good()
	badCount.Slots[1].CountMin = 3
	noKB := good()
	noKB.KB = nil
	noScore := good()
	noScore.Score = nil
	tests := []struct {
		name string
		in   Input
		want string
	}{
		{"room not normalized", reversed, "normalized"},
		{"room not rectilinear", diagonal, "rectilinear"},
		{"envelope without types", noTypes, "no types"},
		{"envelope with an unknown type", badType, "unknown type"},
		{"duplicate slot id", dup, "duplicate slot"},
		{"count_min above count_max", badCount, "count"},
		{"no knowledge base", noKB, "KB"},
		{"no score", noScore, "Score"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Search(tt.in, Options{})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want one containing %q", err, tt.want)
			}
		})
	}
}

func TestNaNScoreDoesNotBreakSorting(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	calls := 0
	in.Score = func(g *model.Graph) float64 {
		calls++
		if calls%3 == 0 {
			return nanValue()
		}
		return testScore(g)
	}
	if _, err := Search(in, Options{}); err != nil {
		t.Fatal(err)
	}
}

func TestOptionsDefaults(t *testing.T) {
	o := Options{}.withDefaults()
	if o.Beam != 48 || o.NicheCap != 6 || o.LNSTop != 6 || o.LNSIters != 60 || o.Seed != 1 {
		t.Errorf("defaults = %+v", o)
	}
	if o.Validator != model.DefaultValidatorConfig() {
		t.Errorf("validator = %+v", o.Validator)
	}
	custom := Options{Beam: 5, NicheCap: 2, LNSTop: 1, LNSIters: 3, Seed: 9, Validator: model.ValidatorConfig{WalkwayMM: 800}}.withDefaults()
	if custom.Beam != 5 || custom.Seed != 9 || custom.Validator.WalkwayMM != 800 || custom.Validator.GridMM != 50 {
		t.Errorf("custom = %+v", custom)
	}
}

func TestValidatorConfigIsHonoured(t *testing.T) {
	// A wide walkway makes H6 fail more often; every structure must still pass
	// the validator with that same configuration.
	in := bedroomInput(t, rectRoom(4000, 3500))
	cfg := model.ValidatorConfig{WalkwayMM: 900}
	res, err := Search(in, Options{Validator: cfg})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range res.Structures {
		g := s.Graph
		if vs := validateWith(t, in, &g, cfg); len(vs) != 0 {
			t.Errorf("violations with walkway 900: %+v", vs)
		}
	}
}
