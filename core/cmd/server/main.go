// Command server is the backend of aula: the one address browsers talk to.
//
//	go run ./cmd/server
//	curl 127.0.0.1:8080/healthz
//
// Every flag can also be set in the environment, see .env.example.
package main

import (
	"cmp"
	"flag"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/a100miles/furniture-diploma/core/internal/api"
	"github.com/a100miles/furniture-diploma/core/internal/arrange"
	"github.com/a100miles/furniture-diploma/core/internal/designer/catalog"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/planner"
	"github.com/a100miles/furniture-diploma/core/internal/shop"
)

const origins = "http://localhost:5173,http://127.0.0.1:5173,http://localhost:4173,http://127.0.0.1:4173"

func main() {
	addr := flag.String("addr", env("AULA_CORE_ADDR", "127.0.0.1:8080"), "address to listen on")
	path := flag.String("catalog", "../pipeline/data/mebel_kz.enriched.json", "enriched catalogue of the room designer")
	store := flag.String("shop", env("AULA_SHOP", "../pipeline/data/mebel_kz.json"), `catalogue behind /api, or "demo"`)
	ai := flag.String("ai", env("AULA_AI_URL", "http://127.0.0.1:8001"), `address of the Python AI service, or "off"`)
	cors := flag.String("origins", env("AULA_CORS", origins), "browser origins allowed to call this service directly")
	flag.Parse()

	server, err := build(*path, *store, *ai, *cors)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("aula core: %d designer products, %d shop products, AI %s, http://%s",
		server.Designer.Products(), server.Shop.Len(), *ai, *addr)
	log.Fatal((&http.Server{
		Addr: *addr, Handler: server.Handler(),
		// A language model on a laptop can take minutes to answer.
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 5 * time.Minute,
	}).ListenAndServe())
}

func env(name, fallback string) string { return cmp.Or(os.Getenv(name), fallback) }

func build(path, store, ai, cors string) (*api.Server, error) {
	products, err := catalog.LoadProducts(path)
	if err != nil {
		return nil, err
	}
	knowledge, err := kb.Default()
	if err != nil {
		return nil, err
	}
	solver, err := arrange.New()
	if err != nil {
		return nil, err
	}
	s := &api.Server{Designer: planner.New(knowledge, products), Solver: solver}
	if store == "demo" {
		s.Shop, err = shop.Demo()
	} else {
		s.Shop, err = shop.Load(store)
	}
	if err != nil {
		return nil, err
	}
	if ai != "off" {
		if s.AI, err = url.Parse(ai); err != nil {
			return nil, err
		}
	}
	for o := range strings.SplitSeq(cors, ",") {
		if o = strings.TrimSpace(o); o != "" {
			s.Origins = append(s.Origins, o)
		}
	}
	return s, nil
}
