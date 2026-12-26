package geom

import (
	"math"
	"math/rand"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

func rectPoly(w, l int) []model.Vec {
	return []model.Vec{{X: 0, Z: 0}, {X: w, Z: 0}, {X: w, Z: l}, {X: 0, Z: l}}
}

// lPoly is the L-shaped room with the notch x 2000..4000, z 2000..4000 cut out.
func lPoly() []model.Vec {
	return []model.Vec{{X: 0, Z: 0}, {X: 4000, Z: 0}, {X: 4000, Z: 2000}, {X: 2000, Z: 2000}, {X: 2000, Z: 4000}, {X: 0, Z: 4000}}
}

func quadRect(x0, z0, x1, z1 float64) Shape {
	return Shape{Q: model.Quad{{x0, z0}, {x1, z0}, {x1, z1}, {x0, z1}}}
}

func TestWorldShapeExactForCardinalRotations(t *testing.T) {
	local := model.Rect{X0: -500, Z0: -200, X1: 500, Z1: 200}
	for _, rot := range []int{0, 90, 180, 270, -90, 450} {
		s := WorldShape(model.Pose{XMM: 1000, ZMM: 1000, RotDeg: rot}, local)
		if !s.Exact {
			t.Errorf("rot %d should be exact", rot)
		}
	}
	if s := WorldShape(model.Pose{XMM: 1000, ZMM: 1000, RotDeg: 30}, local); s.Exact {
		t.Error("rot 30 should be a quad")
	}
	r := WorldShape(model.Pose{XMM: 1000, ZMM: 1000, RotDeg: 90}, local).R
	if want := (model.Rect{X0: 800, Z0: 500, X1: 1200, Z1: 1500}); r != want {
		t.Errorf("rot 90 rect = %v, want %v", r, want)
	}
}

func TestFootprintDropsEmptyRects(t *testing.T) {
	b := model.Body{DimsMM: [3]int{1000, 500, 700}, Rects: []model.Rect{{X0: 0, Z0: 0, X1: 0, Z1: 100}, {X0: 0, Z0: 0, X1: 100, Z1: 100}}}
	if got := Footprint(b); len(got) != 1 {
		t.Errorf("got %d shapes, want 1", len(got))
	}
	if got := Footprint(model.Body{DimsMM: [3]int{1000, 500, 700}}); len(got) != 1 || got[0].R != (model.Rect{X0: -500, Z0: -250, X1: 500, Z1: 250}) {
		t.Errorf("bounding box footprint = %v", got)
	}
}

func TestSideShape(t *testing.T) {
	b := model.Body{DimsMM: [3]int{1600, 2000, 900}, Pose: model.Pose{XMM: 2000, ZMM: 1000}}
	s, ok := SideShape(b, "right", 500)
	if !ok || s.R != (model.Rect{X0: 2800, Z0: 0, X1: 3300, Z1: 2000}) {
		t.Errorf("right zone = %v, %v", s.R, ok)
	}
	b.Pose.RotDeg = 90
	s, _ = SideShape(b, "left", 500) // left of a body facing +x is world +z
	if want := (model.Rect{X0: 1000, Z0: 1800, X1: 3000, Z1: 2300}); s.R != want {
		t.Errorf("rotated left zone = %v, want %v", s.R, want)
	}
	for _, c := range []struct {
		side  string
		depth int
	}{{"top", 500}, {"front", 0}, {"front", -5}} {
		if _, ok := SideShape(b, c.side, c.depth); ok {
			t.Errorf("SideShape(%q, %d) should be rejected", c.side, c.depth)
		}
	}
}

func TestOverlapExact(t *testing.T) {
	a := ExactShape(model.Rect{X0: 0, Z0: 0, X1: 100, Z1: 100})
	cases := []struct {
		name string
		b    model.Rect
		want bool
	}{
		{"inside", model.Rect{X0: 10, Z0: 10, X1: 20, Z1: 20}, true},
		{"overlap 1 mm", model.Rect{X0: 99, Z0: 0, X1: 200, Z1: 100}, true},
		{"touching edge", model.Rect{X0: 100, Z0: 0, X1: 200, Z1: 100}, false},
		{"touching corner", model.Rect{X0: 100, Z0: 100, X1: 200, Z1: 200}, false},
		{"apart", model.Rect{X0: 150, Z0: 0, X1: 200, Z1: 100}, false},
	}
	for _, c := range cases {
		b := ExactShape(c.b)
		if got := Overlap(a, b); got != c.want {
			t.Errorf("%s: Overlap = %v, want %v", c.name, got, c.want)
		}
		if got := Overlap(b, a); got != c.want {
			t.Errorf("%s: Overlap is not symmetric", c.name)
		}
	}
}

func TestOverlapQuadTolerance(t *testing.T) {
	a := quadRect(0, 0, 100, 100)
	if Overlap(a, quadRect(99.6, 0, 199.6, 100)) {
		t.Error("penetration 0.4 mm must not count")
	}
	if !Overlap(a, quadRect(99.4, 0, 199.4, 100)) {
		t.Error("penetration 0.6 mm must count")
	}
	// An exact rectangle and a quad go through the same float test.
	if !Overlap(ExactShape(model.Rect{X0: 0, Z0: 0, X1: 100, Z1: 100}), quadRect(50, 50, 150, 150)) {
		t.Error("mixed overlap not detected")
	}
}

func TestOverlapRotatedDiamond(t *testing.T) {
	a := ExactShape(model.Rect{X0: 1500, Z0: 750, X1: 2500, Z1: 1250})
	diamond := func(cx float64) Shape {
		return WorldShape(model.Pose{XMM: int(cx), ZMM: 1000, RotDeg: 45}, model.Rect{X0: -500, Z0: -500, X1: 500, Z1: 500})
	}
	if !Overlap(a, diamond(3200)) { // left corner at 3200 - 707.1 = 2492.9
		t.Error("diamond poking 7 mm into the rectangle must overlap")
	}
	if Overlap(a, diamond(3210)) { // left corner at 2502.9
		t.Error("diamond 3 mm clear of the rectangle must not overlap")
	}
}

func TestExtentsMeet(t *testing.T) {
	cases := []struct {
		a0, a1, b0, b1 int
		want           bool
	}{
		{0, 700, 500, 900, true},
		{0, 700, 700, 1100, false},
		{0, 700, 1200, 1600, false},
		{500, 900, 0, 700, true},
	}
	for _, c := range cases {
		if got := ExtentsMeet(c.a0, c.a1, c.b0, c.b1); got != c.want {
			t.Errorf("ExtentsMeet(%d,%d,%d,%d) = %v", c.a0, c.a1, c.b0, c.b1, got)
		}
	}
}

func TestInsideRoomExact(t *testing.T) {
	rectRoom, l := rectPoly(4000, 3500), lPoly()
	cases := []struct {
		name string
		poly []model.Vec
		r    model.Rect
		want bool
	}{
		{"inside", rectRoom, model.Rect{X0: 1000, Z0: 1000, X1: 2000, Z1: 1500}, true},
		{"flush with walls", rectRoom, model.Rect{X0: 0, Z0: 0, X1: 4000, Z1: 3500}, true},
		{"1 mm out", rectRoom, model.Rect{X0: -1, Z0: 0, X1: 1000, Z1: 500}, false},
		{"degenerate polygon", nil, model.Rect{X0: 0, Z0: 0, X1: 1, Z1: 1}, false},
		{"L: in the leg", l, model.Rect{X0: 500, Z0: 2500, X1: 1500, Z1: 3500}, true},
		{"L: across the notch", l, model.Rect{X0: 1500, Z0: 2500, X1: 2500, Z1: 3500}, false},
		{"L: touching the reflex vertex", l, model.Rect{X0: 1000, Z0: 2000, X1: 2000, Z1: 3000}, true},
		{"L: above the notch", l, model.Rect{X0: 3000, Z0: 1500, X1: 4000, Z1: 2000}, true},
		{"L: bar and leg together", l, model.Rect{X0: 500, Z0: 1500, X1: 1500, Z1: 2500}, true},
		{"L: past the leg end", l, model.Rect{X0: 500, Z0: 3500, X1: 1500, Z1: 4001}, false},
	}
	for _, c := range cases {
		if got := InsideRoom(c.poly, ExactShape(c.r)); got != c.want {
			t.Errorf("%s: InsideRoom = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestInsideRoomQuads(t *testing.T) {
	poly := rectPoly(4000, 3500)
	if !InsideRoom(poly, quadRect(-0.3, 0, 1000, 500)) {
		t.Error("0.3 mm out is within tolerance")
	}
	if InsideRoom(poly, quadRect(-0.7, 0, 1000, 500)) {
		t.Error("0.7 mm out is outside")
	}
	diamond := WorldShape(model.Pose{XMM: 1800, ZMM: 1800, RotDeg: 45}, model.Rect{X0: -500, Z0: -500, X1: 500, Z1: 500})
	if InsideRoom(lPoly(), diamond) {
		t.Error("a diamond covering the reflex vertex is not inside the L-shaped room")
	}
	if !InsideRoom(poly, diamond) {
		t.Error("the same diamond is inside a rectangular room")
	}
}

func TestWallStrip(t *testing.T) {
	room := model.Room{Polygon: rectPoly(4000, 3500)}
	strip := func(wall, off, width, depth int) model.Rect {
		w, ok := WallOf(room, wall)
		if !ok {
			t.Fatalf("wall %d missing", wall)
		}
		s, ok := WallStrip(w, off, width, depth)
		if !ok || !s.Exact {
			t.Fatalf("strip wall %d: ok=%v exact=%v", wall, ok, s.Exact)
		}
		return s.R
	}
	cases := []struct {
		wall int
		want model.Rect
	}{
		{0, model.Rect{X0: 550, Z0: 0, X1: 1450, Z1: 900}},
		{1, model.Rect{X0: 3100, Z0: 550, X1: 4000, Z1: 1450}},
		{2, model.Rect{X0: 2550, Z0: 2600, X1: 3450, Z1: 3500}}, // centre x = 4000 - 1000
		{3, model.Rect{X0: 0, Z0: 2050, X1: 900, Z1: 2950}},     // centre z = 3500 - 1000
	}
	for _, c := range cases {
		if got := strip(c.wall, 1000, 900, 900); got != c.want {
			t.Errorf("wall %d strip = %v, want %v", c.wall, got, c.want)
		}
	}
	if got := strip(0, 1000, 901, 500); got != (model.Rect{X0: 549, Z0: 0, X1: 1451, Z1: 500}) {
		t.Errorf("odd width is rounded outwards: %v", got)
	}
	w, _ := WallOf(room, 0)
	if _, ok := WallStrip(w, 1000, 0, 500); ok {
		t.Error("zero width must be rejected")
	}
	if _, ok := WallStrip(w, 1000, 900, 0); ok {
		t.Error("zero depth must be rejected")
	}
}

func TestWallOfRejectsBadIndex(t *testing.T) {
	room := model.Room{Polygon: rectPoly(1000, 1000)}
	for _, i := range []int{-1, 4, 100} {
		if _, ok := WallOf(room, i); ok {
			t.Errorf("wall %d should not exist", i)
		}
	}
	if _, ok := WallOf(model.Room{}, 0); ok {
		t.Error("empty room has no walls")
	}
}

func TestWallStripOnDiagonalWallIsQuad(t *testing.T) {
	room := model.Room{Polygon: []model.Vec{{X: 0, Z: 0}, {X: 4000, Z: 0}, {X: 4000, Z: 3000}, {X: 0, Z: 3500}}}
	w, _ := WallOf(room, 2)
	s, ok := WallStrip(w, 2000, 1000, 500)
	if !ok || s.Exact {
		t.Fatalf("diagonal strip: ok=%v exact=%v", ok, s.Exact)
	}
	// Every corner of the strip is on the wall line or on its inner side.
	for _, c := range s.Q {
		if side(point{4000, 3000}, point{0, 3500}, c, 0.01) < 0 {
			t.Errorf("corner %v is outside the wall", c)
		}
	}
}

func TestOverlapSymmetricRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	random := func() Shape {
		w, d := 2*(50+rng.Intn(500)), 2*(50+rng.Intn(500))
		p := model.Pose{XMM: rng.Intn(2000), ZMM: rng.Intn(2000), RotDeg: rng.Intn(360)}
		if rng.Intn(2) == 0 {
			p.RotDeg = 90 * rng.Intn(4)
		}
		return WorldShape(p, model.BBoxLocal(w, d))
	}
	overlaps := 0
	for i := 0; i < 2000; i++ {
		a, b := random(), random()
		if Overlap(a, b) != Overlap(b, a) {
			t.Fatalf("Overlap not symmetric for %+v and %+v", a, b)
		}
		if Overlap(a, b) {
			overlaps++
		}
		if !Overlap(a, a) {
			t.Fatalf("a shape must overlap itself: %+v", a)
		}
	}
	if overlaps == 0 || overlaps == 2000 {
		t.Errorf("degenerate sample: %d overlaps of 2000", overlaps)
	}
}

func TestDivisionHelpers(t *testing.T) {
	cases := []struct{ a, b, floor, ceil int }{
		{7, 2, 3, 4}, {-7, 2, -4, -3}, {6, 3, 2, 2}, {-6, 3, -2, -2}, {0, 5, 0, 0}, {1, 50, 0, 1},
	}
	for _, c := range cases {
		if got := floorDiv(c.a, c.b); got != c.floor {
			t.Errorf("floorDiv(%d,%d) = %d, want %d", c.a, c.b, got, c.floor)
		}
		if got := ceilDiv(c.a, c.b); got != c.ceil {
			t.Errorf("ceilDiv(%d,%d) = %d, want %d", c.a, c.b, got, c.ceil)
		}
	}
}

func TestShapeBounds(t *testing.T) {
	s := WorldShape(model.Pose{XMM: 0, ZMM: 0, RotDeg: 45}, model.Rect{X0: -500, Z0: -500, X1: 500, Z1: 500})
	x0, z0, x1, z1 := s.Bounds()
	h := 500 * math.Sqrt2
	for _, v := range [][2]float64{{x0, -h}, {z0, -h}, {x1, h}, {z1, h}} {
		if math.Abs(v[0]-v[1]) > 1e-9 {
			t.Errorf("bounds %v %v %v %v, want +-%v", x0, z0, x1, z1, h)
		}
	}
}
