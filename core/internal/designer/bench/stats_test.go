package bench

import (
	"math"
	"testing"
)

func TestSignTest(t *testing.T) {
	cases := []struct {
		n, k int
		want float64
	}{
		{10, 1, 22.0 / 1024},       // 2 * (1 + 10) / 2^10 = 0.0215
		{20, 5, 43400.0 / 1048576}, // 2 * (1 + 20 + 190 + 1140 + 4845 + 15504) / 2^20
		{4, 0, 0.125},              // 2 * 1 / 16
		{4, 2, 1},                  // 2 * 11 / 16 = 1.375, capped
		{1, 0, 1},                  // 2 * 1 / 2
		{0, 0, 1},                  // no discordant pair
		{10, 9, 22.0 / 1024},       // k is the smaller count whichever way it is given
	}
	for _, c := range cases {
		if got := SignTest(c.n, c.k); math.Abs(got-c.want) > 1e-12 {
			t.Errorf("SignTest(%d, %d) = %v, want %v", c.n, c.k, got, c.want)
		}
	}
	if p := SignTest(10, 1); math.Round(p*10000)/10000 != 0.0215 {
		t.Errorf("n = 10, k = 1 should round to 0.0215, got %v", p)
	}
	if p := SignTest(168, 0); p <= 0 || p > 1e-48 {
		t.Errorf("a large n must not underflow or overflow: %v", p)
	}
}

func TestMeanAndPercentile(t *testing.T) {
	xs := []float64{50, 10, 40, 20, 30}
	if got := Mean(xs); got != 30 {
		t.Errorf("mean = %v", got)
	}
	for p, want := range map[float64]float64{50: 30, 95: 50, 100: 50, 20: 10, 21: 20} {
		if got := Percentile(xs, p); got != want {
			t.Errorf("Percentile(%v) = %v, want %v", p, got, want)
		}
	}
	if Mean(nil) != 0 || Percentile(nil, 50) != 0 {
		t.Error("no values give 0")
	}
	if xs[0] != 50 {
		t.Error("Percentile must not reorder its input")
	}
}
