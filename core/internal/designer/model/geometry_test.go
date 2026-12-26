package model

import (
	"encoding/json"
	"math"
	"testing"
)

func rectRoom(w, l int) Room {
	return Room{Polygon: []Vec{{0, 0}, {w, 0}, {w, l}, {0, l}}, HeightMM: 2700}
}

func TestFrontDirMatchesThreeJS(t *testing.T) {
	cases := map[int][2]float64{0: {0, 1}, 90: {1, 0}, 180: {0, -1}, 270: {-1, 0}, -90: {-1, 0}, 450: {1, 0}}
	for rot, want := range cases {
		fx, fz := FrontDir(rot)
		if fx != want[0] || fz != want[1] {
			t.Errorf("FrontDir(%d) = (%v, %v), want %v", rot, fx, fz, want)
		}
	}
	fx, fz := FrontDir(45)
	if math.Abs(fx-math.Sqrt2/2) > 1e-9 || math.Abs(fz-math.Sqrt2/2) > 1e-9 {
		t.Errorf("FrontDir(45) = (%v, %v)", fx, fz)
	}
}

func TestLocalToWorld(t *testing.T) {
	// The local right-hand side (+x) of an item at rotation 0 is world +x;
	// at rotation 90 (front faces +x) it is world -z.
	p := Pose{XMM: 1000, ZMM: 2000}
	if x, z := LocalToWorld(p, 100, 10); x != 1100 || z != 2010 {
		t.Errorf("rot 0: got (%v, %v)", x, z)
	}
	p.RotDeg = 90
	if x, z := LocalToWorld(p, 100, 10); x != 1010 || z != 1900 {
		t.Errorf("rot 90: got (%v, %v)", x, z)
	}
	p.RotDeg = 180
	if x, z := LocalToWorld(p, 100, 10); x != 900 || z != 1990 {
		t.Errorf("rot 180: got (%v, %v)", x, z)
	}
	p.RotDeg = 270
	if x, z := LocalToWorld(p, 100, 10); x != 990 || z != 2100 {
		t.Errorf("rot 270: got (%v, %v)", x, z)
	}
}

func TestWorldAABBAgreesWithWorldQuad(t *testing.T) {
	local := Rect{-800, -450, 800, 450}
	for _, rot := range []int{0, 90, 180, 270} {
		p := Pose{XMM: 2000, ZMM: 1500, RotDeg: rot}
		r, ok := WorldAABB(p, local)
		if !ok {
			t.Fatalf("rot %d not cardinal", rot)
		}
		q := WorldQuad(p, local)
		minX, minZ, maxX, maxZ := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, c := range q {
			minX, maxX = math.Min(minX, c[0]), math.Max(maxX, c[0])
			minZ, maxZ = math.Min(minZ, c[1]), math.Max(maxZ, c[1])
		}
		if float64(r.X0) != minX || float64(r.Z0) != minZ || float64(r.X1) != maxX || float64(r.Z1) != maxZ {
			t.Errorf("rot %d: aabb %v, quad bounds (%v %v %v %v)", rot, r, minX, minZ, maxX, maxZ)
		}
	}
	if _, ok := WorldAABB(Pose{RotDeg: 15}, local); ok {
		t.Error("rot 15 must not be cardinal")
	}
}

func TestWallFramesOfRectangle(t *testing.T) {
	r := rectRoom(4000, 3500)
	// wall, inward normal, rotation of an item with its back to the wall
	want := []struct {
		nx, nz float64
		rot    int
		length float64
	}{
		{0, 1, 0, 4000},    // wall 0: z = 0, items face +z
		{-1, 0, 270, 3500}, // wall 1: x = 4000, items face -x
		{0, -1, 180, 4000}, // wall 2: z = 3500, items face -z
		{1, 0, 90, 3500},   // wall 3: x = 0, items face +x
	}
	for i, w := range want {
		f := r.Wall(i)
		if f.NormX != w.nx || f.NormZ != w.nz || f.RotDeg != w.rot || f.LengthMM != w.length || !f.AxisAligned {
			t.Errorf("wall %d: %+v", i, f)
		}
		// The local +x of an item against the wall runs along the wall direction.
		x, z := LocalToWorld(Pose{RotDeg: f.RotDeg}, 1, 0)
		if x != f.DirX || z != f.DirZ {
			t.Errorf("wall %d: local x (%v, %v) != wall dir (%v, %v)", i, x, z, f.DirX, f.DirZ)
		}
	}
	if !r.IsRectilinear() {
		t.Error("rectangle must be rectilinear")
	}
}

func TestNormalizeReversesClockwisePolygon(t *testing.T) {
	r := Room{Polygon: []Vec{{0, 0}, {0, 3500}, {4000, 3500}, {4000, 0}}}
	n, err := r.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if SignedArea2(n.Polygon) <= 0 {
		t.Errorf("not normalized: %v", n.Polygon)
	}
	for i := range n.Polygon {
		f := n.Wall(i)
		// a point 1 mm along the inward normal from the wall midpoint is inside the bounds
		mx := float64(f.Origin.X+f.End.X)/2 + f.NormX
		mz := float64(f.Origin.Z+f.End.Z)/2 + f.NormZ
		if mx < 0 || mx > 4000 || mz < 0 || mz > 3500 {
			t.Errorf("wall %d normal points outward", i)
		}
	}
	if _, err := (Room{Polygon: []Vec{{0, 0}, {1, 1}}}).Normalize(); err == nil {
		t.Error("two vertices must be rejected")
	}
}

func TestSideRectLocal(t *testing.T) {
	// 1600 x 2000 bed: front zone lies beyond local +z, right zone beyond local +x
	front, _ := SideRectLocal(1600, 2000, SideFront, 600)
	if front != (Rect{-800, 1000, 800, 1600}) {
		t.Errorf("front %v", front)
	}
	right, _ := SideRectLocal(1600, 2000, SideRight, 500)
	if right != (Rect{800, -1000, 1300, 1000}) {
		t.Errorf("right %v", right)
	}
	left, _ := SideRectLocal(1600, 2000, SideLeft, 500)
	if left != (Rect{-1300, -1000, -800, 1000}) {
		t.Errorf("left %v", left)
	}
	if _, err := SideRectLocal(1, 1, "top", 1); err == nil {
		t.Error("unknown side must fail")
	}
}

func TestJSONForms(t *testing.T) {
	in := `{"polygon_mm":[[0,0],[4000,0],[4000,3500],[0,3500]],"height_mm":2700,
	        "openings":[{"kind":"door","wall":2,"offset_mm":600,"width_mm":900,"opens":"in"}],
	        "obstacles":[{"id":"col","rect_mm":[0,0,300,300],"bottom_mm":0,"top_mm":2700}]}`
	var r Room
	if err := json.Unmarshal([]byte(in), &r); err != nil {
		t.Fatal(err)
	}
	if r.Polygon[2] != (Vec{4000, 3500}) || r.Obstacles[0].Rect != (Rect{0, 0, 300, 300}) || r.Openings[0].Wall != 2 {
		t.Errorf("decoded %+v", r)
	}
	out, _ := json.Marshal(r.Polygon[1])
	if string(out) != "[4000,0]" {
		t.Errorf("vec json %s", out)
	}
	b := Body{DimsMM: [3]int{2600, 1600, 900}, Rects: []Rect{{-1300, -800, 1300, 150}, {400, 150, 1300, 800}}, Mirror: true}
	got := b.LocalRects()
	if got[1] != (Rect{-1300, 150, -400, 800}) {
		t.Errorf("mirrored chaise %v", got[1])
	}
}
