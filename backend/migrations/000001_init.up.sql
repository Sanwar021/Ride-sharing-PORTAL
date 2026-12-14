-- ANDIAMO Initial Normalized Schema (PostgreSQL 16)
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE cities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    country TEXT NOT NULL,
    currency TEXT NOT NULL CHECK (currency IN ('BDT', 'USD', 'EUR')),
    center_lat DOUBLE PRECISION NOT NULL,
    center_lng DOUBLE PRECISION NOT NULL,
    timezone TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE exchange_rates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    base_currency TEXT NOT NULL CHECK (base_currency IN ('BDT', 'USD', 'EUR')),
    target_currency TEXT NOT NULL CHECK (target_currency IN ('BDT', 'USD', 'EUR')),
    rate_numeric NUMERIC(18, 6) NOT NULL CHECK (rate_numeric > 0),
    is_demo BOOLEAN NOT NULL DEFAULT true,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (base_currency, target_currency)
);

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT UNIQUE,
    phone TEXT UNIQUE,
    password_hash TEXT NOT NULL,
    full_name TEXT NOT NULL,
    avatar_url TEXT NOT NULL DEFAULT '',
    preferred_currency TEXT NOT NULL DEFAULT 'BDT' CHECK (preferred_currency IN ('BDT', 'USD', 'EUR')),
    city_id UUID REFERENCES cities(id),
    wallet_balance_minor BIGINT NOT NULL DEFAULT 0 CHECK (wallet_balance_minor >= 0),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (email IS NOT NULL OR phone IS NOT NULL)
);

CREATE TABLE user_roles (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('customer', 'driver', 'courier', 'restaurant', 'rental_partner', 'admin')),
    granted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, role)
);

CREATE TABLE sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    refresh_token_hash TEXT NOT NULL UNIQUE,
    user_agent TEXT NOT NULL DEFAULT '',
    ip_address TEXT NOT NULL DEFAULT '',
    revoked_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_sessions_user ON sessions(user_id);

CREATE TABLE otp_challenges (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    phone TEXT NOT NULL,
    code_hash TEXT NOT NULL,
    purpose TEXT NOT NULL DEFAULT 'login',
    attempts INT NOT NULL DEFAULT 0,
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_otp_phone ON otp_challenges(phone, created_at DESC);

CREATE TABLE places (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    city_id UUID NOT NULL REFERENCES cities(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    category TEXT NOT NULL,
    address TEXT NOT NULL,
    lat DOUBLE PRECISION NOT NULL,
    lng DOUBLE PRECISION NOT NULL
);
CREATE INDEX idx_places_city ON places(city_id);

CREATE TABLE saved_places (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    label TEXT NOT NULL,
    address TEXT NOT NULL,
    lat DOUBLE PRECISION NOT NULL,
    lng DOUBLE PRECISION NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_saved_places_user ON saved_places(user_id);

CREATE TABLE drivers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    city_id UUID NOT NULL REFERENCES cities(id),
    license_no TEXT NOT NULL,
    verification_status TEXT NOT NULL DEFAULT 'pending' CHECK (verification_status IN ('pending', 'approved', 'rejected')),
    is_online BOOLEAN NOT NULL DEFAULT false,
    current_lat DOUBLE PRECISION NOT NULL DEFAULT 23.8103,
    current_lng DOUBLE PRECISION NOT NULL DEFAULT 90.4125,
    rating_avg NUMERIC(3, 2) NOT NULL DEFAULT 5.00,
    rating_count INT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE vehicles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    driver_id UUID NOT NULL REFERENCES drivers(id) ON DELETE CASCADE,
    vehicle_type TEXT NOT NULL CHECK (vehicle_type IN ('car_economy', 'car_premier', 'car_xl', 'bike', 'van')),
    make TEXT NOT NULL,
    model TEXT NOT NULL,
    year INT NOT NULL,
    plate_no TEXT NOT NULL UNIQUE,
    color TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true
);
CREATE INDEX idx_vehicles_driver ON vehicles(driver_id);

CREATE TABLE documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    entity_type TEXT NOT NULL,
    entity_id UUID NOT NULL,
    doc_type TEXT NOT NULL,
    file_name TEXT NOT NULL,
    mime_type TEXT NOT NULL,
    size_bytes BIGINT NOT NULL CHECK (size_bytes > 0 AND size_bytes <= 5242880),
    storage_key TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    reviewed_by UUID REFERENCES users(id),
    reviewed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_documents_owner ON documents(owner_user_id);

CREATE TABLE pricing_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_type TEXT NOT NULL,
    vehicle_class TEXT NOT NULL,
    base_fare_minor BIGINT NOT NULL CHECK (base_fare_minor >= 0),
    per_km_minor BIGINT NOT NULL CHECK (per_km_minor >= 0),
    per_min_minor BIGINT NOT NULL CHECK (per_min_minor >= 0),
    min_fare_minor BIGINT NOT NULL CHECK (min_fare_minor >= 0),
    surge_multiplier NUMERIC(4, 2) NOT NULL DEFAULT 1.00 CHECK (surge_multiplier >= 1.00),
    tax_bps INT NOT NULL DEFAULT 500 CHECK (tax_bps >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (service_type, vehicle_class)
);

CREATE TABLE rides (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id UUID NOT NULL REFERENCES users(id),
    driver_id UUID REFERENCES drivers(id),
    vehicle_id UUID REFERENCES vehicles(id),
    service_type TEXT NOT NULL CHECK (service_type IN ('car', 'bike')),
    vehicle_class TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('requested', 'searching', 'accepted', 'arrived', 'in_progress', 'completed', 'cancelled')),
    pickup_address TEXT NOT NULL,
    pickup_lat DOUBLE PRECISION NOT NULL,
    pickup_lng DOUBLE PRECISION NOT NULL,
    dropoff_address TEXT NOT NULL,
    dropoff_lat DOUBLE PRECISION NOT NULL,
    dropoff_lng DOUBLE PRECISION NOT NULL,
    distance_km NUMERIC(8, 2) NOT NULL,
    duration_min INT NOT NULL,
    fare_subtotal_minor BIGINT NOT NULL,
    surge_minor BIGINT NOT NULL DEFAULT 0,
    tax_minor BIGINT NOT NULL DEFAULT 0,
    discount_minor BIGINT NOT NULL DEFAULT 0,
    tip_minor BIGINT NOT NULL DEFAULT 0,
    total_minor BIGINT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'BDT',
    otp_code TEXT NOT NULL,
    share_token TEXT NOT NULL UNIQUE,
    payment_method TEXT NOT NULL DEFAULT 'wallet',
    payment_status TEXT NOT NULL DEFAULT 'pending' CHECK (payment_status IN ('pending', 'succeeded', 'failed', 'refunded')),
    cancel_reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_rides_customer ON rides(customer_id, created_at DESC);
CREATE INDEX idx_rides_driver ON rides(driver_id, status);

CREATE TABLE ride_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ride_id UUID NOT NULL REFERENCES rides(id) ON DELETE CASCADE,
    from_status TEXT NOT NULL,
    to_status TEXT NOT NULL,
    actor_id UUID REFERENCES users(id),
    note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_ride_events_ride ON ride_events(ride_id, created_at);

CREATE TABLE rental_cars (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    partner_user_id UUID NOT NULL REFERENCES users(id),
    city_id UUID NOT NULL REFERENCES cities(id),
    make TEXT NOT NULL,
    model TEXT NOT NULL,
    year INT NOT NULL,
    category TEXT NOT NULL CHECK (category IN ('sedan', 'suv', 'compact', 'luxury', 'van')),
    transmission TEXT NOT NULL CHECK (transmission IN ('automatic', 'manual')),
    seats INT NOT NULL CHECK (seats >= 2),
    daily_rate_minor BIGINT NOT NULL CHECK (daily_rate_minor > 0),
    deposit_minor BIGINT NOT NULL CHECK (deposit_minor >= 0),
    image_url TEXT NOT NULL DEFAULT '',
    is_available BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_rental_cars_city ON rental_cars(city_id);

CREATE TABLE rentals (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    car_id UUID NOT NULL REFERENCES rental_cars(id),
    customer_id UUID NOT NULL REFERENCES users(id),
    status TEXT NOT NULL CHECK (status IN ('reserved', 'active', 'returned', 'completed', 'cancelled')),
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    insurance_plan TEXT NOT NULL DEFAULT 'basic' CHECK (insurance_plan IN ('none', 'basic', 'full')),
    daily_total_minor BIGINT NOT NULL,
    insurance_minor BIGINT NOT NULL DEFAULT 0,
    deposit_minor BIGINT NOT NULL DEFAULT 0,
    tax_minor BIGINT NOT NULL DEFAULT 0,
    total_minor BIGINT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'BDT',
    driver_license_no TEXT NOT NULL DEFAULT '',
    pickup_notes TEXT NOT NULL DEFAULT '',
    return_notes TEXT NOT NULL DEFAULT '',
    damage_fee_minor BIGINT NOT NULL DEFAULT 0,
    final_invoice_minor BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (end_date >= start_date)
);
CREATE INDEX idx_rentals_car_dates ON rentals(car_id, start_date, end_date);
CREATE INDEX idx_rentals_customer ON rentals(customer_id, created_at DESC);

CREATE TABLE restaurants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    partner_user_id UUID NOT NULL REFERENCES users(id),
    city_id UUID NOT NULL REFERENCES cities(id),
    name TEXT NOT NULL,
    cuisine TEXT NOT NULL,
    address TEXT NOT NULL,
    lat DOUBLE PRECISION NOT NULL,
    lng DOUBLE PRECISION NOT NULL,
    rating_avg NUMERIC(3, 2) NOT NULL DEFAULT 4.50,
    prep_time_min INT NOT NULL DEFAULT 25,
    delivery_fee_minor BIGINT NOT NULL DEFAULT 6000,
    is_open BOOLEAN NOT NULL DEFAULT true,
    image_url TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_restaurants_city ON restaurants(city_id);

CREATE TABLE menu_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id UUID NOT NULL REFERENCES restaurants(id) ON DELETE CASCADE,
    category TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    price_minor BIGINT NOT NULL CHECK (price_minor > 0),
    options_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_available BOOLEAN NOT NULL DEFAULT true,
    image_url TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_menu_items_rest ON menu_items(restaurant_id);

CREATE TABLE orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id UUID NOT NULL REFERENCES users(id),
    restaurant_id UUID NOT NULL REFERENCES restaurants(id),
    courier_id UUID REFERENCES drivers(id),
    status TEXT NOT NULL CHECK (status IN ('placed', 'accepted', 'preparing', 'ready', 'picked_up', 'delivered', 'cancelled')),
    delivery_address TEXT NOT NULL,
    delivery_lat DOUBLE PRECISION NOT NULL,
    delivery_lng DOUBLE PRECISION NOT NULL,
    subtotal_minor BIGINT NOT NULL,
    delivery_fee_minor BIGINT NOT NULL,
    tax_minor BIGINT NOT NULL,
    discount_minor BIGINT NOT NULL DEFAULT 0,
    total_minor BIGINT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'BDT',
    payment_method TEXT NOT NULL DEFAULT 'wallet',
    payment_status TEXT NOT NULL DEFAULT 'pending' CHECK (payment_status IN ('pending', 'succeeded', 'failed', 'refunded')),
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_orders_customer ON orders(customer_id, created_at DESC);
CREATE INDEX idx_orders_restaurant ON orders(restaurant_id, status);

CREATE TABLE order_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    menu_item_id UUID NOT NULL REFERENCES menu_items(id),
    name_snapshot TEXT NOT NULL,
    quantity INT NOT NULL CHECK (quantity > 0),
    unit_price_minor BIGINT NOT NULL,
    options_json JSONB NOT NULL DEFAULT '[]'::jsonb
);

CREATE TABLE parcels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    sender_id UUID NOT NULL REFERENCES users(id),
    courier_id UUID REFERENCES drivers(id),
    tracking_code TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL CHECK (status IN ('created', 'assigned', 'picked_up', 'in_transit', 'delivered', 'exception', 'cancelled')),
    pickup_address TEXT NOT NULL,
    pickup_lat DOUBLE PRECISION NOT NULL,
    pickup_lng DOUBLE PRECISION NOT NULL,
    dropoff_address TEXT NOT NULL,
    dropoff_lat DOUBLE PRECISION NOT NULL,
    dropoff_lng DOUBLE PRECISION NOT NULL,
    recipient_name TEXT NOT NULL,
    recipient_phone TEXT NOT NULL,
    size_tier TEXT NOT NULL CHECK (size_tier IN ('small', 'medium', 'large')),
    weight_kg NUMERIC(6, 2) NOT NULL CHECK (weight_kg > 0),
    is_fragile BOOLEAN NOT NULL DEFAULT false,
    is_insured BOOLEAN NOT NULL DEFAULT false,
    speed_tier TEXT NOT NULL CHECK (speed_tier IN ('standard', 'express')),
    price_minor BIGINT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'BDT',
    delivery_otp TEXT NOT NULL,
    pod_photo_doc_id UUID REFERENCES documents(id),
    exception_reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_parcels_sender ON parcels(sender_id, created_at DESC);

CREATE TABLE parcel_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    parcel_id UUID NOT NULL REFERENCES parcels(id) ON DELETE CASCADE,
    from_status TEXT NOT NULL,
    to_status TEXT NOT NULL,
    actor_id UUID REFERENCES users(id),
    note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE routes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    origin_city_id UUID NOT NULL REFERENCES cities(id),
    dest_city_id UUID NOT NULL REFERENCES cities(id),
    origin_label TEXT NOT NULL,
    dest_label TEXT NOT NULL,
    mode TEXT NOT NULL CHECK (mode IN ('bus', 'train', 'private_transfer')),
    operator_name TEXT NOT NULL,
    duration_min INT NOT NULL,
    distance_km INT NOT NULL,
    allows_traveler_parcel BOOLEAN NOT NULL DEFAULT true
);

CREATE TABLE schedules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    route_id UUID NOT NULL REFERENCES routes(id) ON DELETE CASCADE,
    departure_at TIMESTAMPTZ NOT NULL,
    arrival_at TIMESTAMPTZ NOT NULL,
    base_fare_minor BIGINT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'BDT',
    total_seats INT NOT NULL,
    vehicle_label TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'departed', 'completed', 'cancelled'))
);
CREATE INDEX idx_schedules_route ON schedules(route_id, departure_at);

CREATE TABLE seats (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    schedule_id UUID NOT NULL REFERENCES schedules(id) ON DELETE CASCADE,
    seat_no TEXT NOT NULL,
    seat_class TEXT NOT NULL DEFAULT 'standard',
    status TEXT NOT NULL DEFAULT 'available' CHECK (status IN ('available', 'held', 'booked')),
    held_by_user_id UUID REFERENCES users(id),
    held_until TIMESTAMPTZ,
    UNIQUE (schedule_id, seat_no)
);
CREATE INDEX idx_seats_schedule ON seats(schedule_id);

CREATE TABLE tickets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    schedule_id UUID NOT NULL REFERENCES schedules(id),
    customer_id UUID NOT NULL REFERENCES users(id),
    seat_id UUID NOT NULL REFERENCES seats(id),
    passenger_name TEXT NOT NULL,
    passenger_phone TEXT NOT NULL,
    qr_code TEXT NOT NULL UNIQUE,
    fare_minor BIGINT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'BDT',
    status TEXT NOT NULL CHECK (status IN ('confirmed', 'boarded', 'completed', 'cancelled')),
    is_traveler_parcel BOOLEAN NOT NULL DEFAULT false,
    parcel_desc TEXT NOT NULL DEFAULT '',
    recipient_name TEXT NOT NULL DEFAULT '',
    recipient_phone TEXT NOT NULL DEFAULT '',
    handoff_code TEXT NOT NULL DEFAULT '',
    handoff_status TEXT NOT NULL DEFAULT 'none' CHECK (handoff_status IN ('none', 'pending_handoff', 'in_transit', 'delivered')),
    refund_minor BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_tickets_customer ON tickets(customer_id, created_at DESC);

CREATE TABLE flights (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    flight_number TEXT NOT NULL,
    airline_code TEXT NOT NULL,
    airline_name TEXT NOT NULL,
    origin_code TEXT NOT NULL,
    dest_code TEXT NOT NULL,
    departure_at TIMESTAMPTZ NOT NULL,
    arrival_at TIMESTAMPTZ NOT NULL,
    duration_min INT NOT NULL,
    aircraft TEXT NOT NULL,
    is_simulated BOOLEAN NOT NULL DEFAULT true
);
CREATE INDEX idx_flights_route_dep ON flights(origin_code, dest_code, departure_at);

CREATE TABLE flight_offers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    flight_id UUID NOT NULL REFERENCES flights(id) ON DELETE CASCADE,
    cabin_class TEXT NOT NULL CHECK (cabin_class IN ('economy', 'business', 'first')),
    fare_minor BIGINT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'BDT',
    seats_left INT NOT NULL CHECK (seats_left >= 0),
    fare_rules_json JSONB NOT NULL,
    is_simulated BOOLEAN NOT NULL DEFAULT true,
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_flight_offers_flight ON flight_offers(flight_id);

CREATE TABLE bookings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id),
    pnr TEXT NOT NULL UNIQUE,
    trip_type TEXT NOT NULL CHECK (trip_type IN ('one_way', 'round_trip', 'multi_city')),
    status TEXT NOT NULL CHECK (status IN ('confirmed', 'ticketed', 'changed', 'cancelled', 'completed')),
    offer_ids_json JSONB NOT NULL,
    total_minor BIGINT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'BDT',
    addons_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_simulated BOOLEAN NOT NULL DEFAULT true,
    refund_minor BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_bookings_user ON bookings(user_id, created_at DESC);

CREATE TABLE passengers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    booking_id UUID NOT NULL REFERENCES bookings(id) ON DELETE CASCADE,
    full_name TEXT NOT NULL,
    dob DATE NOT NULL,
    passport_last4 TEXT NOT NULL,
    nationality TEXT NOT NULL,
    seat_no TEXT NOT NULL DEFAULT '',
    meal_pref TEXT NOT NULL DEFAULT 'standard',
    extra_baggage_kg INT NOT NULL DEFAULT 0
);

CREATE TABLE payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id),
    idempotency_key TEXT NOT NULL UNIQUE,
    service_type TEXT NOT NULL,
    reference_id UUID NOT NULL,
    method TEXT NOT NULL CHECK (method IN ('wallet', 'card_sim', 'cash')),
    amount_minor BIGINT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'BDT',
    status TEXT NOT NULL CHECK (status IN ('pending', 'succeeded', 'failed', 'refunded')),
    provider_ref TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_payments_user ON payments(user_id, created_at DESC);

CREATE TABLE wallet_ledger (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id),
    idempotency_key TEXT NOT NULL UNIQUE,
    entry_type TEXT NOT NULL CHECK (entry_type IN ('topup', 'debit', 'refund', 'payout')),
    amount_minor BIGINT NOT NULL,
    balance_after_minor BIGINT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'BDT',
    reference_type TEXT NOT NULL,
    reference_id UUID,
    description TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_wallet_ledger_user ON wallet_ledger(user_id, created_at DESC);

CREATE TABLE coupons (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE,
    service_scope TEXT NOT NULL DEFAULT 'all',
    discount_type TEXT NOT NULL CHECK (discount_type IN ('percent', 'fixed')),
    discount_value BIGINT NOT NULL CHECK (discount_value > 0),
    min_order_minor BIGINT NOT NULL DEFAULT 0,
    max_discount_minor BIGINT NOT NULL DEFAULT 0,
    usage_limit INT NOT NULL DEFAULT 1000,
    used_count INT NOT NULL DEFAULT 0,
    expires_at TIMESTAMPTZ NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true
);

CREATE TABLE ratings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    rater_id UUID NOT NULL REFERENCES users(id),
    target_type TEXT NOT NULL,
    target_id UUID NOT NULL,
    score INT NOT NULL CHECK (score BETWEEN 1 AND 5),
    comment TEXT NOT NULL DEFAULT '',
    tip_minor BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    category TEXT NOT NULL DEFAULT 'system',
    is_read BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_notifications_user ON notifications(user_id, created_at DESC);

CREATE TABLE support_tickets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id),
    service_type TEXT NOT NULL DEFAULT 'general',
    reference_id UUID,
    subject TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'in_progress', 'resolved', 'closed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE support_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id UUID NOT NULL REFERENCES support_tickets(id) ON DELETE CASCADE,
    sender_id UUID NOT NULL REFERENCES users(id),
    message TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_id UUID REFERENCES users(id),
    action TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    details_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    ip_address TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_audit_logs_created ON audit_logs(created_at DESC);
