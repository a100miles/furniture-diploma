package solve

import (
	"math/rand"
	"reflect"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// pocketInput is a 4000 x 3000 room cut by a partition that leaves a 500 mm
// gap next to the door wall: too narrow for a person (600 mm), so the right
// half is not reachable from the door, which is in the left half. Furniture
// there passes H1 to H5 and fails H6.
func pocketInput(t testing.TB) Input {
	k := testKB(t)
	room := rectRoom(4000, 3000)
	room.Openings = []model.Opening{door(2, 3000, 900)} // wall 2 runs from x = 4000 to 0: the door centre is at x = 1000
	room.Obstacles = []model.Obstacle{{ID: "partition", Rect: model.Rect{X0: 1800, Z0: 0, X1: 2000, Z1: 2500}, TopMM: 2700}}
	slots := []model.Slot{
		mkSlot(t, k, slotSpec{"storage.wardrobe", "wardrobe", "storage", false, true, 0.9, 1, 1}),
		mkSlot(t, k, slotSpec{"storage.dresser", "dresser", "storage", false, false, 0.4, 0, 1}),
	}
	return Input{
		Room: room, Slots: slots, KB: k, Score: testScore,
		Envelopes: map[string][]model.Envelope{
			"storage.wardrobe": {mkEnv("storage.wardrobe", 0, 1200, 600, 2200, 50000, "wardrobe.hinged")},
			"storage.dresser":  {mkEnv("storage.dresser", 0, 1000, 450, 850, 30000, "dresser")},
		},
	}
}

func TestLeavesThatFailTheValidatorAreRepairedOrDropped(t *testing.T) {
	in := pocketInput(t)
	res := mustSearch(t, in, Options{Beam: 500, NicheCap: 500})
	if len(res.Structures) == 0 {
		t.Fatalf("no structure, unplaced %+v", res.Unplaced)
	}
	if res.Stats.Repaired == 0 {
		t.Errorf("no leaf was repaired: %+v", res.Stats)
	}
	if res.Stats.ValidLeaves >= res.Stats.Leaves {
		t.Errorf("some leaves put the required wardrobe in the closed half and must be dropped: %+v", res.Stats)
	}
	for _, s := range res.Structures {
		if x := byID(t, s, "storage.wardrobe/0").Pose.XMM; x >= 1800 {
			t.Errorf("the wardrobe stands in the closed half at x = %d", x)
		}
		if has(s, "storage.dresser/0") && byID(t, s, "storage.dresser/0").Pose.XMM >= 1800 {
			t.Error("a dresser in the closed half should have been removed by repair")
		}
	}
}

func TestRepairRemovesTheCheapestNamedNodeFirst(t *testing.T) {
	in := pocketInput(t)
	p, err := newProblem(in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	// Wardrobe at the left wall, dresser and a second dresser-like item both
	// reported: the lower utility goes. Build three optional-capable items.
	mk := func(slot, inst int, id string, dependsOn string) *item {
		n := model.Node{ID: id, Slot: p.slots[slot].slot.ID, Role: p.slots[slot].slot.Role}
		if dependsOn != "" {
			n.Attach = model.Attachment{Kind: model.AttachBeside, Ref: dependsOn}
		}
		return &item{node: n, slot: slot, inst: inst}
	}
	wardrobe := mk(0, 0, "storage.wardrobe/0", "")
	dresser := mk(1, 0, "storage.dresser/0", "")
	items := []*item{wardrobe, dresser}

	named := func(ids ...string) []model.Violation { return []model.Violation{{Rule: "H6", Nodes: ids}} }
	if gone := p.repairVictim(items, named("storage.wardrobe/0", "storage.dresser/0")); !reflect.DeepEqual(gone, []bool{false, true}) {
		t.Errorf("victim = %v, want the dresser (the wardrobe is required)", gone)
	}
	if gone := p.repairVictim(items, named("storage.wardrobe/0", "door:0")); gone != nil {
		t.Errorf("victim = %v, a required node cannot be given up", gone)
	}
	if gone := p.repairVictim(items, named("door:0")); gone != nil {
		t.Errorf("victim = %v, nothing is named", gone)
	}
	locked := *dresser
	locked.fixed = true
	if gone := p.repairVictim([]*item{wardrobe, &locked}, named("storage.dresser/0")); gone != nil {
		t.Errorf("victim = %v, a locked node cannot be given up", gone)
	}
}

func TestClosureTakesLaterInstancesAndDependents(t *testing.T) {
	mk := func(slot, inst int, id, ref string) *item {
		return &item{node: model.Node{ID: id, Attach: model.Attachment{Ref: ref}}, slot: slot, inst: inst}
	}
	items := []*item{
		mk(0, 0, "bed", ""),
		mk(1, 0, "ns0", "bed"),
		mk(1, 1, "ns1", "bed"),
		mk(2, 0, "lamp", "ns0"), // depends on the first nightstand
		mk(3, 0, "wardrobe", ""),
	}
	tests := []struct {
		name  string
		seeds []int
		want  []bool
	}{
		{"the bed takes both nightstands and the lamp", []int{0}, []bool{true, true, true, true, false}},
		{"instance 0 takes instance 1 and its dependents", []int{1}, []bool{false, true, true, true, false}},
		{"the last instance goes alone", []int{2}, []bool{false, false, true, false, false}},
		{"unrelated nodes stay", []int{4}, []bool{false, false, false, false, true}},
		{"two seeds", []int{3, 4}, []bool{false, false, false, true, true}},
	}
	for _, tt := range tests {
		if got := closure(items, tt.seeds); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: closure = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// myopic prefers a bed at the left of the room while the structure is
// incomplete and one at the right once it is complete, like a score whose
// partial values mislead the beam.
func myopic(g *model.Graph) float64 {
	bedX := 0
	for _, n := range g.Nodes {
		if n.Role == "bed" {
			bedX = n.Pose.XMM
		}
	}
	if len(g.Nodes) < 4 {
		return float64(len(g.Nodes)) - float64(bedX)/10000
	}
	return float64(len(g.Nodes)) + float64(bedX)/10000
}

func TestLargeNeighbourhoodSearchRepairsWhatTheBeamMissed(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	in.Score = myopic
	res := mustSearch(t, in, Options{Beam: 1, NicheCap: 1, LNSTop: 1})
	if res.Stats.LNSAccepted == 0 {
		t.Fatalf("the greedy leaf can be improved by moving the bed, but nothing was accepted: %+v", res.Stats)
	}
	if res.Stats.Leaves != 1 {
		t.Fatalf("a beam of one has one leaf, got %d", res.Stats.Leaves)
	}
	if len(res.Structures) < 2 {
		t.Fatalf("the original leaf and the improvements are all kept: %d structures", len(res.Structures))
	}
	greedy := res.Structures[len(res.Structures)-1]
	best := res.Structures[0]
	if best.Score <= greedy.Score {
		t.Errorf("best %.4f is not better than the greedy leaf %.4f", best.Score, greedy.Score)
	}
	if byID(t, best, "sleep.bed.pair/0").Pose.XMM <= byID(t, greedy, "sleep.bed.pair/0").Pose.XMM {
		t.Error("the improved structure should have the bed further right")
	}
}

func TestNoLNSSwitchesTheImprovementOff(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	in.Score = myopic
	res := mustSearch(t, in, Options{Beam: 1, NicheCap: 1, LNSTop: 1, NoLNS: true})
	if res.Stats.LNSAccepted != 0 || len(res.Structures) != 1 {
		t.Fatalf("without LNS only the beam leaf remains, got %d structures and %+v", len(res.Structures), res.Stats)
	}
}

func TestLNSKeepsLockedNodes(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	in.Score = myopic
	bed := fixedBed()
	in.Fixed = []model.Node{bed}
	res := mustSearch(t, in, Options{Beam: 1, NicheCap: 1})
	for _, s := range res.Structures {
		if got := byID(t, s, "my-bed"); !reflect.DeepEqual(got, bed) {
			t.Errorf("a locked node moved: %+v", got)
		}
	}
}

func TestLNSDoesNotRepeatAMove(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	p, err := newProblem(in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	res := mustSearch(t, in, Options{LNSTop: 1, LNSIters: 1000})
	leaf, ok, _, err := p.settle(p.beam(p.fixed, p.mainDecisions(), 1)[0].items)
	if err != nil || !ok {
		t.Fatal(err, ok)
	}
	rng := rand.New(rand.NewSource(1))
	keys := map[string]bool{}
	for range 200 {
		if rm, ok := p.chooseRemoval(leaf.items, rng); ok {
			keys[rm.key] = true
		}
	}
	// 3 groups of slots and pairs of 4 nodes: far fewer moves than draws.
	if len(keys) == 0 || len(keys) > 40 {
		t.Errorf("%d distinct moves from 200 draws", len(keys))
	}
	if res.Stats.Expanded > 20000 {
		t.Errorf("1000 iterations expanded %d states: repeated moves are not skipped", res.Stats.Expanded)
	}
}

func TestChooseRemovalNeverTouchesLockedNodes(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	in.Fixed = []model.Node{fixedBed()}
	p, err := newProblem(in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	leaf, ok, _, err := p.settle(p.beam(p.fixed, p.mainDecisions(), 4)[0].items)
	if err != nil || !ok {
		t.Fatal(err, ok)
	}
	rng := rand.New(rand.NewSource(7))
	usable := 0
	for range 300 {
		rm, ok := p.chooseRemoval(leaf.items, rng)
		if !ok {
			continue
		}
		usable++
		for i, it := range leaf.items {
			if it.fixed && rm.gone[i] {
				t.Fatal("a removal includes the locked bed")
			}
		}
		// Nothing that refers to a removed node survives.
		for i, it := range leaf.items {
			if rm.gone[i] || it.node.Attach.Ref == "" {
				continue
			}
			for j, other := range leaf.items {
				if rm.gone[j] && other.node.ID == it.node.Attach.Ref {
					t.Fatalf("%s survives although its reference %s is removed", it.node.ID, other.node.ID)
				}
			}
		}
	}
	if usable == 0 {
		t.Error("every draw was unusable")
	}
}

// shelfInput is the pocket room with a required wardrobe and four optional
// shelves of different utility.
func shelfInput(t testing.TB) Input {
	in := pocketInput(t)
	k := in.KB
	in.Slots = in.Slots[:1]
	in.Envelopes = map[string][]model.Envelope{"storage.wardrobe": in.Envelopes["storage.wardrobe"]}
	for i, u := range []float64{0.4, 0.1, 0.3, 0.2} {
		id := "storage.shelf" + string(rune('a'+i))
		in.Slots = append(in.Slots, mkSlot(t, k, slotSpec{id, "shelving", "storage", false, false, u, 0, 1}))
		in.Envelopes[id] = []model.Envelope{mkEnv(id, 0, 600, 300, 1800, 18000, "shelving.open")}
	}
	return in
}

// freeItem is an item posed at a fixed place with the first envelope of its slot.
func freeItem(t testing.TB, p *problem, slot int, x, z, rot int) *item {
	t.Helper()
	info := &p.slots[slot]
	e := &info.envs[0]
	n := model.Node{ID: nodeID(info.slot.ID, 0), Slot: info.slot.ID, Role: info.slot.Role, Envelope: e.env.ID, Types: e.env.Types,
		DimsMM: e.env.DimsMM, Attach: model.Attachment{Kind: model.AttachFree, XMM: x, ZMM: z, RotDeg: rot}, Pose: model.Pose{XMM: x, ZMM: z, RotDeg: rot}}
	b, ok := p.locallyValid(nil, &n, &e.profile)
	if !ok {
		t.Fatalf("%s at (%d, %d) is not locally valid alone", n.ID, x, z)
	}
	return &item{node: n, slot: slot, envIdx: 0, cost: e.env.MinPriceKZT, body: b}
}

func TestRepairRemovesAtMostThreeNodes(t *testing.T) {
	p, err := newProblem(shelfInput(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	wardrobe := freeItem(t, p, 0, 600, 300, 0)
	// Shelves a to d in the closed right half, with utilities 0.4, 0.1, 0.3, 0.2.
	shelves := []*item{
		freeItem(t, p, 1, 2400, 150, 0),
		freeItem(t, p, 2, 3000, 150, 0),
		freeItem(t, p, 3, 3600, 150, 0),
		freeItem(t, p, 4, 3000, 2850, 180),
	}
	t.Run("three removals are enough", func(t *testing.T) {
		f, ok, repaired, err := p.settle(append([]*item{wardrobe}, shelves[:3]...))
		if err != nil || !ok || !repaired {
			t.Fatalf("settle: ok %v repaired %v err %v", ok, repaired, err)
		}
		if got := nodeIDs(f.structure); !reflect.DeepEqual(got, []string{"storage.wardrobe/0"}) {
			t.Errorf("nodes left = %v, want the wardrobe alone", got)
		}
	})
	t.Run("four are too many", func(t *testing.T) {
		if _, ok, _, err := p.settle(append([]*item{wardrobe}, shelves...)); err != nil || ok {
			t.Errorf("a leaf needing four removals must be discarded: ok %v err %v", ok, err)
		}
	})
	t.Run("a valid leaf is not touched", func(t *testing.T) {
		f, ok, repaired, err := p.settle([]*item{wardrobe})
		if err != nil || !ok || repaired || len(f.items) != 1 {
			t.Errorf("ok %v repaired %v err %v", ok, repaired, err)
		}
	})
}

func TestRepairOrderFollowsUtility(t *testing.T) {
	p, err := newProblem(shelfInput(t), Options{})
	if err != nil {
		t.Fatal(err)
	}
	wardrobe := freeItem(t, p, 0, 600, 300, 0)
	items := []*item{wardrobe,
		freeItem(t, p, 1, 2400, 150, 0), freeItem(t, p, 2, 3000, 150, 0), freeItem(t, p, 3, 3600, 150, 0), freeItem(t, p, 4, 3000, 2850, 180)}
	_, vs, err := p.resolve(items)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for len(vs) > 0 && len(order) < 4 {
		gone := p.repairVictim(items, vs)
		if gone == nil {
			break
		}
		for i, g := range gone {
			if g {
				order = append(order, items[i].node.ID)
			}
		}
		items = without(items, gone)
		if _, vs, err = p.resolve(items); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"storage.shelfb/0", "storage.shelfd/0", "storage.shelfc/0", "storage.shelfa/0"}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("removal order = %v, want lowest utility first %v", order, want)
	}
}

func TestRepairCascadesToDependents(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	p, err := newProblem(in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	res := mustSearch(t, in, Options{})
	full, ok := anyStructure(res, func(s Structure) bool { return len(s.Graph.Nodes) == 4 })
	if !ok {
		t.Fatal("no full structure")
	}
	items := itemsOf(t, p, full)
	// A violation naming the first nightstand: it goes together with the second
	// one, which may not outlive it, and what is left validates.
	kept, g, err := p.repair(items, []model.Violation{{Rule: "H5", Nodes: []string{"sleep.nightstand.pair/0"}}})
	if err != nil || kept == nil {
		t.Fatalf("repair: %v, %v", kept, err)
	}
	var ids []string
	for _, it := range kept {
		ids = append(ids, it.node.ID)
	}
	if want := []string{"sleep.bed.pair/0", "storage.wardrobe/0"}; !reflect.DeepEqual(ids, want) || len(g.Nodes) != 2 {
		t.Errorf("kept %v, want %v", ids, want)
	}
}

// itemsOf rebuilds the items of a structure's nodes (without bodies, which the tests that use it do not need).
func itemsOf(t testing.TB, p *problem, s Structure) []*item {
	t.Helper()
	var items []*item
	for _, n := range s.Graph.Nodes {
		si := p.slotIndex[n.Slot]
		inst := 0
		for _, c := range n.ID[len(n.Slot)+1:] {
			inst = inst*10 + int(c-'0')
		}
		items = append(items, &item{node: n, slot: si, inst: inst})
	}
	return items
}

func indexOf(items []*item, id string) int {
	for i, it := range items {
		if it.node.ID == id {
			return i
		}
	}
	return -1
}

func TestAnyOfZonesAllowACornerBed(t *testing.T) {
	// A single bed needs one free side only (any_of), so it may stand in a corner.
	k := testKB(t)
	slots := []model.Slot{mkSlot(t, k, slotSpec{"sleep.bed.solo", "bed", "sleep", true, true, 1.0, 1, 1})}
	envs := func(types ...string) map[string][]model.Envelope {
		return map[string][]model.Envelope{"sleep.bed.solo": {mkEnv("sleep.bed.solo", 0, 900, 2000, 900, 60000, types...)}}
	}
	room := rectRoom(1500, 2300) // 900 + one 500 mm side fits, two sides do not
	single := mustSearch(t, Input{Room: room, Slots: slots, KB: k, Score: testScore, Envelopes: envs("bed.single")}, Options{})
	if len(single.Structures) == 0 {
		t.Fatalf("a single bed fits a corner: unplaced %+v", single.Unplaced)
	}
	double := mustSearch(t, Input{Room: room, Slots: slots, KB: k, Score: testScore, Envelopes: envs("bed.double")}, Options{})
	if len(double.Structures) != 0 {
		t.Error("a double bed needs both sides free and cannot fit")
	}
	mixed := mustSearch(t, Input{Room: room, Slots: slots, KB: k, Score: testScore, Envelopes: envs("bed.single", "bed.double")}, Options{})
	if len(mixed.Structures) != 0 {
		t.Error("an envelope that may be a double bed loses the any_of key and needs both sides")
	}
}

func TestZoneOfAPlacedBodyBlocksLaterNodes(t *testing.T) {
	// 1500 mm deep: a TV unit against the far wall would stand in the sofa's
	// 450 mm leg zone, so it may not be placed opposite the sofa.
	in := livingRoomInput(t, rectRoom(4500, 1500))
	in.Slots = in.Slots[:3]
	res := mustSearch(t, in, Options{})
	if len(res.Structures) == 0 {
		t.Fatalf("no structure, unplaced %+v", res.Unplaced)
	}
	for _, s := range res.Structures {
		if has(s, "lounge.tv_stand/0") && byID(t, s, "lounge.tv_stand/0").Attach.Kind == model.AttachOpposite {
			t.Errorf("TV opposite the sofa intrudes into its zone: %+v", byID(t, s, "lounge.tv_stand/0"))
		}
	}
}

func TestLShapedRoom(t *testing.T) {
	in := realisticInput(t, syntheticProducts(), lShapedRoom(), model.Brief{Purpose: "bedroom", Occupants: 2, BudgetKZT: 900000})
	res := mustSearch(t, in, Options{})
	if len(res.Structures) == 0 {
		t.Fatalf("no structure in the L-shaped room, unplaced %+v", res.Unplaced)
	}
	walls := map[string]bool{}
	for _, s := range res.Structures {
		walls[s.Signature] = true
	}
	if len(walls) < 2 {
		t.Errorf("one signature only: %v", walls)
	}
}

func TestDeterministic(t *testing.T) {
	in := realisticInput(t, syntheticProducts(), bedroomRoom(), model.Brief{Purpose: "bedroom", Occupants: 2, BudgetKZT: 900000})
	first := mustSearch(t, in, Options{})
	if again := mustSearch(t, in, Options{}); !reflect.DeepEqual(first, again) {
		t.Fatal("two runs of the same input differ")
	}
	// The same envelopes inserted into the map in another order, and a copy of every slice.
	for seed := int64(1); seed <= 5; seed++ {
		shuffled := in
		shuffled.Envelopes = map[string][]model.Envelope{}
		ids := make([]string, 0, len(in.Slots))
		for _, s := range in.Slots {
			ids = append(ids, s.ID)
		}
		rand.New(rand.NewSource(seed)).Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
		for _, id := range ids {
			shuffled.Envelopes[id] = append([]model.Envelope(nil), in.Envelopes[id]...)
		}
		if got := mustSearch(t, shuffled, Options{}); !reflect.DeepEqual(first, got) {
			t.Fatalf("shuffled insertion order %d changes the result", seed)
		}
	}
}

func TestSeedChangesOnlyTheLargeNeighbourhoodSearch(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	in.Score = myopic
	a := mustSearch(t, in, Options{Beam: 1, NicheCap: 1, Seed: 1})
	b := mustSearch(t, in, Options{Beam: 1, NicheCap: 1, Seed: 1})
	if !reflect.DeepEqual(a, b) {
		t.Error("the same seed must give the same result")
	}
	c := mustSearch(t, in, Options{Beam: 1, NicheCap: 1, Seed: 99})
	if a.Stats.Expanded == 0 || c.Stats.Leaves != a.Stats.Leaves {
		t.Errorf("the beam does not depend on the seed: %+v vs %+v", a.Stats, c.Stats)
	}
}
