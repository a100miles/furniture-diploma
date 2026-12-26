// Package roomx analyses a room once, before the structure search: which
// parts of each wall are free of doors, where the windows and doors are, and
// which positions along a wall are worth trying for an item of a given width
// (spec/solver.md, section 3, and system-design.md, stage S0).
package roomx

import (
	"fmt"
	"sort"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// MinSegmentMM is the shortest free wall segment that is kept (section 3).
const MinSegmentMM = 300

// Segment is a free part of a wall: an interval [FromMM, ToMM] along wall
// Wall that contains no door opening.
type Segment struct{ Wall, FromMM, ToMM int }

// Feature is a door or a window projected onto its wall. FromMM and ToMM are
// the ends of the opening along the wall, CenterMM its centre. SillMM is the
// height of a window sill and 0 for a door. Opening is the index in
// Room.Openings, which is also the index the validator reports.
type Feature struct {
	Opening                              int
	Kind                                 string
	Wall, FromMM, ToMM, CenterMM, SillMM int
}

// Analysis is the precomputed view of a room used by the search and by
// scoring. It is read-only after Analyze.
type Analysis struct {
	Room     model.Room
	Walls    []model.WallFrame
	AreaMM2  int
	Segments []Segment // by wall, then by position
	Windows  []Feature // in opening order
	Doors    []Feature // in opening order
}

// Analyze computes the analysis of a room. The room must be normalized
// (Room.Normalize) and rectilinear, and its openings must refer to existing
// walls and have a positive width; otherwise it returns an error.
func Analyze(room model.Room) (Analysis, error) {
	if len(room.Polygon) < 3 {
		return Analysis{}, fmt.Errorf("roomx: polygon needs at least 3 vertices, got %d", len(room.Polygon))
	}
	area2 := model.SignedArea2(room.Polygon)
	if area2 <= 0 {
		return Analysis{}, fmt.Errorf("roomx: room is not normalized (signed area %d); call Room.Normalize first", area2)
	}
	if !room.IsRectilinear() {
		return Analysis{}, fmt.Errorf("roomx: version 1 supports rectilinear rooms only")
	}
	a := Analysis{Room: room, Walls: room.Walls(), AreaMM2: area2 / 2}
	for i, w := range a.Walls {
		if w.LengthMM == 0 {
			return Analysis{}, fmt.Errorf("roomx: wall %d has zero length", i)
		}
	}
	if err := a.addFeatures(); err != nil {
		return Analysis{}, err
	}
	a.addSegments()
	return a, nil
}

// addFeatures projects the openings onto their walls. An opening spans
// offset -/+ ceil(width/2), the same extent as the validator's wall strip, so
// an item flush to a segment end never overlaps the door strip.
func (a *Analysis) addFeatures() error {
	for i, o := range a.Room.Openings {
		if o.Kind != model.OpeningDoor && o.Kind != model.OpeningWindow {
			return fmt.Errorf("roomx: opening %d has unknown kind %q", i, o.Kind)
		}
		if o.Wall < 0 || o.Wall >= len(a.Walls) {
			return fmt.Errorf("roomx: opening %d is on wall %d, the room has %d walls", i, o.Wall, len(a.Walls))
		}
		if o.WidthMM <= 0 {
			return fmt.Errorf("roomx: opening %d has width %d", i, o.WidthMM)
		}
		half := (o.WidthMM + 1) / 2
		f := Feature{Opening: i, Kind: o.Kind, Wall: o.Wall, FromMM: o.OffsetMM - half, ToMM: o.OffsetMM + half, CenterMM: o.OffsetMM}
		if o.Kind == model.OpeningWindow {
			f.SillMM = o.SillMM
			a.Windows = append(a.Windows, f)
		} else {
			a.Doors = append(a.Doors, f)
		}
	}
	return nil
}

// addSegments cuts every wall at its doors and keeps the pieces that are at
// least MinSegmentMM long. Windows do not cut a wall: furniture may stand
// below a window sill, and rule H4 decides what may stand in front of it.
func (a *Analysis) addSegments() {
	for wi, w := range a.Walls {
		length := int(w.LengthMM)
		cuts := a.doorCuts(wi, length)
		cursor := 0
		for _, c := range cuts {
			a.addSegment(wi, cursor, c[0])
			cursor = max(cursor, c[1])
		}
		a.addSegment(wi, cursor, length)
	}
}

// doorCuts returns the door intervals of a wall clamped to [0, length],
// sorted by start.
func (a *Analysis) doorCuts(wall, length int) [][2]int {
	var cuts [][2]int
	for _, d := range a.Doors {
		if d.Wall == wall {
			cuts = append(cuts, [2]int{max(d.FromMM, 0), min(d.ToMM, length)})
		}
	}
	sort.Slice(cuts, func(i, j int) bool { return cuts[i][0] < cuts[j][0] })
	return cuts
}

func (a *Analysis) addSegment(wall, from, to int) {
	if to-from >= MinSegmentMM {
		a.Segments = append(a.Segments, Segment{Wall: wall, FromMM: from, ToMM: to})
	}
}

// WallLengthMM is the length of a wall in whole millimetres. Rectilinear
// walls have integral lengths.
func (a Analysis) WallLengthMM(wall int) int { return int(a.Walls[wall].LengthMM) }
