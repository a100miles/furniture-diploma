package rules

import (
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

func rectRoom(w, l int, openings ...model.Opening) model.Room {
	return model.Room{
		Polygon:  []model.Vec{{X: 0, Z: 0}, {X: w, Z: 0}, {X: w, Z: l}, {X: 0, Z: l}},
		HeightMM: 2700, Openings: openings,
	}
}

func box(id string, w, d, x, z int) model.Body {
	return model.Body{ID: id, Role: id, DimsMM: [3]int{w, d, 700}, Pose: model.Pose{XMM: x, ZMM: z}}
}

func TestEmptyRoomIsValid(t *testing.T) {
	if got := Validate(model.ValidationInput{Room: rectRoom(4000, 3500)}); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestBudgetReportsTotalAndLimit(t *testing.T) {
	limit := 400000
	in := model.ValidationInput{Room: rectRoom(4000, 3500), BudgetKZT: &limit,
		Bodies: []model.Body{{ID: "a", DimsMM: [3]int{800, 400, 500}, Pose: model.Pose{XMM: 1000, ZMM: 1000}, PriceKZT: 300000}, {ID: "b", DimsMM: [3]int{800, 400, 500}, Pose: model.Pose{XMM: 3000, ZMM: 1000}, PriceKZT: 200000}}}
	got := Validate(in)
	if len(got) != 1 || got[0].Rule != "H7" || len(got[0].Nodes) != 0 || *got[0].MeasuredMM != 500000 || *got[0].RequiredMM != 400000 {
		t.Errorf("got %+v", got)
	}
}

// Malformed input must be skipped, never panic.
func TestMalformedInput(t *testing.T) {
	zone := func(side string, depth int) model.Body {
		b := box("b", 1000, 500, 2000, 1000)
		b.Zones = []model.Zone{{Side: side, DepthMM: depth}}
		b.Access = []model.AccessZone{{Side: side, DepthMM: depth}}
		return b
	}
	cases := []struct {
		name string
		in   model.ValidationInput
		want []string
	}{
		{"unknown zone side", model.ValidationInput{Room: rectRoom(4000, 3500, model.Opening{Kind: "door", Wall: 0, OffsetMM: 2000, WidthMM: 900, Opens: "out"}),
			Bodies: []model.Body{zone("top", 500)}}, nil},
		{"non-positive zone depth", model.ValidationInput{Room: rectRoom(4000, 3500), Bodies: []model.Body{zone("front", -20)}}, nil},
		{"door on a missing wall", model.ValidationInput{Room: rectRoom(4000, 3500, model.Opening{Kind: "door", Wall: 9, OffsetMM: 2000, WidthMM: 900}),
			Bodies: []model.Body{box("b", 1000, 500, 2000, 250)}}, nil},
		{"window on a negative wall", model.ValidationInput{Room: rectRoom(4000, 3500, model.Opening{Kind: "window", Wall: -1, OffsetMM: 2000, WidthMM: 900}),
			Bodies: []model.Body{box("b", 1000, 500, 2000, 250)}}, nil},
		{"unknown opening kind", model.ValidationInput{Room: rectRoom(4000, 3500, model.Opening{Kind: "arch", Wall: 0, OffsetMM: 2000, WidthMM: 900}),
			Bodies: []model.Body{box("b", 1000, 500, 2000, 250)}}, nil},
		{"zero-size body", model.ValidationInput{Room: rectRoom(4000, 3500), Bodies: []model.Body{box("a", 0, 0, 2000, 1000), box("b", 1000, 500, 2000, 1000)}}, nil},
		{"empty polygon", model.ValidationInput{Bodies: []model.Body{box("b", 1000, 500, 2000, 1000)}}, []string{"H1 [b]", "H6 []"}},
		{"two-vertex polygon", model.ValidationInput{Room: model.Room{Polygon: []model.Vec{{X: 0, Z: 0}, {X: 100, Z: 0}}}}, []string{"H6 []"}},
		{"negative grid", model.ValidationInput{Room: rectRoom(4000, 3500, model.Opening{Kind: "door", Wall: 0, OffsetMM: 2000, WidthMM: 900, Opens: "out"}),
			Config: model.ValidatorConfig{GridMM: -50}, Bodies: []model.Body{zone("front", 600)}}, []string{"H6 []"}},
		{"huge room", model.ValidationInput{Room: rectRoom(2_000_000, 2_000_000, model.Opening{Kind: "door", Wall: 0, OffsetMM: 2000, WidthMM: 900, Opens: "out"})}, []string{"H6 []"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := pairs(Validate(c.in))
			if missing, unexpected := diff(c.want, got); len(missing) > 0 || len(unexpected) > 0 {
				t.Errorf("missing %v, unexpected %v", missing, unexpected)
			}
		})
	}
}

func TestMalformedDetails(t *testing.T) {
	in := model.ValidationInput{Room: rectRoom(2_000_000, 2_000_000, model.Opening{Kind: "door", Wall: 0, OffsetMM: 2000, WidthMM: 900})}
	if got := Validate(in); len(got) != 1 || got[0].Detail != "grid_too_large" {
		t.Errorf("got %+v", got)
	}
	in = model.ValidationInput{Room: model.Room{}}
	if got := Validate(in); len(got) != 1 || got[0].Detail != "unsupported_room" {
		t.Errorf("got %+v", got)
	}
}

func TestDuplicateObstacleIDsReportOnce(t *testing.T) {
	rm := rectRoom(4000, 3500)
	rm.Obstacles = []model.Obstacle{
		{ID: "o", Rect: model.Rect{X0: 900, Z0: 900, X1: 1100, Z1: 1100}, TopMM: 2700},
		{ID: "o", Rect: model.Rect{X0: 950, Z0: 950, X1: 1050, Z1: 1050}, TopMM: 2700},
	}
	got := Validate(model.ValidationInput{Room: rm, Bodies: []model.Body{box("b", 400, 400, 1000, 1000)}})
	if len(got) != 1 {
		t.Errorf("got %+v", got)
	}
}
