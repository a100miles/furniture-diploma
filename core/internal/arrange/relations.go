package arrange

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// spacingData is written by ai/layout_stats.py: distances measured in furnished rooms.
//
//go:embed data/spacing.json
var spacingData []byte

// gaps are the distances the relations between pieces aim for.
type gaps struct{ coffeeTable, armchair, tvSofa, nightstand float64 }

// ruleGaps are the distances interior design guides give.
var ruleGaps = gaps{coffeeTable: .45, armchair: 1.2, tvSofa: 2.8, nightstand: .05}

// Measure is one distance observed in a dataset.
type Measure struct {
	N      int     `json:"n"`
	P25    float64 `json:"p25"`
	Median float64 `json:"median"`
	P75    float64 `json:"p75"`
}

// Spacing holds the measured distances by name. A missing one keeps the rule.
type Spacing struct {
	Source   string             `json:"source"`
	Measures map[string]Measure `json:"measures"`
}

// LoadSpacing reads the committed measurements and drops those with too few pairs.
func LoadSpacing() (Spacing, error) {
	var s Spacing
	if err := json.Unmarshal(spacingData, &s); err != nil {
		return s, fmt.Errorf("spacing data: %w", err)
	}
	for name, m := range s.Measures {
		if m.N < 30 {
			delete(s.Measures, name)
		}
	}
	return s, nil
}

func (s Spacing) gaps() gaps {
	g := ruleGaps
	for name, target := range map[string]*float64{"coffee_table_gap": &g.coffeeTable, "armchair_table_distance": &g.armchair,
		"tv_sofa_distance": &g.tvSofa, "nightstand_bed_gap": &g.nightstand} {
		if m, ok := s.Measures[name]; ok {
			*target = max(0, m.Median)
		}
	}
	return g
}

// relates lists the pieces a category is arranged around, most important first.
var relates = map[string][]string{"coffee_table": {"sofa"}, "armchair": {"coffee_table", "sofa"}, "tv_stand": {"sofa"},
	"nightstand": {"bed"}, "office_chair": {"desk"}}

var measured = map[string]struct{ name, target, label string }{
	"coffee_table": {"coffee_table_gap", "sofa", "edge gap"},
	"armchair":     {"armchair_table_distance", "coffee_table", "distance"},
	"tv_stand":     {"tv_sofa_distance", "sofa", "distance"},
	"nightstand":   {"nightstand_bed_gap", "bed", "side gap"},
}

// Example is a retrieved layout pattern that can back up a relation.
type Example struct {
	Source   string    `json:"source"`
	SourceID string    `json:"source_id"`
	RoomType string    `json:"room_type"`
	Pair     [2]string `json:"pair"`
	Rooms    int       `json:"rooms"`
	Total    int       `json:"total"`
}

func words(s string) string { return strings.ReplaceAll(s, "_", " ") }

// side is where s lies as seen from the front of t.
func side(s spot, t *anchor) string {
	fx, fz := front(t.rot)
	dx, dz := s.x-t.x, s.z-t.z
	along, across := dx*fx+dz*fz, -dx*fz+dz*fx
	switch {
	case math.Abs(along) >= math.Abs(across) && along > 0:
		return "in front of"
	case math.Abs(along) >= math.Abs(across):
		return "behind"
	case across > 0:
		return "right of"
	default:
		return "left of"
	}
}

func half(r Rect, dx, dz float64) float64 {
	return math.Abs(dx)*(r.X1-r.X0)/2 + math.Abs(dz)*(r.Z1-r.Z0)/2
}

// distanceNote states the measured distance next to what the dataset shows.
func (s Spacing) distanceNote(p Piece, at spot, t *anchor) string {
	m := measured[p.Category]
	stat, ok := s.Measures[m.name]
	if !ok || t.Category != m.target {
		return ""
	}
	r := footprint(p.Width, p.Depth, at)
	fx, fz := front(t.rot)
	dx, dz := at.x-t.x, at.z-t.z
	value := math.Hypot(dx, dz)
	switch m.name {
	case "coffee_table_gap":
		along := dx*fx + dz*fz
		if along <= 0 {
			return ""
		}
		value = along - half(t.rect, fx, fz) - half(r, fx, fz)
	case "nightstand_bed_gap":
		value = math.Abs(-dx*fz+dz*fx) - half(t.rect, -fz, fx) - half(r, -fz, fx)
	}
	typical := "typically touching"
	if stat.Median >= 0 {
		typical = fmt.Sprintf("median %.2f m", stat.Median)
	}
	return fmt.Sprintf("; %s %.2f m (%s: %s, middle half %.2f to %.2f m, %d pairs)", m.label, value,
		s.Source, typical, stat.P25, stat.P75, stat.N)
}

func (s Spacing) relationships(p Piece, at spot, placed []anchor, examples []Example) []string {
	for _, category := range relates[p.Category] {
		t := first(placed, category)
		if t == nil {
			continue
		}
		text := fmt.Sprintf("%s %s (%s)", side(at, t), words(t.Category), t.ID) + s.distanceNote(p, at, t)
		for _, e := range examples {
			if e.Pair == [2]string{p.Category, category} || e.Pair == [2]string{category, p.Category} {
				text += fmt.Sprintf("; pair found in %d of %d %ss (%s:%s)", e.Rooms, e.Total, words(e.RoomType), e.Source, e.SourceID)
				break
			}
		}
		return []string{text}
	}
	return []string{}
}
