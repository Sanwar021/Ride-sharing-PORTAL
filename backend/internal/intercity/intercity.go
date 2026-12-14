package intercity

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"strings"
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

func (h *Handler) Routes(w http.ResponseWriter, r *http.Request) {
	mode := r.URL.Query().Get("mode")
	rows, err := h.pool.Query(r.Context(), `
		SELECT id::text, origin_label, dest_label, mode, operator_name, duration_min, distance_km, allows_traveler_parcel
		FROM routes WHERE ($1 = '' OR mode = $1) ORDER BY origin_label, dest_label`, mode)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load routes")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, ol, dl, md, op string
		var dur, km int
		var allow bool
		if rows.Scan(&id, &ol, &dl, &md, &op, &dur, &km, &allow) == nil {
			out = append(out, map[string]any{
				"id": id, "origin_label": ol, "dest_label": dl, "mode": md,
				"operator_name": op, "duration_min": dur, "distance_km": km, "allows_traveler_parcel": allow,
			})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) Schedules(w http.ResponseWriter, r *http.Request) {
	routeID := r.URL.Query().Get("route_id")
	rows, err := h.pool.Query(r.Context(), `
		SELECT s.id::text, s.route_id::text, rt.origin_label, rt.dest_label, rt.mode, rt.operator_name,
		       s.departure_at, s.arrival_at, s.base_fare_minor, s.currency, s.total_seats, s.vehicle_label,
		       (SELECT COUNT(*) FROM seats st WHERE st.schedule_id = s.id AND st.status = 'available') AS seats_left
		FROM schedules s JOIN routes rt ON rt.id = s.route_id
		WHERE ($1 = '' OR s.route_id::text = $1) AND s.status = 'scheduled'
		ORDER BY s.departure_at ASC`, routeID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load schedules")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, rid, ol, dl, md, op, cur, vlab string
		var dep, arr time.Time
		var fare int64
		var tot, left int
		if rows.Scan(&id, &rid, &ol, &dl, &md, &op, &dep, &arr, &fare, &cur, &tot, &vlab, &left) == nil {
			out = append(out, map[string]any{
				"id": id, "route_id": rid, "origin_label": ol, "dest_label": dl, "mode": md, "operator_name": op,
				"departure_at": dep, "arrival_at": arr, "base_fare_minor": fare, "currency": cur,
				"total_seats": tot, "vehicle_label": vlab, "seats_left": left,
			})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) Seats(w http.ResponseWriter, r *http.Request) {
	sid := chi.URLParam(r, "id")
	// Release expired holds first
	_, _ = h.pool.Exec(r.Context(), `UPDATE seats SET status = 'available', held_by_user_id = NULL, held_until = NULL WHERE schedule_id = $1 AND status = 'held' AND held_until < now()`, sid)

	rows, err := h.pool.Query(r.Context(), `SELECT id::text, seat_no, seat_class, status FROM seats WHERE schedule_id = $1 ORDER BY seat_no`, sid)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load seats")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, sno, scls, st string
		if rows.Scan(&id, &sno, &scls, &st) == nil {
			out = append(out, map[string]any{"id": id, "seat_no": sno, "seat_class": scls, "status": st})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) HoldSeat(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	var req struct {
		SeatID string `json:"seat_id"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.SeatID == "" {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "seat_id is required")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "DB error")
		return
	}
	defer tx.Rollback(r.Context())

	var status string
	var heldBy *string
	var heldUntil *time.Time
	if err := tx.QueryRow(r.Context(), `SELECT status, held_by_user_id::text, held_until FROM seats WHERE id = $1 FOR UPDATE`, req.SeatID).
		Scan(&status, &heldBy, &heldUntil); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Seat not found")
		return
	}
	if status == "booked" || (status == "held" && heldUntil != nil && time.Now().UTC().Before(*heldUntil) && (heldBy == nil || *heldBy != u.UserID)) {
		httpx.Error(w, http.StatusConflict, "seat_unavailable", "Seat is already held or booked")
		return
	}
	exp := time.Now().UTC().Add(5 * time.Minute)
	_, _ = tx.Exec(r.Context(), `UPDATE seats SET status = 'held', held_by_user_id = $1, held_until = $2 WHERE id = $3`, u.UserID, exp, req.SeatID)
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "commit_failed", "Could not confirm the transaction. Check your history before retrying.")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"held": true, "held_until": exp})
}

func (h *Handler) BookTicket(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	var req struct {
		ScheduleID       string `json:"schedule_id"`
		SeatID           string `json:"seat_id"`
		PassengerName    string `json:"passenger_name"`
		PassengerPhone   string `json:"passenger_phone"`
		PaymentMethod    string `json:"payment_method"`
		IsTravelerParcel bool   `json:"is_traveler_parcel"`
		ParcelDesc       string `json:"parcel_desc"`
		RecipientName    string `json:"recipient_name"`
		RecipientPhone   string `json:"recipient_phone"`
		IdempotencyKey   string `json:"idempotency_key"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.ScheduleID == "" || req.SeatID == "" || req.PassengerName == "" {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "schedule_id, seat_id, and passenger_name are required")
		return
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

	var status, seatNo string
	var heldBy *string
	var heldUntil *time.Time
	if err := tx.QueryRow(r.Context(),
		`SELECT status, seat_no, held_by_user_id::text, held_until FROM seats WHERE id = $1 AND schedule_id = $2 FOR UPDATE`,
		req.SeatID, req.ScheduleID,
	).Scan(&status, &seatNo, &heldBy, &heldUntil); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Seat not found")
		return
	}
	if status == "booked" || (status == "held" && heldUntil != nil && time.Now().UTC().Before(*heldUntil) && (heldBy == nil || *heldBy != u.UserID)) {
		httpx.Error(w, http.StatusConflict, "seat_taken", "Seat is no longer available")
		return
	}

	var fare int64
	var cur string
	if err := tx.QueryRow(r.Context(), `SELECT base_fare_minor, currency FROM schedules WHERE id = $1`, req.ScheduleID).Scan(&fare, &cur); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Schedule not found")
		return
	}

	tid := uuid.NewString()
	if _, err := h.pay.ChargeTx(r.Context(), tx, providers.ChargeRequest{
		UserID: u.UserID, IdempotencyKey: "intercity:" + req.IdempotencyKey, ServiceType: "intercity",
		ReferenceID: tid, Method: req.PaymentMethod, AmountMinor: fare, Currency: cur, Description: "Andiamo Intercity Ticket",
	}); err != nil {
		httpx.Error(w, http.StatusPaymentRequired, "payment_failed", err.Error())
		return
	}

	_, _ = tx.Exec(r.Context(), `UPDATE seats SET status = 'booked', held_by_user_id = $1, held_until = NULL WHERE id = $2`, u.UserID, req.SeatID)

	raw := make([]byte, 5)
	_, _ = rand.Read(raw)
	qr := "IC-" + strings.ToUpper(hex.EncodeToString(raw))
	handoffCode := ""
	handoffStatus := "none"
	if req.IsTravelerParcel {
		n, _ := rand.Int(rand.Reader, big.NewInt(9000))
		handoffCode = fmt.Sprintf("%04d", n.Int64()+1000)
		handoffStatus = "pending_handoff"
	}

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO tickets (id, schedule_id, customer_id, seat_id, passenger_name, passenger_phone, qr_code, fare_minor, currency, status,
			is_traveler_parcel, parcel_desc, recipient_name, recipient_phone, handoff_code, handoff_status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'confirmed',$10,$11,$12,$13,$14,$15)`,
		tid, req.ScheduleID, u.UserID, req.SeatID, req.PassengerName, req.PassengerPhone, qr, fare, cur,
		req.IsTravelerParcel, req.ParcelDesc, req.RecipientName, req.RecipientPhone, handoffCode, handoffStatus,
	); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to issue ticket")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Commit failed")
		return
	}
	h.notify.Notify(r.Context(), u.UserID, "Intercity E-Ticket Ready", fmt.Sprintf("Seat %s confirmed (%s).", seatNo, qr), "intercity")
	httpx.JSON(w, http.StatusCreated, map[string]any{
		"id": tid, "qr_code": qr, "seat_no": seatNo, "fare_minor": fare, "currency": cur,
		"status": "confirmed", "handoff_code": handoffCode, "handoff_status": handoffStatus,
	})
}

func (h *Handler) CancelTicket(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	id := chi.URLParam(r, "id")
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "DB error")
		return
	}
	defer tx.Rollback(r.Context())

	var custID, seatID, status, cur string
	var fare int64
	if err := tx.QueryRow(r.Context(), `SELECT customer_id::text, seat_id::text, status, currency, fare_minor FROM tickets WHERE id = $1 FOR UPDATE`, id).
		Scan(&custID, &seatID, &status, &cur, &fare); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Ticket not found")
		return
	}
	if custID != u.UserID && !auth.HasRole(u.Roles, "admin") {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Access denied")
		return
	}
	if status != "confirmed" {
		httpx.Error(w, http.StatusConflict, "invalid_transition", "Ticket cannot be cancelled")
		return
	}
	// 85% refund rule (15% cancellation fee)
	refund := (fare * 85) / 100
	if err := h.pay.RefundTx(r.Context(), tx, custID, "ic_cancel:"+id, "intercity", id, refund, cur, "Intercity ticket cancellation (85% refund)"); err != nil {
		httpx.Error(w, 500, "refund_failed", "Refund failed. No changes were saved.")
		return
	}
	_, _ = tx.Exec(r.Context(), `UPDATE tickets SET status = 'cancelled', refund_minor = $1, updated_at = now() WHERE id = $2`, refund, id)
	_, _ = tx.Exec(r.Context(), `UPDATE seats SET status = 'available', held_by_user_id = NULL, held_until = NULL WHERE id = $1`, seatID)
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "commit_failed", "Could not confirm the transaction. Check your history before retrying.")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"status": "cancelled", "refund_minor": refund})
}
