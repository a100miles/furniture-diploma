package planner

import (
	"errors"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/catalog"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

const catalogue = "../../../../pipeline/data/mebel_kz.enriched.json"

func service(t *testing.T) *Service {
	t.Helper()
	if _, err := os.Stat(catalogue); err != nil {
		t.Skip("catalogue not available")
	}
	products, err := catalog.LoadProducts(catalogue)
	if err != nil {
		t.Fatal(err)
	}
	k, err := kb.Default()
	if err != nil {
		t.Fatal(err)
	}
	return New(k, products)
}

type rect struct{ x0, z0, x1, z1 float64 }

func (a rect) meets(b rect) bool {
	const eps = 1e-6
	return a.x0 < b.x1-eps && b.x0 < a.x1-eps && a.z0 < b.z1-eps && b.z0 < a.z1-eps
}

func floor(x, z, w, d float64, rot int) rect {
	if rot%180 != 0 {
		w, d = d, w
	}
	return rect{x - w/2, z - d/2, x + w/2, z + d/2}
}

// strip is the floor in front of an opening, written from the planner's own
// definition so that it checks the conversion instead of repeating it.
func strip(r Room, s Span, depth float64) rect {
	a, b := s.Offset-s.Width/2, s.Offset+s.Width/2
	switch s.Wall {
	case "back":
		return rect{a, 0, b, depth}
	case "front":
		return rect{a, r.Length - depth, b, r.Length}
	case "left":
		return rect{0, a, depth, b}
	}
	return rect{r.Width - depth, a, r.Width, b}
}

// faces is the planner's rule: 0 faces +z, turns are clockwise from above.
var faces = map[int][2]float64{0: {0, 1}, 90: {-1, 0}, 180: {0, -1}, 270: {1, 0}}

func TestDesignsHoldInThePlannersUnits(t *testing.T) {
	s := service(t)
	for _, wall := range walls {
		room := Room{Width: 5.2, Length: 4.1, Height: 2.7,
			Doors:   []Span{{Wall: wall, Offset: 1.05, Width: .9}},
			Windows: []Span{{Wall: walls[(slices.Index(walls, wall)+1)%4], Offset: 1.7, Width: 1.5, Sill: .8, Clearance: .5}}}
		resp, err := s.Design(Request{Room: room, Purpose: "living_room", BudgetKZT: 800000})
		if err != nil {
			t.Fatal(err)
		}
		if len(resp.Designs) == 0 {
			t.Fatalf("door on the %s wall: no design, %v", wall, resp.Problems)
		}
		for _, d := range resp.Designs {
			total := 0
			var taken []rect
			for _, it := range d.Items {
				total += it.PriceKZT
				f := floor(it.X, it.Z, it.Width, it.Depth, it.Rotation)
				if f.x0 < -1e-6 || f.z0 < -1e-6 || f.x1 > room.Width+1e-6 || f.z1 > room.Length+1e-6 {
					t.Errorf("%s is outside the room: %+v", it.Category, f)
				}
				if f.meets(strip(room, room.Doors[0], .9)) {
					t.Errorf("%s stands in the swing of the %s door", it.Category, wall)
				}
				if it.Height > .8 && f.meets(strip(room, room.Windows[0], .5)) {
					t.Errorf("%s blocks the %s window", it.Category, room.Windows[0].Wall)
				}
				for _, other := range taken {
					if f.meets(other) {
						t.Errorf("%s overlaps another item", it.Category)
					}
				}
				taken = append(taken, f)
				// The front of a sofa looks into the room, not at the wall.
				if it.Category == "sofa" {
					ahead := (room.Width/2-it.X)*faces[it.Rotation][0] + (room.Length/2-it.Z)*faces[it.Rotation][1]
					if ahead <= 0 {
						t.Errorf("the sofa at (%v, %v) with rotation %d looks away from the room", it.X, it.Z, it.Rotation)
					}
				}
				// A wall named in a reason is the one behind the item.
				behind := map[int]string{0: "back", 90: "right", 180: "front", 270: "left"}[it.Rotation]
				for _, r := range it.Reasons {
					for _, name := range walls {
						if strings.Contains(r, name+" wall") && name != behind {
							t.Errorf("%s has its back to the %s wall, but: %s", it.Category, behind, r)
						}
					}
				}
				if !strings.HasPrefix(it.ProductID, "mebel_kz:") || len(it.Reasons) == 0 {
					t.Errorf("incomplete item %+v", it)
				}
			}
			if total != d.TotalKZT || total > 800000 {
				t.Errorf("total %d, items sum to %d", d.TotalKZT, total)
			}
		}
	}
}

func TestExistingFurnitureKeepsItsPlace(t *testing.T) {
	sofa := Placed{Category: "sofa", X: 2.6, Z: .5, Width: 2.2, Depth: 1, Height: .9}
	resp, err := service(t).Design(Request{Room: Room{Width: 5.2, Length: 4.1, Height: 2.7}, Purpose: "living_room",
		BudgetKZT: 800000, Existing: []Placed{sofa}})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Designs) == 0 {
		t.Fatalf("no design: %v", resp.Problems)
	}
	for _, it := range resp.Designs[0].Items {
		if it.Category == "sofa" {
			t.Error("a second sofa was added")
		}
		if floor(it.X, it.Z, it.Width, it.Depth, it.Rotation).meets(floor(sofa.X, sofa.Z, sofa.Width, sofa.Depth, 0)) {
			t.Errorf("%s stands on the sofa", it.Category)
		}
	}
}

func TestTasteLimitsTheProducts(t *testing.T) {
	s := service(t)
	taste := map[string]float64{"mebel_kz:none": 1}
	for i, p := range s.products {
		if i%2 == 0 {
			taste[s.planner[p.ID]] = .5
		}
	}
	resp, err := s.Design(Request{Room: Room{Width: 5, Length: 4, Height: 2.7}, Purpose: "living_room", BudgetKZT: 900000, Taste: taste})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Designs) == 0 {
		t.Fatal("no design")
	}
	for _, d := range resp.Designs {
		for _, it := range d.Items {
			if _, ok := taste[it.ProductID]; !ok {
				t.Errorf("%s was not offered", it.ProductID)
			}
		}
	}
}

func TestRoomConversion(t *testing.T) {
	r, err := convertRoom(Room{Width: 4, Length: 3, Height: 2.7,
		Doors: []Span{{Wall: "front", Offset: 1, Width: .9}, {Wall: "left", Offset: 1, Width: .9}},
		Open:  []Span{{Wall: "right", Offset: 1.5, Width: 2}}})
	if err != nil {
		t.Fatal(err)
	}
	want := []model.Opening{
		{Kind: "door", Opens: "in", Wall: 2, OffsetMM: 3000, WidthMM: 902},
		{Kind: "door", Opens: "in", Wall: 3, OffsetMM: 2000, WidthMM: 902},
		{Kind: "door", Opens: "none", Wall: 1, OffsetMM: 1500, WidthMM: 2002},
	}
	if !slices.Equal(r.Openings, want) {
		t.Errorf("openings %+v, want %+v", r.Openings, want)
	}
}

func TestInvalidRequests(t *testing.T) {
	s := service(t)
	room := Room{Width: 4, Length: 3, Height: 2.7}
	bad := map[string]Request{
		"purpose": {Room: room, Purpose: "garage", BudgetKZT: 1},
		"budget":  {Room: room, Purpose: "office"},
		"room":    {Room: Room{Width: math.NaN(), Length: 3, Height: 2.7}, Purpose: "office", BudgetKZT: 1},
		"wall":    {Room: Room{Width: 4, Length: 3, Height: 2.7, Doors: []Span{{Wall: "north", Offset: 1, Width: .9}}}, Purpose: "office", BudgetKZT: 1},
		"taste":   {Room: room, Purpose: "office", BudgetKZT: 1, Taste: map[string]float64{s.planner[s.products[0].ID]: 2}},
		"item":    {Room: room, Purpose: "office", BudgetKZT: 1, Existing: []Placed{{Category: "desk"}}},
	}
	for name, req := range bad {
		_, err := s.Design(req)
		var input InputError
		if !errors.As(err, &input) {
			t.Errorf("%s: got %v, want an input error", name, err)
		}
	}
}

func TestNameWalls(t *testing.T) {
	if got := nameWalls("TV stand stands in the corner of wall 0 (3.00 m)."); got != "TV stand stands in the corner of back wall (3.00 m)." {
		t.Errorf("got %q", got)
	}
}
