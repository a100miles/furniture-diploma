package scene

import (
	"reflect"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/rules"
)

func defaultKB(t *testing.T) *kb.KB {
	t.Helper()
	k, err := kb.Default()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func mustProfile(t *testing.T, k *kb.KB, types ...string) kb.TypeProfile {
	t.Helper()
	p, err := Profile(k, types)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func zone(side string, depth int, anyOf string, companions ...string) model.Zone {
	return model.Zone{Side: side, DepthMM: depth, Companions: companions, AnyOf: anyOf}
}

func TestProfileOneTypeIsIdentity(t *testing.T) {
	k := defaultKB(t)
	for _, id := range []string{"bed.double", "bed.single", "wardrobe.sliding", "sofa.straight", "armchair", "desk.standard", "tv_stand.floor", "coffee_table"} {
		want, ok := k.Profile(id)
		if !ok {
			t.Fatalf("kb has no %s", id)
		}
		if got := mustProfile(t, k, id); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: merge of one type changed the profile\n got %+v\nwant %+v", id, got, want)
		}
	}
}

func TestProfileErrors(t *testing.T) {
	k := defaultKB(t)
	for _, types := range [][]string{nil, {}, {"no.such.type"}, {"bed.double", "no.such.type"}} {
		if _, err := Profile(k, types); err == nil {
			t.Errorf("Profile(%v): want an error", types)
		}
	}
}

func TestProfileMergeTwoTypes(t *testing.T) {
	k := defaultKB(t)
	tests := []struct {
		name  string
		types []string
		want  kb.TypeProfile
	}{
		{
			// Sliding doors need 600, hinged 800: the merge takes the deeper zone.
			"wardrobes: deepest zone, same access",
			[]string{"wardrobe.hinged", "wardrobe.sliding"},
			kb.TypeProfile{Role: "wardrobe", Wall: kb.WallRequired, Zones: []model.Zone{zone("front", 800, "")},
				Access: []model.AccessZone{{Side: "front", DepthMM: 600}}},
		},
		{
			// The double bed has required sides, so the any_of key of the single bed is dropped.
			"beds: a missing key makes the zones required",
			[]string{"bed.single", "bed.double"},
			kb.TypeProfile{Role: "bed", Wall: kb.WallRequired,
				Zones:  []model.Zone{zone("left", 500, "", "nightstand"), zone("right", 500, "", "nightstand")},
				Access: []model.AccessZone{{Side: "left", DepthMM: 600}, {Side: "right", DepthMM: 600}, {Side: "front", DepthMM: 600}}},
		},
		{
			"beds: equal keys survive",
			[]string{"bed.single", "bed.kids"},
			kb.TypeProfile{Role: "bed", Wall: kb.WallRequired,
				Zones:  []model.Zone{zone("left", 500, "side", "nightstand"), zone("right", 500, "side", "nightstand")},
				Access: []model.AccessZone{{Side: "left", DepthMM: 600}, {Side: "right", DepthMM: 600}, {Side: "front", DepthMM: 600}}},
		},
		{
			"tv stands: largest back gap",
			[]string{"tv_stand.floor", "tv_stand.wall_hung"},
			kb.TypeProfile{Role: "tv_stand", Wall: kb.WallRequired, BackGapMM: 50, Zones: []model.Zone{zone("front", 400, "")},
				Access: []model.AccessZone{{Side: "front", DepthMM: 600}}},
		},
		{
			"sofa and armchair: preferred beats free, ships assembled, smallest access",
			[]string{"armchair", "sofa.straight"},
			kb.TypeProfile{Role: "armchair", Wall: kb.WallPreferred, ShipsAssembled: true, Zones: []model.Zone{zone("front", 450, "", "coffee_table")},
				Access: []model.AccessZone{{Side: "front", DepthMM: 500}}},
		},
		{
			"desk and sofa: companions are intersected",
			[]string{"desk.standard", "sofa.straight"},
			kb.TypeProfile{Role: "desk", Wall: kb.WallPreferred, ShipsAssembled: true, Zones: []model.Zone{zone("front", 800, "")},
				Access: []model.AccessZone{{Side: "front", DepthMM: 600}}},
		},
		{
			"bed and wardrobe: only common access sides, zone sides united",
			[]string{"bed.double", "wardrobe.hinged"},
			kb.TypeProfile{Role: "bed", Wall: kb.WallRequired,
				Zones:  []model.Zone{zone("left", 500, "", "nightstand"), zone("right", 500, "", "nightstand"), zone("front", 800, "")},
				Access: []model.AccessZone{{Side: "front", DepthMM: 600}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mustProfile(t, k, tt.types...)
			// Role is not a merged field: it is the first type's role in sorted order.
			tt.want.Role = got.Role
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("\n got %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestProfileMergeThreeTypes(t *testing.T) {
	k := defaultKB(t)
	// Three beds with the same any_of key keep it; adding the double bed drops it.
	keyed := mustProfile(t, k, "bed.single", "bed.kids", "bed.bunk")
	for _, z := range keyed.Zones {
		if z.AnyOf != "side" {
			t.Errorf("three keyed beds: zone %+v lost its key", z)
		}
	}
	mixed := mustProfile(t, k, "bed.single", "bed.kids", "bed.double")
	for _, z := range mixed.Zones {
		if z.AnyOf != "" {
			t.Errorf("with the double bed: zone %+v kept a key", z)
		}
	}
	// A wall-free, a preferred and a required type give required.
	if p := mustProfile(t, k, "armchair", "sofa.straight", "dresser"); p.Wall != kb.WallRequired {
		t.Errorf("wall = %s, want required", p.Wall)
	}
	// Zone depths 450 (sofa), 700 (dresser) and none (armchair): the maximum, with empty companions.
	p := mustProfile(t, k, "armchair", "sofa.straight", "dresser")
	if len(p.Zones) != 1 || p.Zones[0].DepthMM != 700 || len(p.Zones[0].Companions) != 0 {
		t.Errorf("zones = %+v", p.Zones)
	}
	// Armchair access is 500, so the minimum over the three is 500.
	if !reflect.DeepEqual(p.Access, []model.AccessZone{{Side: "front", DepthMM: 500}}) {
		t.Errorf("access = %+v", p.Access)
	}
}

func TestProfileIgnoresOrderAndDuplicates(t *testing.T) {
	k := defaultKB(t)
	a := mustProfile(t, k, "wardrobe.sliding", "wardrobe.hinged")
	b := mustProfile(t, k, "wardrobe.hinged", "wardrobe.sliding", "wardrobe.hinged")
	if !reflect.DeepEqual(a, b) {
		t.Errorf("order or duplicates changed the profile:\n%+v\n%+v", a, b)
	}
	one := mustProfile(t, k, "wardrobe.hinged", "wardrobe.hinged")
	want, _ := k.Profile("wardrobe.hinged")
	if !reflect.DeepEqual(one, want) {
		t.Errorf("a repeated type must merge to itself: %+v", one)
	}
}

func TestProfileDoesNotAliasKB(t *testing.T) {
	k := defaultKB(t)
	p := mustProfile(t, k, "bed.double")
	p.Zones[0].Companions[0] = "changed"
	if again := mustProfile(t, k, "bed.double"); again.Zones[0].Companions[0] != "nightstand" {
		t.Error("mutating a merged profile changed the knowledge base")
	}
}

func TestBody(t *testing.T) {
	k := defaultKB(t)
	n := model.Node{
		ID: "n1", Role: "bed", DimsMM: [3]int{1600, 2000, 900}, BottomMM: 50,
		Pose:  model.Pose{XMM: 2000, ZMM: 1000, RotDeg: 90},
		Rects: []model.Rect{{X0: -800, Z0: -1000, X1: 800, Z1: 0}}, Mirror: true,
		Product: "p-1",
	}
	p := mustProfile(t, k, "bed.double")
	b := Body(n, p)
	if b.ID != "n1" || b.Role != "bed" || b.DimsMM != n.DimsMM || b.BottomMM != 50 || b.Pose != n.Pose {
		t.Errorf("geometry not copied: %+v", b)
	}
	if len(b.Rects) != 0 || b.Mirror {
		t.Errorf("footprint must be the bounding box: rects %v mirror %v", b.Rects, b.Mirror)
	}
	if b.PriceKZT != 0 || b.Owned || b.ShipsAssembled {
		t.Errorf("price/owned/ships = %d/%v/%v", b.PriceKZT, b.Owned, b.ShipsAssembled)
	}
	if !reflect.DeepEqual(b.Zones, p.Zones) || !reflect.DeepEqual(b.Access, p.Access) {
		t.Errorf("zones/access differ from the profile: %+v %+v", b.Zones, b.Access)
	}
	b.Zones[0].Companions[0] = "changed"
	b.Access[0].DepthMM = 1
	if p.Zones[0].Companions[0] != "nightstand" || p.Access[0].DepthMM != 600 {
		t.Error("Body shares memory with the profile")
	}
}

func TestBodyShipsAssembled(t *testing.T) {
	k := defaultKB(t)
	p := mustProfile(t, k, "sofa.straight")
	if !Body(model.Node{ID: "s", Role: "sofa", DimsMM: [3]int{2000, 900, 800}}, p).ShipsAssembled {
		t.Error("a sofa ships assembled")
	}
}

func TestInput(t *testing.T) {
	k := defaultKB(t)
	room := model.Room{Polygon: []model.Vec{{X: 0, Z: 0}, {X: 4000, Z: 0}, {X: 4000, Z: 3500}, {X: 0, Z: 3500}}, HeightMM: 2700}
	g := &model.Graph{
		Room:  room,
		Brief: model.Brief{Purpose: "bedroom", BudgetKZT: 500000},
		Nodes: []model.Node{
			{ID: "bed", Role: "bed", Types: []string{"bed.double"}, DimsMM: [3]int{1600, 2000, 900}, Pose: model.Pose{XMM: 2000, ZMM: 1000}},
			{ID: "wr", Role: "wardrobe", Types: []string{"wardrobe.hinged", "wardrobe.sliding"}, DimsMM: [3]int{1800, 600, 2200}, Pose: model.Pose{XMM: 900, ZMM: 3200, RotDeg: 180}},
		},
	}
	cfg := model.ValidatorConfig{WalkwayMM: 700}
	in, err := Input(g, k, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if in.BudgetKZT != nil {
		t.Error("structures have no budget")
	}
	if in.Config != cfg {
		t.Errorf("config = %+v", in.Config)
	}
	if !reflect.DeepEqual(in.Room, room) {
		t.Error("room not carried over")
	}
	if len(in.Bodies) != 2 || in.Bodies[0].ID != "bed" || in.Bodies[1].ID != "wr" {
		t.Fatalf("bodies = %+v", in.Bodies)
	}
	if got := in.Bodies[1].Zones; len(got) != 1 || got[0].DepthMM != 800 {
		t.Errorf("wardrobe zones = %+v, want the merged 800 mm", got)
	}
	if len(in.Bodies[0].Zones) != 2 || len(in.Bodies[0].Access) != 3 {
		t.Errorf("bed profile not applied: %+v", in.Bodies[0])
	}
}

func TestInputErrors(t *testing.T) {
	k := defaultKB(t)
	for name, types := range map[string][]string{"no types": nil, "unknown type": {"nope"}} {
		g := &model.Graph{Nodes: []model.Node{{ID: "x", Role: "bed", Types: types}}}
		if _, err := Input(g, k, model.ValidatorConfig{}); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	empty, err := Input(&model.Graph{}, k, model.ValidatorConfig{})
	if err != nil || len(empty.Bodies) != 0 {
		t.Errorf("empty graph: %v, %+v", err, empty)
	}
}

func TestInputSkipsDeliveryUntilAProductIsAssigned(t *testing.T) {
	k := defaultKB(t)
	room := model.Room{
		Polygon:  []model.Vec{{X: 0, Z: 0}, {X: 4000, Z: 0}, {X: 4000, Z: 3500}, {X: 0, Z: 3500}},
		Openings: []model.Opening{{Kind: model.OpeningDoor, Wall: 2, OffsetMM: 1000, WidthMM: 900}},
	}
	sofa := model.Node{ID: "s", Role: "sofa", Types: []string{"sofa.straight"}, DimsMM: [3]int{2200, 1000, 950}, Pose: model.Pose{XMM: 2000, ZMM: 500}}
	g := &model.Graph{Room: room, Nodes: []model.Node{sofa}}
	in, err := Input(g, k, model.ValidatorConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if in.Bodies[0].ShipsAssembled {
		t.Error("an envelope has no product: its dimensions are an upper bound and H8 must not run")
	}
	if vs := rules.Validate(in); len(vs) != 0 {
		t.Errorf("violations = %+v", vs)
	}
	g.Nodes[0].Product = "p-1"
	in, err = Input(g, k, model.ValidatorConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if !in.Bodies[0].ShipsAssembled {
		t.Error("a node with a product ships assembled like its type")
	}
	var h8 bool
	for _, v := range rules.Validate(in) {
		h8 = h8 || v.Rule == model.RuleDelivery
	}
	if !h8 {
		t.Error("a 950 mm high sofa does not pass an 880 mm door: H8 expected")
	}
}
