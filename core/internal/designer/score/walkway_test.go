package score

import (
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// Room 4000 x 5000 with a door on wall 2 (z = 5000) centred at x = 2000. The walker is
// 800 mm wide (ergonomics walkway.preferred_mm).
func walkwayScorer(t *testing.T) *Scorer {
	return newScorer(t, rectRoom(4000, 5000, doorOn(2, 2000, 900)), "bedroom", nil)
}

func bedNode() model.Node { // 1600 x 2000 against wall 0; access zones left, right, front of 600
	return withTypes(onWall(node("bed", "", "bed", 1600, 2000, 500, 2800, 1000, 0), 0, "lattice"), "bed.double")
}

func TestWalkwayAllReachable(t *testing.T) {
	s := walkwayScorer(t)
	got := value(t, s, graphOf(bedNode()), "walkway")
	wantValue(t, got, 1)
	if got.Note != "1 of 1 items with access zones reachable from every door with a 800 mm walker" {
		t.Errorf("note = %q", got.Note)
	}
	// An empty room: nothing to reach, not applicable.
	wantNA(t, value(t, s, graphOf(), "walkway"))
	// Nodes without types have no access zones.
	wantNA(t, value(t, s, graphOf(onWall(node("n", "", "x", 1000, 500, 500, 500, 250, 0), 0, "lattice")), "walkway"))
}

func TestWalkwayOneOfTwoReachable(t *testing.T) {
	s := walkwayScorer(t)
	// A hinged wardrobe 1000 x 600 in the corner (x 0..1000, z 0..600) has its access zone in front:
	// x 0..1000, z 600..1200. A blocker 1000 x 700 (no types, so no access zones) covers z 600..1300 of
	// the same columns: the zone is entirely blocked and no walker square overlaps it with positive area.
	wardrobe := withTypes(onWall(node("w", "", "wardrobe", 1000, 600, 2200, 500, 300, 0), 0, "corner_start"), "wardrobe.hinged")
	blocker := node("blk", "", "box", 1000, 700, 500, 500, 950, 0)
	// The bed stands at x 2000..3600 and keeps its zones free.
	g := graphOf(bedNode(), wardrobe, blocker)
	got := value(t, s, g, "walkway")
	wantValue(t, got, 0.5)
	if got.Note != "1 of 2 items with access zones reachable from every door with a 800 mm walker" {
		t.Errorf("note = %q", got.Note)
	}
	// Without the blocker both are reachable.
	wantValue(t, value(t, s, graphOf(bedNode(), wardrobe), "walkway"), 1)
}

func TestWalkwayBlockedDoor(t *testing.T) {
	s := walkwayScorer(t)
	// A shelf across the whole room at z 3800..4400 leaves 600 mm before the door wall: less than the
	// 800 mm walker, so the door has no seed and nothing is reachable.
	wall := node("shelf", "", "box", 4000, 600, 1800, 2000, 4100, 0)
	g := graphOf(bedNode(), wall)
	wantValue(t, value(t, s, g, "walkway"), 0)
}

func TestWalkwayRoomCutInTwo(t *testing.T) {
	// A strip 300 mm deep across the whole width at z 2950..3250 cuts the room in two. The bed (z 0..2000)
	// and its zones are north of it, the door (z = 5000) is south of it: nothing is reachable.
	s := walkwayScorer(t)
	strip := node("strip", "", "box", 4000, 300, 500, 2000, 3100, 0)
	wantValue(t, value(t, s, graphOf(bedNode(), strip), "walkway"), 0)
}

func TestWalkwayDoorsAndRooms(t *testing.T) {
	g := graphOf(bedNode())
	// No door: not applicable.
	wantNA(t, value(t, newScorer(t, rectRoom(4000, 5000), "bedroom", nil), g, "walkway"))
	// An L-shaped room is rectilinear and supported; a skewed room is not: not applicable.
	skew := model.Room{Polygon: []model.Vec{{X: 0, Z: 0}, {X: 4000, Z: 0}, {X: 3000, Z: 5000}, {X: 0, Z: 5000}},
		Openings: []model.Opening{doorOn(2, 1000, 900)}}
	wantNA(t, value(t, newScorer(t, skew, "bedroom", nil), g, "walkway"))
	// Two doors: a node must be reachable from both. A box in the doorway of the second door cuts it off.
	two := newScorer(t, rectRoom(4000, 5000, doorOn(2, 2000, 900), doorOn(1, 3500, 900)), "bedroom", nil)
	wantValue(t, value(t, two, g, "walkway"), 1)
	plug := node("plug", "", "box", 1000, 1000, 500, 3500, 3500, 0) // fills the doorway of door 1 (z 3050..3950)
	wantValue(t, value(t, two, graphOf(bedNode(), plug), "walkway"), 0)
	// An obstacle of the room blocks like furniture.
	room := rectRoom(4000, 5000, doorOn(2, 2000, 900))
	room.Obstacles = []model.Obstacle{{ID: "col", Rect: model.Rect{X0: 0, Z0: 3800, X1: 4000, Z1: 4400}, BottomMM: 0, TopMM: 2700}}
	wantValue(t, value(t, newScorer(t, room, "bedroom", nil), g, "walkway"), 0)
}

func TestWalkwayElevatedBodiesDoNotBlock(t *testing.T) {
	s := walkwayScorer(t)
	wall := node("shelf", "", "box", 4000, 600, 400, 2000, 4100, 0)
	wall.BottomMM = 2000 // starts at the clear height: people walk under it
	wantValue(t, value(t, s, graphOf(bedNode(), wall), "walkway"), 1)
}

func TestWalkwayRepeatable(t *testing.T) {
	s := walkwayScorer(t)
	wardrobe := withTypes(onWall(node("w", "", "wardrobe", 1000, 600, 2200, 500, 300, 0), 0, "corner_start"), "wardrobe.hinged")
	blocker := node("blk", "", "box", 1000, 700, 500, 500, 950, 0)
	blocked := graphOf(bedNode(), wardrobe, blocker)
	free := graphOf(bedNode(), wardrobe)
	for i := 0; i < 3; i++ { // the grid is reset between calls
		wantValue(t, value(t, s, blocked, "walkway"), 0.5)
		wantValue(t, value(t, s, free, "walkway"), 1)
	}
}

func TestFastSkipsWalkway(t *testing.T) {
	s := walkwayScorer(t)
	s.Fast(graphOf(bedNode()))
	if s.oks[3] {
		t.Error("Fast computed walkway")
	}
}

func TestAccessZoneMerge(t *testing.T) {
	s := walkwayScorer(t)
	cases := []struct {
		types []string
		want  []model.AccessZone
	}{
		{nil, nil},
		{[]string{"nightstand.floor"}, nil},
		{[]string{"unknown.type"}, nil},
		{[]string{"wardrobe.hinged"}, []model.AccessZone{{Side: "front", DepthMM: 600}}},
		// sides present in every type, minimum depth: bed (left, right, front 600) and armchair (front 500)
		{[]string{"bed.double", "armchair"}, []model.AccessZone{{Side: "front", DepthMM: 500}}},
		{[]string{"bed.double", "bed.single"}, []model.AccessZone{{Side: "left", DepthMM: 600}, {Side: "right", DepthMM: 600}, {Side: "front", DepthMM: 600}}},
		// a type with no access zones empties the merge
		{[]string{"bed.double", "nightstand.floor"}, nil},
		// an unknown type is ignored
		{[]string{"armchair", "unknown.type"}, []model.AccessZone{{Side: "front", DepthMM: 500}}},
	}
	for _, c := range cases {
		got := s.accessZones(c.types)
		if len(got) != len(c.want) {
			t.Errorf("%v: got %v, want %v", c.types, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%v: got %v, want %v", c.types, got, c.want)
			}
		}
	}
}
