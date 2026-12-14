package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type PlaceSuggestion struct {
	PlaceID  string  `json:"place_id"`
	Name     string  `json:"name"`
	Address  string  `json:"address"`
	CityCode string  `json:"city_code,omitempty"`
	Lat      float64 `json:"lat,omitempty"`
	Lng      float64 `json:"lng,omitempty"`
	Provider string  `json:"provider"`
}

type FullMapsProvider interface {
	MapsProvider
	Autocomplete(ctx context.Context, query, cityCode, sessionToken string) ([]PlaceSuggestion, string)
	PlaceDetails(ctx context.Context, placeID, sessionToken string) (PlaceSuggestion, error)
	Diagnostics() map[string]any
}

type HybridMapsProvider struct {
	Mode      string // auto | google | local
	ServerKey string
	Pool      *pgxpool.Pool
	Client    *http.Client
	Local     HaversineMapsProvider
}

func NewHybridMapsProvider(mode, serverKey string, pool *pgxpool.Pool) *HybridMapsProvider {
	if mode == "" {
		mode = "auto"
	}
	return &HybridMapsProvider{
		Mode:      strings.ToLower(mode),
		ServerKey: strings.TrimSpace(serverKey),
		Pool:      pool,
		Client:    &http.Client{Timeout: 5 * time.Second},
		Local:     HaversineMapsProvider{},
	}
}

func (p *HybridMapsProvider) useGoogle() bool {
	if p.Mode != "auto" && p.Mode != "google" {
		return false
	}
	return p.ServerKey != ""
}

func (p *HybridMapsProvider) Diagnostics() map[string]any {
	active := "local"
	if p.useGoogle() {
		active = "google"
	}
	return map[string]any{
		"mode":                 p.Mode,
		"google_configured":    p.ServerKey != "",
		"active_provider":      active,
		"attribution_required": active == "google",
		"fallback_available":   true,
	}
}

func (p *HybridMapsProvider) Route(ctx context.Context, origin, dest LatLng, speedKmh float64) RouteResult {
	if p.useGoogle() {
		if res, err := p.googleRoute(ctx, origin, dest); err == nil {
			return res
		}
	}
	return p.Local.Route(ctx, origin, dest, speedKmh)
}

func (p *HybridMapsProvider) RouteWithProvider(ctx context.Context, origin, dest LatLng, speedKmh float64) (RouteResult, string) {
	if p.useGoogle() {
		if res, err := p.googleRoute(ctx, origin, dest); err == nil {
			return res, "google_routes"
		}
	}
	return p.Local.Route(ctx, origin, dest, speedKmh), "local_haversine"
}

func (p *HybridMapsProvider) googleRoute(ctx context.Context, origin, dest LatLng) (RouteResult, error) {
	payload := map[string]any{
		"origin": map[string]any{
			"location": map[string]any{"latLng": map[string]any{"latitude": origin.Lat, "longitude": origin.Lng}},
		},
		"destination": map[string]any{
			"location": map[string]any{"latLng": map[string]any{"latitude": dest.Lat, "longitude": dest.Lng}},
		},
		"travelMode": "DRIVE",
	}
	b, _ := json.Marshal(payload)

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt*250) * time.Millisecond)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://routes.googleapis.com/directions/v2:computeRoutes", bytes.NewReader(b))
		if err != nil {
			return RouteResult{}, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Goog-Api-Key", p.ServerKey)
		req.Header.Set("X-Goog-FieldMask", "routes.distanceMeters,routes.duration,routes.polyline.encodedPolyline")

		resp, err := p.Client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		if resp.StatusCode >= 500 || resp.StatusCode == 429 {
			lastErr = fmt.Errorf("routes status %d", resp.StatusCode)
			continue
		}
		if resp.StatusCode != 200 {
			return RouteResult{}, fmt.Errorf("routes status %d", resp.StatusCode)
		}
		var parsed struct {
			Routes []struct {
				DistanceMeters int    `json:"distanceMeters"`
				Duration       string `json:"duration"`
				Polyline       struct {
					EncodedPolyline string `json:"encodedPolyline"`
				} `json:"polyline"`
			} `json:"routes"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Routes) == 0 {
			return RouteResult{}, errors.New("no routes returned")
		}
		rt := parsed.Routes[0]
		sec, _ := strconv.Atoi(strings.TrimSuffix(rt.Duration, "s"))
		poly := decodePolyline(rt.Polyline.EncodedPolyline)
		if len(poly) < 2 || sec <= 0 || rt.DistanceMeters <= 0 {
			return RouteResult{}, errors.New("incomplete route")
		}
		return RouteResult{
			Provider:    "google_routes",
			DistanceKm:  math.Max(0.5, math.Round((float64(rt.DistanceMeters)/1000.0)*100)/100),
			DurationMin: int(math.Max(2, math.Round(float64(sec)/60.0))),
			Polyline:    poly,
		}, nil
	}
	return RouteResult{}, lastErr
}

func (p *HybridMapsProvider) Autocomplete(ctx context.Context, query, cityCode, sessionToken string) ([]PlaceSuggestion, string) {
	q := strings.TrimSpace(query)
	if p.useGoogle() && len(q) >= 2 {
		if items, err := p.googleAutocomplete(ctx, q, cityCode, sessionToken); err == nil && len(items) > 0 {
			return items, "google_places"
		}
	}
	return p.localAutocomplete(ctx, q, cityCode), "local_seeded"
}

func (p *HybridMapsProvider) googleAutocomplete(ctx context.Context, q, cityCode, sessionToken string) ([]PlaceSuggestion, error) {
	body := map[string]any{"input": q}
	if sessionToken != "" {
		body["sessionToken"] = sessionToken
	}
	if center, ok := cityCenter(cityCode); ok {
		body["locationBias"] = map[string]any{
			"circle": map[string]any{
				"center": map[string]any{"latitude": center.Lat, "longitude": center.Lng},
				"radius": 35000.0,
			},
		}
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://places.googleapis.com/v1/places:autocomplete", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", p.ServerKey)

	resp, err := p.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("places status %d", resp.StatusCode)
	}
	var parsed struct {
		Suggestions []struct {
			PlacePrediction struct {
				PlaceID string `json:"placeId"`
				Text    struct {
					Text string `json:"text"`
				} `json:"text"`
				StructuredFormat struct {
					MainText struct {
						Text string `json:"text"`
					} `json:"mainText"`
					SecondaryText struct {
						Text string `json:"text"`
					} `json:"secondaryText"`
				} `json:"structuredFormat"`
			} `json:"placePrediction"`
		} `json:"suggestions"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&parsed); err != nil {
		return nil, err
	}
	out := make([]PlaceSuggestion, 0, len(parsed.Suggestions))
	for _, s := range parsed.Suggestions {
		pr := s.PlacePrediction
		if pr.PlaceID == "" {
			continue
		}
		name := pr.StructuredFormat.MainText.Text
		if name == "" {
			name = pr.Text.Text
		}
		out = append(out, PlaceSuggestion{
			PlaceID:  pr.PlaceID,
			Name:     name,
			Address:  pr.StructuredFormat.SecondaryText.Text,
			Provider: "google_places",
		})
	}
	return out, nil
}

func (p *HybridMapsProvider) localAutocomplete(ctx context.Context, q, cityCode string) []PlaceSuggestion {
	rows, err := p.Pool.Query(ctx, `
		SELECT p.id::text, c.code, p.name, p.address, p.lat, p.lng
		FROM places p JOIN cities c ON c.id = p.city_id
		WHERE ($1 = '' OR c.code = $1)
		  AND ($2 = '' OR p.name ILIKE '%'||$2||'%' OR p.address ILIKE '%'||$2||'%')
		ORDER BY p.name LIMIT 15`, strings.ToUpper(cityCode), q)
	if err != nil {
		return []PlaceSuggestion{}
	}
	defer rows.Close()
	out := make([]PlaceSuggestion, 0)
	for rows.Next() {
		var id, cc, nm, addr string
		var lat, lng float64
		if rows.Scan(&id, &cc, &nm, &addr, &lat, &lng) == nil {
			out = append(out, PlaceSuggestion{
				PlaceID: id, CityCode: cc, Name: nm, Address: addr, Lat: lat, Lng: lng, Provider: "local_seeded",
			})
		}
	}
	return out
}

func (p *HybridMapsProvider) PlaceDetails(ctx context.Context, placeID, sessionToken string) (PlaceSuggestion, error) {
	// Check local UUID first
	var cc, nm, addr string
	var lat, lng float64
	if err := p.Pool.QueryRow(ctx, `
		SELECT c.code, p.name, p.address, p.lat, p.lng
		FROM places p JOIN cities c ON c.id = p.city_id WHERE p.id::text = $1`, placeID,
	).Scan(&cc, &nm, &addr, &lat, &lng); err == nil {
		return PlaceSuggestion{PlaceID: placeID, CityCode: cc, Name: nm, Address: addr, Lat: lat, Lng: lng, Provider: "local_seeded"}, nil
	}

	if !p.useGoogle() {
		return PlaceSuggestion{}, errors.New("place not found")
	}

	url := fmt.Sprintf("https://places.googleapis.com/v1/places/%s", placeID)
	if sessionToken != "" {
		url += "?sessionToken=" + sessionToken
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return PlaceSuggestion{}, err
	}
	req.Header.Set("X-Goog-Api-Key", p.ServerKey)
	req.Header.Set("X-Goog-FieldMask", "id,displayName,formattedAddress,location")

	resp, err := p.Client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		if resp != nil {
			_ = resp.Body.Close()
		}
		return PlaceSuggestion{}, errors.New("google place details unavailable")
	}
	defer resp.Body.Close()

	var parsed struct {
		ID          string `json:"id"`
		DisplayName struct {
			Text string `json:"text"`
		} `json:"displayName"`
		FormattedAddress string `json:"formattedAddress"`
		Location         struct {
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"location"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&parsed); err != nil {
		return PlaceSuggestion{}, err
	}
	return PlaceSuggestion{
		PlaceID:  parsed.ID,
		Name:     parsed.DisplayName.Text,
		Address:  parsed.FormattedAddress,
		Lat:      parsed.Location.Latitude,
		Lng:      parsed.Location.Longitude,
		Provider: "google_places",
	}, nil
}

func cityCenter(code string) (LatLng, bool) {
	switch strings.ToUpper(code) {
	case "DAC":
		return LatLng{Lat: 23.8103, Lng: 90.4125}, true
	case "ROM":
		return LatLng{Lat: 41.9028, Lng: 12.4964}, true
	case "NYC":
		return LatLng{Lat: 40.7128, Lng: -74.0060}, true
	default:
		return LatLng{}, false
	}
}

func HaversineKm(a, b LatLng) float64 {
	const R = 6371.0
	dLat := (b.Lat - a.Lat) * math.Pi / 180
	dLng := (b.Lng - a.Lng) * math.Pi / 180
	x := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(a.Lat*math.Pi/180)*math.Cos(b.Lat*math.Pi/180)*
			math.Sin(dLng/2)*math.Sin(dLng/2)
	return R * 2 * math.Atan2(math.Sqrt(x), math.Sqrt(1-x))
}

func decodePolyline(enc string) []LatLng {
	var poly []LatLng
	index, lat, lng := 0, 0, 0
	for index < len(enc) {
		var shift, result int
		for {
			if index >= len(enc) || shift > 30 || enc[index] < 63 || enc[index] > 126 {
				return nil
			}
			b := int(enc[index]) - 63
			index++
			result |= (b & 0x1f) << shift
			shift += 5
			if b < 0x20 {
				break
			}
		}
		if result&1 != 0 {
			lat += ^(result >> 1)
		} else {
			lat += result >> 1
		}
		shift, result = 0, 0
		for {
			if index >= len(enc) || shift > 30 || enc[index] < 63 || enc[index] > 126 {
				return nil
			}
			b := int(enc[index]) - 63
			index++
			result |= (b & 0x1f) << shift
			shift += 5
			if b < 0x20 {
				break
			}
		}
		if result&1 != 0 {
			lng += ^(result >> 1)
		} else {
			lng += result >> 1
		}
		poly = append(poly, LatLng{Lat: float64(lat) / 1e5, Lng: float64(lng) / 1e5})
	}
	return poly
}
