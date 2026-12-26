package render

import (
	"math"
	"strconv"

	"github.com/a100miles/furniture-diploma/core/internal/designer/geom"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// Text sizes of the in-body labels, in pixels.
const (
	labelFont    = 11.0
	labelFontMin = 9.0
	dimsFont     = 9.0
	textPad      = 4.0
)

// itoa formats an int.
func itoa(i int) string { return strconv.Itoa(i) }

// quadPixels converts a world quad to pixel points.
func quadPixels(q model.Quad, v view) [][2]float64 {
	pts := make([][2]float64, len(q))
	for i, p := range q {
		x, y := v.pt(p[0], p[1])
		pts[i] = [2]float64{x, y}
	}
	return pts
}

// roundedPath returns the SVG path of a convex polygon with its corners
// rounded by radius r pixels.
func roundedPath(pts [][2]float64, r float64) string {
	n := len(pts)
	toward := func(from, to [2]float64) [2]float64 {
		dx, dy := to[0]-from[0], to[1]-from[1]
		d := math.Hypot(dx, dy)
		if d == 0 {
			return from
		}
		k := math.Min(r, d/2) / d
		return [2]float64{from[0] + dx*k, from[1] + dy*k}
	}
	path := ""
	for i := range pts {
		prev, cur, next := pts[(i+n-1)%n], pts[i], pts[(i+1)%n]
		a, b := toward(cur, prev), toward(cur, next)
		if i == 0 {
			path += "M" + num(a[0]) + " " + num(a[1])
		} else {
			path += "L" + num(a[0]) + " " + num(a[1])
		}
		path += "Q" + num(cur[0]) + " " + num(cur[1]) + " " + num(b[0]) + " " + num(b[1])
	}
	return path + "Z"
}

// drawBody draws one body: footprint, front indicator, label and, when the
// body is named in a violation, a red outline.
func drawBody(c *canvas, b model.Body, v view, opt Options, violated bool) {
	shapes := geom.Footprint(b)
	if len(shapes) == 0 {
		return
	}
	col := colourOf(b.Role)
	c.open("g", "class", "body", "data-id", b.ID, "data-role", b.Role)

	path := ""
	for _, s := range shapes {
		path += roundedPath(quadPixels(s.Quad(), v), 4)
	}
	c.empty("path", "class", "footprint", "d", path, "fill", col.fill, "stroke", col.stroke,
		"stroke-width", "1.5", "stroke-linejoin", "round")
	drawFront(c, b, v, col)
	if violated {
		c.empty("path", "class", "violation", "d", path, "fill", "none", "stroke", colourViolation,
			"stroke-width", "3", "stroke-linejoin", "round")
	}
	if opt.ShowLabels {
		drawLabel(c, b, v, label(b, opt))
	}
	c.close("g")
}

// drawFront draws the front indicator: a thick line just inside the front
// edge (local +z) of the bounding box.
func drawFront(c *canvas, b model.Body, v view, col swatch) {
	w, d := float64(b.DimsMM[0]), float64(b.DimsMM[1])
	inset := 2.5 / v.s
	lz := d/2 - inset
	lx := w/2 - 6/v.s
	x0, z0 := model.LocalToWorld(b.Pose, -lx, lz)
	x1, z1 := model.LocalToWorld(b.Pose, lx, lz)
	px0, py0 := v.pt(x0, z0)
	px1, py1 := v.pt(x1, z1)
	c.line(px0, py0, px1, py1, "class", "front", "stroke", col.stroke, "stroke-width", "4", "stroke-linecap", "round")
}

// labelBox returns the pixel size available for text and the pixel centre of
// the largest footprint rectangle of the body. Text is horizontal, so for
// quarter turns the local sides swap; for other rotations the box is the
// inscribed square of the rectangle.
func labelBox(b model.Body, v view) (cx, cy, w, h float64) {
	best := model.Rect{}
	bestArea := -1
	for _, r := range b.LocalRects() {
		if a := (r.X1 - r.X0) * (r.Z1 - r.Z0); a > bestArea {
			best, bestArea = r, a
		}
	}
	lw, ld := float64(best.X1-best.X0)*v.s, float64(best.Z1-best.Z0)*v.s
	x, z := model.LocalToWorld(b.Pose, float64(best.X0+best.X1)/2, float64(best.Z0+best.Z1)/2)
	cx, cy = v.pt(x, z)
	switch {
	case !model.IsCardinal(b.Pose.RotDeg):
		s := math.Min(lw, ld) / math.Sqrt2
		return cx, cy, s, s
	case model.NormRot(b.Pose.RotDeg)%180 == 90:
		return cx, cy, ld, lw
	}
	return cx, cy, lw, ld
}

// drawLabel writes the label and the size in centimetres, centred in the
// footprint. Text that does not fit is shortened or dropped.
func drawLabel(c *canvas, b model.Body, v view, name string) {
	cx, cy, w, h := labelBox(b, v)
	maxW := w - 2*textPad
	dims := itoa(b.DimsMM[0]/10) + "x" + itoa(b.DimsMM[1]/10)

	for _, fs := range []float64{labelFont, labelFontMin} {
		t, ok := fitText(name, maxW, fs)
		if !ok || h < fs+2*textPad {
			continue
		}
		dimsOK := textWidth(dims, dimsFont) <= maxW && h >= fs+dimsFont+2*textPad+2
		if !dimsOK {
			c.text(t, labelAttrs(cx, cy+fs*0.35, fs)...)
			return
		}
		top := cy - (fs+dimsFont+2)/2
		c.text(t, labelAttrs(cx, top+fs*0.8, fs)...)
		c.text(dims, labelAttrs(cx, top+fs+2+dimsFont*0.8, dimsFont)...)
		return
	}
}

// labelAttrs are the common attributes of in-body text.
func labelAttrs(x, y, fontPx float64) []string {
	return []string{"x", num(x), "y", num(y), "font-size", num(fontPx), "text-anchor", "middle", "fill", colourText}
}

// drawZones draws the use zones (dashed) and access zones (dotted) of a body.
func drawZones(c *canvas, b model.Body, v view) {
	col := colourOf(b.Role)
	if len(b.Zones) == 0 && len(b.Access) == 0 {
		return
	}
	c.open("g", "class", "zones", "data-id", b.ID, "fill", col.stroke, "fill-opacity", "0.06",
		"stroke", col.stroke, "stroke-opacity", "0.7", "stroke-width", "1.5")
	for _, z := range b.Zones {
		if s, ok := geom.SideShape(b, z.Side, z.DepthMM); ok {
			c.empty("polygon", "class", "zone", "points", points(quadPixels(s.Quad(), v)), "stroke-dasharray", "7 4")
		}
	}
	for _, a := range b.Access {
		if s, ok := geom.SideShape(b, a.Side, a.DepthMM); ok {
			c.empty("polygon", "class", "access", "points", points(quadPixels(s.Quad(), v)),
				"stroke-dasharray", "1 3.5", "stroke-linecap", "round")
		}
	}
	c.close("g")
}
