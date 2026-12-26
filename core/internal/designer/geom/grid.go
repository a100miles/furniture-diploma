package geom

import (
	"errors"
	"math"
	"sort"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// Reasons why a circulation grid cannot be built. The text is the detail
// string reported by rule H6.
var (
	ErrUnsupportedRoom = errors.New("unsupported_room")
	ErrInvalidConfig   = errors.New("invalid_config")
	ErrGridTooLarge    = errors.New("grid_too_large")
)

// maxCells bounds the grid so that a malformed room or grid size cannot
// exhaust memory.
const maxCells = 1 << 22

// Grid is the circulation grid of rule H6 (spec/validator.md, "H6 circulation").
//
// Cell (i, j) is the grid_mm square at (B.X0 + i*g, B.Z0 + j*g), where B is the
// bounding rectangle of the room. A walker position (i, j) is the block of
// k x k cells whose lowest cell is (i, j), with k = ceil(walkway / g).
//
// Typical use: build the grid once per room with NewGrid, block the fixed
// obstacles, call Freeze, then for every candidate layout call Reset, Block
// for each body, Build, and query with Flood and Accessible. None of these
// allocate after the first use, so a solver can re-block bodies cheaply.
type Grid struct {
	b       model.Rect
	cell    int
	nx, nz  int
	k       int
	base    []bool  // blocked cells that Reset restores
	blocked []bool  // current blocked cells, index j*nx + i
	sat     []int32 // summed-area table of blocked, (nx+1) x (nz+1)
	cover   []int   // scratch of maskRoom
}

// Reach is the set of walker positions connected to a door. A Reach can be
// reused for any number of Flood calls on the same grid.
type Reach struct {
	pw, ph int
	seen   []bool
	queue  []int32
}

// NewGrid builds the grid of a rectilinear room. Cells that are not entirely
// inside the room, including the partial cells at the far edge when the room
// size is not a multiple of the cell size, start blocked. cfg must have its
// defaults applied. It fails with ErrUnsupportedRoom for a room that is not
// rectilinear, ErrInvalidConfig for a non-positive grid or walkway size and
// ErrGridTooLarge when the grid would have more than 2^22 cells.
func NewGrid(room model.Room, cfg model.ValidatorConfig) (*Grid, error) {
	if len(room.Polygon) < 3 || !room.IsRectilinear() {
		return nil, ErrUnsupportedRoom
	}
	if cfg.GridMM <= 0 || cfg.WalkwayMM <= 0 {
		return nil, ErrInvalidConfig
	}
	b := room.Bounds()
	g := &Grid{b: b, cell: cfg.GridMM, k: ceilDiv(cfg.WalkwayMM, cfg.GridMM)}
	g.nx, g.nz = ceilDiv(b.X1-b.X0, g.cell), ceilDiv(b.Z1-b.Z0, g.cell)
	if g.nx > maxCells || g.nz > maxCells || (g.nz > 0 && g.nx > maxCells/g.nz) {
		return nil, ErrGridTooLarge
	}
	n := g.nx * g.nz
	g.base, g.blocked = make([]bool, n), make([]bool, n)
	g.sat = make([]int32, (g.nx+1)*(g.nz+1))
	g.cover = make([]int, g.nx)
	g.maskRoom(room.Polygon)
	copy(g.blocked, g.base)
	return g, nil
}

// maskRoom blocks every cell that is not entirely inside the polygon.
//
// For a rectilinear polygon the cross-section at a height z is a set of
// intervals bounded by the vertical edges that span z, and it changes only at
// vertex heights. Each grid row is split at the vertex heights inside it; a
// cell is inside iff every band of the row has an interval that covers it.
func (g *Grid) maskRoom(poly []model.Vec) {
	type vedge struct{ x, z0, z1 int }
	var edges []vedge
	zs := make([]int, 0, len(poly))
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		zs = append(zs, a.Z)
		if a.X == b.X && a.Z != b.Z {
			edges = append(edges, vedge{a.X, min(a.Z, b.Z), max(a.Z, b.Z)})
		}
	}
	sort.Ints(zs)
	for i := range g.base {
		g.base[i] = true
	}
	fullX, fullZ := (g.b.X1-g.b.X0)/g.cell, (g.b.Z1-g.b.Z0)/g.cell
	var xs []int
	for j := 0; j < fullZ; j++ {
		zl := g.b.Z0 + j*g.cell
		zh := zl + g.cell
		clear(g.cover)
		bands := 0
		lo := zl
		for idx := 0; idx <= len(zs); idx++ {
			hi := zh
			if idx < len(zs) {
				hi = zs[idx]
				if hi <= lo || hi >= zh {
					continue
				}
			}
			xs = xs[:0]
			for _, e := range edges {
				if e.z0 <= lo && hi <= e.z1 {
					xs = append(xs, e.x)
				}
			}
			sort.Ints(xs)
			for p := 0; p+1 < len(xs); p += 2 {
				i0 := max(0, ceilDiv(xs[p]-g.b.X0, g.cell))
				i1 := min(fullX, floorDiv(xs[p+1]-g.b.X0, g.cell))
				for i := i0; i < i1; i++ {
					g.cover[i]++
				}
			}
			bands++
			lo = hi
		}
		for i := 0; i < fullX; i++ {
			g.base[j*g.nx+i] = g.cover[i] != bands
		}
	}
}

// Freeze records the currently blocked cells as the baseline that Reset
// returns to. Call it after blocking fixed obstacles.
func (g *Grid) Freeze() { copy(g.base, g.blocked) }

// Reset unblocks everything that was blocked after the last Freeze (or after
// NewGrid when Freeze was never called).
func (g *Grid) Reset() { copy(g.blocked, g.base) }

// Block blocks every cell that overlaps the shape with positive area. For a
// quad the cell test is conservative: it uses the separating axis test with
// tolerance 0, so it blocks at least every cell that the 0.5 mm rule would.
func (g *Grid) Block(s Shape) {
	if s.Exact {
		g.blockRect(s.R)
		return
	}
	x0, z0, x1, z1 := s.Bounds()
	c := float64(g.cell)
	i0 := max(0, int(math.Floor((x0-float64(g.b.X0))/c)))
	i1 := min(g.nx, int(math.Ceil((x1-float64(g.b.X0))/c)))
	j0 := max(0, int(math.Floor((z0-float64(g.b.Z0))/c)))
	j1 := min(g.nz, int(math.Ceil((z1-float64(g.b.Z0))/c)))
	for j := j0; j < j1; j++ {
		for i := i0; i < i1; i++ {
			if quadsOverlap(g.cellShape(i, j, 1).Quad(), s.Q, 0) {
				g.blocked[j*g.nx+i] = true
			}
		}
	}
}

func (g *Grid) blockRect(r model.Rect) {
	if IsEmpty(r) {
		return
	}
	i0 := max(0, floorDiv(r.X0-g.b.X0, g.cell))
	i1 := min(g.nx, ceilDiv(r.X1-g.b.X0, g.cell))
	j0 := max(0, floorDiv(r.Z0-g.b.Z0, g.cell))
	j1 := min(g.nz, ceilDiv(r.Z1-g.b.Z0, g.cell))
	for j := j0; j < j1; j++ {
		row := g.blocked[j*g.nx : (j+1)*g.nx]
		for i := i0; i < i1; i++ {
			row[i] = true
		}
	}
}

// cellShape is the exact square of size*cell millimetres whose lowest cell is (i, j).
func (g *Grid) cellShape(i, j, size int) Shape {
	x, z := g.b.X0+i*g.cell, g.b.Z0+j*g.cell
	return ExactShape(model.Rect{X0: x, Z0: z, X1: x + size*g.cell, Z1: z + size*g.cell})
}

// Build computes the summed-area table. Call it after the last Block and
// before Flood or Accessible.
func (g *Grid) Build() {
	w := g.nx + 1
	for j := 0; j < g.nz; j++ {
		run := int32(0)
		for i := 0; i < g.nx; i++ {
			if g.blocked[j*g.nx+i] {
				run++
			}
			g.sat[(j+1)*w+i+1] = g.sat[j*w+i+1] + run
		}
	}
}

// passable reports whether the walker position (i, j) has no blocked cell.
func (g *Grid) passable(i, j int) bool {
	w, k := g.nx+1, g.k
	return g.sat[(j+k)*w+i+k]-g.sat[j*w+i+k]-g.sat[(j+k)*w+i]+g.sat[j*w+i] == 0
}

// Flood fills r with the positions connected (4-neighbourhood) to a seed. The
// seeds are the passable positions whose square lies inside the seed
// rectangle. It reports whether there is at least one seed.
func (g *Grid) Flood(seed model.Rect, r *Reach) bool {
	r.reset(g.nx-g.k+1, g.nz-g.k+1)
	if r.pw <= 0 || r.ph <= 0 {
		return false
	}
	i0, i1 := max(0, ceilDiv(seed.X0-g.b.X0, g.cell)), min(r.pw-1, floorDiv(seed.X1-g.b.X0, g.cell)-g.k)
	j0, j1 := max(0, ceilDiv(seed.Z0-g.b.Z0, g.cell)), min(r.ph-1, floorDiv(seed.Z1-g.b.Z0, g.cell)-g.k)
	for j := j0; j <= j1; j++ {
		for i := i0; i <= i1; i++ {
			if g.passable(i, j) {
				r.visit(i, j)
			}
		}
	}
	found := len(r.queue) > 0
	for head := 0; head < len(r.queue); head++ {
		i, j := int(r.queue[head])%r.pw, int(r.queue[head])/r.pw
		g.visitIfPassable(r, i-1, j)
		g.visitIfPassable(r, i+1, j)
		g.visitIfPassable(r, i, j-1)
		g.visitIfPassable(r, i, j+1)
	}
	return found
}

func (g *Grid) visitIfPassable(r *Reach, i, j int) {
	if i >= 0 && j >= 0 && i < r.pw && j < r.ph && !r.seen[j*r.pw+i] && g.passable(i, j) {
		r.visit(i, j)
	}
}

// Accessible reports whether some position of r has a square that overlaps
// the shape with positive area (the access test of H6).
func (g *Grid) Accessible(r *Reach, s Shape) bool {
	if r.pw <= 0 || r.ph <= 0 {
		return false
	}
	x0, z0, x1, z1 := s.Bounds()
	c := float64(g.cell)
	i0 := max(0, int(math.Floor((x0-float64(g.b.X0))/c))-g.k+1)
	i1 := min(r.pw-1, int(math.Ceil((x1-float64(g.b.X0))/c))-1)
	j0 := max(0, int(math.Floor((z0-float64(g.b.Z0))/c))-g.k+1)
	j1 := min(r.ph-1, int(math.Ceil((z1-float64(g.b.Z0))/c))-1)
	for j := j0; j <= j1; j++ {
		for i := i0; i <= i1; i++ {
			if r.seen[j*r.pw+i] && Overlap(s, g.cellShape(i, j, g.k)) {
				return true
			}
		}
	}
	return false
}

// reset prepares r for a grid with pw x ph positions, reusing its storage.
func (r *Reach) reset(pw, ph int) {
	r.pw, r.ph = pw, ph
	r.queue = r.queue[:0]
	if pw <= 0 || ph <= 0 {
		return
	}
	n := pw * ph
	if cap(r.seen) < n {
		r.seen = make([]bool, n)
		return
	}
	r.seen = r.seen[:n]
	clear(r.seen)
}

func (r *Reach) visit(i, j int) {
	r.seen[j*r.pw+i] = true
	r.queue = append(r.queue, int32(j*r.pw+i))
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

func ceilDiv(a, b int) int { return -floorDiv(-a, b) }
