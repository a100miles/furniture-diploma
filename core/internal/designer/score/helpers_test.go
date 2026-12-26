package score

import (
	"math"
	"sync"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

var (
	kbOnce sync.Once
	kbVal  *kb.KB
	kbErr  error
)

func testKB(t testing.TB) *kb.KB {
	t.Helper()
	kbOnce.Do(func() { kbVal, kbErr = kb.Default() })
	if kbErr != nil {
		t.Fatal(kbErr)
	}
	return kbVal
}

// rectRoom is the room [0,w] x [0,l]: wall 0 is z=0, wall 1 is x=w, wall 2 is
// z=l, wall 3 is x=0.
func rectRoom(w, l int, ops ...model.Opening) model.Room {
	return model.Room{
		Polygon:  []model.Vec{{X: 0, Z: 0}, {X: w, Z: 0}, {X: w, Z: l}, {X: 0, Z: l}},
		HeightMM: 2700,
		Openings: ops,
	}
}

func doorOn(wall, offset, width int) model.Opening {
	return model.Opening{Kind: model.OpeningDoor, Wall: wall, OffsetMM: offset, WidthMM: width}
}

func windowOn(wall, offset, width int) model.Opening {
	return model.Opening{Kind: model.OpeningWindow, Wall: wall, OffsetMM: offset, WidthMM: width, SillMM: 900}
}

func newScorer(t testing.TB, room model.Room, purpose string, slots []model.Slot) *Scorer {
	t.Helper()
	s, err := New(testKB(t), room, model.Brief{Purpose: purpose}, slots)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func slot(id, role string, utility float64, countMin, countMax int, place ...model.PlaceOption) model.Slot {
	return model.Slot{ID: id, Role: role, Utility: utility, CountMin: countMin, CountMax: countMax, Place: place}
}

// node builds a node by its centre and rotation; the attachment is set by the
// helpers below.
func node(id, slotID, role string, w, d, h, x, z, rot int) model.Node {
	return model.Node{
		ID: id, Slot: slotID, Role: role, DimsMM: [3]int{w, d, h},
		Pose: model.Pose{XMM: x, ZMM: z, RotDeg: rot},
	}
}

func onWall(n model.Node, wall int, snap string) model.Node {
	n.Attach = model.Attachment{Kind: model.AttachWall, Wall: wall, Snap: snap}
	return n
}

func kindOf(n model.Node, kind string) model.Node {
	n.Attach = model.Attachment{Kind: kind}
	return n
}

func withTypes(n model.Node, types ...string) model.Node {
	n.Types = types
	return n
}

func graphOf(nodes ...model.Node) *model.Graph { return &model.Graph{Nodes: nodes} }

func termOf(t testing.TB, b Breakdown, id string) Term {
	t.Helper()
	for _, tm := range b.Terms {
		if tm.ID == id {
			return tm
		}
	}
	t.Fatalf("no term %q", id)
	return Term{}
}

// value scores g in full and returns one term.
func value(t testing.TB, s *Scorer, g *model.Graph, id string) Term {
	t.Helper()
	return termOf(t, s.Full(g, nil), id)
}

func wantValue(t *testing.T, got Term, want float64) {
	t.Helper()
	if !got.Applicable {
		t.Fatalf("%s: not applicable (%s), want %.4f", got.ID, got.Note, want)
	}
	if math.Abs(got.Value-want) > 1e-9 {
		t.Fatalf("%s = %.6f, want %.6f (%s)", got.ID, got.Value, want, got.Note)
	}
}

func wantNA(t *testing.T, got Term) {
	t.Helper()
	if got.Applicable || got.Value != 0 {
		t.Fatalf("%s = %.4f applicable=%v, want not applicable (%s)", got.ID, got.Value, got.Applicable, got.Note)
	}
}
