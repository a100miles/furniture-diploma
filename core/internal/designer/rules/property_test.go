package rules

import (
	"fmt"
	"math/rand"
	"reflect"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// randomScene builds a crowded random room so that most rules fire often.
func randomScene(rng *rand.Rand) model.ValidationInput {
	poly := []model.Vec{{X: 0, Z: 0}, {X: 6000, Z: 0}, {X: 6000, Z: 5000}, {X: 0, Z: 5000}}
	if rng.Intn(3) == 0 {
		poly = []model.Vec{{X: 0, Z: 0}, {X: 6000, Z: 0}, {X: 6000, Z: 2500}, {X: 3000, Z: 2500}, {X: 3000, Z: 5000}, {X: 0, Z: 5000}}
	}
	rm := model.Room{
		Polygon: poly, HeightMM: 2700,
		Openings: []model.Opening{
			{Kind: model.OpeningDoor, Wall: 0, OffsetMM: 1000 + rng.Intn(3000), WidthMM: 900, Opens: []string{"", "in", "out"}[rng.Intn(3)]},
			{Kind: model.OpeningWindow, Wall: 1, OffsetMM: 1500, WidthMM: 1200, SillMM: 900},
		},
		Obstacles: []model.Obstacle{{ID: "col", Rect: model.Rect{X0: 2000, Z0: 1000, X1: 2300, Z1: 1300}, TopMM: 2700}},
	}
	in := model.ValidationInput{Room: rm}
	sides := []string{"front", "back", "left", "right"}
	for i := 0; i < 7; i++ {
		b := model.Body{
			ID:       fmt.Sprintf("n%d", i),
			Role:     []string{"bed", "desk", "chest", "nightstand"}[rng.Intn(4)],
			DimsMM:   [3]int{2 * (100 + rng.Intn(600)), 2 * (100 + rng.Intn(500)), 400 + rng.Intn(1800)},
			BottomMM: []int{0, 0, 0, 1200}[rng.Intn(4)],
			Pose:     model.Pose{XMM: rng.Intn(6000), ZMM: rng.Intn(5000), RotDeg: 90 * rng.Intn(4)},
			Zones:    []model.Zone{{Side: sides[rng.Intn(4)], DepthMM: 300 + rng.Intn(300), Companions: []string{"nightstand"}}},
			Access:   []model.AccessZone{{Side: sides[rng.Intn(4)], DepthMM: 600}},
		}
		if rng.Intn(3) == 0 {
			b.Pose.RotDeg = rng.Intn(360)
		}
		in.Bodies = append(in.Bodies, b)
	}
	return in
}

func TestValidateIsDeterministicAndOrderIndependent(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for n := 0; n < 200; n++ {
		in := randomScene(rng)
		want := Validate(in)
		if got := Validate(in); !reflect.DeepEqual(got, want) {
			t.Fatalf("scene %d: two runs differ:\n%v\n%v", n, want, got)
		}
		assertSorted(t, want)
		shuffled := in
		shuffled.Bodies = append([]model.Body(nil), in.Bodies...)
		rng.Shuffle(len(shuffled.Bodies), func(i, j int) { shuffled.Bodies[i], shuffled.Bodies[j] = shuffled.Bodies[j], shuffled.Bodies[i] })
		if got := Validate(shuffled); !reflect.DeepEqual(pairs(got), pairs(want)) {
			t.Fatalf("scene %d: body order changes the result:\n%v\n%v", n, pairs(want), pairs(got))
		}
	}
}

func geometryPairs(vs []model.Violation) []string {
	var keep []model.Violation
	for _, v := range vs {
		if v.Rule == model.RuleInsideRoom || v.Rule == model.RuleNoOverlap {
			keep = append(keep, v)
		}
	}
	return pairs(keep)
}

func TestShrinkingNeverAddsInsideOrOverlapViolations(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	violating := 0
	for n := 0; n < 300; n++ {
		in := randomScene(rng)
		before := geometryPairs(Validate(in))
		if len(before) > 0 {
			violating++
		}
		i := rng.Intn(len(in.Bodies))
		shrunk := in
		shrunk.Bodies = append([]model.Body(nil), in.Bodies...)
		b := &shrunk.Bodies[i]
		b.DimsMM[0] = max(2, b.DimsMM[0]-2*rng.Intn(b.DimsMM[0]/2))
		b.DimsMM[1] = max(2, b.DimsMM[1]-2*rng.Intn(b.DimsMM[1]/2))
		if _, unexpected := diff(before, geometryPairs(Validate(shrunk))); len(unexpected) > 0 {
			t.Fatalf("scene %d: shrinking %s added %v (rot %d)", n, b.ID, unexpected, b.Pose.RotDeg)
		}
	}
	if violating < 100 {
		t.Errorf("only %d of 300 scenes had a violation; the property is not exercised", violating)
	}
}
