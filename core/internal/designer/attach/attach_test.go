package attach

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

func rectRoom() model.Room {
	return model.Room{Polygon: []model.Vec{{X: 0, Z: 0}, {X: 4000, Z: 0}, {X: 4000, Z: 3500}, {X: 0, Z: 3500}}}
}

// lRoom is an L-shape: a 6000 x 2000 arm on top and a 3000 x 2000 arm below
// its left half. Walls 2 and 3 are the two walls of the notch.
func lRoom() model.Room {
	return model.Room{Polygon: []model.Vec{
		{X: 0, Z: 0}, {X: 6000, Z: 0}, {X: 6000, Z: 2000}, {X: 3000, Z: 2000}, {X: 3000, Z: 4000}, {X: 0, Z: 4000},
	}}
}

func node(id string, w, d int, a model.Attachment) model.Node {
	return model.Node{ID: id, DimsMM: [3]int{w, d, 800}, Attach: a}
}

func free(id string, w, d, x, z, rot int) model.Node {
	return node(id, w, d, model.Attachment{Kind: model.AttachFree, XMM: x, ZMM: z, RotDeg: rot})
}

func mustPose(t *testing.T, room model.Room, n model.Node, ref *model.Node) model.Pose {
	t.Helper()
	p, err := PoseOf(room, n, ref)
	if err != nil {
		t.Fatalf("PoseOf(%s): %v", n.ID, err)
	}
	return p
}

func aabb(t *testing.T, n model.Node, p model.Pose) model.Rect {
	t.Helper()
	r, ok := model.WorldAABB(p, model.BBoxLocal(n.DimsMM[0], n.DimsMM[1]))
	if !ok {
		t.Fatalf("%s: rotation %d is not cardinal", n.ID, p.RotDeg)
	}
	return r
}

// span projects a world rectangle on the axis (ax, az) through origin o and
// returns the covered interval.
func span(r model.Rect, o model.Vec, ax, az float64) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, c := range [4][2]int{{r.X0, r.Z0}, {r.X1, r.Z0}, {r.X1, r.Z1}, {r.X0, r.Z1}} {
		v := float64(c[0]-o.X)*ax + float64(c[1]-o.Z)*az
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	return lo, hi
}

// toLocal converts the world rectangle of a cardinal item into the local frame
// of the pose p (the inverse of model.LocalToWorld).
func toLocal(r model.Rect, p model.Pose) model.Rect {
	fx, fz := model.FrontDir(p.RotDeg)
	conv := func(x, z int) (int, int) {
		dx, dz := float64(x-p.XMM), float64(z-p.ZMM)
		return int(math.Round(dx*fz - dz*fx)), int(math.Round(dx*fx + dz*fz))
	}
	ax, az := conv(r.X0, r.Z0)
	bx, bz := conv(r.X1, r.Z1)
	return model.Rect{X0: min(ax, bx), Z0: min(az, bz), X1: max(ax, bx), Z1: max(az, bz)}
}

// separation is the signed distance between two rectangles on the axis where
// they are further apart; negative means they overlap on both axes.
func separation(a, b model.Rect) int {
	return max(a.X0-b.X1, b.X0-a.X1, a.Z0-b.Z1, b.Z0-a.Z1)
}

func TestWallRectangle(t *testing.T) {
	room := rectRoom()
	const w, d = 1000, 600
	wallRot := []int{0, 270, 180, 90}
	for wall := 0; wall < 4; wall++ {
		wf := room.Wall(wall)
		for _, align := range []string{"start", "center", "end", ""} {
			for _, gap := range []int{0, 30} {
				n := node("w", w, d, model.Attachment{Kind: model.AttachWall, Wall: wall, AnchorMM: 1500, Align: align, GapMM: gap})
				p := mustPose(t, room, n, nil)
				if p.RotDeg != wallRot[wall] {
					t.Errorf("wall %d: rot %d, want %d", wall, p.RotDeg, wallRot[wall])
				}
				r := aabb(t, n, p)
				// Depth direction: the back lies on the wall plus the gap.
				tlo, thi := span(r, wf.Origin, wf.NormX, wf.NormZ)
				if int(tlo) != gap || int(thi) != gap+d {
					t.Errorf("wall %d align %q gap %d: depth span [%v, %v], want [%d, %d]", wall, align, gap, tlo, thi, gap, gap+d)
				}
				// Along the wall: start/end are flush to the anchor, centre is centred.
				slo, shi := span(r, wf.Origin, wf.DirX, wf.DirZ)
				switch align {
				case "start", "":
					if slo != 1500 {
						t.Errorf("wall %d start: low edge %v, want 1500", wall, slo)
					}
				case "center":
					if slo+shi != 3000 {
						t.Errorf("wall %d center: span [%v, %v] not centred on 1500", wall, slo, shi)
					}
				case "end":
					if shi != 1500 {
						t.Errorf("wall %d end: high edge %v, want 1500", wall, shi)
					}
				}
			}
		}
	}
}

func TestWallRectangleExactBoxes(t *testing.T) {
	room := rectRoom()
	cases := []struct {
		name string
		wall int
		want model.Rect
	}{
		{"wall 0", 0, model.Rect{X0: 700, Z0: 30, X1: 1700, Z1: 630}},
		{"wall 1", 1, model.Rect{X0: 3370, Z0: 700, X1: 3970, Z1: 1700}},
		{"wall 2", 2, model.Rect{X0: 2300, Z0: 2870, X1: 3300, Z1: 3470}},
		{"wall 3", 3, model.Rect{X0: 30, Z0: 1800, X1: 630, Z1: 2800}},
	}
	for _, c := range cases {
		n := node("w", 1000, 600, model.Attachment{Kind: model.AttachWall, Wall: c.wall, AnchorMM: 700, Align: "start", GapMM: 30})
		if got := aabb(t, n, mustPose(t, room, n, nil)); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestWallCornersFlush(t *testing.T) {
	room := rectRoom()
	// anchor 0 + start is the first corner, anchor = length + end the second.
	first := node("a", 1000, 600, model.Attachment{Kind: model.AttachWall, Wall: 0, AnchorMM: 0, Align: "start"})
	if got := aabb(t, first, mustPose(t, room, first, nil)); got.X0 != 0 || got.Z0 != 0 {
		t.Errorf("first corner: %+v", got)
	}
	last := node("b", 1000, 600, model.Attachment{Kind: model.AttachWall, Wall: 0, AnchorMM: 4000, Align: "end"})
	if got := aabb(t, last, mustPose(t, room, last, nil)); got.X1 != 4000 || got.Z0 != 0 {
		t.Errorf("second corner: %+v", got)
	}
}

func TestWallLShape(t *testing.T) {
	room := lRoom()
	// Item 1000 x 600, align start, anchor 200, back on the wall.
	cases := []struct {
		wall int
		rot  int
		want model.Rect
	}{
		{0, 0, model.Rect{X0: 200, Z0: 0, X1: 1200, Z1: 600}},
		{1, 270, model.Rect{X0: 5400, Z0: 200, X1: 6000, Z1: 1200}},
		{2, 180, model.Rect{X0: 4800, Z0: 1400, X1: 5800, Z1: 2000}}, // notch wall facing -z
		{3, 270, model.Rect{X0: 2400, Z0: 2200, X1: 3000, Z1: 3200}}, // notch wall facing -x
		{4, 180, model.Rect{X0: 1800, Z0: 3400, X1: 2800, Z1: 4000}},
		{5, 90, model.Rect{X0: 0, Z0: 2800, X1: 600, Z1: 3800}},
	}
	for _, c := range cases {
		n := node("w", 1000, 600, model.Attachment{Kind: model.AttachWall, Wall: c.wall, AnchorMM: 200, Align: "start"})
		p := mustPose(t, room, n, nil)
		if p.RotDeg != c.rot {
			t.Errorf("wall %d: rot %d, want %d", c.wall, p.RotDeg, c.rot)
		}
		if got := aabb(t, n, p); got != c.want {
			t.Errorf("wall %d: got %+v, want %+v", c.wall, got, c.want)
		}
	}
}

// refFixture is a 2000 x 1000 reference at (2000, 1500) with each rotation.
func refFixture(rot int) model.Node {
	n := free("ref", 2000, 1000, 2000, 1500, rot)
	n.Pose = model.Pose{XMM: 2000, ZMM: 1500, RotDeg: rot}
	return n
}

func TestBeside(t *testing.T) {
	room := rectRoom()
	const w, d, gap = 500, 400, 50
	for _, rot := range []int{0, 90, 180, 270} {
		ref := refFixture(rot)
		refBox := model.BBoxLocal(2000, 1000)
		for _, side := range []string{"left", "right"} {
			for _, align := range []string{"back", "front", "center", ""} {
				n := node("n", w, d, model.Attachment{Kind: model.AttachBeside, Ref: "ref", Side: side, Align: align, GapMM: gap})
				p := mustPose(t, room, n, &ref)
				if p.RotDeg != rot {
					t.Errorf("rot %d: node rot %d", rot, p.RotDeg)
				}
				world := aabb(t, n, p)
				if got := separation(world, aabb(t, ref, ref.Pose)); got != gap {
					t.Errorf("rot %d %s %q: gap %d, want %d", rot, side, align, got, gap)
				}
				loc := toLocal(world, ref.Pose)
				if side == "right" && loc.X0-refBox.X1 != gap {
					t.Errorf("rot %d right %q: local gap %d", rot, align, loc.X0-refBox.X1)
				}
				if side == "left" && refBox.X0-loc.X1 != gap {
					t.Errorf("rot %d left %q: local gap %d", rot, align, refBox.X0-loc.X1)
				}
				switch align {
				case "back", "":
					if loc.Z0 != refBox.Z0 {
						t.Errorf("rot %d %s back: backs differ %d vs %d", rot, side, loc.Z0, refBox.Z0)
					}
				case "front":
					if loc.Z1 != refBox.Z1 {
						t.Errorf("rot %d %s front: fronts differ %d vs %d", rot, side, loc.Z1, refBox.Z1)
					}
				case "center":
					if loc.Z0+loc.Z1 != 0 {
						t.Errorf("rot %d %s center: local z span [%d, %d]", rot, side, loc.Z0, loc.Z1)
					}
				}
			}
		}
	}
}

func TestBesideZeroGapDoesNotOverlap(t *testing.T) {
	ref := refFixture(90)
	n := node("n", 500, 400, model.Attachment{Kind: model.AttachBeside, Ref: "ref", Side: "right", Align: "front"})
	box := aabb(t, n, mustPose(t, rectRoom(), n, &ref))
	if separation(box, aabb(t, ref, ref.Pose)) != 0 {
		t.Errorf("zero gap: boxes %+v and %+v should touch", box, aabb(t, ref, ref.Pose))
	}
}

func TestFrontOf(t *testing.T) {
	room := rectRoom()
	const w, d, gap, offset = 400, 300, 100, 200
	for _, rot := range []int{0, 90, 180, 270} {
		ref := refFixture(rot)
		refBox := model.BBoxLocal(2000, 1000)
		for _, facing := range []string{"same", "ref", ""} {
			n := node("n", w, d, model.Attachment{Kind: model.AttachFrontOf, Ref: "ref", GapMM: gap, OffsetMM: offset, Facing: facing})
			p := mustPose(t, room, n, &ref)
			wantRot := rot
			if facing == "ref" {
				wantRot = model.NormRot(rot + 180)
			}
			if p.RotDeg != wantRot {
				t.Errorf("rot %d facing %q: rot %d, want %d", rot, facing, p.RotDeg, wantRot)
			}
			world := aabb(t, n, p)
			if got := separation(world, aabb(t, ref, ref.Pose)); got != gap {
				t.Errorf("rot %d facing %q: gap %d, want %d", rot, facing, got, gap)
			}
			loc := toLocal(world, ref.Pose)
			if loc.Z0-refBox.Z1 != gap {
				t.Errorf("rot %d facing %q: local gap %d", rot, facing, loc.Z0-refBox.Z1)
			}
			if loc.X0+loc.X1 != 2*offset {
				t.Errorf("rot %d facing %q: lateral centre %d, want %d", rot, facing, (loc.X0+loc.X1)/2, offset)
			}
		}
	}
}

func TestOpposite(t *testing.T) {
	room := rectRoom()
	// For each wall the sofa looks at it from the middle of the room.
	for wall := 0; wall < 4; wall++ {
		wf := room.Wall(wall)
		sofa := free("sofa", 2000, 900, 1800, 1600, model.NormRot(wf.RotDeg+180))
		sofa.Pose = model.Pose{XMM: 1800, ZMM: 1600, RotDeg: sofa.Attach.RotDeg}
		for _, offset := range []int{0, 300, -250} {
			n := node("tv", 1200, 400, model.Attachment{Kind: model.AttachOpposite, Ref: "sofa", Wall: wall, OffsetMM: offset, GapMM: 20})
			p := mustPose(t, room, n, &sofa)
			if p.RotDeg != wf.RotDeg {
				t.Errorf("wall %d: rot %d, want %d", wall, p.RotDeg, wf.RotDeg)
			}
			r := aabb(t, n, p)
			tlo, _ := span(r, wf.Origin, wf.NormX, wf.NormZ)
			if tlo != 20 {
				t.Errorf("wall %d: back at %v from wall, want 20", wall, tlo)
			}
			slo, shi := span(r, wf.Origin, wf.DirX, wf.DirZ)
			sofaAxis := float64(sofa.Pose.XMM-wf.Origin.X)*wf.DirX + float64(sofa.Pose.ZMM-wf.Origin.Z)*wf.DirZ
			if (slo+shi)/2 != sofaAxis+float64(offset) {
				t.Errorf("wall %d offset %d: centre %v, want %v", wall, offset, (slo+shi)/2, sofaAxis+float64(offset))
			}
		}
	}
}

func TestOppositeRequiresFacingWall(t *testing.T) {
	room := rectRoom()
	tv := node("tv", 1200, 400, model.Attachment{Kind: model.AttachOpposite, Ref: "sofa", Wall: 0})
	for _, rot := range []int{0, 90, 270} { // 180 faces wall 0; the others look away or along it
		sofa := free("sofa", 2000, 900, 1500, 1600, rot)
		sofa.Pose = model.Pose{XMM: 1500, ZMM: 1600, RotDeg: rot}
		_, err := PoseOf(room, tv, &sofa)
		if err == nil || !strings.Contains(err.Error(), "tv") || !strings.Contains(err.Error(), "does not face") {
			t.Errorf("sofa rot %d: err = %v, want a does-not-face error naming tv", rot, err)
		}
	}
}

func TestFreeNormalizesRotation(t *testing.T) {
	for in, want := range map[int]int{0: 0, -90: 270, 450: 90, 360: 0} {
		p := mustPose(t, rectRoom(), free("f", 400, 400, 10, -20, in), nil)
		if p != (model.Pose{XMM: 10, ZMM: -20, RotDeg: want}) {
			t.Errorf("free rot %d: %+v", in, p)
		}
	}
}

func TestNonCardinalReference(t *testing.T) {
	room := rectRoom()
	ref := free("ref", 2000, 1000, 2000, 2000, 30)
	ref.Pose = model.Pose{XMM: 2000, ZMM: 2000, RotDeg: 30}
	// Local x axis (cos 30, -sin 30), front (sin 30, cos 30).
	cases := []struct {
		name         string
		a            model.Attachment
		wantX, wantZ float64
		wantRot      int
	}{
		// lx 200, lz 500+100+200: x = 2000+200*0.8660+800*0.5, z = 2000-200*0.5+800*0.8660
		{"front_of same", model.Attachment{Kind: model.AttachFrontOf, Ref: "ref", GapMM: 100, OffsetMM: 200}, 2573.205, 2592.820, 30},
		{"front_of ref", model.Attachment{Kind: model.AttachFrontOf, Ref: "ref", GapMM: 100, OffsetMM: 200, Facing: "ref"}, 2573.205, 2592.820, 210},
		// lx 1000+50+200 = 1250, lz 0: x = 2000+1250*0.8660, z = 2000-1250*0.5
		{"beside right center", model.Attachment{Kind: model.AttachBeside, Ref: "ref", Side: "right", Align: "center", GapMM: 50}, 3082.532, 1375, 30},
	}
	for _, c := range cases {
		n := node("n", 400, 400, c.a)
		p := mustPose(t, room, n, &ref)
		if math.Abs(float64(p.XMM)-c.wantX) > 1 || math.Abs(float64(p.ZMM)-c.wantZ) > 1 || p.RotDeg != c.wantRot {
			t.Errorf("%s: got %+v, want (%.1f, %.1f, %d)", c.name, p, c.wantX, c.wantZ, c.wantRot)
		}
	}
}

func TestRoundMM(t *testing.T) {
	for in, want := range map[float64]int{2.5: 3, -2.5: -3, 2.4: 2, -2.4: -2, 0.5: 1, -0.5: -1} {
		if got := roundMM(in); got != want {
			t.Errorf("roundMM(%v) = %d, want %d", in, got, want)
		}
	}
}

func TestPoseOfReferenceArgument(t *testing.T) {
	room := rectRoom()
	ref := refFixture(0)
	cases := []struct {
		name string
		n    model.Node
		ref  *model.Node
	}{
		{"beside without ref", node("n", 400, 400, model.Attachment{Kind: model.AttachBeside, Side: "left"}), nil},
		{"front_of without ref", node("n", 400, 400, model.Attachment{Kind: model.AttachFrontOf}), nil},
		{"opposite without ref", node("n", 400, 400, model.Attachment{Kind: model.AttachOpposite}), nil},
		{"wall with ref", node("n", 400, 400, model.Attachment{Kind: model.AttachWall}), &ref},
		{"free with ref", free("n", 400, 400, 0, 0, 0), &ref},
	}
	for _, c := range cases {
		if _, err := PoseOf(room, c.n, c.ref); err == nil || !strings.Contains(err.Error(), `"n"`) {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
}

// ---------- Derive, Order ----------

func poses(g *model.Graph) map[string]model.Pose {
	m := make(map[string]model.Pose, len(g.Nodes))
	for _, n := range g.Nodes {
		m[n.ID] = n.Pose
	}
	return m
}

func mustDerive(t *testing.T, g *model.Graph) {
	t.Helper()
	if err := Derive(g); err != nil {
		t.Fatalf("Derive: %v", err)
	}
}

func bedroom() *model.Graph {
	return &model.Graph{Room: rectRoom(), Nodes: []model.Node{
		node("lamp", 300, 300, model.Attachment{Kind: model.AttachBeside, Ref: "stand", Side: "right", Align: "center", GapMM: 20}),
		node("stand", 500, 400, model.Attachment{Kind: model.AttachBeside, Ref: "bed", Side: "right", Align: "back", GapMM: 50}),
		node("bed", 1600, 2000, model.Attachment{Kind: model.AttachWall, Wall: 0, AnchorMM: 2000, Align: "center"}),
		node("desk", 1200, 600, model.Attachment{Kind: model.AttachWall, Wall: 2, AnchorMM: 0, Align: "start"}),
		node("chair", 500, 500, model.Attachment{Kind: model.AttachFrontOf, Ref: "desk", GapMM: 100, Facing: "ref"}),
	}}
}

func TestDeriveChains(t *testing.T) {
	g := bedroom()
	mustDerive(t, g)
	p := poses(g)
	// Bed centred on x 2000, back on wall 0.
	if p["bed"] != (model.Pose{XMM: 2000, ZMM: 1000, RotDeg: 0}) {
		t.Errorf("bed: %+v", p["bed"])
	}
	// Stand right of the bed: left edge 2800 + 50, back flush with the bed's.
	if p["stand"] != (model.Pose{XMM: 3100, ZMM: 200, RotDeg: 0}) {
		t.Errorf("stand: %+v", p["stand"])
	}
	// Lamp right of the stand: stand right edge 3350 + 20 + 150, centred on z 200.
	if p["lamp"] != (model.Pose{XMM: 3520, ZMM: 200, RotDeg: 0}) {
		t.Errorf("lamp: %+v", p["lamp"])
	}
	// Desk on wall 2 (rot 180) starting at the first corner of that wall (x 4000).
	if p["desk"] != (model.Pose{XMM: 3400, ZMM: 3200, RotDeg: 180}) {
		t.Errorf("desk: %+v", p["desk"])
	}
	// Chair in front of the desk (towards -z), turned back at it (rot 0).
	if p["chair"] != (model.Pose{XMM: 3400, ZMM: 2550, RotDeg: 0}) {
		t.Errorf("chair: %+v", p["chair"])
	}
}

func TestDeriveIndependentOfSliceOrder(t *testing.T) {
	forward := bedroom()
	mustDerive(t, forward)
	reversed := bedroom()
	for i, j := 0, len(reversed.Nodes)-1; i < j; i, j = i+1, j-1 {
		reversed.Nodes[i], reversed.Nodes[j] = reversed.Nodes[j], reversed.Nodes[i]
	}
	mustDerive(t, reversed)
	if !reflect.DeepEqual(poses(forward), poses(reversed)) {
		t.Errorf("poses differ:\n%v\n%v", poses(forward), poses(reversed))
	}
}

func TestOrder(t *testing.T) {
	g := &model.Graph{Nodes: []model.Node{
		node("c", 400, 400, model.Attachment{Kind: model.AttachBeside, Ref: "b", Side: "left"}),
		node("b", 400, 400, model.Attachment{Kind: model.AttachBeside, Ref: "a", Side: "left"}),
		node("a", 400, 400, model.Attachment{Kind: model.AttachWall}),
		node("d", 400, 400, model.Attachment{Kind: model.AttachWall}),
	}}
	got, err := Order(g)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{2, 1, 0, 3}; !reflect.DeepEqual(got, want) {
		t.Errorf("Order = %v, want %v", got, want)
	}
	// Independent nodes keep their slice order.
	ind := &model.Graph{Nodes: []model.Node{
		node("x", 400, 400, model.Attachment{Kind: model.AttachWall}),
		node("y", 400, 400, model.Attachment{Kind: model.AttachFree}),
		node("z", 400, 400, model.Attachment{Kind: model.AttachWall}),
	}}
	if got, _ := Order(ind); !reflect.DeepEqual(got, []int{0, 1, 2}) {
		t.Errorf("independent Order = %v", got)
	}
}

// swapGraph has a flush item, a centred item and a neighbour pair.
func swapGraph(sofaW, tableW, bedW int) *model.Graph {
	return &model.Graph{Room: rectRoom(), Nodes: []model.Node{
		node("sofa", sofaW, 900, model.Attachment{Kind: model.AttachWall, Wall: 0, AnchorMM: 0, Align: "start", GapMM: 10}),
		node("table", tableW, 600, model.Attachment{Kind: model.AttachWall, Wall: 2, AnchorMM: 2000, Align: "center"}),
		node("bed", bedW, 2000, model.Attachment{Kind: model.AttachWall, Wall: 3, AnchorMM: 3500, Align: "end"}),
		node("stand", 400, 400, model.Attachment{Kind: model.AttachBeside, Ref: "bed", Side: "left", Align: "back", GapMM: 40}),
	}}
}

func TestSwapKeepsAttachmentInvariants(t *testing.T) {
	for _, widths := range [][3]int{{2000, 1600, 1600}, {2400, 1200, 1800}, {1400, 2000, 1400}} {
		g := swapGraph(widths[0], widths[1], widths[2])
		mustDerive(t, g)
		byID := map[string]model.Node{}
		for _, n := range g.Nodes {
			byID[n.ID] = n
		}
		sofa := aabb(t, byID["sofa"], byID["sofa"].Pose)
		if sofa.X0 != 0 || sofa.Z0 != 10 {
			t.Errorf("widths %v: sofa not flush: %+v", widths, sofa)
		}
		table := aabb(t, byID["table"], byID["table"].Pose)
		if table.X0+table.X1 != 4000 || table.Z1 != 3500 {
			t.Errorf("widths %v: table not centred on the wall: %+v", widths, table)
		}
		bed := aabb(t, byID["bed"], byID["bed"].Pose)
		stand := aabb(t, byID["stand"], byID["stand"].Pose)
		// Wall 3 runs towards -z from z 3500, so anchor 3500 + end is z 0.
		if bed.Z0 != 0 || bed.X0 != 0 {
			t.Errorf("widths %v: bed off its anchor: %+v", widths, bed)
		}
		if separation(stand, bed) != 40 {
			t.Errorf("widths %v: stand/bed gap %d, want 40", widths, separation(stand, bed))
		}
	}
}

func TestSwapReDerivesInPlace(t *testing.T) {
	g := swapGraph(2000, 1600, 1600)
	mustDerive(t, g)
	before := poses(g)
	g.Nodes[0].DimsMM[0] = 2400 // wider sofa
	mustDerive(t, g)
	after := poses(g)
	if after["sofa"].XMM != 1200 || before["sofa"].XMM != 1000 {
		t.Errorf("sofa centre %d -> %d, want 1000 -> 1200", before["sofa"].XMM, after["sofa"].XMM)
	}
	if after["table"] != before["table"] {
		t.Errorf("unrelated table moved: %+v -> %+v", before["table"], after["table"])
	}
}

func TestDeriveErrors(t *testing.T) {
	wall := func(id string) model.Node {
		return node(id, 400, 400, model.Attachment{Kind: model.AttachWall, Wall: 0})
	}
	cases := []struct {
		name  string
		nodes []model.Node
		want  string
	}{
		{"cycle", []model.Node{wall("ok"),
			node("a", 400, 400, model.Attachment{Kind: model.AttachBeside, Ref: "b", Side: "left"}),
			node("b", 400, 400, model.Attachment{Kind: model.AttachFrontOf, Ref: "a"})}, "cycle"},
		{"self reference", []model.Node{node("a", 400, 400, model.Attachment{Kind: model.AttachFrontOf, Ref: "a"})}, "cycle"},
		{"missing ref", []model.Node{node("a", 400, 400, model.Attachment{Kind: model.AttachFrontOf, Ref: "ghost"})}, "ghost"},
		{"empty ref", []model.Node{node("a", 400, 400, model.Attachment{Kind: model.AttachFrontOf})}, "does not exist"},
		{"duplicate id", []model.Node{wall("a"), wall("a")}, "duplicate"},
		{"wall index high", []model.Node{node("a", 400, 400, model.Attachment{Kind: model.AttachWall, Wall: 4})}, "out of range"},
		{"wall index negative", []model.Node{node("a", 400, 400, model.Attachment{Kind: model.AttachWall, Wall: -1})}, "out of range"},
		{"opposite wall index", []model.Node{free("s", 400, 400, 0, 0, 0),
			node("a", 400, 400, model.Attachment{Kind: model.AttachOpposite, Ref: "s", Wall: 9})}, "out of range"},
		{"bad kind", []model.Node{node("a", 400, 400, model.Attachment{Kind: "under"})}, "unknown attachment kind"},
		{"empty kind", []model.Node{node("a", 400, 400, model.Attachment{})}, "unknown attachment kind"},
		{"bad wall align", []model.Node{node("a", 400, 400, model.Attachment{Kind: model.AttachWall, Align: "middle"})}, "align"},
		{"wall align back", []model.Node{node("a", 400, 400, model.Attachment{Kind: model.AttachWall, Align: "back"})}, "align"},
		{"bad beside align", []model.Node{free("s", 400, 400, 0, 0, 0),
			node("a", 400, 400, model.Attachment{Kind: model.AttachBeside, Ref: "s", Side: "left", Align: "start"})}, "align"},
		{"bad side", []model.Node{free("s", 400, 400, 0, 0, 0),
			node("a", 400, 400, model.Attachment{Kind: model.AttachBeside, Ref: "s", Side: "up"})}, "side"},
		{"empty side", []model.Node{free("s", 400, 400, 0, 0, 0),
			node("a", 400, 400, model.Attachment{Kind: model.AttachBeside, Ref: "s"})}, "side"},
		{"bad facing", []model.Node{free("s", 400, 400, 0, 0, 0),
			node("a", 400, 400, model.Attachment{Kind: model.AttachFrontOf, Ref: "s", Facing: "away"})}, "facing"},
		{"opposite not facing", []model.Node{free("s", 400, 400, 1000, 1000, 0),
			node("a", 400, 400, model.Attachment{Kind: model.AttachOpposite, Ref: "s", Wall: 0})}, "does not face"},
	}
	for _, c := range cases {
		g := &model.Graph{Room: rectRoom(), Nodes: c.nodes}
		for i := range g.Nodes {
			g.Nodes[i].Pose = model.Pose{XMM: 7, ZMM: 8, RotDeg: 90} // sentinel
		}
		want := make([]model.Node, len(g.Nodes))
		copy(want, g.Nodes)
		err := Derive(g)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to contain %q", c.name, err, c.want)
			continue
		}
		if !reflect.DeepEqual(g.Nodes, want) {
			t.Errorf("%s: graph changed on error", c.name)
		}
	}
}

func TestDeriveErrorNamesNode(t *testing.T) {
	g := &model.Graph{Room: rectRoom(), Nodes: []model.Node{
		node("fine", 400, 400, model.Attachment{Kind: model.AttachWall}),
		node("culprit", 400, 400, model.Attachment{Kind: model.AttachWall, Wall: 12}),
	}}
	err := Derive(g)
	if err == nil || !strings.Contains(err.Error(), `"culprit"`) {
		t.Errorf("err = %v, want it to name culprit", err)
	}
	if g.Nodes[0].Pose != (model.Pose{}) {
		t.Errorf("valid node was posed despite the error: %+v", g.Nodes[0].Pose)
	}
}

// An item attached to a wall must stand on the wall itself, not on the line
// through it: in an L-shaped room the extension of a notch wall runs through
// the middle of the floor.
func TestWallAttachedItemsMustLieOnTheirWall(t *testing.T) {
	room := rectRoom()
	past := node("w", 1000, 600, model.Attachment{Kind: model.AttachWall, Wall: 0, AnchorMM: 700, Align: "end"})
	if _, err := PoseOf(room, past, nil); err == nil {
		t.Error("an item reaching 300 mm past the wall start must be rejected")
	}
	flush := node("w", 1000, 600, model.Attachment{Kind: model.AttachWall, Wall: 0, AnchorMM: 0, Align: "start"})
	if _, err := PoseOf(room, flush, nil); err != nil {
		t.Errorf("flush to the corner is on the wall: %v", err)
	}
	// A sofa near the end of wall 3 faces wall 1; a wide TV unit opposite it
	// would stick out past the end of wall 1.
	sofa := node("sofa", 1800, 900, model.Attachment{Kind: model.AttachWall, Wall: 3, AnchorMM: 0, Align: "start"})
	sofa.Pose = mustPose(t, room, sofa, nil)
	tv := node("tv", 2400, 400, model.Attachment{Kind: model.AttachOpposite, Wall: 1, Ref: "sofa"})
	if _, err := PoseOf(room, tv, &sofa); err == nil {
		t.Error("a unit wider than the wall section it projects onto must be rejected")
	}
	tv.DimsMM[0] = 1400
	if _, err := PoseOf(room, tv, &sofa); err != nil {
		t.Errorf("a 1400 mm unit fits opposite the sofa: %v", err)
	}
}
