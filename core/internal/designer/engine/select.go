package engine

import (
	"math"
	"slices"
	"strconv"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// Constants of the selection (system-design.md, FR-42).
const (
	qualityBand   = 0.15 // a candidate may be this far below the best quality
	diversityGain = 0.15 // weight of the distance to the selected designs
	minMovedMM    = 300  // a main item must stand this far from where it stands in every selected design

	wallWeight   = 0.5 // weights of the three parts of the distance
	layoutWeight = 0.3
	familyWeight = 0.2
)

// mainRoles are the items whose position makes two layouts different.
var mainRoles = []string{"bed", "sofa", "wardrobe", "desk"}

// fingerprint is what the distance between two designs looks at.
type fingerprint struct {
	anchorWall int // wall of the first anchor-slot node; -1 when it has none or is not on a wall
	layout     map[string]bool
	families   map[string]bool
}

// selectDesigns picks up to k designs: the best one first, then repeatedly
// the design that is almost as good and moves a main item (FR-42) away from
// every selected design, preferring the one that is most different overall.
func selectDesigns(designs []design, k int) []design {
	if len(designs) == 0 || k <= 0 {
		return nil
	}
	best := 0
	for i := range designs {
		if better(designs[i], designs[best]) {
			best = i
		}
	}
	picked := []int{best}
	floor := designs[best].score.Total - qualityBand
	for len(picked) < k {
		next, nextValue := -1, 0.0
		for i, ds := range designs {
			if ds.score.Total < floor || !movesMainItem(designs, picked, i) {
				continue
			}
			value := ds.score.Total + diversityGain*minDistance(designs, picked, i)
			if next < 0 || value > nextValue || (value == nextValue && better(ds, designs[next])) {
				next, nextValue = i, value
			}
		}
		if next < 0 {
			break
		}
		picked = append(picked, next)
	}
	out := make([]design, len(picked))
	for i, p := range picked {
		out[i] = designs[p]
	}
	return out
}

// better orders designs: higher quality, then lower price, then signature,
// then canonical node order.
func better(a, b design) bool {
	switch {
	case a.score.Total != b.score.Total:
		return a.score.Total > b.score.Total
	case a.totalKZT != b.totalKZT:
		return a.totalKZT < b.totalKZT
	case a.signature != b.signature:
		return a.signature < b.signature
	}
	return a.key < b.key
}

// movesMainItem reports whether candidate i differs from every picked design
// by more than minMovedMM in the position of at least one main item.
func movesMainItem(designs []design, picked []int, i int) bool {
	for _, p := range picked {
		if !mainItemsDiffer(designs[i].graph.Nodes, designs[p].graph.Nodes) {
			return false
		}
	}
	return true
}

// mainItemsDiffer reports whether some main item stands more than minMovedMM
// apart in the two layouts, or is present in only one of them. Nodes are
// matched by id: the instance of a slot has the same id in every design.
func mainItemsDiffer(a, b []model.Node) bool {
	return mainItemMoved(a, b) || mainItemMoved(b, a)
}

// mainItemMoved reports whether a main item of a is missing from b or stands
// more than minMovedMM from its place in b.
func mainItemMoved(a, b []model.Node) bool {
	for _, n := range a {
		if !slices.Contains(mainRoles, n.Role) {
			continue
		}
		other, ok := findNode(b, n.ID)
		if !ok || math.Hypot(float64(n.Pose.XMM-other.Pose.XMM), float64(n.Pose.ZMM-other.Pose.ZMM)) > minMovedMM {
			return true
		}
	}
	return false
}

func findNode(nodes []model.Node, id string) (model.Node, bool) {
	for _, n := range nodes {
		if n.ID == id {
			return n, true
		}
	}
	return model.Node{}, false
}

// minDistance is the smallest distance from design i to a picked design.
func minDistance(designs []design, picked []int, i int) float64 {
	least := 1.0
	for _, p := range picked {
		least = min(least, distance(designs[i].print, designs[p].print))
	}
	return least
}

// distance in [0, 1]: half for the anchor standing on another wall, 0.3 for
// the layouts (which slot is attached how) and 0.2 for the product families.
func distance(a, b fingerprint) float64 {
	wall := 0.0
	if a.anchorWall != b.anchorWall {
		wall = 1
	}
	return wallWeight*wall +
		layoutWeight*(1-jaccard(a.layout, b.layout)) +
		familyWeight*(1-jaccard(a.families, b.families))
}

// jaccard is |a and b| / |a or b|, 1 for two empty sets.
func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 1
	}
	both := 0
	for k := range a {
		if b[k] {
			both++
		}
	}
	return float64(both) / float64(len(a)+len(b)-both)
}

// fingerprintOf summarises a graph for the distance. family maps a product
// id to its family id.
func fingerprintOf(g model.Graph, family func(productID string) string) fingerprint {
	f := fingerprint{anchorWall: -1, layout: map[string]bool{}, families: map[string]bool{}}
	anchors := map[string]bool{}
	for _, s := range g.Slots {
		anchors[s.ID] = s.Anchor
	}
	seenAnchor := false
	for _, n := range g.Nodes {
		f.layout[n.Slot+"|"+n.Attach.Kind+"|"+attachTarget(n.Attach)] = true
		if anchors[n.Slot] && !seenAnchor {
			seenAnchor = true
			if n.Attach.Kind == model.AttachWall {
				f.anchorWall = n.Attach.Wall
			}
		}
		if n.Product != "" {
			f.families[family(n.Product)] = true
		}
	}
	return f
}

// attachTarget is the wall of a wall-like attachment or the reference node of
// a relative one.
func attachTarget(a model.Attachment) string {
	switch a.Kind {
	case model.AttachWall, model.AttachOpposite:
		return strconv.Itoa(a.Wall)
	case model.AttachFree:
		return "free"
	}
	return a.Ref
}
