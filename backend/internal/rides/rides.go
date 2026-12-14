package rides

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/andiamo/backend/internal/auth"
	"github.com/andiamo/backend/internal/httpx"
	"github.com/andiamo/backend/internal/providers"
	"github.com/andiamo/backend/internal/ws"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	pool   *pgxpool.Pool
	maps   providers.MapsProvider
	pay    providers.PaymentProvider
	notify providers.NotificationProvider
	hub    *ws.Hub
}

func NewHandler(pool *pgxpool.Pool, maps providers.MapsProvider, pay providers.PaymentProvider, notify providers.NotificationProvider, hub *ws.Hub) *Handler {
	return &Handler{pool: pool, maps: maps, pay: pay, notify: notify, hub: hub}
}

type EstimateReq struct {
	ServiceType string  `json:"service_type"` // car | bike
	PickupLat   float64 `json:"pickup_lat"`
	PickupLng   float64 `json:"pickup_lng"`
	DropoffLat  float64 `json:"dropoff_lat"`
	DropoffLng  float64 `json:"dropoff_lng"`
	CouponCode  string  `json:"coupon_code"`
}

func (h *Handler) Estimate(w http.ResponseWriter, r *http.Request) {
	var req EstimateReq
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "Invalid request body")
		return
	}
	if req.ServiceType == "" {
		req.ServiceType = "car"
	}
	if providers.HaversineKm(providers.LatLng{Lat: req.PickupLat, Lng: req.PickupLng}, providers.LatLng{Lat: req.DropoffLat, Lng: req.DropoffLng}) > 120 {
		httpx.Error(w, http.StatusBadRequest, "cross_city_not_supported", "Local rides are only available within the same city (<=120 km). Use Intercity or Flights for cross-city travel.")
		return
	}
	speed := 28.0
	if req.ServiceType == "bike" {
		speed = 34.0
	}
	route := (providers.HaversineMapsProvider{}).Route(r.Context(), providers.LatLng{Lat: req.PickupLat, Lng: req.PickupLng}, providers.LatLng{Lat: req.DropoffLat, Lng: req.DropoffLng}, speed)

	guidance := h.maps.Route(r.Context(), providers.LatLng{Lat: req.PickupLat, Lng: req.PickupLng}, providers.LatLng{Lat: req.DropoffLat, Lng: req.DropoffLng}, speed)
	rows, err := h.pool.Query(r.Context(),
		`SELECT vehicle_class, base_fare_minor, per_km_minor, per_min_minor, min_fare_minor, (surge_multiplier*100)::bigint, tax_bps
		 FROM pricing_rules WHERE service_type = $1 ORDER BY base_fare_minor ASC`, req.ServiceType,
	)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load pricing")
		return
	}
	defer rows.Close()

	options := make([]map[string]any, 0)
	for rows.Next() {
		var vClass string
		var base, perKm, perMin, minFare int64
		var surge int64
		var taxBps int
		if rows.Scan(&vClass, &base, &perKm, &perMin, &minFare, &surge, &taxBps) == nil {
			sub, surgeAmt, tax := rideFare(route, base, perKm, perMin, minFare, surge, taxBps)
			total := sub + surgeAmt + tax
			options = append(options, map[string]any{
				"vehicle_class":       vClass,
				"fare_subtotal_minor": sub,
				"surge_minor":         surgeAmt,
				"surge_multiplier":    float64(surge) / 100,
				"tax_minor":           tax,
				"total_minor":         total,
				"currency":            "BDT",
			})
		}
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"distance_km":  route.DistanceKm,
		"duration_min": route.DurationMin,
		"polyline":     guidance.Polyline, "guidance": guidance,
		"options": options,
	})
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	var req struct {
		ServiceType    string  `json:"service_type"`
		VehicleClass   string  `json:"vehicle_class"`
		PickupAddress  string  `json:"pickup_address"`
		PickupLat      float64 `json:"pickup_lat"`
		PickupLng      float64 `json:"pickup_lng"`
		DropoffAddress string  `json:"dropoff_address"`
		DropoffLat     float64 `json:"dropoff_lat"`
		DropoffLng     float64 `json:"dropoff_lng"`
		PaymentMethod  string  `json:"payment_method"`
		CouponCode     string  `json:"coupon_code"`
		SimulateDriver bool    `json:"simulate_driver"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.PickupAddress == "" || req.DropoffAddress == "" {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Pickup and dropoff addresses are required")
		return
	}
	if req.ServiceType == "" {
		req.ServiceType = "car"
	}
	if req.VehicleClass == "" {
		if req.ServiceType == "bike" {
			req.VehicleClass = "bike"
		} else {
			req.VehicleClass = "car_economy"
		}
	}
	if req.PaymentMethod == "" {
		req.PaymentMethod = "wallet"
	}
	if providers.HaversineKm(providers.LatLng{Lat: req.PickupLat, Lng: req.PickupLng}, providers.LatLng{Lat: req.DropoffLat, Lng: req.DropoffLng}) > 120 {
		httpx.Error(w, http.StatusBadRequest, "cross_city_not_supported", "Local rides are only available within the same city (<=120 km). Use Intercity or Flights for cross-city travel.")
		return
	}

	speed := 28.0
	if req.ServiceType == "bike" {
		speed = 34.0
	}
	route := (providers.HaversineMapsProvider{}).Route(r.Context(), providers.LatLng{Lat: req.PickupLat, Lng: req.PickupLng}, providers.LatLng{Lat: req.DropoffLat, Lng: req.DropoffLng}, speed)

	var base, perKm, perMin, minFare int64
	var surge int64
	var taxBps int
	err := h.pool.QueryRow(r.Context(),
		`SELECT base_fare_minor, per_km_minor, per_min_minor, min_fare_minor, (surge_multiplier*100)::bigint, tax_bps
		 FROM pricing_rules WHERE service_type = $1 AND vehicle_class = $2`,
		req.ServiceType, req.VehicleClass,
	).Scan(&base, &perKm, &perMin, &minFare, &surge, &taxBps)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_vehicle_class", "Unsupported vehicle class")
		return
	}

	sub, surgeAmt, tax := rideFare(route, base, perKm, perMin, minFare, surge, taxBps)
	var discount int64
	if code := strings.ToUpper(strings.TrimSpace(req.CouponCode)); code != "" {
		var dtype string
		var dval, minOrd, maxDisc int64
		if h.pool.QueryRow(r.Context(),
			`SELECT discount_type, discount_value, min_order_minor, max_discount_minor FROM coupons
			 WHERE code = $1 AND is_active = true AND expires_at > now() AND used_count < usage_limit AND (service_scope = 'all' OR service_scope = 'ride')`,
			code,
		).Scan(&dtype, &dval, &minOrd, &maxDisc) == nil && sub >= minOrd {
			if dtype == "percent" {
				discount = (sub * dval) / 100
			} else {
				discount = dval
			}
			if maxDisc > 0 && discount > maxDisc {
				discount = maxDisc
			}
		}
	}
	total := sub + surgeAmt + tax - discount
	if total < 0 {
		total = 0
	}

	n, _ := rand.Int(rand.Reader, big.NewInt(9000))
	otp := fmt.Sprintf("%04d", n.Int64()+1000)
	rawTok := make([]byte, 12)
	_, _ = rand.Read(rawTok)
	shareTok := hex.EncodeToString(rawTok)

	rideID := uuid.NewString()
	_, err = h.pool.Exec(r.Context(),
		`INSERT INTO rides (id, customer_id, service_type, vehicle_class, status, pickup_address, pickup_lat, pickup_lng,
			dropoff_address, dropoff_lat, dropoff_lng, distance_km, duration_min, fare_subtotal_minor, surge_minor, tax_minor, discount_minor, total_minor,
			currency, otp_code, share_token, payment_method, payment_status)
		 VALUES ($1,$2,$3,$4,'searching',$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,'BDT',$18,$19,$20,'pending')`,
		rideID, u.UserID, req.ServiceType, req.VehicleClass,
		req.PickupAddress, req.PickupLat, req.PickupLng,
		req.DropoffAddress, req.DropoffLat, req.DropoffLng,
		route.DistanceKm, route.DurationMin, sub, surgeAmt, tax, discount, total,
		otp, shareTok, req.PaymentMethod,
	)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to create ride")
		return
	}
	_, _ = h.pool.Exec(r.Context(),
		`INSERT INTO ride_events (ride_id, from_status, to_status, actor_id, note) VALUES ($1,'requested','searching',$2,'Searching for nearest available driver')`,
		rideID, u.UserID,
	)

	// Broadcast to online drivers
	h.hub.BroadcastRoom("driver:dispatch", map[string]any{
		"type":            "ride_request",
		"ride_id":         rideID,
		"service_type":    req.ServiceType,
		"vehicle_class":   req.VehicleClass,
		"pickup_address":  req.PickupAddress,
		"dropoff_address": req.DropoffAddress,
		"total_minor":     total,
		"distance_km":     route.DistanceKm,
	})

	if req.SimulateDriver {
		go h.runDriverSimulator(rideID, route.Polyline)
	}

	httpx.JSON(w, http.StatusCreated, map[string]any{
		"id":           rideID,
		"status":       "searching",
		"otp_code":     otp,
		"share_token":  shareTok,
		"total_minor":  total,
		"distance_km":  route.DistanceKm,
		"duration_min": route.DurationMin,
		"polyline":     route.Polyline,
	})
}

func (h *Handler) runDriverSimulator(rideID string, polyline []providers.LatLng) {
	ctx := context.Background()
	time.Sleep(1500 * time.Millisecond)

	// Find nearest approved online driver with matching vehicle class
	var drvID, vehID, drvName string
	err := h.pool.QueryRow(ctx, `
		SELECT d.id::text, v.id::text, u.full_name
		FROM drivers d
		JOIN users u ON u.id = d.user_id
		JOIN vehicles v ON v.driver_id = d.id AND v.is_active = true
		JOIN rides r ON r.id = $1
		WHERE d.verification_status = 'approved' AND d.is_online = true AND v.vehicle_type = r.vehicle_class
		ORDER BY ((d.current_lat - r.pickup_lat)^2 + (d.current_lng - r.pickup_lng)^2) ASC
		LIMIT 1`, rideID,
	).Scan(&drvID, &vehID, &drvName)
	if err != nil {
		return
	}

	// Only accept if still searching
	res, err := h.pool.Exec(ctx,
		`UPDATE rides SET driver_id = $1, vehicle_id = $2, status = 'accepted', updated_at = now()
		 WHERE id = $3 AND status = 'searching'`, drvID, vehID, rideID,
	)
	if err != nil || res.RowsAffected() == 0 {
		return
	}
	_, _ = h.pool.Exec(ctx, `INSERT INTO ride_events (ride_id, from_status, to_status, note) VALUES ($1,'searching','accepted','Simulator driver accepted')`, rideID)
	h.hub.BroadcastRoom("ride:"+rideID, map[string]any{
		"type": "ride_status", "ride_id": rideID, "status": "accepted", "driver_name": drvName,
	})

	time.Sleep(1800 * time.Millisecond)
	res, _ = h.pool.Exec(ctx, `UPDATE rides SET status = 'arrived', updated_at = now() WHERE id = $1 AND status = 'accepted'`, rideID)
	if res.RowsAffected() == 0 {
		return
	}
	_, _ = h.pool.Exec(ctx, `INSERT INTO ride_events (ride_id, from_status, to_status, note) VALUES ($1,'accepted','arrived','Driver arrived at pickup')`, rideID)
	h.hub.BroadcastRoom("ride:"+rideID, map[string]any{
		"type": "ride_status", "ride_id": rideID, "status": "arrived",
	})

	time.Sleep(1800 * time.Millisecond)
	res, _ = h.pool.Exec(ctx, `UPDATE rides SET status = 'in_progress', updated_at = now() WHERE id = $1 AND status = 'arrived'`, rideID)
	if res.RowsAffected() == 0 {
		return
	}
	_, _ = h.pool.Exec(ctx, `INSERT INTO ride_events (ride_id, from_status, to_status, note) VALUES ($1,'arrived','in_progress','OTP verified (simulated); trip started')`, rideID)
	h.hub.BroadcastRoom("ride:"+rideID, map[string]any{
		"type": "ride_status", "ride_id": rideID, "status": "in_progress",
	})

	for idx, pt := range polyline {
		if idx%2 != 0 && idx != len(polyline)-1 {
			continue
		}
		_, _ = h.pool.Exec(ctx, `UPDATE drivers SET current_lat = $1, current_lng = $2, updated_at = now() WHERE id = $3`, pt.Lat, pt.Lng, drvID)
		h.hub.BroadcastRoom("ride:"+rideID, map[string]any{
			"type": "driver_location", "ride_id": rideID, "lat": pt.Lat, "lng": pt.Lng,
		})
		time.Sleep(700 * time.Millisecond)
	}

	// Complete and settle payment
	_ = h.completeRideTx(ctx, rideID, nil, "Simulated trip completed")
}

func (h *Handler) completeRideTx(ctx context.Context, rideID string, actorID *string, note string) error {
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var custID, status, method, cur string
	var total int64
	if err := tx.QueryRow(ctx, `SELECT customer_id::text, status, payment_method, currency, total_minor FROM rides WHERE id = $1 FOR UPDATE`, rideID).
		Scan(&custID, &status, &method, &cur, &total); err != nil {
		return err
	}
	if status != "in_progress" {
		return fmt.Errorf("cannot complete ride from status %s", status)
	}
	_, err = h.pay.ChargeTx(ctx, tx, providers.ChargeRequest{
		UserID:         custID,
		IdempotencyKey: "ride:" + rideID,
		ServiceType:    "ride",
		ReferenceID:    rideID,
		Method:         method,
		AmountMinor:    total,
		Currency:       cur,
		Description:    "Andiamo Ride Fare",
	})
	payStatus := "succeeded"
	if err != nil {
		payStatus = "failed"
	}
	if _, err := tx.Exec(ctx, `UPDATE rides SET status = 'completed', payment_status = $1, updated_at = now() WHERE id = $2`, payStatus, rideID); err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `INSERT INTO ride_events (ride_id, from_status, to_status, actor_id, note) VALUES ($1,'in_progress','completed',$2,$3)`, rideID, actorID, note)
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	h.hub.BroadcastRoom("ride:"+rideID, map[string]any{"type": "ride_status", "ride_id": rideID, "status": "completed", "payment_status": payStatus})
	h.notify.Notify(ctx, custID, "Ride Completed", "Your receipt is ready in Trips.", "ride")
	return nil
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	id := chi.URLParam(r, "id")
	var custID, svcType, vClass, status, pAddr, dAddr, cur, otp, shareTok, payMethod, payStatus string
	var pLat, pLng, dLat, dLng, distKm float64
	var durMin int
	var sub, surge, tax, disc, tip, total int64
	var drvID, drvName, plate, makeModel *string
	var drvLat, drvLng *float64

	err := h.pool.QueryRow(r.Context(), `
		SELECT r.customer_id::text, r.service_type, r.vehicle_class, r.status,
		       r.pickup_address, r.pickup_lat, r.pickup_lng, r.dropoff_address, r.dropoff_lat, r.dropoff_lng,
		       r.distance_km::float8, r.duration_min, r.fare_subtotal_minor, r.surge_minor, r.tax_minor, r.discount_minor, r.tip_minor, r.total_minor,
		       r.currency, r.otp_code, r.share_token, r.payment_method, r.payment_status,
		       d.user_id::text, du.full_name, v.plate_no, v.make || ' ' || v.model, d.current_lat, d.current_lng
		FROM rides r
		LEFT JOIN drivers d ON d.id = r.driver_id
		LEFT JOIN users du ON du.id = d.user_id
		LEFT JOIN vehicles v ON v.id = r.vehicle_id
		WHERE r.id = $1`, id,
	).Scan(&custID, &svcType, &vClass, &status, &pAddr, &pLat, &pLng, &dAddr, &dLat, &dLng,
		&distKm, &durMin, &sub, &surge, &tax, &disc, &tip, &total, &cur, &otp, &shareTok, &payMethod, &payStatus,
		&drvID, &drvName, &plate, &makeModel, &drvLat, &drvLng)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Ride not found")
		return
	}
	isDrv := drvID != nil && *drvID == u.UserID
	if custID != u.UserID && !isDrv && !auth.HasRole(u.Roles, "admin") {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Access denied")
		return
	}
	route := (providers.HaversineMapsProvider{}).Route(r.Context(), providers.LatLng{Lat: pLat, Lng: pLng}, providers.LatLng{Lat: dLat, Lng: dLng}, 28)

	httpx.JSON(w, http.StatusOK, map[string]any{
		"id": id, "service_type": svcType, "vehicle_class": vClass, "status": status,
		"pickup_address": pAddr, "pickup_lat": pLat, "pickup_lng": pLng,
		"dropoff_address": dAddr, "dropoff_lat": dLat, "dropoff_lng": dLng,
		"distance_km": distKm, "duration_min": durMin, "polyline": route.Polyline,
		"fare_subtotal_minor": sub, "surge_minor": surge, "tax_minor": tax,
		"discount_minor": disc, "tip_minor": tip, "total_minor": total, "currency": cur,
		"otp_code": otp, "share_token": shareTok, "payment_method": payMethod, "payment_status": payStatus,
		"driver_name": drvName, "vehicle_plate": plate, "vehicle_name": makeModel,
		"driver_lat": drvLat, "driver_lng": drvLng,
	})
}

func (h *Handler) ShareView(w http.ResponseWriter, r *http.Request) {
	tok := chi.URLParam(r, "token")
	var id, status, pAddr, dAddr string
	var pLat, pLng, dLat, dLng float64
	var drvLat, drvLng *float64
	err := h.pool.QueryRow(r.Context(), `
		SELECT r.id::text, r.status, r.pickup_address, r.pickup_lat, r.pickup_lng, r.dropoff_address, r.dropoff_lat, r.dropoff_lng,
		       d.current_lat, d.current_lng
		FROM rides r LEFT JOIN drivers d ON d.id = r.driver_id WHERE r.share_token = $1`, tok,
	).Scan(&id, &status, &pAddr, &pLat, &pLng, &dAddr, &dLat, &dLng, &drvLat, &drvLng)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Shared trip not found")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"id": id, "status": status, "pickup_address": pAddr, "pickup_lat": pLat, "pickup_lng": pLng,
		"dropoff_address": dAddr, "dropoff_lat": dLat, "dropoff_lng": dLng,
		"driver_lat": drvLat, "driver_lng": drvLng,
	})
}

func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	id := chi.URLParam(r, "id")
	var req struct {
		Reason string `json:"reason"`
	}
	_ = httpx.DecodeJSON(r, &req)

	var custID, status string
	err := h.pool.QueryRow(r.Context(), `SELECT customer_id::text, status FROM rides WHERE id = $1`, id).Scan(&custID, &status)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Ride not found")
		return
	}
	if custID != u.UserID && !auth.HasRole(u.Roles, "admin") {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Access denied")
		return
	}
	if status != "requested" && status != "searching" && status != "accepted" && status != "arrived" {
		httpx.Error(w, http.StatusConflict, "invalid_transition", fmt.Sprintf("Cannot cancel ride in status %s", status))
		return
	}
	changed, err := h.pool.Exec(r.Context(), `UPDATE rides SET status = 'cancelled', cancel_reason = $1, updated_at = now() WHERE id = $2 AND status=$3`, req.Reason, id, status)
	if err != nil || changed.RowsAffected() != 1 {
		httpx.Error(w, 409, "ride_changed", "Ride changed. Refresh before cancelling.")
		return
	}
	_, _ = h.pool.Exec(r.Context(), `INSERT INTO ride_events (ride_id, from_status, to_status, actor_id, note) VALUES ($1,$2,'cancelled',$3,$4)`, id, status, u.UserID, req.Reason)
	h.hub.BroadcastRoom("ride:"+id, map[string]any{"type": "ride_status", "ride_id": id, "status": "cancelled"})
	httpx.JSON(w, http.StatusOK, map[string]any{"status": "cancelled"})
}

func (h *Handler) SOS(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	id := chi.URLParam(r, "id")
	httpx.Audit(r.Context(), h.pool, &u.UserID, "ride_sos", "ride", id, map[string]any{"severity": "critical"}, httpx.ClientIP(r))
	h.hub.BroadcastRoom("admin:live", map[string]any{"type": "sos_alert", "ride_id": id, "user_id": u.UserID, "ts": time.Now().UTC()})
	httpx.JSON(w, http.StatusOK, map[string]any{"sos_logged": true, "message": "Emergency alert dispatched to Andiamo Safety Team"})
}

func (h *Handler) Rate(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	id := chi.URLParam(r, "id")
	var req struct {
		Score    int    `json:"score"`
		Comment  string `json:"comment"`
		TipMinor int64  `json:"tip_minor"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Score < 1 || req.Score > 5 || req.TipMinor < 0 {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Score (1-5) is required")
		return
	}
	var custID, status, cur string
	var drvID *string
	if err := h.pool.QueryRow(r.Context(), `SELECT customer_id::text, driver_id::text, status, currency FROM rides WHERE id = $1`, id).
		Scan(&custID, &drvID, &status, &cur); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Ride not found")
		return
	}
	if custID != u.UserID {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Access denied")
		return
	}
	if status != "completed" {
		httpx.Error(w, http.StatusConflict, "invalid_state", "Only completed rides can be rated")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "DB error")
		return
	}
	defer tx.Rollback(r.Context())

	if req.TipMinor > 0 {
		if _, err := h.pay.ChargeTx(r.Context(), tx, providers.ChargeRequest{
			UserID: u.UserID, IdempotencyKey: "tip:" + id, ServiceType: "ride_tip",
			ReferenceID: id, Method: "wallet", AmountMinor: req.TipMinor, Currency: cur, Description: "Driver Tip",
		}); err != nil {
			httpx.Error(w, http.StatusPaymentRequired, "tip_failed", err.Error())
			return
		}
		_, _ = tx.Exec(r.Context(), `UPDATE rides SET tip_minor = $1 WHERE id = $2`, req.TipMinor, id)
	}
	targetID := id
	if drvID != nil {
		targetID = *drvID
	}
	_, _ = tx.Exec(r.Context(), `INSERT INTO ratings (rater_id, target_type, target_id, score, comment, tip_minor) VALUES ($1,'ride',$2,$3,$4,$5)`,
		u.UserID, targetID, req.Score, req.Comment, req.TipMinor)
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "commit_failed", "Could not confirm the transaction. Check your history before retrying.")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"rated": true})
}

func rideFare(route providers.RouteResult, base, perKm, perMin, minimum, surgeHundredths int64, taxBps int) (int64, int64, int64) {
	hundredths := int64(math.Round(route.DistanceKm * 100))
	sub := max(minimum, base+hundredths*perKm/100+int64(route.DurationMin)*perMin)
	surge := (sub*(surgeHundredths-100) + 50) / 100
	return sub, surge, (sub + surge) * int64(taxBps) / 10000
}
