package score

import (
	"math"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

func TestTableMatchesSpec(t *testing.T) {
	want := []struct {
		id, fam string
		weight  float64
	}{
		{"utility", "function", 3}, {"relations", "function", 2},
		{"openness", "comfort", 2}, {"walkway", "comfort", 2}, {"door_clearance", "comfort", 1},
		{"snap", "design", 2}, {"slivers", "design", 2}, {"proportion", "design", 1},
		{"prefer", "design", 2}, {"balance", "design", 1},
		{"taste", "style_value", 2}, {"coherence", "style_value", 1}, {"budget_use", "style_value", 1},
		{"near", "wishes", 1},
	}
	if len(want) != nTerms {
		t.Fatalf("table has %d rows, want %d", nTerms, len(want))
	}
	s := newScorer(t, rectRoom(4000, 5000), "bedroom", nil)
	b := s.Full(graphOf(), nil)
	if len(b.Terms) != len(want) {
		t.Fatalf("%d terms, want %d", len(b.Terms), len(want))
	}
	for i, w := range want {
		g := b.Terms[i]
		if g.ID != w.id || g.Family != w.fam || g.Weight != w.weight {
			t.Errorf("term %d = %s/%s/%v, want %s/%s/%v", i, g.ID, g.Family, g.Weight, w.id, w.fam, w.weight)
		}
	}
}

func TestNearWish(t *testing.T) {
	brief := model.Brief{Purpose: "bedroom", Near: map[string]model.Vec{"bed": {X: 1000, Z: 1000}}}
	s, err := New(testKB(t), rectRoom(6000, 5000), brief, nil)
	if err != nil {
		t.Fatal(err)
	}
	near := func(n model.Node) Term { return termOf(t, s.Full(graphOf(n), nil), "near") }
	for _, c := range []struct {
		x    int
		want float64
	}{{1000, 1}, {2500, 0.5}, {4000, 0}, {5500, 0}} {
		if got := near(node("b", "", "bed", 1400, 2000, 900, c.x, 1000, 0)); !got.Applicable || math.Abs(got.Value-c.want) > 1e-12 {
			t.Errorf("bed at x %d: %+v, want %v", c.x, got, c.want)
		}
	}
	if got := near(node("d", "", "desk", 1200, 600, 750, 1000, 1000, 0)); got.Applicable {
		t.Errorf("a role without a wish is counted: %+v", got)
	}
}

func TestRamp(t *testing.T) {
	cases := []struct{ x, lo, hi, want float64 }{
		{0, 0.45, 0.70, 0}, {0.45, 0.45, 0.70, 0}, {0.575, 0.45, 0.70, 0.5}, {0.70, 0.45, 0.70, 1}, {2, 0.45, 0.70, 1},
		// mirror image: 1 at or below hi, 0 at or above lo
		{1000, 3000, 1000, 1}, {2000, 3000, 1000, 0.5}, {3000, 3000, 1000, 0}, {4000, 3000, 1000, 0},
		{5, 5, 5, 1}, {4, 5, 5, 0},
	}
	for _, c := range cases {
		if got := ramp(c.x, c.lo, c.hi); math.Abs(got-c.want) > 1e-12 {
			t.Errorf("ramp(%v, %v, %v) = %v, want %v", c.x, c.lo, c.hi, got, c.want)
		}
	}
}

func TestUtility(t *testing.T) {
	slots := []model.Slot{
		slot("a", "bed", 1.0, 1, 1),
		slot("b", "nightstand", 0.5, 0, 2),
		slot("c", "dresser", 0, 0, 1),
	}
	s := newScorer(t, rectRoom(4000, 5000), "bedroom", slots)
	n := func(id, sl string) model.Node { return node(id, sl, "x", 400, 400, 500, 0, 0, 0) }
	cases := []struct {
		name  string
		nodes []model.Node
		want  float64
	}{
		// nothing placed: 0
		{"empty", nil, 0},
		// (1.0 * 1/1) / (1.0 + 0.5 + 0) = 0.6667
		{"required only", []model.Node{n("1", "a")}, 1.0 / 1.5},
		// (1.0 + 0.5 * 1/2) / 1.5 = 0.8333
		{"one of two", []model.Node{n("1", "a"), n("2", "b")}, 1.25 / 1.5},
		// (1.0 + 0.5 * 2/2) / 1.5 = 1; the zero-utility slot adds nothing
		{"all", []model.Node{n("1", "a"), n("2", "b"), n("3", "b"), n("4", "c")}, 1},
		// a third nightstand beyond count_max does not count: still 1
		{"capped", []model.Node{n("1", "a"), n("2", "b"), n("3", "b"), n("4", "b")}, 1},
		// a node of an unknown slot is ignored
		{"unknown slot", []model.Node{n("1", "zzz")}, 0},
	}
	for _, c := range cases {
		wantValue(t, value(t, s, graphOf(c.nodes...), "utility"), c.want)
	}
	// Note states the counts: 3 of 4 slot items placed (a, b, b; c unplaced).
	got := value(t, s, graphOf(n("1", "a"), n("2", "b"), n("3", "b")), "utility")
	if got.Note != "3 of 4 slot items placed, utility 1.00" {
		t.Errorf("note = %q", got.Note)
	}
}

func TestUtilityNotApplicableWithoutUtility(t *testing.T) {
	s := newScorer(t, rectRoom(4000, 5000), "bedroom", []model.Slot{slot("a", "bed", 0, 0, 1)})
	wantNA(t, value(t, s, graphOf(), "utility"))
	s = newScorer(t, rectRoom(4000, 5000), "bedroom", nil)
	wantNA(t, value(t, s, graphOf(), "utility"))
}

func TestOpenness(t *testing.T) {
	// Room 4000 x 5000 = 20e6 mm2. A single node of area A leaves free = 1 - A / 20e6.
	s := newScorer(t, rectRoom(4000, 5000), "bedroom", nil)
	cases := []struct {
		name string
		w, d int
		want float64
	}{
		{"nothing", 0, 0, 1},            // free 1.00 -> 1
		{"free 0.70", 2000, 3000, 1},    // 6e6 / 20e6 = 0.30 -> free 0.70 -> 1
		{"free 0.68", 2000, 3200, 0.92}, // 6.4e6 / 20e6 = 0.32 -> free 0.68 -> 0.23 / 0.25 = 0.92
		{"free 0.60", 2000, 4000, 0.6},  // 8e6 / 20e6 = 0.40 -> free 0.60 -> 0.15 / 0.25 = 0.6
		{"free 0.575", 2500, 3400, 0.5}, // 8.5e6 / 20e6 = 0.425 -> free 0.575 -> 0.125 / 0.25 = 0.5
		{"free 0.50", 2000, 5000, 0.2},  // 10e6 / 20e6 = 0.50 -> 0.05 / 0.25 = 0.2
		{"free 0.45", 2200, 5000, 0},    // 11e6 / 20e6 = 0.55 -> free 0.45 -> 0
		{"over-full", 4000, 5000, 0},    // free 0 -> 0
	}
	for _, c := range cases {
		g := graphOf()
		if c.w > 0 {
			g = graphOf(node("n", "", "x", c.w, c.d, 500, 2000, 2500, 0))
		}
		wantValue(t, value(t, s, g, "openness"), c.want)
	}
	// A rotated node has the same area.
	g := graphOf(node("n", "", "x", 2000, 4000, 500, 2000, 2500, 90))
	wantValue(t, value(t, s, g, "openness"), 0.6)
	if got := value(t, s, g, "openness").Note; got != "free floor 60% of 20.0 m2" {
		t.Errorf("note = %q", got)
	}
}

func TestDoorClearance(t *testing.T) {
	// One door on wall 2 (z = 5000), centre (2000, 5000), width 900.
	room := rectRoom(4000, 5000, doorOn(2, 2000, 900))
	s := newScorer(t, room, "bedroom", nil)
	at := func(gap int) *model.Graph {
		// a 1000 x 500 box whose near edge is gap mm from the door centre
		return graphOf(node("n", "", "x", 1000, 500, 500, 2000, 5000-gap-250, 0))
	}
	cases := []struct {
		gap  int
		want float64
	}{
		{0, 0}, {300, 0}, {600, 0}, // ramp(d, 600, 1200) is 0 at 600 and below
		{900, 0.5}, {1200, 1}, {2000, 1},
	}
	for _, c := range cases {
		wantValue(t, value(t, s, at(c.gap), "door_clearance"), c.want)
	}
	// Nothing placed: no footprint near the door, so 1.
	wantValue(t, value(t, s, graphOf(), "door_clearance"), 1)
	// Distance is Euclidean to a corner: the box edge at x = 2000 + 300 and z = 5000 - 400
	// is hypot(300, 400) = 500 from the centre -> 0.
	g := graphOf(node("n", "", "x", 1000, 500, 500, 2300+500, 4600-250, 0))
	wantValue(t, value(t, s, g, "door_clearance"), 0)
	// Two doors: mean of ramp values. Second door on wall 1 (x = 4000) at z = 1000: box
	// at distance 900 from door 0 (0.5) and far from door 1 (1) -> 0.75.
	s2 := newScorer(t, rectRoom(4000, 5000, doorOn(2, 2000, 900), doorOn(1, 1000, 900)), "bedroom", nil)
	wantValue(t, value(t, s2, at(900), "door_clearance"), 0.75)
	if got := value(t, s2, at(900), "door_clearance").Note; got != "doors: 2, nearest item 900 mm from a door centre" {
		t.Errorf("note = %q", got)
	}
	// No doors: not applicable.
	s3 := newScorer(t, rectRoom(4000, 5000), "bedroom", nil)
	wantNA(t, value(t, s3, at(900), "door_clearance"))
	// A door on a wall that does not exist is ignored.
	s4 := newScorer(t, rectRoom(4000, 5000, doorOn(9, 2000, 900)), "bedroom", nil)
	wantNA(t, value(t, s4, at(900), "door_clearance"))
}

func TestBalance(t *testing.T) {
	// Room 4000 x 5000: centre (2000, 2500); 0.35 * half diagonal = 0.35 * hypot(4000, 5000) / 2 = 1120.55.
	s := newScorer(t, rectRoom(4000, 5000), "bedroom", nil)
	r := 0.35 * math.Hypot(4000, 5000) / 2
	one := func(x, z int) *model.Graph { return graphOf(node("n", "", "x", 1000, 1000, 1000, x, z, 0)) }
	wantValue(t, value(t, s, one(2000, 2500), "balance"), 1)
	wantValue(t, value(t, s, one(2560, 2500), "balance"), 1-560/r)
	wantValue(t, value(t, s, one(2000, 2500+1121), "balance"), 0) // beyond 0.35 half diagonal
	wantValue(t, value(t, s, one(0, 0), "balance"), 0)
	// Two nodes of volume 1 and 3 (x 1000 and 2000, z centred): centroid x = (1*1000 + 3*2000) / 4 = 1750,
	// distance 250 -> 1 - 250 / r.
	g := graphOf(
		node("a", "", "x", 1000, 1000, 1000, 1000, 2500, 0),
		node("b", "", "x", 1000, 1000, 3000, 2000, 2500, 0),
	)
	wantValue(t, value(t, s, g, "balance"), 1-250/r)
	if got := value(t, s, one(2250, 2500), "balance").Note; got != "mass centroid 250 mm from the room centre" {
		t.Errorf("note = %q", got)
	}
	wantNA(t, value(t, s, graphOf(), "balance"))
	wantNA(t, value(t, s, graphOf(node("n", "", "x", 1000, 1000, 0, 2000, 2500, 0)), "balance"))
}

func TestSnap(t *testing.T) {
	s := newScorer(t, rectRoom(4000, 5000), "bedroom", nil)
	n := func(snap string) model.Node { return onWall(node(snap, "", "x", 1000, 500, 500, 500, 250, 0), 0, snap) }
	cases := []struct {
		snap string
		want float64
	}{
		{"corner_start", 1}, {"corner_end", 1}, {"wall_center", 1}, {"window_center", 1}, {"beside_node", 1},
		{"opening_edge", 0.6}, {"segment_center", 0.6}, {"lattice", 0.2},
	}
	for _, c := range cases {
		wantValue(t, value(t, s, graphOf(n(c.snap)), "snap"), c.want)
	}
	// manual and unknown labels are not counted
	wantNA(t, value(t, s, graphOf(n("manual")), "snap"))
	wantNA(t, value(t, s, graphOf(n("")), "snap"))
	// mean of 1, 0.6 and 0.2, with a manual node ignored
	g := graphOf(n("corner_start"), n("opening_edge"), n("lattice"), n("manual"))
	wantValue(t, value(t, s, g, "snap"), 0.6)
	if got := value(t, s, g, "snap").Note; got != "3 wall items: clean 1, partial (0.6) 1, lattice (0.2) 1" {
		t.Errorf("note = %q", got)
	}
	// opposite: 1 with offset 0, 0.6 with an offset
	op := func(off int) model.Node {
		o := node("o", "", "x", 1000, 500, 500, 500, 250, 0)
		o.Attach = model.Attachment{Kind: model.AttachOpposite, Wall: 0, Ref: "r", OffsetMM: off}
		return o
	}
	wantValue(t, value(t, s, graphOf(op(0)), "snap"), 1)
	wantValue(t, value(t, s, graphOf(op(200)), "snap"), 0.6)
	// beside, front_of and free nodes are not counted
	wantNA(t, value(t, s, graphOf(kindOf(node("b", "", "x", 1000, 500, 500, 500, 250, 0), model.AttachBeside)), "snap"))
	// a wall index outside the room is not counted
	wantNA(t, value(t, s, graphOf(onWall(node("w", "", "x", 1000, 500, 500, 500, 250, 0), 7, "corner_start")), "snap"))
}

func TestSlivers(t *testing.T) {
	s := newScorer(t, rectRoom(4000, 5000), "bedroom", nil)
	// One 1000 wide item at x = a .. a + 1000 on wall 0: gaps a (when > 0) and 3000 - a.
	item := func(a int) *model.Graph {
		return graphOf(onWall(node("n", "", "x", 1000, 500, 500, a+500, 250, 0), 0, "lattice"))
	}
	cases := []struct {
		a    int
		want float64
	}{
		{0, 1},    // gap 0 is no gap; the other gap is 3000: 0 slivers of 1
		{50, 1},   // 50 is not inside the open interval (50, 300): 0 of 2
		{51, 0.5}, // 51: 1 of 2
		{299, 0.5},
		{300, 1},    // 300 is not a sliver
		{2949, 0.5}, // end gap 51
		{2950, 1},   // end gap 50
		{3000, 1},
	}
	for _, c := range cases {
		wantValue(t, value(t, s, item(c.a), "slivers"), c.want)
	}
	// Two items 200 apart and 1800 from the far end: gaps 200 (sliver), 1800 -> 0.5.
	g := graphOf(
		onWall(node("a", "", "x", 1000, 500, 500, 500, 250, 0), 0, "corner_start"),
		onWall(node("b", "", "x", 1000, 500, 500, 1700, 250, 0), 0, "lattice"),
	)
	wantValue(t, value(t, s, g, "slivers"), 0.5)
	if got := value(t, s, g, "slivers").Note; got != "1 of 2 wall gaps are slivers (50-300 mm)" {
		t.Errorf("note = %q", got)
	}
	// Order of the nodes does not matter.
	g.Nodes[0], g.Nodes[1] = g.Nodes[1], g.Nodes[0]
	wantValue(t, value(t, s, g, "slivers"), 0.5)
	// Flush items leave no gaps: not applicable.
	flush := graphOf(
		onWall(node("a", "", "x", 2000, 500, 500, 1000, 250, 0), 0, "corner_start"),
		onWall(node("b", "", "x", 2000, 500, 500, 3000, 250, 0), 0, "corner_end"),
	)
	wantNA(t, value(t, s, flush, "slivers"))
	// No wall nodes at all: not applicable.
	wantNA(t, value(t, s, graphOf(), "slivers"))
}

func TestSliversDoorAndOtherWalls(t *testing.T) {
	// A door on wall 0 at x 3000..4000 cuts it: the free segment is [0, 3000].
	// An item at x 1900..2900 leaves 100 to the door edge (sliver) and 1900 to the corner: 1 of 2.
	room := rectRoom(4000, 5000, doorOn(0, 3500, 1000))
	s := newScorer(t, room, "bedroom", nil)
	g := graphOf(onWall(node("n", "", "x", 1000, 500, 500, 2400, 250, 0), 0, "lattice"))
	wantValue(t, value(t, s, g, "slivers"), 0.5)
	// Without the door the end gap is 1100: no sliver.
	wantValue(t, value(t, newScorer(t, rectRoom(4000, 5000), "bedroom", nil), g, "slivers"), 1)
	// A free segment of exactly 300 mm is kept, one of 200 mm is dropped.
	room2 := rectRoom(4000, 5000, doorOn(0, 1850, 3700)) // door x 0..3700 leaves [3700, 4000]
	s2 := newScorer(t, room2, "bedroom", nil)
	g2 := graphOf(onWall(node("n", "", "x", 200, 500, 500, 3850, 250, 0), 0, "lattice")) // x 3750..3950: gaps 50 and 50
	wantValue(t, value(t, s2, g2, "slivers"), 1)                                         // 50 is not a sliver
	room3 := rectRoom(4000, 5000, doorOn(0, 1900, 3800))                                 // leaves 200: dropped
	wantNA(t, value(t, newScorer(t, room3, "bedroom", nil), g2, "slivers"))

	// Wall 1 (x = 4000) runs along +z from (4000, 0): an item with its back on it, rot 270,
	// occupies z 100..2100 -> gaps 100 (sliver) and 2900 -> 1 of 2.
	s3 := newScorer(t, rectRoom(4000, 5000), "bedroom", nil)
	w1 := graphOf(onWall(node("n", "", "x", 2000, 800, 500, 3600, 1100, 270), 1, "lattice"))
	wantValue(t, value(t, s3, w1, "slivers"), 0.5)
}

func TestProportion(t *testing.T) {
	// Wall 0 is 4000 long; the anchor's width over the wall length is x.
	slots := []model.Slot{
		{ID: "a", Role: "bed", Anchor: true, Utility: 1, CountMin: 1, CountMax: 1},
		{ID: "f", Role: "wardrobe", Utility: 1, CountMin: 1, CountMax: 1},
	}
	s := newScorer(t, rectRoom(4000, 5000), "bedroom", slots)
	anchor := func(w int) model.Node {
		return onWall(node("n", "a", "bed", w, 800, 500, w/2, 400, 0), 0, "corner_start")
	}
	cases := []struct {
		w    int
		want float64
	}{
		{600, 0},    // 0.15 -> 0
		{1000, 0.5}, // 0.25 -> (0.25-0.15)/0.20 = 0.5
		{1400, 1},   // 0.35
		{1600, 1},   // 0.40
		{3000, 1},   // 0.75
		{3500, 0.5}, // 0.875 -> (1.0-0.875)/0.25 = 0.5
		{4000, 0},   // 1.0 -> 0
		{200, 0},    // 0.05 -> 0
	}
	for _, c := range cases {
		wantValue(t, value(t, s, graphOf(anchor(c.w)), "proportion"), c.want)
	}
	// mean of 1 (0.40) and 0.5 (0.25): two anchors on different walls would need two slots; use one
	// anchor on wall 0 (1600 / 4000 = 0.4 -> 1) and one on wall 1 (1000 / 5000 = 0.2 -> 0.25).
	other := onWall(node("m", "a", "bed", 1000, 800, 500, 3600, 2500, 270), 1, "corner_start")
	g := graphOf(anchor(1600), other)
	wantValue(t, value(t, s, g, "proportion"), (1+0.25)/2)
	if got := value(t, s, g, "proportion").Note; got != "anchors: 2, width / wall length from 0.20 to 0.40" {
		t.Errorf("note = %q", got)
	}
	// Not counted: a non-anchor slot, a node that is not on a wall.
	wantNA(t, value(t, s, graphOf(onWall(node("w", "f", "wardrobe", 1600, 600, 2200, 800, 300, 0), 0, "corner_start")), "proportion"))
	wantNA(t, value(t, s, graphOf(kindOf(node("w", "a", "bed", 1600, 600, 500, 800, 300, 0), model.AttachBeside)), "proportion"))
}

func TestPrefer(t *testing.T) {
	room := rectRoom(4000, 5000, doorOn(2, 3000, 900), windowOn(0, 2000, 1000)) // door centre (1000, 5000); window strip x 1500..2500 at z=0
	wallOpt := func(h ...string) model.PlaceOption { return model.PlaceOption{Kind: model.AttachWall, Prefer: h} }
	slots := []model.Slot{
		slot("center", "bed", 1, 1, 1, wallOpt("wall_center")),
		slot("corner", "wardrobe", 1, 1, 1, wallOpt("corner")),
		slot("both", "sofa", 1, 1, 1, wallOpt("wall_center", "corner")),
		slot("window", "desk", 1, 1, 1, wallOpt("near_window")),
		slot("door", "tv_stand", 1, 1, 1, wallOpt("away_from_door")),
		slot("none", "armchair", 1, 1, 1, wallOpt()),
		// the first option of the group wins: beside has hints but a wall node never uses it
		slot("mixed", "shelving", 1, 1, 1, model.PlaceOption{Kind: model.AttachBeside, Prefer: []string{"corner"}}, wallOpt("wall_center")),
		// opposite and wall share the group in slot order
		slot("opp", "dresser", 1, 1, 1,
			model.PlaceOption{Kind: model.AttachOpposite, Prefer: []string{"wall_center"}},
			wallOpt("corner")),
		slot("unknown", "coffee_table", 1, 1, 1, wallOpt("sparkle")),
	}
	s := newScorer(t, room, "bedroom", slots)
	n := func(slotID, snap string) model.Node {
		return onWall(node("n", slotID, "x", 1000, 500, 500, 500, 250, 0), 0, snap)
	}
	one := func(n model.Node) Term { return value(t, s, graphOf(n), "prefer") }

	wantValue(t, one(n("center", "wall_center")), 1)
	wantValue(t, one(n("center", "corner_start")), 0)
	wantValue(t, one(n("corner", "corner_start")), 1)
	wantValue(t, one(n("corner", "corner_end")), 1)
	wantValue(t, one(n("corner", "wall_center")), 0)
	wantValue(t, one(n("both", "wall_center")), 1) // the best hint counts
	wantValue(t, one(n("both", "corner_end")), 1)
	wantValue(t, one(n("both", "lattice")), 0)
	wantNA(t, one(n("none", "wall_center")))
	wantNA(t, one(n("unknown", "wall_center")))
	wantNA(t, one(n("zzz", "wall_center")))
	wantValue(t, one(n("mixed", "wall_center")), 1)

	// near_window: window strip x 1500..2500, z = 0. A box x 1500..2500 with its near edge dz from the strip.
	atZ := func(dz int) model.Node {
		return onWall(node("n", "window", "desk", 1000, 500, 500, 2000, dz+250, 0), 0, "lattice")
	}
	wantValue(t, one(atZ(0)), 1)
	wantValue(t, one(atZ(1000)), 1)
	wantValue(t, one(atZ(2000)), 0.5)
	wantValue(t, one(atZ(3000)), 0)

	// away_from_door: door centre (1000, 5000); a node centre at distance d gives ramp(d, 1000, 2500).
	away := func(d int) model.Node {
		return onWall(node("n", "door", "tv_stand", 1000, 500, 500, 1000, 5000-d, 0), 0, "lattice")
	}
	wantValue(t, one(away(1000)), 0)
	wantValue(t, one(away(1750)), 0.5)
	wantValue(t, one(away(2500)), 1)

	// opposite node: the first wall-like option in slot order is the opposite option.
	opp := node("n", "opp", "dresser", 1000, 500, 500, 500, 250, 0)
	opp.Attach = model.Attachment{Kind: model.AttachOpposite, Wall: 0, Snap: "wall_center"}
	wantValue(t, one(opp), 1)

	// A beside node of a slot with no beside option has no hints.
	wantNA(t, one(kindOf(node("n", "center", "bed", 1000, 500, 500, 500, 250, 0), model.AttachBeside)))
	// free nodes have none either.
	wantNA(t, one(kindOf(node("n", "center", "bed", 1000, 500, 500, 500, 250, 0), model.AttachFree)))

	// Mean over nodes: 1 and 0 -> 0.5; the node without hints is not counted.
	g := graphOf(n("center", "wall_center"), n("corner", "wall_center"), n("none", "lattice"))
	got := value(t, s, g, "prefer")
	wantValue(t, got, 0.5)
	if got.Note != "items with hints: 2, fully satisfied: 1, mean 0.50" {
		t.Errorf("note = %q", got.Note)
	}

	// Without windows and doors the near_window and away_from_door hints cannot be satisfied.
	bare := newScorer(t, rectRoom(4000, 5000), "bedroom", slots)
	wantNA(t, termOf(t, bare.Full(graphOf(atZ(0)), nil), "prefer"))
	wantNA(t, termOf(t, bare.Full(graphOf(away(1000)), nil), "prefer"))
}
