package bench

import (
	"fmt"
	"strings"
	"time"
)

// Table is a table of the summary: a title, a header, rows of cells and notes
// printed below it.
type Table struct {
	Title  string
	Header []string
	Rows   [][]string
	Notes  []string
}

// Markdown renders the table as a GitHub table below its title.
func (t Table) Markdown() string {
	var b strings.Builder
	if t.Title != "" {
		fmt.Fprintf(&b, "**%s**\n\n", t.Title)
	}
	b.WriteString("| " + strings.Join(t.Header, " | ") + " |\n")
	b.WriteString("|" + strings.Repeat("---|", len(t.Header)) + "\n")
	for _, r := range t.Rows {
		b.WriteString("| " + strings.Join(r, " | ") + " |\n")
	}
	for _, n := range t.Notes {
		b.WriteString("\n" + n + "\n")
	}
	return b.String()
}

// Timing is the elapsed time of one joint run in the sequential timing pass.
type Timing struct {
	Room, Purpose, Level string
	Elapsed              time.Duration
}

// pct formats num/den as a percentage with one decimal, "-" for den = 0.
func pct(num, den int) string {
	if den == 0 {
		return "-"
	}
	return fmt.Sprintf("%.1f", 100*float64(num)/float64(den))
}

// num formats a mean with the given decimals, "-" for no values.
func num(xs []float64, decimals int) string {
	if len(xs) == 0 {
		return "-"
	}
	return fmt.Sprintf("%.*f", decimals, Mean(xs))
}

// pvalue formats a p-value of the sign test.
func pvalue(p float64) string {
	if p < 0.0001 {
		return "<0.0001"
	}
	return fmt.Sprintf("%.4f", p)
}

// methodsOf lists the methods that have rows, in canonical order.
func methodsOf(rows []Row) []Method {
	seen := map[Method]bool{}
	for _, r := range rows {
		seen[r.Method] = true
	}
	var out []Method
	for _, m := range AllMethods {
		if seen[m] {
			out = append(out, m)
		}
	}
	return out
}

// of returns the rows of a method that pass keep.
func of(rows []Row, m Method, keep func(Row) bool) []Row {
	var out []Row
	for _, r := range rows {
		if r.Method == m && (keep == nil || keep(r)) {
			out = append(out, r)
		}
	}
	return out
}

// completeCount is the number of complete rows.
func completeCount(rows []Row) int {
	n := 0
	for _, r := range rows {
		if r.Complete {
			n++
		}
	}
	return n
}

// withProposals keeps the rows that have at least k proposals.
func withProposals(rows []Row, k int) []Row {
	var out []Row
	for _, r := range rows {
		if r.Proposals >= k {
			out = append(out, r)
		}
	}
	return out
}

// column collects one number of every row.
func column(rows []Row, f func(Row) float64) []float64 {
	out := make([]float64, len(rows))
	for i, r := range rows {
		out[i] = f(r)
	}
	return out
}

// MethodTable is table 1: one line per method over all its cases. Means of
// points, items and utility are over the cases that have a proposal, the mean
// diversity over the cases that have two.
func MethodTable(rows []Row) Table {
	t := Table{
		Title:  "Table 1. Per method",
		Header: []string{"method", "cases", "complete %", "valid %", "mean proposals", "mean points", "mean items", "mean utility", "mean diversity"},
	}
	var counts []string
	for _, m := range methodsOf(rows) {
		rs := of(rows, m, nil)
		valid := 0
		for _, r := range rs {
			if r.Valid {
				valid++
			}
		}
		have, two := withProposals(rs, 1), withProposals(rs, 2)
		diversity := num(column(two, func(r Row) float64 { return r.Diversity }), 3)
		if m == Random {
			diversity = "-"
		}
		t.Rows = append(t.Rows, []string{
			string(m), fmt.Sprint(len(rs)), pct(completeCount(rs), len(rs)), pct(valid, len(rs)),
			num(column(rs, func(r Row) float64 { return float64(r.Proposals) }), 2),
			num(column(have, func(r Row) float64 { return float64(r.Points) }), 1),
			num(column(have, func(r Row) float64 { return float64(r.Items) }), 2),
			num(column(have, func(r Row) float64 { return r.Utility }), 3),
			diversity,
		})
		counts = append(counts, fmt.Sprintf("%s %d/%d", m, len(have), len(rs)))
	}
	t.Notes = []string{
		"Means of points, items and utility are over the cases with at least one proposal (" + strings.Join(counts, ", ") +
			"), those of the best proposal: the best complete one, else the first. Mean diversity is over the cases with at least two proposals. " +
			"A case without proposals is vacuously valid. For `random` a case is the set of its 10 layouts: proposals is 10, complete means at least one layout is complete, " +
			"valid means all 10 layouts pass the validator, and points, items and utility are those of the best-scoring layout, scored without the style family.",
	}
	return t
}

// mainMethods are the methods whose completeness the charts and the paired
// comparison are about.
var mainMethods = []Method{Joint, SeqQuality, SeqCheapest}

// roomGroup maps a room group to the three groups of table 2.
func roomGroup(r Row) string {
	switch r.Group {
	case GroupL:
		return "L-shaped"
	case GroupTiny:
		return "tiny"
	}
	return "core"
}

// groupNames in the order of table 2.
var groupNames = []string{"core", "L-shaped", "tiny"}

// completeShareTable is a table of complete % with one line per key.
func completeShareTable(title string, rows []Row, methods []Method, keys []string, keyOf func(Row) string, keyHeader string) Table {
	t := Table{Title: title, Header: []string{keyHeader}}
	for _, m := range methods {
		t.Header = append(t.Header, string(m))
	}
	for _, k := range keys {
		line := []string{k}
		for _, m := range methods {
			rs := of(rows, m, func(r Row) bool { return keyOf(r) == k })
			line = append(line, pct(completeCount(rs), len(rs)))
		}
		t.Rows = append(t.Rows, line)
	}
	return t
}

// levelNames are the names of the budget levels in order.
func levelNames() []string {
	out := make([]string, len(Levels))
	for i, l := range Levels {
		out[i] = l.Name
	}
	return out
}

// engineMethods are the methods that run on every level (all but random).
func engineMethods(rows []Row) []Method {
	var out []Method
	for _, m := range methodsOf(rows) {
		if m != Random {
			out = append(out, m)
		}
	}
	return out
}

// CompletenessTables are the three parts of table 2: complete % by budget
// level, by room group over all levels, and by room group and level.
func CompletenessTables(rows []Row) []Table {
	ms := engineMethods(rows)
	byLevel := completeShareTable("Table 2a. Complete % by budget level (multiple of the cheapest complete set)",
		rows, ms, levelNames(), func(r Row) string { return r.Level }, "level")
	byGroup := completeShareTable("Table 2b. Complete % by room group, all levels",
		rows, ms, groupNames, roomGroup, "group")
	var keys []string
	for _, g := range groupNames {
		for _, l := range Levels {
			keys = append(keys, g+" "+l.Name)
		}
	}
	byBoth := completeShareTable("Table 2c. Complete % by room group and budget level",
		rows, ms, keys, func(r Row) string { return roomGroup(r) + " " + r.Level }, "group and level")
	return []Table{byLevel, byGroup, byBoth}
}

// PairCount is the paired comparison of two methods over the same cases.
type PairCount struct {
	OnlyA, OnlyB, Both, Neither int
	DiffSum                     float64 // sum of points(a) - points(b) over the cases both complete
}

// Discordant is the number of cases where exactly one method completes.
func (p PairCount) Discordant() int { return p.OnlyA + p.OnlyB }

// P is the exact two-sided sign test p-value of the discordant pairs.
func (p PairCount) P() float64 { return SignTest(p.Discordant(), min(p.OnlyA, p.OnlyB)) }

// MeanDiff is the mean difference in points over the cases both complete.
func (p PairCount) MeanDiff() (float64, bool) {
	if p.Both == 0 {
		return 0, false
	}
	return p.DiffSum / float64(p.Both), true
}

// Pair compares method a with method b on the cases of a that pass keep and
// that b has also run.
func Pair(rows []Row, a, b Method, keep func(Row) bool) PairCount {
	other := map[string]Row{}
	for _, r := range of(rows, b, nil) {
		other[r.Room+"|"+r.Level] = r
	}
	var p PairCount
	for _, ra := range of(rows, a, keep) {
		rb, ok := other[ra.Room+"|"+ra.Level]
		if !ok {
			continue
		}
		switch {
		case ra.Complete && rb.Complete:
			p.Both++
			p.DiffSum += float64(ra.Points - rb.Points)
		case ra.Complete:
			p.OnlyA++
		case rb.Complete:
			p.OnlyB++
		default:
			p.Neither++
		}
	}
	return p
}

// pairLine formats a paired comparison as the cells of a table line.
func pairLine(p PairCount) []string {
	diff := "-"
	if d, ok := p.MeanDiff(); ok {
		diff = fmt.Sprintf("%+.1f (n=%d)", d, p.Both)
	}
	return []string{fmt.Sprint(p.OnlyA), fmt.Sprint(p.OnlyB), fmt.Sprint(p.Both), fmt.Sprint(p.Neither), pvalue(p.P()), diff}
}

// PairedTable is table 3: joint against each sequential method over all
// cases and at each level.
func PairedTable(rows []Row) Table {
	t := Table{
		Title:  "Table 3. Paired comparison of joint with the sequential methods",
		Header: []string{"other method", "level", "only joint", "only other", "both", "neither", "sign test p", "mean points joint - other, both complete"},
		Notes: []string{"Only joint = cases that joint completes and the other method does not. The sign test is exact and two-sided on the cases where exactly one of the two completes. " +
			"Points are those of the best proposal of each method."},
	}
	for _, other := range []Method{SeqQuality, SeqCheapest} {
		scopes := append([]string{"all"}, levelNames()...)
		for _, s := range scopes {
			keep := func(r Row) bool { return s == "all" || r.Level == s }
			t.Rows = append(t.Rows, append([]string{string(other), s}, pairLine(Pair(rows, Joint, other, keep))...))
		}
	}
	return t
}

// RandomTable is table 4: random placement against joint at level 1.5, over
// the cases in which joint has a proposal to take the products from.
func RandomTable(rows []Row) Table {
	t := Table{
		Title:  "Table 4. Random placement against joint at budget level " + LevelRandom,
		Header: []string{"measure", "random", "joint"},
	}
	rs := of(rows, Random, func(r Row) bool { return r.Rnd != nil })
	if len(rs) == 0 {
		t.Notes = []string{"No random layouts were made."}
		return t
	}
	joint := jointRowsOf(rows, rs)
	sum := func(f func(*RandomStats) float64) []float64 {
		return column(rs, func(r Row) float64 { return f(r.Rnd) })
	}
	jointInvalid := 0
	for _, r := range joint {
		if !r.Valid {
			jointInvalid++
		}
	}
	layouts := RandomLayouts * len(rs)
	t.Rows = [][]string{
		{"cases (joint has a proposal)", fmt.Sprint(len(rs)), fmt.Sprint(len(joint))},
		{"layouts", fmt.Sprint(layouts), "-"},
		{"violation rate: layouts with any violation of H3-H6, %", num(scale(sum(func(s *RandomStats) float64 { return s.ViolationShare }), 100), 1), pct(jointInvalidH36(joint), len(joint))},
		{"layouts that pass the full validator, %", num(scale(sum(func(s *RandomStats) float64 { return s.ValidShare }), 100), 1), pct(len(joint)-jointInvalid, len(joint))},
		{"layouts with every required slot filled, %", num(scale(sum(func(s *RandomStats) float64 { return s.CompleteShare }), 100), 1), pct(completeCount(joint), len(joint))},
		{"mean items placed", num(sum(func(s *RandomStats) float64 { return s.ItemsMean }), 2), num(sum(func(s *RandomStats) float64 { return float64(s.BaseItems) }), 2)},
		{"mean score, points without the style family", num(sum(func(s *RandomStats) float64 { return s.PointsMean }), 1), num(sum(func(s *RandomStats) float64 { return s.BasePoints }), 1)},
	}
	t.Notes = []string{
		"Random places the products of the best joint proposal of the same case, " + fmt.Sprint(RandomLayouts) + " layouts per case. " +
			"Score is the engine's score with the style family left out for both columns, because a random layout has no taste, coherence or budget-use value; " +
			"the engine's own points of the joint proposal include that family. " +
			"For joint the violation rate is the share of cases whose best proposal fails the validator, and the layout rows are its cases.",
	}
	return t
}

// jointRowsOf returns the joint rows of the cases of the random rows.
func jointRowsOf(rows, random []Row) []Row {
	cases := map[string]bool{}
	for _, r := range random {
		cases[r.Room+"|"+r.Level] = true
	}
	return of(rows, Joint, func(r Row) bool { return cases[r.Room+"|"+r.Level] })
}

// jointInvalidH36 counts the joint rows whose violation is one of H3-H6.
func jointInvalidH36(joint []Row) int {
	n := 0
	for _, r := range joint {
		if !r.Valid && violationRule(r.Violation) {
			n++
		}
	}
	return n
}

// violationRule reports whether a described violation is one of H3-H6.
func violationRule(desc string) bool {
	rule, _, _ := strings.Cut(desc, " ")
	return circulationRule(rule)
}

// scale multiplies every value.
func scale(xs []float64, f float64) []float64 {
	out := make([]float64, len(xs))
	for i, x := range xs {
		out[i] = x * f
	}
	return out
}

// AblationTable is table 5: each ablation against joint over all cases.
func AblationTable(rows []Row) Table {
	t := Table{
		Title: "Table 5. Ablations against joint",
		Header: []string{"method", "cases", "complete %", "mean proposals", "mean diversity", "mean rejected after assignment",
			"only joint", "only method", "sign test p", "mean points joint - method, both complete"},
	}
	for _, m := range []Method{Joint, Greedy, NoLNS, NoNiche} {
		rs := of(rows, m, nil)
		if len(rs) == 0 {
			continue
		}
		two := withProposals(rs, 2)
		line := []string{
			string(m), fmt.Sprint(len(rs)), pct(completeCount(rs), len(rs)),
			num(column(rs, func(r Row) float64 { return float64(r.Proposals) }), 2),
			num(column(two, func(r Row) float64 { return r.Diversity }), 3),
			num(column(rs, func(r Row) float64 { return float64(r.Rejected) }), 2),
		}
		if m == Joint {
			line = append(line, "-", "-", "-", "-")
		} else {
			p := Pair(rows, Joint, m, nil)
			pl := pairLine(p)
			line = append(line, pl[0], pl[1], pl[4], pl[5])
		}
		t.Rows = append(t.Rows, line)
	}
	t.Notes = []string{"greedy is joint with beam 1, niche cap 1 and no large neighbourhood search; no_lns is joint without it; no_niche has the niche cap equal to the beam. " +
		"Mean diversity is over the cases with at least two proposals."}
	return t
}

// Limits of the response time (requirements NFR-02 and NFR-08).
const (
	nfr02 = 2 * time.Second
	nfr08 = 10 * time.Second
)

// TimingTable is table 6: the elapsed time of joint per room purpose.
func TimingTable(timing []Timing) Table {
	t := Table{
		Title:  "Table 6. Elapsed time of joint (sequential pass)",
		Header: []string{"purpose", "runs", "median ms", "p95 ms", "max ms", "p95 < 2 s (NFR-02)", "p95 < 10 s (NFR-08)"},
	}
	groups := append(append([]string{}, purposes...), "all")
	for _, g := range groups {
		var ms []float64
		for _, x := range timing {
			if g == "all" || x.Purpose == g {
				ms = append(ms, float64(x.Elapsed.Microseconds())/1000)
			}
		}
		if len(ms) == 0 {
			continue
		}
		p95 := Percentile(ms, 95)
		t.Rows = append(t.Rows, []string{
			g, fmt.Sprint(len(ms)), fmt.Sprintf("%.0f", Percentile(ms, 50)), fmt.Sprintf("%.0f", p95),
			fmt.Sprintf("%.0f", Percentile(ms, 100)), yesNo(p95 < float64(nfr02.Milliseconds())), yesNo(p95 < float64(nfr08.Milliseconds())),
		})
	}
	t.Notes = []string{"One run per case, one at a time on an otherwise idle machine, timed around the whole engine call including the shortlist. Times are the only numbers that change between runs."}
	return t
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
