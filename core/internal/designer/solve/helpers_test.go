package solve

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/attach"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/rules"
	"github.com/a100miles/furniture-diploma/core/internal/designer/scene"
)

func testKB(t testing.TB) *kb.KB {
	t.Helper()
	k, err := kb.Default()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func rectRoom(w, l int) model.Room {
	return model.Room{
		Polygon:  []model.Vec{{X: 0, Z: 0}, {X: w, Z: 0}, {X: w, Z: l}, {X: 0, Z: l}},
		HeightMM: 2700,
	}
}

func door(wall, offset, width int) model.Opening {
	return model.Opening{Kind: model.OpeningDoor, Wall: wall, OffsetMM: offset, WidthMM: width, Opens: "in"}
}

func window(wall, offset, width, sill int) model.Opening {
	return model.Opening{Kind: model.OpeningWindow, Wall: wall, OffsetMM: offset, WidthMM: width, SillMM: sill}
}

// slotSpec describes a slot compactly; the place options come from the
// knowledge base so the tests use the rules the engine ships with.
type slotSpec struct {
	id, role, group  string
	anchor, required bool
	utility          float64
	min, max         int
}

func mkSlot(t testing.TB, k *kb.KB, s slotSpec) model.Slot {
	t.Helper()
	place, ok := k.PlaceOptions(s.group, s.role)
	if !ok {
		t.Fatalf("no place options for %s in %s", s.role, s.group)
	}
	return model.Slot{ID: s.id, Role: s.role, Group: s.group, Anchor: s.anchor, Required: s.required,
		Utility: s.utility, CountMin: s.min, CountMax: s.max, Place: place}
}

// mkEnv builds the envelope n of a slot: width, depth, height, minimum price, types.
func mkEnv(slotID string, n, w, d, h, price int, types ...string) model.Envelope {
	return model.Envelope{ID: fmt.Sprintf("%s#%d", slotID, n), SlotID: slotID, DimsMM: [3]int{w, d, h},
		ShapeKind: model.ShapeRect, MinPriceKZT: price, Types: types}
}

// testScore rewards the utility of every placed node and, a little, aligned
// snaps and a centred opposite placement. It is deterministic and sees
// partial graphs like the real score.
func testScore(g *model.Graph) float64 {
	utility := map[string]float64{}
	for _, s := range g.Slots {
		utility[s.ID] = s.Utility
	}
	total := 0.0
	for _, n := range g.Nodes {
		total += 1 + utility[n.Slot]
		if n.Attach.Kind == model.AttachOpposite && n.Attach.OffsetMM == 0 {
			total += 0.05
		}
		switch n.Attach.Snap {
		case "corner_start", "corner_end", "wall_center", "window_center":
			total += 0.02
		case "lattice":
			total -= 0.01
		}
	}
	return total
}

// byID returns the node with the id, failing the test when it is missing.
func byID(t testing.TB, s Structure, id string) model.Node {
	t.Helper()
	for _, n := range s.Graph.Nodes {
		if n.ID == id {
			return n
		}
	}
	t.Fatalf("structure has no node %q (has %v)", id, nodeIDs(s))
	return model.Node{}
}

func has(s Structure, id string) bool {
	return slices.ContainsFunc(s.Graph.Nodes, func(n model.Node) bool { return n.ID == id })
}

func nodeIDs(s Structure) []string {
	ids := make([]string, len(s.Graph.Nodes))
	for i, n := range s.Graph.Nodes {
		ids[i] = n.ID
	}
	return ids
}

// assertValid is the contract of the search: every structure passes the
// validator with zero violations, has the poses its attachments derive, keeps
// every required slot at count_min and no slot above count_max, and the result is sorted best first.
func assertValid(t testing.TB, in Input, res Result) {
	t.Helper()
	k := in.KB
	for si, s := range res.Structures {
		g := s.Graph
		if vs := rules.Validate(mustInput(t, &g, in)); len(vs) != 0 {
			t.Errorf("structure %d (%s) has violations: %+v", si, s.Signature, vs)
		}
		derived := model.Graph{Room: g.Room, Brief: g.Brief, Slots: g.Slots, Nodes: slices.Clone(g.Nodes)}
		if err := attach.Derive(&derived); err != nil {
			t.Errorf("structure %d: derive: %v", si, err)
		}
		if !reflect.DeepEqual(derived.Nodes, g.Nodes) {
			t.Errorf("structure %d: poses differ from the ones derived from the attachments", si)
		}
		assertNodes(t, in, s)
		if si > 0 && res.Structures[si-1].Score < s.Score {
			t.Errorf("structures %d and %d are not sorted best first", si-1, si)
		}
	}
	_ = k
}

func mustInput(t testing.TB, g *model.Graph, in Input) model.ValidationInput {
	t.Helper()
	vin, err := scene.Input(g, in.KB, model.ValidatorConfig{})
	if err != nil {
		t.Fatal(err)
	}
	return vin
}

// assertNodes checks the bookkeeping of a structure: ids, envelopes, cost, counts.
func assertNodes(t testing.TB, in Input, s Structure) {
	t.Helper()
	count := map[string]int{}
	cost := 0
	seen := map[string]bool{}
	for _, n := range s.Graph.Nodes {
		if seen[n.ID] {
			t.Errorf("duplicate node id %q", n.ID)
		}
		seen[n.ID] = true
		if n.Product != "" {
			t.Errorf("%s: product %q set", n.ID, n.Product)
		}
		if len(n.Rects) != 0 {
			t.Errorf("%s: rects set", n.ID)
		}
		count[n.Slot]++
		if !strings.HasPrefix(n.ID, n.Slot+"/") && !n.Lock.Pose {
			t.Errorf("node id %q does not follow <slot>/<index>", n.ID)
		}
		if e, ok := findEnvelope(in, n.Slot, n.Envelope); ok {
			if e.DimsMM != n.DimsMM {
				t.Errorf("%s: dims %v, envelope %v", n.ID, n.DimsMM, e.DimsMM)
			}
			if !slices.Equal(e.Types, n.Types) {
				t.Errorf("%s: types %v, envelope %v", n.ID, n.Types, e.Types)
			}
			if !isFixed(in, n.ID) {
				cost += e.MinPriceKZT
			}
		} else if !isFixed(in, n.ID) {
			t.Errorf("%s: envelope %q is not in the input", n.ID, n.Envelope)
		}
	}
	for _, sl := range in.Slots {
		min := 0
		if sl.Required {
			min = sl.CountMin
		}
		if count[sl.ID] < min || count[sl.ID] > sl.CountMax {
			t.Errorf("slot %s has %d nodes, want %d..%d", sl.ID, count[sl.ID], min, sl.CountMax)
		}
	}
	if cost != s.MinCostKZT {
		t.Errorf("MinCostKZT = %d, want %d", s.MinCostKZT, cost)
	}
	if b := in.Brief.BudgetKZT; b > 0 && s.MinCostKZT > b {
		t.Errorf("MinCostKZT %d exceeds the budget %d", s.MinCostKZT, b)
	}
}

func findEnvelope(in Input, slotID, envID string) (model.Envelope, bool) {
	for _, e := range in.Envelopes[slotID] {
		if e.ID == envID {
			return e, true
		}
	}
	return model.Envelope{}, false
}

func isFixed(in Input, id string) bool {
	return slices.ContainsFunc(in.Fixed, func(n model.Node) bool { return n.ID == id })
}

// mustSearch runs a search and asserts the contract.
func mustSearch(t testing.TB, in Input, opt Options) Result {
	t.Helper()
	res, err := Search(in, opt)
	if err != nil {
		t.Fatal(err)
	}
	assertValid(t, in, res)
	return res
}

// anyStructure returns the first structure for which the predicate holds.
func anyStructure(res Result, pred func(Structure) bool) (Structure, bool) {
	for _, s := range res.Structures {
		if pred(s) {
			return s, true
		}
	}
	return Structure{}, false
}

// poseOfForTest derives the pose of a node like the search does.
func poseOfForTest(p *problem, n model.Node, ref *model.Node) (model.Pose, error) {
	return attach.PoseOf(p.in.Room, n, ref)
}

func nanValue() float64 { return math.NaN() }

func validateWith(t testing.TB, in Input, g *model.Graph, cfg model.ValidatorConfig) []model.Violation {
	t.Helper()
	vin, err := scene.Input(g, in.KB, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return rules.Validate(vin)
}

func sprintf(format string, args ...any) string { return fmt.Sprintf(format, args...) }
