# ANDIAMO — Google Maps Platform Integration & Cost/Terms Design

> **Important**: Google Maps Platform is **not free**. Google retired the pooled $200/month credit in favor of per-SKU monthly free caps (e.g., 10,000 free calls/month for Essentials SKUs; no pooling across SKUs). Billing alerts notify but **do not cap spending**—hard API quotas in Google Cloud Console are required.

---

## 1. Selected APIs, SKUs & Screen Mapping

| Product / API | SKU & Free Cap | Pricing Unit (Pay-As-You-Go) | Used In |
|---|---|---|---|
| **Maps JavaScript API** | Dynamic Maps (Essentials: 10,000 free/mo) | Per map load (pan/zoom free) | Customer (Rides, Food, Parcels, Rentals, Intercity), Driver (Active Job Nav), Admin (Live Ops), Partner (Branch/Kitchen Map) |
| **Places API (New)** | Autocomplete + Place Details Essentials (10,000 free/mo) | Per autocomplete request / Place Details request (using minimal `FieldMask`: `id,displayName,formattedAddress,location`) | Customer (Home destination search, Rides pickup/drop, Food address, Parcels pickup/drop) |
| **Routes API** | Compute Routes Essentials (10,000 free/mo) | Per route request (`directions/v2:computeRoutes` with `FieldMask`: `routes.distanceMeters,routes.duration,routes.polyline.encodedPolyline`) | Backend `GoogleMapsProvider` for Rides & Parcels route/ETA/polyline |
| **Geocoding API** | Geocoding Essentials (10,000 free/mo) | Per geocode request | Optional server-side fallback only when coordinates are absent; not needed when Place Details `location` is used |
| **Maps AI** | *Not enabled* | N/A | Deliberately omitted: autocomplete, map rendering, and routing are core Maps Platform functions; no speculative AI wrapper added. |

---

## 2. Architecture, Fare Stability & Provider Isolation
- **Dual-Provider Backend**: `MapsProvider` interface (`Route`, `Autocomplete`, `PlaceDetails`, `ProviderName`) implemented by `GoogleMapsProvider` (with 5s timeout, exponential backoff retry on 5xx/429, and automatic fallback) and `HaversineMapsProvider` (local seeded places + Haversine * 1.28).
- **WebSocket Separation**: Real-time driver movement continues over authenticated WebSocket (`/ws`). Maps only renders those coordinates; Maps is never the source of truth for trip/order status.
- **Fare Stability**: Fare quotes are computed on the server at estimate/create time and persisted in `rides.total_minor` / `parcels.price_minor`. Visual map re-renders never mutate an accepted fare.
- **No Mixing Across Map Providers**: When Google Maps JS is active, Google markers/polylines render on the Google map. When Google is unconfigured, disabled (`MAPS_PROVIDER=local`), or fails, the UI renders Leaflet + OpenStreetMap with local Haversine routes—never drawing Google Routes/Places data onto a non-Google map.
- **Attribution**: Google Maps JS keeps default Google logo and copyright attribution unobstructed (`disableDefaultUI: false` / bottom attribution clear of overlays).

---

## 3. Keys, Security, Cost Control & Data Handling
- **Separate Keys**:
  - `VITE_GOOGLE_MAPS_BROWSER_KEY`: Client-side only for Maps JavaScript API; restrict in GCP by **HTTP referrer** (`http://localhost:5173/*`, `5174/*`, `5175/*`, `5176/*`, `http://127.0.0.1:5173/*`...) and **API restriction** (`Maps JavaScript API`).
  - `GOOGLE_MAPS_SERVER_KEY`: Server-side only (never sent to browser, never logged); restrict in GCP by **API restriction** (`Places API (New)`, `Routes API`) and server IP in production.
- **Disable Flag for Dev/Tests**: `MAPS_PROVIDER=local` (backend) and `VITE_MAPS_PROVIDER=local` (frontend) disable all external Google calls.
- **Data Sent to Google**: Search query text + city bias (`locationBias`) for Autocomplete; origin/destination `lat,lng` for Compute Routes. No user names, emails, phones, OTPs, or payment details are sent.
- **Caching**: Autocomplete is debounced (`300ms`) with session tokens; Google Place Details are not persisted into a permanent local directory (respecting Google Places caching restrictions).
- **Same-City Enforcement**: Local Car/Bike rides reject cross-city pairs (>120 km) with `400 cross_city_not_supported`, directing users to Intercity or Flights.

---

## 4. Features Remaining Simulated
- Simulated payments (`SimulatedPaymentProvider`), simulated airline inventory/PNRs (`flights`), simulated SMS/OTP (`DevLogOTPProvider`), simulated demo FX rates, and the local Driver Simulator.

---

## 5. Steps Required for Account Owner to Enable Live Google Verification
1. Create a Google Cloud Project with billing enabled and set hard daily/per-minute quotas on `Maps JavaScript API`, `Places API (New)`, and `Routes API` (plus budget alerts—noting alerts do not cap spend).
2. Create a restricted **Browser Key** (HTTP referrers `localhost:5173-5176` & `127.0.0.1:5173-5176`, API: Maps JavaScript API) -> set `VITE_GOOGLE_MAPS_BROWSER_KEY` in `.env`.
3. Create a restricted **Server Key** (APIs: Places API (New), Routes API) -> set `GOOGLE_MAPS_SERVER_KEY` in `.env`.
4. Set `MAPS_PROVIDER=auto` and `VITE_MAPS_PROVIDER=auto` in `.env` and restart the backend and Vite servers.
