package bench

import (
	"fmt"
	"strings"

	"github.com/a100miles/furniture-diploma/core/internal/designer/engine"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/rules"
	"github.com/a100miles/furniture-diploma/core/internal/designer/scene"
	"github.com/a100miles/furniture-diploma/core/internal/designer/score"
	"github.com/a100miles/furniture-diploma/core/internal/designer/solve"
)

// Row is the measurement of one method on one case.
type Row struct {
	RoomIdx, LevelIdx int // position in the canonical order
	Room, Group       string
	Purpose, Level    string
	CMinKZT           int
	PackedKZT         int // C_min with every slot rounded up to 1 000 KZT
	BudgetKZT         int
	Method            Method

	Proposals int  // number of proposals (layouts for random)
	Complete  bool // at least one proposal fills every required slot
	// Valid is true when every returned proposal passes the validator, which
	// the benchmark calls itself. It is vacuously true without proposals.
	Valid bool

	// The best proposal: the best complete one when there is one, else the
	// first. For random, the best of its layouts.
	Points                                         int
	Function, Comfort, Design, StyleValue, Utility float64
	Items, TotalKZT                                int

	Diversity float64 // mean pairwise structural distance, 0 with fewer than two proposals

	Structures, Assigned, Rejected int // rejected is rejected_after_assignment
	Search                         solve.Stats

	Bundle    *BundleStats // sequential methods only
	Rnd       *RandomStats // random only
	Violation string       // the first violation of an invalid proposal
	Err       string       // a failed run: the error or panic message
}

// BundleStats describes the pre-chosen bundle of a sequential method.
type BundleStats struct {
	KZT      int
	Dropped  int
	Feasible bool
}

// Violations validates a proposal with the benchmark's own conversion, not
// with a flag of the engine: one body per node with the profile merged from
// its types, the real dimensions and the price of its shopping-list line, and
// the budget of the case.
func Violations(k *kb.KB, p engine.Proposal, budgetKZT int) ([]model.Violation, error) {
	price := make(map[string]int, len(p.Items))
	for _, it := range p.Items {
		price[it.Node] = it.PriceKZT
	}
	return validate(k, p.Graph.Room, p.Graph.Nodes, price, budgetKZT)
}

// validate calls the validator on nodes with the given prices.
func validate(k *kb.KB, room model.Room, nodes []model.Node, price map[string]int, budgetKZT int) ([]model.Violation, error) {
	in := model.ValidationInput{Room: room, BudgetKZT: &budgetKZT}
	for _, n := range nodes {
		prof, err := scene.Profile(k, n.Types)
		if err != nil {
			return nil, fmt.Errorf("node %s: %w", n.ID, err)
		}
		b := scene.Body(n, prof)
		b.PriceKZT = price[n.ID]
		in.Bodies = append(in.Bodies, b)
	}
	return rules.Validate(in), nil
}

// Measure turns the outcome of a method on a case into a row.
func (e *Env) Measure(c Case, m Method, out Outcome) (Row, error) {
	row := c.row(m)
	ps := out.Resp.Proposals
	row.Proposals = len(ps)
	row.Valid = true
	for _, p := range ps {
		row.Complete = row.Complete || p.Complete
		vs, err := Violations(e.KB, p, c.Budget)
		if err != nil {
			return row, err
		}
		if len(vs) > 0 && row.Valid {
			row.Valid = false
			row.Violation = describe(vs[0])
		}
	}
	if best, ok := bestProposal(ps); ok {
		row.setBest(best)
	}
	row.Diversity = Diversity(ps, e.Family)
	st := out.Resp.Stats
	row.Structures, row.Assigned, row.Rejected, row.Search = st.Structures, st.Assigned, st.RejectedAfterAssignment, st.Search
	if b := out.Bundle; b != nil {
		row.Bundle = &BundleStats{KZT: b.TotalKZT, Dropped: len(b.Dropped), Feasible: b.Feasible}
	}
	return row, nil
}

// row is an empty row of the case and method.
func (c Case) row(m Method) Row {
	return Row{
		RoomIdx: c.RoomIdx, LevelIdx: c.LevelIdx, Room: c.Room.ID, Group: c.Room.Group, Purpose: c.Room.Brief.Purpose,
		Level: c.Level.Name, CMinKZT: c.CMin, PackedKZT: c.Packed, BudgetKZT: c.Budget, Method: m, Valid: true,
	}
}

// setBest copies the measures of the best proposal into the row.
func (r *Row) setBest(p engine.Proposal) {
	r.Points, r.Items, r.TotalKZT = p.Points, len(p.Items), p.TotalKZT
	r.Function, r.Comfort = p.Score.Families["function"], p.Score.Families["comfort"]
	r.Design, r.StyleValue = p.Score.Families["design"], p.Score.Families["style_value"]
	r.Utility = utilityOf(p.Score.Terms)
}

// utilityOf is the value of the utility term, 0 when it is not applicable.
func utilityOf(terms []score.Term) float64 {
	for _, t := range terms {
		if t.ID == "utility" && t.Applicable {
			return t.Value
		}
	}
	return 0
}

// bestProposal is the best complete proposal, or the first one when none is
// complete. The engine returns proposals best first.
func bestProposal(ps []engine.Proposal) (engine.Proposal, bool) {
	for _, p := range ps {
		if p.Complete {
			return p, true
		}
	}
	if len(ps) > 0 {
		return ps[0], true
	}
	return engine.Proposal{}, false
}

// Diversity is the mean pairwise structural distance of the proposals, the
// distance of the engine's selection; 0 with fewer than two.
func Diversity(ps []engine.Proposal, family func(productID string) string) float64 {
	sum, pairs := 0.0, 0
	for i := range ps {
		for j := i + 1; j < len(ps); j++ {
			sum += engine.Distance(ps[i], ps[j], family)
			pairs++
		}
	}
	if pairs == 0 {
		return 0
	}
	return sum / float64(pairs)
}

// describe is a short text of a violation: the rule and its nodes.
func describe(v model.Violation) string {
	s := v.Rule + " " + strings.Join(v.Nodes, ",")
	if v.Detail != "" {
		s += " " + v.Detail
	}
	return s
}
