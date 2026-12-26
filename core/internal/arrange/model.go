package arrange

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"slices"
)

// modelData is written by ai/training/train_layout.py.
//
//go:embed data/placement_model.json
var modelData []byte

// Features is the length of the vector that describes one position.
const Features = 3 + 4 + 2 + 4 + 4 + 1 + 6*10 + 10

// notch is a missing corner of a room that is not a rectangle, block another
// thing on the floor. Both occur only in training rooms.
const (
	Notch = "notch"
	Block = "block"
)

// layer is one fully connected layer.
type layer struct {
	W [][]float32 `json:"w"` // out x in
	B []float32   `json:"b"`
}

// Model ranks positions by where designers put the same kind of piece. Its
// output only has meaning relative to other positions of one piece.
type Model struct {
	Source  string    `json:"source"`
	License string    `json:"license"`
	Mean    []float32 `json:"mean"`
	Scale   []float32 `json:"scale"`
	Layers  []layer   `json:"layers"`

	quick []columns
}

// columns is a layer stored by input, so inputs that are zero cost nothing:
// most features describe furniture that is not in the room.
type columns struct {
	w    []float32 // in x out
	bias []float32
}

// widest is the largest layer the buffers of score can hold.
const widest = 256

// LoadModel reads the committed weights.
func LoadModel() (*Model, error) { return ParseModel(modelData) }

// ParseModel reads weights and checks that every layer fits the next.
func ParseModel(data []byte) (*Model, error) {
	var m Model
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("placement model: %w", err)
	}
	in := Features
	if len(m.Mean) != in || len(m.Scale) != in || len(m.Layers) == 0 {
		return nil, fmt.Errorf("placement model: made for %d features, the solver has %d", len(m.Mean), in)
	}
	for i, l := range m.Layers {
		if len(l.W) == 0 || len(l.W) != len(l.B) {
			return nil, fmt.Errorf("placement model: layer %d is malformed", i)
		}
		for _, row := range l.W {
			if len(row) != in {
				return nil, fmt.Errorf("placement model: layer %d expects %d inputs, got %d", i, in, len(row))
			}
		}
		in = len(l.W)
	}
	if in != 1 {
		return nil, fmt.Errorf("placement model: must end in one value, not %d", in)
	}
	for i, l := range m.Layers {
		if len(l.B) > widest {
			return nil, fmt.Errorf("placement model: layer %d is wider than %d", i, widest)
		}
		in, out := len(l.W[0]), len(l.B)
		c := columns{make([]float32, in*out), slices.Clone(l.B)}
		for j, row := range l.W {
			for k, w := range row {
				if i == 0 { // fold the normalisation of the inputs into the weights
					w *= m.Scale[k]
					c.bias[j] -= w * m.Mean[k]
				}
				c.w[k*out+j] = w
			}
		}
		m.quick = append(m.quick, c)
	}
	return &m, nil
}

// score runs the network on one position.
func (m *Model) score(x []float32) float64 {
	var buffers [2][widest]float32
	for i, l := range m.quick {
		out := buffers[i%2][:len(l.bias)]
		copy(out, l.bias)
		for k, v := range x {
			// Inputs below zero are what the last layer's ReLU removes.
			if v == 0 || i > 0 && v < 0 {
				continue
			}
			column := l.w[k*len(out):][:len(out)]
			for j, w := range column {
				out[j] += w * v
			}
		}
		x = out
	}
	return float64(x[0])
}

// describe writes the features of a position: the piece, its distance to the
// walls around it, the nearest door and window, and the nearest piece of every
// category, all as seen from the piece itself.
func describe(p Piece, s spot, r Rect, room *Room, placed []anchor, out []float32) {
	for i := range out {
		out[i] = 0
	}
	fx, fz := front(s.rot)
	rx, rz := -fz, fx // right-hand side
	i := 0
	put := func(v float64) { out[i] = float32(v); i++ }
	put(p.Width)
	put(p.Depth)
	put(p.Height)
	for _, d := range [4][2]float64{{-fx, -fz}, {fx, fz}, {-rx, -rz}, {rx, rz}} {
		put(min(solidGap(r, d[0], d[1], room, placed), 6) / 3)
	}
	put((math.Abs(fx)*room.Width + math.Abs(fz)*room.Length) / 5)
	put((math.Abs(rx)*room.Width + math.Abs(rz)*room.Length) / 5)
	nearest := func(n int, at func(int) Opening) {
		best, bx, bz := math.Inf(1), 0., 0.
		for k := range n {
			x, z := room.point(at(k))
			if d := math.Hypot(x-s.x, z-s.z); d < best {
				best, bx, bz = d, x-s.x, z-s.z
			}
		}
		if n == 0 {
			i += 4
			return
		}
		put(1)
		put((bx*fx + bz*fz) / 3)
		put((bx*rx + bz*rz) / 3)
		put(best / 3)
	}
	nearest(len(room.Doors), func(k int) Opening { return room.Doors[k] })
	nearest(len(room.Windows), func(k int) Opening { return room.Windows[k].Opening })
	ahead := 3.
	zone := frontZone(r, s.rot, ahead)
	for _, t := range placed {
		if t.Category != Notch && zone.Intersects(t.rect) {
			gap := math.Abs((t.x-s.x)*fx+(t.z-s.z)*fz) - half(r, fx, fz) - half(t.rect, fx, fz)
			ahead = min(ahead, max(0, gap))
		}
	}
	put(ahead / 3)
	for _, category := range order {
		var t *anchor
		best := math.Inf(1)
		for k := range placed {
			if placed[k].Category != category {
				continue
			}
			if d := math.Hypot(placed[k].x-s.x, placed[k].z-s.z); d < best {
				best, t = d, &placed[k]
			}
		}
		if t == nil {
			i += 6
			continue
		}
		dx, dz := t.x-s.x, t.z-s.z
		tx, tz := front(t.rot)
		gapX := max(0, max(r.X0, t.rect.X0)-min(r.X1, t.rect.X1))
		gapZ := max(0, max(r.Z0, t.rect.Z0)-min(r.Z1, t.rect.Z1))
		put(1)
		put((dx*fx + dz*fz) / 3)
		put((dx*rx + dz*rz) / 3)
		put(math.Hypot(gapX, gapZ) / 3)
		put(tx*fx + tz*fz)
		put(tx*rx + tz*rz)
	}
	if k := slices.Index(order, p.Category); k >= 0 {
		out[i+k] = 1
	}
}

// solidGap is the free distance from a footprint to the wall in one direction.
func solidGap(r Rect, dx, dz float64, room *Room, placed []anchor) float64 {
	var gap float64
	beam := r
	switch {
	case dx > 0:
		gap = room.Width - r.X1
		beam.X0, beam.X1 = r.X1, room.Width
	case dx < 0:
		gap = r.X0
		beam.X0, beam.X1 = 0, r.X0
	case dz > 0:
		gap = room.Length - r.Z1
		beam.Z0, beam.Z1 = r.Z1, room.Length
	default:
		gap = r.Z0
		beam.Z0, beam.Z1 = 0, r.Z0
	}
	for _, t := range placed {
		if t.Category != Notch || !beam.Intersects(t.rect) {
			continue
		}
		switch {
		case dx > 0:
			gap = min(gap, t.rect.X0-r.X1)
		case dx < 0:
			gap = min(gap, r.X0-t.rect.X1)
		case dz > 0:
			gap = min(gap, t.rect.Z0-r.Z1)
		default:
			gap = min(gap, r.Z0-t.rect.Z1)
		}
	}
	return max(0, gap)
}
