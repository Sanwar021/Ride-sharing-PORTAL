package admin

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/andiamo/backend/internal/auth"
	"github.com/andiamo/backend/internal/httpx"
	"github.com/andiamo/backend/internal/providers"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	pool *pgxpool.Pool
	pay  providers.PaymentProvider
}

func NewHandler(pool *pgxpool.Pool, pay providers.PaymentProvider) *Handler {
	return &Handler{pool: pool, pay: pay}
}

func (h *Handler) KPIs(w http.ResponseWriter, r *http.Request) {
	var usersCount, driversCount, ridesCount, ordersCount, parcelsCount, rentalsCount, ticketsCount, flightsCount int
	var totalRevenue int64
	_ = h.pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM users`).Scan(&usersCount)
	_ = h.pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM drivers WHERE verification_status='approved'`).Scan(&driversCount)
	_ = h.pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM rides`).Scan(&ridesCount)
	_ = h.pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM orders`).Scan(&ordersCount)
	_ = h.pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM parcels`).Scan(&parcelsCount)
	_ = h.pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM rentals`).Scan(&rentalsCount)
	_ = h.pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM tickets`).Scan(&ticketsCount)
	_ = h.pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM bookings`).Scan(&flightsCount)
	_ = h.pool.QueryRow(r.Context(), `SELECT COALESCE(SUM(amount_minor),0) FROM payments WHERE status='succeeded'`).Scan(&totalRevenue)

	httpx.JSON(w, http.StatusOK, map[string]any{
		"users":            usersCount,
		"approved_drivers": driversCount,
		"rides":            ridesCount,
		"food_orders":      ordersCount,
		"parcels":          parcelsCount,
		"rentals":          rentalsCount,
		"intercity":        ticketsCount,
		"flights":          flightsCount,
		"gmv_minor":        totalRevenue,
		"currency":         "BDT",
		"service_breakdown": []map[string]any{
			{"name": "Rides", "count": ridesCount},
			{"name": "Food", "count": ordersCount},
			{"name": "Parcels", "count": parcelsCount},
			{"name": "Rentals", "count": rentalsCount},
			{"name": "Intercity", "count": ticketsCount},
			{"name": "Flights", "count": flightsCount},
		},
	})
}

func (h *Handler) LiveTrips(w http.ResponseWriter, r *http.Request) {
	rows, _ := h.pool.Query(r.Context(), `
		SELECT r.id::text, r.service_type, r.status, r.pickup_address, r.dropoff_address,
		       COALESCE(d.current_lat, r.pickup_lat), COALESCE(d.current_lng, r.pickup_lng), r.total_minor
		FROM rides r LEFT JOIN drivers d ON d.id = r.driver_id
		WHERE r.status IN ('searching','accepted','arrived','in_progress') ORDER BY r.created_at DESC LIMIT 30`)
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, st, status, pa, da string
		var lat, lng float64
		var tot int64
		if rows.Scan(&id, &st, &status, &pa, &da, &lat, &lng, &tot) == nil {
			out = append(out, map[string]any{
				"id": id, "service_type": st, "status": status, "pickup_address": pa,
				"dropoff_address": da, "lat": lat, "lng": lng, "total_minor": tot,
			})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) Approvals(w http.ResponseWriter, r *http.Request) {
	rows, _ := h.pool.Query(r.Context(), `
		SELECT d.id::text, u.full_name, u.email, d.license_no, d.verification_status
		FROM drivers d JOIN users u ON u.id = d.user_id
		ORDER BY CASE WHEN d.verification_status='pending' THEN 0 ELSE 1 END, u.full_name LIMIT 50`)
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, email, lic, st string
		if rows.Scan(&id, &name, &email, &lic, &st) == nil {
			out = append(out, map[string]any{"id": id, "full_name": name, "email": email, "license_no": lic, "verification_status": st})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) DecideApproval(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	id := chi.URLParam(r, "id")
	var req struct {
		Status string `json:"status"` // approved | rejected
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || (req.Status != "approved" && req.Status != "rejected") {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Status must be approved or rejected")
		return
	}
	res, err := h.pool.Exec(r.Context(), `UPDATE drivers SET verification_status = $1, updated_at = now() WHERE id = $2`, req.Status, id)
	if err != nil || res.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, "not_found", "Driver not found")
		return
	}
	httpx.Audit(r.Context(), h.pool, &u.UserID, "driver_approval", "driver", id, map[string]any{"status": req.Status}, httpx.ClientIP(r))
	httpx.JSON(w, http.StatusOK, map[string]any{"id": id, "verification_status": req.Status})
}

func (h *Handler) Users(w http.ResponseWriter, r *http.Request) {
	rows, _ := h.pool.Query(r.Context(), `
		SELECT u.id::text, COALESCE(u.email,''), u.full_name, u.wallet_balance_minor, u.is_active,
		       COALESCE(string_agg(ur.role, ','), '')
		FROM users u LEFT JOIN user_roles ur ON ur.user_id = u.id
		GROUP BY u.id ORDER BY u.created_at DESC LIMIT 60`)
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, email, name, roles string
		var bal int64
		var active bool
		if rows.Scan(&id, &email, &name, &bal, &active, &roles) == nil {
			out = append(out, map[string]any{"id": id, "email": email, "full_name": name, "wallet_balance_minor": bal, "is_active": active, "roles": roles})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) PricingRules(w http.ResponseWriter, r *http.Request) {
	rows, _ := h.pool.Query(r.Context(), `
		SELECT id::text, service_type, vehicle_class, base_fare_minor, per_km_minor, surge_multiplier::float8, tax_bps
		FROM pricing_rules ORDER BY service_type, vehicle_class`)
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, st, vc string
		var base, pkm int64
		var surge float64
		var tax int
		if rows.Scan(&id, &st, &vc, &base, &pkm, &surge, &tax) == nil {
			out = append(out, map[string]any{
				"id": id, "service_type": st, "vehicle_class": vc,
				"base_fare_minor": base, "per_km_minor": pkm, "surge_multiplier": surge, "tax_bps": tax,
			})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) UpdatePricingRule(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	id := chi.URLParam(r, "id")
	var req struct {
		SurgeMultiplier float64 `json:"surge_multiplier"`
		BaseFareMinor   int64   `json:"base_fare_minor"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.SurgeMultiplier < 1.0 {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "surge_multiplier >= 1.0 required")
		return
	}
	_, _ = h.pool.Exec(r.Context(),
		`UPDATE pricing_rules SET surge_multiplier = $1, base_fare_minor = CASE WHEN $2 > 0 THEN $2 ELSE base_fare_minor END, updated_at = now() WHERE id = $3`,
		req.SurgeMultiplier, req.BaseFareMinor, id,
	)
	httpx.Audit(r.Context(), h.pool, &u.UserID, "pricing_update", "pricing_rule", id, map[string]any{"surge": req.SurgeMultiplier}, httpx.ClientIP(r))
	httpx.JSON(w, http.StatusOK, map[string]any{"updated": true})
}

func (h *Handler) Coupons(w http.ResponseWriter, r *http.Request) {
	rows, _ := h.pool.Query(r.Context(), `SELECT id::text, code, service_scope, discount_type, discount_value, used_count, usage_limit, is_active FROM coupons ORDER BY code`)
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, code, sc, dt string
		var dv int64
		var uc, ul int
		var act bool
		if rows.Scan(&id, &code, &sc, &dt, &dv, &uc, &ul, &act) == nil {
			out = append(out, map[string]any{
				"id": id, "code": code, "service_scope": sc, "discount_type": dt,
				"discount_value": dv, "used_count": uc, "usage_limit": ul, "is_active": act,
			})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) CreateCoupon(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code          string `json:"code"`
		ServiceScope  string `json:"service_scope"`
		DiscountType  string `json:"discount_type"`
		DiscountValue int64  `json:"discount_value"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Code == "" || req.DiscountValue <= 0 {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "code and positive discount_value required")
		return
	}
	if req.ServiceScope == "" {
		req.ServiceScope = "all"
	}
	if req.DiscountType == "" {
		req.DiscountType = "percent"
	}
	id := uuid.NewString()
	_, err := h.pool.Exec(r.Context(),
		`INSERT INTO coupons (id, code, service_scope, discount_type, discount_value, expires_at) VALUES ($1,$2,$3,$4,$5,$6)`,
		id, req.Code, req.ServiceScope, req.DiscountType, req.DiscountValue, time.Now().UTC().Add(180*24*time.Hour),
	)
	if err != nil {
		httpx.Error(w, http.StatusConflict, "exists", "Coupon code already exists")
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"id": id, "code": req.Code})
}

func (h *Handler) AuditLogs(w http.ResponseWriter, r *http.Request) {
	rows, _ := h.pool.Query(r.Context(), `
		SELECT a.id::text, COALESCE(u.email,'system'), a.action, a.entity_type, a.entity_id, a.details_json, a.created_at
		FROM audit_logs a LEFT JOIN users u ON u.id = a.actor_id ORDER BY a.created_at DESC LIMIT 60`)
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, actor, act, et, eid string
		var raw []byte
		var ca time.Time
		if rows.Scan(&id, &actor, &act, &et, &eid, &raw, &ca) == nil {
			var det any
			_ = json.Unmarshal(raw, &det)
			out = append(out, map[string]any{"id": id, "actor": actor, "action": act, "entity_type": et, "entity_id": eid, "details": det, "created_at": ca})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) ExportCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=andiamo-payments-report.csv")
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"PaymentID", "Service", "Method", "AmountMinor", "Currency", "Status", "CreatedAt"})
	rows, _ := h.pool.Query(r.Context(), `SELECT id::text, service_type, method, amount_minor, currency, status, created_at FROM payments ORDER BY created_at DESC LIMIT 200`)
	defer rows.Close()
	for rows.Next() {
		var id, st, m, cur, status string
		var amt int64
		var ca time.Time
		if rows.Scan(&id, &st, &m, &amt, &cur, &status, &ca) == nil {
			_ = cw.Write([]string{id, st, m, fmt.Sprintf("%d", amt), cur, status, ca.Format(time.RFC3339)})
		}
	}
	cw.Flush()
}
