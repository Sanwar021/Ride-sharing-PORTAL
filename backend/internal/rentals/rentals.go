package rentals

import (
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
	pool   *pgxpool.Pool
	pay    providers.PaymentProvider
	notify providers.NotificationProvider
}

func NewHandler(pool *pgxpool.Pool, pay providers.PaymentProvider, notify providers.NotificationProvider) *Handler {
	return &Handler{pool: pool, pay: pay, notify: notify}
}

func (h *Handler) Cars(w http.ResponseWriter, r *http.Request) {
	cityID := r.URL.Query().Get("city_id")
	category := r.URL.Query().Get("category")
	rows, err := h.pool.Query(r.Context(), `
		SELECT rc.id::text, c.code, rc.make, rc.model, rc.year, rc.category, rc.transmission, rc.seats, rc.daily_rate_minor, rc.deposit_minor, rc.is_available
		FROM rental_cars rc JOIN cities c ON c.id = rc.city_id
		WHERE ($1 = '' OR rc.city_id::text = $1 OR c.code = $1)
		  AND ($2 = '' OR rc.category = $2)
		ORDER BY rc.daily_rate_minor ASC`, cityID, category)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load rental cars")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, ccode, mk, md, cat, trans string
		var yr, seats int
		var rate, dep int64
		var avail bool
		if rows.Scan(&id, &ccode, &mk, &md, &yr, &cat, &trans, &seats, &rate, &dep, &avail) == nil {
			out = append(out, map[string]any{
				"id": id, "city_code": ccode, "make": mk, "model": md, "year": yr,
				"category": cat, "transmission": trans, "seats": seats,
				"daily_rate_minor": rate, "deposit_minor": dep, "is_available": avail,
			})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) Availability(w http.ResponseWriter, r *http.Request) {
	carID := chi.URLParam(r, "id")
	rows, err := h.pool.Query(r.Context(), `
		SELECT start_date::text, end_date::text, status FROM rentals
		WHERE car_id = $1 AND status IN ('reserved','active') ORDER BY start_date ASC`, carID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load availability")
		return
	}
	defer rows.Close()
	booked := make([]map[string]any, 0)
	for rows.Next() {
		var sd, ed, st string
		if rows.Scan(&sd, &ed, &st) == nil {
			booked = append(booked, map[string]any{"start_date": sd, "end_date": ed, "status": st})
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"car_id": carID, "booked_ranges": booked})
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	var req struct {
		CarID           string `json:"car_id"`
		StartDate       string `json:"start_date"`
		EndDate         string `json:"end_date"`
		InsurancePlan   string `json:"insurance_plan"` // none, basic, full
		DriverLicenseNo string `json:"driver_license_no"`
		PaymentMethod   string `json:"payment_method"`
		IdempotencyKey  string `json:"idempotency_key"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.CarID == "" || req.StartDate == "" || req.EndDate == "" {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "car_id, start_date, and end_date are required")
		return
	}
	sd, err1 := time.Parse("2006-01-02", req.StartDate)
	ed, err2 := time.Parse("2006-01-02", req.EndDate)
	if err1 != nil || err2 != nil || ed.Before(sd) {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Invalid date range")
		return
	}
	days := int64(ed.Sub(sd).Hours()/24) + 1
	if req.InsurancePlan == "" {
		req.InsurancePlan = "basic"
	}
	if req.PaymentMethod == "" {
		req.PaymentMethod = "wallet"
	}
	if req.IdempotencyKey == "" {
		req.IdempotencyKey = uuid.NewString()
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "DB error")
		return
	}
	defer tx.Rollback(r.Context())

	// Lock the car row to serialize concurrent booking checks
	var rate, dep int64
	var avail bool
	if err := tx.QueryRow(r.Context(), `SELECT daily_rate_minor, deposit_minor, is_available FROM rental_cars WHERE id = $1 FOR UPDATE`, req.CarID).
		Scan(&rate, &dep, &avail); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Rental car not found")
		return
	}
	if !avail {
		httpx.Error(w, http.StatusConflict, "car_unavailable", "Car is currently marked unavailable")
		return
	}

	var overlapCount int
	if err := tx.QueryRow(r.Context(), `
		SELECT COUNT(*) FROM rentals
		WHERE car_id = $1 AND status IN ('reserved','active')
		  AND NOT (end_date < $2::date OR start_date > $3::date)`,
		req.CarID, req.StartDate, req.EndDate,
	).Scan(&overlapCount); err != nil || overlapCount > 0 {
		httpx.Error(w, http.StatusConflict, "double_booking", "Selected dates overlap with an existing reservation")
		return
	}

	dailyTotal := rate * days
	var insMinor int64
	if req.InsurancePlan == "basic" {
		insMinor = 25000 * days
	} else if req.InsurancePlan == "full" {
		insMinor = 55000 * days
	}
	tax := ((dailyTotal + insMinor) * 500) / 10000
	total := dailyTotal + insMinor + dep + tax

	rentalID := uuid.NewString()
	if _, err := h.pay.ChargeTx(r.Context(), tx, providers.ChargeRequest{
		UserID: u.UserID, IdempotencyKey: "rental:" + req.IdempotencyKey, ServiceType: "rental",
		ReferenceID: rentalID, Method: req.PaymentMethod, AmountMinor: total, Currency: "BDT", Description: "Andiamo Car Rental",
	}); err != nil {
		httpx.Error(w, http.StatusPaymentRequired, "payment_failed", err.Error())
		return
	}

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO rentals (id, car_id, customer_id, status, start_date, end_date, insurance_plan, daily_total_minor, insurance_minor, deposit_minor, tax_minor, total_minor, currency, driver_license_no)
		VALUES ($1,$2,$3,'reserved',$4::date,$5::date,$6,$7,$8,$9,$10,$11,'BDT',$12)`,
		rentalID, req.CarID, u.UserID, req.StartDate, req.EndDate, req.InsurancePlan, dailyTotal, insMinor, dep, tax, total, req.DriverLicenseNo,
	); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to save rental")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Commit failed")
		return
	}
	h.notify.Notify(r.Context(), u.UserID, "Car Rental Confirmed", fmt.Sprintf("Reserved from %s to %s.", req.StartDate, req.EndDate), "rental")
	httpx.JSON(w, http.StatusCreated, map[string]any{
		"id": rentalID, "status": "reserved", "days": days, "total_minor": total, "deposit_minor": dep,
	})
}

func (h *Handler) ReturnCar(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	id := chi.URLParam(r, "id")
	var req struct {
		ReturnNotes    string `json:"return_notes"`
		DamageFeeMinor int64  `json:"damage_fee_minor"`
	}
	_ = httpx.DecodeJSON(r, &req)
	if req.DamageFeeMinor < 0 {
		req.DamageFeeMinor = 0
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "DB error")
		return
	}
	defer tx.Rollback(r.Context())

	var custID, partnerID, status string
	var dep, total int64
	if err := tx.QueryRow(r.Context(), `
		SELECT rn.customer_id::text, rc.partner_user_id::text, rn.status, rn.deposit_minor, rn.total_minor
		FROM rentals rn JOIN rental_cars rc ON rc.id = rn.car_id WHERE rn.id = $1 FOR UPDATE`, id,
	).Scan(&custID, &partnerID, &status, &dep, &total); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Rental not found")
		return
	}
	if custID != u.UserID && partnerID != u.UserID && !auth.HasRole(u.Roles, "admin") {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Access denied")
		return
	}
	if status != "reserved" && status != "active" {
		httpx.Error(w, http.StatusConflict, "invalid_transition", "Rental already returned or cancelled")
		return
	}

	refundDep := dep - req.DamageFeeMinor
	if refundDep < 0 {
		refundDep = 0
	}
	if refundDep > 0 {
		if err := h.pay.RefundTx(r.Context(), tx, custID, "rental_dep:"+id, "rental", id, refundDep, "BDT", "Rental security deposit refund"); err != nil {
			httpx.Error(w, 500, "refund_failed", "Refund failed. No changes were saved.")
			return
		}
	}
	finalInv := total - refundDep
	_, _ = tx.Exec(r.Context(),
		`UPDATE rentals SET status = 'completed', return_notes = $1, damage_fee_minor = $2, final_invoice_minor = $3, updated_at = now() WHERE id = $4`,
		req.ReturnNotes, req.DamageFeeMinor, finalInv, id,
	)
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "commit_failed", "Could not confirm the transaction. Check your history before retrying.")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"status": "completed", "deposit_refunded_minor": refundDep, "final_invoice_minor": finalInv,
	})
}

func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	id := chi.URLParam(r, "id")
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "DB error")
		return
	}
	defer tx.Rollback(r.Context())

	var custID, status string
	var total int64
	if err := tx.QueryRow(r.Context(), `SELECT customer_id::text, status, total_minor FROM rentals WHERE id = $1 FOR UPDATE`, id).
		Scan(&custID, &status, &total); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Rental not found")
		return
	}
	if custID != u.UserID && !auth.HasRole(u.Roles, "admin") {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Access denied")
		return
	}
	if status != "reserved" {
		httpx.Error(w, http.StatusConflict, "invalid_transition", "Only reserved rentals can be cancelled")
		return
	}
	if err := h.pay.RefundTx(r.Context(), tx, custID, "rental_cancel:"+id, "rental", id, total, "BDT", "Rental cancellation refund"); err != nil {
		httpx.Error(w, 500, "refund_failed", "Refund failed. No changes were saved.")
		return
	}
	_, _ = tx.Exec(r.Context(), `UPDATE rentals SET status = 'cancelled', updated_at = now() WHERE id = $1`, id)
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "commit_failed", "Could not confirm the transaction. Check your history before retrying.")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"status": "cancelled", "refunded_minor": total})
}
