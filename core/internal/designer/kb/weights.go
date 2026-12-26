package kb

import "math"

// Weights are the objective weights of one room purpose, one per term family
// of the solver (system-design.md, section 9.5). They sum to 1.
type Weights struct {
	Function   float64 `yaml:"function"`
	Comfort    float64 `yaml:"comfort"`
	Design     float64 `yaml:"design"`
	StyleValue float64 `yaml:"style_value"`
}

type weightsDoc struct {
	Version  int                `yaml:"version"`
	Purposes map[string]Weights `yaml:"purposes"`
}

// Weights returns the objective weights of a room purpose.
func (k *KB) Weights(purpose string) (Weights, bool) {
	w, ok := k.weights[purpose]
	return w, ok
}

func (k *KB) buildWeights(d weightsDoc) error {
	for _, purpose := range sortedKeys(d.Purposes) {
		key := "purposes." + purpose
		if _, ok := k.programs[purpose]; !ok {
			return fail(fileWeights, key, "no program for this purpose")
		}
		w := d.Purposes[purpose]
		if w.Function < 0 || w.Comfort < 0 || w.Design < 0 || w.StyleValue < 0 {
			return fail(fileWeights, key, "weights must not be negative")
		}
		if sum := w.Function + w.Comfort + w.Design + w.StyleValue; math.Abs(sum-1) > 1e-6 {
			return fail(fileWeights, key, "weights must sum to 1, got %v", sum)
		}
	}
	for _, purpose := range k.Purposes() {
		if _, ok := d.Purposes[purpose]; !ok {
			return fail(fileWeights, "purposes."+purpose, "missing weights for a purpose that has a program")
		}
	}
	k.weights = d.Purposes
	return nil
}
