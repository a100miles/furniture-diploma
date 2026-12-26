package shop

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Weights of the soft criteria.
const (
	styleWeight = .5
	sizeWeight  = .3
	priceWeight = .2
)

// maxAreaShare is the largest acceptable part of the floor for one piece.
const maxAreaShare = .25

// RoomTypes are the usual pieces of each room.
var RoomTypes = map[string][]string{
	"living_room": {"sofa", "coffee_table", "tv_stand", "armchair", "bookshelf"},
	"bedroom":     {"bed", "nightstand", "wardrobe"},
	"office":      {"desk", "office_chair", "bookshelf"},
}

// budgetShare is the part of the budget a category typically takes.
var budgetShare = map[string]float64{"sofa": .35, "bed": .40, "wardrobe": .25, "desk": .30, "office_chair": .20,
	"armchair": .12, "tv_stand": .12, "coffee_table": .08, "bookshelf": .08, "nightstand": .05}

// compatible is how well another style goes with the requested one.
var compatible = map[string]map[string]float64{
	"scandinavian": {"minimalist": .7, "modern": .5, "loft": .3, "classic": .1},
	"modern":       {"minimalist": .7, "loft": .5, "scandinavian": .5, "classic": .3},
	"classic":      {"modern": .3, "scandinavian": .1, "loft": .1, "minimalist": .1},
	"loft":         {"modern": .5, "minimalist": .4, "scandinavian": .3, "classic": .1},
	"minimalist":   {"scandinavian": .7, "modern": .7, "loft": .4, "classic": .1},
}

// idealWidth is the width of a large piece as a fraction of the longest wall.
var idealWidth = map[string]float64{"sofa": .5, "bed": .45, "wardrobe": .35, "tv_stand": .4, "desk": .35}

// Query asks for pieces for one room.
type Query struct {
	Width, Length float64
	Style         string
	Budget        int
	Categories    []string
	Top           int // options per category
}

// Offer is a scored product with the reasons for its score.
type Offer struct {
	Item    Item     `json:"item"`
	Score   float64  `json:"score"`
	Reasons []string `json:"reasons"`
}

// Options are the best products of one category.
type Options struct {
	Category string  `json:"category"`
	Options  []Offer `json:"options"`
}

// Advice holds ranked options and one set that fits the budget if any does.
type Advice struct {
	Categories   []Options `json:"categories"`
	Bundle       []string  `json:"bundle"`
	BundlePrice  int       `json:"bundle_price"`
	WithinBudget bool      `json:"within_budget"`
}

// Recommend drops products that cannot work, scores the rest by style, size
// and price, and picks one per category within the budget.
func (c *Catalogue) Recommend(q Query) Advice {
	total := 0.
	for _, category := range q.Categories {
		total += share(category)
	}
	out := Advice{Categories: []Options{}, Bundle: []string{}}
	var ranked []Options
	for _, category := range q.Categories {
		planned := float64(q.Budget) * share(category) / total
		offers := []Offer{}
		for _, item := range c.Search(Filter{Category: category, MaxPrice: &q.Budget}) {
			if fits(item, q) {
				offers = append(offers, offer(item, q, planned))
			}
		}
		slices.SortStableFunc(offers, func(a, b Offer) int {
			return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(a.Item.Price, b.Item.Price))
		})
		ranked = append(ranked, Options{category, offers})
		out.Categories = append(out.Categories, Options{category, offers[:min(len(offers), q.Top)]})
	}
	for _, o := range bundle(ranked, q.Budget) {
		out.Bundle = append(out.Bundle, o.Item.ID)
		out.BundlePrice += o.Item.Price
	}
	out.WithinBudget = out.BundlePrice <= q.Budget
	return out
}

// bundle starts from the best option of every category. While over budget it
// makes the swap that loses the least score per tenge saved.
func bundle(ranked []Options, budget int) []Offer {
	var chosen []Offer
	var options [][]Offer
	total := 0
	for _, r := range ranked {
		if len(r.Options) > 0 {
			chosen, options = append(chosen, r.Options[0]), append(options, r.Options)
			total += r.Options[0].Item.Price
		}
	}
	for total > budget {
		least, at, swap := math.Inf(1), -1, Offer{}
		for i, current := range chosen {
			for _, o := range options[i] {
				if saved := current.Item.Price - o.Item.Price; saved > 0 {
					if loss := (current.Score - o.Score) / float64(saved); loss < least {
						least, at, swap = loss, i, o
					}
				}
			}
		}
		if at < 0 {
			break
		}
		total += swap.Item.Price - chosen[at].Item.Price
		chosen[at] = swap
	}
	return chosen
}

func share(category string) float64 {
	if s, ok := budgetShare[category]; ok {
		return s
	}
	return .1
}

func fits(item Item, q Query) bool {
	return max(item.Width, item.Depth) <= max(q.Width, q.Length) && min(item.Width, item.Depth) <= min(q.Width, q.Length) &&
		item.Width*item.Depth <= maxAreaShare*q.Width*q.Length
}

func offer(item Item, q Query, planned float64) Offer {
	style, styleReason := styleScore(item, q.Style)
	size, sizeReason := sizeScore(item, q)
	price, priceReason := priceScore(item, planned)
	score := styleWeight*style + sizeWeight*size + priceWeight*price
	return Offer{item, math.Round(score*1000) / 1000, []string{styleReason, sizeReason, priceReason}}
}

func styleScore(item Item, style string) (float64, string) {
	if slices.Contains(item.Styles, style) {
		return 1, "Matches your " + style + " style"
	}
	best, value := "", -1.
	for _, s := range item.Styles {
		if v := compatible[style][s]; v > value {
			best, value = s, v
		}
	}
	if best == "" {
		return 0, "Style is not listed"
	}
	verb := "contrasts"
	if value >= .5 {
		verb = "goes well"
	}
	return value, fmt.Sprintf("%s style, %s with %s", strings.ToUpper(best[:1])+best[1:], verb, style)
}

func sizeScore(item Item, q Query) (float64, string) {
	wall := max(q.Width, q.Length)
	ideal, ok := idealWidth[item.Category]
	if !ok {
		part := item.Width * item.Depth / (q.Width * q.Length)
		return 1 - min(1, part/maxAreaShare)*.5, fmt.Sprintf("Takes %.0f%% of the floor area", part*100)
	}
	ratio := item.Width / wall
	value := max(0, 1-math.Abs(ratio-ideal)/ideal)
	switch {
	case value >= .6:
		return value, fmt.Sprintf("Width %.2f m suits a %.1f m wall", item.Width, wall)
	case ratio > ideal:
		return value, fmt.Sprintf("Width %.2f m is large for a %.1f m wall", item.Width, wall)
	default:
		return value, fmt.Sprintf("Width %.2f m is small for a %.1f m wall", item.Width, wall)
	}
}

func priceScore(item Item, planned float64) (float64, string) {
	price := float64(item.Price)
	if price <= planned {
		return 1, fmt.Sprintf("%s is within the planned %s for this item", kzt(price), kzt(planned))
	}
	over := (price - planned) / planned
	return max(0, 1-over), fmt.Sprintf("%s is %.0f%% above the planned %s", kzt(price), over*100, kzt(planned))
}

// kzt writes 1234567 as "1 234 567 ₸".
func kzt(amount float64) string {
	digits := strconv.Itoa(int(math.RoundToEven(amount)))
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(d)
	}
	return b.String() + " ₸"
}
