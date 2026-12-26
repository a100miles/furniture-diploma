package api

import (
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"unicode/utf8"

	"github.com/a100miles/furniture-diploma/core/internal/arrange"
	"github.com/a100miles/furniture-diploma/core/internal/shop"
)

// The /api contract of the first prototype: catalogue, rule-based
// recommendations, layout, validation and projects.

type door struct {
	Wall   string   `json:"wall"`
	Offset float64  `json:"offset"`
	Width  *float64 `json:"width"`
}

type room struct {
	Width  float64  `json:"width"`
	Length float64  `json:"length"`
	Height *float64 `json:"height"`
	Doors  []door   `json:"doors"`
}

type placement struct {
	ItemID   string  `json:"item_id"`
	X        float64 `json:"x"`
	Z        float64 `json:"z"`
	Rotation int     `json:"rotation"` // counter-clockwise: 90 faces +x
}

type violation struct {
	Kind    string   `json:"kind"` // overlap | out_of_bounds | door_blocked | unknown_item
	ItemIDs []string `json:"item_ids"`
	Message string   `json:"message"`
}

type project struct {
	Name       string      `json:"name"`
	Room       room        `json:"room"`
	Placements []placement `json:"placements"`
	Style      *string     `json:"style"`
	Budget     *int        `json:"budget"`
}

type storedProject struct {
	project
	ID string `json:"id"`
}

// projects live in memory until the database arrives with DIP-17.
type projects struct {
	sync.RWMutex
	byID map[string]storedProject
}

func (s *Server) shopRoutes(mux *http.ServeMux) {
	saved := &projects{byID: map[string]storedProject{}}
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/catalog", s.catalog)
	mux.HandleFunc("GET /api/catalog/categories", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, s.Shop.Categories())
	})
	mux.HandleFunc("GET /api/catalog/{id}", func(w http.ResponseWriter, r *http.Request) {
		if item, ok := s.Shop.Get(r.PathValue("id")); ok {
			reply(w, http.StatusOK, item)
			return
		}
		fail(w, http.StatusNotFound, "Item not found")
	})
	mux.HandleFunc("POST /api/recommendations", s.recommendations)
	mux.HandleFunc("POST /api/layout", func(w http.ResponseWriter, r *http.Request) {
		if out, ok := s.layout(w, r); ok {
			reply(w, http.StatusOK, out)
		}
	})
	mux.HandleFunc("POST /api/layout/csv", s.layoutCSV)
	mux.HandleFunc("POST /api/validate", s.validate)
	mux.HandleFunc("POST /api/projects", saved.create)
	mux.HandleFunc("GET /api/projects/{id}", saved.get)
	mux.HandleFunc("PUT /api/projects/{id}", saved.update)
}

func (s *Server) catalog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := shop.Filter{Category: q.Get("category"), Style: q.Get("style")}
	if f.Style != "" && !slices.Contains(shop.Styles, f.Style) {
		fail(w, http.StatusUnprocessableEntity, "unknown style")
		return
	}
	if v := q.Get("max_price"); v != "" {
		price, err := strconv.Atoi(v)
		if err != nil || price < 0 {
			fail(w, http.StatusUnprocessableEntity, "max_price must be a whole number of tenge")
			return
		}
		f.MaxPrice = &price
	}
	reply(w, http.StatusOK, s.Shop.Search(f))
}

func (s *Server) recommendations(w http.ResponseWriter, r *http.Request) {
	req := struct {
		Room       room     `json:"room"`
		RoomType   string   `json:"room_type"`
		Style      string   `json:"style"`
		Budget     int      `json:"budget"`
		Categories []string `json:"categories"`
		TopK       int      `json:"top_k"`
	}{RoomType: "living_room", TopK: 3}
	if !decode(w, r, &req) {
		return
	}
	usual, known := shop.RoomTypes[req.RoomType]
	err := req.Room.fill()
	switch {
	case err != nil:
	case !known:
		err = fmt.Errorf("unknown room_type %q", req.RoomType)
	case !slices.Contains(shop.Styles, req.Style):
		err = fmt.Errorf("unknown style %q", req.Style)
	case req.Budget <= 0:
		err = fmt.Errorf("budget must be positive")
	case req.TopK < 1 || req.TopK > 10:
		err = fmt.Errorf("top_k must be 1 to 10")
	}
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if len(req.Categories) == 0 {
		req.Categories = usual
	}
	reply(w, http.StatusOK, s.Shop.Recommend(shop.Query{Width: req.Room.Width, Length: req.Room.Length, Style: req.Style,
		Budget: req.Budget, Categories: req.Categories, Top: req.TopK}))
}

type layoutResponse struct {
	Placements []placement `json:"placements"`
	Unplaced   []string    `json:"unplaced"`
	Violations []violation `json:"violations"`
}

func (s *Server) layout(w http.ResponseWriter, r *http.Request) (layoutResponse, bool) {
	var req struct {
		Room    room     `json:"room"`
		ItemIDs []string `json:"item_ids"`
	}
	if !decode(w, r, &req) {
		return layoutResponse{}, false
	}
	if err := req.Room.fill(); err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return layoutResponse{}, false
	}
	out := layoutResponse{[]placement{}, []string{}, []violation{}}
	var pieces []arrange.Piece
	for _, id := range req.ItemIDs {
		if item, ok := s.Shop.Get(id); ok {
			pieces = append(pieces, arrange.Piece{ID: id, Category: item.Category, Width: item.Width, Depth: item.Depth, Height: item.Height})
		} else {
			out.Unplaced = append(out.Unplaced, id)
		}
	}
	if len(pieces) == 0 {
		return out, true
	}
	if err := checkPieces(pieces); err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return layoutResponse{}, false
	}
	result, err := s.Solver.Solve(arrange.Request{Room: req.Room.plan(), Pieces: pieces})
	if err != nil {
		fail(w, http.StatusInternalServerError, "Layout failed its final validation. Nothing was placed.")
		return layoutResponse{}, false
	}
	for _, p := range result.Placements {
		out.Placements = append(out.Placements, placement{p.ID, p.X, p.Z, arrange.Flip(p.Rotation)})
	}
	out.Unplaced = append(out.Unplaced, result.Unplaced...)
	out.Violations = s.violations(req.Room, out.Placements)
	return out, true
}

// layoutCSV has one row per requested item: its placement, or "unplaced".
func (s *Server) layoutCSV(w http.ResponseWriter, r *http.Request) {
	out, ok := s.layout(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="layout_run.csv"`)
	table := csv.NewWriter(w)
	number := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	table.Write([]string{"item_id", "status", "x", "z", "rotation"})
	for _, p := range out.Placements {
		table.Write([]string{p.ItemID, "placed", number(p.X), number(p.Z), strconv.Itoa(p.Rotation)})
	}
	for _, id := range out.Unplaced {
		table.Write([]string{id, "unplaced", "", "", ""})
	}
	table.Flush()
}

func (s *Server) validate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Room       room        `json:"room"`
		Placements []placement `json:"placements"`
	}
	if !decode(w, r, &req) {
		return
	}
	if err := req.Room.fill(); err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	reply(w, http.StatusOK, s.violations(req.Room, req.Placements))
}

// violations names every broken rule in a layout the user made.
func (s *Server) violations(in room, placements []placement) []violation {
	out := []violation{}
	plan := in.plan()
	type body struct {
		id   string
		rect arrange.Rect
	}
	var bodies []body
	for _, p := range placements {
		item, ok := s.Shop.Get(p.ItemID)
		if !ok {
			out = append(out, violation{"unknown_item", []string{p.ItemID}, "Unknown item " + p.ItemID})
			continue
		}
		rect := arrange.Placed{Piece: arrange.Piece{Width: item.Width, Depth: item.Depth}, X: p.X, Z: p.Z, Rotation: arrange.Flip(p.Rotation)}.Rect()
		bodies = append(bodies, body{p.ItemID, rect})
		if !rect.Inside(&plan) {
			out = append(out, violation{"out_of_bounds", []string{p.ItemID}, item.Name + " is outside the room"})
		}
		for _, zone := range plan.DoorZones() {
			if rect.Intersects(zone) {
				out = append(out, violation{"door_blocked", []string{p.ItemID}, item.Name + " blocks a door"})
			}
		}
	}
	for i, a := range bodies {
		for _, b := range bodies[i+1:] {
			if a.rect.Intersects(b.rect) {
				out = append(out, violation{"overlap", []string{a.id, b.id}, a.id + " overlaps " + b.id})
			}
		}
	}
	return out
}

func (p *projects) create(w http.ResponseWriter, r *http.Request) {
	in, ok := readProject(w, r)
	if !ok {
		return
	}
	id := make([]byte, 16)
	rand.Read(id)
	stored := storedProject{in, hex.EncodeToString(id)}
	p.Lock()
	p.byID[stored.ID] = stored
	p.Unlock()
	reply(w, http.StatusCreated, stored)
}

func (p *projects) get(w http.ResponseWriter, r *http.Request) {
	p.RLock()
	stored, ok := p.byID[r.PathValue("id")]
	p.RUnlock()
	if !ok {
		fail(w, http.StatusNotFound, "Project not found")
		return
	}
	reply(w, http.StatusOK, stored)
}

func (p *projects) update(w http.ResponseWriter, r *http.Request) {
	in, ok := readProject(w, r)
	if !ok {
		return
	}
	stored := storedProject{in, r.PathValue("id")}
	p.Lock()
	_, found := p.byID[stored.ID]
	if found {
		p.byID[stored.ID] = stored
	}
	p.Unlock()
	if !found {
		fail(w, http.StatusNotFound, "Project not found")
		return
	}
	reply(w, http.StatusOK, stored)
}

func readProject(w http.ResponseWriter, r *http.Request) (project, bool) {
	var in project
	if !decode(w, r, &in) {
		return in, false
	}
	err := in.Room.fill()
	switch {
	case err != nil:
	case in.Name == "" || utf8.RuneCountInString(in.Name) > 100:
		err = fmt.Errorf("name must have 1 to 100 characters")
	case in.Style != nil && !slices.Contains(shop.Styles, *in.Style):
		err = fmt.Errorf("unknown style %q", *in.Style)
	}
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return in, false
	}
	if in.Placements == nil {
		in.Placements = []placement{}
	}
	return in, true
}

// fill sets the defaults and rejects sizes the prototype does not support.
func (r *room) fill() error {
	height, width := 2.7, .9
	if r.Height == nil {
		r.Height = &height
	}
	if !within(r.Width, 2, 10) || !within(r.Length, 2, 10) || !within(*r.Height, 2.2, 4) {
		return fmt.Errorf("room: width and length must be 2 to 10 m, height 2.2 to 4 m")
	}
	if r.Doors == nil {
		r.Doors = []door{}
	}
	for i := range r.Doors {
		d := &r.Doors[i]
		if d.Width == nil {
			d.Width = &width
		}
		if !slices.Contains(wallNames, d.Wall) || !within(d.Offset, 0, 10) || *d.Width <= .4 || *d.Width > 2 {
			return fmt.Errorf("room: door %d needs a wall, an offset and a width of 0.4 to 2 m", i+1)
		}
	}
	return nil
}

func (r room) plan() arrange.Room {
	out := arrange.Room{Width: r.Width, Length: r.Length, Height: *r.Height}
	for _, d := range r.Doors {
		out.Doors = append(out.Doors, arrange.Opening{Wall: d.Wall, Offset: d.Offset, Width: *d.Width})
	}
	return out
}
