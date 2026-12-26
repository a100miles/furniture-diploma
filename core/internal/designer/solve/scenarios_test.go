package solve

import (
	"reflect"
	"strings"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// bedroomInput is the program of a bedroom for two: a double bed, two
// nightstands and a wardrobe, in the given room.
func bedroomInput(t testing.TB, room model.Room) Input {
	k := testKB(t)
	slots := []model.Slot{
		mkSlot(t, k, slotSpec{"sleep.bed.pair", "bed", "sleep", true, true, 1.0, 1, 1}),
		mkSlot(t, k, slotSpec{"sleep.nightstand.pair", "nightstand", "sleep", false, false, 0.35, 0, 2}),
		mkSlot(t, k, slotSpec{"storage.wardrobe", "wardrobe", "storage", false, true, 0.9, 1, 1}),
	}
	return Input{
		Room: room, Brief: model.Brief{Purpose: "bedroom", Occupants: 2}, Slots: slots, KB: k, Score: testScore,
		Envelopes: map[string][]model.Envelope{
			"sleep.bed.pair":        {mkEnv("sleep.bed.pair", 0, 1600, 2000, 900, 100000, "bed.double")},
			"sleep.nightstand.pair": {mkEnv("sleep.nightstand.pair", 0, 400, 400, 500, 10000, "nightstand.floor")},
			"storage.wardrobe":      {mkEnv("storage.wardrobe", 0, 1800, 600, 2200, 80000, "wardrobe.hinged")},
		},
	}
}

func TestBedroomPlacesEverything(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	res := mustSearch(t, in, Options{})
	if len(res.Structures) == 0 {
		t.Fatalf("no structure, unplaced %+v", res.Unplaced)
	}
	best := res.Structures[0]
	if got := nodeIDs(best); len(got) != 4 {
		t.Fatalf("best structure has %v, want bed, two nightstands and the wardrobe", got)
	}
	bed := byID(t, best, "sleep.bed.pair/0")
	if bed.Attach.Kind != model.AttachWall {
		t.Errorf("bed attach = %+v, want wall", bed.Attach)
	}
	for _, id := range []string{"sleep.nightstand.pair/0", "sleep.nightstand.pair/1"} {
		ns := byID(t, best, id)
		a := ns.Attach
		if a.Kind != model.AttachBeside || a.Ref != bed.ID {
			t.Fatalf("%s attach = %+v, want beside the bed", id, a)
		}
		if ns.Pose.RotDeg != bed.Pose.RotDeg {
			t.Errorf("%s faces %d, the bed %d", id, ns.Pose.RotDeg, bed.Pose.RotDeg)
		}
	}
	a, b := byID(t, best, "sleep.nightstand.pair/0").Attach.Side, byID(t, best, "sleep.nightstand.pair/1").Attach.Side
	if a == b {
		t.Errorf("both nightstands are on the %s side", a)
	}
	if byID(t, best, "storage.wardrobe/0").Attach.Kind != model.AttachWall {
		t.Error("the wardrobe must stand on a wall")
	}
}

func TestBedroomNightstandsAreAdjacentToTheBed(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	res := mustSearch(t, in, Options{})
	for _, s := range res.Structures {
		bed := byID(t, s, "sleep.bed.pair/0")
		for _, n := range s.Graph.Nodes {
			if n.Slot != "sleep.nightstand.pair" {
				continue
			}
			if d := edgeDistance(bed, n); d != 0 {
				t.Errorf("%s is %d mm from the bed, want flush", n.ID, d)
			}
		}
	}
}

// edgeDistance is the gap between the bounding boxes of two axis-aligned nodes.
func edgeDistance(a, b model.Node) int {
	ra, _ := model.WorldAABB(a.Pose, model.BBoxLocal(a.DimsMM[0], a.DimsMM[1]))
	rb, _ := model.WorldAABB(b.Pose, model.BBoxLocal(b.DimsMM[0], b.DimsMM[1]))
	dx := max(ra.X0-rb.X1, rb.X0-ra.X1, 0)
	dz := max(ra.Z0-rb.Z1, rb.Z0-ra.Z1, 0)
	return max(dx, dz)
}

func TestSmallRoomSkipsOptionalItems(t *testing.T) {
	// 2650 mm wide: the bed leaves at most 550 mm beside it, too little for a
	// 600 mm nightstand, and the room is too short for the bed on a side wall.
	in := bedroomInput(t, rectRoom(2650, 2400))
	in.Slots = in.Slots[:2] // bed and nightstands
	in.Envelopes["sleep.nightstand.pair"] = []model.Envelope{mkEnv("sleep.nightstand.pair", 0, 600, 400, 500, 10000, "nightstand.floor")}
	res := mustSearch(t, in, Options{})
	if len(res.Structures) == 0 {
		t.Fatalf("no structure, unplaced %+v", res.Unplaced)
	}
	for _, s := range res.Structures {
		if got := nodeIDs(s); !reflect.DeepEqual(got, []string{"sleep.bed.pair/0"}) {
			t.Errorf("nodes = %v, want the bed alone", got)
		}
	}
	if len(res.Unplaced) != 0 {
		t.Errorf("unplaced = %+v, optional slots are never reported", res.Unplaced)
	}
}

func TestOnlyOneNightstandFits(t *testing.T) {
	// In 2700 mm exactly one 600 mm nightstand fits beside the bed. Instances
	// are skipped from the end: instance 1 is never placed without instance 0.
	in := bedroomInput(t, rectRoom(2700, 2400))
	in.Slots = in.Slots[:2]
	in.Envelopes["sleep.nightstand.pair"] = []model.Envelope{mkEnv("sleep.nightstand.pair", 0, 600, 400, 500, 10000, "nightstand.floor")}
	res := mustSearch(t, in, Options{})
	if len(res.Structures) == 0 {
		t.Fatalf("no structure, unplaced %+v", res.Unplaced)
	}
	one := false
	for _, s := range res.Structures {
		if has(s, "sleep.nightstand.pair/1") {
			t.Errorf("two nightstands cannot fit: %v", nodeIDs(s))
		}
		one = one || has(s, "sleep.nightstand.pair/0")
	}
	if !one {
		t.Error("no structure has the single nightstand that fits")
	}
}

func TestSmallerEnvelopeIsChosenWhenTheLargestDoesNotFit(t *testing.T) {
	k := testKB(t)
	slots := []model.Slot{mkSlot(t, k, slotSpec{"storage.wardrobe", "wardrobe", "storage", false, true, 0.9, 1, 1})}
	in := Input{
		Room: rectRoom(2000, 2000), Slots: slots, KB: k, Score: testScore,
		Envelopes: map[string][]model.Envelope{"storage.wardrobe": {
			mkEnv("storage.wardrobe", 0, 1200, 600, 2200, 50000, "wardrobe.hinged"),
			mkEnv("storage.wardrobe", 1, 1800, 600, 2200, 70000, "wardrobe.hinged"),
			mkEnv("storage.wardrobe", 2, 2400, 600, 2200, 90000, "wardrobe.hinged"),
		}},
	}
	// The score cannot tell the envelopes apart, so keep every state to see them all.
	res := mustSearch(t, in, Options{NicheCap: 1000})
	if len(res.Structures) == 0 {
		t.Fatalf("no structure, unplaced %+v", res.Unplaced)
	}
	used := map[string]bool{}
	for _, s := range res.Structures {
		used[byID(t, s, "storage.wardrobe/0").Envelope] = true
	}
	if used["storage.wardrobe#2"] {
		t.Error("the 2400 mm wardrobe cannot stand in a 2000 mm room")
	}
	if !used["storage.wardrobe#0"] || !used["storage.wardrobe#1"] {
		t.Errorf("both smaller envelopes fit and should be offered, got %v", used)
	}
	// With only the 2400 mm envelope nothing fits and the slot says so.
	in.Envelopes["storage.wardrobe"] = in.Envelopes["storage.wardrobe"][2:]
	res = mustSearch(t, in, Options{})
	if len(res.Structures) != 0 || !reflect.DeepEqual(res.Unplaced, []Unplaced{{"storage.wardrobe", ReasonNoLocalCandidate}}) {
		t.Errorf("structures %d, unplaced %+v", len(res.Structures), res.Unplaced)
	}
}

func TestBudgetBoundPrunesExpensiveEnvelopes(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	in.Envelopes["storage.wardrobe"] = []model.Envelope{
		mkEnv("storage.wardrobe", 0, 1200, 600, 2200, 50000, "wardrobe.hinged"),
		mkEnv("storage.wardrobe", 1, 1800, 600, 2200, 120000, "wardrobe.hinged"),
	}
	cases := []struct {
		name         string
		budget       int
		wantWardrobe []string // envelopes that may appear
		wantMaxCost  int
	}{
		{"no limit", 0, []string{"storage.wardrobe#0", "storage.wardrobe#1"}, 100000 + 2*10000 + 120000},
		{"cheap wardrobe only", 175000, []string{"storage.wardrobe#0"}, 175000},
		{"exactly the minimum", 150000, []string{"storage.wardrobe#0"}, 150000},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := in
			in.Brief.BudgetKZT = c.budget
			res := mustSearch(t, in, Options{})
			if len(res.Structures) == 0 {
				t.Fatalf("no structure, unplaced %+v", res.Unplaced)
			}
			seen := map[string]bool{}
			for _, s := range res.Structures {
				seen[byID(t, s, "storage.wardrobe/0").Envelope] = true
				if s.MinCostKZT > c.wantMaxCost {
					t.Errorf("cost %d above %d", s.MinCostKZT, c.wantMaxCost)
				}
			}
			for _, e := range c.wantWardrobe {
				if !seen[e] {
					t.Errorf("envelope %s is missing from %v", e, seen)
				}
			}
			if len(seen) != len(c.wantWardrobe) {
				t.Errorf("envelopes used %v, want %v", seen, c.wantWardrobe)
			}
		})
	}
}

func TestImpossibleBudgetIsReported(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	in.Brief.BudgetKZT = 100000 // the bed alone costs that, the wardrobe 80000 more
	res := mustSearch(t, in, Options{})
	if len(res.Structures) != 0 {
		t.Fatalf("%d structures under an impossible budget", len(res.Structures))
	}
	want := []Unplaced{{"sleep.bed.pair", ReasonBudget}, {"storage.wardrobe", ReasonBudget}}
	if !reflect.DeepEqual(res.Unplaced, want) {
		t.Errorf("unplaced = %+v, want %+v", res.Unplaced, want)
	}
	if res.Stats.Expanded != 0 {
		t.Errorf("the bound should stop the search before any expansion, got %d", res.Stats.Expanded)
	}
}

func TestOptionalCostDoesNotCountInTheBound(t *testing.T) {
	// The bound only counts required slots, so a budget that pays for them but
	// not for the nightstands still gives structures, without nightstands.
	in := bedroomInput(t, rectRoom(4000, 3500))
	in.Brief.BudgetKZT = 185000 // bed 100000 + wardrobe 80000 + 5000 spare
	res := mustSearch(t, in, Options{})
	if len(res.Structures) == 0 {
		t.Fatalf("no structure, unplaced %+v", res.Unplaced)
	}
	for _, s := range res.Structures {
		if has(s, "sleep.nightstand.pair/0") {
			t.Errorf("a nightstand (10000) does not fit the remaining 5000: %v", nodeIDs(s))
		}
	}
}

func livingRoomInput(t testing.TB, room model.Room) Input {
	k := testKB(t)
	slots := []model.Slot{
		mkSlot(t, k, slotSpec{"lounge.sofa", "sofa", "lounge", true, true, 1.0, 1, 1}),
		mkSlot(t, k, slotSpec{"lounge.coffee_table", "coffee_table", "lounge", false, false, 0.55, 0, 1}),
		mkSlot(t, k, slotSpec{"lounge.tv_stand", "tv_stand", "lounge", false, false, 0.7, 0, 1}),
	}
	return Input{
		Room: room, Brief: model.Brief{Purpose: "living_room"}, Slots: slots, KB: k, Score: testScore,
		Envelopes: map[string][]model.Envelope{
			"lounge.sofa":         {mkEnv("lounge.sofa", 0, 2200, 900, 850, 110000, "sofa.straight")},
			"lounge.coffee_table": {mkEnv("lounge.coffee_table", 0, 1000, 600, 400, 15000, "coffee_table")},
			"lounge.tv_stand":     {mkEnv("lounge.tv_stand", 0, 1400, 400, 500, 25000, "tv_stand.floor")},
		},
	}
}

func TestLivingRoom(t *testing.T) {
	in := livingRoomInput(t, rectRoom(4500, 4200))
	res := mustSearch(t, in, Options{})
	if len(res.Structures) == 0 {
		t.Fatalf("no structure, unplaced %+v", res.Unplaced)
	}
	best, ok := anyStructure(res, func(s Structure) bool { return len(s.Graph.Nodes) == 3 })
	if !ok {
		t.Fatal("no structure with sofa, coffee table and TV stand")
	}
	sofa := byID(t, best, "lounge.sofa/0")
	table := byID(t, best, "lounge.coffee_table/0")
	tv := byID(t, best, "lounge.tv_stand/0")
	if sofa.Attach.Kind != model.AttachWall {
		t.Errorf("sofa attach = %+v, want wall", sofa.Attach)
	}
	if a := table.Attach; a.Kind != model.AttachFrontOf || a.Ref != sofa.ID || a.OffsetMM != 0 || a.GapMM < 350 || a.GapMM > 450 {
		t.Errorf("coffee table attach = %+v, want in front of the sofa with a 350-450 mm gap", a)
	}
	if table.Pose.RotDeg != sofa.Pose.RotDeg {
		t.Errorf("the table is turned %d, the sofa %d", table.Pose.RotDeg, sofa.Pose.RotDeg)
	}
	if a := tv.Attach; a.Kind != model.AttachOpposite || a.Ref != sofa.ID {
		t.Errorf("TV attach = %+v, want opposite the sofa", a)
	}
	if (tv.Pose.RotDeg-sofa.Pose.RotDeg+360)%360 != 180 {
		t.Errorf("the TV stand (%d) must face the sofa (%d)", tv.Pose.RotDeg, sofa.Pose.RotDeg)
	}
	if tv.Attach.Wall == sofa.Attach.Wall {
		t.Error("TV and sofa are on the same wall")
	}
}

func officeInput(t testing.TB, room model.Room) Input {
	k := testKB(t)
	slots := []model.Slot{
		mkSlot(t, k, slotSpec{"work.desk.solo", "desk", "work", true, true, 1.0, 1, 1}),
		mkSlot(t, k, slotSpec{"work.office_chair.solo", "office_chair", "work", false, true, 1.0, 1, 1}),
		mkSlot(t, k, slotSpec{"storage.shelving", "shelving", "storage", false, false, 0.5, 0, 2}),
	}
	return Input{
		Room: room, Brief: model.Brief{Purpose: "office", Occupants: 1}, Slots: slots, KB: k, Score: testScore,
		Envelopes: map[string][]model.Envelope{
			"work.desk.solo":         {mkEnv("work.desk.solo", 0, 1400, 700, 750, 30000, "desk.standard")},
			"work.office_chair.solo": {mkEnv("work.office_chair.solo", 0, 600, 600, 950, 20000, "office_chair")},
			"storage.shelving":       {mkEnv("storage.shelving", 0, 800, 350, 1800, 18000, "shelving.open")},
		},
	}
}

func TestOffice(t *testing.T) {
	in := officeInput(t, rectRoom(3000, 3000))
	res := mustSearch(t, in, Options{})
	if len(res.Structures) == 0 {
		t.Fatalf("no structure, unplaced %+v", res.Unplaced)
	}
	for _, s := range res.Structures {
		desk := byID(t, s, "work.desk.solo/0")
		chair := byID(t, s, "work.office_chair.solo/0")
		if desk.Attach.Kind != model.AttachWall {
			t.Errorf("desk attach = %+v, want wall", desk.Attach)
		}
		a := chair.Attach
		if a.Kind != model.AttachFrontOf || a.Ref != desk.ID || a.Facing != model.FacingRef {
			t.Errorf("chair attach = %+v, want in front of the desk, facing it", a)
		}
		if (chair.Pose.RotDeg-desk.Pose.RotDeg+360)%360 != 180 {
			t.Errorf("chair rotation %d does not face the desk (%d)", chair.Pose.RotDeg, desk.Pose.RotDeg)
		}
	}
}

func TestOfficeSkipsAShelfThatFitsNowhere(t *testing.T) {
	in := officeInput(t, rectRoom(3000, 3000))
	in.Envelopes["storage.shelving"] = []model.Envelope{mkEnv("storage.shelving", 0, 3200, 350, 1800, 18000, "shelving.open")}
	res := mustSearch(t, in, Options{})
	if len(res.Structures) == 0 {
		t.Fatalf("no structure, unplaced %+v", res.Unplaced)
	}
	for _, s := range res.Structures {
		if got := nodeIDs(s); !reflect.DeepEqual(got, []string{"work.desk.solo/0", "work.office_chair.solo/0"}) {
			t.Errorf("nodes = %v, want the desk and the chair", got)
		}
	}
}

func TestMixedTypesUseTheMergedProfile(t *testing.T) {
	k := testKB(t)
	slots := []model.Slot{mkSlot(t, k, slotSpec{"storage.wardrobe", "wardrobe", "storage", false, true, 0.9, 1, 1})}
	room := rectRoom(1300, 1300) // 600 mm body + zone: 1200 for sliding doors, 1400 for hinged ones
	run := func(types ...string) Result {
		in := Input{Room: room, Slots: slots, KB: k, Score: testScore,
			Envelopes: map[string][]model.Envelope{"storage.wardrobe": {mkEnv("storage.wardrobe", 0, 1200, 600, 2200, 50000, types...)}}}
		return mustSearch(t, in, Options{})
	}
	if res := run("wardrobe.sliding"); len(res.Structures) == 0 {
		t.Error("a sliding wardrobe needs 600 mm in front and fits")
	}
	if res := run("wardrobe.hinged"); len(res.Structures) != 0 {
		t.Error("a hinged wardrobe needs 800 mm in front and cannot fit")
	}
	res := run("wardrobe.hinged", "wardrobe.sliding")
	if len(res.Structures) != 0 || !reflect.DeepEqual(res.Unplaced, []Unplaced{{"storage.wardrobe", ReasonNoLocalCandidate}}) {
		t.Errorf("an envelope that may be hinged needs the 800 mm zone: %d structures, unplaced %+v", len(res.Structures), res.Unplaced)
	}
}

// fixedBed is a locked double bed in the middle of the top wall of a 4000 x 3500 room.
func fixedBed() model.Node {
	return model.Node{
		ID: "my-bed", Slot: "sleep.bed.pair", Role: "bed", Envelope: "sleep.bed.pair#0", Types: []string{"bed.double"},
		DimsMM: [3]int{1600, 2000, 900}, Lock: model.Lock{Pose: true, Product: true},
		Attach: model.Attachment{Kind: model.AttachFree, XMM: 2000, ZMM: 1000, RotDeg: 0},
		Pose:   model.Pose{XMM: 2000, ZMM: 1000},
	}
}

func TestFixedNodesAreKeptAndTheRestArrangedAroundThem(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	bed := fixedBed()
	in.Fixed = []model.Node{bed}
	res := mustSearch(t, in, Options{})
	if len(res.Structures) == 0 {
		t.Fatalf("no structure, unplaced %+v", res.Unplaced)
	}
	for _, s := range res.Structures {
		if got := byID(t, s, "my-bed"); !reflect.DeepEqual(got, bed) {
			t.Errorf("the locked bed changed:\n got %+v\nwant %+v", got, bed)
		}
		if has(s, "sleep.bed.pair/0") {
			t.Error("the bed slot is filled by the locked node, no second bed")
		}
	}
	best := res.Structures[0]
	if len(best.Graph.Nodes) != 4 {
		t.Fatalf("best = %v, want the bed, two nightstands and the wardrobe", nodeIDs(best))
	}
	for _, id := range []string{"sleep.nightstand.pair/0", "sleep.nightstand.pair/1"} {
		if ns := byID(t, best, id); ns.Attach.Ref != "my-bed" || ns.Attach.Kind != model.AttachBeside {
			t.Errorf("%s attach = %+v, want beside the locked bed", id, ns.Attach)
		}
	}
	if best.MinCostKZT != 2*10000+80000 {
		t.Errorf("MinCostKZT = %d: locked nodes are free, the rest costs 100000", best.MinCostKZT)
	}
}

func TestFixedWallNodeAndLaterInstancesShareItsEnvelope(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	in.Slots[2].CountMax = 2 // up to two wardrobes
	in.Envelopes["storage.wardrobe"] = []model.Envelope{
		mkEnv("storage.wardrobe", 0, 1200, 600, 2200, 50000, "wardrobe.hinged"),
		mkEnv("storage.wardrobe", 1, 1800, 600, 2200, 80000, "wardrobe.hinged"),
	}
	locked := model.Node{
		ID: "wr-fixed", Slot: "storage.wardrobe", Role: "wardrobe", Envelope: "storage.wardrobe#0", Types: []string{"wardrobe.hinged"},
		DimsMM: [3]int{1200, 600, 2200}, Lock: model.Lock{Pose: true},
		Attach: model.Attachment{Kind: model.AttachWall, Wall: 2, AnchorMM: 0, Align: model.AlignStart, Snap: "corner_start"},
		Pose:   model.Pose{XMM: 3400, ZMM: 3200, RotDeg: 180},
	}
	in.Fixed = []model.Node{locked}
	res := mustSearch(t, in, Options{})
	if len(res.Structures) == 0 {
		t.Fatalf("no structure, unplaced %+v", res.Unplaced)
	}
	second := false
	for _, s := range res.Structures {
		if got := byID(t, s, "wr-fixed"); !reflect.DeepEqual(got, locked) {
			t.Errorf("the locked wardrobe changed: %+v", got)
		}
		if has(s, "storage.wardrobe/1") {
			second = true
			if e := byID(t, s, "storage.wardrobe/1").Envelope; e != "storage.wardrobe#0" {
				t.Errorf("the second wardrobe uses %s, the locked one is #0", e)
			}
		}
		if has(s, "storage.wardrobe/0") {
			t.Error("instance 0 belongs to the locked node")
		}
	}
	if !second {
		t.Error("no structure has a second wardrobe next to the locked one")
	}
}

func TestFixedNodeErrors(t *testing.T) {
	good := fixedBed()
	with := func(f func(n *model.Node)) []model.Node { n := good; f(&n); return []model.Node{n} }
	tests := []struct {
		name  string
		fixed []model.Node
		want  string // part of the error
	}{
		{"unknown slot", with(func(n *model.Node) { n.Slot = "nope" }), "unknown slot"},
		{"no types", with(func(n *model.Node) { n.Types = nil }), "no types"},
		{"unknown type", with(func(n *model.Node) { n.Types = []string{"nope"} }), "unknown type"},
		{"empty id", with(func(n *model.Node) { n.ID = "" }), "empty or repeated"},
		{"repeated id", []model.Node{good, good}, "empty or repeated"},
		{"pose differs from the attachment", with(func(n *model.Node) {
			n.Attach = model.Attachment{Kind: model.AttachWall, Wall: 0, AnchorMM: 500, Align: "start"}
		}), "does not match its attachment"},
		{"outside the room", with(func(n *model.Node) { n.Attach.XMM, n.Pose.XMM = 100, 100 }), "break rule H1"},
		{"two bodies overlap", []model.Node{good, func() model.Node {
			n := good
			n.ID, n.Slot, n.Role, n.Types = "other", "storage.wardrobe", "wardrobe", []string{"wardrobe.hinged"}
			return n
		}()}, "break rule H"},
		{"clashes with a generated id", with(func(n *model.Node) {
			n.ID, n.Slot, n.Role, n.Types = "sleep.nightstand.pair/1", "sleep.nightstand.pair", "nightstand", []string{"nightstand.floor"}
			n.DimsMM = [3]int{400, 400, 500}
		}), "clashes"},
		{"more locked nodes than count_max", []model.Node{good, func() model.Node {
			n := good
			n.ID = "bed-2"
			n.Attach.XMM, n.Pose.XMM = 200, 200
			return n
		}()}, "count_max"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := bedroomInput(t, rectRoom(4000, 3500))
			in.Fixed = tt.fixed
			_, err := Search(in, Options{})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want one containing %q", err, tt.want)
			}
		})
	}
}

func TestNichingKeepsStructuresOfDifferentFamilies(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	res := mustSearch(t, in, Options{})
	sigs := map[string]int{}
	for _, s := range res.Structures {
		sigs[s.Signature]++
		if !strings.HasPrefix(s.Signature, "sleep.bed.pair/0@") {
			t.Errorf("signature %q does not name the bed", s.Signature)
		}
	}
	if len(sigs) < 2 {
		t.Fatalf("all %d structures have the signature %v; the room allows the bed on several walls", len(res.Structures), sigs)
	}
	for sig, n := range sigs {
		if n > DefaultNicheCap*4 { // leaves of one signature come from at most NicheCap states, plus LNS variants
			t.Logf("signature %s has %d structures", sig, n)
		}
	}
}

func TestNicheCapLimitsAFamily(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	// A beam of 4 with one state per signature: the bed has 4 walls, so each
	// level keeps one state per wall and never a second one of the same wall.
	res := mustSearch(t, in, Options{Beam: 4, NicheCap: 1, LNSTop: 1, LNSIters: 1})
	if res.Stats.Leaves > 4 {
		t.Errorf("one state per signature and the bed has 4 walls: %d leaves", res.Stats.Leaves)
	}
}
