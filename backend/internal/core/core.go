package core

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/andiamo/backend/internal/auth"
	"github.com/andiamo/backend/internal/config"
	"github.com/andiamo/backend/internal/httpx"
	"github.com/andiamo/backend/internal/providers"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	pool   *pgxpool.Pool
	cfg    config.Config
	pay    providers.PaymentProvider
	notify providers.NotificationProvider
	maps   providers.FullMapsProvider
}

func NewHandler(pool *pgxpool.Pool, cfg config.Config, pay providers.PaymentProvider, notify providers.NotificationProvider, maps ...providers.FullMapsProvider) *Handler {
	var m providers.FullMapsProvider
	if len(maps) > 0 {
		m = maps[0]
	}
	return &Handler{pool: pool, cfg: cfg, pay: pay, notify: notify, maps: m}
}

func (h *Handler) MapsDiagnostics(w http.ResponseWriter, r *http.Request) {
	if h.maps == nil {
		httpx.JSON(w, http.StatusOK, map[string]any{"active_provider": "local", "google_configured": false})
		return
	}
	httpx.JSON(w, http.StatusOK, h.maps.Diagnostics())
}

func (h *Handler) MapsAutocomplete(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	city := r.URL.Query().Get("city")
	sess := r.URL.Query().Get("session_token")
	if h.maps == nil {
		httpx.JSON(w, http.StatusOK, map[string]any{"provider": "local_seeded", "suggestions": []any{}})
		return
	}
	items, prov := h.maps.Autocomplete(r.Context(), q, city, sess)
	httpx.JSON(w, http.StatusOK, map[string]any{"provider": prov, "suggestions": items})
}

func (h *Handler) MapsPlaceDetails(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	sess := r.URL.Query().Get("session_token")
	if h.maps == nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Maps provider unavailable")
		return
	}
	place, err := h.maps.PlaceDetails(r.Context(), id, sess)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, place)
}

func (h *Handler) Cities(w http.ResponseWriter, r *http.Request) {
	rows, err := h.pool.Query(r.Context(), `SELECT id::text, code, name, country, currency, center_lat, center_lng, timezone FROM cities ORDER BY name`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load cities")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, code, name, country, cur, tz string
		var lat, lng float64
		if rows.Scan(&id, &code, &name, &country, &cur, &lat, &lng, &tz) == nil {
			out = append(out, map[string]any{
				"id": id, "code": code, "name": name, "country": country,
				"currency": cur, "center_lat": lat, "center_lng": lng, "timezone": tz,
			})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) Places(w http.ResponseWriter, r *http.Request) {
	cityID := r.URL.Query().Get("city_id")
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	rows, err := h.pool.Query(r.Context(),
		`SELECT p.id::text, p.city_id::text, c.code, p.name, p.category, p.address, p.lat, p.lng
		 FROM places p JOIN cities c ON c.id = p.city_id
		 WHERE ($1 = '' OR p.city_id::text = $1 OR c.code = $1)
		   AND ($2 = '' OR p.name ILIKE '%'||$2||'%' OR p.address ILIKE '%'||$2||'%')
		 ORDER BY p.name LIMIT 100`,
		cityID, q,
	)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load places")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, cid, ccode, name, cat, addr string
		var lat, lng float64
		if rows.Scan(&id, &cid, &ccode, &name, &cat, &addr, &lat, &lng) == nil {
			out = append(out, map[string]any{
				"id": id, "city_id": cid, "city_code": ccode, "name": name,
				"category": cat, "address": addr, "lat": lat, "lng": lng,
			})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) ExchangeRates(w http.ResponseWriter, r *http.Request) {
	rows, err := h.pool.Query(r.Context(), `SELECT base_currency, target_currency, rate_numeric::float8, is_demo, updated_at FROM exchange_rates ORDER BY base_currency, target_currency`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load rates")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var b, t string
		var rate float64
		var isDemo bool
		var upd time.Time
		if rows.Scan(&b, &t, &rate, &isDemo, &upd) == nil {
			out = append(out, map[string]any{
				"base_currency": b, "target_currency": t, "rate": rate,
				"is_demo": isDemo, "updated_at": upd, "label": "Demo rates (not live FX)",
			})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) SavedPlaces(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	rows, err := h.pool.Query(r.Context(), `SELECT id::text, label, address, lat, lng, created_at FROM saved_places WHERE user_id = $1 ORDER BY created_at DESC`, u.UserID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load saved places")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, label, addr string
		var lat, lng float64
		var ca time.Time
		if rows.Scan(&id, &label, &addr, &lat, &lng, &ca) == nil {
			out = append(out, map[string]any{"id": id, "label": label, "address": addr, "lat": lat, "lng": lng, "created_at": ca})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) CreateSavedPlace(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	var req struct {
		Label   string  `json:"label"`
		Address string  `json:"address"`
		Lat     float64 `json:"lat"`
		Lng     float64 `json:"lng"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || strings.TrimSpace(req.Label) == "" || strings.TrimSpace(req.Address) == "" {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Label and address are required")
		return
	}
	id := uuid.NewString()
	_, err := h.pool.Exec(r.Context(),
		`INSERT INTO saved_places (id, user_id, label, address, lat, lng) VALUES ($1,$2,$3,$4,$5,$6)`,
		id, u.UserID, strings.TrimSpace(req.Label), strings.TrimSpace(req.Address), req.Lat, req.Lng,
	)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to save place")
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"id": id, "label": req.Label, "address": req.Address, "lat": req.Lat, "lng": req.Lng})
}

func (h *Handler) DeleteSavedPlace(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	id := chi.URLParam(r, "id")
	res, err := h.pool.Exec(r.Context(), `DELETE FROM saved_places WHERE id = $1 AND user_id = $2`, id, u.UserID)
	if err != nil || res.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, "not_found", "Saved place not found")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (h *Handler) Wallet(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	var bal int64
	var cur string
	if err := h.pool.QueryRow(r.Context(), `SELECT wallet_balance_minor, preferred_currency FROM users WHERE id = $1`, u.UserID).Scan(&bal, &cur); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Wallet not found")
		return
	}
	rows, err := h.pool.Query(r.Context(),
		`SELECT id::text, entry_type, amount_minor, balance_after_minor, currency, reference_type, description, created_at
		 FROM wallet_ledger WHERE user_id = $1 ORDER BY created_at DESC LIMIT 50`, u.UserID,
	)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load ledger")
		return
	}
	defer rows.Close()
	ledger := make([]map[string]any, 0)
	for rows.Next() {
		var id, et, lcur, rtype, desc string
		var amt, balAfter int64
		var ca time.Time
		if rows.Scan(&id, &et, &amt, &balAfter, &lcur, &rtype, &desc, &ca) == nil {
			ledger = append(ledger, map[string]any{
				"id": id, "entry_type": et, "amount_minor": amt, "balance_after_minor": balAfter,
				"currency": lcur, "reference_type": rtype, "description": desc, "created_at": ca,
			})
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"balance_minor": bal,
		"currency":      cur,
		"is_simulated":  true,
		"ledger":        ledger,
	})
}

func (h *Handler) WalletTopup(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	var req struct {
		AmountMinor    int64  `json:"amount_minor"`
		IdempotencyKey string `json:"idempotency_key"`
		Method         string `json:"method"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.AmountMinor <= 0 || req.AmountMinor > 50000000 {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Amount must be between 1 and 50,000,000 minor units")
		return
	}
	if req.IdempotencyKey == "" {
		req.IdempotencyKey = uuid.NewString()
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Transaction error")
		return
	}
	defer tx.Rollback(r.Context())

	var existingBal int64
	if err := tx.QueryRow(r.Context(), `SELECT balance_after_minor FROM wallet_ledger WHERE idempotency_key = $1`, "topup:"+req.IdempotencyKey).Scan(&existingBal); err == nil {
		httpx.JSON(w, http.StatusOK, map[string]any{"balance_minor": existingBal, "idempotent_replay": true})
		return
	}

	var bal int64
	if err := tx.QueryRow(r.Context(), `SELECT wallet_balance_minor FROM users WHERE id = $1 FOR UPDATE`, u.UserID).Scan(&bal); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "User not found")
		return
	}
	newBal := bal + req.AmountMinor
	if _, err := tx.Exec(r.Context(), `UPDATE users SET wallet_balance_minor = $1, updated_at = now() WHERE id = $2`, newBal, u.UserID); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to update balance")
		return
	}
	if _, err := tx.Exec(r.Context(),
		`INSERT INTO wallet_ledger (user_id, idempotency_key, entry_type, amount_minor, balance_after_minor, currency, reference_type, description)
		 VALUES ($1,$2,'topup',$3,$4,'BDT','wallet_topup','Simulated card top-up')`,
		u.UserID, "topup:"+req.IdempotencyKey, req.AmountMinor, newBal,
	); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to record ledger")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Commit failed")
		return
	}
	h.notify.Notify(r.Context(), u.UserID, "Wallet Top-Up Complete", fmt.Sprintf("Added %d minor units (simulated).", req.AmountMinor), "wallet")
	httpx.JSON(w, http.StatusOK, map[string]any{"balance_minor": newBal, "is_simulated": true})
}

func (h *Handler) ValidateCoupon(w http.ResponseWriter, r *http.Request) {
	code := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("code")))
	service := strings.TrimSpace(r.URL.Query().Get("service"))
	if code == "" {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Coupon code is required")
		return
	}
	var scope, dtype string
	var dval, minOrder, maxDisc int64
	var limit, used int
	var exp time.Time
	var active bool
	err := h.pool.QueryRow(r.Context(),
		`SELECT service_scope, discount_type, discount_value, min_order_minor, max_discount_minor, usage_limit, used_count, expires_at, is_active
		 FROM coupons WHERE code = $1`, code,
	).Scan(&scope, &dtype, &dval, &minOrder, &maxDisc, &limit, &used, &exp, &active)
	if err != nil || !active || time.Now().UTC().After(exp) || used >= limit || (scope != "all" && service != "" && scope != service) {
		httpx.Error(w, http.StatusNotFound, "coupon_invalid", "Coupon is invalid, expired, or not applicable")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"code": code, "service_scope": scope, "discount_type": dtype,
		"discount_value": dval, "min_order_minor": minOrder, "max_discount_minor": maxDisc,
	})
}

func (h *Handler) Notifications(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	rows, err := h.pool.Query(r.Context(),
		`SELECT id::text, title, body, category, is_read, created_at FROM notifications WHERE user_id = $1 ORDER BY created_at DESC LIMIT 50`, u.UserID,
	)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load notifications")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, title, body, cat string
		var read bool
		var ca time.Time
		if rows.Scan(&id, &title, &body, &cat, &read, &ca) == nil {
			out = append(out, map[string]any{"id": id, "title": title, "body": body, "category": cat, "is_read": read, "created_at": ca})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) MarkNotificationsRead(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	_, _ = h.pool.Exec(r.Context(), `UPDATE notifications SET is_read = true WHERE user_id = $1`, u.UserID)
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) History(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	rows, err := h.pool.Query(r.Context(), `
		SELECT 'ride' AS service, id::text, service_type || ' · ' || pickup_address || ' → ' || dropoff_address AS title, status, total_minor, currency, created_at FROM rides WHERE customer_id = $1
		UNION ALL
		SELECT 'food' AS service, o.id::text, r.name AS title, o.status, o.total_minor, o.currency, o.created_at FROM orders o JOIN restaurants r ON r.id = o.restaurant_id WHERE o.customer_id = $1
		UNION ALL
		SELECT 'parcel' AS service, id::text, tracking_code || ' · ' || recipient_name AS title, status, price_minor, currency, created_at FROM parcels WHERE sender_id = $1
		UNION ALL
		SELECT 'rental' AS service, rn.id::text, rc.make || ' ' || rc.model AS title, rn.status, rn.total_minor, rn.currency, rn.created_at FROM rentals rn JOIN rental_cars rc ON rc.id = rn.car_id WHERE rn.customer_id = $1
		UNION ALL
		SELECT 'intercity' AS service, t.id::text, rt.origin_label || ' → ' || rt.dest_label AS title, t.status, t.fare_minor, t.currency, t.created_at FROM tickets t JOIN schedules sc ON sc.id = t.schedule_id JOIN routes rt ON rt.id = sc.route_id WHERE t.customer_id = $1
		UNION ALL
		SELECT 'flight' AS service, id::text, 'PNR ' || pnr || ' (' || trip_type || ')' AS title, status, total_minor, currency, created_at FROM bookings WHERE user_id = $1
		ORDER BY created_at DESC LIMIT 60
	`, u.UserID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load history")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var svc, id, title, status, cur string
		var total int64
		var ca time.Time
		if rows.Scan(&svc, &id, &title, &status, &total, &cur, &ca) == nil {
			out = append(out, map[string]any{
				"service": svc, "id": id, "title": title, "status": status,
				"total_minor": total, "currency": cur, "created_at": ca,
			})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) SupportTickets(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	rows, err := h.pool.Query(r.Context(),
		`SELECT id::text, service_type, subject, status, created_at, updated_at FROM support_tickets WHERE user_id = $1 ORDER BY updated_at DESC`, u.UserID,
	)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load tickets")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, svc, subj, status string
		var ca, ua time.Time
		if rows.Scan(&id, &svc, &subj, &status, &ca, &ua) == nil {
			out = append(out, map[string]any{"id": id, "service_type": svc, "subject": subj, "status": status, "created_at": ca, "updated_at": ua})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) CreateSupportTicket(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	var req struct {
		ServiceType string `json:"service_type"`
		Subject     string `json:"subject"`
		Message     string `json:"message"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || strings.TrimSpace(req.Subject) == "" || strings.TrimSpace(req.Message) == "" {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Subject and message are required")
		return
	}
	if req.ServiceType == "" {
		req.ServiceType = "general"
	}
	tid := uuid.NewString()
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "DB error")
		return
	}
	defer tx.Rollback(r.Context())
	if _, err := tx.Exec(r.Context(),
		`INSERT INTO support_tickets (id, user_id, service_type, subject, status) VALUES ($1,$2,$3,$4,'open')`,
		tid, u.UserID, req.ServiceType, strings.TrimSpace(req.Subject),
	); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to create ticket")
		return
	}
	_, _ = tx.Exec(r.Context(), `INSERT INTO support_messages (ticket_id, sender_id, message) VALUES ($1,$2,$3)`, tid, u.UserID, strings.TrimSpace(req.Message))
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "commit_failed", "Could not confirm the transaction. Check your history before retrying.")
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"id": tid, "subject": req.Subject, "status": "open"})
}

func (h *Handler) SupportMessages(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	tid := chi.URLParam(r, "id")
	var ownerID string
	if err := h.pool.QueryRow(r.Context(), `SELECT user_id::text FROM support_tickets WHERE id = $1`, tid).Scan(&ownerID); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Ticket not found")
		return
	}
	if ownerID != u.UserID && !auth.HasRole(u.Roles, "admin") {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Access denied")
		return
	}
	rows, err := h.pool.Query(r.Context(),
		`SELECT m.id::text, m.sender_id::text, u.full_name, m.message, m.created_at
		 FROM support_messages m JOIN users u ON u.id = m.sender_id WHERE m.ticket_id = $1 ORDER BY m.created_at ASC`, tid,
	)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load messages")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, sid, sname, msg string
		var ca time.Time
		if rows.Scan(&id, &sid, &sname, &msg, &ca) == nil {
			out = append(out, map[string]any{"id": id, "sender_id": sid, "sender_name": sname, "message": msg, "created_at": ca})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) AddSupportMessage(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	tid := chi.URLParam(r, "id")
	var ownerID string
	if err := h.pool.QueryRow(r.Context(), `SELECT user_id::text FROM support_tickets WHERE id = $1`, tid).Scan(&ownerID); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Ticket not found")
		return
	}
	if ownerID != u.UserID && !auth.HasRole(u.Roles, "admin") {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Access denied")
		return
	}
	var req struct {
		Message string `json:"message"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || strings.TrimSpace(req.Message) == "" {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Message is required")
		return
	}
	_, _ = h.pool.Exec(r.Context(), `INSERT INTO support_messages (ticket_id, sender_id, message) VALUES ($1,$2,$3)`, tid, u.UserID, strings.TrimSpace(req.Message))
	_, _ = h.pool.Exec(r.Context(), `UPDATE support_tickets SET updated_at = now() WHERE id = $1`, tid)
	httpx.JSON(w, http.StatusCreated, map[string]any{"sent": true})
}

func (h *Handler) UploadDocument(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, h.cfg.MaxUploadBytes)
	if err := r.ParseMultipartForm(h.cfg.MaxUploadBytes); err != nil {
		httpx.Error(w, http.StatusBadRequest, "upload_too_large", "File exceeds 5MB limit")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "missing_file", "file field is required")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, h.cfg.MaxUploadBytes+1))
	if err != nil || int64(len(data)) > h.cfg.MaxUploadBytes {
		httpx.Error(w, http.StatusBadRequest, "upload_too_large", "File exceeds size limit")
		return
	}
	mimeType := http.DetectContentType(data)
	allowed := map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true, "application/pdf": true}
	if !allowed[mimeType] {
		httpx.Error(w, http.StatusBadRequest, "invalid_file_type", "Only JPEG, PNG, WEBP, and PDF files are allowed")
		return
	}

	_ = os.MkdirAll(h.cfg.UploadDir, 0750)
	docID := uuid.NewString()
	key := docID + filepath.Ext(filepath.Base(hdr.Filename))
	if err := os.WriteFile(filepath.Join(h.cfg.UploadDir, key), data, 0640); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "storage_error", "Failed to store document")
		return
	}

	entityType := r.FormValue("entity_type")
	if entityType == "" {
		entityType = "user"
	}
	entityID := r.FormValue("entity_id")
	if _, err := uuid.Parse(entityID); err != nil {
		entityID = u.UserID
	}
	docType := r.FormValue("doc_type")
	if docType == "" {
		docType = "identity"
	}

	_, err = h.pool.Exec(r.Context(),
		`INSERT INTO documents (id, owner_user_id, entity_type, entity_id, doc_type, file_name, mime_type, size_bytes, storage_key, status)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'pending')`,
		docID, u.UserID, entityType, entityID, docType, filepath.Base(hdr.Filename), mimeType, len(data), key,
	)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to record document")
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{
		"id": docID, "file_name": filepath.Base(hdr.Filename), "mime_type": mimeType, "status": "pending",
	})
}

func (h *Handler) GetDocument(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	docID := chi.URLParam(r, "id")
	var ownerID, key, mimeType, fileName string
	err := h.pool.QueryRow(r.Context(), `SELECT owner_user_id::text, storage_key, mime_type, file_name FROM documents WHERE id = $1`, docID).
		Scan(&ownerID, &key, &mimeType, &fileName)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Document not found")
		return
	}
	if ownerID != u.UserID && !auth.HasRole(u.Roles, "admin") {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Access denied")
		return
	}
	httpx.Audit(r.Context(), h.pool, &u.UserID, "document_view", "document", docID, map[string]any{"file": fileName}, httpx.ClientIP(r))
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", fileName))
	http.ServeFile(w, r, filepath.Join(h.cfg.UploadDir, key))
}
