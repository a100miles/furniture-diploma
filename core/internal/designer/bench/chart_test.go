package bench

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestCompletenessChart(t *testing.T) {
	c := CompletenessChart(handRows())
	if len(c.Series) != 3 || c.Series[0].Name != "joint" || c.YMax != 100 {
		t.Fatalf("series %d, y max %v", len(c.Series), c.YMax)
	}
	joint := c.Series[0]
	// Only the levels 1.0 and 1.5 have rows: 2 of 4 and 3 of 4 complete.
	want := []bool{true, false, true, false}
	for i, has := range want {
		if joint.Has[i] != has {
			t.Errorf("level %d: has %v", i, joint.Has[i])
		}
	}
	if joint.Y[0] != 50 || joint.Y[2] != 75 {
		t.Errorf("joint values %v", joint.Y)
	}
	svg := c.SVG()
	if err := xml.Unmarshal([]byte(svg), new(struct{ XMLName xml.Name })); err != nil {
		t.Fatalf("not well-formed: %v", err)
	}
	for _, want := range []string{"joint", "seq_quality", "seq_cheapest", "Complete cases, %", "Budget level", "<circle", "<rect", "<polygon", "1.25", "2.5", "viewBox=\"0 0 800 500\""} {
		if !strings.Contains(svg, want) {
			t.Errorf("svg lacks %q", want)
		}
	}
	if n := strings.Count(svg, "<polyline"); n != 0 {
		t.Errorf("a gap in the data must break the line: %d polylines", n)
	}
}

func TestPointsChartUsesTheCasesAllThreeComplete(t *testing.T) {
	c := PointsChart(handRows())
	// All three complete: r4 at 1.0 (J60 Q50 C60) and r1 at 1.5 (J90 Q85 C80).
	joint := c.Series[0]
	if !joint.Has[0] || !joint.Has[2] || joint.Has[1] || joint.Has[3] {
		t.Fatalf("has %v", joint.Has)
	}
	if joint.Y[0] != 60 || joint.Y[2] != 90 || c.Series[1].Y[0] != 50 || c.Series[2].Y[2] != 80 {
		t.Errorf("values %v %v %v", joint.Y, c.Series[1].Y, c.Series[2].Y)
	}
	if !strings.Contains(c.Subtitle, "1.0: 1") || !strings.Contains(c.Subtitle, "1.5: 1") || !strings.Contains(c.Subtitle, "2.5: 0") {
		t.Errorf("subtitle %q", c.Subtitle)
	}
	if c.YMin < 0 || c.YMax > 100 || c.YMin > 50 || c.YMax < 90 {
		t.Errorf("axis %v - %v does not hold the data", c.YMin, c.YMax)
	}
	if err := xml.Unmarshal([]byte(c.SVG()), new(struct{ XMLName xml.Name })); err != nil {
		t.Errorf("not well-formed: %v", err)
	}
	if empty := PointsChart(nil); len(empty.Series) != 0 {
		t.Error("no rows, no series")
	}
}

func TestNiceRange(t *testing.T) {
	for _, c := range []struct{ lo, hi, from, to, step float64 }{
		{62, 83, 50, 90, 10}, {79, 81, 75, 85, 5}, {2, 99, 0, 100, 10},
	} {
		from, to, step := niceRange(c.lo, c.hi)
		if from != c.from || to != c.to || step != c.step {
			t.Errorf("niceRange(%v, %v) = %v %v %v, want %v %v %v", c.lo, c.hi, from, to, step, c.from, c.to, c.step)
		}
	}
}
