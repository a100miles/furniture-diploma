package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/rules"
	"github.com/a100miles/furniture-diploma/core/internal/designer/scene"
)

// check validates a design that was edited by hand under the same hard rules
// as the search and prints the violations as a JSON array. The poses are taken
// as given. The budget is not checked: nodes carry no prices.
func check(path string, stdout io.Writer) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var g model.Graph
	if err := json.Unmarshal(data, &g); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if g.Room, err = g.Room.Normalize(); err != nil {
		return err
	}
	knowledge, err := kb.Default()
	if err != nil {
		return err
	}
	in, err := scene.Input(&g, knowledge, model.ValidatorConfig{})
	if err != nil {
		return err
	}
	violations := rules.Validate(in)
	if violations == nil {
		violations = []model.Violation{}
	}
	return json.NewEncoder(stdout).Encode(violations)
}
