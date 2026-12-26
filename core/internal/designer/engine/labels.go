package engine

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// Thresholds above which a proposal earns a label against the best one.
const (
	labelBest      = "Best overall"
	labelAlternate = "Alternative layout"
	labelFloor     = "More open floor"
	labelFurniture = "More furniture"
	labelStorage   = "More storage"
	floorGain      = 0.03 // free floor, as a share of the room
	cheaperShare   = 0.05 // price, as a share of the best proposal's
	storageGainMM  = 300  // total width of wardrobes, shelving and dressers
	thousandKZT    = 1000
)

// storageRoles are the roles whose width counts as storage.
var storageRoles = []string{"wardrobe", "shelving", "dresser"}

// advantage is one way a proposal beats the best one. relative is the gain
// as a share of the best proposal's value, so that gains of different units
// can be compared.
type advantage struct {
	label    string
	relative float64
}

// labelOf names a proposal by its largest advantage over the best one. The
// best proposal is "Best overall"; one without any advantage is an
// "Alternative layout".
func (d *designer) labelOf(best, other design, index int) string {
	return d.labelAvoiding(best, other, index, nil)
}

// labelAvoiding is labelOf restricted to labels not yet taken: two proposals
// with the same name would tell the user nothing, so a proposal whose largest
// advantage is already named falls back to its next one, and finally to a
// numbered "Alternative layout".
func (d *designer) labelAvoiding(best, other design, index int, taken map[string]bool) string {
	if index == 0 {
		return labelBest
	}
	label, top := "", 0.0
	for _, a := range d.advantages(best, other) {
		if a.relative > top && !taken[a.label] {
			label, top = a.label, a.relative
		}
	}
	if label != "" {
		return label
	}
	if !taken[labelAlternate] {
		return labelAlternate
	}
	return fmt.Sprintf("%s %d", labelAlternate, index+1)
}

// advantages lists the advantages of other over best in a fixed order, which
// breaks ties between equal relative gains.
func (d *designer) advantages(best, other design) []advantage {
	var out []advantage
	if open, was := d.freeFloor(other), d.freeFloor(best); open-was >= floorGain {
		out = append(out, advantage{labelFloor, relativeGain(open-was, was)})
	}
	if saved := best.totalKZT - other.totalKZT; float64(saved) >= cheaperShare*float64(best.totalKZT) {
		label := fmt.Sprintf("Saves %s KZT", Money(roundToThousands(saved)))
		out = append(out, advantage{label, relativeGain(float64(saved), float64(best.totalKZT))})
	}
	if more := len(other.graph.Nodes) - len(best.graph.Nodes); more > 0 {
		out = append(out, advantage{labelFurniture, relativeGain(float64(more), float64(len(best.graph.Nodes)))})
	}
	if more := storageWidth(other) - storageWidth(best); more >= storageGainMM {
		out = append(out, advantage{labelStorage, relativeGain(float64(more), float64(storageWidth(best)))})
	}
	return out
}

// relativeGain is gain as a share of base; a gain over nothing counts as 1.
func relativeGain(gain, base float64) float64 {
	if base <= 0 {
		return 1
	}
	return gain / base
}

// freeFloor is the share of the room floor that no bounding box covers. It is
// the quantity of the score term "openness".
func (d *designer) freeFloor(ds design) float64 {
	var covered float64
	for _, n := range ds.graph.Nodes {
		covered += float64(n.DimsMM[0]) * float64(n.DimsMM[1])
	}
	return 1 - covered/d.roomAreaMM2()
}

func (d *designer) roomAreaMM2() float64 {
	return math.Abs(float64(model.SignedArea2(d.room.Polygon))) / 2
}

// storageWidth is the total width of the storage items of a design, in mm.
func storageWidth(ds design) int {
	total := 0
	for _, n := range ds.graph.Nodes {
		if slices.Contains(storageRoles, n.Role) {
			total += n.DimsMM[0]
		}
	}
	return total
}

// roundToThousands rounds an amount to the nearest thousand.
func roundToThousands(kzt int) int {
	return (kzt + thousandKZT/2) / thousandKZT * thousandKZT
}

// Money writes an amount with its digits grouped in threes by spaces.
func Money(kzt int) string {
	digits := fmt.Sprint(kzt)
	sign := ""
	if kzt < 0 {
		sign, digits = "-", digits[1:]
	}
	var parts []string
	for len(digits) > 3 {
		parts = append([]string{digits[len(digits)-3:]}, parts...)
		digits = digits[:len(digits)-3]
	}
	return sign + strings.Join(append([]string{digits}, parts...), " ")
}
