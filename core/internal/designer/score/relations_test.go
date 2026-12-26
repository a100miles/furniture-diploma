package score

import (
	"math"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// The default knowledge base relations used here:
//   sofa_coffee_table      distance 350..450
//   sofa_tv_distance       distance 1800..3500
//   sofa_armchair_distance distance 1200..2400
//   sofa_tv_facing         facing sofa -> tv_stand
//   chair_desk_facing      facing office_chair -> desk
//   desk_near_window       near_window desk
//   nightstand_symmetry    symmetry nightstand about bed

// sofaAndTable puts a 2000 x 900 sofa (z 550..1450) and a 1000 x 500 table whose
// near edge is gap mm in front of the sofa.
func sofaAndTable(gap int) *model.Graph {
	return graphOf(
		node("sofa", "", "sofa", 2000, 900, 800, 2000, 1000, 0),
		node("table", "", "coffee_table", 1000, 500, 400, 2000, 1450+gap+250, 0),
	)
}

func TestRelationDistance(t *testing.T) {
	s := newScorer(t, rectRoom(4000, 5000), "living_room", nil)
	cases := []struct {
		gap  int
		want float64
	}{
		{0, 0}, {100, 0}, {175, 0}, // 0 at min/2 = 175
		{262, 87.0 / 175}, // (262 - 175) / (350 - 175)
		{350, 1}, {400, 1}, {450, 1},
		{562, 1 - 112.0/225}, // falls from 1 at 450 to 0 at 675: (675 - 562) / 225
		{675, 0}, {1000, 0},
	}
	for _, c := range cases {
		wantValue(t, value(t, s, sofaAndTable(c.gap), "relations"), c.want)
	}
	// The distance is edge to edge: a table beside the sofa, 400 mm to the right of its end, is also 400 away.
	g := graphOf(
		node("sofa", "", "sofa", 2000, 900, 800, 1000, 1000, 0),
		node("table", "", "coffee_table", 1000, 500, 400, 2000+400+500, 1000, 0),
	)
	wantValue(t, value(t, s, g, "relations"), 1)
	// Corner distance: dx = 300, dz = 400 -> 500, inside nothing: sofa_coffee_table 500 -> (675-500)/225.
	g = graphOf(
		node("sofa", "", "sofa", 2000, 900, 800, 1000, 1000, 0),
		node("table", "", "coffee_table", 1000, 500, 400, 2000+300+500, 1450+400+250, 0),
	)
	wantValue(t, value(t, s, g, "relations"), (675.0-500)/225)
	// The best pair counts: a second table far away does not hurt.
	g = sofaAndTable(400)
	g.Nodes = append(g.Nodes, node("far", "", "coffee_table", 1000, 500, 400, 2000, 4000, 0))
	wantValue(t, value(t, s, g, "relations"), 1)
	// Overlapping boxes have distance 0.
	g = graphOf(
		node("sofa", "", "sofa", 2000, 900, 800, 2000, 1000, 0),
		node("table", "", "coffee_table", 1000, 500, 400, 2000, 1000, 0),
	)
	wantValue(t, value(t, s, g, "relations"), 0)
	// A rotated table uses its quad bounds: 90 degrees swaps its sides, the near edge moves by 250.
	g = sofaAndTable(400)
	g.Nodes[1].Pose = model.Pose{XMM: 2000, ZMM: 1450 + 400 + 500, RotDeg: 90}
	wantValue(t, value(t, s, g, "relations"), 1)
}

func TestRelationFacing(t *testing.T) {
	s := newScorer(t, rectRoom(4000, 5000), "office", nil)
	desk := node("desk", "", "desk", 1200, 600, 750, 2000, 1000, 0)
	chair := func(x, z, rot int) *model.Graph {
		return graphOf(desk, node("chair", "", "office_chair", 500, 500, 900, x, z, rot))
	}
	// The chair faces -z (rot 180) at (2000, 2000); the desk centre is straight ahead: cos = 1 -> 1.
	wantValue(t, value(t, s, chair(2000, 2000, 180), "relations"), 1)
	// Facing away (rot 0): cos = -1 -> 0.
	wantValue(t, value(t, s, chair(2000, 2000, 0), "relations"), 0)
	// Facing sideways (rot 90): cos = 0 -> 0.
	wantValue(t, value(t, s, chair(2000, 2000, 90), "relations"), 0)
	// The desk is at (dx, dz) = (800, -600) from the chair, length 1000: cos = 0.6 with front (0,-1) -> 0.6 / 0.9.
	wantValue(t, value(t, s, chair(1200, 1600, 180), "relations"), 0.6/0.9)
	// cos 0.9 and above is 1: dz = -900, dx = 436 is not integral; use the 3-4-5 triangle 0.8: 0.8 / 0.9 -> 0.8889.
	wantValue(t, value(t, s, chair(2000-600, 1000+800, 180), "relations"), 0.8/0.9)
	// A chair on top of the desk centre (same centre): the direction is undefined -> cos 0 -> 0.
	wantValue(t, value(t, s, chair(2000, 1000, 180), "relations"), 0)
	// A rotation that is not a multiple of 90: front (sin 45, cos 45); the desk is at 45 degrees to it.
	g := chair(2000+1000, 1000-1000, 225) // front = (sin 225, cos 225) = (-0.7071, -0.7071); desk at (-1000, +1000)
	wantValue(t, value(t, s, g, "relations"), 0)
	g = chair(2000+1000, 1000+1000, 225) // desk at (-1000, -1000): cos = 1
	wantValue(t, value(t, s, g, "relations"), 1)
}

func TestRelationNearWindow(t *testing.T) {
	// Window on wall 0 centred at x = 2000, width 1000: strip x 1500..2500 at z = 0.
	room := rectRoom(4000, 5000, windowOn(0, 2000, 1000))
	s := newScorer(t, room, "office", nil)
	deskAt := func(x, z int) *model.Graph { return graphOf(node("desk", "", "desk", 1200, 600, 750, x, z, 0)) }
	// Edge-to-edge distance gap: 1.0 within 1000, 0.5 at 2000, 0 at 3000.
	wantValue(t, value(t, s, deskAt(2000, 300), "relations"), 1)     // touches the strip
	wantValue(t, value(t, s, deskAt(2000, 1300), "relations"), 1)    // gap 1000
	wantValue(t, value(t, s, deskAt(2000, 2300), "relations"), 0.5)  // gap 2000
	wantValue(t, value(t, s, deskAt(2000, 3300), "relations"), 0)    // gap 3000
	wantValue(t, value(t, s, deskAt(2000, 1800), "relations"), 0.75) // gap 1500
	// Sideways: the desk x 100..1300 is 200 left of the strip, z gap 700: hypot(200, 700)...
	// the desk box is x 100..1300 (centre 700), the strip starts at 1500: dx = 200; z gap 1000 -> hypot(200, 1000) = 1019.8.
	wantValue(t, value(t, s, deskAt(700, 1300), "relations"), (3000-math.Hypot(200, 1000))/2000)
	// Not applicable without windows.
	wantNA(t, value(t, newScorer(t, rectRoom(4000, 5000), "office", nil), deskAt(2000, 300), "relations"))
	// The window on a wall that does not exist is ignored.
	wantNA(t, value(t, newScorer(t, rectRoom(4000, 5000, windowOn(8, 2000, 1000)), "office", nil), deskAt(2000, 300), "relations"))
}

func TestRelationSymmetry(t *testing.T) {
	s := newScorer(t, rectRoom(4000, 5000), "bedroom", nil)
	bed := node("bed", "", "bed", 1600, 2000, 500, 2000, 1000, 0) // x 1200..2800
	ns := func(id string, x, z int) model.Node { return node(id, "", "nightstand", 400, 400, 500, x, z, 0) }
	// Neighbours beyond the edge of the bed: |lx| >= 800.
	wantValue(t, value(t, s, graphOf(bed, ns("l", 1000, 300), ns("r", 3000, 300)), "relations"), 1)
	wantValue(t, value(t, s, graphOf(bed, ns("r", 3000, 300)), "relations"), 0.5)
	wantValue(t, value(t, s, graphOf(bed, ns("l", 1000, 300)), "relations"), 0.5)
	// Two on the same side: still one side.
	wantValue(t, value(t, s, graphOf(bed, ns("a", 3000, 300), ns("b", 3000, 1300)), "relations"), 0.5)
	// A nightstand in front of the bed (lx = 0) is on neither side: not applicable.
	wantNA(t, value(t, s, graphOf(bed, ns("f", 2000, 2400)), "relations"))
	// No nightstand, or no bed: not applicable.
	wantNA(t, value(t, s, graphOf(bed), "relations"))
	wantNA(t, value(t, s, graphOf(ns("a", 3000, 300)), "relations"))
	// A bed rotated by 180 degrees swaps left and right but not the result.
	bed180 := node("bed", "", "bed", 1600, 2000, 500, 2000, 1000, 180)
	wantValue(t, value(t, s, graphOf(bed180, ns("l", 1000, 300), ns("r", 3000, 300)), "relations"), 1)
	wantValue(t, value(t, s, graphOf(bed180, ns("l", 1000, 300)), "relations"), 0.5)
	// The better of two beds counts.
	bed2 := node("bed2", "", "bed", 1600, 2000, 500, 2000, 4000, 0)
	wantValue(t, value(t, s, graphOf(bed, bed2, ns("l", 1000, 300), ns("r", 3000, 300)), "relations"), 1)
}

func TestRelationsMean(t *testing.T) {
	s := newScorer(t, rectRoom(5000, 6000), "living_room", nil)
	// sofa_coffee_table: gap 400 -> 1. sofa_armchair_distance: gap 0 (touching) -> 0.
	// Other relations lack a role. Mean = 0.5, one of two fully satisfied.
	g := graphOf(
		node("sofa", "", "sofa", 2000, 900, 800, 2000, 1000, 0),
		node("table", "", "coffee_table", 1000, 500, 400, 2000, 1450+400+250, 0),
		node("arm", "", "armchair", 800, 800, 800, 3400, 1000, 0), // x 3000..3800, touches the sofa at x 3000
	)
	got := value(t, s, g, "relations")
	wantValue(t, got, 0.5)
	if got.Note != "1 of 2 relations fully satisfied" {
		t.Errorf("note = %q", got.Note)
	}
	// No pair of roles: not applicable, with a reason.
	got = value(t, s, graphOf(node("sofa", "", "sofa", 2000, 900, 800, 2000, 1000, 0)), "relations")
	wantNA(t, got)
	if got.Note == "" {
		t.Error("empty note")
	}
}
