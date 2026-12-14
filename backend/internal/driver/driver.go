package driver

import (
	"fmt"
	"net/http"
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
	pay    providers.PaymentProvider
	notify providers.NotificationProvider
	hub    *ws.Hub
}

func NewHandler(pool *pgxpool.Pool, pay providers.PaymentProvider, notify providers.NotificationProvider, hub *ws.Hub) *Handler {
	return &Handler{pool: pool, pay: pay, notify: notify, hub: hub}
}

func (h *Handler) driverForUser(r *http.Request) (string, string, error) {
	u, _ := auth.FromContext(r.Context())
	var drvID, status string
	err := h.pool.QueryRow(r.Context(), `SELECT id::text, verification_status FROM drivers WHERE user_id = $1`, u.UserID).Scan(&drvID, &status)
	return drvID, status, err
}

func (h *Handler) Profile(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	var drvID, lic, verStatus string
	var online bool
	var lat, lng, rating float64
	var ratingCount int
	err := h.pool.QueryRow(r.Context(),
		`SELECT id::text, license_no, verification_status, is_online, current_lat, current_lng, rating_avg::float8, rating_count
		 FROM drivers WHERE user_id = $1`, u.UserID,
	).Scan(&drvID, &lic, &verStatus, &online, &lat, &lng, &rating, &ratingCount)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Driver profile not found")
		return
	}
	vRows, _ := h.pool.Query(r.Context(),
		`SELECT id::text, vehicle_type, make, model, year, plate_no, color, is_active FROM vehicles WHERE driver_id = $1`, drvID)
	defer vRows.Close()
	vehicles := make([]map[string]any, 0)
	for vRows.Next() {
		var vid, vt, mk, md, pl, col string
		var yr int
		var act bool
		if vRows.Scan(&vid, &vt, &mk, &md, &yr, &pl, &col, &act) == nil {
			vehicles = append(vehicles, map[string]any{
				"id": vid, "vehicle_type": vt, "make": mk, "model": md,
				"year": yr, "plate_no": pl, "color": col, "is_active": act,
			})
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"driver_id": drvID, "license_no": lic, "verification_status": verStatus,
		"is_online": online, "current_lat": lat, "current_lng": lng,
		"rating_avg": rating, "rating_count": ratingCount, "vehicles": vehicles,
	})
}

func (h *Handler) SetAvailability(w http.ResponseWriter, r *http.Request) {
	drvID, ver, err := h.driverForUser(r)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Driver profile not found")
		return
	}
	var req struct {
		IsOnline bool     `json:"is_online"`
		Lat      *float64 `json:"lat"`
		Lng      *float64 `json:"lng"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "Invalid request body")
		return
	}
	if req.IsOnline && ver != "approved" {
		httpx.Error(w, http.StatusForbidden, "not_approved", "Driver account must be approved before going online")
		return
	}
	_, err = h.pool.Exec(r.Context(),
		`UPDATE drivers SET is_online = $1, current_lat = COALESCE($2, current_lat), current_lng = COALESCE($3, current_lng), updated_at = now() WHERE id = $4`,
		req.IsOnline, req.Lat, req.Lng, drvID,
	)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to update availability")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"is_online": req.IsOnline})
}

func (h *Handler) Jobs(w http.ResponseWriter, r *http.Request) {
	drvID, _, err := h.driverForUser(r)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Driver profile not found")
		return
	}
	// Active or searching rides
	rRows, _ := h.pool.Query(r.Context(), `
		SELECT id::text, service_type, vehicle_class, status, pickup_address, dropoff_address, distance_km::float8, total_minor, currency
		FROM rides
		WHERE (driver_id = $1 AND status IN ('accepted','arrived','in_progress'))
		   OR (driver_id IS NULL AND status = 'searching')
		ORDER BY created_at DESC LIMIT 20`, drvID)
	defer rRows.Close()
	ridesList := make([]map[string]any, 0)
	for rRows.Next() {
		var id, st, vc, status, pa, da, cur string
		var dist float64
		var tot int64
		if rRows.Scan(&id, &st, &vc, &status, &pa, &da, &dist, &tot, &cur) == nil {
			ridesList = append(ridesList, map[string]any{
				"id": id, "service_type": st, "vehicle_class": vc, "status": status,
				"pickup_address": pa, "dropoff_address": da, "distance_km": dist, "total_minor": tot, "currency": cur,
			})
		}
	}

	// Ready food orders or assigned deliveries
	oRows, _ := h.pool.Query(r.Context(), `
		SELECT o.id::text, r.name, o.status, o.delivery_address, o.total_minor, o.currency
		FROM orders o JOIN restaurants r ON r.id = o.restaurant_id
		WHERE (o.courier_id = $1 AND o.status IN ('ready','picked_up'))
		   OR (o.courier_id IS NULL AND o.status = 'ready')
		ORDER BY o.created_at DESC LIMIT 20`, drvID)
	defer oRows.Close()
	ordersList := make([]map[string]any, 0)
	for oRows.Next() {
		var id, rname, status, addr, cur string
		var tot int64
		if oRows.Scan(&id, &rname, &status, &addr, &tot, &cur) == nil {
			ordersList = append(ordersList, map[string]any{
				"id": id, "restaurant_name": rname, "status": status,
				"delivery_address": addr, "total_minor": tot, "currency": cur,
			})
		}
	}

	// Parcels
	pRows, _ := h.pool.Query(r.Context(), `
		SELECT id::text, tracking_code, status, pickup_address, dropoff_address, recipient_name, price_minor, currency
		FROM parcels
		WHERE (courier_id = $1 AND status IN ('assigned','picked_up','in_transit'))
		   OR (courier_id IS NULL AND status = 'created')
		ORDER BY created_at DESC LIMIT 20`, drvID)
	defer pRows.Close()
	parcelsList := make([]map[string]any, 0)
	for pRows.Next() {
		var id, tc, status, pa, da, rec, cur string
		var price int64
		if pRows.Scan(&id, &tc, &status, &pa, &da, &rec, &price, &cur) == nil {
			parcelsList = append(parcelsList, map[string]any{
				"id": id, "tracking_code": tc, "status": status,
				"pickup_address": pa, "dropoff_address": da, "recipient_name": rec, "price_minor": price, "currency": cur,
			})
		}
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"rides":   ridesList,
		"orders":  ordersList,
		"parcels": parcelsList,
	})
}

func (h *Handler) AcceptRide(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	drvID, ver, err := h.driverForUser(r)
	if err != nil || ver != "approved" {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Approved driver required")
		return
	}
	rideID := chi.URLParam(r, "id")
	var vehID string
	if err := h.pool.QueryRow(r.Context(), `SELECT v.id::text FROM vehicles v JOIN rides r ON r.vehicle_class=v.vehicle_type WHERE v.driver_id=$1 AND v.is_active AND r.id=$2 LIMIT 1`, drvID, rideID).Scan(&vehID); err != nil {
		httpx.Error(w, 409, "vehicle_unavailable", "No active vehicle matches this request")
		return
	}

	res, err := h.pool.Exec(r.Context(),
		`UPDATE rides SET driver_id = $1, vehicle_id = NULLIF($2,'')::uuid, status = 'accepted', updated_at = now()
		 WHERE id = $3 AND status = 'searching'`, drvID, vehID, rideID,
	)
	if err != nil || res.RowsAffected() == 0 {
		httpx.Error(w, http.StatusConflict, "ride_unavailable", "Ride already taken or cancelled")
		return
	}
	_, _ = h.pool.Exec(r.Context(), `INSERT INTO ride_events (ride_id, from_status, to_status, actor_id, note) VALUES ($1,'searching','accepted',$2,'Driver accepted')`, rideID, u.UserID)
	h.hub.BroadcastRoom("ride:"+rideID, map[string]any{"type": "ride_status", "ride_id": rideID, "status": "accepted"})
	httpx.JSON(w, http.StatusOK, map[string]any{"status": "accepted"})
}

func (h *Handler) DeclineRide(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]any{"declined": true})
}

func (h *Handler) ArriveRide(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	drvID, _, err := h.driverForUser(r)
	if err != nil {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Driver required")
		return
	}
	rideID := chi.URLParam(r, "id")
	res, err := h.pool.Exec(r.Context(),
		`UPDATE rides SET status = 'arrived', updated_at = now() WHERE id = $1 AND driver_id = $2 AND status = 'accepted'`,
		rideID, drvID,
	)
	if err != nil || res.RowsAffected() == 0 {
		httpx.Error(w, http.StatusConflict, "invalid_transition", "Ride must be accepted by you first")
		return
	}
	_, _ = h.pool.Exec(r.Context(), `INSERT INTO ride_events (ride_id, from_status, to_status, actor_id, note) VALUES ($1,'accepted','arrived',$2,'Driver arrived')`, rideID, u.UserID)
	h.hub.BroadcastRoom("ride:"+rideID, map[string]any{"type": "ride_status", "ride_id": rideID, "status": "arrived"})
	httpx.JSON(w, http.StatusOK, map[string]any{"status": "arrived"})
}

func (h *Handler) StartRide(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	drvID, _, err := h.driverForUser(r)
	if err != nil {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Driver required")
		return
	}
	rideID := chi.URLParam(r, "id")
	var req struct {
		OTP string `json:"otp"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.OTP == "" {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Trip start OTP is required")
		return
	}

	var expectedOTP, status string
	var assignedDrv *string
	if err := h.pool.QueryRow(r.Context(), `SELECT otp_code, status, driver_id::text FROM rides WHERE id = $1`, rideID).
		Scan(&expectedOTP, &status, &assignedDrv); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Ride not found")
		return
	}
	if assignedDrv == nil || *assignedDrv != drvID {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Not assigned to this ride")
		return
	}
	if status != "arrived" {
		httpx.Error(w, http.StatusConflict, "invalid_transition", "Driver must mark arrived before starting trip")
		return
	}
	if req.OTP != expectedOTP {
		httpx.Error(w, http.StatusBadRequest, "invalid_otp", "Incorrect trip-start OTP")
		return
	}
	_, _ = h.pool.Exec(r.Context(), `UPDATE rides SET status = 'in_progress', updated_at = now() WHERE id = $1`, rideID)
	_, _ = h.pool.Exec(r.Context(), `INSERT INTO ride_events (ride_id, from_status, to_status, actor_id, note) VALUES ($1,'arrived','in_progress',$2,'OTP verified; trip started')`, rideID, u.UserID)
	h.hub.BroadcastRoom("ride:"+rideID, map[string]any{"type": "ride_status", "ride_id": rideID, "status": "in_progress"})
	httpx.JSON(w, http.StatusOK, map[string]any{"status": "in_progress"})
}

func (h *Handler) CompleteRide(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	drvID, _, err := h.driverForUser(r)
	if err != nil {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Driver required")
		return
	}
	rideID := chi.URLParam(r, "id")

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "DB error")
		return
	}
	defer tx.Rollback(r.Context())

	var custID, status, method, cur string
	var assignedDrv *string
	var total int64
	if err := tx.QueryRow(r.Context(),
		`SELECT customer_id::text, driver_id::text, status, payment_method, currency, total_minor FROM rides WHERE id = $1 FOR UPDATE`, rideID,
	).Scan(&custID, &assignedDrv, &status, &method, &cur, &total); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Ride not found")
		return
	}
	if assignedDrv == nil || *assignedDrv != drvID {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Not assigned to this ride")
		return
	}
	if status != "in_progress" {
		httpx.Error(w, http.StatusConflict, "invalid_transition", "Ride must be in_progress to complete")
		return
	}

	payStatus := "succeeded"
	if _, err := h.pay.ChargeTx(r.Context(), tx, providers.ChargeRequest{
		UserID: custID, IdempotencyKey: "ride:" + rideID, ServiceType: "ride",
		ReferenceID: rideID, Method: method, AmountMinor: total, Currency: cur, Description: "Andiamo Ride Fare",
	}); err != nil {
		payStatus = "failed"
	}
	_, _ = tx.Exec(r.Context(), `UPDATE rides SET status = 'completed', payment_status = $1, updated_at = now() WHERE id = $2`, payStatus, rideID)
	_, _ = tx.Exec(r.Context(), `INSERT INTO ride_events (ride_id, from_status, to_status, actor_id, note) VALUES ($1,'in_progress','completed',$2,'Driver completed trip')`, rideID, u.UserID)
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Commit failed")
		return
	}
	h.hub.BroadcastRoom("ride:"+rideID, map[string]any{"type": "ride_status", "ride_id": rideID, "status": "completed", "payment_status": payStatus})
	h.notify.Notify(r.Context(), custID, "Ride Completed", "Thank you for riding with ANDIAMO.", "ride")
	httpx.JSON(w, http.StatusOK, map[string]any{"status": "completed", "payment_status": payStatus})
}

func (h *Handler) Earnings(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	drvID, _, err := h.driverForUser(r)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Driver not found")
		return
	}
	var todayMinor, weekMinor int64
	var completedCount int
	_ = h.pool.QueryRow(r.Context(),
		`SELECT COALESCE(SUM(total_minor),0), COUNT(*) FROM rides WHERE driver_id = $1 AND status = 'completed'`, drvID,
	).Scan(&weekMinor, &completedCount)
	_ = h.pool.QueryRow(r.Context(),
		`SELECT COALESCE(SUM(total_minor),0) FROM rides WHERE driver_id = $1 AND status = 'completed' AND created_at >= date_trunc('day', now())`, drvID,
	).Scan(&todayMinor)
	var walletBal int64
	_ = h.pool.QueryRow(r.Context(), `SELECT wallet_balance_minor FROM users WHERE id = $1`, u.UserID).Scan(&walletBal)

	httpx.JSON(w, http.StatusOK, map[string]any{
		"today_minor":     todayMinor,
		"week_minor":      weekMinor,
		"completed_rides": completedCount,
		"wallet_minor":    walletBal,
		"currency":        "BDT",
	})
}

func (h *Handler) Payout(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	var req struct {
		AmountMinor int64 `json:"amount_minor"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.AmountMinor <= 0 {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Valid amount_minor is required")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "DB error")
		return
	}
	defer tx.Rollback(r.Context())

	var bal int64
	if err := tx.QueryRow(r.Context(), `SELECT wallet_balance_minor FROM users WHERE id = $1 FOR UPDATE`, u.UserID).Scan(&bal); err != nil || bal < req.AmountMinor {
		httpx.Error(w, http.StatusBadRequest, "insufficient_balance", "Insufficient balance for payout")
		return
	}
	newBal := bal - req.AmountMinor
	_, _ = tx.Exec(r.Context(), `UPDATE users SET wallet_balance_minor = $1 WHERE id = $2`, newBal, u.UserID)
	_, _ = tx.Exec(r.Context(),
		`INSERT INTO wallet_ledger (user_id, idempotency_key, entry_type, amount_minor, balance_after_minor, currency, reference_type, description)
		 VALUES ($1,$2,'payout',$3,$4,'BDT','driver_payout','Simulated partner bank payout')`,
		u.UserID, "payout:"+uuid.NewString(), req.AmountMinor, newBal,
	)
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "commit_failed", "Could not confirm the transaction. Check your history before retrying.")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"payout_requested": true, "balance_after_minor": newBal, "is_simulated": true})
}

func (h *Handler) Documents(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	rows, err := h.pool.Query(r.Context(),
		`SELECT id::text, doc_type, file_name, status, created_at FROM documents WHERE owner_user_id = $1 ORDER BY created_at DESC`, u.UserID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "DB error")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, dt, fn, st string
		var ca time.Time
		if rows.Scan(&id, &dt, &fn, &st, &ca) == nil {
			out = append(out, map[string]any{"id": id, "doc_type": dt, "file_name": fn, "status": st, "created_at": ca})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

// Food & Parcel Courier actions (used in Phase 3)
func (h *Handler) AcceptOrder(w http.ResponseWriter, r *http.Request) {
	drvID, ver, err := h.driverForUser(r)
	if err != nil || ver != "approved" {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Approved courier required")
		return
	}
	id := chi.URLParam(r, "id")
	res, err := h.pool.Exec(r.Context(), `UPDATE orders SET courier_id = $1, updated_at = now() WHERE id = $2 AND courier_id IS NULL AND status = 'ready'`, drvID, id)
	if err != nil || res.RowsAffected() == 0 {
		httpx.Error(w, http.StatusConflict, "unavailable", "Order not ready or already claimed")
		return
	}
	h.hub.BroadcastRoom("order:"+id, map[string]any{"type": "order_status", "order_id": id, "courier_assigned": true})
	httpx.JSON(w, http.StatusOK, map[string]any{"assigned": true})
}

func (h *Handler) PickupOrder(w http.ResponseWriter, r *http.Request) {
	drvID, _, err := h.driverForUser(r)
	if err != nil {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Courier required")
		return
	}
	id := chi.URLParam(r, "id")
	res, err := h.pool.Exec(r.Context(), `UPDATE orders SET status = 'picked_up', updated_at = now() WHERE id = $1 AND courier_id = $2 AND status = 'ready'`, id, drvID)
	if err != nil || res.RowsAffected() == 0 {
		httpx.Error(w, http.StatusConflict, "invalid_transition", "Order must be ready and assigned to you")
		return
	}
	h.hub.BroadcastRoom("order:"+id, map[string]any{"type": "order_status", "order_id": id, "status": "picked_up"})
	httpx.JSON(w, http.StatusOK, map[string]any{"status": "picked_up"})
}

func (h *Handler) DeliverOrder(w http.ResponseWriter, r *http.Request) {
	drvID, _, err := h.driverForUser(r)
	if err != nil {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Courier required")
		return
	}
	id := chi.URLParam(r, "id")
	var custID string
	_ = h.pool.QueryRow(r.Context(), `SELECT customer_id::text FROM orders WHERE id = $1`, id).Scan(&custID)
	res, err := h.pool.Exec(r.Context(), `UPDATE orders SET status = 'delivered', updated_at = now() WHERE id = $1 AND courier_id = $2 AND status = 'picked_up'`, id, drvID)
	if err != nil || res.RowsAffected() == 0 {
		httpx.Error(w, http.StatusConflict, "invalid_transition", "Order must be picked_up")
		return
	}
	h.hub.BroadcastRoom("order:"+id, map[string]any{"type": "order_status", "order_id": id, "status": "delivered"})
	if custID != "" {
		h.notify.Notify(r.Context(), custID, "Food Delivered", "Enjoy your meal!", "food")
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"status": "delivered"})
}

func (h *Handler) AcceptParcel(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	drvID, ver, err := h.driverForUser(r)
	if err != nil || ver != "approved" {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Approved courier required")
		return
	}
	id := chi.URLParam(r, "id")
	res, err := h.pool.Exec(r.Context(), `UPDATE parcels SET courier_id = $1, status = 'assigned', updated_at = now() WHERE id = $2 AND status = 'created'`, drvID, id)
	if err != nil || res.RowsAffected() == 0 {
		httpx.Error(w, http.StatusConflict, "unavailable", "Parcel already assigned")
		return
	}
	_, _ = h.pool.Exec(r.Context(), `INSERT INTO parcel_events (parcel_id, from_status, to_status, actor_id, note) VALUES ($1,'created','assigned',$2,'Courier assigned')`, id, u.UserID)
	h.hub.BroadcastRoom("parcel:"+id, map[string]any{"type": "parcel_status", "parcel_id": id, "status": "assigned"})
	httpx.JSON(w, http.StatusOK, map[string]any{"status": "assigned"})
}

func (h *Handler) PickupParcel(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	drvID, _, err := h.driverForUser(r)
	if err != nil {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Courier required")
		return
	}
	id := chi.URLParam(r, "id")
	res, err := h.pool.Exec(r.Context(), `UPDATE parcels SET status = 'in_transit', updated_at = now() WHERE id = $1 AND courier_id = $2 AND status IN ('assigned','picked_up')`, id, drvID)
	if err != nil || res.RowsAffected() == 0 {
		httpx.Error(w, http.StatusConflict, "invalid_transition", "Parcel must be assigned to you")
		return
	}
	_, _ = h.pool.Exec(r.Context(), `INSERT INTO parcel_events (parcel_id, from_status, to_status, actor_id, note) VALUES ($1,'assigned','in_transit',$2,'Parcel picked up and in transit')`, id, u.UserID)
	h.hub.BroadcastRoom("parcel:"+id, map[string]any{"type": "parcel_status", "parcel_id": id, "status": "in_transit"})
	httpx.JSON(w, http.StatusOK, map[string]any{"status": "in_transit"})
}

func (h *Handler) DeliverParcel(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	drvID, _, err := h.driverForUser(r)
	if err != nil {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Courier required")
		return
	}
	id := chi.URLParam(r, "id")
	var req struct {
		OTP      string  `json:"otp"`
		PodDocID *string `json:"pod_photo_doc_id"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.OTP == "" {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Recipient delivery OTP is required")
		return
	}
	var expectedOTP, senderID string
	var assignedDrv *string
	if err := h.pool.QueryRow(r.Context(), `SELECT delivery_otp, sender_id::text, courier_id::text FROM parcels WHERE id = $1`, id).
		Scan(&expectedOTP, &senderID, &assignedDrv); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Parcel not found")
		return
	}
	if assignedDrv == nil || *assignedDrv != drvID {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Not assigned to this parcel")
		return
	}
	if req.OTP != expectedOTP {
		httpx.Error(w, http.StatusBadRequest, "invalid_otp", fmt.Sprintf("Incorrect delivery OTP"))
		return
	}
	_, _ = h.pool.Exec(r.Context(), `UPDATE parcels SET status = 'delivered', pod_photo_doc_id = $1, updated_at = now() WHERE id = $2`, req.PodDocID, id)
	_, _ = h.pool.Exec(r.Context(), `INSERT INTO parcel_events (parcel_id, from_status, to_status, actor_id, note) VALUES ($1,'in_transit','delivered',$2,'Delivered with OTP & POD')`, id, u.UserID)
	h.hub.BroadcastRoom("parcel:"+id, map[string]any{"type": "parcel_status", "parcel_id": id, "status": "delivered"})
	h.notify.Notify(r.Context(), senderID, "Parcel Delivered", "Your parcel has been delivered with OTP confirmation.", "parcel")
	httpx.JSON(w, http.StatusOK, map[string]any{"status": "delivered"})
}
