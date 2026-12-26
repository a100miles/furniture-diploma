package engine

// Distance is the structural distance in [0, 1] between two proposals that
// the selection uses to keep the proposals apart: half for the anchor standing
// on another wall, 0.3 for the layouts and 0.2 for the product families.
// family maps a product id to its family id; an empty answer means the
// product is its own family, as in the engine.
func Distance(a, b Proposal, family func(productID string) string) float64 {
	own := func(id string) string {
		if f := family(id); f != "" {
			return f
		}
		return id
	}
	return distance(fingerprintOf(a.Graph, own), fingerprintOf(b.Graph, own))
}
