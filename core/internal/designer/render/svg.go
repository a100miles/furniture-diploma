package render

import (
	"bytes"
	"encoding/xml"
	"strconv"
	"strings"
)

// num formats a coordinate with at most two decimals and no trailing zeros.
func num(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		return "0"
	}
	return s
}

// esc escapes text for use in element content and attribute values.
func esc(s string) string {
	var b bytes.Buffer
	if err := xml.EscapeText(&b, []byte(s)); err != nil {
		return ""
	}
	return b.String()
}

// canvas accumulates the SVG document.
type canvas struct {
	b strings.Builder
}

// raw appends a line of markup as is.
func (c *canvas) raw(s string) {
	c.b.WriteString(s)
	c.b.WriteByte('\n')
}

// attrs renders alternating key, value pairs as XML attributes. Values are
// escaped; empty values are skipped.
func attrs(kv ...string) string {
	var b strings.Builder
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] == "" {
			continue
		}
		b.WriteString(" " + kv[i] + `="` + esc(kv[i+1]) + `"`)
	}
	return b.String()
}

// empty writes a self-closing element.
func (c *canvas) empty(name string, kv ...string) {
	c.raw("<" + name + attrs(kv...) + "/>")
}

// open writes an opening tag.
func (c *canvas) open(name string, kv ...string) {
	c.raw("<" + name + attrs(kv...) + ">")
}

// close writes a closing tag.
func (c *canvas) close(name string) {
	c.raw("</" + name + ">")
}

// text writes a text element; the content is escaped.
func (c *canvas) text(content string, kv ...string) {
	c.raw("<text" + attrs(kv...) + ">" + esc(content) + "</text>")
}

// line writes a line segment.
func (c *canvas) line(x1, y1, x2, y2 float64, kv ...string) {
	c.empty("line", append([]string{"x1", num(x1), "y1", num(y1), "x2", num(x2), "y2", num(y2)}, kv...)...)
}

// points renders polygon points.
func points(pts [][2]float64) string {
	parts := make([]string, len(pts))
	for i, p := range pts {
		parts[i] = num(p[0]) + "," + num(p[1])
	}
	return strings.Join(parts, " ")
}

// charWidth is the average glyph width as a fraction of the font size for the
// sans-serif family used by the drawing; it is slightly generous so text never
// overflows its box.
const charWidth = 0.6

// textWidth estimates the rendered width of s in pixels.
func textWidth(s string, fontPx float64) float64 {
	return float64(len([]rune(s))) * charWidth * fontPx
}

// fitText shortens s with an ellipsis until it fits maxW pixels. ok is false
// when fewer than three characters would remain.
func fitText(s string, maxW, fontPx float64) (string, bool) {
	r := []rune(s)
	if textWidth(s, fontPx) <= maxW {
		return s, true
	}
	for n := len(r) - 1; n >= 3; n-- {
		t := string(r[:n]) + "…"
		if textWidth(t, fontPx) <= maxW {
			return t, true
		}
	}
	return "", false
}
