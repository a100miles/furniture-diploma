package score

import "testing"

// Both benchmarks score the sample bedroom plus six more nightstands, 10 nodes, a typical size for the search.
func BenchmarkFast(b *testing.B) {
	room, slots, g := sampleBedroom()
	s := newScorer(b, room, "bedroom", slots)
	for i := 0; i < 6; i++ {
		n := g.Nodes[1]
		n.ID = "extra"
		n.Pose.ZMM += 50 * i
		g.Nodes = append(g.Nodes, n)
	}
	if len(g.Nodes) != 10 {
		b.Fatal("want 10 nodes")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Fast(g)
	}
}

func BenchmarkFull(b *testing.B) {
	room, slots, g := sampleBedroom()
	s := newScorer(b, room, "bedroom", slots)
	for i := 0; i < 6; i++ {
		n := g.Nodes[1]
		n.ID = "extra"
		n.Pose.ZMM += 50 * i
		g.Nodes = append(g.Nodes, n)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Full(g, nil)
	}
}
