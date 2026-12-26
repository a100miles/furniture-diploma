package arrange

import (
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func solver(t testing.TB) *Solver {
	t.Helper()
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func piece(category string, w, d, h float64) Piece { return Piece{category, category, w, d, h} }

func solve(t testing.TB, req Request) Result {
	t.Helper()
	got, err := solver(t).Solve(req)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func at(t testing.TB, r Result, id string) Placement {
	t.Helper()
	i := slices.IndexFunc(r.Placements, func(p Placement) bool { return p.ID == id })
	if i < 0 {
		t.Fatalf("%s was not placed: %+v", id, r)
	}
	return r.Placements[i]
}

var (
	sofa  = piece("sofa", 2, .9, .85)
	table = piece("coffee_table", 1, .6, .45)
	tv    = piece("tv_stand", 1.5, .4, .5)
	bed   = piece("bed", 1.6, 2, .9)
	stand = piece("nightstand", .45, .4, .5)
)

func TestSofaStandsAtAWallAndFacesTheRoom(t *testing.T) {
	room := Room{Width: 4, Length: 3.5, Height: 2.7}
	p := at(t, solve(t, Request{Room: room, Pieces: []Piece{sofa}}), "sofa")
	r := p.Rect()
	fx, fz := front(Flip(p.Rotation))
	if gap := solidGap(r, -fx, -fz, &room, nil); gap > .001 {
		t.Errorf("its back is %.2f m from the wall", gap)
	}
	// Against the left wall it must face +x, which the planner calls 270.
	p = at(t, solve(t, Request{Room: Room{Width: 1.95, Length: 4, Height: 2.7}, Pieces: []Piece{sofa},
		Preferences: Preferences{Wishes: []Wish{{"sofa", "left_wall", "none", ""}}}}), "sofa")
	if math.Abs(p.X-.45) > 1e-6 || p.Rotation != 270 {
		t.Errorf("got %+v", p)
	}
}

func TestLivingRoomRelations(t *testing.T) {
	room := Room{Width: 5, Length: 4, Height: 2.7, Doors: []Opening{{"left", 3.2, .9}}}
	got := solve(t, Request{Room: room, Pieces: []Piece{table, tv, sofa}})
	s, c, v := at(t, got, "sofa"), at(t, got, "coffee_table"), at(t, got, "tv_stand")
	if d := math.Hypot(s.X-c.X, s.Z-c.Z); d > 1.6 || !strings.HasPrefix(c.Relationships[0], "in front of sofa") {
		t.Errorf("table %.2f m from the sofa, %q", d, c.Relationships)
	}
	if turn := ((s.Rotation-v.Rotation)%360 + 360) % 360; turn != 180 {
		t.Errorf("sofa %d and tv %d do not face each other", s.Rotation, v.Rotation)
	}
}

func TestNightstandsStandBesideTheBed(t *testing.T) {
	left, right := stand, stand
	left.ID, right.ID = "a", "b"
	got := solve(t, Request{Room: Room{Width: 5, Length: 4, Height: 2.7}, Pieces: []Piece{left, right, bed}})
	near := at(t, got, "bed").Rect().expand(.2)
	for _, id := range []string{"a", "b"} {
		if p := at(t, got, id); !p.Rect().Intersects(near) {
			t.Errorf("%s stands away from the bed: %+v", id, p)
		}
	}
}

func TestOpeningsStayFree(t *testing.T) {
	room := Room{Width: 4, Length: 3.5, Height: 2.7, Doors: []Opening{{"front", 1, .9}},
		Windows: []Window{{Opening{"back", 2, 3.6}, .5, .9}}}
	wardrobe := piece("wardrobe", 1.2, .6, 2)
	got := solve(t, Request{Room: room, Pieces: []Piece{wardrobe}})
	if hits(at(t, got, "wardrobe").Rect(), exclusions(&room, 2)) {
		t.Errorf("the wardrobe covers an opening: %+v", got)
	}
	under := Placed{wardrobe, 2, .3, 0}
	if got := Check(&room, nil, []Placed{under}); !slices.Equal(got, []string{"wardrobe: blocks a door or window"}) {
		t.Errorf("tall under a window: %q", got)
	}
	under.Height = .85
	if got := Check(&room, nil, []Placed{under}); len(got) != 0 {
		t.Errorf("low under a window: %q", got)
	}
}

func TestPartitionsAreWalls(t *testing.T) {
	// A wall across the middle of a 6 m room, with a door near the back.
	room := Room{Width: 6, Length: 4, Height: 2.7, Walls: []Partition{{"z", 3, 0, 4, []Gap{{.8, .9}}}}}
	in := func(x, z float64) []string {
		return Check(&room, nil, []Placed{{piece("desk", 1, .5, .75), x, z, 0}})
	}
	for _, tc := range []struct {
		x, z float64
		want string
	}{{3, 3, "desk: stands in a wall"}, {2.4, 1, "desk: blocks a door or window"}, {3.6, 1, "desk: blocks a door or window"}} {
		if got := in(tc.x, tc.z); !slices.Contains(got, tc.want) {
			t.Errorf("at %v, %v: %q, want %q", tc.x, tc.z, got, tc.want)
		}
	}
	if got := in(2.44, 3); len(got) != 0 {
		t.Errorf("beside the wall: %q", got)
	}
	// What belongs together stays on one side, also when the open room would spread it out.
	got := solve(t, Request{Room: room, Pieces: []Piece{sofa, table, tv, piece("armchair", .8, .8, .8)}})
	side := at(t, got, "sofa").X < 3
	for _, p := range got.Placements {
		if p.X < 3 != side {
			t.Errorf("%s stands behind the wall from the sofa: %+v", p.ID, got.Placements)
		}
	}
	// A partition is something to stand against: here it is the only free wall.
	narrow := Room{Width: 6, Length: 2, Height: 2.7, Doors: []Opening{{"back", 1, 1.6}, {"left", 1, 1.6}, {"front", 1, 1.6}},
		Walls: []Partition{{"z", 2.8, 0, 2, nil}}}
	shelf := at(t, solve(t, Request{Room: narrow, Existing: []Placed{{piece("bed", 3.1, 1.9, 1), 4.4, 1, 0}},
		Pieces: []Piece{piece("bookshelf", .8, .3, 2)}}), "bookshelf")
	if x := shelf.Rect().X1; math.Abs(x-2.75) > .001 {
		t.Errorf("the bookshelf does not stand at the partition: %+v", shelf)
	}
}

func TestCheckNamesEveryViolation(t *testing.T) {
	room := Room{Width: 3, Length: 3, Height: 2.4, Doors: []Opening{{"front", 1.5, .9}}}
	got := Check(&room, nil, []Placed{
		{Piece{"out", "sofa", 1, 1, 1}, .2, 1, 0},
		{Piece{"tall", "wardrobe", 1, .5, 2.5}, 2, 1, 90},
		{Piece{"door", "nightstand", .4, .4, .4}, 1.5, 2.8, 0},
		{Piece{"twin", "desk", 1, 1, 1}, 2, 1, 0}})
	want := []string{"out: outside the room", "tall: taller than the room", "door: blocks a door or window", "twin: overlaps another piece"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestWhatDoesNotFitIsReported(t *testing.T) {
	room := Room{Width: 4, Length: 3.5, Height: 2.7}
	got := solve(t, Request{Room: room, Pieces: []Piece{piece("sofa", 4.8, 2, .8), piece("wardrobe", 1.2, .6, 2.9)}})
	if len(got.Placements) != 0 || len(got.Unplaced) != 2 {
		t.Errorf("got %+v", got)
	}
	taken := []Placed{{Piece{"there", "bed", 3.8, 2, 1}, 2, 1.75, 0}}
	if got = solve(t, Request{Room: room, Existing: taken, Pieces: []Piece{piece("desk", 3.9, 1.6, .7)}}); len(got.Unplaced) != 1 {
		t.Errorf("got %+v", got)
	}
}

// Alone, the bed takes the wall the wardrobe needs.
func TestSearchKeepsRoomForTheNextPiece(t *testing.T) {
	got := solve(t, Request{Room: Room{Width: 3.2, Length: 2.8, Height: 2.7},
		Pieces: []Piece{piece("bed", 1.8, 2, 1), piece("wardrobe", 2.2, .85, 2.2)}})
	if len(got.Unplaced) != 0 {
		t.Errorf("unplaced %q", got.Unplaced)
	}
}

func TestWishes(t *testing.T) {
	room := Room{Width: 5, Length: 4, Height: 2.7, Doors: []Opening{{"back", 4.3, .9}}}
	got := solve(t, Request{Room: room, Pieces: []Piece{table, tv, sofa}, Preferences: Preferences{Wishes: []Wish{
		{"sofa", "left_wall", "none", ""}, {"tv_stand", "any", "opposite", "sofa"}, {"coffee_table", "any", "in_front_of", "sofa"}}}})
	s, c, v := at(t, got, "sofa"), at(t, got, "coffee_table"), at(t, got, "tv_stand")
	if s.Rotation != 270 || v.Rotation != 90 || math.Abs(s.Z-v.Z) > .11 || !(s.X < c.X && c.X < v.X) || len(got.Missed) != 0 {
		t.Errorf("got %+v", got)
	}
	// A window along the whole wall makes the wish impossible.
	room.Windows = []Window{{Opening{"left", 2, 4}, .5, .6}}
	got = solve(t, Request{Room: room, Pieces: []Piece{sofa}, Preferences: Preferences{Wishes: []Wish{{"sofa", "left_wall", "none", ""}}}})
	if len(got.Missed) != 1 || !strings.Contains(got.Missed[0], "left wall") {
		t.Errorf("missed %q", got.Missed)
	}
}

func TestSequencePlacesTargetsFirst(t *testing.T) {
	got := sequence([]Piece{sofa, tv, table}, Preferences{Wishes: []Wish{{"sofa", "any", "facing", "tv_stand"}}})
	if got[0].ID != "tv_stand" || got[1].ID != "sofa" || len(got) != 3 {
		t.Errorf("got %+v", got)
	}
	// A circle of relations must not hang.
	circle := Preferences{Wishes: []Wish{{"sofa", "any", "facing", "tv_stand"}, {"tv_stand", "any", "facing", "sofa"}}}
	if got = sequence([]Piece{sofa, tv}, circle); len(got) != 2 {
		t.Errorf("got %+v", got)
	}
}

func TestRelationsFollowTheTargetsFront(t *testing.T) {
	for _, tc := range []struct {
		rotation int
		x, z     float64
		want     string
	}{{0, 0, 1, "in front of"}, {0, 0, -1, "behind"}, {0, -1, 0, "right of"}, {0, 1, 0, "left of"},
		{90, -1, 0, "in front of"}, {90, 0, -1, "right of"}, {270, 1, 0, "in front of"}} {
		target := anchored(Placed{Piece: sofa, Rotation: tc.rotation})
		if got := side(spot{x: tc.x, z: tc.z}, &target); got != tc.want {
			t.Errorf("%+v: %s", tc, got)
		}
	}
}

func TestExamplesAndMeasuresAreCited(t *testing.T) {
	got := solve(t, Request{Room: Room{Width: 5, Length: 4, Height: 2.7}, Pieces: []Piece{sofa, table},
		Examples: []Example{{"procthor", "x1", "living_room", [2]string{"coffee_table", "sofa"}, 7, 90}}})
	note := at(t, got, "coffee_table").Relationships[0]
	if !strings.Contains(note, "edge gap") || !strings.Contains(note, "pair found in 7 of 90 living rooms (procthor:x1)") {
		t.Errorf("note %q", note)
	}
}

// Random rooms and pieces never break a hard rule, whatever the model prefers.
func TestRandomRoomsStayLegal(t *testing.T) {
	s := solver(t)
	rng := rand.New(rand.NewPCG(1, 2))
	for range 60 {
		room := Room{Width: 2 + 5*rng.Float64(), Length: 2 + 5*rng.Float64(), Height: 2.7}
		room.Doors = []Opening{{"back", .5 + rng.Float64()*(room.Width-1), .9}}
		room.Windows = []Window{{Opening{"left", room.Length / 2, 1.2}, .5, .8}}
		if rng.IntN(2) == 0 {
			room.Walls = []Partition{{"x", room.Length * (.3 + .4*rng.Float64()), 0, room.Width, []Gap{{room.Width / 2, .8}}}}
		}
		var pieces []Piece
		for range 1 + rng.IntN(7) {
			pieces = append(pieces, piece(order[rng.IntN(len(order))], .4+1.8*rng.Float64(), .4+rng.Float64(), .4+1.8*rng.Float64()))
		}
		got, err := s.Solve(Request{Room: room, Pieces: pieces})
		if err != nil || len(got.Placements)+len(got.Unplaced) != len(pieces) {
			t.Fatalf("%+v %+v: %v", room, pieces, err)
		}
	}
}

func TestModelRejectsOtherFeatures(t *testing.T) {
	for _, data := range []string{`{`, `{}`, `{"mean":[1],"scale":[1],"layers":[{"w":[[1]],"b":[0]}]}`} {
		if _, err := ParseModel([]byte(data)); err == nil {
			t.Errorf("%s was accepted", data)
		}
	}
}

// The network, not only the rules, must put a TV stand opposite the sofa.
func TestModelPrefersATVFacingTheSofa(t *testing.T) {
	m, err := LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	room := Room{Width: 5, Length: 4, Height: 2.7}
	placed := []anchor{anchored(Placed{sofa, 2.5, .45, 0})}
	score := func(s spot) float64 {
		var x [Features]float32
		describe(tv, s, footprint(tv.Width, tv.Depth, s), &room, placed, x[:])
		return m.score(x[:])
	}
	if opposite, beside := score(spot{2.5, 3.8, 180}), score(spot{4.2, .2, 0}); opposite <= beside {
		t.Errorf("opposite %.2f, beside %.2f", opposite, beside)
	}
}

// The compact form must give what the plain matrices give.
func TestScoreMatchesThePlainNetwork(t *testing.T) {
	m, err := LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(3, 4))
	for range 50 {
		x := make([]float32, Features)
		for i := range x {
			if rng.IntN(2) == 0 {
				x[i] = float32(rng.NormFloat64())
			}
		}
		a := make([]float64, Features)
		for i := range x {
			a[i] = float64((x[i] - m.Mean[i]) * m.Scale[i])
		}
		for i, l := range m.Layers {
			out := make([]float64, len(l.B))
			for j, row := range l.W {
				out[j] = float64(l.B[j])
				for k, w := range row {
					out[j] += float64(w) * a[k]
				}
				if i < len(m.Layers)-1 {
					out[j] = max(0, out[j])
				}
			}
			a = out
		}
		if got := m.score(x); math.Abs(got-a[0]) > 1e-2*(1+math.Abs(a[0])) {
			t.Fatalf("got %v, want %v", got, a[0])
		}
	}
}

func BenchmarkBedroom(b *testing.B) {
	s := solver(b)
	other := stand
	other.ID = "second"
	req := Request{Room: Room{Width: 4, Length: 4, Height: 2.7}, Pieces: []Piece{bed, stand, other, piece("wardrobe", 2, .6, 2.2)}}
	for b.Loop() {
		if _, err := s.Solve(req); err != nil {
			b.Fatal(err)
		}
	}
}
