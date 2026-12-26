// Package render draws a room design as a top-down floor plan in SVG.
//
// The plan uses the frames of spec/conventions.md: world x runs to the right
// and world z runs down the page, so wall 0 of a rectangular room is the top
// edge. The output is a standalone, deterministic SVG document.
package render

import (
	"math"
	"strings"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// Options controls what Plan draws.
type Options struct {
	WidthPx    int               // output width in pixels, default 900; height follows the room aspect ratio
	Title      string            // optional caption above the plan
	Subtitle   string            // optional second line, e.g. "score 78 - 612 000 KZT"
	ShowZones  bool              // draw use zones and access zones of the bodies
	ShowLabels bool              // draw a short label in each item
	ShowGrid   bool              // 500 mm grid
	Labels     map[string]string // optional label per node id; fallback is the node's role
	Violations []model.Violation // nodes named here are outlined in red
}

// DefaultOptions returns the options of a plain plan with labels.
func DefaultOptions() Options {
	return Options{WidthPx: 900, ShowLabels: true}
}

// Layout constants in pixels.
const (
	marginLeft   = 52.0
	marginRight  = 24.0
	marginBottom = 44.0
	dimBand      = 36.0 // room above the plan for the width dimension
	titleLine    = 24.0
	subtitleLine = 18.0
	gridStepMM   = 500
	windowZoneMM = 500
	wallPx       = 7.0
)

// view maps world millimetres to pixels.
type view struct {
	minX, minZ float64 // world origin of the plan
	ox, oz     float64 // pixel position of that origin
	s          float64 // pixels per millimetre
}

// pt maps a world point to pixels.
func (v view) pt(x, z float64) (float64, float64) {
	return v.ox + (x-v.minX)*v.s, v.oz + (z-v.minZ)*v.s
}

// Plan draws the room and the given bodies in the given order.
func Plan(room model.Room, bodies []model.Body, opt Options) string {
	if norm, err := room.Normalize(); err == nil {
		room = norm
	}
	if opt.WidthPx <= 0 {
		opt.WidthPx = 900
	}
	b := room.Bounds()
	if len(room.Polygon) < 3 {
		b = model.Rect{X1: 1000, Z1: 1000}
	}
	w, l := float64(b.X1-b.X0), float64(b.Z1-b.Z0)
	if w <= 0 || l <= 0 {
		w, l = 1000, 1000
	}

	top := dimBand + 10
	if opt.Title != "" {
		top += titleLine
	}
	if opt.Subtitle != "" {
		top += subtitleLine
	}
	width := float64(opt.WidthPx)
	v := view{minX: float64(b.X0), minZ: float64(b.Z0), ox: marginLeft, oz: top}
	v.s = (width - marginLeft - marginRight) / w
	height := math.Ceil(top + l*v.s + marginBottom)

	c := &canvas{}
	c.raw(`<?xml version="1.0" encoding="UTF-8"?>`)
	c.open("svg", "xmlns", "http://www.w3.org/2000/svg",
		"viewBox", "0 0 "+num(width)+" "+num(height),
		"width", num(width), "height", num(height),
		"font-family", "Helvetica, Arial, sans-serif")
	c.empty("rect", "x", "0", "y", "0", "width", num(width), "height", num(height), "fill", "#ffffff")
	drawDefs(c, room, v)
	drawTitle(c, opt, width)

	drawFloor(c, room, v)
	if opt.ShowGrid {
		drawGrid(c, b, v)
	}
	drawOpeningStrips(c, room, v)
	drawObstacles(c, room, v)

	bad := violatedIDs(opt.Violations)
	for _, body := range bodies {
		drawBody(c, body, v, opt, bad[body.ID])
	}
	if opt.ShowZones {
		for _, body := range bodies {
			drawZones(c, body, v)
		}
	}

	drawWalls(c, room, v)
	drawOpenings(c, room, v)
	drawDimensions(c, b, v)
	drawScaleBar(c, v, l)
	c.close("svg")
	return c.b.String()
}

// GraphPlan draws every node of a Design Graph as its bounding box.
func GraphPlan(g *model.Graph, opt Options) string {
	bodies := make([]model.Body, len(g.Nodes))
	for i, n := range g.Nodes {
		bodies[i] = model.Body{ID: n.ID, Role: n.Role, DimsMM: n.DimsMM, BottomMM: n.BottomMM, Pose: n.Pose}
	}
	return Plan(g.Room, bodies, opt)
}

// violatedIDs collects the node ids named by the violations.
func violatedIDs(vs []model.Violation) map[string]bool {
	m := map[string]bool{}
	for _, v := range vs {
		for _, n := range v.Nodes {
			m[n] = true
		}
	}
	return m
}

// drawTitle writes the optional caption lines, shortened to the page width.
func drawTitle(c *canvas, opt Options, width float64) {
	y := 22.0
	if opt.Title != "" {
		t, _ := fitText(opt.Title, width-2*marginLeft, 16)
		c.text(t, "x", num(marginLeft), "y", num(y), "font-size", "16", "font-weight", "bold", "fill", colourText)
		y += subtitleLine
	}
	if opt.Subtitle != "" {
		t, _ := fitText(opt.Subtitle, width-2*marginLeft, 12)
		c.text(t, "x", num(marginLeft), "y", num(y), "font-size", "12", "fill", colourDim)
	}
}

// drawDefs defines the hatch pattern of obstacles and the room clip path.
func drawDefs(c *canvas, room model.Room, v view) {
	c.open("defs")
	c.open("pattern", "id", "hatch", "width", "6", "height", "6", "patternUnits", "userSpaceOnUse", "patternTransform", "rotate(45)")
	c.line(0, 0, 0, 6, "stroke", "#777777", "stroke-width", "1.5")
	c.close("pattern")
	c.open("clipPath", "id", "room-clip")
	c.empty("polygon", "points", points(roomPoints(room, v)))
	c.close("clipPath")
	c.close("defs")
}

// roomPoints returns the room polygon in pixels.
func roomPoints(room model.Room, v view) [][2]float64 {
	pts := make([][2]float64, len(room.Polygon))
	for i, p := range room.Polygon {
		x, y := v.pt(float64(p.X), float64(p.Z))
		pts[i] = [2]float64{x, y}
	}
	return pts
}

// drawFloor fills the room polygon.
func drawFloor(c *canvas, room model.Room, v view) {
	c.empty("polygon", "class", "floor", "points", points(roomPoints(room, v)), "fill", colourFloor)
}

// drawGrid draws the 500 mm grid inside the room.
func drawGrid(c *canvas, b model.Rect, v view) {
	c.open("g", "class", "grid", "clip-path", "url(#room-clip)", "stroke", colourGrid, "stroke-width", "0.75")
	x0, y0 := v.pt(float64(b.X0), float64(b.Z0))
	x1, y1 := v.pt(float64(b.X1), float64(b.Z1))
	for x := b.X0; x <= b.X1; x += gridStepMM {
		px, _ := v.pt(float64(x), 0)
		c.line(px, y0, px, y1)
	}
	for z := b.Z0; z <= b.Z1; z += gridStepMM {
		_, py := v.pt(0, float64(z))
		c.line(x0, py, x1, py)
	}
	c.close("g")
}

// drawObstacles draws obstacles as hatched rectangles.
func drawObstacles(c *canvas, room model.Room, v view) {
	for _, o := range room.Obstacles {
		x0, y0 := v.pt(float64(o.Rect.X0), float64(o.Rect.Z0))
		x1, y1 := v.pt(float64(o.Rect.X1), float64(o.Rect.Z1))
		c.empty("rect", "class", "obstacle", "data-id", o.ID,
			"x", num(x0), "y", num(y0), "width", num(x1-x0), "height", num(y1-y0),
			"fill", "url(#hatch)", "stroke", "#555555", "stroke-width", "1")
	}
}

// drawWalls draws the room outline as thick walls.
func drawWalls(c *canvas, room model.Room, v view) {
	c.empty("polygon", "class", "walls", "points", points(roomPoints(room, v)),
		"fill", "none", "stroke", colourWall, "stroke-width", num(wallPx), "stroke-linejoin", "miter")
}

// label is the text shown for a body: the explicit label, else the role with
// underscores replaced by spaces, else the id.
func label(b model.Body, opt Options) string {
	if t, ok := opt.Labels[b.ID]; ok {
		return t
	}
	if b.Role != "" {
		return strings.ReplaceAll(b.Role, "_", " ")
	}
	return b.ID
}
