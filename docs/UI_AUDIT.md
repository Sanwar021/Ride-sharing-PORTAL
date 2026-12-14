# ANDIAMO — UI & Interaction Audit

**Audit Date**: 2026-12-14  
**Scope**: All four applications (`web-customer`, `web-driver`, `web-admin`, `web-partner`) + `/shared-ui` at `390px` (mobile) and `1440px` (desktop), light & dark themes.  
**Before Screenshots**: Archived in [`docs/screenshots/before/`](screenshots/before/).

---

## 1. Screen Inventory

| App | Route / Tab | Current State |
|---|---|---|
| **web-customer** (`:5173`) | Auth (`AuthScreen`) | Working (email/password, register, OTP), but cramped tabs on 390px. |
| **web-customer** | Home (`/`) | Working, but uses a generic dark-green gradient banner + uniform card grid. |
| **web-customer** | Rides (`/rides`) | Working (Car/Bike, map, simulator, OTP, SOS, share, rating), but stacked layout instead of map-first + bottom-sheet feel. |
| **web-customer** | Food (`/food`) | Working (25 restaurants, cart, checkout, WS), lacks food imagery/aspect-ratio cards and category pills. |
| **web-customer** | Parcels (`/parcels`) | Working (create + track + OTP), plain form layout without visual status stepper. |
| **web-customer** | Rentals (`/rentals`) | Working (30 cars, overlap-safe booking, return invoice), lacks vehicle category visuals & clear pricing breakdown. |
| **web-customer** | Intercity (`/intercity`) | Working (schedules, seat hold, QR ticket, traveler parcel), seat grid lacks aisle separation & legend. |
| **web-customer** | Flights (`/flights`) | Working (search, fare calendar, PNR, change/cancel), `Find` button overlaps/clips on `Manage PNR`, lacks visual seat map & fare rules drawer. |
| **web-customer** | Wallet, History, Alerts, Support | Working, but missing dedicated **Profile / Saved Places / Promotions / Settings** screens. |
| **web-driver** (`:5174`) | Jobs, Earnings, Vehicle & Docs | Working, but `shared-ui` Tailwind classes (`Button`, `Card`, `Badge`) are stripped in production/dev CSS (see §3). Missing History tab & countdown. |
| **web-admin** (`:5175`) | Overview, Approvals, Pricing, Users, Audit | Working, but missing dedicated service ops views (Rides, Food, Parcels, Rentals, Flights, Support, Settings) and `shared-ui` CSS classes. |
| **web-partner** (`:5176`) | Restaurant Orders & Menu, Rental Fleet & Bookings | Working, but `shared-ui` CSS classes missing (`Add to Menu` button unstyled!), missing restaurant earnings & rental availability/pricing controls. |

---

## 2. Existing Shared Components & Tokens

Located in `/shared-ui`:
- `tokens.css`: Defines CSS variables (`--color-primary: #0F3D2E`, `--color-bg: #F7F4EE`, `--color-accent: #C9A24B`, `--color-danger: #D62F2F`, dark mode `[data-theme='dark']`).
- `components.tsx`: `Button`, `Card`, `Badge`, `SimulatedBadge`, `Input`, `Select`, `Skeleton`, `EmptyState`, `ErrorState`, `BottomSheet`, `ThemeToggle`, `CurrencySwitcher`.
- `MapView.tsx`, `AuthScreen.tsx`, `api.ts`, `currency.ts`.

---

## 3. Critical Visual & Technical Inconsistencies Found

1. **Tailwind v4 `@source` omission (CRITICAL)**: None of the four apps' `src/index.css` files include `@source "../../shared-ui/src";`. Consequently, Tailwind classes used inside `@andiamo/shared-ui` (`Button`, `Card`, `Input`, `Badge`, `BottomSheet`) are **not generated** in `web-partner`, `web-driver`, and `web-admin` (visible in `partner-restaurant-1440.png` where `Add to Menu` has no background or padding, and `Card` has no padding or radius).
2. **CSS `@import` ordering warning**: `tokens.css` imports Google Fonts via `@import url(...)` after `@import "tailwindcss"`, triggering Vite CSS warnings.
3. **390px Header & Tab Wrapping**: In `customer-home-390-light.png`, the subtitle `"EVERY JOURNEY, ONE APP"` wraps to 2 lines; in `customer-login-390.png`, `"Sign In"`, `"Phone OTP"`, `"Sign Up"` wrap vertically next to the `"Localhost Demo"` badge.
4. **Flights `Manage PNR` Input + Button Collision**: In `customer-flights-1440.png`, the `Find` button is squished against the `Manage PNR` input inside a narrow card.
5. **Generic Hero Gradient**: Customer home uses a stock `bg-gradient-to-br` hero card instead of an editorial Ivory/Verde Bosco layout.
6. **Missing Task-Specific Layouts**: Rides lacks a map-first + sheet experience; Food lacks 16:10 / 4:3 dish & restaurant visuals; Intercity seat picker lacks a bus/rail aisle layout; Flights lacks a clear comparison table/drawer.

---

## 4. Interaction & Accessibility Problems

- **No confirmation modal** before destructive actions (Cancel Ride, Cancel Rental, Cancel Flight, Reject Driver).
- **No `aria-live="polite"` region** announcing realtime WebSocket status transitions (e.g., ride accepted, driver arrived, order ready).
- **Missing Profile, Saved Places, Promotions & Settings** routes in `web-customer` (user cannot manage saved places or view active promo codes in UI despite backend endpoints existing).
- **Admin & Partner**: Admin lacks tabs for Rides/Food/Parcels/Rentals/Flights/Support/Settings; Partner lacks Restaurant earnings summary and Rental availability/price controls.

---

## 5. Prioritized Redesign Plan

1. **Phase 2 (`/shared-ui` Design System)**: Fix Tailwind v4 `@source` scanning across all 4 apps, move Google Fonts to `index.html`, add `ConfirmDialog`, `Tabs`, `DataTable`, `StatusStepper`, `Toast`/`LiveAnnouncer`, `DateInput`, `Modal`, and document everything in `/docs/UI_SYSTEM.md`.
2. **Phase 3 (`web-customer`)**: Redesign Header/Nav (clean 390px fit), Home (editorial layout + quick ride/food/flight entry), Rides (map-first + sheet + confirmation), Food (visual cards + category filter + sticky cart), Parcels (visual stepper + POD), Rentals (vehicle comparison + calendar), Intercity (aisle seat map + traveler parcel), Flights (comparison cards + seat map + fare rules + boarding pass), plus **Profile, Saved Places, Promotions & Settings**.
3. **Phase 4 (`web-driver`)**: Glanceable high-contrast partner console with large touch targets, online/offline status bar, incoming job cards, OTP entry, History tab, Earnings & Payouts, Vehicle & Docs.
4. **Phase 5 (`web-admin` & `web-partner`)**: Admin multi-section console (Overview, Live Ops, Approvals, Services, Pricing & Promos, Users, Support, Audit & CSV); Partner Restaurant (Orders Kanban, Menu CRUD, Earnings) & Rental (Fleet Availability/Pricing, Bookings Calendar), responsive at 390px and 1440px.
5. **Phase 6 (Verification)**: Run all tests, verify every screen at 390px & 1440px in light/dark mode, capture after screenshots, and produce `/docs/UI_VERIFICATION.md`.
