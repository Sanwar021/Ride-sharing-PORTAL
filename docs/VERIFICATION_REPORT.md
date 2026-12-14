# ANDIAMO — Final Verification Report

**Date**: 2026-12-14  
**Environment**: Windows 11, Go 1.26.2, Node v24.14.1, pnpm 9.15.4, PostgreSQL 17.11 (isolated cluster on port `5435`), Google Chrome (via Playwright 1.66.0).

---

## 1. Phase Gates & Seven Services

| Requirement | Status | Evidence | Remaining Issue |
|---|---|---|---|
| **Phase 0: Plan & Threat Model** | **PASS** | Created `/docs/PLAN.md` with architecture, ERD, RBAC matrix, API inventory, state machines, provider boundaries, and threat model. | None |
| **Phase 1: Foundation, Migrations, Seed, Auth, UI Kit** | **PASS** | `000001_init.up.sql` migrated; `seed.go` seeded 3 cities, 63 places, 40 drivers, 120 vehicles, 25 restaurants, 325 menu items, 30 rental cars, 15 intercity routes/30 schedules, 210 flights/630 offers, 4 coupons, 5 demo roles. `pnpm -r build` exited 0. | None |
| **Phase 2: Car & Bike Rides (incl. WS & Simulator)** | **PASS** | `TestEndToEndServicesAndConcurrency` passed ride lifecycle (create -> accept -> arrive -> OTP start -> complete + wallet debit). Playwright `customer-rides-390.png` verified live map, OTP `2938`, simulator `ACCEPTED`, fare `৳262`. | None |
| **Phase 3: Food & Parcels** | **PASS** | `TestEndToEndServicesAndConcurrency` verified food order (`placed -> accepted -> preparing -> ready -> picked_up -> delivered`) and parcel (`created -> assigned -> in_transit -> delivered` with OTP). Playwright verified `customer-food-1440.png` & `customer-parcels-1440.png`. | None |
| **Phase 4: Rentals & Intercity + Concurrency** | **PASS** | 10 simultaneous goroutines on the same rental car/dates -> **exact 1** `201` (`rentalSuccess == 1`). 10 simultaneous goroutines on the same intercity seat -> **exact 1** `201` (`seatSuccess == 1`). Verified `customer-rentals-1440.png` & `customer-intercity-1440.png`. | None |
| **Phase 5: Air Tickets (Simulated)** | **PASS** | `TestEndToEndServicesAndConcurrency` verified flight search -> booking PNR -> cancel & refund. Playwright verified `customer-flights-1440.png` with explicit `SIMULATED FLIGHTS — NOT REAL TICKETS` badges. | None |
| **Phase 6: Wallet, Admin & Partner Panels** | **PASS** | Verified idempotent wallet top-up (`idempotent_replay: true`), Admin KPIs + Recharts + live map (`admin-overview-1440-light.png`), Partner kitchen orders (`partner-restaurant-1440.png`), Driver app (`driver-jobs-390-light.png`). | None |
| **Phase 7: Polish, Docs, Accessibility** | **PASS** | `README.md`, `/docs/postman_collection.json`, `/docs/COMPLIANCE_REVIEW.md`, `/docs` Swagger UI + `/openapi.json`, light/dark themes, focus-visible rings, 44×44px touch targets. | None |
| **Phase 8: Security, Compliance & Browser Audit** | **PASS** | `TestAllRolesAndSecurityBoundaries` verified RBAC (`403` on customer -> `/admin/kpis`), refresh token rotation & reuse revocation (`401`). Playwright verified 0 console/page errors, 0 horizontal overflow across 390px & 1440px light/dark. | See Environment Notes below |

---

## 2. Exact Commands Run & Exit Codes

1. **Go Backend Build**: `cd backend && go build -o bin/andiamo-api.exe ./cmd/api` -> **Exit 0**
2. **Go Integration, Security & Concurrency Tests**: `cd backend && go test -v ./...` -> **Exit 0** (`TestAllRolesAndSecurityBoundaries` 0.49s, `TestEndToEndServicesAndConcurrency` 0.54s)
3. **Frontend Monorepo Production Build**: `pnpm -r build` -> **Exit 0** (all 4 Vite apps: `web-customer`, `web-driver`, `web-admin`, `web-partner`)
4. **Playwright E2E & UI Audit**: `node scripts/verify_e2e.mjs` -> **Exit 0** (all 17 layout, error, and E2E checks passed; 16 screenshots saved to `/docs/screenshots/`)

---

## 3. Environment & Startup Notes (Honest Disclosure)

- **`make dev` / Docker Desktop on this Windows host**: The native `make` binary is not installed on this Windows host, and Docker Desktop daemon (`dockerDesktopLinuxEngine`) was stopped. Additionally, ports `[::1]:5173` and `[::1]:5174` had pre-existing `node` processes on the host.
- **Mitigation**: `Makefile` and `docker-compose.yml` are provided for standard Docker/Make environments, and on this Windows host we verified full end-to-end execution using an isolated PostgreSQL 17 cluster (`.pgdata` on port `5435`), `andiamo-api.exe` on `8080`, and all 4 Vite apps bound to `127.0.0.1:5173–5176` (`scripts/dev.ps1` provided).
- **Known Limitations**:
  - All external providers (Payments, Flights, Maps/ETA, SMS/OTP, FX rates) are local simulators and not suitable for production transactions or real travel.
  - `vite build` emits a minor CSS `@import` ordering notice from `@andiamo/shared-ui/tokens.css` (non-blocking) and a chunk-size notice for `recharts` in `web-admin`.
