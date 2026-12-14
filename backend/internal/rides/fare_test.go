package rides

import (
	"github.com/andiamo/backend/internal/providers"
	"testing"
)

func TestRideFare(t *testing.T) {
	for _, c := range []struct {
		km              float64
		minutes         int
		sub, surge, tax int64
	}{
		{0.8, 3, 6000, 1500, 375},
		{1.15, 12, 8240, 2060, 515},
	} {
		sub, surge, tax := rideFare(providers.RouteResult{DistanceKm: c.km, DurationMin: c.minutes}, 4000, 1600, 200, 6000, 125, 500)
		if sub != c.sub || surge != c.surge || tax != c.tax {
			t.Errorf("fare %v: %d %d %d", c, sub, surge, tax)
		}
	}
}
