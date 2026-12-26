package bench

import (
	"hash/fnv"
	"math/rand"
	"slices"

	"github.com/a100miles/furniture-diploma/core/internal/designer/geom"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/score"
)

// Constants of the random method (spec/benchmark.md, section 3).
const (
	RandomLayouts = 10   // layouts per case
	randomTries   = 2000 // poses tried for one item
	latticeMM     = 50   // poses are on this lattice
)

// rotations the random method chooses from.
var rotations = [4]int{0, 90, 180, 270}

// RandomStats are the measures of the random layouts of one case.
type RandomStats struct {
	Layouts        int
	ViolationShare float64 // share of layouts with any violation of H3-H6
	CompleteShare  float64 // share of layouts with every required slot filled
	ValidShare     float64 // share of layouts that pass the full validator
	ItemsMean      float64 // items placed
	PointsMean     float64 // points without the style family, see MeasureRandom
	BaseItems      int     // items of the joint proposal the layouts are made from
	BasePoints     float64 // its points without the style family
}

// PlaceRandom places the nodes one by one, largest footprint first, at
// uniformly random poses on a 50 mm lattice with one of four rotations. A pose
// is kept when rules H1 (inside the room) and H2 (no overlap with a placed
// item or an obstacle) hold; after randomTries failures the item is left out.
// The placed nodes are returned in their order in nodes, with free
// attachments at their poses.
func PlaceRandom(room model.Room, nodes []model.Node, rng *rand.Rand) []model.Node {
	order := make([]int, len(nodes))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return area(nodes[b]) - area(nodes[a]) })

	bounds := room.Bounds()
	cols, rows := (bounds.X1-bounds.X0)/latticeMM+1, (bounds.Z1-bounds.Z0)/latticeMM+1
	placed := make([]*model.Node, len(nodes))
	var bodies []model.Body
	for _, i := range order {
		n := nodes[i]
		for range randomTries {
			n.Pose = model.Pose{
				XMM:    bounds.X0 + latticeMM*rng.Intn(cols),
				ZMM:    bounds.Z0 + latticeMM*rng.Intn(rows),
				RotDeg: rotations[rng.Intn(len(rotations))],
			}
			if body := bodyOf(n); fits(room, body, bodies) {
				n.Attach = model.Attachment{Kind: model.AttachFree, XMM: n.Pose.XMM, ZMM: n.Pose.ZMM, RotDeg: n.Pose.RotDeg}
				placed[i] = &n
				bodies = append(bodies, body)
				break
			}
		}
	}
	var out []model.Node
	for _, n := range placed {
		if n != nil {
			out = append(out, *n)
		}
	}
	return out
}

func area(n model.Node) int { return n.DimsMM[0] * n.DimsMM[1] }

// bodyOf is the geometry of a node.
func bodyOf(n model.Node) model.Body {
	return model.Body{ID: n.ID, DimsMM: n.DimsMM, BottomMM: n.BottomMM, Pose: n.Pose}
}

// fits reports whether the body satisfies H1 and H2 among the placed bodies.
func fits(room model.Room, b model.Body, placed []model.Body) bool {
	foot := geom.Footprint(b)
	for _, s := range foot {
		if !geom.InsideRoom(room.Polygon, s) {
			return false
		}
	}
	top := b.BottomMM + b.DimsMM[2]
	for _, o := range placed {
		if geom.ExtentsMeet(b.BottomMM, top, o.BottomMM, o.BottomMM+o.DimsMM[2]) && geom.AnyOverlapAny(foot, geom.Footprint(o)) {
			return false
		}
	}
	for _, ob := range room.Obstacles {
		if geom.ExtentsMeet(b.BottomMM, top, ob.BottomMM, ob.TopMM) && !geom.IsEmpty(ob.Rect) && geom.AnyOverlap(foot, geom.ExactShape(ob.Rect)) {
			return false
		}
	}
	return true
}

// randomSeed is the seed of layout i of a room.
func randomSeed(roomID string, i int) int64 {
	h := fnv.New64a()
	h.Write([]byte(roomID))
	return int64(h.Sum64()>>1) + int64(i)
}

// MeasureRandom places the products of the best proposal of the joint outcome
// at random, RandomLayouts times, and measures the layouts.
//
// The layouts are scored with the scorer of the engine but without the style
// family (no taste, coherence or budget use is defined for a layout that is
// not an engine proposal), and the joint proposal is scored the same way for
// comparison, so both numbers of RandomStats are on one scale. Without a
// joint proposal there is nothing to place and the row has no layouts.
func (e *Env) MeasureRandom(c Case, joint Outcome) (Row, error) {
	row := c.row(Random)
	base, ok := bestProposal(joint.Resp.Proposals)
	if !ok {
		return row, nil
	}
	g := base.Graph
	scorer, err := score.New(e.KB, g.Room, g.Brief, g.Slots)
	if err != nil {
		return row, err
	}
	price := make(map[string]int, len(base.Items))
	for _, it := range base.Items {
		price[it.Node] = it.PriceKZT
	}
	st := RandomStats{Layouts: RandomLayouts, BaseItems: len(g.Nodes), BasePoints: 100 * scorer.Full(&g, nil).Total}
	bestTotal := -1.0
	row.Proposals = RandomLayouts
	for i := range RandomLayouts {
		lay := g
		lay.Nodes = PlaceRandom(g.Room, g.Nodes, rand.New(rand.NewSource(randomSeed(c.Room.ID, i))))
		vs, err := validate(e.KB, g.Room, lay.Nodes, price, c.Budget)
		if err != nil {
			return row, err
		}
		bd := scorer.Full(&lay, nil)
		complete := len(missingSlots(lay)) == 0
		st.add(vs, complete, len(lay.Nodes), 100*bd.Total)
		row.Complete = row.Complete || complete
		if len(vs) > 0 && row.Valid {
			row.Valid, row.Violation = false, describe(vs[0])
		}
		if bd.Total > bestTotal {
			bestTotal = bd.Total
			row.Points, row.Items, row.TotalKZT = bd.Points(), len(lay.Nodes), 0
			for _, n := range lay.Nodes {
				row.TotalKZT += price[n.ID]
			}
			row.Function, row.Comfort = bd.Families["function"], bd.Families["comfort"]
			row.Design, row.StyleValue = bd.Families["design"], bd.Families["style_value"]
			row.Utility = utilityOf(bd.Terms)
		}
	}
	n := float64(RandomLayouts)
	st.ViolationShare, st.CompleteShare, st.ValidShare = st.ViolationShare/n, st.CompleteShare/n, st.ValidShare/n
	st.ItemsMean, st.PointsMean = st.ItemsMean/n, st.PointsMean/n
	row.Rnd = &st
	return row, nil
}

// add accumulates one layout; the shares and means are sums until the caller
// divides them by the number of layouts.
func (s *RandomStats) add(vs []model.Violation, complete bool, items int, points float64) {
	if slices.ContainsFunc(vs, func(v model.Violation) bool { return circulationRule(v.Rule) }) {
		s.ViolationShare++
	}
	if complete {
		s.CompleteShare++
	}
	if len(vs) == 0 {
		s.ValidShare++
	}
	s.ItemsMean += float64(items)
	s.PointsMean += points
}

// circulationRule reports whether the rule is one of H3-H6, the rules a random
// placement does not enforce.
func circulationRule(rule string) bool {
	return rule == model.RuleDoorSwing || rule == model.RuleWindowZone || rule == model.RuleUseZone || rule == model.RuleCirculation
}

// missingSlots lists the required slots with fewer nodes than count_min.
func missingSlots(g model.Graph) []string {
	count := map[string]int{}
	for _, n := range g.Nodes {
		count[n.Slot]++
	}
	var out []string
	for _, s := range g.Slots {
		if s.Required && count[s.ID] < s.CountMin {
			out = append(out, s.ID)
		}
	}
	return out
}
