package bench

import (
	"fmt"

	"github.com/a100miles/furniture-diploma/core/internal/designer/catalog"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/program"
)

// unlimitedBudgetKZT is a budget so large that the shortlist filters nothing
// by price.
const unlimitedBudgetKZT = 1_000_000_000_000

// roundKZT is the unit the budgets are rounded up to.
const roundKZT = 1000

// Level is a budget level: a multiple of the price of the cheapest complete
// set, kept as a ratio of integers (Quarters / 4) so the budget is exact.
type Level struct {
	Name     string // "1.0", "1.25", "1.5", "2.5"
	Quarters int
}

// Levels are the four budget levels of spec/benchmark.md, section 2.
var Levels = []Level{{"1.0", 4}, {"1.25", 5}, {"1.5", 6}, {"2.5", 10}}

// LevelRandom is the only level at which the random method runs.
const LevelRandom = "1.5"

// Multiple is the level as a number.
func (l Level) Multiple() float64 { return float64(l.Quarters) / 4 }

// Budget is the level times cmin, rounded up to 1 000 KZT.
func (l Level) Budget(cmin int) int {
	unit := 4 * roundKZT
	return (cmin*l.Quarters + unit - 1) / unit * roundKZT
}

// MinimalSet is the cheapest complete set of a room.
type MinimalSet struct {
	KZT int // the sum over required slots of count_min times the cheapest shortlisted product
	// PackedKZT is the same sum as the assignment sees it: it rounds the price
	// of every slot up to a multiple of 1 000 KZT before it adds them, so it
	// can be larger than KZT. A budget below it is infeasible for every method.
	PackedKZT int // Uncovered lists the required slots without any shortlisted product. They
	// add nothing to KZT; no method can complete such a room.
	Uncovered []string
}

// CheapestSet computes C_min of a room: it shortlists every slot of the room's
// program with an unlimited budget, so that the shortlist is the widest the
// catalogue allows, and sums count_min times the lowest price of each
// required slot.
func (e *Env) CheapestSet(rs RoomSpec) (MinimalSet, error) {
	slots, lists, err := e.shortlist(rs.Room, rs.Brief.WithBudget(unlimitedBudgetKZT))
	if err != nil {
		return MinimalSet{}, err
	}
	var set MinimalSet
	for _, s := range slots {
		if !s.Required {
			continue
		}
		cheapest, ok := cheapestOf(lists[s.ID])
		if !ok {
			set.Uncovered = append(set.Uncovered, s.ID)
			continue
		}
		cost := s.CountMin * cheapest.Product.PriceKZT
		set.KZT += cost
		set.PackedKZT += (cost + roundKZT - 1) / roundKZT * roundKZT
	}
	return set, nil
}

// shortlist runs the program and the shortlist exactly as the engine does.
func (e *Env) shortlist(room model.Room, brief model.Brief) ([]model.Slot, map[string][]model.Candidate, error) {
	room, err := room.Normalize()
	if err != nil {
		return nil, nil, err
	}
	slots, err := program.Synthesize(e.KB, room, brief)
	if err != nil {
		return nil, nil, fmt.Errorf("program: %w", err)
	}
	lists, err := e.Source.Shortlist(catalog.Request{Room: room, Brief: brief, Slots: slots})
	if err != nil {
		return nil, nil, fmt.Errorf("shortlist: %w", err)
	}
	return slots, lists, nil
}

// cheapestOf returns the cheapest candidate; of equal prices the first in the
// canonical order of the shortlist.
func cheapestOf(cands []model.Candidate) (model.Candidate, bool) {
	if len(cands) == 0 {
		return model.Candidate{}, false
	}
	best := cands[0]
	for _, c := range cands[1:] {
		if c.Product.PriceKZT < best.Product.PriceKZT {
			best = c
		}
	}
	return best, true
}

// Case is a room at a budget level.
type Case struct {
	RoomIdx  int
	Room     RoomSpec
	LevelIdx int
	Level    Level
	CMin     int
	Packed   int // C_min with every slot rounded up to 1 000 KZT, see MinimalSet
	Budget   int
	// Uncovered is true when a required slot has no product at all.
	Uncovered bool
}

// Cases lists the cases of the rooms in canonical order: room, then level.
func (e *Env) Cases(rooms []RoomSpec) ([]Case, error) {
	var out []Case
	for i, rs := range rooms {
		set, err := e.CheapestSet(rs)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", rs.ID, err)
		}
		for j, l := range Levels {
			out = append(out, Case{
				RoomIdx: i, Room: rs, LevelIdx: j, Level: l, CMin: set.KZT, Packed: set.PackedKZT,
				Budget: l.Budget(set.KZT), Uncovered: len(set.Uncovered) > 0,
			})
		}
	}
	return out, nil
}
