package score

import (
	"math"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// layoutCase is a complete room built by hand with the expected value of every
// term to two decimals. The arithmetic is written next to each case; the
// geometry facts (gaps, distances, which zones a walker can reach) were
// derived on paper from the coordinates.
type layoutCase struct {
	name    string
	purpose string
	room    model.Room
	slots   []model.Slot
	nodes   []model.Node
	want    map[string]float64 // term -> value; absent means not applicable
	total   float64
	points  int
}

func wallPlace(prefer ...string) model.PlaceOption {
	return model.PlaceOption{Kind: model.AttachWall, Prefer: prefer}
}

func runLayout(t *testing.T, c layoutCase) {
	t.Helper()
	s := newScorer(t, c.room, c.purpose, c.slots)
	b := s.Full(graphOf(c.nodes...), nil)
	for _, tm := range b.Terms {
		want, applicable := c.want[tm.ID]
		switch {
		case applicable && !tm.Applicable:
			t.Errorf("%s: not applicable (%s), want %.2f", tm.ID, tm.Note, want)
		case !applicable && tm.Applicable:
			t.Errorf("%s = %.2f (%s), want not applicable", tm.ID, tm.Value, tm.Note)
		case applicable && math.Abs(tm.Value-want) > 0.005:
			t.Errorf("%s = %.4f (%s), want %.2f", tm.ID, tm.Value, tm.Note, want)
		}
	}
	if math.Abs(b.Total-c.total) > 0.005 || b.Points() != c.points {
		t.Errorf("total = %.4f, points %d, want %.2f and %d", b.Total, b.Points(), c.total, c.points)
	}
}

// Bedroom 3200 x 4200 (13.44 m2). Wall 0 is z = 0, wall 1 x = 3200, wall 2 z = 4200 (door at
// x = 1900, width 900), wall 3 x = 0. Window on wall 0 at x 2400..3200.
//
//	bed        1600 x 2000, back on wall 3, centred: box x 0..2000, z 1300..2900
//	nightstand 400 x 400 beside its right side (towards smaller z): box x 0..400, z 900..1300
//	wardrobe   1200 x 600 in the wall 2 corner at x = 0: box x 0..1200, z 3600..4200
//	desk       1000 x 600 on wall 0 (lattice), box x 1100..2100, z 0..600
func TestLayoutBedroom(t *testing.T) {
	runLayout(t, layoutCase{
		name: "bedroom", purpose: "bedroom",
		room: rectRoom(3200, 4200, doorOn(2, 1300, 900), windowOn(0, 2800, 800)),
		slots: []model.Slot{
			{ID: "sleep.bed", Role: "bed", Anchor: true, Required: true, Utility: 1, CountMin: 1, CountMax: 1, Place: []model.PlaceOption{wallPlace("wall_center")}},
			slot("sleep.nightstand", "nightstand", 0.35, 0, 2, model.PlaceOption{Kind: model.AttachBeside}),
			slot("storage.wardrobe", "wardrobe", 0.9, 1, 1, wallPlace("corner")),
			slot("storage.dresser", "dresser", 0.4, 0, 1, wallPlace()),
			{ID: "work.desk", Role: "desk", Anchor: true, Utility: 0.8, CountMin: 1, CountMax: 1, Place: []model.PlaceOption{wallPlace("wall_center")}},
		},
		nodes: []model.Node{
			withTypes(onWall(node("bed", "sleep.bed", "bed", 1600, 2000, 500, 1000, 2100, 90), 3, "wall_center"), "bed.double"),
			kindOf(node("ns", "sleep.nightstand", "nightstand", 400, 400, 500, 200, 1100, 90), model.AttachBeside),
			withTypes(onWall(node("wd", "storage.wardrobe", "wardrobe", 1200, 600, 2200, 600, 3900, 180), 2, "corner_end"), "wardrobe.hinged"),
			withTypes(onWall(node("desk", "work.desk", "desk", 1000, 600, 750, 1600, 300, 0), 0, "lattice"), "desk.standard"),
		},
		want: map[string]float64{
			// (1 + 0.35 * 1/2 + 0.9 + 0.8) / (1 + 0.35 + 0.9 + 0.4 + 0.8) = 2.875 / 3.45
			"utility": 0.83,
			// symmetry: one nightstand beside the bed (|lx| = 1000 >= 800) -> 0.5;
			// desk_near_window: the desk is 300 from the window strip (x 2400..3200) -> 1; mean 0.75
			"relations": 0.75,
			// footprints 3.2 + 0.16 + 0.72 + 0.6 = 4.68 m2 -> 34.8%; free 65.2% -> (0.652 - 0.45) / 0.25
			"openness": 0.81,
			// bed and desk are reachable; between the bed (z <= 2900) and the wardrobe (z >= 3600)
			// there are 700 mm, less than the 800 mm walker, so the wardrobe is not: 2 of 3
			"walkway": 0.67,
			// nearest item to the door centre (1900, 4200) is the wardrobe, 700 mm away: (700 - 600) / 600
			"door_clearance": 0.17,
			// bed 1 (wall_center), wardrobe 1 (corner_end), desk 0.2 (lattice): 2.2 / 3
			"snap": 0.73,
			// wall 2: the door cuts [850, 1750]; the wardrobe starts at 2000: gap 250 is a sliver;
			// wall 3: gaps 1300 and 1300; wall 0: gaps 1100 and 1100; 1 of 5
			"slivers": 0.80,
			// bed 1600 / 4200 = 0.38 -> 1; desk 1000 / 3200 = 0.3125 -> (0.3125 - 0.15) / 0.2 = 0.8125; mean 0.90625
			"proportion": 0.91,
			// bed wall_center 1, wardrobe corner 1, desk wall_center with a lattice snap 0; nightstand has no hints: 2 / 3
			"prefer": 0.67,
			// centroid 889 mm from the room centre (see TestLayoutBedroomBalanceNote): 1 - 889 / 924
			"balance": 0.04,
		},
		total: 0.71, points: 71,
	})
}

// Balance of the bedroom: the volumes w*d*h are bed 1.6e9, nightstand 8e7, wardrobe 1.584e9 and desk 4.5e8
// (total 3.714e9). The centroid is x = (1.6e9*1000 + 8e7*200 + 1.584e9*600 + 4.5e8*1600) / 3.714e9 = 884.9 and
// z = (1.6e9*2100 + 8e7*1100 + 1.584e9*3900 + 4.5e8*300) / 3.714e9 = 2628.0, which is 889 mm from the room
// centre (1600, 2100). With 0.35 * half diagonal = 0.35 * hypot(3200, 4200) / 2 = 924.0 the term is 1 - 889 / 924 = 0.04.
func TestLayoutBedroomBalanceNote(t *testing.T) {
	s := newScorer(t, rectRoom(3200, 4200), "bedroom", nil)
	g := graphOf(
		node("bed", "", "bed", 1600, 2000, 500, 1000, 2100, 90),
		node("ns", "", "nightstand", 400, 400, 500, 200, 1100, 90),
		node("wd", "", "wardrobe", 1200, 600, 2200, 600, 3900, 180),
		node("desk", "", "desk", 1000, 600, 750, 1600, 300, 0),
	)
	got := value(t, s, g, "balance")
	if got.Note != "mass centroid 889 mm from the room centre" {
		t.Errorf("note = %q", got.Note)
	}
}

// Living room 5000 x 4000 (20 m2). Door on wall 3 (x = 0) at z = 2000, window on wall 0.
//
//	sofa       1500 x 950 on wall 2, centred: box x 1750..3250, z 3050..4000
//	table      1000 x 500, 400 in front of the sofa: box x 2000..3000, z 2150..2650
//	tv stand   1500 x 450 opposite the sofa on wall 0: box x 1750..3250, z 0..450
//	armchair   700 x 700 free: box x 4300..5000, z 2450..3150, front towards -z
//	shelving   800 x 350 on wall 3 (lattice): box x 0..350, z 2950..3750
func TestLayoutLivingRoom(t *testing.T) {
	tv := node("tv", "lounge.tv_stand", "tv_stand", 1500, 450, 500, 2500, 225, 0)
	tv.Attach = model.Attachment{Kind: model.AttachOpposite, Wall: 0, Ref: "sofa", Snap: "wall_center"}
	runLayout(t, layoutCase{
		name: "living room", purpose: "living_room",
		room: rectRoom(5000, 4000, doorOn(3, 2000, 900), windowOn(0, 2500, 1600)),
		slots: []model.Slot{
			{ID: "lounge.sofa", Role: "sofa", Anchor: true, Required: true, Utility: 1, CountMin: 1, CountMax: 1, Place: []model.PlaceOption{wallPlace("wall_center")}},
			slot("lounge.coffee_table", "coffee_table", 0.55, 0, 1, model.PlaceOption{Kind: model.AttachFrontOf}),
			slot("lounge.tv_stand", "tv_stand", 0.7, 0, 1, model.PlaceOption{Kind: model.AttachOpposite, Prefer: []string{"wall_center"}}),
			slot("lounge.armchair", "armchair", 0.35, 0, 2),
			slot("storage.shelving", "shelving", 0.3, 0, 2, wallPlace("corner")),
		},
		nodes: []model.Node{
			withTypes(onWall(node("sofa", "lounge.sofa", "sofa", 1500, 950, 800, 2500, 3525, 180), 2, "wall_center"), "sofa.straight"),
			kindOf(node("table", "lounge.coffee_table", "coffee_table", 1000, 500, 400, 2500, 2400, 180), model.AttachFrontOf),
			withTypes(tv, "tv_stand.floor"),
			withTypes(kindOf(node("arm", "lounge.armchair", "armchair", 700, 700, 800, 4650, 2800, 180), model.AttachFree), "armchair"),
			withTypes(onWall(node("shelf", "storage.shelving", "shelving", 800, 350, 1800, 175, 3350, 90), 3, "lattice"), "shelving.open"),
		},
		want: map[string]float64{
			// (1 + 0.55 + 0.7 + 0.35 * 1/2 + 0.3 * 1/2) / (1 + 0.55 + 0.7 + 0.35 + 0.3) = 2.575 / 2.9
			"utility": 0.89,
			// sofa-table gap 400 -> 1; sofa-tv gap 2600 in [1800, 3500] -> 1; sofa-armchair gap 1050 ->
			// (1050 - 600) / 600 = 0.75; sofa faces the tv (cos 1) -> 1; tv faces the sofa (cos 1) -> 1;
			// mean (1 + 1 + 0.75 + 1 + 1) / 5 = 0.95
			"relations": 0.95,
			// footprints 3.37 m2 of 20 m2: free 83% >= 70% -> 1
			"openness": 1,
			// the sofa, the tv stand, the armchair and the shelving all have a free zone a walker can reach
			"walkway": 1,
			// door centre (0, 2000); the shelving is 950 mm away: (950 - 600) / 600
			"door_clearance": 0.58,
			// sofa 1 (wall_center), shelving 0.2 (lattice), tv opposite with offset 0 -> 1: 2.2 / 3
			"snap": 0.73,
			// wall 2 and wall 0 have gaps of 1750 on both sides; wall 3: door cuts [1550, 2450], the shelving
			// is at s 250..1050: gap 250 is a sliver, end gap 500; 1 of 6
			"slivers": 0.83,
			// sofa 1500 / 5000 = 0.3 -> (0.3 - 0.15) / 0.2 = 0.75
			"proportion": 0.75,
			// sofa 1, tv 1 (wall_center), shelving corner with a lattice snap 0: 2 / 3
			"prefer": 0.67,
			// volumes sofa 1.14e9, table 2e8, tv 3.375e8, armchair 3.92e8, shelving 5.04e8: centroid
			// (2372, 2860), 870 mm from the centre (2500, 2000); 1 - 870 / (0.35 * 3201.6) = 0.22
			"balance": 0.22,
		},
		total: 0.84, points: 84,
	})
}

// Office 3000 x 3600 (10.8 m2). Window on wall 0 at x 800..2200, door on wall 2 at x = 500.
//
//	desk     1400 x 700 on wall 0 centred on the window: box x 800..2200, z 0..700
//	chair    500 x 500 in front of the desk, right of its axis, facing the desk: box x 1650..2150, z 800..1300
//	shelving 800 x 350 on wall 2 (lattice): box x 1150..1950, z 3250..3600
func TestLayoutOffice(t *testing.T) {
	chair := node("chair", "work.chair", "office_chair", 500, 500, 900, 1900, 1050, 180)
	chair.Attach = model.Attachment{Kind: model.AttachFrontOf, Ref: "desk", Facing: model.FacingRef}
	runLayout(t, layoutCase{
		name: "office", purpose: "office",
		room: rectRoom(3000, 3600, windowOn(0, 1500, 1400), doorOn(2, 2500, 900)),
		slots: []model.Slot{
			{ID: "work.desk", Role: "desk", Anchor: true, Required: true, Utility: 1, CountMin: 1, CountMax: 1, Place: []model.PlaceOption{wallPlace("wall_center", "near_window")}},
			slot("work.chair", "office_chair", 0.5, 1, 1, model.PlaceOption{Kind: model.AttachFrontOf}),
			slot("storage.shelving", "shelving", 0.3, 0, 1, wallPlace("corner")),
			slot("lounge.armchair", "armchair", 0.2, 0, 1),
		},
		nodes: []model.Node{
			withTypes(onWall(node("desk", "work.desk", "desk", 1400, 700, 750, 1500, 350, 0), 0, "window_center"), "desk.standard"),
			chair,
			withTypes(onWall(node("shelf", "storage.shelving", "shelving", 800, 350, 1800, 1550, 3425, 180), 2, "lattice"), "shelving.open"),
		},
		want: map[string]float64{
			// (1 + 0.5 + 0.3) / (1 + 0.5 + 0.3 + 0.2) = 1.8 / 2.0
			"utility": 0.90,
			// chair_desk_facing: chair centre (1900, 1050), desk centre (1500, 350): direction (-400, -700),
			// cos = 700 / 806.2 = 0.8682 -> 0.8682 / 0.9 = 0.9647; desk_near_window: the desk is on the window -> 1; mean 0.9824
			"relations": 0.98,
			// footprints 1.51 m2 of 10.8 m2: free 86% -> 1
			"openness": 1,
			// the desk (zone x 800..2200, z 700..1500, free left of the chair) and the shelving are reachable
			"walkway": 1,
			// door centre (500, 3600); the shelving starts at x = 1150: 650 mm -> (650 - 600) / 600
			"door_clearance": 0.08,
			// desk window_center 1, shelving lattice 0.2: 1.2 / 2
			"snap": 0.60,
			// wall 0: gaps 800 and 800; wall 2: the door cuts [2050, 2950]; the shelving is at s 1050..1850:
			// gaps 1050 and 200 (sliver); 1 of 4
			"slivers": 0.75,
			// desk 1400 / 3000 = 0.467 -> 1
			"proportion": 1,
			// desk: wall_center not met (0), near_window 1 -> 1; shelving corner with a lattice snap -> 0; 1 / 2
			"prefer": 0.50,
			// volumes desk 7.35e8, chair 2.25e8, shelving 5.04e8: centroid 295 mm from the centre (1500, 1800);
			// 1 - 295 / (0.35 * 2343.1) = 0.64
			"balance": 0.64,
		},
		// function (3 * 0.9 + 2 * 0.9824) / 5 = 0.9329; comfort (2 * 1 + 2 * 1 + 0.0833) / 5 = 0.8167;
		// design (2 * 0.6 + 2 * 0.75 + 1 + 2 * 0.5 + 0.6409) / 8 = 0.6676;
		// total (0.45 * 0.9329 + 0.30 * 0.8167 + 0.10 * 0.6676) / 0.85 = 0.8607 (style_value not applicable)
		total: 0.86, points: 86,
	})
}

func TestLayoutNotesAreMeasuredFacts(t *testing.T) {
	// Every note of a populated layout is non-empty and carries a number or a reason.
	room := rectRoom(3000, 3600, windowOn(0, 1500, 1400), doorOn(2, 2500, 900))
	s := newScorer(t, room, "office", []model.Slot{slot("a", "desk", 1, 1, 1, wallPlace("corner"))})
	b := s.Full(graphOf(withTypes(onWall(node("d", "a", "desk", 1400, 700, 750, 700, 350, 0), 0, "corner_start"), "desk.standard")), &Style{0.5, 0.5, 0.5})
	for _, tm := range b.Terms {
		if tm.Note == "" {
			t.Errorf("%s has no note", tm.ID)
		}
		if tm.Applicable {
			digits := false
			for _, r := range tm.Note {
				digits = digits || (r >= '0' && r <= '9')
			}
			if !digits {
				t.Errorf("%s note %q has no number", tm.ID, tm.Note)
			}
		}
	}
}
