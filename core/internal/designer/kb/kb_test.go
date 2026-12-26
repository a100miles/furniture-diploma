package kb

import (
	"encoding/json"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

func TestDefaultLoads(t *testing.T) {
	k, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	if got := k.Purposes(); strings.Join(got, ",") != "bedroom,living_room,office" {
		t.Errorf("purposes = %v", got)
	}
	if role, ok := k.RoleOf("bed.double"); !ok || role != "bed" {
		t.Errorf("RoleOf(bed.double) = %q, %v", role, ok)
	}
	if _, ok := k.RoleOf("sofa.module"); ok {
		t.Error("sofa.module has no role")
	}
	if _, ok := k.Profile("sofa.module"); ok {
		t.Error("sofa.module has no profile")
	}
	for _, c := range []string{"walkway", "window_zone", "sofa_table_gap", "tv_viewing_distance", "conversation_distance"} {
		if _, ok := k.Ergonomic(c); !ok {
			t.Errorf("missing ergonomic constant %s", c)
		}
	}
	if len(k.Relations()) == 0 {
		t.Error("no relations")
	}
}

func TestProfilesFollowTheBrief(t *testing.T) {
	k, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	double, _ := k.Profile("bed.double")
	if double.Wall != WallRequired || len(double.Zones) != 2 || double.ShipsAssembled {
		t.Errorf("bed.double = %+v", double)
	}
	for _, z := range double.Zones {
		if z.DepthMM != 500 || z.AnyOf != "" || len(z.Companions) != 1 || z.Companions[0] != "nightstand" {
			t.Errorf("bed.double zone = %+v", z)
		}
	}
	single, _ := k.Profile("bed.single")
	if single.Zones[0].AnyOf != "side" || single.Zones[1].AnyOf != "side" {
		t.Errorf("bed.single zones must share the any_of key side: %+v", single.Zones)
	}
	sofa, _ := k.Profile("sofa.corner")
	if sofa.Wall != WallPreferred || !sofa.ShipsAssembled || sofa.Zones[0].Companions[0] != "coffee_table" {
		t.Errorf("sofa.corner = %+v", sofa)
	}
	chair, _ := k.Profile("office_chair")
	if len(chair.Zones) != 0 || len(chair.Access) != 0 {
		t.Errorf("office_chair must have no zones and no access: %+v", chair)
	}
	dresser, _ := k.Profile("dresser")
	if dresser.Zones[0].DepthMM != 700 {
		t.Errorf("dresser zone = %+v", dresser.Zones)
	}
}

func TestProfileReturnsCopy(t *testing.T) {
	k, _ := Default()
	p, _ := k.Profile("bed.double")
	p.Zones[0].DepthMM = 1
	p.Zones[0].Companions[0] = "x"
	again, _ := k.Profile("bed.double")
	if again.Zones[0].DepthMM != 500 || again.Zones[0].Companions[0] != "nightstand" {
		t.Error("Profile exposed internal state")
	}
}

func TestPlaceOptions(t *testing.T) {
	k, _ := Default()
	opts, ok := k.PlaceOptions("sleep", "nightstand")
	if !ok || len(opts) != 1 || opts[0].Kind != "beside" || opts[0].RefRole != "bed" || opts[0].GapMM != [2]int{0, 50} {
		t.Fatalf("nightstand options = %+v, %v", opts, ok)
	}
	opts[0].Sides[0] = "x"
	again, _ := k.PlaceOptions("sleep", "nightstand")
	if again[0].Sides[0] != "left" {
		t.Error("PlaceOptions exposed internal state")
	}
	if _, ok := k.PlaceOptions("sleep", "sofa"); ok {
		t.Error("sofa is not a member of sleep")
	}
}

func TestWhen(t *testing.T) {
	two, ten, fifteen := 2, 10, 15.0
	w := &When{OccupantsMin: &two, AreaMinM2: &fifteen, ActivitiesAny: []string{"work", "tv"}}
	for _, c := range []struct {
		occ  int
		area float64
		acts []string
		want bool
	}{
		{2, 15, []string{"tv"}, true},
		{1, 15, []string{"tv"}, false},
		{2, 14.9, []string{"tv"}, false},
		{2, 20, []string{"sleep"}, false},
		{2, 20, nil, false},
	} {
		if got := w.Holds(c.occ, c.area, c.acts); got != c.want {
			t.Errorf("Holds(%d, %v, %v) = %v", c.occ, c.area, c.acts, got)
		}
	}
	upper := &When{AreaMaxM2: new(float64)}
	*upper.AreaMaxM2 = float64(ten)
	if !upper.Holds(1, 9.99, nil) || upper.Holds(1, 10, nil) {
		t.Error("area_max_m2 must be exclusive")
	}
	if !(*When)(nil).Holds(1, 1, nil) {
		t.Error("a nil When always holds")
	}
}

// TestTaxonomyAgrees fails when the type-to-role table in types.yaml drifts
// from spec/taxonomy.json, which lives outside the Go module.
func TestTaxonomyAgrees(t *testing.T) {
	raw, err := os.ReadFile("../../../../spec/taxonomy.json")
	if err != nil {
		t.Fatal(err)
	}
	var tax struct {
		Roles []string `json:"roles"`
		Types []struct {
			ID   string  `json:"id"`
			Role *string `json:"role"`
		} `json:"types"`
	}
	if err := json.Unmarshal(raw, &tax); err != nil {
		t.Fatal(err)
	}
	k, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(k.Roles(), ",") != strings.Join(tax.Roles, ",") {
		t.Errorf("roles differ:\n kb:       %v\n taxonomy: %v", k.Roles(), tax.Roles)
	}
	if len(k.taxonomy) != len(tax.Types) {
		t.Errorf("kb knows %d types, taxonomy has %d", len(k.taxonomy), len(tax.Types))
	}
	for _, ty := range tax.Types {
		want := ""
		if ty.Role != nil {
			want = *ty.Role
		}
		got, listed := k.taxonomy[ty.ID]
		if !listed || got != want {
			t.Errorf("type %s: kb role %q (listed %v), taxonomy role %q", ty.ID, got, listed, want)
		}
		if _, hasProfile := k.Profile(ty.ID); hasProfile != (want != "") {
			t.Errorf("type %s: profile present = %v, role = %q", ty.ID, hasProfile, want)
		}
	}
}

// TestLoadErrors breaks the embedded data in one place at a time and checks
// that the error names the file and the offending key.
func TestLoadErrors(t *testing.T) {
	cases := []struct {
		name, file, old, new string
		want                 []string
	}{
		{"unknown field", "types.yaml", "version: 1\n", "version: 1\nbogus: 1\n", []string{"types.yaml", "bogus"}},
		{"unknown nested field", "types.yaml", "    back_gap_mm: 50\n", "    back_gap_mm: 50\n    colour: red\n", []string{"types.yaml", "colour"}},
		{"wrong version", "groups.yaml", "version: 1\n", "version: 2\n", []string{"groups.yaml", "version"}},
		{"bad wall", "types.yaml", "wall: preferred", "wall: sideways", []string{"types.yaml", "profiles.", ".wall"}},
		{"bad zone side", "types.yaml", "{side: front, depth_mm: 400}", "{side: top, depth_mm: 400}", []string{"types.yaml", "zones[0].side"}},
		{"zero depth", "types.yaml", "{side: front, depth_mm: 700}", "{side: front, depth_mm: 0}", []string{"types.yaml", "profiles.dresser.zones[0].depth_mm"}},
		{"negative access", "types.yaml", "{side: front, depth_mm: 500}\n    ships_assembled: true", "{side: front, depth_mm: -5}\n    ships_assembled: true", []string{"types.yaml", "profiles.armchair.access[0].depth_mm"}},
		{"unknown companion", "types.yaml", "companions: [coffee_table]", "companions: [teapot]", []string{"types.yaml", "companions", "teapot"}},
		{"type without profile", "types.yaml", "  unknown: null\n", "  unknown: null\n  sofa.new: sofa\n", []string{"types.yaml", "profiles.sofa.new", "missing profile"}},
		{"profile without type", "types.yaml", "  dresser:\n    wall", "  dresser.old:\n    wall", []string{"types.yaml", "profiles.dresser.old", "not in the taxonomy"}},
		{"taxonomy unknown role", "types.yaml", "  armchair: armchair\n", "  armchair: seat\n", []string{"types.yaml", "taxonomy.armchair", "seat"}},
		{"bad place kind", "groups.yaml", "{kind: front_of,", "{kind: behind,", []string{"groups.yaml", "place[0].kind"}},
		{"unknown ref role", "groups.yaml", "ref_role: bed, sides", "ref_role: cot, sides", []string{"groups.yaml", "ref_role", "cot"}},
		{"gap range", "groups.yaml", "gap_mm: [350, 450]", "gap_mm: [450, 350]", []string{"groups.yaml", "gap_mm"}},
		{"bad side", "groups.yaml", "sides: [left, right], align: back", "sides: [front], align: back", []string{"groups.yaml", "sides"}},
		{"bad hint", "groups.yaml", "prefer: [corner, wall_center]", "prefer: [sunny]", []string{"groups.yaml", "prefer", "sunny"}},
		{"unknown anchor", "groups.yaml", "anchor: desk", "anchor: lamp", []string{"groups.yaml", "groups.work.anchor"}},
		{"duplicate rule id", "programs.yaml", "id: sleep.bed.pair", "id: sleep.bed.solo", []string{"programs.yaml", "duplicate rule id"}},
		{"count order", "programs.yaml", "count: [0, 2], when: {occupants_min: 2}", "count: [3, 2], when: {occupants_min: 2}", []string{"programs.yaml", ".count"}},
		{"required min zero", "programs.yaml", "required: true, utility: 0.9,\n         count: [1, 2]", "required: true, utility: 0.9,\n         count: [0, 2]", []string{"programs.yaml", ".count", "required"}},
		{"utility range", "programs.yaml", "utility: 0.35,\n         count: [0, 2]", "utility: 1.5,\n         count: [0, 2]", []string{"programs.yaml", ".utility"}},
		{"unknown group", "programs.yaml", "group: sleep, required: false, utility: 0.30", "group: dreams, required: false, utility: 0.30", []string{"programs.yaml", ".group", "dreams"}},
		{"role not in group", "programs.yaml", "group: storage, required: false, utility: 0.40", "group: sleep, required: false, utility: 0.40", []string{"programs.yaml", ".role", "not a member"}},
		{"unknown type", "programs.yaml", "types: [bed.double]", "types: [bed.royal]", []string{"programs.yaml", ".types", "bed.royal"}},
		{"type of other role", "programs.yaml", "types: [bed.double]", "types: [sofa.straight]", []string{"programs.yaml", ".types", "does not fill role"}},
		{"unknown when key", "programs.yaml", "when: {occupants_max: 1}}\n      - {id: sleep.bed.pair", "when: {occupants_maybe: 1}}\n      - {id: sleep.bed.pair", []string{"programs.yaml", "occupants_maybe"}},
		{"unknown activity", "programs.yaml", "activities_any: [tv]", "activities_any: [yoga]", []string{"programs.yaml", "activities_any", "yoga"}},
		{"anchor mismatch", "programs.yaml", "id: lounge.coffee_table, role: coffee_table, group: lounge,", "id: lounge.coffee_table, role: coffee_table, group: lounge, anchor: true,", []string{"programs.yaml", ".anchor"}},
		{"default missing", "programs.yaml", "  dresser:      {group: storage, required: false, utility: 0.40, count: [1, 1]}\n", "", []string{"programs.yaml", "defaults.dresser", "missing"}},
		{"ergonomics source", "ergonomics.yaml", "source: \"PZ: 14-18 in between the front of a sofa and a coffee table\"", "source: \"\"", []string{"ergonomics.yaml", "source"}},
		{"ergonomics range", "ergonomics.yaml", "min_mm: 350, max_mm: 450", "min_mm: 450, max_mm: 350", []string{"ergonomics.yaml", "min_mm"}},
		{"relation kind", "relations.yaml", "kind: facing, from_role: sofa", "kind: staring, from_role: sofa", []string{"relations.yaml", ".kind", "staring"}},
		{"relation role", "relations.yaml", "to_role: tv_stand, min_mm: 1800", "to_role: telly, min_mm: 1800", []string{"relations.yaml", "to_role", "telly"}},
		{"weights sum", "weights.yaml", "function: 0.35", "function: 0.5", []string{"weights.yaml", "purposes.bedroom", "sum"}},
		{"weights purpose", "weights.yaml", "  office:  ", "  kitchen: ", []string{"weights.yaml", "purposes.kitchen"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := LoadFS(mutated(t, c.file, c.old, c.new))
			if err == nil {
				t.Fatal("expected an error")
			}
			for _, w := range c.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q lacks %q", err, w)
				}
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	m := mutated(t, "types.yaml", "version: 1\n", "version: 1\n")
	delete(m, "weights.yaml")
	if _, err := LoadFS(m); err == nil || !strings.Contains(err.Error(), "weights.yaml") {
		t.Errorf("err = %v", err)
	}
}

// mutated returns the embedded data with the first occurrence of old in file
// replaced by new. It fails the test when old is not found, so a renamed key
// cannot turn a case into a silent no-op.
func mutated(t *testing.T, file, old, new string) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	entries, err := fs.ReadDir(embedded, "data")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := embedded.ReadFile("data/" + e.Name())
		if err != nil {
			t.Fatal(err)
		}
		if e.Name() == file {
			s := string(b)
			if !strings.Contains(s, old) {
				t.Fatalf("%s does not contain %q", file, old)
			}
			b = []byte(strings.Replace(s, old, new, 1))
		}
		out[e.Name()] = &fstest.MapFile{Data: b}
	}
	return out
}
