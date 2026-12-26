package score

import (
	"math"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

func TestNewErrors(t *testing.T) {
	if _, err := New(nil, rectRoom(4000, 5000), model.Brief{Purpose: "bedroom"}, nil); err == nil {
		t.Error("nil knowledge base accepted")
	}
	if _, err := New(testKB(t), rectRoom(4000, 5000), model.Brief{Purpose: "garage"}, nil); err == nil {
		t.Error("unknown purpose accepted")
	}
}

func TestPoints(t *testing.T) {
	cases := []struct {
		total float64
		want  int
	}{{0, 0}, {0.4949, 49}, {0.5, 50}, {0.7088, 71}, {1, 100}}
	for _, c := range cases {
		if got := (Breakdown{Total: c.total}).Points(); got != c.want {
			t.Errorf("Points(%v) = %d, want %d", c.total, got, c.want)
		}
	}
}

// With no door, no window and no nodes only utility (function) and openness (comfort)
// are applicable. In a bedroom the family weights are 0.35, 0.30, 0.15 and 0.20.
func TestFamiliesAndTotal(t *testing.T) {
	slots := []model.Slot{slot("a", "bed", 1, 1, 1)}
	s := newScorer(t, rectRoom(4000, 5000), "bedroom", slots)

	// function 0 (nothing placed), comfort 1 (empty room), design and style not applicable:
	// total = (0.35 * 0 + 0.30 * 1) / (0.35 + 0.30) = 0.4615
	b := s.Full(graphOf(), nil)
	if math.Abs(b.Total-0.30/0.65) > 1e-12 {
		t.Errorf("total = %v, want %v", b.Total, 0.30/0.65)
	}
	if len(b.Families) != 2 || b.Families["function"] != 0 || b.Families["comfort"] != 1 {
		t.Errorf("families = %v", b.Families)
	}
	if _, ok := b.Families["design"]; ok {
		t.Error("design family reported without an applicable term")
	}

	// With style {taste 1, coherence 0, budget use 0.5}: style_value = (2*1 + 1*0 + 1*0.5) / 4 = 0.625.
	// total = (0 + 0.30 + 0.20 * 0.625) / (0.35 + 0.30 + 0.20) = 0.425 / 0.85 = 0.5
	b = s.Full(graphOf(), &Style{Taste: 1, Coherence: 0, BudgetUse: 0.5})
	if math.Abs(b.Total-0.5) > 1e-12 || b.Points() != 50 {
		t.Errorf("total = %v, points %d, want 0.5 and 50", b.Total, b.Points())
	}
	if math.Abs(b.Families["style_value"]-0.625) > 1e-12 {
		t.Errorf("style_value = %v", b.Families["style_value"])
	}
	for _, id := range []string{"taste", "coherence", "budget_use"} {
		if !termOf(t, b, id).Applicable {
			t.Errorf("%s not applicable with a style", id)
		}
	}

	// Style values outside [0, 1] are clamped.
	b = s.Full(graphOf(), &Style{Taste: 7, Coherence: -3, BudgetUse: math.NaN()})
	if got := termOf(t, b, "taste").Value; got != 1 {
		t.Errorf("taste = %v", got)
	}
	if got := termOf(t, b, "coherence").Value; got != 0 {
		t.Errorf("coherence = %v", got)
	}
	if got := termOf(t, b, "budget_use").Value; got != 0 {
		t.Errorf("budget_use = %v", got)
	}

	// Nothing applicable at all: total 0, no families.
	empty := newScorer(t, model.Room{}, "bedroom", nil)
	if b := empty.Full(graphOf(), nil); b.Total != 0 || len(b.Families) != 0 {
		t.Errorf("empty = %+v", b)
	}
}

// reaggregate recomputes the total from the terms of a breakdown with the table weights, skipping
// the walkway term; it is an independent check of aggregate and of the Fast / Full identity.
func reaggregate(t *testing.T, b Breakdown, w map[string]float64) float64 {
	t.Helper()
	num, den := map[string]float64{}, map[string]float64{}
	for _, tm := range b.Terms {
		if tm.Applicable && tm.ID != "walkway" {
			num[tm.Family] += tm.Weight * tm.Value
			den[tm.Family] += tm.Weight
		}
	}
	var n, d float64
	for f := range num {
		n += w[f] * num[f] / den[f]
		d += w[f]
	}
	if d == 0 {
		return 0
	}
	return n / d
}

func sampleBedroom() (model.Room, []model.Slot, *model.Graph) {
	room := rectRoom(3200, 4200, doorOn(2, 1300, 900), windowOn(0, 2800, 800))
	slots := []model.Slot{
		{ID: "bed", Role: "bed", Anchor: true, Utility: 1, CountMin: 1, CountMax: 1, Place: []model.PlaceOption{wallPlace("wall_center")}},
		slot("ns", "nightstand", 0.35, 0, 2, model.PlaceOption{Kind: model.AttachBeside}),
		slot("wd", "wardrobe", 0.9, 1, 1, wallPlace("corner")),
		slot("desk", "desk", 0.8, 0, 1, wallPlace("near_window")),
	}
	g := graphOf(
		withTypes(onWall(node("bed", "bed", "bed", 1600, 2000, 500, 1000, 2100, 90), 3, "wall_center"), "bed.double"),
		kindOf(node("ns", "ns", "nightstand", 400, 400, 500, 200, 1100, 90), model.AttachBeside),
		withTypes(onWall(node("wd", "wd", "wardrobe", 1200, 600, 2200, 600, 3900, 180), 2, "corner_end"), "wardrobe.hinged"),
		withTypes(onWall(node("desk", "desk", "desk", 1000, 600, 750, 1600, 300, 0), 0, "lattice"), "desk.standard"),
	)
	return room, slots, g
}

func TestFastEqualsFullWithoutWalkway(t *testing.T) {
	room, slots, g := sampleBedroom()
	w := map[string]float64{"function": 0.35, "comfort": 0.30, "design": 0.15, "style_value": 0.20}
	s := newScorer(t, room, "bedroom", slots)

	partials := []*model.Graph{graphOf(), {Nodes: g.Nodes[:1]}, {Nodes: g.Nodes[:2]}, {Nodes: g.Nodes[:3]}, g}
	for i, p := range partials {
		fast := s.Fast(p)
		full := s.Full(p, nil)
		if want := reaggregate(t, full, w); math.Abs(fast-want) > 1e-12 {
			t.Errorf("partial %d: fast %v, re-aggregated full without walkway %v", i, fast, want)
		}
	}

	// In a room with no door walkway is not applicable, so the totals are identical bit for bit.
	noDoor := newScorer(t, rectRoom(3200, 4200, windowOn(0, 2800, 800)), "bedroom", slots)
	for i, p := range partials {
		if fast, full := noDoor.Fast(p), noDoor.Full(p, nil).Total; fast != full {
			t.Errorf("partial %d: fast %v != full %v", i, fast, full)
		}
	}
	// With a door the walkway term applies to Full only.
	if full := termOf(t, s.Full(g, nil), "walkway"); !full.Applicable {
		t.Error("walkway not applicable in Full")
	}
}

func TestDeterminism(t *testing.T) {
	room, slots, g := sampleBedroom()
	s := newScorer(t, room, "bedroom", slots)
	a, b := s.Full(g, nil), s.Full(g, nil)
	if a.Total != b.Total || s.Fast(g) != s.Fast(g) {
		t.Fatal("same graph scored differently")
	}
	for i := range a.Terms {
		if a.Terms[i] != b.Terms[i] {
			t.Fatalf("term %s differs between calls", a.Terms[i].ID)
		}
	}
	// Reverse and rotate the node order.
	n := len(g.Nodes)
	orders := [][]int{{3, 2, 1, 0}, {1, 2, 3, 0}, {2, 0, 3, 1}}
	for _, o := range orders {
		sh := &model.Graph{Nodes: make([]model.Node, n)}
		for i, j := range o {
			sh.Nodes[i] = g.Nodes[j]
		}
		if d := math.Abs(s.Full(sh, nil).Total - a.Total); d > 1e-12 {
			t.Errorf("order %v: total differs by %v", o, d)
		}
		if d := math.Abs(s.Fast(sh) - s.Fast(g)); d > 1e-12 {
			t.Errorf("order %v: fast differs by %v", o, d)
		}
	}
	// A fresh Scorer gives the same numbers.
	s2 := newScorer(t, room, "bedroom", slots)
	if s2.Full(g, nil).Total != a.Total {
		t.Error("a second Scorer disagrees")
	}
}

func TestOddInputDoesNotPanic(t *testing.T) {
	odd := []model.Room{
		{},
		{Polygon: []model.Vec{{X: 0, Z: 0}, {X: 100, Z: 0}}},
		rectRoom(4000, 5000, doorOn(0, 100, 0), doorOn(-1, 100, 900), windowOn(99, 0, 900), model.Opening{Kind: "arch", Wall: 0, WidthMM: 900}),
		rectRoom(0, 0),
		{Polygon: []model.Vec{{X: 0, Z: 0}, {X: 4000, Z: 0}, {X: 4000, Z: 3000}, {X: 0, Z: 5000}}, Openings: []model.Opening{doorOn(0, 1000, 900)}},
	}
	slots := []model.Slot{slot("a", "bed", 0, 0, 0), slot("b", "x", 1, 0, 3), slot("a", "dup", 1, 1, 1)}
	nodes := []model.Node{
		{},
		{ID: "r", Role: "mystery", Slot: "nope", DimsMM: [3]int{-5, 0, 0}, Pose: model.Pose{RotDeg: 37}},
		onWall(node("w", "a", "bed", 1000, 500, 500, 0, 0, 45), 99, "corner_start"),
		onWall(node("w2", "b", "bed", 1000, 500, 500, 0, 0, -90), -1, "lattice"),
		withTypes(node("t", "b", "bed", 1000, 500, 500, 10, 10, 0), "no.such.type", ""),
	}
	for i, room := range odd {
		s, err := New(testKB(t), room, model.Brief{Purpose: "bedroom"}, slots)
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range []*model.Graph{{}, {Nodes: nodes}, {Nodes: nodes[:1]}} {
			f := s.Fast(g)
			b := s.Full(g, &Style{})
			if math.IsNaN(f) || math.IsNaN(b.Total) || b.Total < 0 || b.Total > 1 {
				t.Errorf("room %d: fast %v total %v", i, f, b.Total)
			}
			for _, tm := range b.Terms {
				if math.IsNaN(tm.Value) || tm.Value < 0 || tm.Value > 1 {
					t.Errorf("room %d: %s = %v", i, tm.ID, tm.Value)
				}
			}
		}
	}
	// A nil slice of nodes in a graph, and a scorer without slots.
	s := newScorer(t, rectRoom(4000, 5000), "bedroom", nil)
	_ = s.Full(&model.Graph{}, nil)
}

func TestSlotWithoutUtilityDoesNotDivide(t *testing.T) {
	s := newScorer(t, rectRoom(4000, 5000), "bedroom", []model.Slot{slot("a", "bed", 0, 0, 0)})
	if b := s.Full(graphOf(node("n", "a", "bed", 1000, 500, 500, 500, 250, 0)), nil); math.IsNaN(b.Total) {
		t.Error("NaN total")
	}
}

func TestMonotonicity(t *testing.T) {
	room, slots, g := sampleBedroom()
	s := newScorer(t, room, "bedroom", slots)

	// Adding an optional item raises utility: drop the nightstand and put it back.
	without := &model.Graph{Nodes: append(append([]model.Node(nil), g.Nodes[:1]...), g.Nodes[2:]...)}
	if a, b := value(t, s, without, "utility").Value, value(t, s, g, "utility").Value; !(b > a) {
		t.Errorf("utility with the nightstand %v, without %v", b, a)
	}

	// Moving a desk next to the window raises relations and prefer.
	far := graphOf(node("desk", "desk", "desk", 1200, 600, 750, 400, 2200, 0))
	near := graphOf(node("desk", "desk", "desk", 1200, 600, 750, 2800, 300, 0))
	for _, g := range []*model.Graph{far, near} {
		g.Nodes[0] = onWall(g.Nodes[0], 0, "lattice")
	}
	for _, id := range []string{"relations", "prefer"} {
		if a, b := value(t, s, far, id).Value, value(t, s, near, id).Value; !(b > a) {
			t.Errorf("%s near the window %v, far %v", id, b, a)
		}
	}

	// Shrinking furniture raises openness.
	big := graphOf(node("n", "", "x", 2400, 3000, 500, 1600, 2100, 0))
	small := graphOf(node("n", "", "x", 1600, 2000, 500, 1600, 2100, 0))
	if a, b := value(t, s, big, "openness").Value, value(t, s, small, "openness").Value; !(b > a) {
		t.Errorf("openness small %v, big %v", b, a)
	}

	// A lattice snap scores below a corner snap.
	corner := graphOf(onWall(node("n", "", "x", 1000, 500, 500, 500, 250, 0), 0, "corner_start"))
	lattice := graphOf(onWall(node("n", "", "x", 1000, 500, 500, 500, 250, 0), 0, "lattice"))
	if a, b := value(t, s, lattice, "snap").Value, value(t, s, corner, "snap").Value; !(b > a) {
		t.Errorf("snap corner %v, lattice %v", b, a)
	}
	if s.Fast(corner) <= s.Fast(lattice) {
		t.Error("total does not prefer the corner snap")
	}
}

func TestFullIsRepeatableAfterFast(t *testing.T) {
	room, slots, g := sampleBedroom()
	s := newScorer(t, room, "bedroom", slots)
	want := s.Full(g, nil)
	s.Fast(graphOf())
	s.Fast(g)
	got := s.Full(g, nil)
	for i := range want.Terms {
		if want.Terms[i] != got.Terms[i] {
			t.Errorf("term %s changed after Fast calls: %+v vs %+v", want.Terms[i].ID, want.Terms[i], got.Terms[i])
		}
	}
}

func TestFastDoesNotAllocate(t *testing.T) {
	room, slots, g := sampleBedroom()
	s := newScorer(t, room, "bedroom", slots)
	s.Fast(g) // grow the scratch space
	if n := testing.AllocsPerRun(50, func() { s.Fast(g) }); n > 0 {
		t.Errorf("Fast allocates %v times per call", n)
	}
}
