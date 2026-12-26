package catalog

import (
	"fmt"
	"math/rand"

	"github.com/a100miles/furniture-diploma/core/internal/designer/model"
)

func rectRoom(w, d int) model.Room {
	return model.Room{
		Polygon:  []model.Vec{{X: 0, Z: 0}, {X: w, Z: 0}, {X: w, Z: d}, {X: 0, Z: d}},
		HeightMM: 2700,
	}
}

// product builds a floor-standing rect product with a unique family.
func product(id, role string, w, d, price int) model.Product {
	return model.Product{
		ID: id, Store: "t", ExternalID: id, Name: id, Type: role + ".t", Role: role,
		DimsMM: [3]int{w, d, 800}, PriceKZT: price, FamilyID: "fam-" + id,
		Shape: model.Shape{Kind: model.ShapeRect},
	}
}

func cand(id string, w, d, price int, unary float64) model.Candidate {
	return model.Candidate{Product: product(id, "sofa", w, d, price), Unary: unary}
}

// randomProducts returns n synthetic products of the role with even sizes.
func randomProducts(rng *rand.Rand, role string, n int) []model.Product {
	out := make([]model.Product, n)
	for i := range out {
		id := fmt.Sprintf("%s-%d", role, i)
		out[i] = product(id, role, 2*(400+rng.Intn(800)), 2*(200+rng.Intn(300)), 1000*(1+rng.Intn(100)))
	}
	return out
}

func ids(cands []model.Candidate) []string {
	out := make([]string, len(cands))
	for i, c := range cands {
		out[i] = c.Product.ID
	}
	return out
}
