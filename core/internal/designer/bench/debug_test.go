package bench

import (
	"fmt"
	"os"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/catalog"
	"github.com/a100miles/furniture-diploma/core/internal/designer/engine"
)

func TestDebugCase(t *testing.T) {
	roomID, level := os.Getenv("DBG_ROOM"), os.Getenv("DBG_LEVEL")
	if roomID == "" {
		t.Skip()
	}
	f, _ := LoadRooms(roomsFile)
	products, _ := catalog.LoadProducts("../../../../pipeline/data/mebel_kz.enriched.json")
	env := NewEnv(testKB(t), products)
	cases, _ := env.Cases(f.Rooms)
	for _, c := range cases {
		if c.Room.ID != roomID || c.Level.Name != level {
			continue
		}
		fmt.Printf("case %s level %s budget %d cmin %d packed %d\n", c.Room.ID, level, c.Budget, c.CMin, c.Packed)
		slots, lists, _ := env.shortlist(c.Room.Room, c.Request().Brief)
		for _, s := range slots {
			fmt.Printf(" slot %s req=%v util=%.2f min=%d max=%d  cands=%d\n", s.ID, s.Required, s.Utility, s.CountMin, s.CountMax, len(lists[s.ID]))
		}
		es := entries(slots, lists)
		for _, m := range []Method{SeqQuality, SeqCheapest} {
			var b Bundle
			if m == SeqQuality {
				b = qualityBundle(es, c.Budget)
			} else {
				b = cheapestBundle(es, c.Budget)
			}
			fmt.Printf(" %s bundle total=%d feasible=%v dropped=%v\n", m, b.TotalKZT, b.Feasible, b.Dropped)
			for id, p := range b.Pick {
				fmt.Printf("    %s: %s %v %d\n", id, p.Product.Type, p.Product.DimsMM, p.Product.PriceKZT)
			}
		}
		for _, s := range slots {
			if s.Required || s.Role == "tv_stand" {
				envs := catalog.BuildEnvelopes(s, lists[s.ID], 5)
				for _, e := range envs {
					fmt.Printf(" env %s %v min=%d members=%d types=%v\n", s.ID, e.DimsMM, e.MinPriceKZT, len(e.Members), e.Types)
					for _, mi := range e.Members {
						if s.Role == "tv_stand" {
							pp := lists[s.ID][mi].Product
							fmt.Printf("      member %s %v b=%d %d\n", pp.Type, pp.DimsMM, pp.BottomMM, pp.PriceKZT)
						}
					}
				}
			}
		}
		out, err := env.Design(Joint, c)
		fmt.Println("joint err", err, "props", len(out.Resp.Proposals), out.Resp.Stats, out.Resp.Diagnostics)
		_ = engine.Distance
	}
}
