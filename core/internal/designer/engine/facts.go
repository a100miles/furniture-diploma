package engine

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// neighbourToleranceMM is how far apart two edges on a wall may be and still
// count as touching (poses are rounded to the millimetre).
const neighbourToleranceMM = 2

// facts explains a design in sentences, one per measured statement: where
// each item stands and why, which product it is and what share of the budget
// it takes, the budget, every applicable score term, and the optional slots
// left empty.
func (d *designer) facts(ds design) []Fact {
	g := ds.graph
	names := nodeNames(g.Nodes)
	price := map[string]int{}
	for _, it := range ds.items {
		price[it.Node] = it.PriceKZT
	}
	var out []Fact
	for _, n := range g.Nodes {
		kind, text := d.placement(n, g, names)
		out = append(out, Fact{Node: n.ID, Kind: kind, Text: text})
		out = append(out, Fact{Node: n.ID, Kind: FactProduct, Text: d.productText(n, names[n.ID], price[n.ID])})
	}
	out = append(out, d.budgetFacts(ds)...)
	for _, t := range ds.score.Terms {
		if t.Applicable {
			out = append(out, Fact{Kind: FactScore, Text: fmt.Sprintf("%s %.2f: %s.", t.ID, t.Value, t.Note)})
		}
	}
	return append(out, d.skippedFacts(g)...)
}

// placement describes where a node stands. Items against a wall are
// placement facts, items placed relative to another item are relation facts.
func (d *designer) placement(n model.Node, g model.Graph, names map[string]string) (kind, text string) {
	name := capitalize(names[n.ID])
	a := n.Attach
	switch a.Kind {
	case model.AttachWall:
		return FactPlacement, d.wallText(n, g, name, names)
	case model.AttachBeside:
		text = fmt.Sprintf("%s stands beside the %s on its %s", name, names[a.Ref], a.Side)
		if a.GapMM > 0 {
			text += fmt.Sprintf(", %d mm apart", a.GapMM)
		}
		return FactRelation, text + "."
	case model.AttachFrontOf:
		return FactRelation, frontOfText(name, names[a.Ref], a)
	case model.AttachOpposite:
		ref, _ := findNode(g.Nodes, a.Ref)
		return FactRelation, fmt.Sprintf("%s faces the %s from the opposite wall %d, %s m away.",
			name, names[a.Ref], a.Wall, metres(frontGapMM(ref, n), 1))
	}
	return FactPlacement, fmt.Sprintf("%s stands at (%d, %d) mm.", name, n.Pose.XMM, n.Pose.ZMM)
}

// frontOfText describes an item placed in front of another one.
func frontOfText(name, ref string, a model.Attachment) string {
	if a.Facing == model.FacingRef {
		if a.GapMM == 0 {
			return fmt.Sprintf("%s faces the %s, touching its edge.", name, ref)
		}
		return fmt.Sprintf("%s faces the %s, %d mm from its edge.", name, ref, a.GapMM)
	}
	if a.GapMM == 0 {
		return fmt.Sprintf("%s stands against the front of the %s.", name, ref)
	}
	return fmt.Sprintf("%s stands %d mm in front of the %s.", name, a.GapMM, ref)
}

// wallText describes an item whose back is on a wall, by the reason the
// search gave for its position.
func (d *designer) wallText(n model.Node, g model.Graph, name string, names map[string]string) string {
	a := n.Attach
	length := metres(d.room.Wall(a.Wall).LengthMM, 2)
	switch a.Snap {
	case "wall_center":
		text := fmt.Sprintf("%s is centred on the %s m wall %d", name, length, a.Wall)
		if d.doorFaces(a.Wall) {
			text += ", opposite the door"
		}
		return text + "."
	case "corner_start", "corner_end":
		return fmt.Sprintf("%s stands in the corner of wall %d (%s m).", name, a.Wall, length)
	case "window_center":
		return fmt.Sprintf("%s is centred on the window of wall %d.", name, a.Wall)
	case "opening_edge":
		return fmt.Sprintf("%s stands against wall %d next to the door.", name, a.Wall)
	case "beside_node":
		if m, ok := d.neighbourOnWall(n, g); ok {
			return fmt.Sprintf("%s stands against wall %d next to the %s.", name, a.Wall, names[m.ID])
		}
	}
	return fmt.Sprintf("%s stands against wall %d, %d mm from its first corner.", name, a.Wall, startMM(n))
}

// startMM is the distance along the wall from its first vertex to the left
// edge of a wall-attached item, as seen from the front of the item.
func startMM(n model.Node) int {
	switch n.Attach.Align {
	case model.AlignCenter:
		return n.Attach.AnchorMM - n.DimsMM[0]/2
	case model.AlignEnd:
		return n.Attach.AnchorMM - n.DimsMM[0]
	}
	return n.Attach.AnchorMM
}

// neighbourOnWall finds an item on the same wall whose edge touches the node.
func (d *designer) neighbourOnWall(n model.Node, g model.Graph) (model.Node, bool) {
	lo, hi := wallSpan(n, d.room.Wall(n.Attach.Wall))
	for _, m := range g.Nodes {
		if m.ID == n.ID || m.Attach.Kind != model.AttachWall || m.Attach.Wall != n.Attach.Wall {
			continue
		}
		mlo, mhi := wallSpan(m, d.room.Wall(m.Attach.Wall))
		if abs(mhi-lo) <= neighbourToleranceMM || abs(hi-mlo) <= neighbourToleranceMM {
			return m, true
		}
	}
	return model.Node{}, false
}

// wallSpan is the interval a wall-attached item covers along its wall.
func wallSpan(n model.Node, w model.WallFrame) (lo, hi int) {
	centre := float64(n.Pose.XMM-w.Origin.X)*w.DirX + float64(n.Pose.ZMM-w.Origin.Z)*w.DirZ
	half := n.DimsMM[0] / 2
	return int(centre) - half, int(centre) + half
}

// doorFaces reports whether a door stands on a wall that faces the given
// wall and lies within its extent.
func (d *designer) doorFaces(wall int) bool {
	w := d.room.Wall(wall)
	for _, o := range d.room.Openings {
		if o.Kind != model.OpeningDoor || o.Wall < 0 || o.Wall >= len(d.room.Polygon) {
			continue
		}
		dw := d.room.Wall(o.Wall)
		if dw.NormX != -w.NormX || dw.NormZ != -w.NormZ {
			continue
		}
		cx := float64(dw.Origin.X) + dw.DirX*float64(o.OffsetMM)
		cz := float64(dw.Origin.Z) + dw.DirZ*float64(o.OffsetMM)
		along := (cx-float64(w.Origin.X))*w.DirX + (cz-float64(w.Origin.Z))*w.DirZ
		if along >= 0 && along <= w.LengthMM {
			return true
		}
	}
	return false
}

// frontGapMM is the distance between the front of the reference and the
// front of the node standing opposite to it.
func frontGapMM(ref, n model.Node) float64 {
	fx, fz := model.FrontDir(ref.Pose.RotDeg)
	along := float64(n.Pose.XMM-ref.Pose.XMM)*fx + float64(n.Pose.ZMM-ref.Pose.ZMM)*fz
	return along - float64(ref.DimsMM[1]+n.DimsMM[1])/2
}

// productText says which product the node is, its size, price and share of
// the budget. A locked node without a product is already owned.
func (d *designer) productText(n model.Node, name string, priceKZT int) string {
	label := capitalize(name)
	if n.Product == "" {
		return fmt.Sprintf("%s is already owned: %s cm, not counted in the budget.", label, sizeCM(n.DimsMM))
	}
	p, known := d.byID[n.Product]
	if !known {
		return fmt.Sprintf("%s is the locked product %s, %s cm; it is not in the shortlist, so its price is counted as 0 KZT.",
			label, n.Product, sizeCM(n.DimsMM))
	}
	return fmt.Sprintf("%s: %s, %s cm, %s KZT (%.1f%% of the budget).",
		label, p.Product.Name, sizeCM(n.DimsMM), Money(priceKZT), 100*float64(priceKZT)/float64(d.brief.BudgetKZT))
}

// budgetFacts states the total, the budget and what is left.
func (d *designer) budgetFacts(ds design) []Fact {
	budget := d.brief.BudgetKZT
	return []Fact{{Kind: FactBudget, Text: fmt.Sprintf("Total %s KZT of the %s KZT budget, %s KZT left.",
		Money(ds.totalKZT), Money(budget), Money(budget-ds.totalKZT))}}
}

// skippedFacts names the optional slots that have no item.
func (d *designer) skippedFacts(g model.Graph) []Fact {
	var out []Fact
	for _, s := range g.Slots {
		if !s.Required && countNodes(g, s.ID) == 0 {
			out = append(out, Fact{Kind: FactSkipped, Text: fmt.Sprintf("No %s: the slot was left empty.", noun(s.Role))})
		}
	}
	return out
}

func countNodes(g model.Graph, slotID string) int {
	n := 0
	for _, node := range g.Nodes {
		if node.Slot == slotID {
			n++
		}
	}
	return n
}

// nodeNames gives every node the noun of its role, numbered when the role
// occurs more than once ("nightstand 1", "nightstand 2").
func nodeNames(nodes []model.Node) map[string]string {
	total := map[string]int{}
	for _, n := range nodes {
		total[n.Role]++
	}
	seen := map[string]int{}
	names := make(map[string]string, len(nodes))
	for _, n := range nodes {
		seen[n.Role]++
		names[n.ID] = noun(n.Role)
		if total[n.Role] > 1 {
			names[n.ID] += " " + strconv.Itoa(seen[n.Role])
		}
	}
	return names
}

// noun is the role as running text: underscores become spaces and TV keeps
// its capitals.
func noun(role string) string {
	return strings.Replace(strings.ReplaceAll(role, "_", " "), "tv ", "TV ", 1)
}

// capitalize upper-cases the first letter of a sentence.
func capitalize(s string) string {
	if s == "" || strings.HasPrefix(s, "TV") {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// metres writes a length in millimetres as metres with the given decimals.
func metres(mm float64, decimals int) string {
	return strconv.FormatFloat(mm/1000, 'f', decimals, 64)
}

// sizeCM writes width x depth x height in centimetres.
func sizeCM(dims [3]int) string {
	cm := func(mm int) string { return strconv.FormatFloat(float64(mm)/10, 'f', -1, 64) }
	return cm(dims[0]) + " x " + cm(dims[1]) + " x " + cm(dims[2])
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
