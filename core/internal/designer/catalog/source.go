package catalog

import (
	"fmt"
	"sort"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// DefaultPerSlot is the shortlist size when Request.PerSlot is not set.
const DefaultPerSlot = 60

// Request is what a Source needs to shortlist products.
type Request struct {
	Room    model.Room
	Brief   model.Brief
	Slots   []model.Slot
	PerSlot int // shortlist size per slot, DefaultPerSlot when 0
}

// Source returns, for each slot id, the shortlisted candidates.
// It is the port behind which the ML service will sit later.
type Source interface {
	Shortlist(req Request) (map[string][]model.Candidate, error)
}

// FileSource is the baseline Source: hard filters, family collapse and a
// placeholder score, with no ML service.
type FileSource struct {
	products   []model.Product
	percentile []float64          // price percentile within the role, per product
	taste      map[string]float64 // score per product id; nil means the placeholder score
}

// NewFileSource builds the baseline source over an enriched catalogue.
func NewFileSource(products []model.Product) Source {
	return &FileSource{products: products, percentile: pricePercentiles(products)}
}

// NewTasteSource builds a source that offers only the products in taste and
// uses their taste score in [0, 1] in place of the price-based placeholder.
func NewTasteSource(products []model.Product, taste map[string]float64) (Source, error) {
	for id, v := range taste {
		if !(v >= 0 && v <= 1) {
			return nil, fmt.Errorf("taste source: score %v of product %q is outside [0, 1]", v, id)
		}
	}
	rated := []model.Product{}
	for _, p := range products {
		if _, ok := taste[p.ID]; ok {
			rated = append(rated, p)
		}
	}
	return &FileSource{products: rated, percentile: pricePercentiles(rated), taste: taste}, nil
}

// unary is the score of product i before the assignment looks at the set.
func (f *FileSource) unary(i int) float64 {
	if f.taste != nil {
		return f.taste[f.products[i].ID]
	}
	return baselineUnary(f.percentile[i])
}

// Shortlist implements Source. A slot without any eligible product maps to an
// empty list; it is for the caller to report, not an error.
func (f *FileSource) Shortlist(req Request) (map[string][]model.Candidate, error) {
	perSlot := req.PerSlot
	if perSlot <= 0 {
		perSlot = DefaultPerSlot
	}
	if err := checkSlotIDs(req.Slots); err != nil {
		return nil, err
	}
	fit := newRoomFit(req.Room)
	pools := make([][]int, len(req.Slots))
	cheapest := make([]int, len(req.Slots))
	for i, s := range req.Slots {
		pools[i], cheapest[i] = f.eligible(s, fit)
	}
	limits := priceLimits(req.Slots, cheapest, req.Brief.BudgetKZT)

	out := make(map[string][]model.Candidate, len(req.Slots))
	for i, s := range req.Slots {
		out[s.ID] = stratify(collapseFamilies(f.candidates(pools[i], limits[i])), perSlot)
	}
	return out, nil
}

func checkSlotIDs(slots []model.Slot) error {
	seen := make(map[string]bool, len(slots))
	for _, s := range slots {
		if seen[s.ID] {
			return fmt.Errorf("shortlist: duplicate slot id %q", s.ID)
		}
		seen[s.ID] = true
	}
	return nil
}

// eligible returns the indices of the products that pass every filter except
// the budget one, and the cheapest of their prices (0 when there are none).
func (f *FileSource) eligible(s model.Slot, fit roomFit) (idx []int, cheapest int) {
	for i, p := range f.products {
		if !usable(p) || !matchesSlot(p, s) || !fit.fits(p) {
			continue
		}
		idx = append(idx, i)
		if cheapest == 0 || p.PriceKZT < cheapest {
			cheapest = p.PriceKZT
		}
	}
	return idx, cheapest
}

// candidates scores the eligible products that are within the price limit.
func (f *FileSource) candidates(pool []int, limit int) []model.Candidate {
	var out []model.Candidate
	for _, i := range pool {
		p := f.products[i]
		if p.PriceKZT > limit {
			continue
		}
		out = append(out, model.Candidate{
			Product: p,
			Unary:   f.unary(i),
			Attr:    colourAttr(p.ColorHex),
		})
	}
	return out
}

// before is the canonical order of candidates: unary descending, then the
// cheaper, then the smaller id.
func before(a, b model.Candidate) bool {
	if a.Unary != b.Unary {
		return a.Unary > b.Unary
	}
	if a.Product.PriceKZT != b.Product.PriceKZT {
		return a.Product.PriceKZT < b.Product.PriceKZT
	}
	return a.Product.ID < b.Product.ID
}

func sortCandidates(c []model.Candidate) {
	sort.Slice(c, func(i, j int) bool { return before(c[i], c[j]) })
}
