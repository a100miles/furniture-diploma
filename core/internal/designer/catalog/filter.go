package catalog

import (
	"math"
	"slices"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// FlagNeedsReview marks a product the enrichment could not classify with
// confidence; the designer must never use it.
const FlagNeedsReview = "needs_review"

// roomFit tests whether a footprint can stand in a room at all. It uses the
// bounding rectangle of the room, so it never rejects a product that fits an
// L-shaped room in some pose, and never reads the room's openings.
type roomFit struct {
	short, long int
	known       bool
}

func newRoomFit(room model.Room) roomFit {
	if len(room.Polygon) == 0 {
		return roomFit{}
	}
	b := room.Bounds()
	w, d := b.X1-b.X0, b.Z1-b.Z0
	return roomFit{short: min(w, d), long: max(w, d), known: true}
}

func (f roomFit) fits(p model.Product) bool {
	if !f.known {
		return true
	}
	w, d := p.DimsMM[0], p.DimsMM[1]
	return min(w, d) <= f.short && max(w, d) <= f.long
}

// usable reports whether a product may be offered at all, in any room.
func usable(p model.Product) bool {
	return p.Role != "" && p.PriceKZT > 0 && !slices.Contains(p.Flags, FlagNeedsReview)
}

// matchesSlot applies the role and type filters of a slot.
func matchesSlot(p model.Product, s model.Slot) bool {
	if p.Role != s.Role {
		return false
	}
	return len(s.Types) == 0 || slices.Contains(s.Types, p.Type)
}

// priceLimits returns for every slot the highest price a product of that slot
// may have. The limit is the budget minus what the other required slots cost
// at least (their cheapest eligible product times CountMin), so it never
// removes a product that belongs to some affordable complete set. A required
// slot without any product contributes nothing: the caller reports it, and
// the other slots must not be starved because of it. A budget of zero or less
// means "no limit".
func priceLimits(slots []model.Slot, cheapest []int, budget int) []int {
	reserve := make([]int, len(slots))
	total := 0
	for i, s := range slots {
		if s.Required {
			reserve[i] = cheapest[i] * s.CountMin
			total += reserve[i]
		}
	}
	limits := make([]int, len(slots))
	for i := range slots {
		if budget <= 0 {
			limits[i] = math.MaxInt
			continue
		}
		limits[i] = budget - (total - reserve[i])
	}
	return limits
}
