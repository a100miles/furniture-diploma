package bench

import (
	"fmt"
	"slices"
	"strings"
)

// Report is everything summary.md is written from.
type Report struct {
	Rooms       []RoomSpec
	Cases       []Case
	Rows        []Row
	Timing      []Timing
	CatalogFile string // base name of the catalogue file
	CatalogSHA  string // SHA-256 of the file, hex
	Products    int
	Machine     string // description of the machine of the timing pass
}

// Markdown renders summary.md.
func (r Report) Markdown() string {
	var b strings.Builder
	b.WriteString("# Benchmark results\n\n")
	b.WriteString(r.setup())
	b.WriteString("\n## Tables\n\n")
	tables := []Table{MethodTable(r.Rows)}
	tables = append(tables, CompletenessTables(r.Rows)...)
	tables = append(tables, PairedTable(r.Rows), RandomTable(r.Rows), AblationTable(r.Rows), TimingTable(r.Timing))
	for _, t := range tables {
		b.WriteString(t.Markdown() + "\n")
	}
	b.WriteString("Machine of the timing pass: " + r.Machine + ".\n\n")
	b.WriteString("## Observations\n\n")
	for _, o := range Observations(r.Rows, r.Timing) {
		b.WriteString("- " + o + "\n")
	}
	b.WriteString("\n## Threats to validity\n\n")
	for _, t := range threats {
		b.WriteString("- " + t + "\n")
	}
	return b.String()
}

// threats are the threats to validity of spec/benchmark.md, section 6, and the
// limits of the measurement that the spec leaves implicit.
var threats = []string{
	"One store, one catalogue snapshot; the quality score of a product is a price proxy until the taste model exists, so \"quality first\" means \"the most expensive products the budget allows\".",
	"Rooms are synthetic.",
	"The sequential baselines share our search and scorer; they isolate the effect of deciding the products first, not the effect of a weaker placer.",
	"The delivery rule H8 is a conservative screen that removes many sofas for a 900 mm door. It applies to every method, but a bundle that is fixed before the geometry cannot choose around it.",
	"C_min is computed from the shortlist, and the assignment rounds every price up to 1 000 KZT, and repeats with a step of 10 KZT only when the coarse one does not fit.",
	"The 42 rooms are one draw of one generator. The sign test treats the cases of one room at different budgets as independent pairs, which they are not; the p-values are indicative.",
	"Random is the most favourable reading of baseline B2: it takes the products of the best joint proposal, so budget and delivery cannot fail, and it is reported by its best layout in table 1.",
}

// setup describes what was run.
func (r Report) setup() string {
	var b strings.Builder
	core, stress := 0, 0
	for _, rs := range r.Rooms {
		if rs.Core() {
			core++
		} else {
			stress++
		}
	}
	fmt.Fprintf(&b, "Rooms: %d (%d core, %d stress), generated from seed %d; budget levels %s times the cheapest complete set; %d cases.\n\n",
		len(r.Rooms), core, stress, Seed, strings.Join(levelNames(), ", "), len(r.Cases))
	fmt.Fprintf(&b, "Catalogue: `%s`, SHA-256 `%s`, %d products.\n\n", r.CatalogFile, r.CatalogSHA, r.Products)
	b.WriteString("C_min, the price of the cheapest complete set of a room, was obtained by running the program and the shortlist of the room with a budget of 10^12 KZT, " +
		"so that no price filter applies, and summing count_min times the cheapest shortlisted product over the required slots. " +
		"Each budget is the level times C_min, rounded up to 1 000 KZT.\n\n")
	b.WriteString(r.cminLine())
	if bad := r.failed(); len(bad) > 0 {
		b.WriteString(fmt.Sprintf("\n**Failed runs: %d.** The engine returned an error or panicked; the rows are kept with zero proposals: %s.\n", len(bad), strings.Join(bad, "; ")))
	}
	if un := r.uncovered(); len(un) > 0 {
		b.WriteString(fmt.Sprintf("\n**Rooms with a required slot that has no product in the catalogue: %d** (%s). No method can complete them, and their C_min leaves that slot out.\n", len(un), strings.Join(un, ", ")))
	}
	return b.String()
}

// cminLine gives the range of C_min per purpose.
func (r Report) cminLine() string {
	var parts []string
	for _, p := range purposes {
		var xs []float64
		for _, c := range r.Cases {
			if c.LevelIdx == 0 && c.Room.Brief.Purpose == p {
				xs = append(xs, float64(c.CMin))
			}
		}
		if len(xs) > 0 {
			parts = append(parts, fmt.Sprintf("%s %s - %s (median %s)", p, kzt(slices.Min(xs)), kzt(slices.Max(xs)), kzt(Percentile(xs, 50))))
		}
	}
	return "C_min by purpose, KZT: " + strings.Join(parts, "; ") + ".\n"
}

// kzt formats an amount with spaces between thousands.
func kzt(x float64) string {
	s := fmt.Sprintf("%.0f", x)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + " " + s[i:]
	}
	return s
}

// failed lists the runs that ended with an error.
func (r Report) failed() []string {
	var out []string
	for _, row := range r.Rows {
		if row.Err != "" {
			out = append(out, fmt.Sprintf("%s %s level %s: %s", row.Room, row.Method, row.Level, row.Err))
		}
	}
	return out
}

// uncovered lists the rooms whose cases are flagged as uncovered.
func (r Report) uncovered() []string {
	var out []string
	for _, c := range r.Cases {
		if c.Uncovered && c.LevelIdx == 0 {
			out = append(out, c.Room.ID)
		}
	}
	return out
}

// Observations lists the findings in plain statements. Each quotes numbers of
// a table and none says more than the numbers do.
func Observations(rows []Row, timing []Timing) []string {
	var out []string
	out = append(out, completenessObservations(rows)...)
	out = append(out, roundingObservations(rows)...)
	out = append(out, pairObservations(rows)...)
	out = append(out, validityObservations(rows)...)
	out = append(out, failureObservations(rows)...)
	out = append(out, ablationObservations(rows)...)
	out = append(out, randomObservations(rows)...)
	out = append(out, timingObservations(timing)...)
	return out
}

// share is complete % of a method at a level ("" for all levels), as text.
func share(rows []Row, m Method, level string) string {
	rs := of(rows, m, func(r Row) bool { return level == "" || r.Level == level })
	return pct(completeCount(rs), len(rs)) + " %"
}

func completenessObservations(rows []Row) []string {
	if len(of(rows, Joint, nil)) == 0 {
		return nil
	}
	var out []string
	var all []string
	for _, m := range engineMethods(rows) {
		all = append(all, fmt.Sprintf("%s %s", m, share(rows, m, "")))
	}
	out = append(out, "Share of complete cases over all levels: "+strings.Join(all, ", ")+" (Table 1).")
	for _, l := range Levels {
		if len(of(rows, Joint, func(r Row) bool { return r.Level == l.Name })) == 0 {
			continue
		}
		var parts []string
		for _, m := range engineMethods(rows) {
			parts = append(parts, fmt.Sprintf("%s %s", m, share(rows, m, l.Name)))
		}
		out = append(out, fmt.Sprintf("At budget level %s: %s (Table 2a).", l.Name, strings.Join(parts, ", ")))
	}
	for _, g := range groupNames {
		var parts []string
		for _, m := range mainMethods {
			rs := of(rows, m, func(r Row) bool { return roomGroup(r) == g })
			if len(rs) > 0 {
				parts = append(parts, fmt.Sprintf("%s %s %%", m, pct(completeCount(rs), len(rs))))
			}
		}
		if len(parts) > 0 {
			out = append(out, fmt.Sprintf("In the %s rooms over all levels: %s (Table 2b).", g, strings.Join(parts, ", ")))
		}
	}
	return out
}

func pairObservations(rows []Row) []string {
	var out []string
	for _, other := range []Method{SeqQuality, SeqCheapest} {
		p := Pair(rows, Joint, other, nil)
		if p.Both+p.OnlyA+p.OnlyB+p.Neither == 0 {
			continue
		}
		s := fmt.Sprintf("Against %s over all levels, only joint completes %s and only %s completes %d (sign test p = %s); "+
			"both complete %d and neither %d (Table 3).", other, plural(p.OnlyA, "case"), other, p.OnlyB, pvalue(p.P()), p.Both, p.Neither)
		if d, ok := p.MeanDiff(); ok {
			s += fmt.Sprintf(" Over the %d cases both complete, the mean points of joint minus %s is %+.1f.", p.Both, other, d)
		}
		out = append(out, s)
		if p.OnlyB > 0 {
			var levels []string
			for _, l := range Levels {
				q := Pair(rows, Joint, other, func(r Row) bool { return r.Level == l.Name })
				if q.OnlyB > 0 {
					levels = append(levels, fmt.Sprintf("%s: %d", l.Name, q.OnlyB))
				}
			}
			out = append(out, fmt.Sprintf("Against the expectation that joint completes whatever %s completes: %s completes %s that joint does not (by level, %s; Table 3).",
				other, other, plural(p.OnlyB, "case"), strings.Join(levels, ", ")))
		}
	}
	return out
}

func validityObservations(rows []Row) []string {
	var out []string
	for _, m := range methodsOf(rows) {
		rs := of(rows, m, nil)
		invalid := 0
		first := ""
		for _, r := range rs {
			if !r.Valid {
				invalid++
				if first == "" {
					first = fmt.Sprintf("%s level %s: %s", r.Room, r.Level, r.Violation)
				}
			}
		}
		switch {
		case invalid > 0 && m != Random:
			out = append(out, fmt.Sprintf("FINDING: %s has %d of %d cases with valid = 0, which must not happen; first: %s (Table 1).", m, invalid, len(rs), first))
		case invalid > 0:
			out = append(out, fmt.Sprintf("%s has valid = 0 in %d of %d cases (Table 1).", m, invalid, len(rs)))
		}
	}
	if len(out) == 0 || !slices.ContainsFunc(out, func(s string) bool { return strings.HasPrefix(s, "FINDING") }) {
		out = append(out, "valid = 100 % for every method other than random (Table 1).")
	}
	return out
}

func ablationObservations(rows []Row) []string {
	var parts []string
	for _, m := range []Method{Joint, Greedy, NoLNS, NoNiche} {
		if len(of(rows, m, nil)) > 0 {
			parts = append(parts, fmt.Sprintf("%s %s", m, share(rows, m, "")))
		}
	}
	if len(parts) < 2 {
		return nil
	}
	out := []string{"Share of complete cases of joint and its ablations: " + strings.Join(parts, ", ") + " (Table 5)."}
	for _, m := range []Method{Greedy, NoLNS, NoNiche} {
		if p := Pair(rows, Joint, m, nil); p.OnlyB > 0 {
			out = append(out, fmt.Sprintf("Against the expectation that the full search completes at least what an ablation completes: %s completes %s that joint does not (Table 5).", m, plural(p.OnlyB, "case")))
		}
	}
	return out
}

func randomObservations(rows []Row) []string {
	rs := of(rows, Random, func(r Row) bool { return r.Rnd != nil })
	if len(rs) == 0 {
		return nil
	}
	mean := func(f func(*RandomStats) float64) float64 {
		return Mean(column(rs, func(r Row) float64 { return f(r.Rnd) }))
	}
	return []string{fmt.Sprintf("At level %s, %.1f %% of the random layouts violate at least one of H3-H6 and %.1f %% pass the full validator; "+
		"they place %.2f of the %.2f items of the joint proposal on average and score %.1f points against %.1f for joint, both without the style family (Table 4).",
		LevelRandom, 100*mean(func(s *RandomStats) float64 { return s.ViolationShare }), 100*mean(func(s *RandomStats) float64 { return s.ValidShare }),
		mean(func(s *RandomStats) float64 { return s.ItemsMean }), mean(func(s *RandomStats) float64 { return float64(s.BaseItems) }),
		mean(func(s *RandomStats) float64 { return s.PointsMean }), mean(func(s *RandomStats) float64 { return s.BasePoints }))}
}

func timingObservations(timing []Timing) []string {
	t := TimingTable(timing)
	if len(t.Rows) == 0 {
		return nil
	}
	all := t.Rows[len(t.Rows)-1]
	return []string{fmt.Sprintf("Over all %s joint runs the median is %s ms, the 95th percentile %s ms and the maximum %s ms; the 95th percentile is under 2 s: %s, under 10 s: %s (Table 6).",
		all[1], all[2], all[3], all[4], all[5], all[6])}
}

// roundingObservations counts, per level, the rooms whose budget is below
// C_min with every price rounded up to 1 000 KZT, as the assignment sees it.
// The assignment needs its fine step for them.
func roundingObservations(rows []Row) []string {
	var out []string
	for _, l := range Levels {
		below, total := 0, 0
		for _, r := range of(rows, Joint, func(r Row) bool { return r.Level == l.Name }) {
			total++
			if r.BudgetKZT < r.PackedKZT {
				below++
			}
		}
		if below > 0 {
			out = append(out, fmt.Sprintf("At budget level %s, %d of %d rooms have a budget below C_min with every price rounded up to 1 000 KZT (column cmin_rounded_kzt of results.csv); the assignment solves these with its 10 KZT step.",
				l.Name, below, total))
		}
	}
	return out
}

// plural is "1 case" or "2 cases".
func plural(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// failureObservations counts the runs that ended in an engine error. They
// stay in the tables as cases without a proposal.
func failureObservations(rows []Row) []string {
	var parts []string
	for _, m := range methodsOf(rows) {
		n := 0
		for _, r := range of(rows, m, nil) {
			if r.Err != "" {
				n++
			}
		}
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", m, n))
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return []string{"FINDING: runs that ended in an engine error and are counted as cases without a proposal: " + strings.Join(parts, ", ") + " (Table 1 counts them as not complete)."}
}
