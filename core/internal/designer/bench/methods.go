package bench

import (
	"fmt"
	"slices"

	"github.com/a100miles/furniture-diploma/core/internal/designer/assign"
	"github.com/a100miles/furniture-diploma/core/internal/designer/catalog"
	"github.com/a100miles/furniture-diploma/core/internal/designer/engine"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/solve"
)

// Method identifies a way to design a room.
type Method string

// The methods of spec/benchmark.md, section 3.
const (
	Joint       Method = "joint"
	SeqQuality  Method = "seq_quality"
	SeqCheapest Method = "seq_cheapest"
	Greedy      Method = "greedy"
	NoLNS       Method = "no_lns"
	NoNiche     Method = "no_niche"
	Random      Method = "random"
)

// AllMethods in the canonical order of the output.
var AllMethods = []Method{Joint, SeqQuality, SeqCheapest, Greedy, NoLNS, NoNiche, Random}

// Constants of the quality-first bundle: the budget knapsack uses the same
// parameters as the assignment of the engine.
const (
	bundleStepKZT      = 1000
	bundleLambda       = 0.3
	bundleMinItemShare = 0.1 // weight of a slot with (almost) no utility
)

// Env is what every method shares: the knowledge base and the catalogue. It
// is read-only, so cases may use it from several goroutines.
type Env struct {
	KB     *kb.KB
	Source catalog.Source
	family map[string]string // product id -> family id
}

// NewEnv builds the environment over a catalogue.
func NewEnv(k *kb.KB, products []model.Product) *Env {
	e := &Env{KB: k, Source: catalog.NewFileSource(products), family: make(map[string]string, len(products))}
	for _, p := range products {
		e.family[p.ID] = p.FamilyID
	}
	return e
}

// Family is the family id of a product, empty for an unknown one.
func (e *Env) Family(productID string) string { return e.family[productID] }

// Request is the engine request of the case.
func (c Case) Request() engine.Request {
	return engine.Request{Room: c.Room.Room, Brief: c.Room.Brief.WithBudget(c.Budget)}
}

// Outcome is what a method returned for a case.
type Outcome struct {
	Resp engine.Response
	// Bundle is the pre-chosen bundle of a sequential method, nil otherwise.
	Bundle *Bundle
}

// Design runs an engine-based method on a case. Random is not an engine
// method of its own: it places the products of the best joint proposal, so
// Design(Random) runs the joint engine.
func (e *Env) Design(m Method, c Case) (Outcome, error) {
	req := c.Request()
	switch m {
	case Joint, Random:
	case Greedy:
		req.Search = solve.Options{Beam: 1, NicheCap: 1, NoLNS: true}
	case NoLNS:
		req.Search = solve.Options{NoLNS: true}
	case NoNiche:
		req.Search = solve.Options{NicheCap: solve.DefaultBeam}
	case SeqQuality, SeqCheapest:
		return e.sequential(m, req)
	default:
		return Outcome{}, fmt.Errorf("unknown method %q", m)
	}
	resp, err := engine.Design(req, e.KB, e.Source)
	return Outcome{Resp: resp}, err
}

// sequential fixes the bundle before any geometry and then runs the same
// engine on a source that offers nothing but the bundle.
func (e *Env) sequential(m Method, req engine.Request) (Outcome, error) {
	slots, lists, err := e.shortlist(req.Room, req.Brief)
	if err != nil {
		return Outcome{}, err
	}
	es := entries(slots, lists)
	var b Bundle
	if m == SeqQuality {
		b = qualityBundle(es, req.Brief.BudgetKZT)
	} else {
		b = cheapestBundle(es, req.Brief.BudgetKZT)
	}
	resp, err := engine.Design(req, e.KB, bundleSource{pick: b.Pick})
	return Outcome{Resp: resp, Bundle: &b}, err
}

// Bundle is one product per kept slot, chosen before the room is looked at.
type Bundle struct {
	Pick     map[string]model.Candidate // slot id -> product
	Dropped  []string                   // optional slots left out, in the order they were dropped
	TotalKZT int                        // sum of price times max(1, count_min)
	// Feasible is false when even the required slots alone do not fit the
	// budget (the quality bundle then has no products at all).
	Feasible bool
}

// bundleSource is the catalogue of a sequential method: for every slot of the
// bundle the one product chosen for it, for every other slot nothing.
type bundleSource struct{ pick map[string]model.Candidate }

// Shortlist implements catalog.Source.
func (s bundleSource) Shortlist(req catalog.Request) (map[string][]model.Candidate, error) {
	out := make(map[string][]model.Candidate, len(req.Slots))
	for _, sl := range req.Slots {
		out[sl.ID] = []model.Candidate{}
		if c, ok := s.pick[sl.ID]; ok {
			out[sl.ID] = []model.Candidate{c}
		}
	}
	return out, nil
}

// entry is a slot of the bundle problem with its shortlist.
type entry struct {
	slot  model.Slot
	cands []model.Candidate
	count int // max(1, count_min): how many times the product is bought
}

// entries lists the slots that have a shortlist, in program order. A slot
// without any product cannot be in a bundle, whoever chooses it.
func entries(slots []model.Slot, lists map[string][]model.Candidate) []entry {
	var out []entry
	for _, s := range slots {
		if len(lists[s.ID]) > 0 {
			out = append(out, entry{slot: s, cands: lists[s.ID], count: max(1, s.CountMin)})
		}
	}
	return out
}

// dropLowest removes the optional slot with the lowest utility, the later one
// of equal utilities, and reports its id. It reports false when only
// required slots remain.
func dropLowest(es []entry) ([]entry, string, bool) {
	drop := -1
	for i, e := range es {
		if !e.slot.Required && (drop < 0 || e.slot.Utility <= es[drop].slot.Utility) {
			drop = i
		}
	}
	if drop < 0 {
		return es, "", false
	}
	id := es[drop].slot.ID
	return slices.Delete(slices.Clone(es), drop, drop+1), id, true
}

// qualityBundle is the bundle of sequential method G0: the budget knapsack of
// the engine over the shortlists, every slot counted max(1, count_min) times.
// While it is infeasible the optional slot with the lowest utility is
// dropped.
func qualityBundle(es []entry, budget int) Bundle {
	var dropped []string
	for {
		res := assign.SolveTight(assign.Problem{
			Items: knapsackItems(es), BudgetKZT: budget, StepKZT: bundleStepKZT, Lambda: bundleLambda,
		})
		if res.Feasible {
			b := Bundle{Pick: map[string]model.Candidate{}, Dropped: dropped, Feasible: true}
			for i, e := range es {
				c := e.cands[res.Choice[i]]
				b.Pick[e.slot.ID] = c
				b.TotalKZT += c.Product.PriceKZT * e.count
			}
			return b
		}
		var id string
		var ok bool
		if es, id, ok = dropLowest(es); !ok {
			return Bundle{Pick: map[string]model.Candidate{}, Dropped: dropped}
		}
		dropped = append(dropped, id)
	}
}

// knapsackItems converts the slots to the items of package assign the way the
// engine does: weight is the utility, at least bundleMinItemShare.
func knapsackItems(es []entry) []assign.Item {
	items := make([]assign.Item, len(es))
	for i, e := range es {
		opts := make([]assign.Option, len(e.cands))
		for j, c := range e.cands {
			opts[j] = assign.Option{
				ProductID: c.Product.ID, FamilyID: c.Product.FamilyID, PriceKZT: c.Product.PriceKZT,
				Unary: c.Unary, Attr: c.Attr,
			}
		}
		ids := make([]string, e.count)
		for k := range ids {
			ids[k] = fmt.Sprintf("%s/%d", e.slot.ID, k)
		}
		items[i] = assign.Item{NodeIDs: ids, Weight: max(e.slot.Utility, bundleMinItemShare), Options: opts}
	}
	return items
}

// cheapestBundle is the bundle of method B1 with placement: the cheapest
// shortlisted product of every slot, optional slots dropped from the lowest
// utility while the total exceeds the budget. When the required slots alone
// exceed it the bundle is returned as it is, infeasible.
func cheapestBundle(es []entry, budget int) Bundle {
	var dropped []string
	for {
		b := Bundle{Pick: map[string]model.Candidate{}, Dropped: dropped}
		for _, e := range es {
			c, _ := cheapestOf(e.cands)
			b.Pick[e.slot.ID] = c
			b.TotalKZT += c.Product.PriceKZT * e.count
		}
		b.Feasible = b.TotalKZT <= budget
		if b.Feasible {
			return b
		}
		var id string
		var ok bool
		if es, id, ok = dropLowest(es); !ok {
			return b
		}
		dropped = append(dropped, id)
	}
}
