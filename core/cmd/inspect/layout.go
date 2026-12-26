package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/a100miles/furniture-diploma/core/internal/designer/catalog"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/render"
	"github.com/a100miles/furniture-diploma/core/internal/designer/scene"
	"github.com/a100miles/furniture-diploma/core/internal/designer/score"
	"github.com/a100miles/furniture-diploma/core/internal/designer/solve"
)

// writeLayouts runs the structure search with the real scorer and writes the
// best structures of distinct signatures as SVG plans into dir.
func writeLayouts(dir string, k *kb.KB, room model.Room, brief model.Brief, slots []model.Slot, lists map[string][]model.Candidate, top int) error {
	envs := map[string][]model.Envelope{}
	for _, s := range slots {
		envs[s.ID] = catalog.BuildEnvelopes(s, lists[s.ID], 5)
	}
	sc, err := score.New(k, room, brief, slots)
	if err != nil {
		return err
	}
	start := time.Now()
	res, err := solve.Search(solve.Input{Room: room, Brief: brief, Slots: slots, Envelopes: envs, KB: k, Score: sc.Fast}, solve.Options{})
	if err != nil {
		return err
	}
	fmt.Printf("\nsearch: %d structures in %v, stats %+v, unplaced %v\n", len(res.Structures), time.Since(start).Round(time.Millisecond), res.Stats, res.Unplaced)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	seen := map[string]bool{}
	n := 0
	for _, st := range res.Structures {
		if seen[st.Signature] || n == top {
			continue
		}
		seen[st.Signature] = true
		n++
		g := st.Graph
		b := sc.Full(&g, nil)
		in, err := scene.Input(&g, k, model.ValidatorConfig{})
		if err != nil {
			return err
		}
		opt := render.DefaultOptions()
		opt.ShowZones = true
		opt.Title = fmt.Sprintf("%s #%d - score %d", brief.Purpose, n, b.Points())
		opt.Subtitle = fmt.Sprintf("%s  min cost %d KZT", st.Signature, st.MinCostKZT)
		name := filepath.Join(dir, fmt.Sprintf("%s_%d.svg", brief.Purpose, n))
		if err := os.WriteFile(name, []byte(render.Plan(g.Room, in.Bodies, opt)), 0o644); err != nil {
			return err
		}
		fmt.Printf("\n%s  score %d  %s\n", name, b.Points(), st.Signature)
		for _, nd := range g.Nodes {
			fmt.Printf("  %-26s %4dx%-4d %-9s %-14s (%d,%d) rot %d\n", nd.ID, nd.DimsMM[0], nd.DimsMM[1], nd.Attach.Kind, nd.Attach.Snap, nd.Pose.XMM, nd.Pose.ZMM, nd.Pose.RotDeg)
		}
		for _, t := range b.Terms {
			if t.Applicable {
				fmt.Printf("    %-14s %.2f  %s\n", t.ID, t.Value, t.Note)
			}
		}
	}
	return nil
}
