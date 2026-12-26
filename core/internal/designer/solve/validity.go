package solve

import (
	"github.com/a100miles/furniture-diploma/core/internal/designer/geom"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// locallyValid reports whether the posed node n passes H1 to H5 against the
// room, its obstacles and the placed items (spec/solver.md, section 4). H5 is
// checked in both directions: the zones of n against the placed bodies and
// the zones of the placed bodies against n, with companions honoured. H6 is
// left to the validator on complete structures.
//
// This is the hot path of the search, so it works on the geometry kernel's
// shapes directly and tests the cheap conditions first. On success the
// returned body owns a fresh copy of its zones.
func (p *problem) locallyValid(items []*item, n *model.Node, prof *kb.TypeProfile) (body, bool) {
	b := bareBody(n)
	if !p.footprintFree(items, &b) {
		return body{}, false
	}
	b.zones = zoneShapes(p.zoneBuf[:0], n, prof.Zones)
	p.zoneBuf = b.zones[:0]
	if !p.ownZonesHold(items, &b) || !p.placedZonesHold(items, &b) {
		return body{}, false
	}
	b.zones = append([]zoneShape(nil), b.zones...)
	return b, true
}

// footprintFree checks H1 to H4 for the body itself: inside the room, clear of
// obstacles and other bodies, out of door swings and window zones.
func (p *problem) footprintFree(items []*item, b *body) bool {
	g := &p.geo
	if !g.inside(b.foot) {
		return false
	}
	for _, o := range g.obstacles {
		if geom.ExtentsMeet(b.bottom, b.top, o.bottom, o.top) && geom.Overlap(b.foot, o.shape) {
			return false
		}
	}
	for _, d := range g.doors {
		if b.bottom < d.limit && geom.Overlap(b.foot, d.shape) {
			return false
		}
	}
	for _, w := range g.windows {
		if b.top > w.limit && geom.Overlap(b.foot, w.shape) {
			return false
		}
	}
	for _, it := range items {
		if b.meets(&it.body) && geom.Overlap(b.foot, it.body.foot) {
			return false
		}
	}
	return true
}

// zoneFails reports whether a use zone fails (H5): it leaves the room, meets
// an obstacle that blocks people, or is intruded by a body that is not a
// companion. The body at index skip is not the owner's own, so it is ignored;
// extra is a body that is not in items yet.
func (p *problem) zoneFails(z *zoneShape, items []*item, skip int, extra *body) bool {
	g := &p.geo
	if !g.inside(z.shape) {
		return true
	}
	for _, o := range g.obstacles {
		if !o.walkable && o.bottom < g.clear && geom.Overlap(z.shape, o.shape) {
			return true
		}
	}
	for i, it := range items {
		if i != skip && it.body.intrudes(z, g.clear) {
			return true
		}
	}
	return extra != nil && extra.intrudes(z, g.clear)
}

// ownZonesHold checks the zones of the new body. A zone without a group must
// not fail; a group of zones with the same any_of key holds when at least one
// of its zones does.
func (p *problem) ownZonesHold(items []*item, b *body) bool {
	failed := p.failedBuf[:0]
	for i := range b.zones {
		failed = append(failed, p.zoneFails(&b.zones[i], items, -1, nil))
	}
	p.failedBuf = failed
	for i, z := range b.zones {
		if failed[i] && (z.anyOf == "" || !groupHolds(b.zones, failed, z.anyOf)) {
			return false
		}
	}
	return true
}

// groupHolds reports whether some zone with the key has not failed.
func groupHolds(zones []zoneShape, failed []bool, key string) bool {
	for i, z := range zones {
		if z.anyOf == key && !failed[i] {
			return true
		}
	}
	return false
}

// placedZonesHold checks the zones of the placed bodies against the new one:
// the other direction of H5. Only a zone the new body intrudes needs a closer
// look, and then only its group.
func (p *problem) placedZonesHold(items []*item, nb *body) bool {
	for oi, owner := range items {
		for zi := range owner.body.zones {
			z := &owner.body.zones[zi]
			if !nb.intrudes(z, p.geo.clear) {
				continue
			}
			if z.anyOf == "" || p.groupFails(owner, oi, items, nb, z.anyOf) {
				return false
			}
		}
	}
	return true
}

// groupFails reports whether every zone of the owner with the key fails once
// the new body is there.
func (p *problem) groupFails(owner *item, oi int, items []*item, nb *body, key string) bool {
	for i := range owner.body.zones {
		z := &owner.body.zones[i]
		if z.anyOf == key && !p.zoneFails(z, items, oi, nb) {
			return false
		}
	}
	return true
}
