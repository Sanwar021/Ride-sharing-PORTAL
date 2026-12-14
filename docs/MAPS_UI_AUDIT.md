## Current implementation review

Customer home and ride forms use place selection. Food uses delivery search. Parcels now use place selection and driving previews. Ride polling previously requested a route on every read. Rental, share, driver, admin and kitchen views render maps. Station, airport, branch and courier guidance coverage is incomplete.

# ANDIAMO — Maps & Location Workflow Audit

**Audit Date**: 2026-12-14  
**Baseline**: Inspected running local apps (`5173`–`5176`), backend (`8080`), `shared-ui/src/MapView.tsx`, `backend/internal/providers/providers.go`, and `docs/screenshots/after/`.

---

## 1. Current Location & Map Inventory

| App | Screen | Current Map / Location Behavior | Gaps Identified |
|---|---|---|---|
| **Customer** | Home (`/`) | Static quick buttons (`Book a Ride`, `Order Food`, `Search Flights`). | No destination search bar on Home to jump directly into Rides with a pre-selected destination. |
| **Customer** | Rides (`/rides`) | `MapView` (Leaflet + OSM) with `<select>` dropdowns for seeded places; `HaversineMapsProvider` straight-line * 1.28 + curved polyline. | Dropdowns instead of debounced place autocomplete; no cross-city rejection (can request a local ride from Dhaka to Rome!); no provider diagnostics indicator. |
| **Customer** | Food (`/food`) | Text input for delivery address; no map showing restaurant & delivery pin. | Missing restaurant location map and delivery address place search. |
| **Customer** | Parcels (`/parcels`) | `<select>` dropdowns for pickup/drop-off; no map preview of route. | Missing route map preview & place search. |
| **Customer** | Rentals (`/rentals`) | City code badge only; no pickup/return branch map. | Missing pickup branch map view for selected vehicle/city. |
| **Customer** | Intercity (`/intercity`) | Text labels (`Dhaka → Chattogram`); no terminal/station map. | Missing station/terminal map context for selected route. |
| **Customer** | Flights (`/flights`) | Airport IATA codes (`DAC`, `DXB`, `FCO`, `JFK`). | Airport search/info works; flights remain independent of Maps APIs (good). |
| **Driver** | Jobs (`/`) | Text-only pickup/drop-off addresses; no navigation map or GPS permission/loss handling. | Missing live route map for active job, browser `navigator.geolocation` permission handling, GPS-unavailable & offline/connection-loss states. |
| **Admin** | Overview (`/`) | `MapView` showing active rides in Dhaka (`live-trips`). | Missing provider diagnostics badge and delivery/parcel markers on live ops map. |
| **Partner** | Restaurant & Rental | Text addresses only. | Missing restaurant location / rental branch map preview. |

---

## 2. Backend Maps Architecture Baseline
- `MapsProvider` interface in `backend/internal/providers/providers.go` only defines `Route(ctx, origin, dest, speedKmh)`.
- No `GoogleMapsProvider`, no `Autocomplete` or `PlaceDetails` endpoints, no `/api/v1/maps/diagnostics` endpoint, and no cross-city distance guard on `rides/estimate` or `rides`.
- Existing 7 services, auth, WebSockets, and concurrency locks (`go test -v ./...` exit 0) are healthy and preserved.
