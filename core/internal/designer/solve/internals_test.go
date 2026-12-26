package solve

import (
	"reflect"
	"strings"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/geom"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/roomx"
)

func mustProblem(t testing.TB, in Input, opt Options) *problem {
	t.Helper()
	p, err := newProblem(in, opt)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDecisionOrderPutsAnchorSlotsFirst(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	// Program order: bed (anchor), nightstands, wardrobe. Move the anchor to the end.
	in.Slots = []model.Slot{in.Slots[1], in.Slots[2], in.Slots[0]}
	p := mustProblem(t, in, Options{})
	if want := []int{2, 0, 1}; !reflect.DeepEqual(p.order, want) {
		t.Fatalf("order = %v, want the anchor slot first, then program order: %v", p.order, want)
	}
	want := []decision{{2, 0}, {0, 0}, {0, 1}, {1, 0}}
	if got := p.mainDecisions(); !reflect.DeepEqual(got, want) {
		t.Errorf("decisions = %v, want %v", got, want)
	}
}

func TestBoundsCountRequiredInstancesAtTheCheapestEnvelope(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	in.Envelopes["storage.wardrobe"] = []model.Envelope{
		mkEnv("storage.wardrobe", 0, 1800, 600, 2200, 90000, "wardrobe.hinged"),
		mkEnv("storage.wardrobe", 1, 1200, 600, 2200, 50000, "wardrobe.hinged"),
	}
	in.Slots[1].Required, in.Slots[1].CountMin = false, 1 // optional with count_min 1: not counted
	p := mustProblem(t, in, Options{})
	decs := p.mainDecisions() // bed, nightstand x2, wardrobe
	want := []int{100000 + 50000, 50000, 50000, 50000, 0}
	if got := p.bounds(decs); !reflect.DeepEqual(got, want) {
		t.Errorf("bounds = %v, want %v", got, want)
	}
}

func TestSignatures(t *testing.T) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	in.Slots = append(in.Slots, mkSlot(t, in.KB, slotSpec{"work.desk", "desk", "work", true, false, 0.8, 0, 2}))
	p := mustProblem(t, in, Options{})
	bed := &item{slot: 0, inst: 0, node: model.Node{Attach: model.Attachment{Kind: model.AttachWall, Wall: 2}}}
	desk0 := &item{slot: 3, inst: 0, node: model.Node{Attach: model.Attachment{Kind: model.AttachOpposite, Wall: 1}}}
	deskBeside := &item{slot: 3, inst: 1, node: model.Node{Attach: model.Attachment{Kind: model.AttachBeside, Ref: "x"}}}
	tests := []struct {
		name  string
		items []*item
		want  string
	}{
		{"nothing placed: every anchor instance is skipped", nil, "sleep.bed.pair/0@-;work.desk/0@-;work.desk/1@-;"},
		{"a wall and an opposite attachment name their wall", []*item{bed, desk0}, "sleep.bed.pair/0@2;work.desk/0@1;work.desk/1@-;"},
		{"a placed instance not on a wall has no entry", []*item{bed, desk0, deskBeside}, "sleep.bed.pair/0@2;work.desk/0@1;"},
	}
	for _, tt := range tests {
		if got := p.signatureOf(tt.items); got != tt.want {
			t.Errorf("%s: signature = %q, want %q", tt.name, got, tt.want)
		}
	}
	// The signature of a partial state lists only what is placed.
	if got := p.partialSignature([]*item{bed, desk0}); got != "sleep.bed.pair/0@2;work.desk/0@1;" {
		t.Errorf("partial signature = %q", got)
	}
	// Non-anchor items do not appear.
	wardrobe := &item{slot: 2, inst: 0, node: model.Node{Attach: model.Attachment{Kind: model.AttachWall, Wall: 0}}}
	if got := p.partialSignature([]*item{wardrobe}); got != "" {
		t.Errorf("a non-anchor slot has no signature entry: %q", got)
	}
}

func TestEncodingIsCanonical(t *testing.T) {
	a := &item{node: model.Node{ID: "b/0", Envelope: "e#1", Attach: model.Attachment{Kind: model.AttachWall, Wall: 1, AnchorMM: 500, Align: "start", Snap: "lattice"}}}
	b := &item{node: model.Node{ID: "a/0", Envelope: "e#0", Attach: model.Attachment{Kind: model.AttachBeside, Ref: "b/0", Side: "left", Align: "back"}}}
	if encodeItems([]*item{a, b}) != encodeItems([]*item{b, a}) {
		t.Error("the encoding of a structure must not depend on the order of its nodes")
	}
	c := *a
	c.node.Attach.AnchorMM = 600
	if encodeItems([]*item{a, b}) == encodeItems([]*item{&c, b}) {
		t.Error("a different anchor must give a different encoding")
	}
	d := *a
	d.node.Attach.Snap = "wall_center"
	if encodeNode(&a.node) == encodeNode(&d.node) {
		t.Error("the snap label is part of the node's encoding")
	}
	if !strings.HasPrefix(encodeItems([]*item{a, b}), "a/0=") {
		t.Errorf("nodes are sorted by id: %q", encodeItems([]*item{a, b}))
	}
}

func rc(x0, z0, x1, z1 int) model.Rect { return model.Rect{X0: x0, Z0: z0, X1: x1, Z1: z1} }

func TestVoidCellsAndInside(t *testing.T) {
	tests := []struct {
		name   string
		room   model.Room
		voids  int
		inside []model.Rect
		out    []model.Rect
	}{
		{"rectangle", rectRoom(4000, 3000), 0,
			[]model.Rect{rc(0, 0, 4000, 3000), rc(100, 100, 200, 200)},
			[]model.Rect{rc(-1, 0, 100, 100), rc(3900, 2900, 4001, 3000)}},
		{"L-shape", lShapedRoom(), 1,
			[]model.Rect{rc(0, 0, 5000, 2500), rc(0, 2500, 2800, 4500), rc(2000, 2000, 3000, 2500)},
			[]model.Rect{rc(2800, 2500, 3000, 3000), rc(2000, 2000, 3000, 3000), rc(4000, 2000, 5000, 3000)}},
		{"U-shape", uShapedRoom(), 1,
			[]model.Rect{rc(0, 3000, 1500, 4000), rc(3500, 3000, 5000, 4000), rc(1500, 1000, 3500, 1500)},
			[]model.Rect{rc(1500, 1500, 3500, 4000), rc(1400, 3000, 1600, 3500)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newRoomGeometry(tt.room, model.DefaultValidatorConfig())
			if len(g.voids) != tt.voids {
				t.Errorf("voids = %v, want %d", g.voids, tt.voids)
			}
			for _, r := range tt.inside {
				if !g.inside(geom.ExactShape(r)) {
					t.Errorf("%v should be inside", r)
				}
				if !geom.InsideRoom(tt.room.Polygon, geom.ExactShape(r)) {
					t.Errorf("%v: the geometry kernel disagrees", r)
				}
			}
			for _, r := range tt.out {
				if g.inside(geom.ExactShape(r)) {
					t.Errorf("%v should be outside", r)
				}
				if geom.InsideRoom(tt.room.Polygon, geom.ExactShape(r)) {
					t.Errorf("%v: the geometry kernel disagrees", r)
				}
			}
		})
	}
}

func TestInsideFallsBackToTheKernelForRotatedShapes(t *testing.T) {
	g := newRoomGeometry(rectRoom(4000, 3000), model.DefaultValidatorConfig())
	in := geom.WorldShape(model.Pose{XMM: 2000, ZMM: 1500, RotDeg: 45}, model.BBoxLocal(1000, 400))
	out := geom.WorldShape(model.Pose{XMM: 100, ZMM: 100, RotDeg: 45}, model.BBoxLocal(1000, 400))
	if !g.inside(in) || g.inside(out) {
		t.Error("rotated shapes must be tested by the geometry kernel")
	}
}

// bedroomProblem returns a problem and a placed wall-attached bed to build proposals against.
func bedroomProblem(t testing.TB) (*problem, *item) {
	p := mustProblem(t, bedroomInput(t, rectRoom(4000, 3500)), Options{})
	bed := freeItem(t, p, 0, 2000, 1000, 0)
	bed.node.Attach = model.Attachment{Kind: model.AttachWall, Wall: 0, AnchorMM: 2000, Align: "center"}
	return p, bed
}

func TestNeighbourAnchorsAreFlushToBothEdges(t *testing.T) {
	p, bed := bedroomProblem(t)
	e := &p.slots[2].envs[0] // wardrobe, 1800 wide
	var neighbours []model.Attachment
	for _, pr := range p.wallProposals(nil, []*item{bed}, e) {
		if pr.att.Snap == roomx.SnapBesideNode {
			neighbours = append(neighbours, pr.att)
		}
	}
	// The bed covers 1200..2800 along wall 0: a wardrobe ends at 1200 or starts at 2800.
	want := []model.Attachment{
		{Kind: model.AttachWall, Wall: 0, AnchorMM: 1200, Align: model.AlignEnd, Snap: roomx.SnapBesideNode},
		{Kind: model.AttachWall, Wall: 0, AnchorMM: 2800, Align: model.AlignStart, Snap: roomx.SnapBesideNode},
	}
	if !reflect.DeepEqual(neighbours, want) {
		t.Errorf("neighbour anchors = %+v, want %+v", neighbours, want)
	}
}

func TestAlongWallOnARotatedWall(t *testing.T) {
	p, _ := bedroomProblem(t)
	// On wall 1 (x = 4000) a 1000 wide item at z = 1500 covers 1000..2000 along the wall.
	it := &item{node: model.Node{DimsMM: [3]int{1000, 500, 800}, Pose: model.Pose{XMM: 3750, ZMM: 1500, RotDeg: 270}}}
	if from, to := p.alongWall(1, it); from != 1000 || to != 2000 {
		t.Errorf("alongWall = %d..%d", from, to)
	}
	// On wall 2 (z = 3500, running towards -x) the same x gives mirrored coordinates.
	it = &item{node: model.Node{DimsMM: [3]int{1000, 500, 800}, Pose: model.Pose{XMM: 1500, ZMM: 3250, RotDeg: 180}}}
	if from, to := p.alongWall(2, it); from != 2000 || to != 3000 {
		t.Errorf("alongWall = %d..%d", from, to)
	}
}

func TestRelativeProposalsFollowTheOptions(t *testing.T) {
	p, bed := bedroomProblem(t)
	ns := &p.slots[1].envs[0]
	got := besideProposals(nil, []*item{bed}, ns, p.slots[1].slot.Place[0])
	if len(got) != 2 || got[0].att.Side != "left" || got[1].att.Side != "right" || got[0].att.GapMM != 0 ||
		got[0].att.Ref != bed.node.ID || got[0].att.Align != "back" || got[0].ref != bed {
		t.Errorf("beside proposals = %+v", got)
	}
	opt := model.PlaceOption{Kind: model.AttachFrontOf, RefRole: "bed", Facing: "ref", GapMM: [2]int{350, 450}}
	front := frontOfProposals(nil, []*item{bed}, ns, opt)
	if len(front) != 2 || front[0].att.GapMM != 350 || front[1].att.GapMM != 450 || front[0].att.Facing != "ref" {
		t.Errorf("front_of proposals = %+v", front)
	}
	opt.GapMM = [2]int{100, 100}
	if got := frontOfProposals(nil, []*item{bed}, ns, opt); len(got) != 1 {
		t.Errorf("an empty gap range gives one proposal, got %d", len(got))
	}
	opt.RefRole = "sofa"
	if got := frontOfProposals(nil, []*item{bed}, ns, opt); len(got) != 0 {
		t.Errorf("no node of the reference role: %d proposals", len(got))
	}
}

func TestWallRequiredItemsKeepTheirBackOnAWall(t *testing.T) {
	p, bed := bedroomProblem(t)
	wardrobe := &p.slots[2].envs[0]
	if !requiresWall(wardrobe) {
		t.Fatal("hinged wardrobes require a wall")
	}
	beside := model.PlaceOption{Kind: model.AttachBeside, RefRole: "bed", Sides: []string{"left"}, Align: "back"}
	if got := besideProposals(nil, []*item{bed}, wardrobe, beside); len(got) != 1 {
		t.Errorf("beside a wall-attached reference with backs in line is allowed: %d", len(got))
	}
	front := beside
	front.Align = "front"
	if got := besideProposals(nil, []*item{bed}, wardrobe, front); len(got) != 0 {
		t.Errorf("fronts in line does not put the back on a wall: %d", len(got))
	}
	floating := freeItem(t, p, 0, 2000, 2000, 0) // attached by "free"
	if got := besideProposals(nil, []*item{floating}, wardrobe, beside); len(got) != 0 {
		t.Errorf("beside a reference that is not on a wall: %d", len(got))
	}
	if got := frontOfProposals(nil, []*item{bed}, wardrobe, model.PlaceOption{RefRole: "bed", GapMM: [2]int{0, 100}, Facing: "ref"}); len(got) != 0 {
		t.Errorf("front_of is dropped for items that need a wall: %d", len(got))
	}
	// Items that do not need a wall may stand in front of a reference.
	nightstand := &p.slots[1].envs[0]
	if requiresWall(nightstand) {
		t.Fatal("nightstands are free")
	}
}

func TestOppositeProposalsUseWallsFacingTheReference(t *testing.T) {
	p, bed := bedroomProblem(t) // the bed faces +z, so only wall 2 (z = 3500) faces it
	tv := &envInfo{env: model.Envelope{DimsMM: [3]int{1400, 400, 500}}, profile: p.slots[2].envs[0].profile}
	tv.profile.BackGapMM = 50
	got := p.oppositeProposals(nil, []*item{bed}, tv, model.PlaceOption{Kind: model.AttachOpposite, RefRole: "bed"})
	if len(got) != len(oppositeOffsetsMM) {
		t.Fatalf("%d proposals, want one wall times %d offsets", len(got), len(oppositeOffsetsMM))
	}
	for i, pr := range got {
		a := pr.att
		if a.Wall != 2 || a.OffsetMM != oppositeOffsetsMM[i] || a.GapMM != 50 || a.Ref != bed.node.ID {
			t.Errorf("proposal %d = %+v", i, a)
		}
	}
	if want := []int{0, 200, -200, 400, -400}; !reflect.DeepEqual(oppositeOffsetsMM[:], want) {
		t.Errorf("offsets = %v, want %v", oppositeOffsetsMM, want)
	}
}

// newTestState is a state whose last decision placed the bed on the given wall.
func newTestState(parent *state, p *problem, wall, rank int, score float64, key string) *state {
	bed := &item{slot: 0, inst: 0, node: model.Node{ID: "sleep.bed.pair/0", Attach: model.Attachment{Kind: model.AttachWall, Wall: wall}}}
	return &state{parent: parent, placed: bed, slot: 0, inst: 0, score: score, key: key, rank: rank}
}

func TestSelectBeamRanksByScoreThenCanonicalOrder(t *testing.T) {
	p := mustProblem(t, bedroomInput(t, rectRoom(4000, 3500)), Options{NicheCap: 100})
	root := &state{items: nil}
	children := []*state{
		newTestState(root, p, 0, 0, 1.0, "d"),
		newTestState(root, p, 0, 0, 2.0, "c"),
		newTestState(root, p, 0, 0, 1.0, "b"),
		newTestState(root, p, 0, 0, 1.0, "a"),
	}
	kept := p.selectBeam(children, 3)
	var keys []string
	for _, c := range kept {
		keys = append(keys, c.key)
	}
	// The best three by score: c (2.0), then a and b (tie: canonical order). Survivors are listed canonically.
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(keys, want) {
		t.Errorf("kept %v, want %v", keys, want)
	}
	for i, c := range kept {
		if c.rank != i {
			t.Errorf("rank of %s = %d, want %d", c.key, c.rank, i)
		}
	}
}

func TestSelectBeamLimitsStatesPerSignature(t *testing.T) {
	p := mustProblem(t, bedroomInput(t, rectRoom(4000, 3500)), Options{NicheCap: 2})
	root := &state{}
	var children []*state
	for i, wall := range []int{0, 0, 0, 1, 1, 2} {
		children = append(children, newTestState(root, p, wall, 0, float64(10-i), string(rune('a'+i))))
	}
	// Width 5 is contested by three signatures, so the cap decides who stays.
	kept := p.selectBeam(children, 5)
	perWall := map[int]int{}
	for _, c := range kept {
		perWall[c.placed.node.Attach.Wall]++
	}
	if want := map[int]int{0: 2, 1: 2, 2: 1}; !reflect.DeepEqual(perWall, want) {
		t.Errorf("states per wall = %v, want %v", perWall, want)
	}
	// The best of each signature is kept: a, b on wall 0, d, e on wall 1, f on wall 2.
	var keys []string
	for _, c := range kept {
		keys = append(keys, c.key)
	}
	if want := []string{"a", "b", "d", "e", "f"}; !reflect.DeepEqual(keys, want) {
		t.Errorf("kept %v, want %v", keys, want)
	}
}

func TestSelectBeamFillsSpareWidthBeyondTheCap(t *testing.T) {
	p := mustProblem(t, bedroomInput(t, rectRoom(4000, 3500)), Options{NicheCap: 2})
	root := &state{}
	var children []*state
	for i, wall := range []int{0, 0, 0, 1, 1, 2} {
		children = append(children, newTestState(root, p, wall, 0, float64(10-i), string(rune('a'+i))))
	}
	// Width 10 exceeds what the cap lets through (5), so the passed-over state c is kept too.
	var keys []string
	for _, c := range p.selectBeam(children, 10) {
		keys = append(keys, c.key)
	}
	if want := []string{"a", "b", "c", "d", "e", "f"}; !reflect.DeepEqual(keys, want) {
		t.Errorf("kept %v, want %v", keys, want)
	}
}

func TestSelectBeamOrdersByParentRankFirst(t *testing.T) {
	p := mustProblem(t, bedroomInput(t, rectRoom(4000, 3500)), Options{NicheCap: 100})
	first := &state{rank: 0, sig: ""}
	second := &state{rank: 1, sig: ""}
	kept := p.selectBeam([]*state{
		newTestState(second, p, 0, 0, 1, "a"),
		newTestState(first, p, 0, 0, 1, "z"),
	}, 2)
	// "z" comes from the parent that sorts first, so it precedes "a".
	if kept[0].key != "z" || kept[1].key != "a" {
		t.Errorf("order = %s, %s", kept[0].key, kept[1].key)
	}
}

func TestInsertPositionKeepsProgramOrder(t *testing.T) {
	items := []*item{{slot: 0, inst: 0}, {slot: 0, inst: 1}, {slot: 2, inst: 0}}
	for _, tt := range []struct {
		d    decision
		want int
	}{{decision{0, 2}, 2}, {decision{1, 0}, 2}, {decision{2, 1}, 3}, {decision{0, 0}, 0}} {
		if got := insertPosition(items, tt.d); got != tt.want {
			t.Errorf("insertPosition(%v) = %d, want %d", tt.d, got, tt.want)
		}
	}
	added := insertItem(items, 2, &item{slot: 1, inst: 0})
	if len(added) != 4 || added[2].slot != 1 || len(items) != 3 {
		t.Errorf("insertItem changed its input or misplaced the item: %v", added)
	}
}
