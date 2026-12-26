package bench

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/rules"
)

func generated(t *testing.T) []RoomSpec {
	t.Helper()
	rooms, err := Generate(Seed)
	if err != nil {
		t.Fatal(err)
	}
	return rooms
}

func TestGenerateIsDeterministic(t *testing.T) {
	dir := t.TempDir()
	var files [2][]byte
	for i := range files {
		path := filepath.Join(dir, "rooms.json")
		if err := WriteRooms(path, Seed, generated(t)); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		files[i] = data
	}
	if !bytes.Equal(files[0], files[1]) {
		t.Error("two runs wrote different bytes")
	}
	other, err := Generate(Seed + 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteRooms(filepath.Join(dir, "other.json"), Seed+1, other); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "other.json"))
	if bytes.Equal(files[0], data) {
		t.Error("another seed gave the same rooms")
	}
}

func TestCommittedRoomsAreTheGeneratedOnes(t *testing.T) {
	want := filepath.Join(t.TempDir(), "rooms.json")
	if err := WriteRooms(want, Seed, generated(t)); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(want)
	b, err := os.ReadFile(roomsFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Errorf("%s is not what -generate writes for seed %d", roomsFile, Seed)
	}
	f, err := LoadRooms(roomsFile)
	if err != nil || f.Seed != Seed || len(f.Rooms) != 42 {
		t.Fatalf("LoadRooms: %v, seed %d, %d rooms", err, f.Seed, len(f.Rooms))
	}
}

func TestGroupCountsAndBriefs(t *testing.T) {
	rooms := generated(t)
	count := map[string]int{}
	ids := map[string]bool{}
	type key struct{ group, purpose string }
	byGroup := map[key][]RoomSpec{}
	for _, r := range rooms {
		count[r.Group]++
		byGroup[key{r.Group, r.Brief.Purpose}] = append(byGroup[key{r.Group, r.Brief.Purpose}], r)
		if ids[r.ID] {
			t.Errorf("duplicate id %s", r.ID)
		}
		ids[r.ID] = true
	}
	want := map[string]int{GroupBedroom: 10, GroupLiving: 10, GroupOffice: 10, GroupL: 6, GroupTiny: 6}
	for g, n := range want {
		if count[g] != n {
			t.Errorf("group %s has %d rooms, want %d", g, count[g], n)
		}
	}
	for _, id := range []string{"bedroom-03", "living-10", "office-01", "L-living-1", "L-bedroom-2", "tiny-office-2", "tiny-living-1"} {
		if !ids[id] {
			t.Errorf("no room %s", id)
		}
	}
	for _, g := range []string{GroupL, GroupTiny} {
		for _, p := range purposes {
			if n := len(byGroup[key{g, p}]); n != 2 {
				t.Errorf("%s has %d %s rooms, want 2", g, n, p)
			}
		}
	}
	for i, r := range rooms {
		if r.Core() != (i < 30) {
			t.Errorf("room %d (%s): the first 30 rooms are the core rooms", i, r.ID)
		}
	}
	checkBriefs(t, byGroup[key{GroupBedroom, "bedroom"}])
}

// checkBriefs checks the briefs of the ten bedrooms of the core group.
func checkBriefs(t *testing.T, bedrooms []RoomSpec) {
	t.Helper()
	work, tv, solo := 0, 0, 0
	for _, r := range bedrooms {
		b := r.Brief
		if b.Occupants < 1 || b.Occupants > 2 {
			t.Errorf("%s: %d occupants", r.ID, b.Occupants)
		}
		if b.Occupants == 1 {
			solo++
		}
		for _, a := range b.Activities {
			switch a {
			case "work":
				work++
			case "tv":
				tv++
			}
		}
	}
	if work != 5 || tv != 3 || solo != 5 {
		t.Errorf("10 bedrooms: work %d (want 5), tv %d (want 3), single occupants %d (want 5)", work, tv, solo)
	}
}

func TestBriefsOfTheOtherPurposes(t *testing.T) {
	for _, r := range generated(t) {
		has := func(a string) bool {
			for _, x := range r.Brief.Activities {
				if x == a {
					return true
				}
			}
			return false
		}
		switch r.Brief.Purpose {
		case "living_room":
			if r.Brief.Occupants < 2 || r.Brief.Occupants > 4 || !has("tv") {
				t.Errorf("%s: %+v", r.ID, r.Brief)
			}
		case "office":
			if r.Brief.Occupants < 1 || r.Brief.Occupants > 2 || !has("work") {
				t.Errorf("%s: %+v", r.ID, r.Brief)
			}
		}
		if r.Group == GroupTiny && r.Brief.Purpose != "living_room" && r.Brief.Occupants != 2 {
			t.Errorf("%s: a tiny %s has 2 occupants, got %d", r.ID, r.Brief.Purpose, r.Brief.Occupants)
		}
	}
}

// within reports lo <= v <= hi and v a multiple of 100.
func within(v, lo, hi int) bool { return v >= lo && v <= hi && v%100 == 0 }

func TestEveryRoomSatisfiesTheConstraints(t *testing.T) {
	core := map[string][4]int{ // w lo, w hi, l lo, l hi
		"bedroom": {2500, 5000, 3000, 5000}, "living_room": {3000, 6000, 3500, 5000}, "office": {2500, 4500, 3000, 4000},
	}
	for _, rs := range generated(t) {
		r := rs.Room
		norm, err := r.Normalize()
		if err != nil || model.SignedArea2(r.Polygon) <= 0 || len(norm.Polygon) != len(r.Polygon) {
			t.Errorf("%s: not normalized (%v)", rs.ID, err)
		}
		if !r.IsRectilinear() {
			t.Errorf("%s: not rectilinear", rs.ID)
		}
		b := r.Bounds()
		if b.X0 != 0 || b.Z0 != 0 {
			t.Errorf("%s: bounds start at (%d, %d)", rs.ID, b.X0, b.Z0)
		}
		w, l := b.X1, b.Z1
		area := model.SignedArea2(r.Polygon) / 2
		switch rs.Group {
		case GroupBedroom, GroupLiving, GroupOffice:
			c := core[rs.Brief.Purpose]
			if len(r.Polygon) != 4 || !within(w, c[0], c[1]) || !within(l, c[2], c[3]) {
				t.Errorf("%s: %d x %d with %d vertices is outside the range", rs.ID, w, l, len(r.Polygon))
			}
		case GroupTiny:
			if len(r.Polygon) != 4 || area >= 9_000_000 {
				t.Errorf("%s: tiny room of %d mm2 with %d vertices", rs.ID, area, len(r.Polygon))
			}
		case GroupL:
			nw, nl := notch(t, rs)
			if nw < 1000 || nl < 1000 || w*l-area != nw*nl {
				t.Errorf("%s: notch %d x %d (area deficit %d)", rs.ID, nw, nl, w*l-area)
			}
		}
		checkOpenings(t, rs)
		if vs := rules.Validate(model.ValidationInput{Room: r}); len(vs) != 0 {
			t.Errorf("%s: the empty room violates %v", rs.ID, vs)
		}
	}
}

// notch returns the size of the notch of an L-shaped room: the rectangle
// between the one vertex off the bounding box and the missing corner.
func notch(t *testing.T, rs RoomSpec) (nw, nl int) {
	t.Helper()
	p, b := rs.Room.Polygon, rs.Room.Bounds()
	if len(p) != 6 {
		t.Fatalf("%s: an L-shape has 6 vertices, got %d", rs.ID, len(p))
	}
	var inner model.Vec
	present := map[model.Vec]bool{}
	for _, v := range p {
		present[v] = true
		if v.X != b.X0 && v.X != b.X1 && v.Z != b.Z0 && v.Z != b.Z1 {
			inner = v
		}
	}
	for _, c := range []model.Vec{{X: b.X0, Z: b.Z0}, {X: b.X1, Z: b.Z0}, {X: b.X1, Z: b.Z1}, {X: b.X0, Z: b.Z1}} {
		if !present[c] {
			return abs(c.X - inner.X), abs(c.Z - inner.Z)
		}
	}
	t.Fatalf("%s: no corner of the bounding box is missing", rs.ID)
	return 0, 0
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// checkOpenings checks the door and the windows of a room against section 1
// of spec/benchmark.md.
func checkOpenings(t *testing.T, rs RoomSpec) {
	t.Helper()
	var doors, windows int
	walls := rs.Room.Walls()
	for i, o := range rs.Room.Openings {
		if o.Wall < 0 || o.Wall >= len(walls) {
			t.Errorf("%s: opening on wall %d", rs.ID, o.Wall)
			continue
		}
		length := int(walls[o.Wall].LengthMM)
		if o.OffsetMM-o.WidthMM/2 < 100 || o.OffsetMM+o.WidthMM/2 > length-100 {
			t.Errorf("%s: %s %d is closer than 100 mm to a wall end", rs.ID, o.Kind, i)
		}
		switch o.Kind {
		case model.OpeningDoor:
			doors++
			if o.WidthMM != 900 || o.Opens != "in" {
				t.Errorf("%s: door %+v", rs.ID, o)
			}
		case model.OpeningWindow:
			windows++
			if !within(o.WidthMM, 1200, 1800) || o.SillMM != 850 {
				t.Errorf("%s: window %+v", rs.ID, o)
			}
		default:
			t.Errorf("%s: opening of kind %q", rs.ID, o.Kind)
		}
		for j := i + 1; j < len(rs.Room.Openings); j++ {
			p := rs.Room.Openings[j]
			if p.Wall == o.Wall && abs(p.OffsetMM-o.OffsetMM) < (p.WidthMM+o.WidthMM)/2 {
				t.Errorf("%s: openings %d and %d overlap", rs.ID, i, j)
			}
		}
	}
	if doors != 1 || windows < 1 || windows > 2 {
		t.Errorf("%s: %d doors and %d windows", rs.ID, doors, windows)
	}
}
