package roomx

import (
	"reflect"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

func rect(w, l int) model.Room {
	return model.Room{
		Polygon:  []model.Vec{{X: 0, Z: 0}, {X: w, Z: 0}, {X: w, Z: l}, {X: 0, Z: l}},
		HeightMM: 2700,
	}
}

// lRoom is an L: a 4000 x 2000 arm along the top and a 2000 x 2000 arm going down on the left.
func lRoom() model.Room {
	return model.Room{
		Polygon: []model.Vec{{X: 0, Z: 0}, {X: 4000, Z: 0}, {X: 4000, Z: 2000}, {X: 2000, Z: 2000}, {X: 2000, Z: 4000}, {X: 0, Z: 4000}},
	}
}

func door(wall, offset, width int) model.Opening {
	return model.Opening{Kind: model.OpeningDoor, Wall: wall, OffsetMM: offset, WidthMM: width}
}

func window(wall, offset, width, sill int) model.Opening {
	return model.Opening{Kind: model.OpeningWindow, Wall: wall, OffsetMM: offset, WidthMM: width, SillMM: sill}
}

func mustAnalyze(t *testing.T, r model.Room) Analysis {
	t.Helper()
	a, err := Analyze(r)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAnalyzeErrors(t *testing.T) {
	reversed := rect(4000, 3500)
	reversed.Polygon = []model.Vec{{X: 0, Z: 0}, {X: 0, Z: 3500}, {X: 4000, Z: 3500}, {X: 4000, Z: 0}}
	diagonal := model.Room{Polygon: []model.Vec{{X: 0, Z: 0}, {X: 4000, Z: 0}, {X: 4000, Z: 3000}, {X: 1000, Z: 4000}}}
	withOpening := func(o model.Opening) model.Room {
		r := rect(4000, 3500)
		r.Openings = []model.Opening{o}
		return r
	}
	tests := []struct {
		name string
		room model.Room
	}{
		{"too few vertices", model.Room{Polygon: []model.Vec{{X: 0, Z: 0}, {X: 1, Z: 0}}}},
		{"not normalized", reversed},
		{"not rectilinear", diagonal},
		{"duplicate vertex", model.Room{Polygon: []model.Vec{{X: 0, Z: 0}, {X: 0, Z: 0}, {X: 4000, Z: 0}, {X: 4000, Z: 3000}, {X: 0, Z: 3000}}}},
		{"opening on a missing wall", withOpening(door(4, 1000, 900))},
		{"opening with no width", withOpening(door(0, 1000, 0))},
		{"unknown opening kind", withOpening(model.Opening{Kind: "arch", Wall: 0, OffsetMM: 1000, WidthMM: 900})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Analyze(tt.room); err == nil {
				t.Fatal("want an error")
			}
		})
	}
}

func TestAnalyzeAreaAndWalls(t *testing.T) {
	a := mustAnalyze(t, rect(4000, 3500))
	if a.AreaMM2 != 14_000_000 {
		t.Errorf("area = %d", a.AreaMM2)
	}
	if len(a.Walls) != 4 || a.WallLengthMM(0) != 4000 || a.WallLengthMM(1) != 3500 {
		t.Errorf("walls = %+v", a.Walls)
	}
	if got := mustAnalyze(t, lRoom()).AreaMM2; got != 12_000_000 {
		t.Errorf("L area = %d", got)
	}
}

func TestSegments(t *testing.T) {
	tests := []struct {
		name     string
		openings []model.Opening
		want     []Segment
	}{
		{"no openings", nil, []Segment{{0, 0, 4000}, {1, 0, 3500}, {2, 0, 4000}, {3, 0, 3500}}},
		{"door in the middle of wall 0", []model.Opening{door(0, 2000, 1000)},
			[]Segment{{0, 0, 1500}, {0, 2500, 4000}, {1, 0, 3500}, {2, 0, 4000}, {3, 0, 3500}}},
		{"door near a corner drops the short piece", []model.Opening{door(2, 600, 900)},
			[]Segment{{0, 0, 4000}, {1, 0, 3500}, {2, 1050, 4000}, {3, 0, 3500}}},
		{"door that reaches the wall start", []model.Opening{door(1, 450, 900)},
			[]Segment{{0, 0, 4000}, {1, 900, 3500}, {2, 0, 4000}, {3, 0, 3500}}},
		{"window does not cut", []model.Opening{window(0, 2000, 1400, 850)},
			[]Segment{{0, 0, 4000}, {1, 0, 3500}, {2, 0, 4000}, {3, 0, 3500}}},
		{"two doors on one wall", []model.Opening{door(0, 3200, 900), door(0, 800, 900)},
			[]Segment{{0, 0, 350}, {0, 1250, 2750}, {0, 3650, 4000}, {1, 0, 3500}, {2, 0, 4000}, {3, 0, 3500}}},
		{"overlapping doors merge", []model.Opening{door(0, 1000, 900), door(0, 1500, 900)},
			[]Segment{{0, 0, 550}, {0, 1950, 4000}, {1, 0, 3500}, {2, 0, 4000}, {3, 0, 3500}}},
		{"door wider than the wall removes it", []model.Opening{door(1, 1750, 3600)},
			[]Segment{{0, 0, 4000}, {2, 0, 4000}, {3, 0, 3500}}},
		{"odd width rounds outwards", []model.Opening{door(0, 2000, 901)},
			[]Segment{{0, 0, 1549}, {0, 2451, 4000}, {1, 0, 3500}, {2, 0, 4000}, {3, 0, 3500}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := rect(4000, 3500)
			r.Openings = tt.openings
			if got := mustAnalyze(t, r).Segments; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("segments\n got %v\nwant %v", got, tt.want)
			}
		})
	}
}

func TestFeatures(t *testing.T) {
	r := rect(4000, 3500)
	r.Openings = []model.Opening{window(0, 2000, 1400, 850), door(2, 600, 900), window(3, 1500, 1000, 900)}
	a := mustAnalyze(t, r)
	wantWindows := []Feature{
		{Opening: 0, Kind: "window", Wall: 0, FromMM: 1300, ToMM: 2700, CenterMM: 2000, SillMM: 850},
		{Opening: 2, Kind: "window", Wall: 3, FromMM: 1000, ToMM: 2000, CenterMM: 1500, SillMM: 900},
	}
	wantDoors := []Feature{{Opening: 1, Kind: "door", Wall: 2, FromMM: 150, ToMM: 1050, CenterMM: 600}}
	if !reflect.DeepEqual(a.Windows, wantWindows) {
		t.Errorf("windows = %+v", a.Windows)
	}
	if !reflect.DeepEqual(a.Doors, wantDoors) {
		t.Errorf("doors = %+v", a.Doors)
	}
}

func TestLRoomSegments(t *testing.T) {
	want := []Segment{{0, 0, 4000}, {1, 0, 2000}, {2, 0, 2000}, {3, 0, 2000}, {4, 0, 2000}, {5, 0, 4000}}
	if got := mustAnalyze(t, lRoom()).Segments; !reflect.DeepEqual(got, want) {
		t.Errorf("segments = %v", got)
	}
}

func TestWallAnchorsTable(t *testing.T) {
	a := mustAnalyze(t, rect(4000, 3500))
	got := a.WallAnchors(0, 1600)
	head := []Anchor{
		{0, "start", SnapCornerStart},
		{4000, "end", SnapCornerEnd},
		{2000, "center", SnapWallCenter},
		{100, "start", SnapLattice},
		{200, "start", SnapLattice},
	}
	if !reflect.DeepEqual(got[:len(head)], head) {
		t.Fatalf("first anchors = %v", got[:len(head)])
	}
	// Lattice starts 100..2400 step 100 are 24 poses. 2400 is the end anchor
	// and 1200 the centre anchor, so 22 lattice anchors remain.
	if len(got) != 3+22 {
		t.Errorf("got %d anchors, want 25", len(got))
	}
	for _, an := range got {
		if an.AnchorMM == 1200 && an.Snap == SnapLattice {
			t.Error("lattice anchor 1200 duplicates the centred pose and must be merged")
		}
	}
}

func TestWallAnchorsAroundDoorAndWindow(t *testing.T) {
	r := rect(4000, 3500)
	r.Openings = []model.Opening{door(0, 600, 900), window(0, 2600, 1000, 900)}
	a := mustAnalyze(t, r)
	// Wall 0 has one segment [1050, 4000]; the item is 1000 wide.
	got := a.WallAnchors(0, 1000)
	want := []Anchor{
		{1050, "start", SnapOpeningEdge},
		{4000, "end", SnapCornerEnd},
		{2525, "center", SnapSegmentCenter},
		{2600, "center", SnapWindowCenter},
	}
	if !reflect.DeepEqual(got[:len(want)], want) {
		t.Fatalf("anchors = %v", got[:len(want)])
	}
	for _, an := range got[len(want):] {
		if an.Snap != SnapLattice || an.AnchorMM < 1150 || an.AnchorMM+1000 > 4000 {
			t.Errorf("unexpected anchor %+v", an)
		}
	}
}

func TestWallAnchorsWindowNeedsRoom(t *testing.T) {
	r := rect(4000, 3500)
	r.Openings = []model.Opening{window(0, 300, 400, 900)}
	a := mustAnalyze(t, r)
	for _, an := range a.WallAnchors(0, 1000) {
		if an.Snap == SnapWindowCenter {
			t.Fatalf("a 1000 mm item cannot be centred on a window 300 mm from the corner: %+v", an)
		}
	}
}

func TestWallAnchorsTwoSegments(t *testing.T) {
	r := rect(4000, 3500)
	r.Openings = []model.Opening{door(0, 2000, 1000)}
	a := mustAnalyze(t, r)
	var got []Anchor
	for _, an := range a.WallAnchors(0, 1200) {
		if an.Snap != SnapLattice {
			got = append(got, an)
		}
	}
	want := []Anchor{
		{0, "start", SnapCornerStart},
		{1500, "end", SnapOpeningEdge},
		{750, "center", SnapSegmentCenter},
		{2500, "start", SnapOpeningEdge},
		{4000, "end", SnapCornerEnd},
		{3250, "center", SnapSegmentCenter},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("anchors without lattice = %v", got)
	}
}

func TestWallAnchorsItemFillsSegment(t *testing.T) {
	a := mustAnalyze(t, rect(4000, 3500))
	want := []Anchor{{0, "start", SnapCornerStart}}
	if got := a.WallAnchors(0, 4000); !reflect.DeepEqual(got, want) {
		t.Errorf("anchors = %v, want one merged anchor", got)
	}
}

func TestWallAnchorsItemWiderThanSegment(t *testing.T) {
	r := rect(4000, 3500)
	r.Openings = []model.Opening{door(0, 2000, 1000)}
	a := mustAnalyze(t, r)
	if got := a.WallAnchors(0, 1600); got != nil {
		t.Errorf("no segment is 1600 wide, got %v", got)
	}
	if got := a.WallAnchors(1, 3600); got != nil {
		t.Errorf("wall 1 is 3500 long, got %v", got)
	}
}

func TestWallAnchorsBadArguments(t *testing.T) {
	a := mustAnalyze(t, rect(4000, 3500))
	for _, tt := range []struct{ wall, w int }{{-1, 500}, {4, 500}, {0, 0}, {0, -2}} {
		if got := a.WallAnchors(tt.wall, tt.w); got != nil {
			t.Errorf("WallAnchors(%d, %d) = %v", tt.wall, tt.w, got)
		}
	}
}

func TestWallAnchorsLRoom(t *testing.T) {
	a := mustAnalyze(t, lRoom())
	// Wall 3 is the inner vertical edge from (2000,2000) to (2000,4000).
	got := a.WallAnchors(3, 1000)
	want := []Anchor{
		{0, "start", SnapCornerStart},
		{2000, "end", SnapCornerEnd},
		{1000, "center", SnapWallCenter},
	}
	if !reflect.DeepEqual(got[:3], want) {
		t.Errorf("anchors = %v", got[:3])
	}
	if a.WallAnchors(5, 3000) == nil {
		t.Error("wall 5 is 4000 long and must take a 3000 item")
	}
}

func TestWallAnchorsAreDeterministicAndDistinct(t *testing.T) {
	r := rect(5000, 4000)
	r.Openings = []model.Opening{door(1, 1200, 900), window(0, 2500, 1400, 850), window(0, 1200, 600, 900)}
	a := mustAnalyze(t, r)
	for wall := range a.Walls {
		for _, w := range []int{400, 900, 1600, 2400} {
			first := a.WallAnchors(wall, w)
			if !reflect.DeepEqual(first, a.WallAnchors(wall, w)) {
				t.Fatalf("wall %d width %d: not deterministic", wall, w)
			}
			edges := map[int]bool{}
			for _, an := range first {
				e := an.leftEdge(w)
				if edges[e] {
					t.Errorf("wall %d width %d: two anchors give left edge %d", wall, w, e)
				}
				edges[e] = true
			}
		}
	}
}
