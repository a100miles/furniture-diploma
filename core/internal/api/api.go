// Package api is the public HTTP interface of aula. Browsers talk only to it.
//
// Rooms, placement, checks, the catalogue and projects are answered here. The
// routes that need a language, embedding or vision model are forwarded to the
// Python AI service, which in turn asks this service to place furniture.
//
// Positions are metres from the back left corner. Under /v1 a rotation is
// clockwise seen from above, so 90 faces -x. The older /api contract turns the
// other way, like three.js, and is converted in shop.go.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"slices"

	"github.com/a100miles/furniture-diploma/core/internal/arrange"
	"github.com/a100miles/furniture-diploma/core/internal/designer/planner"
	"github.com/a100miles/furniture-diploma/core/internal/shop"
)

// Largest request bodies. A design carries a taste score for every product, a
// floor plan is a base64 image.
const (
	maxBody  = 4 << 20
	maxImage = 22 << 20
)

// Server holds what the handlers need. All fields but AI and Origins are required.
type Server struct {
	Designer *planner.Service
	Solver   *arrange.Solver
	Shop     *shop.Catalogue
	AI       *url.URL // the Python service; nil turns its routes off
	Origins  []string // browser origins allowed to call the service directly
}

// Handler routes all requests.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, map[string]any{"service": "ok", "products": s.Designer.Products()})
	})
	mux.HandleFunc("POST /v1/designs", s.designs)
	mux.HandleFunc("POST /v1/arrangements", s.arrangements)
	mux.HandleFunc("POST /v1/checks", s.checks)
	s.aiRoutes(mux)
	s.shopRoutes(mux)
	return s.cors(mux)
}

// cors lets the listed origins read responses, as in the FastAPI services.
func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		if origin := r.Header.Get("Origin"); origin != "" && slices.Contains(s.Origins, origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) designs(w http.ResponseWriter, r *http.Request) {
	var req planner.Request
	if !decode(w, r, &req) {
		return
	}
	resp, err := s.Designer.Design(req)
	var input planner.InputError
	switch {
	case errors.As(err, &input):
		fail(w, http.StatusUnprocessableEntity, err.Error())
	case err != nil:
		log.Printf("design failed: %v", err)
		fail(w, http.StatusInternalServerError, "the designer failed")
	default:
		reply(w, http.StatusOK, resp)
	}
}

// arrangements places pieces of known size around the furniture that is there.
func (s *Server) arrangements(w http.ResponseWriter, r *http.Request) {
	var req arrange.Request
	if !decode(w, r, &req) {
		return
	}
	if err := checkRoom(req.Room); err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := errors.Join(checkPieces(req.Pieces), checkPlaced(req.Existing), checkWishes(req.Preferences)); err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	result, err := s.Solver.Solve(req)
	if err != nil {
		log.Print(err)
		fail(w, http.StatusInternalServerError, "Layout failed its final validation. Nothing was placed.")
		return
	}
	reply(w, http.StatusOK, result)
}

// checks lists the hard rules that new pieces break.
func (s *Server) checks(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Room     arrange.Room     `json:"room"`
		Existing []arrange.Placed `json:"existing"`
		Pieces   []arrange.Placed `json:"pieces"`
	}
	if !decode(w, r, &req) {
		return
	}
	if err := errors.Join(checkRoom(req.Room), checkPlaced(req.Existing), checkPlaced(req.Pieces)); err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	reply(w, http.StatusOK, map[string][]string{"problems": arrange.Check(&req.Room, req.Existing, req.Pieces)})
}

// decode reads a JSON body or answers with the reason it cannot.
func decode(w http.ResponseWriter, r *http.Request, into any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			fail(w, http.StatusRequestEntityTooLarge, "the request is too large")
		} else {
			fail(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		}
		return false
	}
	return true
}

func fail(w http.ResponseWriter, status int, detail string) {
	reply(w, status, map[string]string{"detail": detail})
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("write response: %v", err)
	}
}

var (
	wallNames = []string{"back", "front", "left", "right"}
	locations = []string{"left_wall", "right_wall", "back_wall", "front_wall", "center", "corner", "near_window", "away_from_door", "any"}
	relations = []string{"near", "beside", "facing", "opposite", "in_front_of", "away_from", "none"}
)

// Limits keep one request from occupying the solver for long.
const (
	maxPieces   = 30
	maxExisting = 80
	maxOpenings = 32
	maxWalls    = 16
)

func within(v, low, high float64) bool { return v >= low && v <= high } // false for NaN

func checkRoom(r arrange.Room) error {
	if !within(r.Width, 1, 50) || !within(r.Length, 1, 50) || !within(r.Height, 1, 50) {
		return errors.New("room: width, length and height must be 1 to 50 m")
	}
	openings := slices.Concat(r.Doors, r.Open)
	for _, w := range r.Windows {
		if !within(w.Clearance, 0, 5) || !within(w.Sill, 0, 5) {
			return errors.New("room: window clearance and sill must be 0 to 5 m")
		}
		openings = append(openings, w.Opening)
	}
	if len(openings) > maxOpenings*2 {
		return errors.New("room: too many doors and windows")
	}
	if err := checkPartitions(r); err != nil {
		return err
	}
	for _, o := range openings {
		length := r.Length
		if o.Wall == "back" || o.Wall == "front" {
			length = r.Width
		}
		if !slices.Contains(wallNames, o.Wall) {
			return fmt.Errorf("room: unknown wall %q", o.Wall)
		}
		if !within(o.Width, .01, 50) || !within(o.Offset, o.Width/2-1e-6, length-o.Width/2+1e-6) {
			return errors.New("room: an opening extends beyond its wall")
		}
	}
	return nil
}

// checkPartitions keeps walls inside the room and doorways inside their wall.
func checkPartitions(r arrange.Room) error {
	if len(r.Walls) > maxWalls {
		return errors.New("room: too many interior walls")
	}
	for _, w := range r.Walls {
		length, across := r.Width, r.Length
		if w.Along == "z" {
			length, across = across, length
		} else if w.Along != "x" {
			return fmt.Errorf("room: an interior wall runs along x or z, not %q", w.Along)
		}
		if !within(w.At, 0, across) || !within(w.From, -1e-6, w.To) || !within(w.To, w.From+.05, length+1e-6) {
			return errors.New("room: an interior wall extends beyond the room")
		}
		if len(w.Doors) > maxOpenings {
			return errors.New("room: too many doors in an interior wall")
		}
		for _, d := range w.Doors {
			if !within(d.Width, .01, 50) || !within(d.Offset, w.From+d.Width/2-1e-6, w.To-d.Width/2+1e-6) {
				return errors.New("room: a doorway extends beyond its wall")
			}
		}
	}
	return nil
}

func checkSize(p arrange.Piece) error {
	if !within(p.Width, .01, 50) || !within(p.Depth, .01, 50) || !within(p.Height, .01, 50) {
		return fmt.Errorf("%s: width, depth and height must be positive metres", p.ID)
	}
	return nil
}

func checkPieces(pieces []arrange.Piece) error {
	if len(pieces) == 0 || len(pieces) > maxPieces {
		return fmt.Errorf("pieces: name 1 to %d", maxPieces)
	}
	for _, p := range pieces {
		if err := checkSize(p); err != nil {
			return err
		}
	}
	return nil
}

func checkPlaced(pieces []arrange.Placed) error {
	if len(pieces) > maxExisting {
		return fmt.Errorf("at most %d placed pieces", maxExisting)
	}
	for _, p := range pieces {
		if err := checkSize(p.Piece); err != nil {
			return err
		}
		if p.Rotation < 0 || p.Rotation > 270 || p.Rotation%90 != 0 {
			return fmt.Errorf("%s: rotation must be 0, 90, 180 or 270", p.ID)
		}
	}
	return nil
}

func checkWishes(p arrange.Preferences) error {
	for _, w := range p.Wishes {
		if !slices.Contains(locations, w.Location) || !slices.Contains(relations, w.Relation) {
			return fmt.Errorf("preferences: unknown location %q or relation %q", w.Location, w.Relation)
		}
	}
	return nil
}
