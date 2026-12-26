package assign

import "slices"

// refine runs block-coordinate ascent from the unary optimum. Each round
// adds to every option a bonus for how well it matches the currently chosen
// options of the other items, re-solves exactly, and keeps the result only
// when the true objective improves. Since the start is the unary optimum and
// only improvements are kept, the objective never falls.
func (in instance) refine(best Result) Result {
	for round := 0; round < in.p.Rounds; round++ {
		adjusted := in.withBonus(best.Choice)
		choice := in.pick(in.table(adjusted), adjusted)
		if slices.Equal(choice, best.Choice) {
			break
		}
		next := in.evaluate(choice)
		if next.Objective <= best.Objective+eps {
			break
		}
		best = next
	}
	return best
}

// withBonus returns the option scores plus Lambda times the mean cosine
// similarity of each option to the chosen options of the other items. Items
// and options without an Attr vector get no bonus and give none.
func (in instance) withBonus(choice []int) [][]float64 {
	out := make([][]float64, len(in.score))
	for i, item := range in.p.Items {
		out[i] = slices.Clone(in.score[i])
		for j, o := range item.Options {
			if len(o.Attr) == 0 {
				continue
			}
			sum, n := 0.0, 0
			for k, other := range in.p.Items {
				if k == i {
					continue
				}
				if attr := other.Options[choice[k]].Attr; len(attr) > 0 {
					sum += cosine(o.Attr, attr)
					n++
				}
			}
			if n > 0 {
				out[i][j] += in.p.Lambda * sum / float64(n)
			}
		}
	}
	return out
}
