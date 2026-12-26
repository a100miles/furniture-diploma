// Command bench generates the benchmark rooms and runs the experiment of
// spec/benchmark.md: the joint engine against the sequential baselines, the
// ablations and random placement, with the tables and charts of the thesis.
//
//	go run ./cmd/bench -generate
//	go run ./cmd/bench -workers 8
//	go run ./cmd/bench -only joint,seq_quality -limit 5 -out /tmp/bench
//
// Paths are relative to the core/ directory.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/a100miles/furniture-diploma/core/internal/designer/bench"
)

// Default paths, relative to the core/ directory.
const (
	defaultRooms   = "../spec/benchmark/rooms.json"
	defaultCatalog = "../pipeline/data/mebel_kz.enriched.json"
	defaultOut     = "../docs/ai-designer/benchmark"
)

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(1)
	}
}

// run parses the arguments and generates the rooms or runs the experiment.
func run(args []string, log io.Writer) error {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	fs.SetOutput(log)
	generate := fs.Bool("generate", false, "write the rooms file from the seed and exit")
	rooms := fs.String("rooms", defaultRooms, "rooms file")
	catalogPath := fs.String("catalog", defaultCatalog, "enriched catalogue file")
	out := fs.String("out", defaultOut, "output directory")
	workers := fs.Int("workers", 0, "parallel workers, one per CPU when 0")
	only := fs.String("only", "", "comma-separated methods to run, all when empty")
	limit := fs.Int("limit", 0, "run only the first n rooms, all when 0")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *generate {
		list, err := bench.Generate(bench.Seed)
		if err != nil {
			return err
		}
		return bench.WriteRooms(*rooms, bench.Seed, list)
	}
	methods, err := parseMethods(*only)
	if err != nil {
		return err
	}
	return bench.Run(bench.Options{
		RoomsPath: *rooms, CatalogPath: *catalogPath, OutDir: *out,
		Workers: *workers, Only: methods, Limit: *limit, Log: log,
	})
}

// parseMethods reads a comma-separated list of method ids.
func parseMethods(s string) ([]bench.Method, error) {
	if s == "" {
		return nil, nil
	}
	var out []bench.Method
	for _, name := range strings.Split(s, ",") {
		m := bench.Method(strings.TrimSpace(name))
		known := false
		for _, a := range bench.AllMethods {
			known = known || a == m
		}
		if !known {
			return nil, fmt.Errorf("unknown method %q", name)
		}
		out = append(out, m)
	}
	return out, nil
}
