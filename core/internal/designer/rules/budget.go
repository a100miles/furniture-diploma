package rules

import (
	"slices"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// budget is H7: the price of everything not yet owned may not exceed the budget.
func (s *scene) budget() []model.Violation {
	if s.budgetKZT == nil {
		return nil
	}
	total := 0
	for _, b := range s.bodies {
		if !b.Owned {
			total += b.PriceKZT
		}
	}
	if total <= *s.budgetKZT {
		return nil
	}
	v := violation(model.RuleBudget, "")
	v.MeasuredMM, v.RequiredMM = &total, s.budgetKZT
	return []model.Violation{v}
}

// delivery is H8: an item that ships assembled must fit through at least one
// door. Sorted dimensions a <= b <= c fit a door when a is at most the door
// width minus the margin and b is at most the door height. Rooms without a
// door skip the rule.
func (s *scene) delivery() []model.Violation {
	var out []model.Violation
	for _, b := range s.bodies {
		if b.ShipsAssembled && !b.Owned && !FitsADoor(s.room, b.DimsMM, s.cfg) {
			out = append(out, violation(model.RuleDelivery, "", b.ID))
		}
	}
	return out
}

// FitsADoor is the delivery test of rule H8 for one item of the given
// dimensions: it fits when it passes through at least one door of the room,
// and a room without a door never rejects an item. Zero fields of cfg take
// their defaults.
func FitsADoor(room model.Room, dimsMM [3]int, cfg model.ValidatorConfig) bool {
	cfg = cfg.WithDefaults()
	slices.Sort(dimsMM[:])
	hasDoor := false
	for _, o := range room.Openings {
		if o.Kind != model.OpeningDoor {
			continue
		}
		hasDoor = true
		height := cfg.DoorHeightMM
		if o.HeightMM > 0 {
			height = o.HeightMM
		}
		if dimsMM[0] <= o.WidthMM-cfg.DoorMarginMM && dimsMM[1] <= height {
			return true
		}
	}
	return !hasDoor
}
