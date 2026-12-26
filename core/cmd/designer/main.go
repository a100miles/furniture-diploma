// Command designer turns a room and a brief into a few complete room designs
// with shopping lists, and optionally writes them as JSON and SVG plans.
//
//	go run ./cmd/designer -request cmd/designer/examples/bedroom.json -svg /tmp/plans
//	go run ./cmd/designer -purpose bedroom -w 4000 -l 3500 -budget 900000 -occupants 2 -activities work,tv
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/a100miles/furniture-diploma/core/internal/designer/catalog"
	"github.com/a100miles/furniture-diploma/core/internal/designer/engine"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// defaultCatalog is the enriched catalogue, relative to the core/ directory.
const defaultCatalog = "../pipeline/data/mebel_kz.enriched.json"

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "designer:", err)
		os.Exit(1)
	}
}

// run is the whole command: it parses args, designs, and writes the summary
// to stdout. Timing and flag errors go to stderr, so stdout and the JSON file
// do not depend on the clock.
func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("designer", flag.ContinueOnError)
	fs.SetOutput(stderr)
	requestPath := fs.String("request", "", "request JSON file (room, brief, k, seed, fixed)")
	catalogPath := fs.String("catalog", defaultCatalog, "enriched catalogue file")
	outPath := fs.String("out", "", "write the response as indented JSON to this file")
	svgDir := fs.String("svg", "", "write one SVG plan per proposal into this directory")
	tastePath := fs.String("taste", "", "JSON object of product id to taste score in [0, 1]; only these products are used")
	checkPath := fs.String("check", "", "do not design: validate the room and nodes of this JSON file and print the violations as JSON")
	k := fs.Int("k", 0, "number of proposals, 3 when not set")
	var quick quickForm
	quick.register(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}

	if *checkPath != "" {
		return check(*checkPath, stdout)
	}

	req, err := buildRequest(*requestPath, quick)
	if err != nil {
		return err
	}
	if *k > 0 {
		req.K = *k
	}
	products, err := catalog.LoadProducts(*catalogPath)
	if err != nil {
		return err
	}
	knowledge, err := kb.Default()
	if err != nil {
		return err
	}

	src, err := source(products, *tastePath)
	if err != nil {
		return err
	}

	start := time.Now()
	resp, err := engine.Design(req, knowledge, src)
	if err != nil {
		return err
	}
	elapsed := time.Since(start)

	printSummary(stdout, req, resp)
	fmt.Fprintf(stderr, "elapsed %v\n", elapsed.Round(time.Millisecond))
	if *outPath != "" {
		if err := writeJSON(*outPath, resp); err != nil {
			return err
		}
	}
	if *svgDir != "" {
		return writeSVGs(*svgDir, knowledge, resp)
	}
	return nil
}

// source is the baseline catalogue source, or one ranked by the scores of the
// taste file when there is one.
func source(products []model.Product, tastePath string) (catalog.Source, error) {
	if tastePath == "" {
		return catalog.NewFileSource(products), nil
	}
	data, err := os.ReadFile(tastePath)
	if err != nil {
		return nil, err
	}
	var taste map[string]float64
	if err := json.Unmarshal(data, &taste); err != nil {
		return nil, fmt.Errorf("%s: %w", tastePath, err)
	}
	if taste == nil {
		return nil, fmt.Errorf("%s: want a JSON object of scores", tastePath)
	}
	return catalog.NewTasteSource(products, taste)
}

// writeJSON writes the response as indented JSON.
func writeJSON(path string, resp engine.Response) error {
	data, err := json.MarshalIndent(resp, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
