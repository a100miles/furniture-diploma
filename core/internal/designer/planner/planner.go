// Package planner is the engine as the web planner sees it. The planner works
// in metres, names the walls of a rectangular room and turns items clockwise;
// the engine works in millimetres, numbers the walls and turns the other way.
// Every conversion between the two lives here.
//
// Both use the same axes: x to the right, z towards the viewer, the origin in
// the back left corner, a position being the centre of an item.
package planner

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/a100miles/furniture-diploma/core/internal/designer/catalog"
	"github.com/a100miles/furniture-diploma/core/internal/designer/engine"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// Span is a door, a window or an open edge: its centre and width along a wall,
// measured from the left or the back end of the wall.
type Span struct {
	Wall      string  `json:"wall"` // back | right | front | left
	Offset    float64 `json:"offset"`
	Width     float64 `json:"width"`
	Sill      float64 `json:"sill,omitempty"`      // window
	Clearance float64 `json:"clearance,omitempty"` // window: depth to keep free of anything above the sill
}

// Room is a rectangular room in metres.
type Room struct {
	Width   float64 `json:"width"`  // along x
	Length  float64 `json:"length"` // along z
	Height  float64 `json:"height"`
	Doors   []Span  `json:"doors"`
	Windows []Span  `json:"windows"`
	Open    []Span  `json:"open"` // edges without a wall
}

// Placed is an item that is already in the room and stays where it is.
type Placed struct {
	Category string  `json:"category"`
	X        float64 `json:"x"`
	Z        float64 `json:"z"`
	Rotation int     `json:"rotation"`
	Width    float64 `json:"width"`
	Depth    float64 `json:"depth"`
	Height   float64 `json:"height"`
}

// Request asks for designs of a whole room.
type Request struct {
	Room       Room     `json:"room"`
	Purpose    string   `json:"purpose"`
	Occupants  int      `json:"occupants"`
	Activities []string `json:"activities"`
	BudgetKZT  int      `json:"budget_kzt"`
	Existing   []Placed `json:"existing"`
	// Taste scores products in [0, 1] by planner id. When given, only these
	// products are used.
	Taste map[string]float64 `json:"taste"`
	Count int                `json:"count"` // designs wanted, 3 when 0
}

// Item is a product with its place in the room.
type Item struct {
	ProductID string   `json:"product_id"` // "<store>:<external id>"
	Category  string   `json:"category"`
	X         float64  `json:"x"`
	Z         float64  `json:"z"`
	Rotation  int      `json:"rotation"`
	Width     float64  `json:"width"`
	Depth     float64  `json:"depth"`
	Height    float64  `json:"height"`
	PriceKZT  int      `json:"price_kzt"`
	Reasons   []string `json:"reasons"` // where it stands, in measured values
}

// Design is one furnished room.
type Design struct {
	Label    string `json:"label"`
	Points   int    `json:"points"` // 0 to 100
	TotalKZT int    `json:"total_kzt"`
	Items    []Item `json:"items"`
}

// Response holds the complete designs, best first, or the reasons for none.
type Response struct {
	Designs  []Design `json:"designs"`
	Problems []string `json:"problems"`
}

// walls lists the planner's walls in the order of the engine's wall indices.
var walls = []string{"back", "right", "front", "left"}

// The planner calls shelving a bookshelf; every other shared name is equal.
const (
	bookshelf = "bookshelf"
	shelving  = "shelving"
)

// unsupported are engine roles that the planner has no category for.
var unsupported = []string{"dresser"}

// InputError is a request that cannot be understood, as opposed to a failure
// of the engine.
type InputError struct{ msg string }

func (e InputError) Error() string { return e.msg }

func inputErrorf(format string, args ...any) error {
	return InputError{fmt.Sprintf(format, args...)}
}

// Service designs rooms over one catalogue. It is safe for concurrent use.
type Service struct {
	kb       *kb.KB
	products []model.Product
	planner  map[string]string // engine product id -> planner id
	engine   map[string]string // planner id -> engine product id
}

// New builds the service.
func New(k *kb.KB, products []model.Product) *Service {
	s := &Service{kb: k, products: products, planner: map[string]string{}, engine: map[string]string{}}
	for _, p := range products {
		id := p.Store + ":" + p.ExternalID
		s.planner[p.ID], s.engine[id] = id, p.ID
	}
	return s
}

// Products is the size of the catalogue.
func (s *Service) Products() int { return len(s.products) }

// Design furnishes a room.
func (s *Service) Design(req Request) (Response, error) {
	in, err := s.request(req)
	if err != nil {
		return Response{}, err
	}
	src := catalog.NewFileSource(s.products)
	if req.Taste != nil {
		taste := make(map[string]float64, len(req.Taste))
		for id, v := range req.Taste {
			if known, ok := s.engine[id]; ok {
				taste[known] = v
			}
		}
		if src, err = catalog.NewTasteSource(s.products, taste); err != nil {
			return Response{}, InputError{err.Error()}
		}
	}
	resp, err := engine.Design(in, s.kb, src)
	if err != nil {
		return Response{}, err
	}
	out := Response{Designs: []Design{}, Problems: []string{}}
	for _, p := range resp.Proposals {
		if p.Complete {
			out.Designs = append(out.Designs, s.design(p))
		}
	}
	for _, d := range resp.Diagnostics {
		out.Problems = append(out.Problems, d.Text)
	}
	return out, nil
}

// request converts a planner request to an engine request.
func (s *Service) request(req Request) (engine.Request, error) {
	if !slices.Contains(s.kb.Purposes(), req.Purpose) {
		return engine.Request{}, inputErrorf("unknown purpose %q", req.Purpose)
	}
	if req.BudgetKZT <= 0 {
		return engine.Request{}, inputErrorf("the budget must be positive")
	}
	if req.Count < 0 || req.Count > 10 {
		return engine.Request{}, inputErrorf("count must be between 0 and 10")
	}
	room, err := convertRoom(req.Room)
	if err != nil {
		return engine.Request{}, err
	}
	exclude := slices.Clone(unsupported)
	for i, p := range req.Existing {
		if !positive(p.Width, p.Depth, p.Height) || !finite(p.X, p.Z) || p.Rotation%90 != 0 {
			return engine.Request{}, inputErrorf("existing item %d has no valid size or position", i)
		}
		room.Obstacles = append(room.Obstacles, obstacle(i, p))
		if r := role(p.Category); s.kb.HasRole(r) && !slices.Contains(exclude, r) {
			exclude = append(exclude, r)
		}
	}
	out := engine.Request{Room: room, K: req.Count, Brief: model.Brief{
		Purpose: req.Purpose, Occupants: req.Occupants, Activities: req.Activities,
		BudgetKZT: req.BudgetKZT, Exclude: exclude,
	}}
	for _, w := range req.Room.Windows {
		out.Search.Validator.WindowZoneMM = max(out.Search.Validator.WindowZoneMM, up(w.Clearance))
	}
	return out, nil
}

// convertRoom rounds the room down and what must stay free up, so a layout
// that fits in millimetres also fits in the planner's metres.
func convertRoom(r Room) (model.Room, error) {
	if !positive(r.Width, r.Length, r.Height) || max(r.Width, r.Length, r.Height) > 50 {
		return model.Room{}, inputErrorf("the room must be between 0 and 50 m in every dimension")
	}
	w, l := down(r.Width), down(r.Length)
	room := model.Room{Polygon: []model.Vec{{X: 0, Z: 0}, {X: w, Z: 0}, {X: w, Z: l}, {X: 0, Z: l}}, HeightMM: down(r.Height)}
	for _, part := range []struct {
		spans []Span
		base  model.Opening
	}{
		{r.Doors, model.Opening{Kind: model.OpeningDoor, Opens: "in"}},
		{r.Windows, model.Opening{Kind: model.OpeningWindow}},
		// An open edge is a way in that nothing swings from.
		{r.Open, model.Opening{Kind: model.OpeningDoor, Opens: "none"}},
	} {
		for _, s := range part.spans {
			o, err := opening(s, part.base, w, l)
			if err != nil {
				return model.Room{}, err
			}
			room.Openings = append(room.Openings, o)
		}
	}
	return room, nil
}

// opening converts a span. The engine measures along a wall clockwise, so the
// offsets of the front and the left wall run the other way.
func opening(s Span, o model.Opening, w, l int) (model.Opening, error) {
	o.Wall = slices.Index(walls, s.Wall)
	if o.Wall < 0 {
		return o, inputErrorf("unknown wall %q", s.Wall)
	}
	if !positive(s.Width) || !finite(s.Offset, s.Sill, s.Clearance) {
		return o, inputErrorf("an opening on the %s wall has no valid size", s.Wall)
	}
	o.OffsetMM = nearest(s.Offset)
	switch s.Wall {
	case "front":
		o.OffsetMM = w - o.OffsetMM
	case "left":
		o.OffsetMM = l - o.OffsetMM
	}
	// Rounding the centre may move it by half a millimetre.
	o.WidthMM = up(s.Width) + 2
	o.SillMM = down(s.Sill)
	return o, nil
}

// obstacle is the floor an existing item covers.
func obstacle(i int, p Placed) model.Obstacle {
	w, d := p.Width, p.Depth
	if turn(p.Rotation)%180 != 0 {
		w, d = d, w
	}
	return model.Obstacle{
		ID:    fmt.Sprintf("existing-%d", i),
		Rect:  model.Rect{X0: down(p.X - w/2), Z0: down(p.Z - d/2), X1: up(p.X + w/2), Z1: up(p.Z + d/2)},
		TopMM: up(p.Height),
	}
}

// design converts a proposal to planner units.
func (s *Service) design(p engine.Proposal) Design {
	out := Design{Label: p.Label, Points: p.Points, TotalKZT: p.TotalKZT, Items: []Item{}}
	reasons := map[string][]string{}
	for _, f := range p.Facts {
		if f.Kind == engine.FactPlacement || f.Kind == engine.FactRelation {
			reasons[f.Node] = append(reasons[f.Node], nameWalls(f.Text))
		}
	}
	price := map[string]int{}
	for _, it := range p.Items {
		price[it.Node] = it.PriceKZT
	}
	for _, n := range p.Graph.Nodes {
		out.Items = append(out.Items, Item{
			ProductID: s.planner[n.Product], Category: category(n.Role),
			X: metres(n.Pose.XMM), Z: metres(n.Pose.ZMM), Rotation: turn(n.Pose.RotDeg),
			Width: metres(n.DimsMM[0]), Depth: metres(n.DimsMM[1]), Height: metres(n.DimsMM[2]),
			PriceKZT: price[n.ID], Reasons: append([]string{}, reasons[n.ID]...),
		})
	}
	return out
}

// turn converts a rotation in either direction.
func turn(deg int) int { return model.NormRot(-deg) }

func role(category string) string {
	if category == bookshelf {
		return shelving
	}
	return category
}

func category(role string) string {
	if role == shelving {
		return bookshelf
	}
	return role
}

var wallNumber = regexp.MustCompile(`\bwall [0-3]\b`)

// nameWalls replaces the wall numbers of a fact by names.
func nameWalls(text string) string {
	return wallNumber.ReplaceAllStringFunc(text, func(m string) string {
		return walls[strings.TrimPrefix(m, "wall ")[0]-'0'] + " wall"
	})
}

// slack absorbs float noise: 2.3 m is 2300 mm, not 2299.
const slack = 1e-6

func down(m float64) int       { return int(math.Floor(m*1000 + slack)) }
func up(m float64) int         { return int(math.Ceil(m*1000 - slack)) }
func nearest(m float64) int    { return int(math.Round(m * 1000)) }
func metres(mm int) float64    { return float64(mm) / 1000 }
func finite(v ...float64) bool { return !slices.ContainsFunc(v, notFinite) }

func notFinite(v float64) bool { return math.IsNaN(v) || math.IsInf(v, 0) }

func positive(v ...float64) bool {
	return finite(v...) && !slices.ContainsFunc(v, func(x float64) bool { return x <= 0 })
}
