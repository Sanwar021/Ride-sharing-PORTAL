package flights

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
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

func (h *Handler) Search(w http.ResponseWriter, r *http.Request) {
	origin := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("origin")))
	dest := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("dest")))
	cabin := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("cabin")))
	if cabin == "" {
		cabin = "economy"
	}

	rows, err := h.pool.Query(r.Context(), `
		SELECT o.id::text, f.id::text, f.flight_number, f.airline_code, f.airline_name,
		       f.origin_code, f.dest_code, f.departure_at, f.arrival_at, f.duration_min, f.aircraft,
		       o.cabin_class, o.fare_minor, o.currency, o.seats_left, o.fare_rules_json, o.is_simulated
		FROM flight_offers o JOIN flights f ON f.id = o.flight_id
		WHERE ($1 = '' OR f.origin_code = $1)
		  AND ($2 = '' OR f.dest_code = $2)
		  AND o.cabin_class = $3
		  AND o.seats_left > 0
		ORDER BY f.departure_at ASC LIMIT 60`, origin, dest, cabin)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to search flights")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var oid, fid, fn, ac, an, oc, dc, acft, cb, cur string
		var dep, arr time.Time
		var dur, left int
		var fare int64
		var rulesRaw []byte
		var sim bool
		if rows.Scan(&oid, &fid, &fn, &ac, &an, &oc, &dc, &dep, &arr, &dur, &acft, &cb, &fare, &cur, &left, &rulesRaw, &sim) == nil {
			var rules any
			_ = json.Unmarshal(rulesRaw, &rules)
			out = append(out, map[string]any{
				"offer_id": oid, "flight_id": fid, "flight_number": fn, "airline_code": ac, "airline_name": an,
				"origin_code": oc, "dest_code": dc, "departure_at": dep, "arrival_at": arr,
				"duration_min": dur, "aircraft": acft, "cabin_class": cb, "fare_minor": fare, "currency": cur,
				"seats_left": left, "fare_rules": rules, "is_simulated": sim,
				"simulated_label": "SIMULATED INVENTORY — NOT A REAL AIRLINE OFFER",
			})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) FareCalendar(w http.ResponseWriter, r *http.Request) {
	origin := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("origin")))
	dest := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("dest")))
	rows, err := h.pool.Query(r.Context(), `
		SELECT date_trunc('day', f.departure_at)::date::text AS day, MIN(o.fare_minor) AS min_fare
		FROM flight_offers o JOIN flights f ON f.id = o.flight_id
		WHERE ($1 = '' OR f.origin_code = $1) AND ($2 = '' OR f.dest_code = $2) AND o.cabin_class = 'economy'
		GROUP BY 1 ORDER BY 1 ASC LIMIT 14`, origin, dest)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load fare calendar")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var day string
		var minFare int64
		if rows.Scan(&day, &minFare) == nil {
			out = append(out, map[string]any{"date": day, "min_fare_minor": minFare, "currency": "BDT", "is_simulated": true})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) Book(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	var req struct {
		TripType       string   `json:"trip_type"` // one_way, round_trip, multi_city
		OfferIDs       []string `json:"offer_ids"`
		PaymentMethod  string   `json:"payment_method"`
		IdempotencyKey string   `json:"idempotency_key"`
		Passengers     []struct {
			FullName       string `json:"full_name"`
			DOB            string `json:"dob"`
			PassportLast4  string `json:"passport_last4"`
			Nationality    string `json:"nationality"`
			SeatNo         string `json:"seat_no"`
			MealPref       string `json:"meal_pref"`
			ExtraBaggageKg int    `json:"extra_baggage_kg"`
		} `json:"passengers"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || len(req.OfferIDs) == 0 || len(req.Passengers) == 0 {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "offer_ids and passengers are required")
		return
	}
	if req.TripType == "" {
		req.TripType = "one_way"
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

	var baseTotal int64
	paxCount := len(req.Passengers)
	for _, oid := range req.OfferIDs {
		var fare int64
		var left int
		if err := tx.QueryRow(r.Context(), `SELECT fare_minor, seats_left FROM flight_offers WHERE id = $1 FOR UPDATE`, oid).
			Scan(&fare, &left); err != nil || left < paxCount {
			httpx.Error(w, http.StatusConflict, "offer_unavailable", "Selected flight offer has insufficient seats")
			return
		}
		_, _ = tx.Exec(r.Context(), `UPDATE flight_offers SET seats_left = seats_left - $1 WHERE id = $2`, paxCount, oid)
		baseTotal += fare * int64(paxCount)
	}

	var addonsTotal int64
	for _, p := range req.Passengers {
		if p.ExtraBaggageKg > 0 {
			addonsTotal += int64(p.ExtraBaggageKg) * 15000
		}
		if p.MealPref != "" && p.MealPref != "standard" {
			addonsTotal += 65000
		}
	}
	total := baseTotal + addonsTotal

	raw := make([]byte, 3)
	_, _ = rand.Read(raw)
	pnr := "SIM" + strings.ToUpper(hex.EncodeToString(raw))

	bid := uuid.NewString()
	if _, err := h.pay.ChargeTx(r.Context(), tx, providers.ChargeRequest{
		UserID: u.UserID, IdempotencyKey: "flight:" + req.IdempotencyKey, ServiceType: "flight",
		ReferenceID: bid, Method: req.PaymentMethod, AmountMinor: total, Currency: "BDT", Description: "Andiamo Simulated Flight " + pnr,
	}); err != nil {
		httpx.Error(w, http.StatusPaymentRequired, "payment_failed", err.Error())
		return
	}

	offersJSON, _ := json.Marshal(req.OfferIDs)
	addonsJSON, _ := json.Marshal(map[string]any{"addons_minor": addonsTotal})
	if _, err := tx.Exec(r.Context(), `
		INSERT INTO bookings (id, user_id, pnr, trip_type, status, offer_ids_json, total_minor, currency, addons_json, is_simulated)
		VALUES ($1,$2,$3,$4,'ticketed',$5,$6,'BDT',$7,true)`,
		bid, u.UserID, pnr, req.TripType, offersJSON, total, addonsJSON,
	); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to create booking")
		return
	}

	for _, p := range req.Passengers {
		dob := p.DOB
		if dob == "" {
			dob = "1995-01-01"
		}
		_, _ = tx.Exec(r.Context(), `
			INSERT INTO passengers (booking_id, full_name, dob, passport_last4, nationality, seat_no, meal_pref, extra_baggage_kg)
			VALUES ($1,$2,$3::date,$4,$5,$6,$7,$8)`,
			bid, p.FullName, dob, p.PassportLast4, p.Nationality, p.SeatNo, p.MealPref, p.ExtraBaggageKg,
		)
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Commit failed")
		return
	}

	h.notify.Notify(r.Context(), u.UserID, "Simulated E-Ticket Issued", fmt.Sprintf("PNR %s generated (demo only, not valid for real travel).", pnr), "flight")
	httpx.JSON(w, http.StatusCreated, map[string]any{
		"id": bid, "pnr": pnr, "status": "ticketed", "total_minor": total, "is_simulated": true,
		"disclaimer": "SIMULATED FLIGHT BOOKING — NOT A REAL AIRLINE TICKET OR TRAVEL DOCUMENT",
	})
}

func (h *Handler) GetBooking(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	pnr := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "pnr")))
	var bid, uid, tripType, status, cur string
	var total, refund int64
	var offersRaw []byte
	var sim bool
	var ca time.Time
	err := h.pool.QueryRow(r.Context(), `
		SELECT id::text, user_id::text, trip_type, status, offer_ids_json, total_minor, currency, is_simulated, refund_minor, created_at
		FROM bookings WHERE pnr = $1`, pnr,
	).Scan(&bid, &uid, &tripType, &status, &offersRaw, &total, &cur, &sim, &refund, &ca)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Booking PNR not found")
		return
	}
	if uid != u.UserID && !auth.HasRole(u.Roles, "admin") {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Access denied")
		return
	}
	pRows, _ := h.pool.Query(r.Context(), `SELECT full_name, passport_last4, nationality, seat_no, meal_pref, extra_baggage_kg FROM passengers WHERE booking_id = $1`, bid)
	defer pRows.Close()
	pax := make([]map[string]any, 0)
	for pRows.Next() {
		var fn, p4, nat, sn, mp string
		var bg int
		if pRows.Scan(&fn, &p4, &nat, &sn, &mp, &bg) == nil {
			pax = append(pax, map[string]any{
				"full_name": fn, "passport_last4": p4, "nationality": nat,
				"seat_no": sn, "meal_pref": mp, "extra_baggage_kg": bg,
			})
		}
	}
	var offerIDs []string
	_ = json.Unmarshal(offersRaw, &offerIDs)
	httpx.JSON(w, http.StatusOK, map[string]any{
		"id": bid, "pnr": pnr, "trip_type": tripType, "status": status,
		"offer_ids": offerIDs, "total_minor": total, "currency": cur, "refund_minor": refund,
		"is_simulated": sim, "created_at": ca, "passengers": pax,
		"disclaimer": "SIMULATED E-TICKET — NOT VALID FOR REAL AIR TRAVEL",
	})
}

func (h *Handler) ChangeBooking(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	pnr := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "pnr")))
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "DB error")
		return
	}
	defer tx.Rollback(r.Context())

	var bid, uid, status, cur string
	if err := tx.QueryRow(r.Context(), `SELECT id::text, user_id::text, status, currency FROM bookings WHERE pnr = $1 FOR UPDATE`, pnr).
		Scan(&bid, &uid, &status, &cur); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "PNR not found")
		return
	}
	if uid != u.UserID && !auth.HasRole(u.Roles, "admin") {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Access denied")
		return
	}
	if status != "ticketed" && status != "confirmed" {
		httpx.Error(w, http.StatusConflict, "invalid_transition", "Booking cannot be changed")
		return
	}
	changeFee := int64(150000)
	if _, err := h.pay.ChargeTx(r.Context(), tx, providers.ChargeRequest{
		UserID: uid, IdempotencyKey: "flt_chg:" + bid + ":" + time.Now().Format("150405"),
		ServiceType: "flight_change", ReferenceID: bid, Method: "wallet", AmountMinor: changeFee, Currency: cur, Description: "Simulated Flight Change Fee",
	}); err != nil {
		httpx.Error(w, http.StatusPaymentRequired, "payment_failed", err.Error())
		return
	}
	_, _ = tx.Exec(r.Context(), `UPDATE bookings SET status = 'changed', updated_at = now() WHERE id = $1`, bid)
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "commit_failed", "Could not confirm the transaction. Check your history before retrying.")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"pnr": pnr, "status": "changed", "change_fee_minor": changeFee})
}

func (h *Handler) CancelBooking(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	pnr := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "pnr")))
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "DB error")
		return
	}
	defer tx.Rollback(r.Context())

	var bid, uid, status, cur string
	var total int64
	if err := tx.QueryRow(r.Context(), `SELECT id::text, user_id::text, status, currency, total_minor FROM bookings WHERE pnr = $1 FOR UPDATE`, pnr).
		Scan(&bid, &uid, &status, &cur, &total); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "PNR not found")
		return
	}
	if uid != u.UserID && !auth.HasRole(u.Roles, "admin") {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Access denied")
		return
	}
	if status == "cancelled" {
		httpx.Error(w, http.StatusConflict, "already_cancelled", "Booking already cancelled")
		return
	}
	cancelFee := int64(200000)
	refund := total - cancelFee
	if refund < 0 {
		refund = 0
	}
	if err := h.pay.RefundTx(r.Context(), tx, uid, "flt_cancel:"+bid, "flight", bid, refund, cur, "Simulated flight cancellation refund"); err != nil {
		httpx.Error(w, 500, "refund_failed", "Refund failed. No changes were saved.")
		return
	}
	_, _ = tx.Exec(r.Context(), `UPDATE bookings SET status = 'cancelled', refund_minor = $1, updated_at = now() WHERE id = $2`, refund, bid)
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "commit_failed", "Could not confirm the transaction. Check your history before retrying.")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"pnr": pnr, "status": "cancelled", "cancel_fee_minor": cancelFee, "refund_minor": refund})
}
