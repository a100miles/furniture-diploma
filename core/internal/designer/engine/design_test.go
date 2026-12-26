package engine

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/attach"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

var purposes = []string{"bedroom", "living_room", "office"}

func TestHappyPathForEveryPurpose(t *testing.T) {
	k := testKB(t)
	for _, purpose := range purposes {
		t.Run(purpose, func(t *testing.T) {
			req := testRequest(purpose)
			resp := mustDesign(t, req)
			if len(resp.Proposals) == 0 {
				t.Fatalf("no proposal; diagnostics %+v", resp.Diagnostics)
			}
			if resp.Proposals[0].Label != "Best overall" {
				t.Errorf("first label %q", resp.Proposals[0].Label)
			}
			for i, p := range resp.Proposals {
				if !p.Complete || len(p.Missing) != 0 {
					t.Errorf("proposal %d incomplete: missing %v", i, p.Missing)
				}
				if vs := violationsOf(t, k, p, req.Brief.BudgetKZT); len(vs) != 0 {
					t.Errorf("proposal %d has violations %+v", i, vs)
				}
				if p.Points != p.Score.Points() || p.Points <= 0 || len(p.Items) == 0 || len(p.Facts) == 0 || p.Signature == "" {
					t.Errorf("proposal %d is not filled in: %+v", i, p.Points)
				}
			}
			if resp.Stats.Assigned < len(resp.Proposals) || resp.Stats.Structures < resp.Stats.Assigned {
				t.Errorf("inconsistent stats %+v", resp.Stats)
			}
		})
	}
}

func TestBudgetIsNeverExceeded(t *testing.T) {
	for _, budget := range []int{450000, 600000, 800000, 1500000} {
		req := testRequest("bedroom")
		req.Brief.BudgetKZT = budget
		for i, p := range mustDesign(t, req).Proposals {
			sum := 0
			for _, it := range p.Items {
				sum += it.PriceKZT
			}
			if p.TotalKZT > budget || sum != p.TotalKZT {
				t.Errorf("budget %d, proposal %d: total %d, items sum %d", budget, i, p.TotalKZT, sum)
			}
		}
	}
}

func TestNightstandsShareOneProduct(t *testing.T) {
	req := testRequest("bedroom")
	req.Brief.BudgetKZT = 1500000
	checked := 0
	for _, p := range mustDesign(t, req).Proposals {
		products := map[string]bool{}
		for _, n := range p.Graph.Nodes {
			if n.Role == "nightstand" {
				products[n.Product] = true
				checked++
			}
		}
		if len(products) > 1 {
			t.Errorf("nightstands have %d different products", len(products))
		}
	}
	if checked < 2 {
		t.Skip("no proposal with two nightstands in this catalogue")
	}
}

func TestProposalsDifferByAMainItem(t *testing.T) {
	for _, purpose := range purposes {
		resp := mustDesign(t, testRequest(purpose))
		for i := range resp.Proposals {
			for j := i + 1; j < len(resp.Proposals); j++ {
				a, b := resp.Proposals[i].Graph.Nodes, resp.Proposals[j].Graph.Nodes
				if !mainItemsDiffer(a, b) {
					t.Errorf("%s: proposals %d and %d keep every main item within %d mm", purpose, i, j, minMovedMM)
				}
			}
		}
	}
}

func TestDesignIsDeterministic(t *testing.T) {
	for _, purpose := range purposes {
		first, err := json.Marshal(mustDesign(t, testRequest(purpose)))
		if err != nil {
			t.Fatal(err)
		}
		second, _ := json.Marshal(mustDesign(t, testRequest(purpose)))
		if string(first) != string(second) {
			t.Errorf("%s: two runs differ", purpose)
		}
	}
}

func TestSeedChangesNothingItShouldNot(t *testing.T) {
	req := testRequest("bedroom")
	req.Seed = 7
	a, _ := json.Marshal(mustDesign(t, req))
	b, _ := json.Marshal(mustDesign(t, req))
	if string(a) != string(b) {
		t.Error("same seed, different output")
	}
}

// lockedWardrobe is a wardrobe the user has already chosen, posed in the
// first corner of wall 1.
func lockedWardrobe(t *testing.T, room model.Room, product model.Product) model.Node {
	t.Helper()
	room, err := room.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	n := model.Node{
		ID: "my-wardrobe", Slot: "storage.wardrobe", Role: "wardrobe", Product: product.ID,
		Types: []string{product.Type}, DimsMM: product.DimsMM,
		Attach: model.Attachment{Kind: model.AttachWall, Wall: 1, AnchorMM: 0, Align: model.AlignStart, Snap: "corner_start"},
	}
	pose, err := attach.PoseOf(room, n, nil)
	if err != nil {
		t.Fatal(err)
	}
	n.Pose = pose
	return n
}

func TestLockedNodesSurviveUnchanged(t *testing.T) {
	req := testRequest("bedroom")
	locked := lockedWardrobe(t, req.Room, testProducts()[5]) // Wardrobe Nord 100, 150 000 KZT
	req.Fixed = []model.Node{locked}
	resp := mustDesign(t, req)
	if len(resp.Proposals) == 0 {
		t.Fatalf("no proposal: %+v", resp.Diagnostics)
	}
	for i, p := range resp.Proposals {
		n, ok := findNode(p.Graph.Nodes, locked.ID)
		if !ok {
			t.Fatalf("proposal %d lost the locked node", i)
		}
		if n.Pose != locked.Pose || n.DimsMM != locked.DimsMM || n.Product != locked.Product || n.Attach != locked.Attach {
			t.Errorf("proposal %d changed the locked node: %+v", i, n)
		}
		price := 0
		for _, it := range p.Items {
			if it.Node == locked.ID {
				price = it.PriceKZT
			}
		}
		if price != 150000 {
			t.Errorf("proposal %d counts the locked wardrobe at %d KZT, want 150000", i, price)
		}
	}
}

func TestLockedNodeWithoutProductIsOwned(t *testing.T) {
	req := testRequest("bedroom")
	locked := lockedWardrobe(t, req.Room, testProducts()[5])
	locked.Product = ""
	req.Fixed = []model.Node{locked}
	resp := mustDesign(t, req)
	if len(resp.Proposals) == 0 {
		t.Fatalf("no proposal: %+v", resp.Diagnostics)
	}
	p := resp.Proposals[0]
	for _, it := range p.Items {
		if it.Node == locked.ID {
			t.Errorf("an owned item is on the shopping list: %+v", it)
		}
	}
	found := false
	for _, f := range p.Facts {
		found = found || (f.Node == locked.ID && f.Kind == FactProduct && strings.Contains(f.Text, "already owned"))
	}
	if !found {
		t.Error("no fact says the locked item is owned")
	}
}

func TestImpossibleBudgetGivesDiagnostics(t *testing.T) {
	req := testRequest("bedroom")
	req.Brief.BudgetKZT = 50000
	resp := mustDesign(t, req)
	if len(resp.Proposals) != 0 || resp.Proposals == nil {
		t.Fatalf("want an empty, non-nil list of proposals, got %v", resp.Proposals)
	}
	var budget *Diagnostic
	for i, d := range resp.Diagnostics {
		if d.Reason == reasonBudget {
			budget = &resp.Diagnostics[i]
		}
	}
	if budget == nil {
		t.Fatalf("no budget diagnostic in %+v", resp.Diagnostics)
	}
	// Cheapest bed 90 000 + cheapest wardrobe 150 000 (single bed program is for one occupant; two need a double bed).
	if !strings.Contains(budget.Text, "50 000 KZT") || !strings.Contains(budget.Text, "KZT but the budget") {
		t.Errorf("budget text has no numbers: %q", budget.Text)
	}
}

func TestRoomTooSmallGivesDiagnostics(t *testing.T) {
	req := testRequest("bedroom")
	req.Room = testRoom(1500, 1500)
	resp := mustDesign(t, req)
	if len(resp.Proposals) != 0 {
		t.Fatalf("a bed fits a 1.5 m room?")
	}
	if len(resp.Diagnostics) == 0 {
		t.Fatal("no diagnostics")
	}
	for _, d := range resp.Diagnostics {
		if d.Text == "" || d.Reason == "" {
			t.Errorf("empty diagnostic %+v", d)
		}
	}
	joined := resp.Diagnostics[0].Text
	if !strings.Contains(joined, "bed") || !strings.Contains(joined, "longest free wall segment is 1500 mm") {
		t.Errorf("diagnostic does not name the bed and the longest segment: %q", joined)
	}
}

func TestLayoutsBrokenByProductSizesAreRefused(t *testing.T) {
	// The room fits the bed envelope only with a product that ships assembled
	// through a door it cannot pass: a door 700 mm wide rejects the sofas.
	req := testRequest("living_room")
	req.Room.Openings[0].WidthMM = 700
	resp := mustDesign(t, req)
	if len(resp.Proposals) != 0 {
		t.Fatalf("sofas of 850 mm cannot pass a 700 mm door, yet got %d proposals", len(resp.Proposals))
	}
	if len(resp.Diagnostics) == 0 {
		t.Error("no diagnostics")
	}
}

func TestInvalidRequestsAreErrors(t *testing.T) {
	k, src := testKB(t), testSource()
	bad := map[string]func(*Request){
		"no polygon":      func(r *Request) { r.Room.Polygon = nil },
		"not rectilinear": func(r *Request) { r.Room.Polygon = []model.Vec{{X: 0, Z: 0}, {X: 4000, Z: 0}, {X: 0, Z: 3000}} },
		"no purpose":      func(r *Request) { r.Brief.Purpose = "" },
		"zero budget":     func(r *Request) { r.Brief.BudgetKZT = 0 },
		"negative budget": func(r *Request) { r.Brief.BudgetKZT = -5 },
		"unknown purpose": func(r *Request) { r.Brief.Purpose = "garage" },
	}
	for name, mutate := range bad {
		req := testRequest("bedroom")
		mutate(&req)
		if _, err := Design(req, k, src); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestClockwisePolygonIsNormalized(t *testing.T) {
	req := testRequest("bedroom")
	p := req.Room.Polygon
	req.Room.Polygon = []model.Vec{p[3], p[2], p[1], p[0]}
	req.Room.Openings = nil
	if resp := mustDesign(t, req); len(resp.Proposals) == 0 {
		t.Errorf("no proposal for the reversed polygon: %+v", resp.Diagnostics)
	}
}
