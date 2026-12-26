package program

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

var update = flag.Bool("update", false, "rewrite the expected slots of the golden files")

// golden is one case under testdata/: the input and the expected slots.
type golden struct {
	Name  string       `json:"name"`
	Room  model.Room   `json:"room"`
	Brief model.Brief  `json:"brief"`
	Slots []model.Slot `json:"slots"`
}

// expectations are the properties each golden case must have, written by hand
// from the knowledge base design and independent of the stored slots.
var expectations = map[string]struct {
	present []string // roles that must have a slot
	absent  []string // roles that must not
}{
	"bedroom_small_single":    {present: []string{"bed", "wardrobe", "nightstand"}, absent: []string{"dresser", "desk", "tv_stand", "armchair", "shelving"}},
	"bedroom_double_work":     {present: []string{"bed", "wardrobe", "nightstand", "desk", "office_chair", "dresser", "armchair"}, absent: []string{"tv_stand"}},
	"bedroom_large_tv":        {present: []string{"bed", "wardrobe", "nightstand", "dresser", "tv_stand", "armchair", "shelving"}, absent: []string{"desk", "office_chair"}},
	"bedroom_require_desk":    {present: []string{"bed", "wardrobe", "desk", "office_chair"}, absent: []string{"tv_stand"}},
	"bedroom_exclude_dresser": {present: []string{"bed", "wardrobe", "nightstand"}, absent: []string{"dresser"}},
	"living_small_tv":         {present: []string{"sofa", "coffee_table", "tv_stand"}, absent: []string{"armchair", "desk", "bed"}},
	"living_large_work":       {present: []string{"sofa", "coffee_table", "tv_stand", "armchair", "shelving", "desk", "office_chair"}, absent: []string{"bed"}},
	"living_exclude_tv":       {present: []string{"sofa", "coffee_table", "armchair"}, absent: []string{"tv_stand"}},
	"living_l_shape":          {present: []string{"sofa", "coffee_table", "tv_stand", "armchair", "shelving"}, absent: []string{"desk"}},
	"office_small":            {present: []string{"desk", "office_chair", "shelving"}, absent: []string{"sofa", "armchair", "dresser"}},
	"office_team_large":       {present: []string{"desk", "office_chair", "shelving", "sofa", "armchair", "dresser"}, absent: []string{"bed"}},
	"office_require_sofa":     {present: []string{"desk", "office_chair", "sofa", "tv_stand"}, absent: []string{"dresser"}},
}

func loadGoldens(t *testing.T) map[string]golden {
	t.Helper()
	paths, err := filepath.Glob("testdata/*.json")
	if err != nil || len(paths) < 9 {
		t.Fatalf("want at least 9 golden files, got %d (%v)", len(paths), err)
	}
	out := map[string]golden{}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var g golden
		if err := json.Unmarshal(raw, &g); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if want := strings.TrimSuffix(filepath.Base(p), ".json"); g.Name != want {
			t.Fatalf("%s: name is %q", p, g.Name)
		}
		out[g.Name] = g
	}
	return out
}

func defaultKB(t *testing.T) *kb.KB {
	t.Helper()
	k, err := kb.Default()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestGolden(t *testing.T) {
	k := defaultKB(t)
	for name, g := range loadGoldens(t) {
		t.Run(name, func(t *testing.T) {
			got, err := Synthesize(k, g.Room, g.Brief)
			if err != nil {
				t.Fatal(err)
			}
			if *update {
				g.Slots = got
				raw, err := json.MarshalIndent(g, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join("testdata", name+".json"), append(raw, '\n'), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			if !reflect.DeepEqual(got, g.Slots) {
				gotJSON, _ := json.MarshalIndent(got, "", "  ")
				wantJSON, _ := json.MarshalIndent(g.Slots, "", "  ")
				t.Errorf("slots differ from the golden file (run with -update to accept)\n got: %s\nwant: %s", gotJSON, wantJSON)
			}
		})
	}
}

func TestProperties(t *testing.T) {
	k := defaultKB(t)
	goldens := loadGoldens(t)
	for name, want := range expectations {
		g, ok := goldens[name]
		if !ok {
			t.Fatalf("expectations for %s have no golden file", name)
		}
		t.Run(name, func(t *testing.T) {
			slots, err := Synthesize(k, g.Room, g.Brief)
			if err != nil {
				t.Fatal(err)
			}
			checkUniversal(t, k, g.Brief, slots)
			roles := roleCounts(slots)
			for _, r := range want.present {
				if roles[r] == 0 {
					t.Errorf("role %s is missing", r)
				}
			}
			for _, r := range want.absent {
				if roles[r] != 0 {
					t.Errorf("role %s must be absent", r)
				}
			}
		})
	}
	for name := range goldens {
		if _, ok := expectations[name]; !ok {
			t.Errorf("golden file %s has no expectations", name)
		}
	}
}

// checkUniversal asserts what holds for every program: ids are unique, counts
// and utilities are sane, required roles of the brief are required, excluded
// roles are absent, no slot allows children's types, and every slot can be
// placed.
func checkUniversal(t *testing.T, k *kb.KB, brief model.Brief, slots []model.Slot) {
	t.Helper()
	ids := map[string]bool{}
	for _, s := range slots {
		if ids[s.ID] {
			t.Errorf("duplicate slot id %s", s.ID)
		}
		ids[s.ID] = true
		if s.CountMin < 0 || s.CountMax < 1 || s.CountMin > s.CountMax || (s.Required && s.CountMin < 1) {
			t.Errorf("%s: bad count [%d, %d], required %v", s.ID, s.CountMin, s.CountMax, s.Required)
		}
		if s.Utility < 0 || s.Utility > 1 {
			t.Errorf("%s: utility %v", s.ID, s.Utility)
		}
		if len(s.Place) == 0 {
			t.Errorf("%s: no place options", s.ID)
		}
		types := s.Types
		if len(types) == 0 {
			types = k.TypesOfRole(s.Role)
		}
		for _, ty := range types {
			if strings.HasSuffix(ty, ".kids") || ty == "bed.bunk" {
				t.Errorf("%s allows the children's type %s", s.ID, ty)
			}
		}
	}
	for _, role := range brief.Exclude {
		if n := roleCounts(slots)[role]; n != 0 {
			t.Errorf("excluded role %s has %d slots", role, n)
		}
	}
	for _, role := range brief.Require {
		found := false
		for _, s := range slots {
			if s.Role == role {
				found = true
				if !s.Required || s.CountMin < 1 {
					t.Errorf("%s: required role %s is not required", s.ID, role)
				}
			}
		}
		if !found {
			t.Errorf("required role %s has no slot", role)
		}
	}
}

func roleCounts(slots []model.Slot) map[string]int {
	out := map[string]int{}
	for _, s := range slots {
		out[s.Role]++
	}
	return out
}

func TestEveryProgramAndDefaultAvoidsKidsTypes(t *testing.T) {
	k := defaultKB(t)
	room := rect(8000, 8000)
	for _, purpose := range k.Purposes() {
		for _, occ := range []int{1, 2, 5} {
			brief := model.Brief{Purpose: purpose, Occupants: occ,
				Activities: []string{"sleep", "work", "tv", "reading", "guests"}, Require: k.Roles()}
			slots, err := Synthesize(k, room, brief)
			if err != nil {
				t.Fatalf("%s, %d occupants: %v", purpose, occ, err)
			}
			checkUniversal(t, k, brief, slots)
		}
	}
}

func TestDeterministic(t *testing.T) {
	k := defaultKB(t)
	for name, g := range loadGoldens(t) {
		first, err := Synthesize(k, g.Room, g.Brief)
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 5; i++ {
			again, _ := Synthesize(k, g.Room, g.Brief)
			if !reflect.DeepEqual(first, again) {
				t.Fatalf("%s: output differs between runs", name)
			}
		}
	}
}

func TestSlotsDoNotShareState(t *testing.T) {
	k := defaultKB(t)
	room := rect(4000, 4000)
	brief := model.Brief{Purpose: "bedroom", Occupants: 2}
	first, _ := Synthesize(k, room, brief)
	first[0].Types[0] = "mutated"
	first[1].Place[0].Sides[0] = "mutated"
	again, _ := Synthesize(k, room, brief)
	if again[0].Types[0] == "mutated" || again[1].Place[0].Sides[0] == "mutated" {
		t.Error("slots share memory with the knowledge base")
	}
}

func TestOccupantsSelectBedAndNightstands(t *testing.T) {
	k := defaultKB(t)
	room := rect(4000, 4000)
	for _, c := range []struct {
		occupants         int
		wantBed           []string
		wantNightstandMax int
	}{
		{0, []string{"bed.single", "bed.double"}, 1}, // occupants default to 1
		{1, []string{"bed.single", "bed.double"}, 1},
		{2, []string{"bed.double"}, 2},
		{4, []string{"bed.double"}, 2},
	} {
		slots, err := Synthesize(k, room, model.Brief{Purpose: "bedroom", Occupants: c.occupants})
		if err != nil {
			t.Fatal(err)
		}
		bed, ns := findRole(slots, "bed"), findRole(slots, "nightstand")
		if !reflect.DeepEqual(bed.Types, c.wantBed) || !bed.Anchor || !bed.Required {
			t.Errorf("%d occupants: bed = %+v", c.occupants, bed)
		}
		if ns.CountMax != c.wantNightstandMax || ns.CountMin != 0 || ns.Required {
			t.Errorf("%d occupants: nightstand = %+v", c.occupants, ns)
		}
	}
}

func TestAreaSelectsArmchairCount(t *testing.T) {
	k := defaultKB(t)
	for _, c := range []struct {
		w, l    int
		wantMax int // 0: no armchair slot
	}{
		{3000, 4000, 0}, // 12 m2: too small
		{4000, 4000, 1}, // 16 m2: the lower bound is inclusive
		{4800, 4900, 1}, // 23.52 m2
		{4800, 5000, 2}, // 24 m2: the upper bound of the small class is exclusive
		{5000, 5000, 2}, // 25 m2
	} {
		slots, err := Synthesize(k, rect(c.w, c.l), model.Brief{Purpose: "living_room"})
		if err != nil {
			t.Fatal(err)
		}
		if got := findRole(slots, "armchair").CountMax; got != c.wantMax {
			t.Errorf("%dx%d: armchair max %d, want %d", c.w, c.l, got, c.wantMax)
		}
	}
}

func TestAreaOfLShapedRoom(t *testing.T) {
	g := loadGoldens(t)["living_l_shape"]
	if got := areaM2(g.Room); got != 20.75 {
		t.Errorf("area = %v, want 20.75", got)
	}
}

func TestRequireBringsCompanion(t *testing.T) {
	k := defaultKB(t)
	slots, err := Synthesize(k, rect(3500, 3500), model.Brief{Purpose: "bedroom", Require: []string{"desk"}})
	if err != nil {
		t.Fatal(err)
	}
	desk, chair := findRole(slots, "desk"), findRole(slots, "office_chair")
	if desk.ID != "work.desk" || !desk.Required || !desk.Anchor || chair.ID != "work.office_chair" || !chair.Required {
		t.Errorf("desk = %+v, chair = %+v", desk, chair)
	}
	if got := slots[len(slots)-2:]; got[0].ID != desk.ID || got[1].ID != chair.ID {
		t.Errorf("added slots must come last, desk before chair: %v", ids(slots))
	}

	slots, err = Synthesize(k, rect(3500, 3500), model.Brief{Purpose: "bedroom", Require: []string{"desk"}, Exclude: []string{"office_chair"}})
	if err != nil {
		t.Fatal(err)
	}
	if findRole(slots, "office_chair").ID != "" {
		t.Error("an excluded chair must not be brought by the desk")
	}
}

func TestRequireTurnsOptionalSlotRequired(t *testing.T) {
	k := defaultKB(t)
	slots, err := Synthesize(k, rect(4000, 4000), model.Brief{Purpose: "bedroom", Occupants: 2, Require: []string{"nightstand"}})
	if err != nil {
		t.Fatal(err)
	}
	if ns := findRole(slots, "nightstand"); !ns.Required || ns.CountMin != 1 || ns.CountMax != 2 || ns.ID != "sleep.nightstand.pair" {
		t.Errorf("nightstand = %+v", ns)
	}
}

func TestPlaceOptionsFollowThePresentRoles(t *testing.T) {
	k := defaultKB(t)
	// No sofa in a bedroom: the armchair can only stand against a wall, and
	// the TV faces the bed.
	slots, err := Synthesize(k, rect(5000, 4400), model.Brief{Purpose: "bedroom", Occupants: 2, Activities: []string{"tv"}})
	if err != nil {
		t.Fatal(err)
	}
	if p := findRole(slots, "armchair").Place; len(p) != 1 || p[0].Kind != model.AttachWall {
		t.Errorf("armchair place = %+v", p)
	}
	tv := findRole(slots, "tv_stand").Place
	if len(tv) != 2 || tv[0].RefRole != "bed" || tv[1].Kind != model.AttachWall {
		t.Errorf("tv_stand place = %+v", tv)
	}
}

func TestOptionalSlotWithoutPlaceIsDropped(t *testing.T) {
	k := defaultKB(t)
	// Without a bed there is nothing to put a nightstand beside.
	slots, err := Synthesize(k, rect(4000, 4000), model.Brief{Purpose: "bedroom", Occupants: 2, Exclude: []string{"bed"}})
	if err != nil {
		t.Fatal(err)
	}
	if findRole(slots, "nightstand").ID != "" {
		t.Error("nightstand must be dropped when the bed is excluded")
	}
	_, err = Synthesize(k, rect(4000, 4000), model.Brief{Purpose: "bedroom", Exclude: []string{"bed"}, Require: []string{"nightstand"}})
	if err == nil || !strings.Contains(err.Error(), "sleep.nightstand") {
		t.Errorf("err = %v", err)
	}
}

func TestErrors(t *testing.T) {
	k := defaultKB(t)
	room := rect(4000, 4000)
	for _, c := range []struct {
		name  string
		brief model.Brief
		want  string
	}{
		{"unknown purpose", model.Brief{Purpose: "kitchen"}, `unknown purpose "kitchen"`},
		{"empty purpose", model.Brief{}, "unknown purpose"},
		{"require and exclude", model.Brief{Purpose: "bedroom", Require: []string{"desk"}, Exclude: []string{"desk"}}, "both required and excluded"},
		{"unknown required role", model.Brief{Purpose: "bedroom", Require: []string{"piano"}}, `unknown role "piano"`},
		{"unknown excluded role", model.Brief{Purpose: "bedroom", Exclude: []string{"piano"}}, `unknown role "piano"`},
	} {
		if _, err := Synthesize(k, room, c.brief); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
}

func rect(w, l int) model.Room {
	return model.Room{Polygon: []model.Vec{{X: 0, Z: 0}, {X: w, Z: 0}, {X: w, Z: l}, {X: 0, Z: l}}, HeightMM: 2700}
}

func findRole(slots []model.Slot, role string) model.Slot {
	for _, s := range slots {
		if s.Role == role {
			return s
		}
	}
	return model.Slot{}
}

func ids(slots []model.Slot) []string {
	out := make([]string, len(slots))
	for i, s := range slots {
		out[i] = s.ID
	}
	return out
}

func TestLimitCapsOptionalItemsButKeepsRequiredOnes(t *testing.T) {
	brief := model.Brief{Purpose: "living_room", Occupants: 2, Limit: map[string]int{"shelving": 1, "sofa": 0}}
	slots, err := Synthesize(defaultKB(t), rect(4000, 5000), brief)
	if err != nil {
		t.Fatal(err)
	}
	if got := findRole(slots, "shelving").CountMax; got != 1 {
		t.Errorf("shelving count_max = %d, want 1", got)
	}
	if got := findRole(slots, "sofa"); got.CountMin != 1 || got.CountMax != 1 {
		t.Errorf("sofa count = [%d, %d], want the required [1, 1]", got.CountMin, got.CountMax)
	}
}
