package solve

import (
	"slices"

	"github.com/a100miles/furniture-diploma/core/internal/designer/geom"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// body is the geometry of a placed node, computed once: its footprint (the
// bounding box in version 1), its vertical extent and its use zones.
type body struct {
	role        string
	foot        geom.Shape
	bottom, top int
	zones       []zoneShape
}

// zoneShape is a use zone (H5) in world space.
type zoneShape struct {
	shape      geom.Shape
	companions []string
	anyOf      string
}

// footprint is the world shape of the bounding box of a posed node.
func footprint(n *model.Node) geom.Shape {
	return geom.WorldShape(n.Pose, model.BBoxLocal(n.DimsMM[0], n.DimsMM[1]))
}

// zoneShapes appends the world shapes of the zones of a profile for a posed
// node. Zones with an unknown side or no depth are skipped, as the validator
// does.
func zoneShapes(dst []zoneShape, n *model.Node, zones []model.Zone) []zoneShape {
	b := model.Body{DimsMM: n.DimsMM, Pose: n.Pose}
	for _, z := range zones {
		if s, ok := geom.SideShape(b, z.Side, z.DepthMM); ok {
			dst = append(dst, zoneShape{shape: s, companions: z.Companions, anyOf: z.AnyOf})
		}
	}
	return dst
}

// bareBody computes the footprint and vertical extent of a posed node, without
// its zones.
func bareBody(n *model.Node) body {
	return body{role: n.Role, foot: footprint(n), bottom: n.BottomMM, top: n.BottomMM + n.DimsMM[2]}
}

// newBody computes the full geometry of a posed node. Its zones are appended
// to scratch, which the body then owns.
func newBody(n *model.Node, prof *kb.TypeProfile, scratch []zoneShape) body {
	b := bareBody(n)
	b.zones = zoneShapes(scratch, n, prof.Zones)
	return b
}

// meets reports whether the vertical extents of two bodies intersect.
func (b *body) meets(o *body) bool { return geom.ExtentsMeet(b.bottom, b.top, o.bottom, o.top) }

// intrudes reports whether the body spoils a use zone: it blocks people (it
// starts below the clear height), it is not one of the zone's companions and
// it overlaps the zone.
func (b *body) intrudes(z *zoneShape, clear int) bool {
	return b.bottom < clear && !slices.Contains(z.companions, b.role) && geom.Overlap(b.foot, z.shape)
}

// item is a node of a state with its geometry and bookkeeping.
type item struct {
	node   model.Node
	slot   int // index of the slot in program order
	inst   int // instance index within the slot
	envIdx int // index of the envelope in the slot's list
	fixed  bool
	cost   int // minimum price of the envelope; 0 for fixed nodes
	body   body
}

// compareItems orders items by slot, then by instance: the order of the nodes
// of a graph.
func compareItems(a, b *item) int {
	if a.slot != b.slot {
		return a.slot - b.slot
	}
	return a.inst - b.inst
}

// attachedToWall reports whether the item stands with its back on a wall: by
// a wall attachment or opposite a reference.
func (a *item) attachedToWall() bool {
	k := a.node.Attach.Kind
	return k == model.AttachWall || k == model.AttachOpposite
}
