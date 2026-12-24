package engine

import "testing"

func TestFitFor(t *testing.T) {
	const ram = 100
	cases := []struct {
		size, ram int64
		want      string
	}{
		{0, ram, "unknown"},
		{10, 0, "unknown"},
		{60, ram, "ok"}, // exactly 0.6 is still ok
		{61, ram, "tight"},
		{85, ram, "tight"}, // exactly 0.85 is still tight
		{86, ram, "no"},
	}
	for _, c := range cases {
		if got := FitFor(c.size, c.ram); got != c.want {
			t.Errorf("FitFor(%d, %d) = %q, want %q", c.size, c.ram, got, c.want)
		}
	}
}
