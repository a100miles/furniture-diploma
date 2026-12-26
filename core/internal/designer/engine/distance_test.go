package engine

import "testing"

func TestDistanceMatchesTheSelection(t *testing.T) {
	resp := mustDesign(t, testRequest("bedroom"))
	if len(resp.Proposals) < 2 {
		t.Skipf("need two proposals, got %d", len(resp.Proposals))
	}
	family := func(string) string { return "" }
	a, b := resp.Proposals[0], resp.Proposals[1]
	if d := Distance(a, a, family); d != 0 {
		t.Errorf("distance to itself = %v", d)
	}
	want := distance(fingerprintOf(a.Graph, func(id string) string { return id }), fingerprintOf(b.Graph, func(id string) string { return id }))
	if got := Distance(a, b, family); got != want || got <= 0 || got > 1 {
		t.Errorf("Distance = %v, selection distance = %v", got, want)
	}
}
