package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"strings"
	"time"

	"github.com/a100miles/furniture-diploma/core/internal/arrange"
)

const aiDown = "The AI service is not running."

// aiRoutes forwards what needs a model to the Python service.
func (s *Server) aiRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/health", s.health)
	forward := http.Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fail(w, http.StatusServiceUnavailable, aiDown)
	}))
	if s.AI != nil {
		forward = &httputil.ReverseProxy{
			Rewrite: func(r *httputil.ProxyRequest) {
				r.SetURL(s.AI)
				r.Out.Header.Del("Origin") // this service answers for CORS
			},
			ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
				var large *http.MaxBytesError
				switch {
				case errors.As(err, &large):
					fail(w, http.StatusRequestEntityTooLarge, "the request is too large")
				case errors.Is(r.Context().Err(), context.Canceled): // the browser left
				default:
					log.Printf("AI service: %v", err)
					fail(w, http.StatusServiceUnavailable, aiDown)
				}
			},
		}
	}
	limited := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxImage)
		forward.ServeHTTP(w, r)
	})
	for _, route := range []string{"GET /v1/health/model", "GET /v1/catalog", "GET /v1/products/{id}",
		"POST /v1/recommendations", "POST /v1/plan", "POST /v1/floorplan", "POST /v1/apartment"} {
		mux.Handle(route, limited)
	}
	mux.HandleFunc("POST /v1/layout", func(w http.ResponseWriter, r *http.Request) {
		if !s.arrangePieces(w, r) {
			limited.ServeHTTP(w, r)
		}
	})
}

// health reports the AI service together with this one. Without it the planner
// still works, only the features that need a model are off.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"ready": false, "model_available": false, "model": "", "source": "mebel_kz",
		"counts": map[string]int{}, "index_error": aiDown}
	if s.AI != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.AI.JoinPath("/v1/health").String(), nil)
		if err == nil {
			if resp, err := http.DefaultClient.Do(req); err == nil {
				defer resp.Body.Close()
				var found map[string]any
				if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&found) == nil && resp.StatusCode == http.StatusOK {
					out = found
				}
			}
		}
	}
	out["service"], out["products"] = "ok", s.Designer.Products()
	reply(w, http.StatusOK, out)
}

// arrangePieces answers a layout request that gives every piece by size and
// kind and has no instructions: no model is needed for it. It reports whether
// it answered; otherwise the body is intact for the AI service.
func (s *Server) arrangePieces(w http.ResponseWriter, r *http.Request) bool {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		fail(w, http.StatusRequestEntityTooLarge, "the request is too large")
		return true
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	var req struct {
		Room         arrange.Room    `json:"room"`
		Pieces       []arrange.Piece `json:"pieces"`
		Instructions string          `json:"instructions"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	// Anything else, also products and existing furniture, goes on unchanged.
	if dec.Decode(&req) != nil || strings.TrimSpace(req.Instructions) != "" || !knownPieces(req.Pieces) ||
		checkRoom(req.Room) != nil || checkPieces(req.Pieces) != nil {
		return false
	}
	result, err := s.Solver.Solve(arrange.Request{Room: req.Room, Pieces: req.Pieces})
	if err != nil {
		log.Print(err)
		fail(w, http.StatusInternalServerError, "Layout failed its final validation. Nothing was placed.")
		return true
	}
	type arranged struct {
		ItemID        string   `json:"item_id"`
		Width         float64  `json:"width"`
		Depth         float64  `json:"depth"`
		Height        float64  `json:"height"`
		X             float64  `json:"x"`
		Z             float64  `json:"z"`
		Rotation      int      `json:"rotation"`
		Relationships []string `json:"relationships"`
		Validation    string   `json:"validation"`
	}
	placements := []arranged{}
	for _, p := range result.Placements {
		placements = append(placements, arranged{p.ID, p.Width, p.Depth, p.Height, p.X, p.Z, p.Rotation, p.Relationships, "validated"})
	}
	status := "validated_set"
	switch {
	case len(placements) == 0:
		status = "empty"
	case len(result.Unplaced) > 0:
		status = "partial"
	}
	reply(w, http.StatusOK, map[string]any{"status": status, "placements": placements, "unplaced": result.Unplaced,
		"warnings": []string{}, "references": []string{}})
	return true
}

// knownPieces reports whether every piece has its own id and a category the
// solver knows. The AI service explains what is wrong with the others.
func knownPieces(pieces []arrange.Piece) bool {
	seen := map[string]bool{}
	for _, p := range pieces {
		if p.ID == "" || seen[p.ID] || !arrange.Known(p.Category) {
			return false
		}
		seen[p.ID] = true
	}
	return true
}
