package render

import (
	"strconv"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// metres formats millimetres as metres with two decimals.
func metres(mm int) string {
	return strconv.FormatFloat(float64(mm)/1000, 'f', 2, 64) + " m"
}

// drawDimensions draws the outer width above the plan and the outer length to
// the left of it, with end ticks.
func drawDimensions(c *canvas, b model.Rect, v view) {
	x0, y0 := v.pt(float64(b.X0), float64(b.Z0))
	x1, y1 := v.pt(float64(b.X1), float64(b.Z1))
	const gap = 16.0
	style := []string{"stroke", colourDim, "stroke-width", "1"}
	c.open("g", "class", "dimensions")

	ty := y0 - gap
	c.line(x0, ty, x1, ty, style...)
	c.line(x0, ty-4, x0, ty+4, style...)
	c.line(x1, ty-4, x1, ty+4, style...)
	c.text(metres(b.X1-b.X0), "x", num((x0+x1)/2), "y", num(ty-5), "font-size", "12",
		"text-anchor", "middle", "fill", colourDim)

	lx := x0 - gap
	c.line(lx, y0, lx, y1, style...)
	c.line(lx-4, y0, lx+4, y0, style...)
	c.line(lx-4, y1, lx+4, y1, style...)
	my := (y0 + y1) / 2
	c.text(metres(b.Z1-b.Z0), "x", num(lx-5), "y", num(my), "font-size", "12", "text-anchor", "middle",
		"fill", colourDim, "transform", "rotate(-90 "+num(lx-5)+" "+num(my)+")")
	c.close("g")
}

// drawScaleBar draws a 1 m scale bar below the plan.
func drawScaleBar(c *canvas, v view, roomLenMM float64) {
	x0 := v.ox
	x1 := x0 + 1000*v.s
	y := v.oz + roomLenMM*v.s + 26
	style := []string{"stroke", colourText, "stroke-width", "2"}
	c.open("g", "class", "scalebar")
	c.line(x0, y, x1, y, style...)
	c.line(x0, y-4, x0, y+4, style...)
	c.line(x1, y-4, x1, y+4, style...)
	c.text("1 m", "x", num(x1+8), "y", num(y+4), "font-size", "12", "fill", colourText)
	c.close("g")
}
