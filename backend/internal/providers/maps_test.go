package providers

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type quotaTransport struct{ calls int }

func (q *quotaTransport) RoundTrip(*http.Request) (*http.Response, error) {
	q.calls++
	return &http.Response{StatusCode: 429, Body: io.NopCloser(strings.NewReader(""))}, nil
}
func TestRoutesQuotaFallback(t *testing.T) {
	p := NewHybridMapsProvider("google", "test-only", nil)
	q := &quotaTransport{}
	p.Client.Transport = q
	route := p.Route(context.Background(), LatLng{23.79, 90.41}, LatLng{23.82, 90.42}, 28)
	if route.Provider != "local_haversine" || route.DistanceKm <= 0 || q.calls != 2 {
		t.Fatalf("unexpected fallback %s after %d calls", route.Provider, q.calls)
	}
}
func TestTruncatedRoute(t *testing.T) {
	if len(decodePolyline("_p~iF~ps|U_ulL")) != 0 {
		t.Error("partial route accepted")
	}
}
