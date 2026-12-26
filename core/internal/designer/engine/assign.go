package engine

import (
	"fmt"
	"slices"

	"github.com/a100miles/furniture-diploma/core/internal/designer/assign"
	"github.com/a100miles/furniture-diploma/core/internal/designer/attach"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/rules"
	"github.com/a100miles/furniture-diploma/core/internal/designer/scene"
	"github.com/a100miles/furniture-diploma/core/internal/designer/score"
	"github.com/a100miles/furniture-diploma/core/internal/designer/solve"
)

// Constants of the assignment.
const (
	minItemWeight = 0.1  // weight of a slot with (almost) no utility
	minWidthShare = 0.8  // a product keeps at least this share of the envelope width
	unknownUnary  = 0.5  // taste of a locked product that is not in the shortlist
	budgetRampLo  = 0.5  // spending below this share of the budget earns nothing
	budgetRampHi  = 0.85 // spending above this share earns the full budget_use term
)

// design is a structure with products: a valid Design Graph, scored and priced.
type design struct {
	graph     model.Graph
	score     score.Breakdown
	totalKZT  int
	items     []Item
	signature string
	key       string // canonical order of the nodes, the last tie-break
	print     fingerprint
}

// failures records why structures got no design, for the diagnostics.
type failures struct {
	infeasible  int    // structures whose cheapest product set exceeds the budget
	noOptions   string // a slot that had no product fitting its envelope, "" when none
	cheapestKZT int    // lowest price of a complete set among the infeasible structures, 0 when unknown
	rejected    int    // assigned structures the validator refused
	violation   string // the first violation of a refused structure
}

// slotItem is the decision for the nodes of one slot that share a product.
type slotItem struct {
	slot   string
	nodes  []int             // indices into the graph's nodes
	cands  []model.Candidate // cands[j] is the product behind option j
	locked bool              // a locked node keeps its product, size and pose
	weight float64
}

// assignAll gives products to at most maxAssigned structures and returns the
// valid designs in search order.
func (d *designer) assignAll(structures []solve.Structure) ([]design, failures, error) {
	var designs []design
	var fails failures
	for _, st := range pickStructures(structures) {
		ds, ok, err := d.assignStructure(st, &fails)
		if err != nil {
			return nil, fails, err
		}
		if ok {
			designs = append(designs, ds)
		}
	}
	return designs, fails, nil
}

// pickStructures chooses the structures that get products, in search order:
// the best structure of every signature first, then the best of the rest, up
// to maxAssigned. The search ranks by score, so without the first rule the
// near-duplicates of the best layout could fill every place and leave no
// layout with another anchor wall to choose from.
func pickStructures(all []solve.Structure) []solve.Structure {
	taken := make([]bool, len(all))
	count := 0
	seen := map[string]bool{}
	for i, st := range all {
		if count < maxAssigned && !seen[st.Signature] {
			seen[st.Signature] = true
			taken[i] = true
			count++
		}
	}
	for i := range all {
		if count < maxAssigned && !taken[i] {
			taken[i] = true
			count++
		}
	}
	var out []solve.Structure
	for i, st := range all {
		if taken[i] {
			out = append(out, st)
		}
	}
	return out
}

// assignStructure picks the products of one structure within the budget,
// applies them, re-derives every pose and lets the validator decide. It
// returns false when there is no product set or the validator refuses it.
func (d *designer) assignStructure(st solve.Structure, fails *failures) (design, bool, error) {
	g := st.Graph
	g.Nodes = slices.Clone(st.Graph.Nodes)
	items := d.slotItems(g.Nodes, minWidthShare)
	res := d.assignProducts(g.Nodes, items)
	if !res.Feasible {
		// The search priced every envelope at its cheapest member, which may
		// be a narrow one. Affordable furniture beats exact proportions.
		items = d.slotItems(g.Nodes, 0)
		res = d.assignProducts(g.Nodes, items)
	}
	if !res.Feasible {
		fails.noteInfeasible(items)
		return design{}, false, nil
	}
	prices := d.apply(&g, items, res.Choice)
	if err := attach.Derive(&g); err != nil {
		// A product smaller than its envelope moves the centre of its node, so
		// a node placed opposite it can slide past the end of its wall. That
		// rules out this structure, not the request.
		fails.reject(err.Error())
		return design{}, false, nil
	}
	vs, err := d.validate(&g, prices)
	if err != nil {
		return design{}, false, err
	}
	if len(vs) > 0 {
		fails.reject(fmt.Sprintf("%s on %v", vs[0].Rule, vs[0].Nodes))
		return design{}, false, nil
	}
	b := d.scorer.Full(&g, d.style(items, res))
	return design{
		graph: g, score: b, totalKZT: res.TotalKZT, items: d.shoppingList(g.Nodes, prices),
		signature: st.Signature, key: canonicalKey(g.Nodes), print: fingerprintOf(g, d.familyOf),
	}, true, nil
}

// assignProducts chooses one product per decision within the budget.
func (d *designer) assignProducts(nodes []model.Node, items []slotItem) assign.Result {
	return assign.SolveTight(assign.Problem{
		Items: assignItems(nodes, items), BudgetKZT: d.brief.BudgetKZT, StepKZT: stepKZT, Lambda: lambda,
	})
}

// reject counts a structure that is not valid with its products and keeps the
// first reason.
func (f *failures) reject(reason string) {
	f.rejected++
	if f.violation == "" {
		f.violation = reason
	}
}

// noteInfeasible remembers why a structure has no affordable product set.
func (f *failures) noteInfeasible(items []slotItem) {
	f.infeasible++
	cheapest := 0
	for _, it := range items {
		if len(it.cands) == 0 {
			if f.noOptions == "" {
				f.noOptions = it.slot
			}
			return
		}
		lowest := it.cands[0].Product.PriceKZT
		for _, c := range it.cands {
			lowest = min(lowest, c.Product.PriceKZT)
		}
		cheapest += lowest * len(it.nodes)
	}
	if f.cheapestKZT == 0 || cheapest < f.cheapestKZT {
		f.cheapestKZT = cheapest
	}
}

// slotItems groups the nodes of the structure into decisions, in program
// order. Nodes of one slot share a product; a locked node with a product is
// a decision of its own with that product as the only option; a locked node
// without a product is already owned and takes no part. widthShare is the
// share of the envelope width a product should keep (see options).
func (d *designer) slotItems(nodes []model.Node, widthShare float64) []slotItem {
	var items []slotItem
	for _, s := range d.slots {
		var free []int
		for i, n := range nodes {
			switch {
			case n.Slot != s.ID:
			case !d.fixed[n.ID]:
				free = append(free, i)
			case n.Product != "":
				items = append(items, d.lockedItem(s, i, n))
			}
		}
		if len(free) > 0 {
			items = append(items, slotItem{
				slot: s.ID, nodes: free, cands: d.options(s, nodes, free, widthShare),
				weight: max(s.Utility, minItemWeight),
			})
		}
	}
	return items
}

// lockedItem is the decision of a locked node with a product. A product that
// is not in the shortlist has no known price and costs 0 KZT.
func (d *designer) lockedItem(s model.Slot, index int, n model.Node) slotItem {
	c, ok := d.byID[n.Product]
	if !ok {
		c = model.Candidate{Product: model.Product{ID: n.Product}, Unary: unknownUnary}
	}
	return slotItem{
		slot: s.ID, nodes: []int{index}, cands: []model.Candidate{c}, locked: true,
		weight: max(s.Utility, minItemWeight),
	}
}

// options returns the shortlisted products of the slot that the nodes accept:
// they fit inside the envelope in all three dimensions, belong to one of its
// types, keep at least widthShare of its width (so the layout keeps its
// proportions; dropped when nothing else is left), and, when they ship
// assembled, pass through a door of the room.
func (d *designer) options(s model.Slot, nodes []model.Node, free []int, widthShare float64) []model.Candidate {
	env := nodes[free[0]].DimsMM
	for _, i := range free {
		for a := range env {
			env[a] = min(env[a], nodes[i].DimsMM[a])
		}
	}
	types := nodes[free[0]].Types
	var fits, wide []model.Candidate
	for _, c := range d.lists[s.ID] {
		p := c.Product
		if !slices.Contains(types, p.Type) || !d.deliverable(p) {
			continue
		}
		if p.DimsMM[0] > env[0] || p.DimsMM[1] > env[1] || p.DimsMM[2] > env[2] {
			continue
		}
		fits = append(fits, c)
		if float64(p.DimsMM[0]) >= widthShare*float64(env[0]) {
			wide = append(wide, c)
		}
	}
	if len(wide) > 0 {
		return wide
	}
	return fits
}

// deliverable applies rule H8 to a product: one that ships assembled must
// fit through a door.
func (d *designer) deliverable(p model.Product) bool {
	prof, ok := d.kb.Profile(p.Type)
	return !ok || !prof.ShipsAssembled || rules.FitsADoor(d.room, p.DimsMM, d.cfg)
}

// assignItems converts the decisions to the problem of package assign.
func assignItems(nodes []model.Node, items []slotItem) []assign.Item {
	out := make([]assign.Item, len(items))
	for i, it := range items {
		opts := make([]assign.Option, len(it.cands))
		for j, c := range it.cands {
			opts[j] = assign.Option{
				ProductID: c.Product.ID, FamilyID: c.Product.FamilyID, PriceKZT: c.Product.PriceKZT,
				Unary: c.Unary, Attr: c.Attr,
			}
		}
		ids := make([]string, len(it.nodes))
		for k, n := range it.nodes {
			ids[k] = nodes[n].ID
		}
		out[i] = assign.Item{NodeIDs: ids, Weight: it.weight, Options: opts}
	}
	return out
}

// apply writes the chosen products into the nodes and returns the price of
// every node (0 for owned ones). Locked nodes keep their size and types.
func (d *designer) apply(g *model.Graph, items []slotItem, choice []int) []int {
	prices := make([]int, len(g.Nodes))
	for i, it := range items {
		p := it.cands[choice[i]].Product
		for _, n := range it.nodes {
			prices[n] = p.PriceKZT
			if it.locked {
				continue
			}
			g.Nodes[n].Product = p.ID
			g.Nodes[n].DimsMM = p.DimsMM
			g.Nodes[n].Types = []string{p.Type}
			g.Nodes[n].BottomMM = p.BottomMM
		}
	}
	return prices
}

// validate runs the hard rules on the graph with real prices and the budget.
// A locked node without a product is owned: free and exempt from delivery.
func (d *designer) validate(g *model.Graph, prices []int) ([]model.Violation, error) {
	in, err := scene.Input(g, d.kb, d.cfg)
	if err != nil {
		return nil, fmt.Errorf("design: %w", err)
	}
	for i := range in.Bodies {
		in.Bodies[i].PriceKZT = prices[i]
		in.Bodies[i].Owned = d.fixed[g.Nodes[i].ID] && g.Nodes[i].Product == ""
	}
	budget := d.brief.BudgetKZT
	in.BudgetKZT = &budget
	return rules.Validate(in), nil
}

// style computes the terms of the style_value family: the weighted mean
// unary score, the coherence of the set, and how well the budget is used.
// Coherence is a mean cosine similarity; a negative value means the set
// clashes and counts as 0.
func (d *designer) style(items []slotItem, res assign.Result) *score.Style {
	var weights float64
	for _, it := range items {
		weights += it.weight
	}
	taste := 0.0
	if weights > 0 {
		taste = res.Unary / weights
	}
	return &score.Style{
		Taste:     taste,
		Coherence: max(0, res.Coherence),
		BudgetUse: ramp(float64(res.TotalKZT)/float64(d.brief.BudgetKZT), budgetRampLo, budgetRampHi),
	}
}

// shoppingList lists every node that has a product, in graph order.
func (d *designer) shoppingList(nodes []model.Node, prices []int) []Item {
	var out []Item
	for i, n := range nodes {
		if n.Product == "" {
			continue
		}
		p := d.byID[n.Product].Product // zero value for an unknown locked product
		out = append(out, Item{
			Node: n.ID, ProductID: n.Product, Name: p.Name, URL: p.URL, Role: n.Role,
			DimsMM: n.DimsMM, PriceKZT: prices[i],
		})
	}
	return out
}

// familyOf is the family id of a product, its own id when the catalogue gives
// it no family or does not know it.
func (d *designer) familyOf(productID string) string {
	if f := d.byID[productID].Product.FamilyID; f != "" {
		return f
	}
	return productID
}

// canonicalKey is a string that orders designs with equal quality, price and
// signature: the id, pose and product of every node in graph order.
func canonicalKey(nodes []model.Node) string {
	var b []byte
	for _, n := range nodes {
		b = fmt.Appendf(b, "%s|%d|%d|%d|%s;", n.ID, n.Pose.XMM, n.Pose.ZMM, n.Pose.RotDeg, n.Product)
	}
	return string(b)
}

// ramp is 0 at or below lo, 1 at or above hi and linear between (lo < hi).
func ramp(x, lo, hi float64) float64 {
	return min(max((x-lo)/(hi-lo), 0), 1)
}
