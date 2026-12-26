package render

import (
	"encoding/xml"
	"flag"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

var update = flag.Bool("update", false, "regenerate the golden files in testdata/")

// ---------- fixtures ----------

// bedroom is a 4200 x 3600 room: a door in the bottom wall (wall 2) that
// opens in and a window in the top wall (wall 0).
func bedroom() model.Room {
	return model.Room{
		Polygon:  []model.Vec{{X: 0, Z: 0}, {X: 4200, Z: 0}, {X: 4200, Z: 3600}, {X: 0, Z: 3600}},
		HeightMM: 2700,
		Openings: []model.Opening{
			{Kind: model.OpeningDoor, Wall: 2, OffsetMM: 800, WidthMM: 900, Opens: "in", Hinge: "start"},
			{Kind: model.OpeningWindow, Wall: 0, OffsetMM: 2100, WidthMM: 1400, SillMM: 900, HeightMM: 1400},
		},
	}
}

func bedroomBodies() []model.Body {
	return []model.Body{
		{ID: "bed", Role: "bed", DimsMM: [3]int{1600, 2000, 900}, Pose: model.Pose{XMM: 1000, ZMM: 1500, RotDeg: 90},
			Zones:  []model.Zone{{Side: "left", DepthMM: 500, Companions: []string{"nightstand"}}, {Side: "front", DepthMM: 600}},
			Access: []model.AccessZone{{Side: "front", DepthMM: 600}}},
		{ID: "ns", Role: "nightstand", DimsMM: [3]int{400, 400, 500}, Pose: model.Pose{XMM: 200, ZMM: 500, RotDeg: 90}},
		{ID: "wr", Role: "wardrobe", DimsMM: [3]int{1800, 600, 2200}, Pose: model.Pose{XMM: 3900, ZMM: 1800, RotDeg: 270},
			Access: []model.AccessZone{{Side: "front", DepthMM: 700}}},
		{ID: "dr", Role: "dresser", DimsMM: [3]int{1200, 500, 900}, Pose: model.Pose{XMM: 3400, ZMM: 250, RotDeg: 0}},
		{ID: "desk", Role: "desk", DimsMM: [3]int{1200, 600, 750}, Pose: model.Pose{XMM: 800, ZMM: 3300, RotDeg: 180},
			Zones: []model.Zone{{Side: "front", DepthMM: 800, Companions: []string{"office_chair"}}}},
	}
}

func lRoom() model.Room {
	return model.Room{
		Polygon: []model.Vec{{X: 0, Z: 0}, {X: 5000, Z: 0}, {X: 5000, Z: 2500}, {X: 2800, Z: 2500}, {X: 2800, Z: 4500}, {X: 0, Z: 4500}},
		Openings: []model.Opening{
			{Kind: model.OpeningDoor, Wall: 4, OffsetMM: 1400, WidthMM: 900, Opens: "in", Hinge: "end"},
			{Kind: model.OpeningWindow, Wall: 1, OffsetMM: 1250, WidthMM: 1200},
		},
		Obstacles: []model.Obstacle{{ID: "col", Rect: model.Rect{X0: 2800, Z0: 2100, X1: 3200, Z1: 2500}, TopMM: 2700}},
	}
}

func lBodies() []model.Body {
	return []model.Body{
		{ID: "sofa", Role: "sofa", DimsMM: [3]int{2200, 900, 800}, Pose: model.Pose{XMM: 1500, ZMM: 450, RotDeg: 0}},
		{ID: "ct", Role: "coffee_table", DimsMM: [3]int{1000, 500, 400}, Pose: model.Pose{XMM: 1500, ZMM: 1700, RotDeg: 0}},
		{ID: "tv", Role: "tv_stand", DimsMM: [3]int{1600, 400, 500}, Pose: model.Pose{XMM: 2600, ZMM: 3500, RotDeg: 270}},
	}
}

func rotatedBodies() []model.Body {
	return []model.Body{
		{ID: "sofa", Role: "sofa", DimsMM: [3]int{2000, 900, 800}, Pose: model.Pose{XMM: 2000, ZMM: 1800, RotDeg: 30}},
		{ID: "arm", Role: "armchair", DimsMM: [3]int{800, 800, 800}, Pose: model.Pose{XMM: 3400, ZMM: 2800, RotDeg: 45}},
	}
}

func squareRoom() model.Room {
	return model.Room{Polygon: []model.Vec{{X: 0, Z: 0}, {X: 4200, Z: 0}, {X: 4200, Z: 3600}, {X: 0, Z: 3600}}}
}

// ---------- golden files ----------

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".svg")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if string(want) != got {
		t.Errorf("%s differs from the golden file; run with -update after checking the picture", name)
	}
}

func TestGolden(t *testing.T) {
	opt := DefaultOptions()
	opt.Title = "Bedroom 4.2 x 3.6 m"
	zones := opt
	zones.ShowZones, zones.ShowGrid = true, true
	viol := opt
	viol.Violations = []model.Violation{{Rule: "H2", Nodes: []string{"bed", "ns"}}, {Rule: "H3", Nodes: []string{"dr", "door:0"}}}

	cases := []struct {
		name   string
		room   model.Room
		bodies []model.Body
		opt    Options
	}{
		{"bedroom", bedroom(), bedroomBodies(), opt},
		{"l_room", lRoom(), lBodies(), DefaultOptions()},
		{"rotated", squareRoom(), rotatedBodies(), DefaultOptions()},
		{"zones", bedroom(), bedroomBodies(), zones},
		{"violations", bedroom(), bedroomBodies(), viol},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { golden(t, c.name, Plan(c.room, c.bodies, c.opt)) })
	}
}

// ---------- structural checks ----------

// elem is a parsed start element with the class of its closest classed ancestor.
type elem struct {
	name   string
	attr   map[string]string
	parent string
}

func parse(t *testing.T, svg string) []elem {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	var out []elem
	var classes []string
	for {
		tok, err := dec.Token()
		if err != nil {
			if err.Error() == "EOF" {
				return out
			}
			t.Fatalf("not well-formed XML: %v", err)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			a := map[string]string{}
			for _, at := range e.Attr {
				a[at.Name.Local] = at.Value
			}
			parent := ""
			if len(classes) > 0 {
				parent = classes[len(classes)-1]
			}
			out = append(out, elem{e.Name.Local, a, parent})
			classes = append(classes, a["class"])
		case xml.EndElement:
			classes = classes[:len(classes)-1]
		}
	}
}

func find(es []elem, name, class, parent string) []elem {
	var out []elem
	for _, e := range es {
		if e.name == name && e.attr["class"] == class && (parent == "" || e.parent == parent) {
			out = append(out, e)
		}
	}
	return out
}

func f(t *testing.T, s string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func near(t *testing.T, what string, got string, want float64) {
	t.Helper()
	if g := f(t, got); math.Abs(g-want) > 0.02 {
		t.Errorf("%s = %v, want %.2f", what, g, want)
	}
}

func TestStructure(t *testing.T) {
	svg := Plan(bedroom(), bedroomBodies(), DefaultOptions())
	es := parse(t, svg)

	if root := es[0]; root.name != "svg" || root.attr["viewBox"] == "" {
		t.Fatalf("root element = %+v", root)
	}
	if n := len(find(es, "path", "footprint", "")); n != 5 {
		t.Errorf("footprints = %d, want 5", n)
	}
	for _, bad := range []string{"<script", "href=", "<image"} {
		if strings.Contains(svg, bad) {
			t.Errorf("output contains %q", bad)
		}
	}

	// Hand-computed layout: width 900, no title. Scale = (900-52-24)/4200,
	// plan origin = (52, 46).
	s := 824.0 / 4200.0
	px := func(x float64) float64 { return 52 + x*s }
	py := func(z float64) float64 { return 46 + z*s }

	// Door on wall 2 (z = 3600, running from x = 4200 towards 0), centre 800
	// from vertex 2: x = 3400, width 900, so the gap spans x 2950..3850.
	gap := find(es, "line", "gap", "door")
	if len(gap) != 1 {
		t.Fatalf("door gaps = %d", len(gap))
	}
	near(t, "door gap y", gap[0].attr["y1"], py(3600))
	near(t, "door gap y2", gap[0].attr["y2"], py(3600))
	near(t, "door gap x1", gap[0].attr["x1"], px(3850))
	near(t, "door gap x2", gap[0].attr["x2"], px(2950))
	// The leaf is hinged at the start jamb (x = 3850) and open into the room (up).
	leaf := find(es, "line", "leaf", "door")[0]
	near(t, "leaf hinge x", leaf.attr["x1"], px(3850))
	near(t, "leaf tip x", leaf.attr["x2"], px(3850))
	near(t, "leaf tip y", leaf.attr["y2"], py(3600-900))
	// Swing strip: x 2950..3850, z 2700..3600.
	strip := find(es, "polygon", "door-strip", "")[0]
	if want := points([][2]float64{{px(2950), py(2700)}, {px(3850), py(2700)}, {px(3850), py(3600)}, {px(2950), py(3600)}}); !samePoints(t, strip.attr["points"], want) {
		t.Errorf("door strip = %s, want %s", strip.attr["points"], want)
	}

	// Window on wall 0 (z = 0): centre 2100, width 1400, so x 1400..2800; the
	// double line sits 2 px either side of the wall line.
	glass := find(es, "line", "glass", "window")
	if len(glass) != 2 {
		t.Fatalf("glass lines = %d", len(glass))
	}
	near(t, "glass x1", glass[0].attr["x1"], px(1400))
	near(t, "glass x2", glass[0].attr["x2"], px(2800))
	near(t, "glass y", glass[0].attr["y1"], py(0)-2)
	near(t, "glass y", glass[1].attr["y1"], py(0)+2)
	wstrip := find(es, "polygon", "window-strip", "")[0]
	if want := points([][2]float64{{px(1400), py(0)}, {px(2800), py(0)}, {px(2800), py(500)}, {px(1400), py(500)}}); !samePoints(t, wstrip.attr["points"], want) {
		t.Errorf("window strip = %s, want %s", wstrip.attr["points"], want)
	}
}

// samePoints compares two point lists numerically.
func samePoints(t *testing.T, a, b string) bool {
	t.Helper()
	fa, fb := strings.FieldsFunc(a, func(r rune) bool { return r == ' ' || r == ',' }), strings.FieldsFunc(b, func(r rune) bool { return r == ' ' || r == ',' })
	if len(fa) != len(fb) {
		return false
	}
	for i := range fa {
		if math.Abs(f(t, fa[i])-f(t, fb[i])) > 0.02 {
			return false
		}
	}
	return true
}

func TestTextIsEscaped(t *testing.T) {
	opt := DefaultOptions()
	opt.Title = "A <b> & \"c\""
	opt.Subtitle = "<&>"
	opt.Labels = map[string]string{"bed": "<&>"}
	svg := Plan(bedroom(), bedroomBodies(), opt)
	parse(t, svg)
	for _, s := range []string{"&lt;&amp;&gt;", "A &lt;b&gt; &amp; "} {
		if !strings.Contains(svg, s) {
			t.Errorf("escaped text %q missing", s)
		}
	}
	if strings.Contains(svg, "<&>") || strings.Contains(svg, "<b>") {
		t.Error("unescaped text in output")
	}
}

func TestDeterministic(t *testing.T) {
	opt := DefaultOptions()
	opt.ShowZones, opt.ShowGrid = true, true
	a := Plan(bedroom(), bedroomBodies(), opt)
	for i := 0; i < 5; i++ {
		if Plan(bedroom(), bedroomBodies(), opt) != a {
			t.Fatal("output differs between runs")
		}
	}
}

func TestNumbersHaveAtMostTwoDecimals(t *testing.T) {
	svg := Plan(bedroom(), rotatedBodies(), DefaultOptions())
	for _, tok := range strings.FieldsFunc(svg, func(r rune) bool { return !(r == '.' || r == '-' || (r >= '0' && r <= '9')) }) {
		if i := strings.IndexByte(tok, '.'); i >= 0 && len(tok)-i-1 > 2 {
			t.Fatalf("number %q has more than two decimals", tok)
		}
	}
}

func TestFrontIndicatorSide(t *testing.T) {
	cases := []struct {
		rot    int
		dx, dz int
	}{{0, 0, 1}, {90, 1, 0}, {180, 0, -1}, {270, -1, 0}}
	for _, c := range cases {
		body := model.Body{ID: "b", Role: "sofa", DimsMM: [3]int{1000, 400, 800}, Pose: model.Pose{XMM: 2100, ZMM: 1800, RotDeg: c.rot}}
		es := parse(t, Plan(squareRoom(), []model.Body{body}, DefaultOptions()))
		front := find(es, "line", "front", "body")
		if len(front) != 1 {
			t.Fatalf("rot %d: %d front indicators", c.rot, len(front))
		}
		s := 824.0 / 4200.0
		cx, cy := 52+2100*s, 46+1800*s
		mx := (f(t, front[0].attr["x1"]) + f(t, front[0].attr["x2"])) / 2
		my := (f(t, front[0].attr["y1"]) + f(t, front[0].attr["y2"])) / 2
		dx, dy := mx-cx, my-cy
		// The indicator is just inside the front edge: half the depth (200 mm) away on the front axis.
		wantAxis := (200 - 2.5/s) * s
		if c.dx != 0 && (math.Abs(dx-float64(c.dx)*wantAxis) > 0.05 || math.Abs(dy) > 0.05) {
			t.Errorf("rot %d: indicator offset (%.2f, %.2f), want x side %.2f", c.rot, dx, dy, float64(c.dx)*wantAxis)
		}
		if c.dz != 0 && (math.Abs(dy-float64(c.dz)*wantAxis) > 0.05 || math.Abs(dx) > 0.05) {
			t.Errorf("rot %d: indicator offset (%.2f, %.2f), want z side %.2f", c.rot, dx, dy, float64(c.dz)*wantAxis)
		}
	}
}

func TestViolationOutline(t *testing.T) {
	opt := DefaultOptions()
	opt.Violations = []model.Violation{{Rule: "H2", Nodes: []string{"bed", "door:0"}}}
	es := parse(t, Plan(bedroom(), bedroomBodies(), opt))
	got := find(es, "path", "violation", "body")
	if len(got) != 1 {
		t.Fatalf("violation outlines = %d, want 1", len(got))
	}
}

func TestRotatedBodyIsAQuad(t *testing.T) {
	es := parse(t, Plan(squareRoom(), rotatedBodies()[:1], DefaultOptions()))
	d := find(es, "path", "footprint", "")[0].attr["d"]
	if strings.Count(d, "Q") != 4 {
		t.Errorf("footprint path has %d corners, want 4: %s", strings.Count(d, "Q"), d)
	}
}

func TestLabelsNeverOverflow(t *testing.T) {
	// A tiny item gets no text; a long label is shortened.
	bodies := []model.Body{
		{ID: "tiny", Role: "nightstand", DimsMM: [3]int{200, 200, 500}, Pose: model.Pose{XMM: 500, ZMM: 500}},
		{ID: "long", Role: "sofa", DimsMM: [3]int{1000, 700, 800}, Pose: model.Pose{XMM: 2000, ZMM: 1000}},
	}
	opt := DefaultOptions()
	opt.Labels = map[string]string{"long": "an extremely long label for a small sofa"}
	svg := Plan(squareRoom(), bodies, opt)
	parse(t, svg)
	var texts []string
	dec := xml.NewDecoder(strings.NewReader(svg))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if cd, ok := tok.(xml.CharData); ok && strings.TrimSpace(string(cd)) != "" {
			texts = append(texts, string(cd))
		}
	}
	for _, s := range texts {
		if strings.Contains(s, "nightstand") {
			t.Error("label of a 20 cm item should be dropped")
		}
		if strings.HasPrefix(s, "an extremely") && (!strings.HasSuffix(s, "\u2026") || textWidth(s, labelFont) > 1000*824.0/4200-2*textPad) {
			t.Errorf("long label not shortened to fit: %q", s)
		}
	}
}

func TestGraphPlan(t *testing.T) {
	g := &model.Graph{Room: bedroom()}
	for _, b := range bedroomBodies() {
		g.Nodes = append(g.Nodes, model.Node{ID: b.ID, Role: b.Role, DimsMM: b.DimsMM, Pose: b.Pose})
	}
	es := parse(t, GraphPlan(g, DefaultOptions()))
	if n := len(find(es, "path", "footprint", "")); n != 5 {
		t.Errorf("footprints = %d, want 5", n)
	}
	if len(find(es, "polygon", "zone", "")) != 0 {
		t.Error("GraphPlan draws no zones")
	}
}
