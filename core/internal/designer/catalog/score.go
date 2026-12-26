package catalog

import (
	"math"
	"sort"
	"strconv"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

// pricePercentiles returns, for each usable product, its price percentile in
// [0, 1] among the usable products of the same role (mid-rank for equal
// prices; a role with a single product gets 0.5). Unusable products get 0.
func pricePercentiles(products []model.Product) []float64 {
	prices := map[string][]int{}
	for _, p := range products {
		if usable(p) {
			prices[p.Role] = append(prices[p.Role], p.PriceKZT)
		}
	}
	for _, ps := range prices {
		sort.Ints(ps)
	}
	out := make([]float64, len(products))
	for i, p := range products {
		if !usable(p) {
			continue
		}
		ps := prices[p.Role]
		if len(ps) == 1 {
			out[i] = 0.5
			continue
		}
		less := sort.SearchInts(ps, p.PriceKZT)
		notGreater := sort.SearchInts(ps, p.PriceKZT+1)
		equal := notGreater - less
		out[i] = (float64(less) + float64(equal-1)/2) / float64(len(ps)-1)
	}
	return out
}

// baselineUnary is a PLACEHOLDER for the taste model. It is a value proxy:
// pricier products of a role score higher (0.3 for the cheapest, 0.7 for the
// dearest), so the assignment spends the budget instead of always choosing
// the cheapest item. It says nothing about taste.
func baselineUnary(percentile float64) float64 {
	return 0.3 + 0.4*percentile
}

// colourAnchors are reference colours in CIELAB (L, a, b) spread over the
// colours furniture comes in: a neutral ramp from white to black, the wood and
// textile browns, and one point per strong hue.
var colourAnchors = [][3]float64{
	{96, 0, 0}, {80, 0, 0}, {62, 0, 0}, {42, 0, 0}, {18, 0, 0}, // white to black
	{82, 4, 18}, {62, 12, 28}, {40, 16, 24}, // beige, light wood, brown
	{48, 55, 35}, {66, 34, 55}, {84, 2, 70}, // red, orange, yellow
	{56, -32, 28}, {42, 8, -42}, {74, 24, 4}, {42, 34, -34}, // green, blue, pink, purple
}

// colourSpreadLab is the CIELAB distance at which two colours stop counting
// as similar (the width of the kernel below). 25 is roughly the step between
// neighbouring anchors of the neutral ramp.
const colourSpreadLab = 25.0

// colourAttr converts "#rrggbb" to a vector whose cosine similarity with
// another colour's vector falls as the two colours move apart in CIELAB:
// each component is a Gaussian kernel of the distance to one anchor colour.
// A plain (L, a, b) vector would not do, because cosine compares directions
// and all light neutrals point the same way. It returns nil for a missing or
// malformed colour. This stands in for real style vectors until the ML
// service exists.
func colourAttr(hex string) []float32 {
	if len(hex) != 7 || hex[0] != '#' {
		return nil
	}
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return nil
	}
	l, a, b := srgbToLab(float64(v>>16&0xff)/255, float64(v>>8&0xff)/255, float64(v&0xff)/255)
	out := make([]float32, len(colourAnchors))
	for i, c := range colourAnchors {
		d2 := (l-c[0])*(l-c[0]) + (a-c[1])*(a-c[1]) + (b-c[2])*(b-c[2])
		out[i] = float32(math.Exp(-d2 / (2 * colourSpreadLab * colourSpreadLab)))
	}
	return out
}

// srgbToLab converts sRGB in [0, 1] to CIELAB under the D65 white point.
func srgbToLab(r, g, b float64) (l, a, bb float64) {
	r, g, b = linearise(r), linearise(g), linearise(b)
	x := (0.4124564*r + 0.3575761*g + 0.1804375*b) / 0.95047
	y := 0.2126729*r + 0.7151522*g + 0.0721750*b
	z := (0.0193339*r + 0.1191920*g + 0.9503041*b) / 1.08883
	fx, fy, fz := labF(x), labF(y), labF(z)
	return 116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)
}

func linearise(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func labF(t float64) float64 {
	const delta = 6.0 / 29
	if t > delta*delta*delta {
		return math.Cbrt(t)
	}
	return t/(3*delta*delta) + 4.0/29
}
