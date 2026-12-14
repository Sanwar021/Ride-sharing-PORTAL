# ANDIAMO — Architecture, Plan & Threat Model

> **Tagline**: "Every journey, one app."
> **Note on Figma**: The uploaded `figma.zip` archive contained Figma Make runner metadata (`make/dev`, `make/site.json`, etc.) rather than visual Figma frames. All UI implementation follows the ANDIAMO Design System specification directly.
> **Simulation Notice**: All external integrations (payments, airline inventory/PNR/tickets, map routing/ETA, SMS/OTP, notifications) run through local simulators behind Go provider interfaces. No real money moves, and no real airline tickets or legal travel documents are issued.

---

## 1. System Context & Service Boundaries

ANDIAMO is a monorepo multi-service mobility and travel platform running 100% on `localhost`:

- **`/backend`**: Go 1.22+ (Chi router, pgx/v5, golang-migrate, gorilla/websocket, bcrypt, JWT) serving REST API + OpenAPI/Swagger (`/docs`) + WebSocket (`/ws`) on `http://localhost:8080`.
  - Clean layered architecture: `handler` -> `service` -> `repository` + `provider` interfaces.
  - Domain modules: `auth`, `users`, `wallet`, `rides`, `rentals`, `food`, `parcels`, `intercity`, `flights`, `support`, `notifications`, `admin`, `partner`.
- **`/shared-ui`**: Shared React 18 + TypeScript design-token package (`tokens.css` with light/dark CSS variables, Tailwind preset, Fraunces + Inter typography) and accessible component library (Button, Card, Input, Select, Modal/BottomSheet, Badge, Skeleton, EmptyState, ErrorState, DataTable, MapView, CurrencyDisplay, SimulatedBadge).
- **`/web-customer`**: Mobile-first responsive PWA (`http://localhost:5173`) — all 7 services, unified wallet, history, saved places, support, notifications.
- **`/web-driver`**: Mobile-first responsive PWA (`http://localhost:5174`) — driver & courier partner app (online/offline, incoming request countdown, navigation, trip/parcel/food actions, earnings, payouts, documents).
- **`/web-admin`**: Desktop dashboard (`http://localhost:5175`) — KPIs, live trip map, approval queues with document viewer, service ops, pricing/surge rules, coupons, refunds, support, CSV reports, audit log, RBAC.
- **`/web-partner`**: Desktop dashboard (`http://localhost:5176`) — restaurant partner (live order kanban, menu CRUD, availability, earnings) & rental partner (fleet, booking calendar, availability, pricing).
- **`/docs`**: Architecture, ERD, API spec (`openapi.yaml`), Postman collection, compliance review, verification report, screenshots.

---

## 2. Data Model & ERD

Money is stored as **integer minor units** (`bigint`, e.g., paisa/cents) alongside ISO currency (`BDT` default, `USD`, `EUR`). Exchange rates are stored in `exchange_rates` with `updated_at` and labeled as demo rates.

```mermaid
erDiagram
    users ||--o{ user_roles : has
    users ||--o{ sessions : has
    users ||--o{ saved_places : has
    users ||--o{ wallet_ledger : owns
    users ||--o{ notifications : receives
    users ||--o{ support_tickets : opens
    users ||--o{ documents : uploads
    users ||--o| drivers : "may be"
    drivers ||--o{ vehicles : drives
    drivers ||--o{ rides : fulfills
    users ||--o{ rides : requests
    rides ||--o{ ride_events : logs
    restaurants ||--o{ menu_items : serves
    restaurants ||--o{ orders : receives
    orders ||--o{ order_items : contains
    users ||--o{ orders : places
    users ||--o{ parcels : sends
    parcels ||--o{ parcel_events : logs
    rental_cars ||--o{ rentals : booked_in
    users ||--o{ rentals : rents
    routes ||--o{ schedules : has
    schedules ||--o{ seats : has
    schedules ||--o{ tickets : books
    flights ||--o{ flight_offers : generates
    users ||--o{ bookings : makes
    bookings ||--o{ passengers : includes
    bookings ||--o{ payments : settled_by
```

### Core Tables
1. `users` (`id`, `email`, `phone`, `password_hash`, `full_name`, `avatar_url`, `preferred_currency`, `city_id`, `is_active`, `created_at`, `updated_at`)
2. `user_roles` (`user_id`, `role` CHECK IN `customer,driver,courier,restaurant,rental_partner,admin`, `granted_at`)
3. `sessions` (`id`, `user_id`, `refresh_token_hash`, `user_agent`, `ip_address`, `revoked_at`, `expires_at`, `created_at`)
4. `otp_challenges` (`id`, `phone`, `code_hash`, `purpose`, `attempts`, `expires_at`, `consumed_at`, `created_at`)
5. `cities` (`id`, `name`, `country`, `currency`, `center_lat`, `center_lng`, `timezone`)
6. `places` (`id`, `city_id`, `name`, `category`, `address`, `lat`, `lng`)
7. `saved_places` (`id`, `user_id`, `label`, `address`, `lat`, `lng`, `created_at`)
8. `exchange_rates` (`base_currency`, `target_currency`, `rate_numeric`, `is_demo`, `updated_at`)
9. `drivers` (`id`, `user_id`, `license_no`, `verification_status`, `is_online`, `current_lat`, `current_lng`, `rating_avg`, `rating_count`, `updated_at`)
10. `vehicles` (`id`, `driver_id`, `vehicle_type` CHECK IN `car_economy,car_premier,car_xl,bike,van`, `make`, `model`, `year`, `plate_no`, `color`, `is_active`)
11. `documents` (`id`, `owner_user_id`, `entity_type`, `entity_id`, `doc_type`, `file_name`, `mime_type`, `size_bytes`, `storage_key`, `status`, `reviewed_by`, `reviewed_at`, `created_at`)
12. `pricing_rules` (`id`, `service_type`, `vehicle_class`, `base_fare_minor`, `per_km_minor`, `per_min_minor`, `min_fare_minor`, `surge_multiplier`, `tax_bps`, `updated_at`)
13. `rides` (`id`, `customer_id`, `driver_id`, `vehicle_id`, `service_type` `car|bike`, `vehicle_class`, `status`, `pickup_address`, `pickup_lat`, `pickup_lng`, `dropoff_address`, `dropoff_lat`, `dropoff_lng`, `distance_km`, `duration_min`, `fare_subtotal_minor`, `surge_minor`, `tax_minor`, `discount_minor`, `tip_minor`, `total_minor`, `currency`, `otp_code`, `share_token`, `payment_method`, `payment_status`, `cancel_reason`, `created_at`, `updated_at`)
14. `ride_events` (`id`, `ride_id`, `from_status`, `to_status`, `actor_id`, `note`, `created_at`)
15. `rental_cars` (`id`, `partner_user_id`, `city_id`, `make`, `model`, `year`, `category`, `transmission`, `seats`, `daily_rate_minor`, `deposit_minor`, `image_url`, `is_available`, `created_at`)
16. `rentals` (`id`, `car_id`, `customer_id`, `status`, `start_date`, `end_date`, `insurance_plan`, `daily_total_minor`, `insurance_minor`, `deposit_minor`, `tax_minor`, `total_minor`, `currency`, `pickup_notes`, `return_notes`, `damage_fee_minor`, `final_invoice_minor`, `created_at`, `updated_at`)
17. `restaurants` (`id`, `partner_user_id`, `city_id`, `name`, `cuisine`, `address`, `lat`, `lng`, `rating_avg`, `prep_time_min`, `delivery_fee_minor`, `is_open`, `image_url`, `created_at`)
18. `menu_items` (`id`, `restaurant_id`, `category`, `name`, `description`, `price_minor`, `options_json`, `is_available`, `image_url`, `created_at`)
19. `orders` (`id`, `customer_id`, `restaurant_id`, `courier_id`, `status`, `delivery_address`, `delivery_lat`, `delivery_lng`, `subtotal_minor`, `delivery_fee_minor`, `tax_minor`, `discount_minor`, `total_minor`, `currency`, `payment_method`, `payment_status`, `notes`, `created_at`, `updated_at`)
20. `order_items` (`id`, `order_id`, `menu_item_id`, `name_snapshot`, `quantity`, `unit_price_minor`, `options_json`)
21. `parcels` (`id`, `sender_id`, `courier_id`, `tracking_code`, `status`, `pickup_address`, `pickup_lat`, `pickup_lng`, `dropoff_address`, `dropoff_lat`, `dropoff_lng`, `recipient_name`, `recipient_phone`, `size_tier`, `weight_kg`, `is_fragile`, `is_insured`, `speed_tier`, `price_minor`, `currency`, `delivery_otp`, `pod_photo_doc_id`, `exception_reason`, `created_at`, `updated_at`)
22. `parcel_events` (`id`, `parcel_id`, `from_status`, `to_status`, `actor_id`, `note`, `created_at`)
23. `routes` (`id`, `origin_city_id`, `dest_city_id`, `mode` CHECK IN `bus,train,private_transfer`, `operator_name`, `duration_min`, `distance_km`, `allows_traveler_parcel`)
24. `schedules` (`id`, `route_id`, `departure_at`, `arrival_at`, `base_fare_minor`, `currency`, `total_seats`, `vehicle_label`, `status`)
25. `seats` (`id`, `schedule_id`, `seat_no`, `seat_class`, `status` CHECK IN `available,held,booked`, `held_by_user_id`, `held_until`)
26. `tickets` (`id`, `schedule_id`, `customer_id`, `seat_id`, `passenger_name`, `passenger_phone`, `qr_code`, `fare_minor`, `currency`, `status`, `is_traveler_parcel`, `parcel_desc`, `recipient_name`, `recipient_phone`, `handoff_code`, `handoff_status`, `refund_minor`, `created_at`, `updated_at`)
27. `flights` (`id`, `flight_number`, `airline_code`, `airline_name`, `origin_code`, `dest_code`, `departure_at`, `arrival_at`, `duration_min`, `aircraft`, `is_simulated`)
28. `flight_offers` (`id`, `flight_id`, `cabin_class`, `fare_minor`, `currency`, `seats_left`, `fare_rules_json`, `is_simulated`, `expires_at`)
29. `bookings` (`id`, `user_id`, `pnr`, `trip_type`, `status`, `total_minor`, `currency`, `addons_json`, `is_simulated`, `refund_minor`, `created_at`, `updated_at`)
30. `passengers` (`id`, `booking_id`, `full_name`, `dob`, `passport_last4`, `nationality`, `seat_no`, `meal_pref`, `extra_baggage_kg`)
31. `payments` (`id`, `user_id`, `idempotency_key`, `service_type`, `reference_id`, `method`, `amount_minor`, `currency`, `status`, `provider_ref`, `created_at`)
32. `wallet_ledger` (`id`, `user_id`, `idempotency_key`, `entry_type` CHECK IN `topup,debit,refund,payout`, `amount_minor`, `balance_after_minor`, `currency`, `reference_type`, `reference_id`, `description`, `created_at`)
33. `coupons` (`id`, `code`, `service_scope`, `discount_type`, `discount_value`, `min_order_minor`, `max_discount_minor`, `usage_limit`, `used_count`, `expires_at`, `is_active`)
34. `ratings` (`id`, `rater_id`, `target_type`, `target_id`, `score`, `comment`, `tip_minor`, `created_at`)
35. `notifications` (`id`, `user_id`, `title`, `body`, `category`, `is_read`, `created_at`)
36. `support_tickets` (`id`, `user_id`, `service_type`, `reference_id`, `subject`, `status`, `created_at`, `updated_at`)
37. `support_messages` (`id`, `ticket_id`, `sender_id`, `message`, `created_at`)
38. `audit_logs` (`id`, `actor_id`, `action`, `entity_type`, `entity_id`, `details_json`, `ip_address`, `created_at`)

---

## 3. Role & Permission Matrix

| Capability | Customer | Driver | Courier | Restaurant | Rental Partner | Admin |
|---|---|---|---|---|---|---|
| Auth, Profile, Saved Places, Wallet, Coupons, Support | Own | Own | Own | Own | Own | All |
| Rides (request, cancel, OTP view, SOS, rate, pay) | Own | Accept/Progress assigned | - | - | - | All + Reassign |
| Food (browse, cart, checkout, track, rate) | Own | - | Accept/Deliver assigned | Manage own restaurant/orders/menu | - | All |
| Parcels (create, track, POD view) | Own | - | Accept/POD assigned | - | - | All |
| Rentals (search, book, return) | Own | - | - | - | Manage own fleet/bookings | All |
| Intercity & Traveler Parcel | Own | - | - | - | - | Manage routes/schedules |
| Flights (search, book, change, cancel) | Own | - | - | - | - | All |
| Approvals, Pricing/Surge, Refunds, RBAC, Audit, CSV | - | - | - | - | - | Full |

*Tenant isolation*: Restaurant partners can only mutate their own `restaurants`, `menu_items`, and `orders`. Rental partners can only mutate their own `rental_cars` and `rentals`. Drivers/couriers can only act on jobs assigned to them or available in dispatch.

---

## 4. State Machines

All transitions are validated server-side; invalid or repeated transitions return `409 Conflict`, and valid transitions append an auditable event.

- **Rides**: `requested -> searching -> accepted -> arrived -> in_progress -> completed` (can transition to `cancelled` from `requested|searching|accepted|arrived`).
- **Food Orders**: `placed -> accepted -> preparing -> ready -> picked_up -> delivered` (can transition to `cancelled` from `placed|accepted`).
- **Parcels**: `created -> assigned -> picked_up -> in_transit -> delivered` (or `exception` from `picked_up|in_transit`, recoverable to `in_transit` or `cancelled`).
- **Rentals**: `reserved -> active -> returned -> completed` (or `cancelled` from `reserved`).
- **Intercity Tickets**: `confirmed -> boarded -> completed` (or `cancelled` from `confirmed` with refund calculation).
- **Flight Bookings**: `confirmed -> ticketed -> completed` (or `changed` / `cancelled` from `confirmed|ticketed` with fee + refund).
- **Payments**: `pending -> succeeded | failed -> refunded`.

---

## 5. API Inventory (Summary)

Base URL: `/api/v1` (OpenAPI 3.0 served at `/docs` and `/openapi.json`)
- **Auth**: `POST /auth/register`, `POST /auth/login`, `POST /auth/otp/request`, `POST /auth/otp/verify`, `POST /auth/refresh`, `POST /auth/logout`, `GET /auth/me`
- **Core/Places/Wallet**: `GET /cities`, `GET /places`, `GET /exchange-rates`, `GET/POST/DELETE /saved-places`, `GET /wallet`, `POST /wallet/topup`, `GET /coupons/validate`, `GET /history`, `GET/POST /notifications`, `GET/POST /support/tickets`, `POST /support/tickets/:id/messages`
- **Rides**: `POST /rides/estimate`, `POST /rides`, `GET /rides/:id`, `POST /rides/:id/cancel`, `POST /rides/:id/sos`, `POST /rides/:id/rate`, `GET /rides/share/:token`
- **Driver/Courier**: `POST /driver/availability`, `GET /driver/jobs`, `POST /driver/rides/:id/accept|decline|arrive|start|complete`, `POST /driver/orders/:id/accept|pickup|deliver`, `POST /driver/parcels/:id/accept|pickup|deliver`, `GET /driver/earnings`, `POST /driver/payouts`, `GET/POST /driver/documents`
- **Food**: `GET /restaurants`, `GET /restaurants/:id/menu`, `POST /orders`, `GET /orders/:id`, `POST /orders/:id/cancel`, `POST /orders/:id/rate`
- **Parcels**: `POST /parcels/estimate`, `POST /parcels`, `GET /parcels/:id`, `GET /parcels/track/:code`, `GET /parcels/:id/pod`
- **Rentals**: `GET /rentals/cars`, `GET /rentals/cars/:id/availability`, `POST /rentals`, `GET /rentals/:id`, `POST /rentals/:id/return`, `POST /rentals/:id/cancel`
- **Intercity**: `GET /intercity/routes`, `GET /intercity/schedules`, `GET /intercity/schedules/:id/seats`, `POST /intercity/seats/hold`, `POST /intercity/tickets`, `GET /intercity/tickets/:id`, `POST /intercity/tickets/:id/cancel`
- **Flights**: `GET /flights/search`, `GET /flights/calendar`, `POST /flights/bookings`, `GET /flights/bookings/:pnr`, `POST /flights/bookings/:pnr/change`, `POST /flights/bookings/:pnr/cancel`
- **Partner**: `GET/POST/PATCH /partner/restaurant/orders`, `GET/POST/PATCH/DELETE /partner/restaurant/menu`, `GET/POST/PATCH /partner/rental/cars`, `GET /partner/rental/bookings`
- **Admin**: `GET /admin/kpis`, `GET /admin/live-trips`, `GET/PATCH /admin/users`, `GET/POST /admin/approvals/:id/decision`, `GET/PATCH /admin/pricing`, `GET/POST /admin/coupons`, `POST /admin/refunds`, `GET /admin/reports/export.csv`, `GET /admin/audit-logs`, `GET/PATCH /admin/support`
- **WebSocket**: `GET /ws?token=<jwt>` — authenticated channels for `ride:<id>`, `order:<id>`, `parcel:<id>`, `driver:dispatch`, `admin:live`.

---

## 6. Provider Interfaces & Simulator Behavior

1. `PaymentProvider`: `Charge(ctx, req)`, `Refund(ctx, req)` -> `SimulatedPaymentProvider` (deterministic local ledger, supports `card_sim`, `wallet`, `cash`; fails cleanly on insufficient funds or test failure flag).
2. `FlightProvider`: `Search(ctx, query)`, `FareCalendar(ctx, query)`, `CreatePNR(ctx, req)`, `CancelPNR(ctx, pnr)` -> `SimulatedFlightProvider` (uses seeded `flights` + `flight_offers`, labels all offers/PNRs `SIMULATED`).
3. `MapsProvider`: `Route(ctx, origin, dest)` -> `HaversineMapsProvider` (computes great-circle distance * road factor 1.28, realistic city-speed ETA, and interpolated polyline).
4. `OTPProvider`: `SendOTP(ctx, phone, code)` -> `DevLogOTPProvider` (prints to stdout in dev mode and returns `dev_otp` only when `APP_ENV=development`).
5. `NotificationProvider`: `Notify(ctx, userID, title, body, category)` -> `InAppNotificationProvider` (persists to `notifications` table + pushes over WebSocket).

---

## 7. Threat Model & Trust Boundaries

- **Auth & Sessions**: Short-lived JWT access tokens (15m) + rotating opaque refresh tokens (7d, SHA-256 hashed in `sessions`, revoked on logout/rotation reuse). Passwords hashed with bcrypt (cost 12).
- **Authorization**: Every route checks JWT + role middleware + resource ownership (`customer_id == user_id`, `partner_user_id == user_id`, etc.). WebSocket subscriptions validate room ownership before joining.
- **Concurrency & Money**: `SELECT ... FOR UPDATE` inside `pgx` transactions for wallet debits/topups, seat holds/bookings, and rental date-overlap checks. Idempotency keys (`idempotency_key`) prevent duplicate charges/bookings.
- **Input & Uploads**: Strict JSON schema validation, parameterized SQL (`$1, $2`), file upload MIME sniffing (`http.DetectContentType`) + size limit (5MB) + UUID filenames + authenticated download.
- **Rate Limiting**: Token-bucket rate limiter on `/auth/*`, `/support/*`, and mutation endpoints.
- **CORS & Headers**: Explicit origin allowlist (`localhost:5173-5176`), `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`.

---

## 8. Milestones & Gates

- **Phase 0**: Plan & Threat Model (`PLAN.md`, `STATUS.md`)
- **Phase 1**: Monorepo, DB migrations, seed, auth+RBAC, shared-ui, 4 apps shell
- **Phase 2**: Car & Bike Rides E2E + WebSocket + Driver Simulator
- **Phase 3**: Food & Parcels E2E
- **Phase 4**: Car Rentals & Intercity Travel + Concurrency Tests
- **Phase 5**: Air Tickets E2E
- **Phase 6**: Wallet, Coupons, Support, Notifications, Admin & Partner Panels
- **Phase 7**: Polish, Accessibility, Dark Mode, Responsive, OpenAPI, Postman, README
- **Phase 8**: Security Tests, Compliance Review, Browser Verification (390px & 1440px, light/dark), Fresh-Clone Test, Verification Report.
