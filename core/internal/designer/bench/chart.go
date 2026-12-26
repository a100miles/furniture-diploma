package bench

import (
	"fmt"
	"html"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Geometry of the charts, in SVG user units (the charts are drawn 800 wide).
const (
	chartW, chartH      = 800, 500
	plotLeft, plotRight = 76, 190 // margins: the right one holds the legend
	plotTop, plotBottom = 78, 66
	fontSizeLabel       = 14
	markerSize          = 7.0
	lineWidth           = 2.5
)

// Colours of the charts.
const (
	axisColour, gridColour, textColour = "#444444", "#dddddd", "#222222"
)

// seriesStyle is the colour (a colour-blind safe palette) and marker of a
// method; the marker shape also tells the methods apart in greyscale.
var seriesStyle = map[Method]struct{ colour, marker string }{
	Joint:       {"#0072B2", "circle"},
	SeqQuality:  {"#D55E00", "square"},
	SeqCheapest: {"#009E73", "triangle"},
}

// Series is one line of a chart; Y[i] belongs to Chart.X[i] and is ignored
// where Has[i] is false.
type Series struct {
	Name string
	Y    []float64
	Has  []bool
}

// Chart is a line chart with a numeric x axis.
type Chart struct {
	Title, Subtitle string
	XLabel, YLabel  string
	X               []float64 // positions of the points
	XTicks          []float64
	YMin, YMax      float64
	YStep           float64
	Series          []Series
}

// levelX are the x positions of the budget levels and the tick marks.
func levelX() []float64 {
	x := make([]float64, len(Levels))
	for i, l := range Levels {
		x[i] = l.Multiple()
	}
	return x
}

var levelTicks = []float64{1, 1.25, 1.5, 2, 2.5}

// CompletenessChart is the share of complete cases against the budget level
// of joint and the sequential methods.
func CompletenessChart(rows []Row) Chart {
	c := Chart{
		Title:  "Complete cases against budget",
		XLabel: "Budget level, multiple of the cheapest complete set",
		YLabel: "Complete cases, %",
		X:      levelX(), XTicks: levelTicks, YMin: 0, YMax: 100, YStep: 20,
	}
	for _, m := range mainMethods {
		if len(of(rows, m, nil)) == 0 {
			continue
		}
		s := Series{Name: string(m), Y: make([]float64, len(Levels)), Has: make([]bool, len(Levels))}
		for i, l := range Levels {
			rs := of(rows, m, func(r Row) bool { return r.Level == l.Name })
			if len(rs) > 0 {
				s.Y[i], s.Has[i] = 100*float64(completeCount(rs))/float64(len(rs)), true
			}
		}
		c.Series = append(c.Series, s)
	}
	if n := len(of(rows, Joint, func(r Row) bool { return r.Level == Levels[0].Name })); n > 0 {
		c.Subtitle = fmt.Sprintf("%d rooms at each level", n)
	}
	return c
}

// PointsChart is the mean points of the best proposal against the budget
// level, over the cases that every one of the three methods completes.
func PointsChart(rows []Row) Chart {
	c := Chart{
		Title:  "Points of the best proposal against budget",
		XLabel: "Budget level, multiple of the cheapest complete set",
		YLabel: "Mean points",
		X:      levelX(), XTicks: levelTicks, YMin: 0, YMax: 100, YStep: 20,
	}
	for _, m := range mainMethods {
		if len(of(rows, m, nil)) == 0 {
			return c // the cases all three complete are not defined
		}
	}
	ys := make([][]float64, len(mainMethods))
	counts := make([]string, len(Levels))
	has := make([]bool, len(Levels))
	for i, l := range Levels {
		pts := make([][]float64, len(mainMethods))
		for _, key := range casesAllComplete(rows, l.Name) {
			for k, m := range mainMethods {
				pts[k] = append(pts[k], float64(key[m].Points))
			}
		}
		counts[i] = fmt.Sprintf("%s: %d", l.Name, len(pts[0]))
		has[i] = len(pts[0]) > 0
		for k := range mainMethods {
			ys[k] = append(ys[k], Mean(pts[k]))
		}
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for k, m := range mainMethods {
		c.Series = append(c.Series, Series{Name: string(m), Y: ys[k], Has: has})
		for i, y := range ys[k] {
			if has[i] {
				lo, hi = math.Min(lo, y), math.Max(hi, y)
			}
		}
	}
	if !math.IsInf(lo, 1) {
		c.YMin, c.YMax, c.YStep = niceRange(lo, hi)
	}
	c.Subtitle = "cases completed by all three methods per level - " + strings.Join(counts, ", ")
	return c
}

// casesAllComplete returns, for the cases of a level that every main method
// completes, the row of each method.
func casesAllComplete(rows []Row, level string) []map[Method]Row {
	byRoom := map[string]map[Method]Row{}
	var order []string
	for _, r := range rows {
		if r.Level != level || !r.Complete || !slices.Contains(mainMethods, r.Method) {
			continue
		}
		if byRoom[r.Room] == nil {
			byRoom[r.Room] = map[Method]Row{}
			order = append(order, r.Room)
		}
		byRoom[r.Room][r.Method] = r
	}
	var out []map[Method]Row
	for _, room := range order {
		if len(byRoom[room]) == len(mainMethods) {
			out = append(out, byRoom[room])
		}
	}
	return out
}

// niceRange returns an axis range with a step of 5 or 10 that holds lo and hi
// with some room, within 0..100.
func niceRange(lo, hi float64) (from, to, step float64) {
	step = 10
	if hi-lo < 15 {
		step = 5
	}
	from = math.Max(0, math.Floor((lo-step/2)/step)*step)
	to = math.Min(100, math.Ceil((hi+step/2)/step)*step)
	if to <= from {
		to = from + step
	}
	return from, to, step
}

// SVG renders the chart.
func (c Chart) SVG() string {
	px0, px1 := float64(plotLeft), float64(chartW-plotRight)
	py0, py1 := float64(chartH-plotBottom), float64(plotTop) // y grows upwards in data, downwards on screen
	xmin, xmax := c.X[0]-0.1, c.X[len(c.X)-1]+0.1
	sx := func(x float64) float64 { return px0 + (x-xmin)/(xmax-xmin)*(px1-px0) }
	sy := func(y float64) float64 { return py0 + (y-c.YMin)/(c.YMax-c.YMin)*(py1-py0) }

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" font-family="Helvetica, Arial, sans-serif" font-size="%d">`+"\n",
		chartW, chartH, chartW, chartH, fontSizeLabel)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#ffffff"/>`+"\n", chartW, chartH)
	fmt.Fprintf(&b, `<text x="%d" y="28" font-size="18" font-weight="bold" fill="%s">%s</text>`+"\n", plotLeft, textColour, esc(c.Title))
	if c.Subtitle != "" {
		fmt.Fprintf(&b, `<text x="%d" y="50" font-size="13" fill="#555555">%s</text>`+"\n", plotLeft, esc(c.Subtitle))
	}
	for y := c.YMin; y <= c.YMax+1e-9; y += c.YStep {
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="%s"/>`+"\n", px0, sy(y), px1, sy(y), gridColour)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="end" fill="%s">%s</text>`+"\n", px0-8, sy(y)+5, textColour, num1(y))
	}
	for _, x := range c.XTicks {
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="%s"/>`+"\n", sx(x), py0, sx(x), py0+5, axisColour)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" fill="%s">%s</text>`+"\n", sx(x), py0+22, textColour, num1(x))
	}
	fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="%s" stroke-width="1.5"/>`+"\n", px0, py0, px1, py0, axisColour)
	fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="%s" stroke-width="1.5"/>`+"\n", px0, py0, px0, py1, axisColour)
	fmt.Fprintf(&b, `<text x="%.1f" y="%d" text-anchor="middle" fill="%s">%s</text>`+"\n", (px0+px1)/2, chartH-16, textColour, esc(c.XLabel))
	fmt.Fprintf(&b, `<text transform="translate(20 %.1f) rotate(-90)" text-anchor="middle" fill="%s">%s</text>`+"\n", (py0+py1)/2, textColour, esc(c.YLabel))

	// The first series is drawn last, with the smallest markers, so that
	// lines that coincide stay visible.
	for i := len(c.Series) - 1; i >= 0; i-- {
		c.drawSeries(&b, i, sx, sy)
	}
	for i, s := range c.Series {
		ly := float64(plotTop) + 12 + float64(i)*26
		lx := px1 + 24
		st := seriesStyle[Method(s.Name)]
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="%s" stroke-width="%.1f"/>`+"\n", lx, ly, lx+30, ly, st.colour, lineWidth)
		marker(&b, st.marker, lx+15, ly, markerSize+float64(len(c.Series)-1-i)*1.5, st.colour)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="%s">%s</text>`+"\n", lx+40, ly+5, textColour, esc(s.Name))
	}
	b.WriteString("</svg>\n")
	return b.String()
}

// drawSeries draws the line and the markers of one series; a gap in the data
// breaks the line.
func (c Chart) drawSeries(b *strings.Builder, i int, sx, sy func(float64) float64) {
	s := c.Series[i]
	st := seriesStyle[Method(s.Name)]
	size := markerSize + float64(len(c.Series)-1-i)*1.5
	var path []string
	flush := func() {
		if len(path) > 1 {
			fmt.Fprintf(b, `<polyline points="%s" fill="none" stroke="%s" stroke-width="%.1f" stroke-linejoin="round"/>`+"\n", strings.Join(path, " "), st.colour, lineWidth)
		}
		path = path[:0]
	}
	for k := range c.X {
		if !s.Has[k] {
			flush()
			continue
		}
		path = append(path, fmt.Sprintf("%.1f,%.1f", sx(c.X[k]), sy(s.Y[k])))
	}
	flush()
	for k := range c.X {
		if s.Has[k] {
			marker(b, st.marker, sx(c.X[k]), sy(s.Y[k]), size, st.colour)
		}
	}
}

// marker draws a filled marker of the given shape centred at (x, y); size is
// its half width.
func marker(b *strings.Builder, shape string, x, y, size float64, colour string) {
	switch shape {
	case "square":
		fmt.Fprintf(b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s" stroke="#ffffff" stroke-width="1"/>`+"\n", x-size, y-size, 2*size, 2*size, colour)
	case "triangle":
		fmt.Fprintf(b, `<polygon points="%.1f,%.1f %.1f,%.1f %.1f,%.1f" fill="%s" stroke="#ffffff" stroke-width="1"/>`+"\n",
			x, y-size*1.2, x-size*1.1, y+size*0.9, x+size*1.1, y+size*0.9, colour)
	default:
		fmt.Fprintf(b, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="%s" stroke="#ffffff" stroke-width="1"/>`+"\n", x, y, size, colour)
	}
}

// num1 prints a tick value without trailing zeros.
func num1(x float64) string { return strconv.FormatFloat(x, 'f', -1, 64) }

func esc(s string) string { return html.EscapeString(s) }
