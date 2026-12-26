package engine

import (
	"fmt"

	"github.com/a100miles/furniture-diploma/core/internal/designer/catalog"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/roomx"
	"github.com/a100miles/furniture-diploma/core/internal/designer/solve"
)

// Reasons of Diagnostic beyond the search's own (solve.Reason*).
const (
	reasonBudget    = "budget"     // the cheapest complete set costs more than the budget
	reasonNoProduct = "no_product" // a layout was found but no product fits one of its size classes
	reasonRejected  = "rejected"   // layouts broke a hard rule once real products were placed
)

// diagnose explains an empty answer: one entry for each required slot the
// search could not place, one for a budget that cannot pay for any complete
// set, and, when layouts existed, one for each way they failed afterwards.
// Every number in a text is measured on the room or the catalogue.
func (d *designer) diagnose(res solve.Result, fails failures) []Diagnostic {
	var out []Diagnostic
	open := d.unlimitedLists()
	longest := d.longestSegmentMM()
	for _, u := range res.Unplaced {
		out = append(out, Diagnostic{SlotID: u.SlotID, Reason: u.Reason, Text: d.unplacedText(u, open, longest)})
	}
	if cheapest, ok := d.cheapestSetKZT(open); ok && cheapest > d.brief.BudgetKZT {
		out = append(out, Diagnostic{Reason: reasonBudget, Text: fmt.Sprintf(
			"The cheapest complete set costs %s KZT but the budget is %s KZT.", Money(cheapest), Money(d.brief.BudgetKZT))})
	}
	return append(out, d.afterSearch(fails)...)
}

// afterSearch explains why layouts that the search found got no design.
func (d *designer) afterSearch(fails failures) []Diagnostic {
	var out []Diagnostic
	switch {
	case fails.noOptions != "":
		out = append(out, Diagnostic{SlotID: fails.noOptions, Reason: reasonNoProduct, Text: fmt.Sprintf(
			"No product of slot %s fits the size class the layout reserved for it, or passes the doors if it ships assembled.", fails.noOptions)})
	case fails.infeasible > 0 && fails.cheapestKZT > 0:
		out = append(out, Diagnostic{Reason: reasonBudget, Text: fmt.Sprintf(
			"The cheapest product set for the layouts found costs %s KZT but the budget is %s KZT.",
			Money(fails.cheapestKZT), Money(d.brief.BudgetKZT))})
	}
	if fails.rejected > 0 {
		out = append(out, Diagnostic{Reason: reasonRejected, Text: fmt.Sprintf(
			"%d layouts broke a hard rule once products were placed, the first one %s.", fails.rejected, fails.violation)})
	}
	return out
}

// unplacedText states why the search could not place a required slot.
func (d *designer) unplacedText(u solve.Unplaced, open map[string][]model.Candidate, longest int) string {
	role := noun(d.roleOf(u.SlotID))
	segment := fmt.Sprintf("the longest free wall segment is %d mm", longest)
	switch u.Reason {
	case solve.ReasonNoEnvelope:
		return fmt.Sprintf("No %s in the catalogue fits the room, the slot's types and the budget; %s.", role, segment)
	case solve.ReasonBudget:
		return fmt.Sprintf("The required items together cost more than the budget of %s KZT.", Money(d.brief.BudgetKZT))
	case solve.ReasonNoLocalCandidate:
		if w, ok := narrowestMM(open[u.SlotID]); ok {
			return fmt.Sprintf("No %s position passes the hard rules even in an empty room: the narrowest %s is %d mm wide and %s.", role, role, w, segment)
		}
		return fmt.Sprintf("No %s position passes the hard rules even in an empty room; %s.", role, segment)
	}
	return fmt.Sprintf("The %s fits an empty room but not together with the other required items; %s.", role, segment)
}

// roleOf is the role of a slot.
func (d *designer) roleOf(slotID string) string {
	for _, s := range d.slots {
		if s.ID == slotID {
			return s.Role
		}
	}
	return slotID
}

// unlimitedLists shortlists the slots again without a budget, so that the
// cheapest products are visible even when the budget filtered them out. It
// returns nil when the source fails; the diagnostics then say less.
func (d *designer) unlimitedLists() map[string][]model.Candidate {
	brief := d.brief
	brief.BudgetKZT = 0
	lists, err := d.src.Shortlist(catalog.Request{Room: d.room, Brief: brief, Slots: d.slots})
	if err != nil {
		return nil
	}
	return lists
}

// cheapestSetKZT is the price of the cheapest products that fill every
// required slot to its count_min, not counting locked nodes. It reports false
// when a required slot has no product at all.
func (d *designer) cheapestSetKZT(open map[string][]model.Candidate) (int, bool) {
	locked := map[string]int{}
	for _, n := range d.req.Fixed {
		locked[n.Slot]++
	}
	total := 0
	for _, s := range d.slots {
		need := s.CountMin - locked[s.ID]
		if !s.Required || need <= 0 {
			continue
		}
		cheapest, ok := cheapestKZT(open[s.ID])
		if !ok {
			return 0, false
		}
		total += need * cheapest
	}
	return total, true
}

func cheapestKZT(cands []model.Candidate) (int, bool) {
	if len(cands) == 0 {
		return 0, false
	}
	lowest := cands[0].Product.PriceKZT
	for _, c := range cands {
		lowest = min(lowest, c.Product.PriceKZT)
	}
	return lowest, true
}

// narrowestMM is the smallest width of the candidates.
func narrowestMM(cands []model.Candidate) (int, bool) {
	if len(cands) == 0 {
		return 0, false
	}
	narrowest := cands[0].Product.DimsMM[0]
	for _, c := range cands {
		narrowest = min(narrowest, c.Product.DimsMM[0])
	}
	return narrowest, true
}

// longestSegmentMM is the longest stretch of wall without a door.
func (d *designer) longestSegmentMM() int {
	analysis, err := roomx.Analyze(d.room)
	if err != nil {
		return 0
	}
	longest := 0
	for _, s := range analysis.Segments {
		longest = max(longest, s.ToMM-s.FromMM)
	}
	return longest
}
