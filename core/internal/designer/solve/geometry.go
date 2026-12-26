package solve

import (
	"slices"

	"github.com/a100miles/furniture-diploma/core/internal/designer/geom"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// roomGeometry is the room as the local validity checks need it: shapes
// computed once, with the vertical limits that decide which bodies meet them.
type roomGeometry struct {
	poly   []model.Vec
	bounds model.Rect
	// voids are the parts of the bounds that are not in the room, as
	// rectangles (empty for a rectangular room). An exact rectangle is in the
	// room exactly when it is in the bounds and overlaps no void.
	voids     []model.Rect
	clear     int // clear_height_mm: bodies above it do not block people
	obstacles []obstacle
	doors     []strip // swing strips of doors that open into the room
	windows   []strip // window zones
}

type obstacle struct {
	shape       geom.Shape
	bottom, top int
	walkable    bool
}

// strip is the wall strip of an opening. limit is the door height for a door
// swing (H3: bodies starting below it are blocked) and the sill for a window
// zone (H4: bodies reaching above it are blocked).
type strip struct {
	shape geom.Shape
	limit int
}

// newRoomGeometry precomputes the shapes of obstacles, door swings and
// window zones with the same geom helpers the validator uses, so the local
// checks and rules H1 to H5 cannot disagree about them.
func newRoomGeometry(room model.Room, cfg model.ValidatorConfig) roomGeometry {
	g := roomGeometry{poly: room.Polygon, bounds: room.Bounds(), clear: cfg.ClearHeightMM}
	g.voids = voidCells(room.Polygon, g.bounds)
	for _, o := range room.Obstacles {
		if !geom.IsEmpty(o.Rect) {
			g.obstacles = append(g.obstacles, obstacle{geom.ExactShape(o.Rect), o.BottomMM, o.TopMM, o.Walkable})
		}
	}
	for _, o := range room.Openings {
		switch {
		case o.Kind == model.OpeningDoor && (o.Opens == "" || o.Opens == "in"):
			height := o.HeightMM
			if height <= 0 {
				height = cfg.DoorHeightMM
			}
			if s, ok := openingStrip(room, o, o.WidthMM); ok {
				g.doors = append(g.doors, strip{s, height})
			}
		case o.Kind == model.OpeningWindow:
			if s, ok := openingStrip(room, o, cfg.WindowZoneMM); ok {
				g.windows = append(g.windows, strip{s, o.SillMM})
			}
		}
	}
	return g
}

func openingStrip(room model.Room, o model.Opening, depth int) (geom.Shape, bool) {
	w, ok := geom.WallOf(room, o.Wall)
	if !ok {
		return geom.Shape{}, false
	}
	return geom.WallStrip(w, o.OffsetMM, o.WidthMM, depth)
}

// voidCells splits the bounds of a rectilinear room along every vertex
// coordinate. Each cell is then either inside the room or outside it, which the
// geometry kernel decides once per cell; the outside ones are returned.
func voidCells(poly []model.Vec, bounds model.Rect) []model.Rect {
	xs, zs := []int{bounds.X0, bounds.X1}, []int{bounds.Z0, bounds.Z1}
	for _, v := range poly {
		xs, zs = append(xs, v.X), append(zs, v.Z)
	}
	slices.Sort(xs)
	slices.Sort(zs)
	xs, zs = slices.Compact(xs), slices.Compact(zs)
	var voids []model.Rect
	for i := 0; i+1 < len(xs); i++ {
		for j := 0; j+1 < len(zs); j++ {
			cell := model.Rect{X0: xs[i], Z0: zs[j], X1: xs[i+1], Z1: zs[j+1]}
			if !geom.InsideRoom(poly, geom.ExactShape(cell)) {
				voids = append(voids, cell)
			}
		}
	}
	return voids
}

// inside is the inside-room test (H1). An exact rectangle, which is every
// footprint and zone of an axis-aligned node, is tested against the bounds
// and the voids; anything else goes to the geometry kernel.
func (g *roomGeometry) inside(s geom.Shape) bool {
	if !s.Exact {
		return geom.InsideRoom(g.poly, s)
	}
	r := s.R
	if r.X0 < g.bounds.X0 || r.Z0 < g.bounds.Z0 || r.X1 > g.bounds.X1 || r.Z1 > g.bounds.Z1 {
		return false
	}
	for _, v := range g.voids {
		if geom.RectsOverlap(r, v) {
			return false
		}
	}
	return true
}
