package rules

import (
	"fmt"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// benchScene is a furnished 6000 x 5000 room with 15 bodies, two openings,
// use zones and access zones; it is valid except for what the layout implies.
func benchScene() model.ValidationInput {
	rm := model.Room{
		Polygon:  []model.Vec{{X: 0, Z: 0}, {X: 6000, Z: 0}, {X: 6000, Z: 5000}, {X: 0, Z: 5000}},
		HeightMM: 2700,
		Openings: []model.Opening{
			{Kind: model.OpeningDoor, Wall: 2, OffsetMM: 1000, WidthMM: 900, Opens: "in"},
			{Kind: model.OpeningWindow, Wall: 0, OffsetMM: 3000, WidthMM: 1600, SillMM: 900},
		},
		Obstacles: []model.Obstacle{{ID: "col", Rect: model.Rect{X0: 5700, Z0: 2400, X1: 6000, Z1: 2700}, TopMM: 2700}},
	}
	in := model.ValidationInput{Room: rm}
	add := func(role string, w, d, h, x, z, rot int) {
		in.Bodies = append(in.Bodies, model.Body{
			ID: fmt.Sprintf("n%d", len(in.Bodies)), Role: role, DimsMM: [3]int{w, d, h}, Pose: model.Pose{XMM: x, ZMM: z, RotDeg: rot},
			Zones:  []model.Zone{{Side: "front", DepthMM: 500}, {Side: "left", DepthMM: 300, Companions: []string{"nightstand"}}},
			Access: []model.AccessZone{{Side: "front", DepthMM: 600}},
		})
	}
	add("bed", 1600, 2000, 600, 1000, 1000, 0)
	add("nightstand", 500, 400, 500, 1950, 200, 0)
	add("nightstand", 500, 400, 500, 50+0, 200, 0)
	add("wardrobe", 1800, 600, 2200, 3300, 300, 0)
	add("desk", 1400, 700, 750, 5200, 350, 0)
	add("chair", 500, 500, 900, 5200, 1000, 180)
	add("sofa", 2200, 900, 850, 3000, 2600, 180)
	add("table", 1200, 600, 400, 3000, 3300, 0)
	add("tv", 1400, 400, 500, 3000, 4800, 0)
	add("shelf", 1000, 300, 1800, 5850, 4000, 90)
	add("shelf", 1000, 300, 1800, 5850, 3000, 90)
	add("armchair", 900, 900, 800, 4800, 3600, 270)
	add("lamp", 400, 400, 1500, 4300, 4600, 0)
	add("plant", 400, 400, 1200, 400, 4600, 0)
	add("rug", 2000, 1400, 20, 3000, 3200, 0)
	return in
}

func BenchmarkValidate15Bodies(b *testing.B) {
	in := benchScene()
	if n := len(in.Bodies); n != 15 {
		b.Fatalf("scene has %d bodies", n)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Validate(in)
	}
}

func TestBenchSceneRuns(t *testing.T) {
	assertSorted(t, Validate(benchScene()))
}
