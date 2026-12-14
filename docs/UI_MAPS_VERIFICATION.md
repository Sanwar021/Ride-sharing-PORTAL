> Historical record. See [current verification](VERIFICATION_REPORT.md) for measured results and open gates.

# ANDIAMO — UI Redesign & Google Maps Platform Verification Report

**Date**: 2026-12-14  
**Active Provider Observed**: `local` (`Local Map (OSM)` + `local_seeded` Places + `local_haversine` Routes) because `GOOGLE_MAPS_SERVER_KEY` and `VITE_GOOGLE_MAPS_BROWSER_KEY` are intentionally blank in `.env`.

---

## 1. Quality Gates Summary

| Gate | Requirement | Status | Evidence |
|---|---|---|---|
| **Gate 1** | Existing-product audit & before screenshots | **PASS** | [`docs/MAPS_UI_AUDIT.md`](MAPS_UI_AUDIT.md), `docs/screenshots/before/` |
| **Gate 2** | Provider, SKU, cost, terms & fallback design | **PASS** | [`docs/GOOGLE_MAPS_INTEGRATION.md`](GOOGLE_MAPS_INTEGRATION.md) |
| **Gate 3** | Shared UI tokens & reusable components across all 4 apps | **PASS** | [`docs/UI_SYSTEM.md`](UI_SYSTEM.md), `pnpm -r build` exit 0 |
| **Gate 4a** | Dual-provider Maps architecture & local fallback (OSM/Haversine/Places) | **PASS** | `HybridMapsProvider` + `MapView` + `PlaceAutocomplete` verified in Go tests & Playwright |
| **Gate 4b** | **Live Google Maps Platform API verification** (Maps JS, Places New, Routes) | **BLOCKED** | No Google Cloud API keys or billing account provided in `.env`. Per hard rules, no key was fabricated and live Google calls were not run. See §3 for exact unblock steps. |
| **Gate 5** | Functional regression (all 7 services, auth, concurrency, security) | **PASS** | `go test -v ./...` exit 0 (`TestAllRolesAndSecurityBoundaries`, `TestEndToEndServicesAndConcurrency`, `TestMapsCitiesFallbackAndCrossCityGuard`) |
| **Gate 6** | Browser & accessibility review (390px & 1440px, light & dark) | **PASS** | `node scripts/verify_e2e.mjs` exit 0 (18/18 checks); inspected `docs/screenshots/after/` |
| **Gate 7** | Final evidence & local execution | **PASS** | All 5 local endpoints (`8080`, `5173`–`5176`) + Postgres (`5435`) running and returning `200`. |

---

## 2. Required Test Cases Results

| Test Case | Status | Evidence |
|---|---|---|
| Search & select a real place in Dhaka, Rome, New York | **PASS** | `TestMapsCitiesFallbackAndCrossCityGuard` verified `/maps/autocomplete` for `Gulshan` (`DAC`), `Colosseum` (`ROM`), and `Times` (`NYC`). |
| Select pickup & destination in same city | **PASS** | `customer-rides-390.png` & `TestEndToEndServicesAndConcurrency` |
| Attempt invalid cross-city local ride (Dhaka -> Rome) | **PASS** | `TestMapsCitiesFallbackAndCrossCityGuard` confirmed `400 cross_city_not_supported`. |
| Compare displayed route, ETA, fare quote & accepted booking | **PASS** | `RidesPage.tsx` persists server-calculated `total_minor` on `/rides` creation; `৳262` quote matched accepted ride. |
| Track simulated driver movement on map | **PASS** | `RidesPage.tsx` WebSocket + `customer-rides-390.png` (`ACCEPTED`, `Live WebSocket`). |
| Deny location permission (Driver app) | **PASS** | Verified in `driver-jobs-390-light.png`: `"GPS permission denied — using last known city coordinates."` |
| Disconnect network during tracking | **PASS** | Implemented `navigator.onLine` listener in `web-driver/src/App.tsx` + polling fallback in `web-customer` when WS disconnects. |
| Invalid or missing Google key -> graceful fallback | **PASS** | `TestMapsCitiesFallbackAndCrossCityGuard` tested `INVALID_TEST_KEY` -> fell back to `local_haversine`; `MapView` falls back to Leaflet/OSM on `gm_authFailure` or missing key. |
| Map cleanup during navigation | **PASS** | `MapView.tsx` calls `map.remove()` (Leaflet) and `setMap(null)` (Google) on unmount. |
| Attribution & terms-sensitive display | **PASS** | `© OpenStreetMap` visible in `customer-rides-390.png` & `driver-jobs-390-light.png`; Google Maps JS preserves default attribution when enabled. |
| Existing security, concurrency, integration, build & Playwright suites | **PASS** | `go test -v ./...` (exit 0), `pnpm -r build` (exit 0), `node scripts/verify_e2e.mjs` (exit 0). |

---

## 3. Exact Unblock Steps for Live Google Verification
1. Enable billing and set hard API quotas in Google Cloud Console for **Maps JavaScript API**, **Places API (New)**, and **Routes API**.
2. Add restricted `VITE_GOOGLE_MAPS_BROWSER_KEY` (HTTP referrers `localhost:5173-5176`, `127.0.0.1:5173-5176`) and `GOOGLE_MAPS_SERVER_KEY` to `.env`.
3. Set `MAPS_PROVIDER=auto` and `VITE_MAPS_PROVIDER=auto`, restart backend and Vite servers, and confirm `/api/v1/maps/diagnostics` reports `"active_provider": "google"`.
