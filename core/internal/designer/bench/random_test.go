package bench

import (
	"math/rand"
	"reflect"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// randomNodes are the items of a small bedroom with a desk.
func randomNodes() []model.Node {
	n := func(id, role, typ string, w, d, h int) model.Node {
		return model.Node{ID: id, Slot: id, Role: role, Product: "p-" + id, Types: []string{typ}, DimsMM: [3]int{w, d, h}}
	}
	return []model.Node{
		n("ns", "nightstand", "nightstand.floor", 450, 400, 500),
		n("bed", "bed", "bed.double", 1600, 2100, 1000),
		n("wardrobe", "wardrobe", "wardrobe.hinged", 1600, 600, 2200),
		n("desk", "desk", "desk.standard", 1200, 600, 750),
		n("chair", "office_chair", "office_chair", 550, 550, 900),
	}
}

// randomRooms are a rectangle with a column, and the first L-shaped room.
func randomRooms(t *testing.T) []model.Room {
	t.Helper()
	column := rectRoom(4200, 3600)
	column.Obstacles = []model.Obstacle{{ID: "col", Rect: model.Rect{X0: 1800, Z0: 1500, X1: 2300, Z1: 2000}, BottomMM: 0, TopMM: 2700}}
	rooms := []model.Room{rectRoom(4200, 3600), column}
	for _, r := range generated(t) {
		if r.Group == GroupL {
			rooms = append(rooms, r.Room)
			break
		}
	}
	return rooms
}

func TestRandomPlacementRespectsH1AndH2(t *testing.T) {
	k := testKB(t)
	nodes := randomNodes()
	for ri, room := range randomRooms(t) {
		for seed := int64(1); seed <= 25; seed++ {
			placed := PlaceRandom(room, nodes, rand.New(rand.NewSource(seed)))
			vs, err := validate(k, room, placed, nil, 1_000_000)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range vs {
				if v.Rule == model.RuleInsideRoom || v.Rule == model.RuleNoOverlap {
					t.Errorf("room %d seed %d: %s %v", ri, seed, v.Rule, v.Nodes)
				}
			}
			for _, n := range placed {
				if n.Attach.Kind != model.AttachFree || n.Attach.XMM != n.Pose.XMM || n.Attach.RotDeg != n.Pose.RotDeg {
					t.Errorf("room %d seed %d: node %s has attachment %+v for pose %+v", ri, seed, n.ID, n.Attach, n.Pose)
				}
				if n.Pose.XMM%latticeMM != 0 || n.Pose.ZMM%latticeMM != 0 || n.Pose.RotDeg%90 != 0 {
					t.Errorf("room %d seed %d: pose %+v is off the lattice", ri, seed, n.Pose)
				}
			}
		}
	}
}

func TestRandomPlacementIsSeeded(t *testing.T) {
	room := rectRoom(4200, 3600)
	nodes := randomNodes()
	place := func(seed int64) []model.Node { return PlaceRandom(room, nodes, rand.New(rand.NewSource(seed))) }
	if !reflect.DeepEqual(place(7), place(7)) {
		t.Error("the same seed gave two layouts")
	}
	distinct := false
	for seed := int64(1); seed < 6 && !distinct; seed++ {
		distinct = !reflect.DeepEqual(place(seed), place(seed+1))
	}
	if !distinct {
		t.Error("five seeds in a row gave the same layout")
	}
}

func TestRandomPlacementLeavesOutWhatCannotBePlaced(t *testing.T) {
	room := rectRoom(4200, 3600)
	nodes := append(randomNodes(), model.Node{ID: "huge", Slot: "huge", Role: "sofa", Types: []string{"sofa.straight"}, DimsMM: [3]int{9000, 900, 850}})
	placed := PlaceRandom(room, nodes, rand.New(rand.NewSource(3)))
	ids := map[string]bool{}
	for _, n := range placed {
		ids[n.ID] = true
	}
	if ids["huge"] {
		t.Error("an item wider than the room was placed")
	}
	if !ids["bed"] || !ids["wardrobe"] {
		t.Errorf("the items that fit were not placed: %v", ids)
	}
	if len(placed) > 0 && placed[0].ID != "ns" {
		t.Errorf("placed nodes keep the order of the input, first is %s", placed[0].ID)
	}
}

func TestRandomPlacementPlacesLargestFirst(t *testing.T) {
	// A room of 2200 x 2200 with an item of 2000 x 2000 and one of 300 x 300:
	// placed second, the big item would often find the room blocked by the
	// small one; placed first, it is always placed.
	room := model.Room{Polygon: rectangle(2200, 2200)}
	nodes := []model.Node{
		{ID: "small", Types: []string{"nightstand.floor"}, DimsMM: [3]int{300, 300, 500}},
		{ID: "big", Types: []string{"bed.double"}, DimsMM: [3]int{2000, 2000, 900}},
	}
	for seed := int64(1); seed <= 20; seed++ {
		placed := PlaceRandom(room, nodes, rand.New(rand.NewSource(seed)))
		found := false
		for _, n := range placed {
			found = found || n.ID == "big"
		}
		if !found {
			t.Errorf("seed %d: the big item was not placed", seed)
		}
	}
}

func TestMeasureRandomCountsLayoutsAndViolations(t *testing.T) {
	env := testEnv(t)
	c := testCase(rectRoom(4200, 3600), Brief{Purpose: "bedroom", Occupants: 1, Activities: []string{"sleep"}}, 800000)
	out, err := env.Design(Joint, c)
	if err != nil || len(out.Resp.Proposals) == 0 {
		t.Fatalf("joint: %v, %d proposals", err, len(out.Resp.Proposals))
	}
	row, err := env.MeasureRandom(c, out)
	if err != nil {
		t.Fatal(err)
	}
	s := row.Rnd
	if s == nil || row.Method != Random || row.Proposals != RandomLayouts || s.Layouts != RandomLayouts {
		t.Fatalf("unexpected row %+v", row)
	}
	best, _ := bestProposal(out.Resp.Proposals)
	if s.BaseItems != len(best.Graph.Nodes) || s.ItemsMean > float64(s.BaseItems) {
		t.Errorf("items: %v placed on average of %d", s.ItemsMean, s.BaseItems)
	}
	for _, share := range []float64{s.ViolationShare, s.CompleteShare, s.ValidShare} {
		if share < 0 || share > 1 {
			t.Errorf("share %v outside [0, 1]", share)
		}
	}
	if (s.ValidShare < 1) != !row.Valid || s.ValidShare+s.ViolationShare > 1.0000001 {
		t.Errorf("valid %v with valid share %v and violation share %v", row.Valid, s.ValidShare, s.ViolationShare)
	}
	// Without a joint proposal there is nothing to place.
	empty, err := env.MeasureRandom(c, Outcome{})
	if err != nil || empty.Rnd != nil || empty.Proposals != 0 {
		t.Errorf("empty outcome gave %+v (%v)", empty, err)
	}
}
