package bench

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// roomsFile is the committed rooms file, relative to this package.
const roomsFile = "../../../../spec/benchmark/rooms.json"

// roleOfType is the role of every type of the synthetic catalogue.
var roleOfType = map[string]string{
	"bed.double": "bed", "bed.single": "bed", "nightstand.floor": "nightstand",
	"wardrobe.hinged": "wardrobe", "wardrobe.sliding": "wardrobe", "dresser": "dresser",
	"desk.standard": "desk", "office_chair": "office_chair", "tv_stand.floor": "tv_stand",
	"sofa.straight": "sofa", "coffee_table": "coffee_table", "armchair": "armchair",
	"shelving.open": "shelving", "cabinet.display": "shelving",
}

// product builds a catalogue entry; every product is its own family.
func product(typ, name string, w, d, h, price int) model.Product {
	id := fmt.Sprintf("test-%s-%d", typ, price)
	return model.Product{
		ID: id, Store: "test", ExternalID: id, Name: name, Category: "furniture", SourceCategory: "furniture",
		Type: typ, Role: roleOfType[typ], DimsMM: [3]int{w, d, h}, PriceKZT: price, ColorHex: "#d8c8b0",
		FamilyID: id, Shape: model.Shape{Kind: model.ShapeRect},
	}
}

// testProducts is a small catalogue with every role of the three programs.
func testProducts() []model.Product {
	return []model.Product{
		product("bed.double", "Bed 140", 1600, 2100, 1000, 180000),
		product("bed.double", "Bed 160", 1800, 2100, 1000, 250000),
		product("bed.single", "Bed 90", 1000, 2000, 900, 90000),
		product("nightstand.floor", "Nightstand S", 450, 400, 500, 25000),
		product("nightstand.floor", "Nightstand L", 500, 400, 550, 35000),
		product("wardrobe.hinged", "Wardrobe 100", 1000, 550, 2200, 150000),
		product("wardrobe.hinged", "Wardrobe 160", 1600, 600, 2200, 230000),
		product("wardrobe.sliding", "Wardrobe 180", 1800, 600, 2300, 260000),
		product("dresser", "Dresser", 1000, 450, 850, 90000),
		product("desk.standard", "Desk 120", 1200, 600, 750, 70000),
		product("desk.standard", "Desk 140", 1400, 700, 750, 95000),
		product("office_chair", "Chair", 550, 550, 900, 40000),
		product("office_chair", "Chair boss", 600, 600, 950, 60000),
		product("tv_stand.floor", "TV 140", 1400, 400, 500, 60000),
		product("tv_stand.floor", "TV 180", 1800, 400, 550, 85000),
		product("sofa.straight", "Sofa 200", 2000, 900, 850, 220000),
		product("sofa.straight", "Sofa 220", 2200, 950, 850, 300000),
		product("coffee_table", "Coffee table", 1000, 600, 450, 40000),
		product("armchair", "Armchair", 800, 800, 850, 90000),
		product("shelving.open", "Shelf", 800, 350, 1800, 45000),
		product("cabinet.display", "Display case", 900, 400, 1900, 80000),
	}
}

func testKB(t testing.TB) *kb.KB {
	t.Helper()
	k, err := kb.Default()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// testEnv is an environment over the synthetic catalogue plus extra products.
func testEnv(t testing.TB, extra ...model.Product) *Env {
	t.Helper()
	return NewEnv(testKB(t), append(testProducts(), extra...))
}

// rectRoom is a rectangle with an inward door on wall 2 and a window on wall 0.
func rectRoom(w, l int) model.Room {
	return model.Room{
		Polygon:  rectangle(w, l),
		HeightMM: 2700,
		Openings: []model.Opening{
			{Kind: model.OpeningDoor, Wall: 2, OffsetMM: 600, WidthMM: 900, Opens: "in"},
			{Kind: model.OpeningWindow, Wall: 0, OffsetMM: w / 2, WidthMM: 1400, SillMM: 850},
		},
	}
}

// testCase is a case of a room and brief at a budget.
func testCase(room model.Room, brief Brief, budget int) Case {
	return Case{
		Room:   RoomSpec{ID: "test-room", Group: GroupBedroom, Room: room, Brief: brief},
		Level:  Levels[2],
		Budget: budget,
	}
}

// writeCatalogue writes the synthetic catalogue as an enriched catalogue file.
func writeCatalogue(t testing.TB, dir string) string {
	t.Helper()
	data, err := json.Marshal(testProducts())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "catalogue.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
