// Package scene connects the Design Graph to the validator: it merges the
// placement profiles of the types a node may be (spec/solver.md, section 2)
// and converts nodes to validator bodies.
package scene

import (
	"fmt"
	"slices"

	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// Profile returns the conservative merge of the placement profiles of the
// given types: the profile of a node whose envelope mixes several types, which
// is never less strict than any of them (spec/solver.md, section 2). With one
// type it is that type's profile. Duplicate types count once and the order of
// types does not matter. It returns an error for no types or an unknown type.
func Profile(k *kb.KB, types []string) (kb.TypeProfile, error) {
	if len(types) == 0 {
		return kb.TypeProfile{}, fmt.Errorf("scene: no types to merge")
	}
	ordered := slices.Clone(types)
	slices.Sort(ordered)
	ordered = slices.Compact(ordered)
	profiles := make([]kb.TypeProfile, len(ordered))
	for i, t := range ordered {
		p, ok := k.Profile(t)
		if !ok {
			return kb.TypeProfile{}, fmt.Errorf("scene: unknown type %q", t)
		}
		profiles[i] = p
	}
	merged := kb.TypeProfile{
		Role:      profiles[0].Role,
		Wall:      profiles[0].Wall,
		BackGapMM: profiles[0].BackGapMM,
	}
	for _, p := range profiles {
		merged.Wall = stricterWall(merged.Wall, p.Wall)
		merged.BackGapMM = max(merged.BackGapMM, p.BackGapMM)
		merged.ShipsAssembled = merged.ShipsAssembled || p.ShipsAssembled
	}
	merged.Zones = mergeZones(profiles)
	merged.Access = mergeAccess(profiles)
	return merged, nil
}

// stricterWall returns the stricter of two wall affinities:
// required > preferred > free.
func stricterWall(a, b string) string {
	if wallRank(b) > wallRank(a) {
		return b
	}
	return a
}

func wallRank(w string) int {
	switch w {
	case kb.WallRequired:
		return 2
	case kb.WallPreferred:
		return 1
	}
	return 0
}

// appendSide adds a side to the list unless it is there, so merged zones are
// listed in order of first appearance.
func appendSide(sides []string, s string) []string {
	if slices.Contains(sides, s) {
		return sides
	}
	return append(sides, s)
}

// mergeZones merges the use zones side by side. A side is present if any type
// has a zone there. Its depth is the maximum, its companions the intersection
// over the zones, and its any_of key survives only when every type has the
// zone and all of them use the same non-empty key. Otherwise the zone is
// required (empty key).
func mergeZones(profiles []kb.TypeProfile) []model.Zone {
	var sides []string
	for _, p := range profiles {
		for _, z := range p.Zones {
			sides = appendSide(sides, z.Side)
		}
	}
	out := make([]model.Zone, 0, len(sides))
	for _, side := range sides {
		out = append(out, mergeSideZones(profiles, side))
	}
	return out
}

func mergeSideZones(profiles []kb.TypeProfile, side string) model.Zone {
	var merged model.Zone
	first := true
	typesWithZone := 0
	sameKey := true
	for _, p := range profiles {
		has := false
		for _, z := range p.Zones {
			if z.Side != side {
				continue
			}
			has = true
			if first {
				merged = model.Zone{Side: side, DepthMM: z.DepthMM, Companions: slices.Clone(z.Companions), AnyOf: z.AnyOf}
				first = false
				continue
			}
			merged.DepthMM = max(merged.DepthMM, z.DepthMM)
			merged.Companions = intersect(merged.Companions, z.Companions)
			sameKey = sameKey && z.AnyOf == merged.AnyOf
		}
		if has {
			typesWithZone++
		}
	}
	if typesWithZone < len(profiles) || !sameKey {
		merged.AnyOf = ""
	}
	return merged
}

// intersect returns the elements of a that are also in b, in the order of a.
func intersect(a, b []string) []string {
	var out []string
	for _, s := range a {
		if slices.Contains(b, s) {
			out = append(out, s)
		}
	}
	return out
}

// mergeAccess keeps the sides that every type has, with the smallest depth,
// in the order of the first type.
func mergeAccess(profiles []kb.TypeProfile) []model.AccessZone {
	var out []model.AccessZone
	for _, a := range profiles[0].Access {
		if slices.ContainsFunc(out, func(o model.AccessZone) bool { return o.Side == a.Side }) {
			continue
		}
		depth, everywhere := a.DepthMM, true
		for _, p := range profiles {
			d, has := accessDepth(p, a.Side)
			everywhere = everywhere && has
			depth = min(depth, d)
		}
		if everywhere {
			out = append(out, model.AccessZone{Side: a.Side, DepthMM: depth})
		}
	}
	return out
}

// accessDepth is the smallest depth of the access entries of a side.
func accessDepth(p kb.TypeProfile, side string) (depth int, ok bool) {
	for _, a := range p.Access {
		if a.Side == side && (!ok || a.DepthMM < depth) {
			depth, ok = a.DepthMM, true
		}
	}
	return depth, ok
}

// Body converts a posed node to the validator's view of it. The footprint is
// the bounding box in version 1 (spec/solver.md, section 1), so Rects stays
// empty even when the node has local rectangles. The price is 0, so rules H7
// and H8 cannot fire on structures. Zones and access come from the profile,
// copied so the body does not share memory with it.
func Body(n model.Node, p kb.TypeProfile) model.Body {
	zones := make([]model.Zone, len(p.Zones))
	for i, z := range p.Zones {
		z.Companions = slices.Clone(z.Companions)
		zones[i] = z
	}
	return model.Body{
		ID:             n.ID,
		Role:           n.Role,
		DimsMM:         n.DimsMM,
		BottomMM:       n.BottomMM,
		Pose:           n.Pose,
		Zones:          zones,
		Access:         slices.Clone(p.Access),
		ShipsAssembled: p.ShipsAssembled,
	}
}

// Input builds the validator input of a graph: one body per node, with the
// profile merged from Node.Types. There is no budget and every price is 0, so
// H7 cannot fire.
//
// H8 (delivery) needs the real dimensions of a product. A node that has no
// product yet is only an envelope, whose dimensions are an upper bound of its
// members', so its body does not ship assembled and H8 is not evaluated for it;
// a node with a product keeps the flag of its profile.
func Input(g *model.Graph, k *kb.KB, cfg model.ValidatorConfig) (model.ValidationInput, error) {
	bodies := make([]model.Body, len(g.Nodes))
	for i, n := range g.Nodes {
		p, err := Profile(k, n.Types)
		if err != nil {
			return model.ValidationInput{}, fmt.Errorf("node %q: %w", n.ID, err)
		}
		bodies[i] = Body(n, p)
		if n.Product == "" {
			bodies[i].ShipsAssembled = false
		}
	}
	return model.ValidationInput{Room: g.Room, Config: cfg, Bodies: bodies}, nil
}
