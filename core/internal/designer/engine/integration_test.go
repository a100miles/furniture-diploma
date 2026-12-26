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

// TestRealCatalogueRegressions runs requests that once ended in an error or in
// no proposal although a complete, affordable layout exists.
func TestRealCatalogueRegressions(t *testing.T) {
	if _, err := os.Stat(realCatalogue); err != nil {
		t.Skip("real catalogue not available")
	}
	products, err := catalog.LoadProducts(realCatalogue)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../../../spec/benchmark/rooms.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Rooms []struct {
			ID string `json:"id"`
			Request
		} `json:"rooms"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	rooms := map[string]Request{}
	for _, r := range file.Rooms {
		rooms[r.ID] = r.Request
	}
	k := testKB(t)
	for _, tc := range []struct {
		name, room string
		budget     int
	}{
		{"tv stand slides past the wall end", "L-living-1", 299000},
		{"cheapest member is narrow", "bedroom-05", 444000},
		{"coarse envelopes too large for the room", "tiny-living-1", 299000},
		{"budget only just covers the set", "bedroom-05", 178000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, ok := rooms[tc.room]
			if !ok {
				t.Fatalf("no room %q", tc.room)
			}
			req.Brief.BudgetKZT = tc.budget
			resp, err := Design(req, k, catalog.NewFileSource(products))
			if err != nil {
				t.Fatal(err)
			}
			if len(resp.Proposals) == 0 || !resp.Proposals[0].Complete {
				t.Fatalf("no complete proposal; diagnostics %+v", resp.Diagnostics)
			}
			for i, p := range resp.Proposals {
				if vs := violationsOf(t, k, p, tc.budget); len(vs) != 0 {
					t.Errorf("proposal %d has violations %+v", i, vs)
				}
			}
		})
	}
}
