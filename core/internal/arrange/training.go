package arrange

import (
	"math"
	"math/rand/v2"
	"slices"
)

// Furnished is a real room with its furniture in the solver's convention.
type Furnished struct {
	Kind   string      `json:"kind"`
	Room   Room        `json:"room"`
	Pieces []Positions `json:"pieces"`
}

// Positions is a piece where the designer put it.
type Positions struct {
	Category string  `json:"category"`
	X        float64 `json:"x"`
	Z        float64 `json:"z"`
	Rotation int     `json:"rotation"`
	Width    float64 `json:"width"`
	Depth    float64 `json:"depth"`
	Height   float64 `json:"height"`
}

func (p Positions) anchor() anchor {
	s := spot{p.X, p.Z, p.Rotation}
	return anchor{Piece{ID: p.Category, Category: p.Category, Width: p.Width, Depth: p.Depth, Height: p.Height}, s,
		footprint(p.Width, p.Depth, s)}
}

// decision is one placement a designer made: the piece, what stood there
// before it in the solver's order, and where pieces of its kind went.
type decision struct {
	piece   Piece
	placed  []anchor
	answers []spot
	legal   []spot
}

// snap is how far the nearest candidate may be from the designer's position.
const snap = .3

// decisions replays a room in the solver's order. The designer's position is
// replaced by the nearest candidate, so the model cannot learn to recognise it
// by not lying on the solver's grid.
func decisions(f Furnished, drop float64, rng *rand.Rand) []decision {
	var fixed, movable []anchor
	for _, p := range f.Pieces {
		if a := p.anchor(); p.Category == Notch || p.Category == Block {
			fixed = append(fixed, a)
		} else {
			movable = append(movable, a)
		}
	}
	rank := func(a anchor) int { return slices.Index(order, a.Category) }
	slices.SortStableFunc(movable, func(a, b anchor) int {
		if d := rank(a) - rank(b); d != 0 {
			return d
		}
		return int(math.Copysign(1, b.Width*b.Depth-a.Width*a.Depth))
	})
	// Designers do stand beds and sofas at windows, so here a window is
	// something to learn from rather than a rule.
	room := f.Room
	room.Windows = slices.Clone(room.Windows)
	for i := range room.Windows {
		room.Windows[i].Clearance = 0
	}
	var out []decision
	for i, a := range movable {
		placed := slices.Clone(fixed)
		for _, b := range movable[:i] {
			if rng.Float64() >= drop {
				placed = append(placed, b)
			}
		}
		// Pieces overlap a little: a chair under a desk, bedding over a nightstand.
		var legal []spot
		tight := slices.Clone(placed)
		for k := range tight {
			if tight[k].Category != Notch {
				r := &tight[k].rect
				sx, sz := min(.12, (r.X1-r.X0)/4), min(.12, (r.Z1-r.Z0)/4)
				*r = Rect{r.X0 + sx, r.Z0 + sz, r.X1 - sx, r.Z1 - sz}
			}
		}
		legal = candidates(&room, a.Piece, tight, false)
		if len(legal) < 8 {
			continue
		}
		var answers []spot
		for _, b := range movable[i:] {
			if b.Category != a.Category || math.Abs(b.Width-a.Width) > .15*a.Width+.05 {
				continue
			}
			best, at := snap, spot{}
			for _, s := range legal {
				if s.rot == b.rot {
					if d := math.Hypot(s.x-b.x, s.z-b.z); d < best {
						best, at = d, s
					}
				}
			}
			if best < snap {
				answers = append(answers, at)
			}
		}
		if len(answers) > 0 {
			out = append(out, decision{a.Piece, placed, answers, legal})
		}
	}
	return out
}

// Sample is one training example: features of some legal positions and how
// close each is to the designer's, as weights that sum to one. A negative
// weight marks padding.
type Sample struct {
	Category int
	X        [][Features]float32
	Target   []float32
}

// Samples draws k positions per decision: those around the designer's choice
// and random others from the whole room.
func Samples(f Furnished, k int, rng *rand.Rand) []Sample {
	var out []Sample
	for _, d := range decisions(f, .15, rng) {
		weight := make([]float64, len(d.legal))
		for i, s := range d.legal {
			for _, a := range d.answers {
				if s.rot == a.rot {
					weight[i] = max(weight[i], math.Exp(-(math.Pow(s.x-a.x, 2)+math.Pow(s.z-a.z, 2))/(2*.15*.15)))
				}
			}
		}
		pick := rng.Perm(len(d.legal))
		slices.SortStableFunc(pick, func(a, b int) int {
			// A quarter of the sample is close to an answer, the rest is random.
			wa, wb := weight[a] > .1, weight[b] > .1
			if wa == wb {
				return 0
			}
			if wa {
				return -1
			}
			return 1
		})
		near := 0
		for near < len(pick) && weight[pick[near]] > .1 {
			near++
		}
		take := min(near, k/4)
		// The best answer itself must be in the sample.
		top := 0
		for i := range near {
			if weight[pick[i]] > weight[pick[top]] {
				top = i
			}
		}
		pick[0], pick[top] = pick[top], pick[0]
		chosen := append(slices.Clone(pick[:take]), pick[near:min(len(pick), near+k-take)]...)
		sample := Sample{slices.Index(order, d.piece.Category), make([][Features]float32, k), make([]float32, k)}
		sum := 0.
		for _, i := range chosen {
			sum += weight[i]
		}
		for j := len(chosen); j < k; j++ {
			sample.Target[j] = -1
		}
		for j, i := range chosen {
			s := d.legal[i]
			describe(d.piece, s, footprint(d.piece.Width, d.piece.Depth, s), &f.Room, d.placed, sample.X[j][:])
			sample.Target[j] = float32(weight[i] / sum)
		}
		out = append(out, sample)
	}
	return out
}

// Verdict compares one ranking with the designer's choice.
type Verdict struct {
	Category string
	Distance float64 // from the first choice to the nearest answer, any rotation
	Turned   bool    // first choice faces another way
	Rank     float64 // share of legal positions ranked above the answer
}

// Judge ranks every legal position of every decision with this solver.
func (s *Solver) Judge(f Furnished) []Verdict {
	var out []Verdict
	rng := rand.New(rand.NewPCG(29, 0))
	doors, distances, paths := f.Room.DoorZones(), s.Spacing.gaps(), lanes(&f.Room)
	for _, d := range decisions(f, 0, rng) {
		value := make([]float64, len(d.legal))
		var x [Features]float32
		top := 0
		for i, at := range d.legal {
			r := footprint(d.piece.Width, d.piece.Depth, at)
			value[i] = s.Rules*rules(d.piece, at, r, &f.Room, d.placed, doors, distances) +
				circulation(d.piece, at, r, &f.Room, d.placed, paths)
			if s.Model != nil {
				describe(d.piece, at, r, &f.Room, d.placed, x[:])
				value[i] += s.Weight * s.Model.score(x[:])
			}
			if value[i] > value[top] {
				top = i
			}
		}
		v := Verdict{Category: d.piece.Category, Distance: math.Inf(1), Rank: 1}
		for _, a := range d.answers {
			at := slices.Index(d.legal, a)
			above := 0
			for i := range value {
				if value[i] > value[at] {
					above++
				}
			}
			v.Rank = min(v.Rank, float64(above)/float64(len(value)))
			if dist := math.Hypot(a.x-d.legal[top].x, a.z-d.legal[top].z); dist < v.Distance {
				v.Distance, v.Turned = dist, a.rot != d.legal[top].rot
			}
		}
		out = append(out, v)
	}
	return out
}
