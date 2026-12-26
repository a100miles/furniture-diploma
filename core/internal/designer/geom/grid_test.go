package geom

import (
	"errors"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

func cfg() model.ValidatorConfig { return model.DefaultValidatorConfig() }

func mustGrid(t *testing.T, poly []model.Vec) *Grid {
	t.Helper()
	g, err := NewGrid(model.Room{Polygon: poly}, cfg())
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func countBlocked(g *Grid) int {
	n := 0
	for _, b := range g.blocked {
		if b {
			n++
		}
	}
	return n
}

func TestNewGridErrors(t *testing.T) {
	diag := []model.Vec{{X: 0, Z: 0}, {X: 4000, Z: 0}, {X: 4000, Z: 3000}, {X: 0, Z: 3500}}
	cases := []struct {
		name string
		room model.Room
		cfg  model.ValidatorConfig
		want error
	}{
		{"diagonal wall", model.Room{Polygon: diag}, cfg(), ErrUnsupportedRoom},
		{"empty polygon", model.Room{}, cfg(), ErrUnsupportedRoom},
		{"negative grid", model.Room{Polygon: rectPoly(1000, 1000)}, model.ValidatorConfig{GridMM: -5, WalkwayMM: 600}, ErrInvalidConfig},
		{"huge room", model.Room{Polygon: rectPoly(1_000_000, 1_000_000)}, cfg(), ErrGridTooLarge},
	}
	for _, c := range cases {
		if _, err := NewGrid(c.room, c.cfg); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
	}
}

func TestGridRoomMask(t *testing.T) {
	// 4000 x 3500 at 50 mm: 80 x 70 cells, all inside.
	if g := mustGrid(t, rectPoly(4000, 3500)); g.nx != 80 || g.nz != 70 || countBlocked(g) != 0 {
		t.Errorf("rect: %d x %d cells, %d blocked", g.nx, g.nz, countBlocked(g))
	}
	// 4010 x 3500: the 10 mm sliver column of cells is not entirely inside.
	if g := mustGrid(t, rectPoly(4010, 3500)); g.nx != 81 || countBlocked(g) != 70 {
		t.Errorf("partial column: nx=%d blocked=%d, want 81 and 70", g.nx, countBlocked(g))
	}
	// L room: notch 2000 x 2000 mm = 40 x 40 cells.
	g := mustGrid(t, lPoly())
	if g.nx != 80 || g.nz != 80 || countBlocked(g) != 40*40 {
		t.Errorf("L room: %d x %d cells, %d blocked, want 80 x 80 and 1600", g.nx, g.nz, countBlocked(g))
	}
	if !g.blocked[50*g.nx+60] || g.blocked[50*g.nx+10] || g.blocked[10*g.nx+60] {
		t.Error("notch cell must be blocked, leg and bar cells free")
	}
}

func TestGridRoomMaskNotchNotOnGrid(t *testing.T) {
	// The notch edge x = 2025 splits cells: those that touch the notch are blocked.
	poly := []model.Vec{{X: 0, Z: 0}, {X: 4000, Z: 0}, {X: 4000, Z: 2000}, {X: 2025, Z: 2000}, {X: 2025, Z: 4000}, {X: 0, Z: 4000}}
	g := mustGrid(t, poly)
	if !g.blocked[60*g.nx+40] { // x 2000..2050 straddles 2025
		t.Error("cell straddling the notch edge must be blocked")
	}
	if g.blocked[60*g.nx+39] { // x 1950..2000 is entirely in the leg
		t.Error("cell left of the notch edge must be free")
	}
}

func TestGridBlockAndFlood(t *testing.T) {
	g := mustGrid(t, rectPoly(3000, 4000))
	g.Freeze()
	// Fence across the room at z 2400..3000 with a gap x 1200..1800 (12 cells).
	g.Block(ExactShape(model.Rect{X0: 0, Z0: 2400, X1: 1200, Z1: 3000}))
	g.Block(ExactShape(model.Rect{X0: 1800, Z0: 2400, X1: 3000, Z1: 3000}))
	g.Build()
	var r Reach
	door := model.Rect{X0: 1000, Z0: 3350, X1: 2000, Z1: 4000}
	if !g.Flood(door, &r) {
		t.Fatal("no seed")
	}
	if !g.Accessible(&r, ExactShape(model.Rect{X0: 700, Z0: 2000, X1: 2300, Z1: 2600})) {
		t.Error("600 mm gap should let the walker through")
	}
	// Close the gap to 550 mm.
	g.Reset()
	g.Block(ExactShape(model.Rect{X0: 0, Z0: 2400, X1: 1200, Z1: 3000}))
	g.Block(ExactShape(model.Rect{X0: 1750, Z0: 2400, X1: 3000, Z1: 3000}))
	g.Build()
	if !g.Flood(door, &r) {
		t.Fatal("no seed")
	}
	if g.Accessible(&r, ExactShape(model.Rect{X0: 700, Z0: 2000, X1: 2300, Z1: 2600})) {
		t.Error("550 mm gap must stop the walker")
	}
	if !g.Accessible(&r, ExactShape(model.Rect{X0: 700, Z0: 3000, X1: 2300, Z1: 3600})) {
		t.Error("the area below the fence is reachable")
	}
}

func TestGridFloodNoSeed(t *testing.T) {
	g := mustGrid(t, rectPoly(3000, 4000))
	g.Block(ExactShape(model.Rect{X0: 1000, Z0: 3500, X1: 2000, Z1: 4000}))
	g.Build()
	var r Reach
	if g.Flood(model.Rect{X0: 1000, Z0: 3350, X1: 2000, Z1: 4000}, &r) {
		t.Error("blocked doorway has no seed")
	}
	if g.Accessible(&r, ExactShape(model.Rect{X0: 0, Z0: 0, X1: 3000, Z1: 4000})) {
		t.Error("nothing is accessible without seeds")
	}
}

func TestGridRoomSmallerThanWalker(t *testing.T) {
	g := mustGrid(t, rectPoly(500, 500))
	g.Build()
	var r Reach
	if g.Flood(model.Rect{X0: 0, Z0: 0, X1: 500, Z1: 500}, &r) {
		t.Error("a 500 mm room fits no 600 mm walker")
	}
}

func TestGridBlockQuadIsConservative(t *testing.T) {
	g := mustGrid(t, rectPoly(3000, 3000))
	g.Block(WorldShape(model.Pose{XMM: 1500, ZMM: 1500, RotDeg: 45}, model.Rect{X0: -500, Z0: -500, X1: 500, Z1: 500}))
	// The centre cell and the cells next to the diamond's corner (1500 + 707) are blocked.
	if !g.blocked[30*g.nx+30] || !g.blocked[30*g.nx+43] {
		t.Error("cells inside the diamond must be blocked")
	}
	if g.blocked[0] || g.blocked[30*g.nx+46] {
		t.Error("cells far from the diamond must stay free")
	}
	// Diamond area = 1000^2 mm^2 = 400 cells; the blocked set is a superset of it.
	if n := countBlocked(g); n < 400 || n > 520 {
		t.Errorf("blocked %d cells, want between 400 and 520", n)
	}
}

func TestGridReuseDoesNotAllocate(t *testing.T) {
	g := mustGrid(t, rectPoly(6000, 5000))
	g.Freeze()
	var r Reach
	body := ExactShape(model.Rect{X0: 1000, Z0: 1000, X1: 2600, Z1: 3000})
	seed := model.Rect{X0: 2500, Z0: 4350, X1: 3500, Z1: 5000}
	run := func() {
		g.Reset()
		g.Block(body)
		g.Build()
		g.Flood(seed, &r)
		g.Accessible(&r, body)
	}
	run()
	if n := testing.AllocsPerRun(20, run); n != 0 {
		t.Errorf("re-blocking allocated %v times per run", n)
	}
}
