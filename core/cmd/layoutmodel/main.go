// Command layoutmodel prepares training data for the placement model and
// measures it on rooms the training never saw.
//
//	go run ./cmd/layoutmodel samples -rooms train.jsonl -out train.bin
//	go run ./cmd/layoutmodel judge -rooms test.jsonl [-model weights.json]
//
// Rooms come from ai/training/rooms.py. Both commands use the solver's own
// candidates and features, so training and production cannot drift apart.
package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"sync"

	"github.com/a100miles/furniture-diploma/core/internal/arrange"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		log.Fatal("usage: layoutmodel samples|judge -rooms file [options]")
	}
	flags := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	rooms := flags.String("rooms", "", "rooms, one JSON object per line")
	out := flags.String("out", "samples.bin", "samples: output file")
	size := flags.Int("k", 48, "samples: positions per decision")
	model := flags.String("model", "", "judge: weights to use instead of the committed ones")
	weight := flags.Float64("weight", arrange.ModelWeight, "judge: weight of the model")
	rules := flags.Float64("rules", arrange.RulesWeight, "judge: weight of the hand-written rules next to the model")
	limit := flags.Int("limit", 0, "use only the first rooms")
	flags.Parse(os.Args[2:])
	furnished, err := read(*rooms, *limit)
	if err != nil {
		log.Fatal(err)
	}
	switch os.Args[1] {
	case "samples":
		err = samples(furnished, *out, *size)
	case "judge":
		err = judge(furnished, *model, *weight, *rules)
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		log.Fatal(err)
	}
}

func read(path string, limit int) ([]arrange.Furnished, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []arrange.Furnished
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() && (limit == 0 || len(out) < limit) {
		var room arrange.Furnished
		if err := json.Unmarshal(lines.Bytes(), &room); err != nil {
			return nil, fmt.Errorf("room %d: %w", len(out), err)
		}
		out = append(out, room)
	}
	return out, lines.Err()
}

// each runs work for every room on all cores but two and keeps the order.
func each[T any](rooms []arrange.Furnished, work func(int, arrange.Furnished) T) []T {
	out := make([]T, len(rooms))
	var wg sync.WaitGroup
	next := make(chan int)
	for range max(1, runtime.NumCPU()-2) {
		wg.Go(func() {
			for i := range next {
				out[i] = work(i, rooms[i])
			}
		})
	}
	for i := range rooms {
		next <- i
	}
	close(next)
	wg.Wait()
	return out
}

// samples writes a header (features, k, count) and per sample the category,
// the targets and the features, all little endian.
func samples(rooms []arrange.Furnished, path string, k int) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := bufio.NewWriterSize(f, 1<<20)
	count := 0
	header := func() error {
		return binary.Write(f, binary.LittleEndian, []int32{arrange.Features, int32(k), int32(count)})
	}
	if err := header(); err != nil {
		return err
	}
	const block = 2000 // rooms held in memory at once
	for start := 0; start < len(rooms); start += block {
		part := rooms[start:min(len(rooms), start+block)]
		for _, found := range each(part, func(i int, r arrange.Furnished) []arrange.Sample {
			return arrange.Samples(r, k, rand.New(rand.NewPCG(29, uint64(start+i))))
		}) {
			for _, s := range found {
				for _, v := range []any{int32(s.Category), s.Target, s.X} {
					if err := binary.Write(w, binary.LittleEndian, v); err != nil {
						return err
					}
				}
				count++
			}
		}
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if _, err := f.Seek(0, 0); err != nil {
		return err
	}
	if err := header(); err != nil {
		return err
	}
	fmt.Printf("%d samples of %d positions from %d rooms\n", count, k, len(rooms))
	return f.Close()
}

func judge(rooms []arrange.Furnished, path string, weight, rules float64) error {
	solver, err := arrange.New()
	if path != "" {
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		spacing, spacingErr := arrange.LoadSpacing()
		if spacingErr != nil {
			return spacingErr
		}
		model, modelErr := arrange.ParseModel(data)
		solver, err = &arrange.Solver{Spacing: spacing, Model: model, Rules: 1}, modelErr
	}
	if err != nil {
		return err
	}
	solver.Weight, solver.Rules = weight, rules
	plain, alone := *solver, *solver
	plain.Model, plain.Rules, alone.Rules = nil, 1, 0
	for _, s := range []struct {
		name   string
		solver *arrange.Solver
	}{{"rules only", &plain}, {"model only", &alone}, {"rules + model", solver}} {
		var all []arrange.Verdict
		for _, v := range each(rooms, func(_ int, r arrange.Furnished) []arrange.Verdict { return s.solver.Judge(r) }) {
			all = append(all, v...)
		}
		fmt.Printf("\n%s: %d decisions in %d rooms\n", s.name, len(all), len(rooms))
		fmt.Printf("%-14s %6s %12s %12s %12s %12s\n", "piece", "n", "within 0.5 m", "same facing", "median off", "median rank")
		groups := map[string][]arrange.Verdict{"all": all}
		names := []string{}
		for _, v := range all {
			if groups[v.Category] == nil {
				names = append(names, v.Category)
			}
			groups[v.Category] = append(groups[v.Category], v)
		}
		slices.Sort(names)
		for _, name := range append(names, "all") {
			report(name, groups[name])
		}
	}
	return nil
}

func report(name string, all []arrange.Verdict) {
	hit, turned := 0, 0
	var off, rank []float64
	for _, v := range all {
		if !v.Turned && v.Distance <= .5 {
			hit++
		}
		if !v.Turned {
			turned++
		}
		off, rank = append(off, v.Distance), append(rank, v.Rank)
	}
	slices.Sort(off)
	slices.Sort(rank)
	n := len(all)
	if n == 0 {
		return
	}
	fmt.Printf("%-14s %6d %11.1f%% %11.1f%% %10.2f m %11.1f%%\n", name, n, 100*float64(hit)/float64(n),
		100*float64(turned)/float64(n), off[n/2], 100*rank[n/2])
}
