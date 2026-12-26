// Package engine is the top level of the room designer: one call turns a room
// and a brief into a few complete, purchasable, valid designs, each with a
// shopping list and an explanation built from measured values.
//
// The pipeline is the one of docs/ai-designer/system-design.md, section 9:
// program, shortlist, structure search, product assignment, validation,
// selection of diverse proposals, labels and facts. Every building block is a
// package of its own; this one only joins them and decides what to show.
package engine

import (
	"errors"
	"fmt"

	"github.com/a100miles/furniture-diploma/core/internal/designer/catalog"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/program"
	"github.com/a100miles/furniture-diploma/core/internal/designer/score"
	"github.com/a100miles/furniture-diploma/core/internal/designer/solve"
)

// Tunables of the pipeline.
const (
	defaultK    = 3  // proposals when Request.K is not set
	maxAssigned = 24 // structures that get products, best first
	stepKZT     = 1000
	lambda      = 0.3 // weight of coherence against unary quality in the assignment
)

// envelopeCounts are the size classes per slot, tried in this order until a
// design exists. An envelope is as large as its largest member, so a few
// coarse classes can miss a small room that a real product fits; the finer
// ones cost more time and run only when the coarse ones find nothing.
var envelopeCounts = [...]int{5, 15, 60}

// Request is a room, a brief and the knobs of one design run.
type Request struct {
	Room   model.Room    `json:"room"`
	Brief  model.Brief   `json:"brief"`
	K      int           `json:"k,omitempty"`     // number of proposals, default 3
	Seed   int64         `json:"seed,omitempty"`  // seed of the search, default 1
	Fixed  []model.Node  `json:"fixed,omitempty"` // locked nodes, passed to the search
	Search solve.Options `json:"-"`               // zero value means defaults
}

// Fact is one explanation of a proposal. Its text is one English sentence
// built from measured values only.
type Fact struct {
	Node string `json:"node,omitempty"` // node id, empty for facts about the whole design
	Kind string `json:"kind"`           // placement | relation | product | budget | score | skipped
	Text string `json:"text"`
}

// Kinds of Fact.
const (
	FactPlacement = "placement"
	FactRelation  = "relation"
	FactProduct   = "product"
	FactBudget    = "budget"
	FactScore     = "score"
	FactSkipped   = "skipped"
)

// Item is one line of the shopping list.
type Item struct {
	Node      string `json:"node"`
	ProductID string `json:"product_id"`
	Name      string `json:"name"`
	URL       string `json:"url,omitempty"`
	Role      string `json:"role"`
	DimsMM    [3]int `json:"dims_mm"`
	PriceKZT  int    `json:"price_kzt"`
}

// Proposal is one complete design: a Design Graph with products, its score,
// its shopping list and its explanation.
type Proposal struct {
	Label     string          `json:"label"`
	Graph     model.Graph     `json:"graph"` // nodes with product, real dims, types, attach, pose
	Score     score.Breakdown `json:"score"`
	Points    int             `json:"points"`
	TotalKZT  int             `json:"total_kzt"`
	Items     []Item          `json:"items"`
	Complete  bool            `json:"complete"`
	Missing   []string        `json:"missing,omitempty"` // required slot ids without enough nodes
	Facts     []Fact          `json:"facts"`
	Signature string          `json:"signature"`
}

// Diagnostic explains why a slot, or the whole request, has no design.
type Diagnostic struct {
	SlotID string `json:"slot_id,omitempty"`
	Reason string `json:"reason"`
	Text   string `json:"text"`
}

// Stats counts the work of one run. Nothing in it depends on time.
type Stats struct {
	Search                  solve.Stats `json:"search"`
	Structures              int         `json:"structures"`                // structures the search returned
	Assigned                int         `json:"assigned"`                  // structures that got a valid set of products
	RejectedAfterAssignment int         `json:"rejected_after_assignment"` // assigned structures the validator refused
}

// Response is the outcome of Design.
type Response struct {
	Proposals   []Proposal   `json:"proposals"`
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
	Stats       Stats        `json:"stats"`
}

// designer holds what one run derives once and every later stage reads.
type designer struct {
	kb     *kb.KB
	src    catalog.Source
	req    Request
	room   model.Room // normalized
	brief  model.Brief
	slots  []model.Slot
	lists  map[string][]model.Candidate
	scorer *score.Scorer
	cfg    model.ValidatorConfig
	// byID finds a shortlisted candidate by product id. It is only used for
	// lookups, never iterated.
	byID map[string]model.Candidate
	// fixed holds the ids of the locked nodes, for lookups only.
	fixed map[string]bool
}

// Design turns the request into at most K proposals, best first, each valid
// under the hard rules. When no proposal exists the response says why in
// Diagnostics. The result is deterministic: same request and catalogue, same
// bytes of JSON.
func Design(req Request, k *kb.KB, src catalog.Source) (Response, error) {
	d, err := newDesigner(req, k, src)
	if err != nil {
		return Response{}, err
	}
	opts := req.Search
	if req.Seed != 0 {
		opts.Seed = req.Seed
	}
	var (
		res     solve.Result
		designs []design
		fails   failures
	)
	for _, count := range envelopeCounts {
		res, err = solve.Search(solve.Input{
			Room: d.room, Brief: d.brief, Slots: d.slots, Envelopes: d.envelopes(count),
			KB: k, Fixed: req.Fixed, Score: d.scorer.Fast,
		}, opts)
		if err != nil {
			return Response{}, fmt.Errorf("design: %w", err)
		}
		if designs, fails, err = d.assignAll(res.Structures); err != nil {
			return Response{}, err
		}
		if len(designs) > 0 {
			break
		}
	}
	resp := Response{Proposals: []Proposal{}, Stats: Stats{
		Search: res.Stats, Structures: len(res.Structures),
		Assigned: len(designs), RejectedAfterAssignment: fails.rejected,
	}}

	chosen := selectDesigns(designs, d.k())
	taken := map[string]bool{}
	for i := range chosen {
		p := d.proposal(chosen[i], chosen[0], i, taken)
		taken[p.Label] = true
		resp.Proposals = append(resp.Proposals, p)
	}
	if len(resp.Proposals) == 0 {
		resp.Diagnostics = d.diagnose(res, fails)
	}
	return resp, nil
}

// newDesigner checks the request and runs the stages before the search.
func newDesigner(req Request, k *kb.KB, src catalog.Source) (*designer, error) {
	if k == nil || src == nil {
		return nil, errors.New("design: knowledge base and catalogue source are required")
	}
	room, err := req.Room.Normalize()
	if err != nil {
		return nil, fmt.Errorf("design: %w", err)
	}
	if !room.IsRectilinear() {
		return nil, errors.New("design: only rectilinear rooms are supported")
	}
	if req.Brief.Purpose == "" {
		return nil, errors.New("design: the brief has no purpose")
	}
	if req.Brief.BudgetKZT <= 0 {
		return nil, errors.New("design: the budget must be positive")
	}
	slots, err := program.Synthesize(k, room, req.Brief)
	if err != nil {
		return nil, fmt.Errorf("design: %w", err)
	}
	lists, err := src.Shortlist(catalog.Request{Room: room, Brief: req.Brief, Slots: slots})
	if err != nil {
		return nil, fmt.Errorf("design: %w", err)
	}
	scorer, err := score.New(k, room, req.Brief, slots)
	if err != nil {
		return nil, fmt.Errorf("design: %w", err)
	}
	d := &designer{
		kb: k, src: src, req: req, room: room, brief: req.Brief, slots: slots, lists: lists,
		scorer: scorer, cfg: req.Search.Validator.WithDefaults(),
		byID: map[string]model.Candidate{}, fixed: map[string]bool{},
	}
	for _, s := range slots {
		for _, c := range lists[s.ID] {
			d.byID[c.Product.ID] = c
		}
	}
	for _, n := range req.Fixed {
		d.fixed[n.ID] = true
	}
	return d, nil
}

// k is the number of proposals asked for.
func (d *designer) k() int {
	if d.req.K > 0 {
		return d.req.K
	}
	return defaultK
}

// envelopes builds at most count size classes of every slot.
func (d *designer) envelopes(count int) map[string][]model.Envelope {
	out := make(map[string][]model.Envelope, len(d.slots))
	for _, s := range d.slots {
		out[s.ID] = catalog.BuildEnvelopes(s, d.lists[s.ID], count)
	}
	return out
}

// proposal turns a chosen design into the answer shown to the user. best is
// the first proposal, which the others are labelled against; taken holds the
// labels of the proposals before this one.
func (d *designer) proposal(ds, best design, index int, taken map[string]bool) Proposal {
	missing := d.missing(ds.graph)
	return Proposal{
		Label: d.labelAvoiding(best, ds, index, taken), Graph: ds.graph, Score: ds.score, Points: ds.score.Points(),
		TotalKZT: ds.totalKZT, Items: ds.items, Complete: len(missing) == 0, Missing: missing,
		Facts: d.facts(ds), Signature: ds.signature,
	}
}

// missing lists the required slots that have fewer nodes than count_min.
func (d *designer) missing(g model.Graph) []string {
	var out []string
	for _, s := range g.Slots {
		if s.Required && countNodes(g, s.ID) < s.CountMin {
			out = append(out, s.ID)
		}
	}
	return out
}
