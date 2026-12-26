package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/a100miles/furniture-diploma/core/internal/designer/engine"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/render"
	"github.com/a100miles/furniture-diploma/core/internal/designer/scene"
)

// Limits of the plan labels: product names are long, so a label keeps the
// first words of the name.
const (
	labelWords = 3
	labelRunes = 22
)

// writeSVGs writes one plan per proposal, with use zones shown and product
// names as labels, as <dir>/<purpose>_<n>.svg.
func writeSVGs(dir string, k *kb.KB, resp engine.Response) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for i, p := range resp.Proposals {
		in, err := scene.Input(&p.Graph, k, model.ValidatorConfig{})
		if err != nil {
			return err
		}
		opt := render.DefaultOptions()
		opt.ShowZones = true
		opt.Labels = planLabels(p)
		opt.Title = fmt.Sprintf("%s - %s", p.Graph.Brief.Purpose, p.Label)
		opt.Subtitle = fmt.Sprintf("%d points - %s KZT", p.Points, engine.Money(p.TotalKZT))
		name := filepath.Join(dir, fmt.Sprintf("%s_%d.svg", p.Graph.Brief.Purpose, i+1))
		if err := os.WriteFile(name, []byte(render.Plan(p.Graph.Room, in.Bodies, opt)), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// planLabels maps every node with a product to the short form of its name.
func planLabels(p engine.Proposal) map[string]string {
	labels := make(map[string]string, len(p.Items))
	for _, it := range p.Items {
		labels[it.Node] = shorten(it.Name)
	}
	return labels
}

// shorten keeps the first words of a product name, at most labelRunes runes.
func shorten(name string) string {
	words := strings.Fields(name)
	if len(words) > labelWords {
		words = words[:labelWords]
	}
	s := strings.Join(words, " ")
	for utf8.RuneCountInString(s) > labelRunes {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}
