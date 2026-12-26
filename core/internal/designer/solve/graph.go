package solve

import (
	"fmt"
	"math"

	"github.com/a100miles/furniture-diploma/core/internal/designer/attach"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
	"github.com/a100miles/furniture-diploma/core/internal/designer/rules"
	"github.com/a100miles/furniture-diploma/core/internal/designer/scene"
)

// graphOf builds a fresh graph of items, which must be in program order. The
// graph shares the room, brief and slots of the input and has its own nodes.
func (p *problem) graphOf(items []*item) *model.Graph {
	nodes := make([]model.Node, len(items))
	for i, it := range items {
		nodes[i] = it.node
	}
	return &model.Graph{Room: p.in.Room, Brief: p.in.Brief, Slots: p.in.Slots, Nodes: nodes}
}

// validate runs the validator on a graph whose poses are set. H7 and H8 cannot
// fire: structures have no budget and every price is 0.
func (p *problem) validate(g *model.Graph) ([]model.Violation, error) {
	in, err := scene.Input(g, p.in.KB, p.opt.Validator)
	if err != nil {
		return nil, fmt.Errorf("solve: %w", err)
	}
	return rules.Validate(in), nil
}

// resolve re-derives the poses of the items' graph from their attachments
// (poses are never taken on trust) and validates it. The derived poses must
// be the ones the search used; a difference is a bug and is reported.
func (p *problem) resolve(items []*item) (*model.Graph, []model.Violation, error) {
	g := p.graphOf(items)
	if err := attach.Derive(g); err != nil {
		return nil, nil, fmt.Errorf("solve: %w", err)
	}
	for i, it := range items {
		if g.Nodes[i].Pose != it.node.Pose {
			return nil, nil, fmt.Errorf("solve: node %q: pose %+v differs from the one derived from its attachment, %+v",
				it.node.ID, it.node.Pose, g.Nodes[i].Pose)
		}
	}
	vs, err := p.validate(g)
	return g, vs, err
}

// score calls the caller's score function and maps NaN to the lowest value,
// so that sorting by score stays a total order.
func (p *problem) score(g *model.Graph) float64 {
	s := p.in.Score(g)
	if math.IsNaN(s) {
		return -math.MaxFloat64
	}
	return s
}

// scoreNodes scores a partial or complete state given its nodes in program
// order. The graph and its node slice are reused between calls.
func (p *problem) scoreNodes(nodes []model.Node) float64 {
	p.graph.Nodes = nodes
	return p.score(&p.graph)
}

// scoreItems scores the graph of items.
func (p *problem) scoreItems(items []*item) float64 {
	p.scoreBuf = p.scoreBuf[:0]
	for _, it := range items {
		p.scoreBuf = append(p.scoreBuf, it.node)
	}
	return p.scoreNodes(p.scoreBuf)
}
