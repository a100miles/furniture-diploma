package bench

import "testing"

func TestLevelBudgetRoundsUpToThousands(t *testing.T) {
	// 177 470 times 1, 1.25, 1.5 and 2.5, rounded up to 1 000 KZT.
	want := []int{178000, 222000, 267000, 444000}
	for i, l := range Levels {
		if got := l.Budget(177470); got != want[i] {
			t.Errorf("level %s: budget %d, want %d", l.Name, got, want[i])
		}
	}
	if got := Levels[0].Budget(180000); got != 180000 {
		t.Errorf("a multiple of 1 000 stays as it is, got %d", got)
	}
	if got := Levels[1].Budget(200000); got != 250000 {
		t.Errorf("1.25 x 200 000 = %d", got)
	}
	for i, l := range Levels {
		if l.Multiple() != []float64{1, 1.25, 1.5, 2.5}[i] {
			t.Errorf("level %s has multiple %v", l.Name, l.Multiple())
		}
	}
}

func TestCheapestSetIsTheSumOfTheCheapestRequiredProducts(t *testing.T) {
	env := testEnv(t)
	rs := RoomSpec{ID: "r", Group: GroupBedroom, Room: rectRoom(4200, 3600), Brief: Brief{Purpose: "bedroom", Occupants: 1, Activities: []string{"sleep", "work"}}}
	set, err := env.CheapestSet(rs)
	if err != nil {
		t.Fatal(err)
	}
	// Required slots of a bedroom for one occupant: the bed (cheapest 90 000) and
	// one wardrobe (cheapest 150 000). The desk is optional and does not count.
	if set.KZT != 240000 || set.PackedKZT != 240000 || len(set.Uncovered) != 0 {
		t.Errorf("cheapest set = %+v, want 240 000 KZT", set)
	}
}

func TestCheapestSetRoundsEverySlotUp(t *testing.T) {
	env := testEnv(t, product("bed.single", "Bed 91", 1000, 2000, 900, 80500), product("wardrobe.hinged", "Wardrobe 99", 1000, 550, 2200, 100200))
	rs := RoomSpec{ID: "r", Group: GroupBedroom, Room: rectRoom(4200, 3600), Brief: Brief{Purpose: "bedroom", Occupants: 1}}
	set, err := env.CheapestSet(rs)
	if err != nil {
		t.Fatal(err)
	}
	if set.KZT != 180700 || set.PackedKZT != 182000 {
		t.Errorf("cheapest set = %+v, want 180 700 and 182 000 (81 000 + 101 000)", set)
	}
}

func TestCheapestSetReportsRequiredSlotsWithoutProducts(t *testing.T) {
	env := NewEnv(testKB(t), testProducts()[:3]) // beds only
	rs := RoomSpec{ID: "r", Group: GroupBedroom, Room: rectRoom(4200, 3600), Brief: Brief{Purpose: "bedroom", Occupants: 1}}
	set, err := env.CheapestSet(rs)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Uncovered) != 1 || set.Uncovered[0] != "storage.wardrobe" || set.KZT != 90000 {
		t.Errorf("cheapest set = %+v", set)
	}
}

func TestCasesAreInCanonicalOrder(t *testing.T) {
	env := testEnv(t)
	rooms := []RoomSpec{
		{ID: "a", Group: GroupBedroom, Room: rectRoom(4200, 3600), Brief: Brief{Purpose: "bedroom", Occupants: 1}},
		{ID: "b", Group: GroupOffice, Room: rectRoom(4200, 3200), Brief: Brief{Purpose: "office", Occupants: 1, Activities: []string{"work"}}},
	}
	cases, err := env.Cases(rooms)
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 8 || cases[0].Room.ID != "a" || cases[3].Level.Name != "2.5" || cases[4].Room.ID != "b" {
		t.Fatalf("unexpected order: %d cases", len(cases))
	}
	for _, c := range cases {
		if c.Budget != c.Level.Budget(c.CMin) || c.CMin == 0 {
			t.Errorf("%s %s: budget %d for cmin %d", c.Room.ID, c.Level.Name, c.Budget, c.CMin)
		}
	}
}
