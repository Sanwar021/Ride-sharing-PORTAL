> Historical record. See [current verification](VERIFICATION_REPORT.md) for measured results and open gates.

# ANDIAMO — UI Redesign Verification Report

**Date**: 2026-12-14  
**Comparison**: Before screenshots in [`docs/screenshots/before/`](screenshots/before/) vs. After screenshots in [`docs/screenshots/after/`](screenshots/after/).

---

## 1. Screen-by-Screen Verification Table

| App | Screen / Flow | 390px Mobile | 1440px Desktop | Light & Dark | Console / Network | Status |
|---|---|---|---|---|---|---|
| **Customer** (`:5173`) | Auth (Sign In, OTP, Sign Up) | PASS | PASS | PASS | 0 errors | **PASS** |
| **Customer** | Home & 7 Service Entry Points | PASS | PASS | PASS | 0 errors | **PASS** |
| **Customer** | Car & Bike Rides (Map, Simulator, OTP, SOS, Share, Confirm) | PASS | PASS | PASS | 0 errors | **PASS** |
| **Customer** | Food (Discovery, Category Filter, Cart, Stepper, Cancel) | PASS | PASS | PASS | 0 errors | **PASS** |
| **Customer** | Parcels (Create, Stepper, OTP POD, Track) | PASS | PASS | PASS | 0 errors | **PASS** |
| **Customer** | Car Rentals (Comparison, Calendar, Insurance, Return, Cancel) | PASS | PASS | PASS | 0 errors | **PASS** |
| **Customer** | Intercity (Mode Filter, 2+2 Aisle Seat Map, QR Ticket, Cancel) | PASS | PASS | PASS | 0 errors | **PASS** |
| **Customer** | Flights (Search, Fare Calendar, PNR Lookup, Seat/Meal/Bag, Cancel) | PASS | PASS | PASS | 0 errors | **PASS** |
| **Customer** | Wallet, Activity (Tabbed), Alerts, Support, Profile/Places/Promos | PASS | PASS | PASS | 0 errors | **PASS** |
| **Driver** (`:5174`) | Online/Offline, Active Queue, OTP Start, Earnings, Payout, Docs | PASS | PASS | PASS | 0 errors | **PASS** |
| **Admin** (`:5175`) | Overview (KPIs, Chart, Live Map), Approvals, Pricing/Promos, Users, Audit | PASS | PASS | PASS | 0 errors | **PASS** |
| **Partner** (`:5176`) | Restaurant (KPIs, Orders, Menu CRUD) & Rental Fleet | PASS | PASS | PASS | 0 errors | **PASS** |

---

## 2. Key Issues Caught & Fixed During Redesign

1. **Tailwind v4 `@source` omission**: Added `@source "../../shared-ui/src";` to all four apps' `src/index.css` files. Verified all `shared-ui` classes (`Button`, `Card`, `Tabs`, `ConfirmDialog`, `StatusStepper`) now compile cleanly across `web-driver`, `web-admin`, and `web-partner` (e.g., `partner-restaurant-1440.png` before vs. after).
2. **CSS `@import` warning**: Moved Google Fonts `<link>` into each app's `index.html`; `pnpm -r build` now completes with zero CSS warnings.
3. **390px Header & Auth Tab Wrapping**: Updated `AuthScreen` to use `Tabs` and moved `Profile` to the mobile bottom bar, eliminating all horizontal overflow at `390px`.
4. **Wallet Card `tone="primary"` Contrast**: Fixed a Tailwind class specificity collision where `bg-[var(--color-surface)]` overrode `bg-[var(--color-primary)]` on `Card` by adding an explicit `tone="primary"` variant.
5. **Flights `Manage PNR` Alignment**: Fixed flex alignment and spacing so `Find PNR` never clips against the input.

---

## 3. Commands & Exit Codes

- `pnpm -r build` -> **Exit 0**
- `cd backend && go test -v ./...` -> **Exit 0** (`TestAllRolesAndSecurityBoundaries`, `TestEndToEndServicesAndConcurrency`)
- `node scripts/verify_e2e.mjs` -> **Exit 0** (18/18 Playwright layout, console, and E2E checks passed)
