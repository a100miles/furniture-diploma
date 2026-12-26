// Command inspect prints what the designer derives for a room and a brief
// before any layout search: the furniture program, the shortlist of each slot
// and its size envelopes. It is a development aid for checking the knowledge
// base and the catalogue against real data.
//
//	go run ./cmd/inspect -catalog ../pipeline/data/mebel_kz.enriched.json -purpose bedroom -w 4000 -l 3500 -budget 900000 -occupants 2
package main

import (
	"flag"
	"fmt"
	"log"
	"strings"

	"github.com/a100miles/furniture-diploma/core/internal/designer/catalog"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/program"
)

func main() {
	path := flag.String("catalog", "../pipeline/data/mebel_kz.enriched.json", "enriched catalogue file")
	purpose := flag.String("purpose", "bedroom", "bedroom | living_room | office")
	w := flag.Int("w", 4000, "room width, mm")
	l := flag.Int("l", 3500, "room length, mm")
	budget := flag.Int("budget", 900000, "budget, KZT")
	occupants := flag.Int("occupants", 2, "number of occupants")
	activities := flag.String("activities", "", "comma-separated activities")
	svgDir := flag.String("svg", "", "when set, run the search and write SVG plans of the best structures here")
	flag.Parse()

	products, err := catalog.LoadProducts(*path)
	if err != nil {
		log.Fatal(err)
	}
	k, err := kb.Default()
	if err != nil {
		log.Fatal(err)
	}
	// A door near the corner of the far wall and a window in the middle of wall 0.
	room := model.Room{Polygon: []model.Vec{{X: 0, Z: 0}, {X: *w, Z: 0}, {X: *w, Z: *l}, {X: 0, Z: *l}}, HeightMM: 2700,
		Openings: []model.Opening{
			{Kind: model.OpeningDoor, Wall: 2, OffsetMM: 600, WidthMM: 900, Opens: "in"},
			{Kind: model.OpeningWindow, Wall: 0, OffsetMM: *w / 2, WidthMM: 1400, SillMM: 850},
		}}
	brief := model.Brief{Purpose: *purpose, Occupants: *occupants, BudgetKZT: *budget}
	if *activities != "" {
		brief.Activities = strings.Split(*activities, ",")
	}
	slots, err := program.Synthesize(k, room, brief)
	if err != nil {
		log.Fatal(err)
	}
	lists, err := catalog.NewFileSource(products).Shortlist(catalog.Request{Room: room, Brief: brief, Slots: slots})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%d products, %s %dx%d mm, budget %d KZT\n", len(products), *purpose, *w, *l, *budget)
	for _, s := range slots {
		cands := lists[s.ID]
		req := " "
		if s.Required {
			req = "*"
		}
		fmt.Printf("\n%s %-24s count %d-%d utility %.2f: %d candidates\n", req, s.ID, s.CountMin, s.CountMax, s.Utility, len(cands))
		for _, e := range catalog.BuildEnvelopes(s, cands, 5) {
			fmt.Printf("    %-28s %-4s %4d x %4d x %4d mm  %2d products  from %7d KZT\n",
				e.ID, e.ShapeKind, e.DimsMM[0], e.DimsMM[1], e.DimsMM[2], len(e.Members), e.MinPriceKZT)
		}
	}
	if *svgDir != "" {
		if err := writeLayouts(*svgDir, k, room, brief, slots, lists, 3); err != nil {
			log.Fatal(err)
		}
	}
}
