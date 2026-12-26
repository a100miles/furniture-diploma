package render

import (
	"github.com/a100miles/furniture-diploma/core/internal/designer/geom"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// wallPoint returns the pixel position at distance along mm along the wall
// and offsetPx pixels along the inward normal.
func wallPoint(v view, w model.WallFrame, along, offsetPx float64) (float64, float64) {
	x, y := v.pt(float64(w.Origin.X)+w.DirX*along, float64(w.Origin.Z)+w.DirZ*along)
	return x + w.NormX*offsetPx, y + w.NormZ*offsetPx
}

// opensIn reports whether a door swings into the room.
func opensIn(o model.Opening) bool { return o.Opens == "" || o.Opens == "in" }

// drawOpeningStrips draws the door swing strips (doors that open in) and the
// window zone strips as light areas on the floor.
func drawOpeningStrips(c *canvas, room model.Room, v view) {
	for i, o := range room.Openings {
		w, ok := geom.WallOf(room, o.Wall)
		if !ok {
			continue
		}
		switch {
		case o.Kind == model.OpeningDoor && opensIn(o):
			drawStrip(c, v, w, o, o.WidthMM, "door-strip", colourDoor, "0.14", i)
		case o.Kind == model.OpeningWindow:
			drawStrip(c, v, w, o, windowZoneMM, "window-strip", colourWindow, "0.07", i)
		}
	}
}

// drawStrip draws one wall strip of the given depth.
func drawStrip(c *canvas, v view, w model.WallFrame, o model.Opening, depth int, class, colour, opacity string, index int) {
	s, ok := geom.WallStrip(w, o.OffsetMM, o.WidthMM, depth)
	if !ok {
		return
	}
	c.empty("polygon", "class", class, "data-opening", itoa(index), "points", points(quadPixels(s.Quad(), v)),
		"fill", colour, "fill-opacity", opacity)
}

// drawOpenings cuts the openings into the walls and draws door leaves, swing
// arcs and window glazing.
func drawOpenings(c *canvas, room model.Room, v view) {
	for i, o := range room.Openings {
		w, ok := geom.WallOf(room, o.Wall)
		if !ok || o.WidthMM <= 0 {
			continue
		}
		lo, hi := float64(o.OffsetMM)-float64(o.WidthMM)/2, float64(o.OffsetMM)+float64(o.WidthMM)/2
		ax, ay := wallPoint(v, w, lo, 0)
		bx, by := wallPoint(v, w, hi, 0)
		c.open("g", "class", o.Kind, "data-opening", itoa(i))
		c.line(ax, ay, bx, by, "class", "gap", "stroke", colourFloor, "stroke-width", num(wallPx+2))
		switch o.Kind {
		case model.OpeningDoor:
			drawDoor(c, v, w, o, lo, hi)
		case model.OpeningWindow:
			drawWindow(c, v, w, lo, hi)
		}
		c.close("g")
	}
}

// drawDoor draws the jambs, the open leaf and its swing arc. The leaf is
// drawn open at 90 degrees: into the room for opens "in", outside for "out",
// and not at all for "none".
func drawDoor(c *canvas, v view, w model.WallFrame, o model.Opening, lo, hi float64) {
	for _, s := range []float64{lo, hi} {
		x0, y0 := wallPoint(v, w, s, -wallPx/2)
		x1, y1 := wallPoint(v, w, s, wallPx/2)
		c.line(x0, y0, x1, y1, "stroke", colourWall, "stroke-width", "2")
	}
	if o.Opens == "none" {
		return
	}
	hinge, free := lo, hi
	if o.Hinge == "end" {
		hinge, free = hi, lo
	}
	width := float64(o.WidthMM) * v.s
	dir := 1.0
	if !opensIn(o) {
		dir = -1
	}
	hx, hy := wallPoint(v, w, hinge, 0)
	tx, ty := hx+dir*w.NormX*width, hy+dir*w.NormZ*width // free end of the open leaf
	ex, ey := wallPoint(v, w, free, 0)                   // free end of the closed leaf
	cross := (tx-hx)*(ey-hy) - (ty-hy)*(ex-hx)
	sweep := "0"
	if cross > 0 {
		sweep = "1"
	}
	c.line(hx, hy, tx, ty, "class", "leaf", "stroke", colourDoor, "stroke-width", "2.5", "stroke-linecap", "round")
	c.empty("path", "class", "swing", "fill", "none", "stroke", colourDoor, "stroke-width", "1",
		"stroke-dasharray", "4 3",
		"d", "M"+num(tx)+" "+num(ty)+" A"+num(width)+" "+num(width)+" 0 0 "+sweep+" "+num(ex)+" "+num(ey))
}

// drawWindow draws the glazing as a double line across the wall.
func drawWindow(c *canvas, v view, w model.WallFrame, lo, hi float64) {
	for _, n := range []float64{-2, 2} {
		x0, y0 := wallPoint(v, w, lo, n)
		x1, y1 := wallPoint(v, w, hi, n)
		c.line(x0, y0, x1, y1, "class", "glass", "stroke", colourWindow, "stroke-width", "1.5")
	}
	for _, s := range []float64{lo, hi} {
		x0, y0 := wallPoint(v, w, s, -wallPx/2)
		x1, y1 := wallPoint(v, w, s, wallPx/2)
		c.line(x0, y0, x1, y1, "stroke", colourWindow, "stroke-width", "1.5")
	}
}
