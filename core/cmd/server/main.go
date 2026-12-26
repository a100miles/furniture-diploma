// Command server offers the room designer over HTTP to the AI service.
//
//	go run ./cmd/server
//	curl 127.0.0.1:8080/v1/health
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/a100miles/furniture-diploma/core/internal/designer/catalog"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/planner"
)

// maxBody leaves room for a taste score for every product of a catalogue.
const maxBody = 4 << 20

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on")
	path := flag.String("catalog", "../pipeline/data/mebel_kz.enriched.json", "enriched catalogue file")
	flag.Parse()

	products, err := catalog.LoadProducts(*path)
	if err != nil {
		log.Fatal(err)
	}
	knowledge, err := kb.Default()
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		Addr: *addr, Handler: routes(planner.New(knowledge, products)),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 60 * time.Second,
	}
	log.Printf("designer: %d products, http://%s", len(products), *addr)
	log.Fatal(server.ListenAndServe())
}

func routes(s *planner.Service) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, map[string]any{"service": "ok", "products": s.Products()})
	})
	mux.HandleFunc("POST /v1/designs", func(w http.ResponseWriter, r *http.Request) {
		var req planner.Request
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			fail(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		resp, err := s.Design(req)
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
	})
	return mux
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
