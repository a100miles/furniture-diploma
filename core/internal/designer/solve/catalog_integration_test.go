package solve

import (
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// TestRealCatalogue runs the whole front half of the engine on the real
// catalogue: program, shortlist, envelopes and search, for three purposes.
func TestRealCatalogue(t *testing.T) {
	products := loadRealProducts(t)
	living := rectRoom(5000, 4500)
	living.Openings = []model.Opening{door(2, 800, 900), window(0, 2500, 1800, 800)}
	office := rectRoom(3200, 3000)
	office.Openings = []model.Opening{door(3, 1500, 900), window(1, 1500, 1400, 900)}
	cases := []struct {
		name  string
		room  model.Room
		brief model.Brief
	}{
		{"bedroom", bedroomRoom(), model.Brief{Purpose: "bedroom", Occupants: 2, BudgetKZT: 900000}},
		{"living room", living, model.Brief{Purpose: "living_room", Occupants: 3, BudgetKZT: 1200000}},
		{"office", office, model.Brief{Purpose: "office", Occupants: 1, BudgetKZT: 500000}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := realisticInput(t, products, c.room, c.brief)
			res := mustSearch(t, in, Options{})
			if len(res.Structures) == 0 {
				t.Fatalf("no structure; unplaced %+v; stats %+v", res.Unplaced, res.Stats)
			}
			for _, s := range res.Structures {
				if s.MinCostKZT > c.brief.BudgetKZT {
					t.Errorf("minimum cost %d is over the budget %d", s.MinCostKZT, c.brief.BudgetKZT)
				}
			}
			t.Logf("%d structures, stats %+v", len(res.Structures), res.Stats)
			for _, n := range res.Structures[0].Graph.Nodes {
				t.Logf("  %-26s %4d x %4d  %-8s %s", n.ID, n.DimsMM[0], n.DimsMM[1], n.Attach.Kind, describe(n))
			}
		})
	}
}

// describe renders the attachment and pose of a node compactly.
func describe(n model.Node) string {
	a := n.Attach
	switch a.Kind {
	case model.AttachWall:
		return sprintf("wall %d %s@%d snap %s -> (%d, %d) rot %d", a.Wall, a.Align, a.AnchorMM, a.Snap, n.Pose.XMM, n.Pose.ZMM, n.Pose.RotDeg)
	case model.AttachBeside:
		return sprintf("beside %s %s gap %d -> (%d, %d) rot %d", a.Ref, a.Side, a.GapMM, n.Pose.XMM, n.Pose.ZMM, n.Pose.RotDeg)
	case model.AttachFrontOf:
		return sprintf("front_of %s facing %s gap %d -> (%d, %d) rot %d", a.Ref, a.Facing, a.GapMM, n.Pose.XMM, n.Pose.ZMM, n.Pose.RotDeg)
	case model.AttachOpposite:
		return sprintf("opposite %s wall %d off %d -> (%d, %d) rot %d", a.Ref, a.Wall, a.OffsetMM, n.Pose.XMM, n.Pose.ZMM, n.Pose.RotDeg)
	}
	return sprintf("(%d, %d) rot %d", n.Pose.XMM, n.Pose.ZMM, n.Pose.RotDeg)
}
