## Current implementation review

The SMS simulator no longer logs OTPs or phone numbers. The development API returns the test code. Other environments require an SMS provider. Consumed challenges are rejected, and automatic deletion is unverified. Simulation bookings and test credits remain in demo history. Review local retention, transfer and consent requirements with qualified counsel before enabling real customer data.

# ANDIAMO — Compliance, Privacy & User Trust Review

> **Status**: Localhost Prototype Demonstration Only.
> **Disclaimer**: Nothing in this document asserts or implies legal, regulatory, PCI-DSS, GDPR, aviation, transport, food-safety, or tax compliance for any real-world jurisdiction.

---

## 1. Jurisdictions & Business Assumptions
ANDIAMO models demonstration operations across three seeded cities:
- **Dhaka, Bangladesh** (default currency `BDT`)
- **Rome, Italy** (`EUR`)
- **New York, United States** (`USD`)

All payments, airline offers/PNRs/e-tickets, FX conversion rates, SMS/OTP delivery, and route ETAs are **local simulators**. No real payment instruments are processed and no real travel tickets are issued.

---

## 2. Data Inventory & Handling

| Data Category | Examples | Storage & Controls Implemented |
|---|---|---|
| **Identity & Auth** | Name, email, phone, bcrypt password hash, SHA-256 refresh token | Parameterized SQL; bcrypt cost 12; short-lived JWT (15m); refresh rotation with reuse revocation |
| **Location Data** | Pickup/dropoff coordinates, driver `current_lat/lng` | Stored for active routing/dispatch; not logged in normal server stdout |
| **Payment & Wallet** | Integer minor-unit ledger (`wallet_ledger`, `payments`) | `SELECT ... FOR UPDATE` + idempotency keys; no raw PAN/CVV stored (simulated methods only) |
| **Identity Documents** | Driver license / rental license uploads (`documents`) | 5MB limit, MIME sniffing (`http.DetectContentType`), UUID filenames, owner/admin-only access + audit log |
| **Support & Audit** | Support tickets/messages, `audit_logs` | Role & ownership checks; immutable audit trail for approvals, pricing changes, document views |

---

## 3. Consent, Notice & User Rights
- **Pre-purchase notices**: Flight offers and PNRs display explicit `"SIMULATED — NOT A REAL AIRLINE TICKET"` banners; exchange rates are labeled `"Demo rates"`; wallet and OTP display `"Simulated"` / `"Development-only"` notices.
- **Refund & Cancellation Terms**:
  - Rides: cancellable prior to `in_progress`.
  - Food Orders: cancellable with full wallet refund prior to `preparing`.
  - Car Rentals: cancellable prior to pickup (`reserved`) with full refund; security deposit refunded minus verified damage fee on return.
  - Intercity Tickets: 85% refund (15% cancellation fee) on confirmed tickets.
  - Simulated Flights: explicit change fee (`1,500 BDT`) and cancel fee (`2,000 BDT`) with remainder refunded to wallet.
- **Safety & Incident Workflows**: Active rides include an **SOS** button that logs a critical audit event and broadcasts to the admin live console, plus a read-only **Share Trip** link exposing route/status without user PII.

---

## 4. Retention Periods (Prototype Policy)
- **OTP Challenges**: Expire in 5 minutes; purged/ignored after consumption.
- **Seat Holds**: Expire automatically after 5 minutes.
- **Sessions**: 7-day refresh TTL; immediately revoked on logout or token reuse.
- **Location History / Documents / Audit Logs**: In production, would require scheduled purge jobs (e.g., 90 days for trip telemetry, statutory retention for financial ledgers, 30 days post-offboarding for KYC docs).

---

## 5. Implemented Controls vs. Unverified Legal Requirements

### Implemented Technical Controls
- Input validation, parameterized SQL, bcrypt hashing, JWT + rotating refresh tokens, RBAC + resource ownership checks, rate limiting, security headers, restricted CORS, upload MIME/size validation, `SELECT ... FOR UPDATE` concurrency locks, audit logging.

### Unverified Legal & Operational Requirements (Before Any Real Launch)
- **Bangladesh (Dhaka)**: BRTA Ride-Sharing Service Guideline enlistment, Bangladesh Bank MFS/PSP licensing, NBR VAT/e-TIN integration, Bangladesh Food Safety Authority (BFSA) registration.
- **Italy / EU (Rome)**: GDPR (Art. 6/13/17/32) DPIA & DPO appointment, Italian Transport Authority (ART) NCC/taxi licensing, PSD2 Strong Customer Authentication (SCA), fiscal e-invoicing (SDI).
- **United States (New York)**: NYC TLC licensing, NY SHIELD Act & CCPA/CPRA privacy notices, state sales tax & DOT commercial insurance, FAA/ARC/IATA accreditation for air ticketing.
- **Certifications Required**: PCI-DSS SAQ/AOC (via tokenized PSP like Stripe), SOC 2 Type II, ISO 27001, WCAG 2.1 AA external accessibility audit.
