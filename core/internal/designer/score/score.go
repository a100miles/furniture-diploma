// Package score is the objective of the room designer: it rates a layout in
// [0, 1] as a weighted mean of the terms of spec/solver.md, section 6, grouped
// in four families, and explains the rating term by term.
//
// A Scorer is built once per request. Fast is the function the search calls on
// partial graphs; Full adds the circulation term, the style terms and the
// notes that explain every value.
package score

import (
	"fmt"
	"math"
	"strings"

	"github.com/a100miles/furniture-diploma/core/internal/designer/geom"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// Term is one scored aspect of a layout.
type Term struct {
	ID         string
	Family     string // function | comfort | design | style_value
	Weight     float64
	Value      float64 // [0, 1]; 0 when the term is not applicable
	Applicable bool
	Note       string // measured fact, e.g. "free floor 58%"
}

// Breakdown is the score of a layout with its explanation.
type Breakdown struct {
	Total    float64            // [0, 1]
	Families map[string]float64 // value of every family that has an applicable term
	Terms    []Term             // in the order of the table in spec/solver.md, section 6
}

// Points returns round(100 * Total), the score shown to users.
func (b Breakdown) Points() int { return int(math.Round(100 * b.Total)) }

// Style carries the values that are known only after products are assigned:
// the mean unary score, the coherence of the set, and the budget-use term
// already mapped through ramp(total / budget, 0.5, 0.85). All are in [0, 1].
type Style struct{ Taste, Coherence, BudgetUse float64 }

// Families in the order of Scorer.famW.
const (
	famFunction = iota
	famComfort
	famDesign
	famStyle
	famWishes
	nFamilies
)

var familyNames = [nFamilies]string{"function", "comfort", "design", "style_value", "wishes"}

// wishesWeight is the family weight of the positions the user asked for. It is
// about as large as all other families together (they sum to 1), so a wish
// loses only when it makes the rest of the room clearly worse.
const wishesWeight = 0.8

// door is a door of the room on an existing wall.
type door struct {
	x, z   float64    // centre of the opening on the wall
	seed   model.Rect // rectangle in which the walker stands in the doorway (H6)
	seedOK bool
}

// segment is a free segment of a wall: an interval without a door.
type segment struct{ a, b float64 }

// minSegmentMM is the shortest free wall segment that counts (spec/solver.md, section 3).
const minSegmentMM = 300

// nodeInfo is what the terms need to know about one placed node.
type nodeInfo struct {
	n    *model.Node
	b    box
	slot int // index into Scorer.slots, -1 for an unknown slot
}

// Scorer rates layouts of one room, brief and program. It keeps scratch space
// and is therefore not safe for concurrent use; build one per goroutine.
type Scorer struct {
	kb      *kb.KB
	room    model.Room
	near    map[string]model.Vec // Brief.Near
	famW    [nFamilies]float64
	slots   []model.Slot
	slotIdx map[string]int
	hints   [][nHintGroups]uint8 // per slot: prefer hints of the option a node of each group uses
	rels    []kb.Relation

	roomArea      float64
	cx, cz        float64 // centre of the room bounds
	halfDiag      float64
	walls         []model.WallFrame
	segments      [][]segment // free segments per wall
	windows       []box       // window strips as boxes of zero depth
	doors         []door
	grid          *geom.Grid // nil when the room has no doors or is not rectilinear
	clearHeightMM int
	walkwayMM     int
	accessCache   map[string][]model.AccessZone

	// scratch, reused by every call
	cur    call
	nodes  []nodeInfo
	placed []int
	items  []wallItem
	access []bool
	reach  geom.Reach
	f      facts
	vals   [nTerms]float64
	oks    [nTerms]bool
}

// New builds a Scorer. The room must be normalized. It fails when the knowledge
// base has no weights for the brief's purpose.
func New(k *kb.KB, room model.Room, brief model.Brief, slots []model.Slot) (*Scorer, error) {
	if k == nil {
		return nil, fmt.Errorf("score: nil knowledge base")
	}
	w, ok := k.Weights(brief.Purpose)
	if !ok {
		return nil, fmt.Errorf("score: no weights for purpose %q", brief.Purpose)
	}
	s := &Scorer{
		kb:          k,
		room:        room,
		famW:        [nFamilies]float64{w.Function, w.Comfort, w.Design, w.StyleValue, wishesWeight},
		near:        brief.Near,
		slots:       slots,
		slotIdx:     make(map[string]int, len(slots)),
		rels:        k.Relations(),
		walls:       room.Walls(),
		placed:      make([]int, len(slots)),
		accessCache: map[string][]model.AccessZone{},
	}
	for i, sl := range slots {
		if _, dup := s.slotIdx[sl.ID]; !dup {
			s.slotIdx[sl.ID] = i
		}
	}
	s.hints = slotHints(slots)
	s.initRoom()
	s.initOpenings()
	s.initGrid()
	return s, nil
}

func (s *Scorer) initRoom() {
	s.roomArea = math.Abs(float64(model.SignedArea2(s.room.Polygon))) / 2
	if len(s.room.Polygon) == 0 {
		return
	}
	b := s.room.Bounds()
	s.cx, s.cz = float64(b.X0+b.X1)/2, float64(b.Z0+b.Z1)/2
	s.halfDiag = math.Hypot(float64(b.X1-b.X0), float64(b.Z1-b.Z0)) / 2
}

// initOpenings collects windows and doors that stand on an existing wall and
// computes the free segments of every wall.
func (s *Scorer) initOpenings() {
	cuts := make([][]segment, len(s.walls))
	for _, o := range s.room.Openings {
		w, ok := geom.WallOf(s.room, o.Wall)
		if !ok || o.WidthMM <= 0 {
			continue
		}
		half := float64(o.WidthMM) / 2
		off := float64(o.OffsetMM)
		px, pz := float64(w.Origin.X)+w.DirX*off, float64(w.Origin.Z)+w.DirZ*off
		switch o.Kind {
		case model.OpeningWindow:
			ax, az := px-w.DirX*half, pz-w.DirZ*half
			bx, bz := px+w.DirX*half, pz+w.DirZ*half
			s.windows = append(s.windows, box{math.Min(ax, bx), math.Min(az, bz), math.Max(ax, bx), math.Max(az, bz)})
		case model.OpeningDoor:
			s.doors = append(s.doors, door{x: px, z: pz})
			cuts[w.Index] = append(cuts[w.Index], segment{off - half, off + half})
		}
	}
	s.segments = make([][]segment, len(s.walls))
	for i, w := range s.walls {
		s.segments[i] = freeSegments(w.LengthMM, cuts[i])
	}
}

// freeSegments returns the parts of [0, length] outside the cuts that are at
// least minSegmentMM long.
func freeSegments(length float64, cuts []segment) []segment {
	for i := 1; i < len(cuts); i++ { // insertion sort: a wall has a handful of doors
		for j := i; j > 0 && cuts[j].a < cuts[j-1].a; j-- {
			cuts[j], cuts[j-1] = cuts[j-1], cuts[j]
		}
	}
	var out []segment
	cur := 0.0
	add := func(a, b float64) {
		if b-a >= minSegmentMM {
			out = append(out, segment{a, b})
		}
	}
	for _, c := range cuts {
		add(cur, math.Min(c.a, length))
		cur = math.Max(cur, c.b)
	}
	add(cur, length)
	return out
}

// initGrid builds the circulation grid once: the preferred walkway width of
// the knowledge base, the default validator configuration otherwise.
func (s *Scorer) initGrid() {
	cfg := model.DefaultValidatorConfig()
	if c, ok := s.kb.Ergonomic("walkway"); ok && c.PreferredMM > 0 {
		cfg.WalkwayMM = c.PreferredMM
	}
	s.clearHeightMM, s.walkwayMM = cfg.ClearHeightMM, cfg.WalkwayMM
	if len(s.doors) == 0 {
		return
	}
	g, err := geom.NewGrid(s.room, cfg)
	if err != nil {
		return
	}
	for _, o := range s.room.Obstacles {
		if !o.Walkable && o.BottomMM < cfg.ClearHeightMM {
			g.Block(geom.ExactShape(o.Rect))
		}
	}
	g.Freeze()
	s.grid = g
	// Seeds follow spec/validator.md, H6 step 4.
	cell := cfg.GridMM
	walker := (cfg.WalkwayMM + cell - 1) / cell * cell
	di := 0
	for _, o := range s.room.Openings {
		w, ok := geom.WallOf(s.room, o.Wall)
		if !ok || o.WidthMM <= 0 || o.Kind != model.OpeningDoor {
			continue
		}
		strip, ok := geom.WallStrip(w, o.OffsetMM, max(o.WidthMM, walker)+2*cell, walker+cell)
		s.doors[di].seed, s.doors[di].seedOK = strip.R, ok && strip.Exact
		di++
	}
}

// Fast scores a partial or complete graph without the walkway term. This is
// what the search calls.
func (s *Scorer) Fast(g *model.Graph) float64 {
	s.cur = call{g: g}
	s.eval()
	total, _, _ := s.aggregate()
	return total
}

// Full computes every term, including walkway, and explains each of them.
// style may be nil: the style_value family is then not applicable.
func (s *Scorer) Full(g *model.Graph, style *Style) Breakdown {
	s.cur = call{g: g, full: true, style: style}
	s.eval()
	total, fam, has := s.aggregate()
	b := Breakdown{Total: total, Families: map[string]float64{}, Terms: make([]Term, nTerms)}
	for f := range fam {
		if has[f] {
			b.Families[familyNames[f]] = fam[f]
		}
	}
	for i := range terms {
		t := &terms[i]
		b.Terms[i] = Term{
			ID: t.id, Family: familyNames[t.fam], Weight: t.weight,
			Value: s.vals[i], Applicable: s.oks[i], Note: t.note(&s.f, s.oks[i]),
		}
	}
	return b
}

// call is the input of one evaluation.
type call struct {
	g     *model.Graph
	full  bool // walkway is computed
	style *Style
}

// eval fills vals, oks and the measured facts for every term.
func (s *Scorer) eval() {
	c := &s.cur
	s.f = facts{}
	s.prepare(c.g)
	for i := range terms {
		v, ok := terms[i].eval(s, c)
		s.vals[i], s.oks[i] = 0, ok
		if ok {
			s.vals[i] = clamp01(v)
		}
	}
}

// prepare computes the bounding box and the slot of every node.
func (s *Scorer) prepare(g *model.Graph) {
	s.nodes = s.nodes[:0]
	clear(s.placed)
	for i := range g.Nodes {
		n := &g.Nodes[i]
		slot := -1
		if idx, ok := s.slotIdx[n.Slot]; ok {
			slot = idx
			s.placed[idx]++
		}
		s.nodes = append(s.nodes, nodeInfo{n: n, b: nodeBox(n), slot: slot})
	}
}

// aggregate computes the family values and the total from vals and oks:
// score = sum(family weight * family value) / sum(family weight) over the
// families with an applicable term; a family value is the weighted mean of its
// applicable terms.
func (s *Scorer) aggregate() (total float64, fam [nFamilies]float64, has [nFamilies]bool) {
	var num, den [nFamilies]float64
	for i := range terms {
		if s.oks[i] {
			f := terms[i].fam
			num[f] += terms[i].weight * s.vals[i]
			den[f] += terms[i].weight
		}
	}
	var tn, td float64
	for f := range fam {
		if den[f] > 0 {
			fam[f], has[f] = num[f]/den[f], true
			tn += s.famW[f] * fam[f]
			td += s.famW[f]
		}
	}
	if td > 0 {
		total = clamp01(tn / td)
	}
	return total, fam, has
}

// signature is the cache key of a node's types.
func signature(types []string) string { return strings.Join(types, ",") }
