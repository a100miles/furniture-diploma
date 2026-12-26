package bench

import (
	"strings"
	"testing"
	"time"
)

// handRows is a result set of four rooms at two levels with three methods,
// small enough to count by hand. Room r1 is a core bedroom, r2 is L-shaped, r3
// is tiny and r4 is a core bedroom.
//
//	level 1.0:  r1 J80 -  -  | r2 -  -  -  | r3 -  Q70 -  | r4 J60 Q50 C60
//	level 1.5:  r1 J90 Q85 C80 | r2 J70 -  C75 | r3 J60 Q60 -  | r4 -  Q50 C55
func handRows() []Row {
	type res struct {
		room, level string
		j, q, c     int // points, 0 when not complete
	}
	data := []res{
		{"r1", "1.0", 80, 0, 0}, {"r2", "1.0", 0, 0, 0}, {"r3", "1.0", 0, 70, 0}, {"r4", "1.0", 60, 50, 60},
		{"r1", "1.5", 90, 85, 80}, {"r2", "1.5", 70, 0, 75}, {"r3", "1.5", 60, 60, 0}, {"r4", "1.5", 0, 50, 55},
	}
	groups := map[string]string{"r1": GroupBedroom, "r2": GroupL, "r3": GroupTiny, "r4": GroupBedroom}
	var rows []Row
	for _, d := range data {
		for _, mp := range []struct {
			method Method
			points int
		}{{Joint, d.j}, {SeqQuality, d.q}, {SeqCheapest, d.c}} {
			m, pts := mp.method, mp.points
			r := Row{Room: d.room, Group: groups[d.room], Purpose: "bedroom", Level: d.level, Method: m, Valid: true, BudgetKZT: 100000, PackedKZT: 90000}
			if pts > 0 {
				r.Complete, r.Proposals, r.Points, r.Items, r.Utility, r.Diversity = true, 2, pts, 4, 0.5, 0.4
			}
			rows = append(rows, r)
		}
	}
	return rows
}

func cell(t *testing.T, tab Table, row, col string) string {
	t.Helper()
	ci := -1
	for i, h := range tab.Header {
		if h == col {
			ci = i
		}
	}
	for _, r := range tab.Rows {
		if r[0] == row && ci >= 0 {
			return r[ci]
		}
	}
	t.Fatalf("%q: no cell %q x %q in %v", tab.Title, row, col, tab.Rows)
	return ""
}

func TestMethodTable(t *testing.T) {
	tab := MethodTable(handRows())
	// Joint completes r1, r4 at 1.0 and r1, r2, r3 at 1.5: 5 of 8, with points
	// 80, 60, 90, 70, 60.
	for col, want := range map[string]string{"cases": "8", "complete %": "62.5", "valid %": "100.0", "mean proposals": "1.25", "mean points": "72.0", "mean items": "4.00", "mean utility": "0.500", "mean diversity": "0.400"} {
		if got := cell(t, tab, "joint", col); got != want {
			t.Errorf("joint %s = %s, want %s", col, got, want)
		}
	}
	if got := cell(t, tab, "seq_cheapest", "complete %"); got != "50.0" {
		t.Errorf("seq_cheapest complete = %s", got)
	}
	if got := cell(t, tab, "seq_quality", "mean points"); got != "63.0" { // 70 50 85 60 50
		t.Errorf("seq_quality mean points = %s", got)
	}
	if !strings.Contains(tab.Markdown(), "| joint | 8 | 62.5 |") {
		t.Errorf("markdown:\n%s", tab.Markdown())
	}
}

func TestInvalidCasesLowerTheValidShare(t *testing.T) {
	rows := handRows()
	rows[0].Valid, rows[0].Violation = false, "H2 a,b"
	if got := cell(t, MethodTable(rows), "joint", "valid %"); got != "87.5" {
		t.Errorf("valid %% = %s", got)
	}
	obs := strings.Join(Observations(rows, nil), "\n")
	if !strings.Contains(obs, "FINDING: joint has 1 of 8 cases with valid = 0") || !strings.Contains(obs, "H2 a,b") {
		t.Errorf("an invalid case of a method other than random is a finding:\n%s", obs)
	}
}

func TestCompletenessTables(t *testing.T) {
	tabs := CompletenessTables(handRows())
	byLevel, byGroup, byBoth := tabs[0], tabs[1], tabs[2]
	for _, c := range []struct{ row, col, want string }{
		{"1.0", "joint", "50.0"}, {"1.5", "joint", "75.0"}, {"1.0", "seq_cheapest", "25.0"}, {"1.5", "seq_quality", "75.0"},
	} {
		if got := cell(t, byLevel, c.row, c.col); got != c.want {
			t.Errorf("level %s %s = %s, want %s", c.row, c.col, got, c.want)
		}
	}
	// core = r1 and r4: joint completes 3 of 4 cases; L = r2: 1 of 2; tiny = r3: 1 of 2.
	for _, c := range []struct{ row, want string }{{"core", "75.0"}, {"L-shaped", "50.0"}, {"tiny", "50.0"}} {
		if got := cell(t, byGroup, c.row, "joint"); got != c.want {
			t.Errorf("group %s joint = %s, want %s", c.row, got, c.want)
		}
	}
	if got := cell(t, byBoth, "tiny 1.0", "seq_quality"); got != "100.0" {
		t.Errorf("tiny 1.0 seq_quality = %s", got)
	}
	if got := cell(t, byBoth, "L-shaped 1.5", "seq_quality"); got != "0.0" {
		t.Errorf("L-shaped 1.5 seq_quality = %s", got)
	}
}

func TestPair(t *testing.T) {
	rows := handRows()
	q := Pair(rows, Joint, SeqQuality, nil)
	if q.OnlyA != 2 || q.OnlyB != 2 || q.Both != 3 || q.Neither != 1 || q.DiffSum != 15 {
		t.Errorf("joint against seq_quality: %+v", q)
	}
	if d, ok := q.MeanDiff(); !ok || d != 5 {
		t.Errorf("mean difference %v", d)
	}
	if q.Discordant() != 4 || q.P() != 1 {
		t.Errorf("4 discordant pairs split 2-2 give p = 1, got %v", q.P())
	}
	c := Pair(rows, Joint, SeqCheapest, nil)
	if c.OnlyA != 2 || c.OnlyB != 1 || c.Both != 3 || c.Neither != 2 || c.DiffSum != 5 {
		t.Errorf("joint against seq_cheapest: %+v", c)
	}
	level := Pair(rows, Joint, SeqCheapest, func(r Row) bool { return r.Level == "1.0" })
	if level.OnlyA != 1 || level.OnlyB != 0 || level.Both != 1 || level.Neither != 2 || level.P() != 1 {
		t.Errorf("level 1.0: %+v", level)
	}
	if _, ok := (PairCount{}).MeanDiff(); ok {
		t.Error("no case both complete, no mean")
	}
	if Pair(rows, Joint, Greedy, nil) != (PairCount{}) {
		t.Error("a method that did not run pairs with nothing")
	}
}

func TestPairedTable(t *testing.T) {
	tab := PairedTable(handRows())
	var q, c []string
	for _, r := range tab.Rows {
		if r[0] == "seq_quality" && r[1] == "all" {
			q = r
		}
		if r[0] == "seq_cheapest" && r[1] == "all" {
			c = r
		}
	}
	if strings.Join(q[2:], "|") != "2|2|3|1|1.0000|+5.0 (n=3)" {
		t.Errorf("seq_quality line %v", q)
	}
	if strings.Join(c[2:], "|") != "2|1|3|2|1.0000|+1.7 (n=3)" {
		t.Errorf("seq_cheapest line %v", c)
	}
}

func TestPairedTableSignTest(t *testing.T) {
	// Ten rooms where only joint completes, one where only the other does:
	// n = 11, k = 1, p = 2 * (1 + 11) / 2048.
	var rows []Row
	for i := range 12 {
		room := string(rune('a' + i))
		j, q := i < 10 || i == 11, i == 10
		rows = append(rows,
			Row{Room: room, Level: "1.5", Method: Joint, Complete: j, Points: 50},
			Row{Room: room, Level: "1.5", Method: SeqQuality, Complete: q || i == 11, Points: 50})
	}
	p := Pair(rows, Joint, SeqQuality, nil)
	if p.OnlyA != 10 || p.OnlyB != 1 || p.Both != 1 {
		t.Fatalf("%+v", p)
	}
	if got, want := pvalue(p.P()), "0.0117"; got != want {
		t.Errorf("p = %s, want %s", got, want)
	}
	obs := strings.Join(Observations(rows, nil), "\n")
	if !strings.Contains(obs, "only seq_quality completes 1") || !strings.Contains(obs, "Against the expectation") {
		t.Errorf("a case where the sequential method wins must be stated:\n%s", obs)
	}
}

func TestRandomTable(t *testing.T) {
	rows := handRows()
	for _, r := range []struct {
		room                     string
		viol, valid, comp, items float64
		pts                      float64
	}{{"r1", 1, 0, 1, 3, 60}, {"r2", 0.5, 0.25, 0.5, 2, 50}} {
		rows = append(rows, Row{Room: r.room, Level: "1.5", Method: Random, Proposals: 10, Valid: false,
			Rnd: &RandomStats{Layouts: 10, ViolationShare: r.viol, ValidShare: r.valid, CompleteShare: r.comp, ItemsMean: r.items, PointsMean: r.pts, BaseItems: 4, BasePoints: 80}})
	}
	tab := RandomTable(rows)
	for row, want := range map[string]string{
		"violation rate: layouts with any violation of H3-H6, %": "75.0",
		"layouts that pass the full validator, %":                "12.5",
		"mean items placed":                           "2.50",
		"mean score, points without the style family": "55.0",
		"layouts": "20",
	} {
		if got := cell(t, tab, row, "random"); got != want {
			t.Errorf("random %q = %s, want %s", row, got, want)
		}
	}
	if got := cell(t, tab, "mean score, points without the style family", "joint"); got != "80.0" {
		t.Errorf("joint score = %s", got)
	}
	if got := cell(t, tab, "mean items placed", "joint"); got != "4.00" {
		t.Errorf("joint items = %s", got)
	}
	if got := cell(t, tab, "layouts with every required slot filled, %", "joint"); got != "100.0" {
		t.Errorf("joint complete = %s", got)
	}
}

func TestAblationTable(t *testing.T) {
	rows := handRows()
	for _, r := range handRows() {
		if r.Method != Joint {
			continue
		}
		g := r
		g.Method = Greedy
		if r.Room == "r1" { // greedy loses r1 at both levels
			g.Complete, g.Proposals, g.Points = false, 0, 0
		}
		rows = append(rows, g)
	}
	tab := AblationTable(rows)
	if got := cell(t, tab, "greedy", "complete %"); got != "37.5" {
		t.Errorf("greedy complete = %s", got)
	}
	if got := cell(t, tab, "greedy", "only joint"); got != "2" {
		t.Errorf("only joint = %s", got)
	}
	if got := cell(t, tab, "greedy", "only method"); got != "0" {
		t.Errorf("only method = %s", got)
	}
	if got := cell(t, tab, "greedy", "mean points joint - method, both complete"); got != "+0.0 (n=3)" {
		t.Errorf("points difference = %s", got)
	}
	if got := cell(t, tab, "joint", "sign test p"); got != "-" {
		t.Errorf("joint against itself = %s", got)
	}
}

func TestTimingTable(t *testing.T) {
	ms := func(purpose string, d ...int) []Timing {
		var out []Timing
		for _, x := range d {
			out = append(out, Timing{Purpose: purpose, Elapsed: time.Duration(x) * time.Millisecond})
		}
		return out
	}
	timing := append(ms("bedroom", 100, 200, 300, 400), ms("office", 3000)...)
	tab := TimingTable(timing)
	for _, c := range []struct{ row, col, want string }{
		{"bedroom", "median ms", "200"}, {"bedroom", "p95 ms", "400"}, {"bedroom", "max ms", "400"},
		{"bedroom", "p95 < 2 s (NFR-02)", "yes"}, {"office", "p95 < 2 s (NFR-02)", "no"}, {"office", "p95 < 10 s (NFR-08)", "yes"},
		{"all", "runs", "5"}, {"all", "p95 ms", "3000"},
	} {
		if got := cell(t, tab, c.row, c.col); got != c.want {
			t.Errorf("%s %s = %s, want %s", c.row, c.col, got, c.want)
		}
	}
}

func TestObservationsQuoteTheTables(t *testing.T) {
	obs := strings.Join(Observations(handRows(), nil), "\n")
	for _, want := range []string{
		"joint 62.5 %, seq_quality 62.5 %, seq_cheapest 50.0 %",
		"At budget level 1.0: joint 50.0 %",
		"only joint completes 2 cases and only seq_quality completes 2 (sign test p = 1.0000)",
		"valid = 100 % for every method other than random",
	} {
		if !strings.Contains(obs, want) {
			t.Errorf("observations lack %q:\n%s", want, obs)
		}
	}
}

func TestRoundingObservation(t *testing.T) {
	rows := handRows()
	for i := range rows {
		if rows[i].Level == "1.0" {
			rows[i].PackedKZT = 120000 // above the budget of 100 000
		}
	}
	obs := strings.Join(Observations(rows, nil), "\n")
	if !strings.Contains(obs, "At budget level 1.0, 4 of 4 rooms have a budget below C_min with every price rounded up") {
		t.Errorf("rounding finding missing:\n%s", obs)
	}
	if strings.Contains(obs, "At budget level 1.5, 4 of 4 rooms have") {
		t.Error("level 1.5 is not affected")
	}
}
