package arrange

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sync"
)

// Steps between candidate positions.
const (
	wallStep = .05
	freeStep = .1
)

// Placement is a solved position in the planner's convention.
type Placement struct {
	Placed
	Relationships []string `json:"relationships"`
}

// Solver arranges furniture. It is safe for concurrent use.
type Solver struct {
	Spacing Spacing
	Model   *Model  // nil leaves the ranking to the rules alone
	Weight  float64 // of the model's log probability against the rules
	// Rules weighs the hand-written terms; training data generation turns them off.
	Rules float64
}

// The balance of the network and the rules, chosen on the validation rooms with
// cmd/layoutmodel judge.
const (
	ModelWeight = 1.
	RulesWeight = .3
)

// New builds the solver from the committed data.
func New() (*Solver, error) {
	spacing, err := LoadSpacing()
	if err != nil {
		return nil, err
	}
	model, err := LoadModel()
	if err != nil {
		return nil, err
	}
	return &Solver{Spacing: spacing, Model: model, Weight: ModelWeight, Rules: RulesWeight}, nil
}

// Request asks for an arrangement of all pieces around the existing ones.
type Request struct {
	Room        Room        `json:"room"`
	Existing    []Placed    `json:"existing"`
	Pieces      []Piece     `json:"pieces"` // placed in this order
	Examples    []Example   `json:"examples"`
	Preferences Preferences `json:"preferences"`
}

type option struct {
	value float64
	spot  spot
}

type state struct {
	count  int
	value  float64
	placed []anchor
	path   []*Placement
}

// Arrange returns one entry per piece, nil where a piece does not fit. It
// keeps several arrangements in play, so a sofa is judged with its table.
func (s *Solver) Arrange(req Request) []*Placement {
	width := 5
	if len(req.Pieces) > 10 {
		width = 2
	}
	start := state{placed: req.Room.partitions()}
	for _, p := range req.Existing {
		start.placed = append(start.placed, anchored(p))
	}
	states := []state{start}
	for i, piece := range req.Pieces {
		limit := width
		if i == len(req.Pieces)-1 {
			limit = 1
		}
		// The arrangements do not depend on each other.
		found := make([][]option, len(states))
		var wg sync.WaitGroup
		for k, st := range states {
			wg.Go(func() { found[k] = s.options(&req.Room, piece, st.placed, req.Preferences, limit) })
		}
		wg.Wait()
		var next []state
		for k, st := range states {
			options := found[k]
			if len(options) == 0 {
				next = append(next, state{st.count, st.value, st.placed, append(slices.Clone(st.path), nil)})
			}
			for _, o := range options {
				at := Placed{Piece: piece, X: o.spot.x, Z: o.spot.z, Rotation: Flip(o.spot.rot)}
				placement := &Placement{at, s.Spacing.relationships(piece, o.spot, st.placed, req.Examples)}
				next = append(next, state{st.count + 1, st.value + o.value,
					append(slices.Clone(st.placed), anchored(at)), append(slices.Clone(st.path), placement)})
			}
		}
		slices.SortStableFunc(next, func(a, b state) int {
			return cmp.Or(cmp.Compare(b.count, a.count), cmp.Compare(b.value, a.value))
		})
		states = next[:min(len(next), width)]
	}
	return states[0].path
}

// Order sorts pieces the way they should be placed.
func Order(pieces []Piece) []Piece {
	rank := func(p Piece) int {
		if i := slices.Index(order, p.Category); i >= 0 {
			return i
		}
		return len(order)
	}
	out := slices.Clone(pieces)
	slices.SortStableFunc(out, func(a, b Piece) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(b.Width*b.Depth, a.Width*a.Depth))
	})
	return out
}

// options are the best positions of one piece, spatially distinct rather than
// neighbours on the same grid.
func (s *Solver) options(room *Room, p Piece, placed []anchor, wishes Preferences, limit int) []option {
	legal := candidates(room, p, placed, wishes.flexible(p.Category))
	found := make([]option, len(legal))
	doors, distances := room.DoorZones(), s.Spacing.gaps()
	lanes := lanes(room)
	var x [Features]float32
	top := math.Inf(-1)
	learned := make([]float64, len(legal))
	for i, at := range legal {
		r := footprint(p.Width, p.Depth, at)
		v := s.Rules*rules(p, at, r, room, placed, doors, distances) + circulation(p, at, r, room, placed, lanes)
		if len(room.Walls) > 0 {
			v -= apart(p, at, placed)
		}
		if !wishes.empty() {
			v += wishes.score(p.Category, room, at, r, placed)
		}
		if s.Model != nil {
			describe(p, at, r, room, placed, x[:])
			learned[i] = s.Model.score(x[:])
			top = max(top, learned[i])
		}
		found[i] = option{v, at}
	}
	if s.Model != nil && len(found) > 0 {
		// Log probabilities compare across arrangements; raw outputs do not.
		sum := 0.
		for _, v := range learned {
			sum += math.Exp(v - top)
		}
		for i := range found {
			found[i].value += s.Weight * max(learned[i]-top-math.Log(sum), -14)
		}
	}
	slices.SortStableFunc(found, func(a, b option) int { return cmp.Compare(b.value, a.value) })
	var best []option
	for _, o := range found {
		if slices.ContainsFunc(best, func(b option) bool {
			return b.spot.rot == o.spot.rot && math.Hypot(b.spot.x-o.spot.x, b.spot.z-o.spot.z) < .55
		}) {
			continue
		}
		best = append(best, o)
		if len(best) == limit {
			break
		}
	}
	return best
}

// lanes are paths to keep clear beyond each door and through open edges.
func lanes(room *Room) []Rect {
	var out []Rect
	for _, d := range room.DoorZones() {
		out = append(out, d.expand(.35))
	}
	for _, o := range room.Open {
		o.Width = min(.9, o.Width)
		out = append(out, strip(room, o, o.Width))
	}
	return out
}

// circulation penalises pieces that stand in a path, in the space another
// piece needs to open, or slightly off the wall they belong to.
func circulation(p Piece, s spot, r Rect, room *Room, placed []anchor, lanes []Rect) float64 {
	v := 0.
	for i := range placed {
		t := &placed[i]
		if t.Category != "wardrobe" && t.Category != "desk" && t.Category != "bookshelf" ||
			t.Category == "desk" && p.Category == "office_chair" {
			continue
		}
		if frontZone(t.rect, t.rot, .55).Intersects(r) {
			v -= 4
		}
	}
	for _, l := range lanes {
		if l.Intersects(r) {
			v -= 2.5
		}
	}
	if againstWall[p.Category] {
		fx, fz := front(s.rot)
		v -= min(3, 6*solidGap(r, -fx, -fz, room, placed))
	}
	return v
}

// partners are the pieces that only make sense in the same part of a room.
var partners = map[string][]string{
	"tv_stand": {"sofa"}, "coffee_table": {"sofa"}, "armchair": {"sofa", "coffee_table"}, "sofa": {"tv_stand"},
	"nightstand": {"bed"}, "office_chair": {"desk"},
}

// apart is the penalty for standing behind a partition from the piece it
// belongs with. The learned distances were taken in rooms without partitions.
func apart(p Piece, s spot, placed []anchor) float64 {
	for _, category := range partners[p.Category] {
		partner := first(placed, category)
		if partner == nil {
			continue
		}
		for i := range placed {
			if placed[i].Category == Notch && placed[i].rect.crosses(s.x, s.z, partner.x, partner.z) {
				return 12
			}
		}
	}
	return 0
}

// candidates are the legal positions of a piece. Wall pieces stay at the walls
// unless none of those positions works or a wish needs them elsewhere.
func candidates(room *Room, p Piece, placed []anchor, flexible bool) []spot {
	if !Fits(room, p) {
		return nil
	}
	blocks := exclusions(room, p.Height)
	var legal []spot
	add := func(s spot) {
		r := footprint(p.Width, p.Depth, s)
		if !r.Inside(room) || hits(r, blocks) {
			return
		}
		for i := range placed {
			if r.Intersects(placed[i].rect) {
				return
			}
		}
		legal = append(legal, s)
	}
	wall := againstWall[p.Category]
	if wall {
		wallSpots(room, p, placed, add)
	}
	alignedSpots(room, p, placed, blocks, !wall || flexible, add)
	if wall && !flexible && len(legal) > 0 {
		return legal
	}
	freeSpots(room, p, add)
	return legal
}

func milli(v float64) float64 { return math.Round(v*1000) / 1000 }

// wallSpots slides the piece along every wall with its back to it, and along
// the walls of a missing corner.
func wallSpots(room *Room, p Piece, placed []anchor, add func(spot)) {
	slide := func(rot int, from, to, fixed float64) {
		for i := range int(max(0, to-from-p.Width)/wallStep) + 1 {
			t := milli(from + p.Width/2 + float64(i)*wallStep)
			if rot%180 == 0 {
				add(spot{t, milli(fixed), rot})
			} else {
				add(spot{milli(fixed), t, rot})
			}
		}
	}
	d := p.Depth / 2
	slide(0, 0, room.Width, d)
	slide(180, 0, room.Width, room.Length-d)
	slide(90, 0, room.Length, d)
	slide(270, 0, room.Length, room.Width-d)
	for _, t := range placed {
		if t.Category == Notch {
			r := t.rect
			slide(0, r.X0, r.X1, r.Z1+d)
			slide(180, r.X0, r.X1, r.Z0-d)
			slide(90, r.Z0, r.Z1, r.X1+d)
			slide(270, r.Z0, r.Z1, r.X0-d)
		}
	}
}

// alignedSpots are exact end stops and centres, which a grid can miss.
func alignedSpots(room *Room, p Piece, placed []anchor, blocks []Rect, free bool, add func(spot)) {
	stops := slices.Clone(blocks)
	for i := range placed {
		stops = append(stops, placed[i].rect)
	}
	w := p.Width / 2
	for _, rot := range []int{0, 90, 180, 270} {
		length, across := room.Width, room.Length
		if rot%180 != 0 {
			length, across = room.Length, room.Width
		}
		fixed := p.Depth / 2
		if rot >= 180 {
			fixed = across - p.Depth/2
		}
		centres := []float64{length / 2, w, length - w}
		for _, b := range stops {
			lo, hi := b.X0, b.X1
			if rot%180 != 0 {
				lo, hi = b.Z0, b.Z1
			}
			centres = append(centres, lo-w, hi+w, (lo+hi)/2)
		}
		for _, t := range centres {
			if rot%180 == 0 {
				add(spot{t, fixed, rot})
			} else {
				add(spot{fixed, t, rot})
			}
		}
		if free {
			add(spot{room.Width / 2, room.Length / 2, rot})
		}
	}
}

// freeSpots is a grid over the floor, coarser in large rooms.
func freeSpots(room *Room, p Piece, add func(spot)) {
	step := max(freeStep, math.Round(max(room.Width, room.Length)/60*100)/100)
	for _, rot := range []int{0, 90, 180, 270} {
		w, d := size(p.Width, p.Depth, rot)
		if w > room.Width || d > room.Length {
			continue
		}
		for i := range int((room.Width-w)/step) + 1 {
			for j := range int((room.Length-d)/step) + 1 {
				add(spot{milli(w/2 + float64(i)*step), milli(d/2 + float64(j)*step), rot})
			}
		}
	}
}

// Result is a finished arrangement.
type Result struct {
	Placements []Placement `json:"placements"` // in the order they were placed
	Unplaced   []string    `json:"unplaced"`
	Missed     []string    `json:"missed"` // wishes about walls that could not be met
}

// Solve orders the pieces, arranges them and checks the result once more.
func (s *Solver) Solve(req Request) (Result, error) {
	out := Result{Placements: []Placement{}, Unplaced: []string{}}
	req.Pieces = sequence(Order(req.Pieces), req.Preferences)
	var placed []Placed
	for i, p := range s.Arrange(req) {
		if p == nil {
			out.Unplaced = append(out.Unplaced, req.Pieces[i].ID)
			continue
		}
		out.Placements = append(out.Placements, *p)
		placed = append(placed, p.Placed)
	}
	if problems := Check(&req.Room, req.Existing, placed); len(problems) > 0 {
		return Result{}, fmt.Errorf("the arrangement failed its final check: %v", problems)
	}
	out.Missed = Missed(&req.Room, placed, req.Preferences)
	return out, nil
}

// sequence places the target of a relation before the piece that relates to it.
func sequence(pieces []Piece, p Preferences) []Piece {
	pending := slices.Clone(pieces)
	out := make([]Piece, 0, len(pieces))
	for len(pending) > 0 {
		has := func(category string) bool {
			return slices.ContainsFunc(pending, func(p Piece) bool { return p.Category == category })
		}
		next := slices.IndexFunc(pending, func(piece Piece) bool {
			return !slices.ContainsFunc(p.Wishes, func(w Wish) bool {
				return w.Category == piece.Category && w.Relation != "none" && w.Target != "" && has(w.Target)
			})
		})
		next = max(next, 0)
		out = append(out, pending[next])
		pending = slices.Delete(pending, next, next+1)
	}
	return out
}
