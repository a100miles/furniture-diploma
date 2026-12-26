package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/catalog"
)

const realCatalogue = "../../../../pipeline/data/mebel_kz.enriched.json"

// TestRealCatalogue designs the three example requests against the real
// catalogue. The number of structures refused after assignment is logged.
func TestRealCatalogue(t *testing.T) {
	if _, err := os.Stat(realCatalogue); err != nil {
		t.Skip("real catalogue not available")
	}
	products, err := catalog.LoadProducts(realCatalogue)
	if err != nil {
		t.Fatal(err)
	}
	k := testKB(t)
	for _, name := range []string{"bedroom", "living_room", "office"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("../../../cmd/designer/examples", name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var req Request
			if err := json.Unmarshal(data, &req); err != nil {
				t.Fatal(err)
			}
			resp, err := Design(req, k, catalog.NewFileSource(products))
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%d proposals, stats: structures %d, assigned %d, rejected after assignment %d",
				len(resp.Proposals), resp.Stats.Structures, resp.Stats.Assigned, resp.Stats.RejectedAfterAssignment)
			complete := 0
			for i, p := range resp.Proposals {
				if p.Complete {
					complete++
				}
				if vs := violationsOf(t, k, p, req.Brief.BudgetKZT); len(vs) != 0 {
					t.Errorf("proposal %d has violations %+v", i, vs)
				}
				if p.TotalKZT > req.Brief.BudgetKZT {
					t.Errorf("proposal %d costs %d, budget %d", i, p.TotalKZT, req.Brief.BudgetKZT)
				}
			}
			if complete == 0 {
				t.Fatalf("no complete proposal; diagnostics %+v", resp.Diagnostics)
			}
		})
	}
}
