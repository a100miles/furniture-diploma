package solve

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/rules"
	"github.com/a100miles/furniture-diploma/core/internal/designer/scene"
)

func lShapedRoom() model.Room {
	return model.Room{
		Polygon:  []model.Vec{{X: 0, Z: 0}, {X: 5000, Z: 0}, {X: 5000, Z: 2500}, {X: 2800, Z: 2500}, {X: 2800, Z: 4500}, {X: 0, Z: 4500}},
		HeightMM: 2700,
		Openings: []model.Opening{door(4, 1000, 900), window(0, 2500, 1600, 850), window(1, 1200, 1000, 1200)},
	}
}

// uShapedRoom has a 2000 mm wide notch open to the bottom wall.
func uShapedRoom() model.Room {
	return model.Room{
		Polygon: []model.Vec{{X: 0, Z: 0}, {X: 5000, Z: 0}, {X: 5000, Z: 4000}, {X: 3500, Z: 4000}, {X: 3500, Z: 1500},
			{X: 1500, Z: 1500}, {X: 1500, Z: 4000}, {X: 0, Z: 4000}},
		HeightMM: 2700,
		Openings: []model.Opening{door(0, 4300, 900), window(7, 2000, 1200, 900)},
	}
}

func obstacleRoom() model.Room {
	r := rectRoom(5200, 4200)
	r.Openings = []model.Opening{door(2, 700, 900), {Kind: model.OpeningDoor, Wall: 1, OffsetMM: 2000, WidthMM: 800, Opens: "out"}, window(0, 2600, 1800, 800)}
	r.Obstacles = []model.Obstacle{
		{ID: "column", Rect: model.Rect{X0: 2400, Z0: 1800, X1: 2800, Z1: 2200}, BottomMM: 0, TopMM: 2700},
		{ID: "shelf", Rect: model.Rect{X0: 4800, Z0: 300, X1: 5200, Z1: 1300}, BottomMM: 2100, TopMM: 2500},
	}
	return r
}

// localAgreesWithValidator is the central consistency check of the hot path:
// for a long random walk of candidates, a candidate passes the local checks
// exactly when the validator reports no H1 to H5 violation for the partial
// graph with it. A local check that is too weak wastes work (the validator
// rejects the leaf), one that is too strict loses solutions.
func localAgreesWithValidator(t *testing.T, in Input, seed int64, steps int) (valid, invalid int) {
	t.Helper()
	p, err := newProblem(in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewSource(seed))
	var items []*item
	for step := 0; step < steps; step++ {
		si := rng.Intn(len(p.slots))
		info := &p.slots[si]
		if len(info.envs) == 0 {
			continue
		}
		ei := rng.Intn(len(info.envs))
		e := &info.envs[ei]
		props := p.proposals(items, info.slot, e)
		if len(props) == 0 {
			continue
		}
		pr := props[rng.Intn(len(props))]
		n := model.Node{ID: fmt.Sprintf("%s/%d", info.slot.ID, step), Slot: info.slot.ID, Role: info.slot.Role, Envelope: e.env.ID,
			Types: e.env.Types, DimsMM: e.env.DimsMM, Attach: pr.att}
		var ref *model.Node
		if pr.ref != nil {
			ref = &pr.ref.node
		}
		pose, err := poseOfForTest(p, n, ref)
		if err != nil {
			continue
		}
		n.Pose = pose
		b, local := p.locallyValid(items, &n, &e.profile)

		g := p.graphOf(append(slices.Clone(items), &item{node: n}))
		vin, err := scene.Input(g, in.KB, p.opt.Validator)
		if err != nil {
			t.Fatal(err)
		}
		var hard []model.Violation
		for _, v := range rules.Validate(vin) {
			if v.Rule != model.RuleCirculation {
				hard = append(hard, v)
			}
		}
		if local != (len(hard) == 0) {
			t.Fatalf("seed %d step %d: %s %+v pose %+v: local=%v but the validator says %+v", seed, step, n.ID, n.Attach, n.Pose, local, hard)
		}
		if local {
			valid++
			items = append(items, &item{node: n, slot: si, inst: step, envIdx: ei, body: b})
		} else {
			invalid++
		}
	}
	return valid, invalid
}

func TestLocalValidityMatchesValidator(t *testing.T) {
	products := syntheticProducts()
	cases := []struct {
		name  string
		room  model.Room
		brief model.Brief
	}{
		{"bedroom", bedroomRoom(), model.Brief{Purpose: "bedroom", Occupants: 2, Activities: []string{"work", "tv"}}},
		{"living room with obstacles", obstacleRoom(), model.Brief{Purpose: "living_room", Occupants: 3, Activities: []string{"work"}}},
		{"L-shaped living room", lShapedRoom(), model.Brief{Purpose: "living_room", Occupants: 3, Activities: []string{"work"}}},
		{"L-shaped bedroom for one", lShapedRoom(), model.Brief{Purpose: "bedroom", Occupants: 1, Activities: []string{"work", "tv"}}},
		{"U-shaped living room", uShapedRoom(), model.Brief{Purpose: "living_room", Occupants: 3, Activities: []string{"work"}}},
		{"office", obstacleRoom(), model.Brief{Purpose: "office", Occupants: 2}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := realisticInput(t, products, c.room, c.brief)
			total, rejected := 0, 0
			for seed := int64(1); seed <= 4; seed++ {
				v, r := localAgreesWithValidator(t, in, seed, 400)
				total += v
				rejected += r
			}
			if total < 20 || rejected < 20 {
				t.Errorf("the walk is not informative: %d accepted, %d rejected", total, rejected)
			}
		})
	}
}

// singleBedProblem has a single bed (one free side is enough: any_of) at the
// top wall of a 4000 x 3500 room, and a small cabinet to try beside it.
func singleBedProblem(t testing.TB) (*problem, []*item, *envInfo) {
	in := bedroomInput(t, rectRoom(4000, 3500))
	in.Slots = in.Slots[:1]
	in.Envelopes["sleep.bed.pair"] = []model.Envelope{mkEnv("sleep.bed.pair", 0, 900, 2000, 900, 60000, "bed.single")}
	in.Slots = append(in.Slots, mkSlot(t, in.KB, slotSpec{"storage.dresser", "dresser", "storage", false, false, 0.4, 0, 3}))
	in.Envelopes["storage.dresser"] = []model.Envelope{mkEnv("storage.dresser", 0, 400, 300, 800, 20000, "dresser")}
	p := mustProblem(t, in, Options{})
	return p, []*item{freeItem(t, p, 0, 2000, 1000, 0)}, &p.slots[1].envs[0]
}

func cabinet(p *problem, e *envInfo, x, z int) model.Node {
	return model.Node{ID: "storage.dresser/9", Slot: "storage.dresser", Role: "dresser", Envelope: e.env.ID, Types: e.env.Types,
		DimsMM: e.env.DimsMM, Attach: model.Attachment{Kind: model.AttachFree, XMM: x, ZMM: z}, Pose: model.Pose{XMM: x, ZMM: z}}
}

func TestAnyOfGroupOfAPlacedBodyNeedsOneFreeZone(t *testing.T) {
	p, items, dresser := singleBedProblem(t)
	// The bed covers x 1550..2450, its side zones are 1050..1550 and 2450..2950.
	left := cabinet(p, dresser, 1300, 150)
	right := cabinet(p, dresser, 2700, 150)
	if _, ok := p.locallyValid(items, &left, &dresser.profile); !ok {
		t.Fatal("one blocked side leaves the other free: the group holds")
	}
	b, _ := p.locallyValid(items, &left, &dresser.profile)
	items = append(items, &item{node: left, slot: 1, inst: 0, body: b})
	if _, ok := p.locallyValid(items, &right, &dresser.profile); ok {
		t.Error("with both side zones blocked the bed's any_of group fails")
	}
	// The same cabinet is fine once the first one is gone.
	if _, ok := p.locallyValid(items[:1], &right, &dresser.profile); !ok {
		t.Error("a single blocker on the right is allowed")
	}
}

func TestEqualUtilityIsBrokenByNodeID(t *testing.T) {
	p, items, _ := singleBedProblem(t)
	a := &item{node: model.Node{ID: "storage.dresser/0"}, slot: 1}
	b := &item{node: model.Node{ID: "storage.dresser/1"}, slot: 1, inst: 1}
	if !p.worse(a, b) || p.worse(b, a) {
		t.Error("with equal utility the smaller id is given up first")
	}
	if !p.worse(a, items[0]) {
		t.Error("the dresser (0.4) is worth less than the bed (1.0)")
	}
}
