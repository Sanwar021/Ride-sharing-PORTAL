# ANDIAMO — Multi-Service Mobility & Travel Platform

> **"Every journey, one app."**
> Localhost demonstration platform unifying Car Rides, Bike Rides, Car Rentals, Food Ordering & Delivery, Parcel/Courier, Intercity Travel (Bus/Train/Private Transfer + Send-with-Traveler), and Air Ticket Booking under one account and one unified wallet.

> **SIMULATION NOTICE**: Payments, airline inventory/PNRs/e-tickets, map routing/ETA, SMS/OTP, FX exchange rates, and push notifications run through **local simulators** behind Go provider interfaces. No real money moves, and no real airline tickets or legal travel documents are issued.

---

## Quick Start

Use Node 24, pnpm, Go 1.26.12 (or auto toolchain download), PostgreSQL 16/17 or Docker Compose with --wait. On Windows run .\scripts\dev.ps1 from a free set of ports. It installs locked packages, builds the API and waits for health. The API migrates and seeds on startup. Use 127.0.0.1 for browser links. Local test suites create demo bookings and change wallet balances. See docs/VERIFICATION_REPORT.md and docs/GOOGLE_MAPS_SETUP.md.

### Option A: Docker Compose + Make (Linux / macOS / WSL2)
```bash
cp .env.example .env
make dev
```

### Option B: Windows (PowerShell)
If Docker Desktop is running, start Postgres with `docker-compose up -d postgres`. Alternatively, point `DATABASE_URL` in `.env` to your PostgreSQL 16/17 instance, then run:
```powershell
.\scripts\dev.ps1
```

### Service URLs
| App / Service | URL | Description |
|---|---|---|
| **Customer App** | http://127.0.0.1:5173 | Mobile-first PWA (390px) & Desktop (all 7 services) |
| **Driver & Courier App** | http://127.0.0.1:5174 | Partner app (online/offline, rides, food, parcels, earnings) |
| **Admin Console** | http://127.0.0.1:5175 | KPIs, live trip map, approvals, pricing/surge, coupons, CSV, audit |
| **Partner Panel** | http://127.0.0.1:5176 | Restaurant live order kanban & menu CRUD; Rental fleet |
| **Go REST + WS API** | http://localhost:8080 | API base `/api/v1`, WebSocket `/ws` |
| **Interactive API Docs** | http://localhost:8080/docs | Swagger UI & `/openapi.json` |

---

## Demo Accounts (Password: `Andiamo@2026`)

| Role | Email | Phone | Notes |
|---|---|---|---|
| **Customer** | `customer@andiamo.demo` | `+8801700000001` | 250,000 BDT demo wallet balance |
| **Driver / Courier** | `driver@andiamo.demo` | `+8801700000002` | Approved & online in Dhaka |
| **Restaurant Partner** | `restaurant@andiamo.demo` | `+8801700000003` | Owns seeded restaurants & menus |
| **Rental Fleet Partner** | `rental@andiamo.demo` | `+8801700000004` | Owns seeded 30 rental vehicles |
| **Admin** | `admin@andiamo.demo` | `+8801700000005` | Full governance & audit access |

---

## Architecture

- **`/backend`**: Go 1.26.12 (Chi, `pgx/v5`, `golang-migrate`, `gorilla/websocket`, `bcrypt`, JWT). Clean separation (`handler` -> `service/domain` -> `providers`). Uses `SELECT ... FOR UPDATE` transactions for wallet, rental date-overlap checks, and intercity seat holds/bookings.
- **`/shared-ui`**: Shared design tokens (`Verde Bosco #0F3D2E`, `Ivory #F7F4EE`, `Oro #C9A24B`, `Rosso Corsa #D62F2F`, `Fraunces` + `Inter`, full dark mode) and accessible components.
- **`/web-customer`, `/web-driver`, `/web-admin`, `/web-partner`**: React 18 + TypeScript + Vite + Tailwind CSS + TanStack Query + Leaflet/OSM + Recharts.

### Swapping Local Simulators for Real Providers
All external dependencies sit behind Go interfaces in `backend/internal/providers/providers.go`:
1. `PaymentProvider` -> replace `SimulatedPaymentProvider` with Stripe/SSLCommerz/bKash SDK.
2. `MapsProvider` -> replace `HaversineMapsProvider` with OSRM/Mapbox/Google Routes.
3. `OTPProvider` -> replace `DevLogOTPProvider` with Twilio/Infobip SMS gateway.
4. `FlightProvider` -> replace seeded `flights` / `flight_offers` queries in `internal/flights` with Duffel/Amadeus NDC.

---

## Testing
```bash
cd backend && go test -v ./...
pnpm -r build
```
See `/docs/VERIFICATION_REPORT.md`, `/docs/COMPLIANCE_REVIEW.md`, and `/docs/PLAN.md` for full evidence.
