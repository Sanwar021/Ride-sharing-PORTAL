package food

import (
	"encoding/json"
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
	pay    providers.PaymentProvider
	notify providers.NotificationProvider
	hub    *ws.Hub
}

func NewHandler(pool *pgxpool.Pool, pay providers.PaymentProvider, notify providers.NotificationProvider, hub *ws.Hub) *Handler {
	return &Handler{pool: pool, pay: pay, notify: notify, hub: hub}
}

func (h *Handler) Restaurants(w http.ResponseWriter, r *http.Request) {
	cityID := r.URL.Query().Get("city_id")
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	rows, err := h.pool.Query(r.Context(), `
		SELECT r.id::text, c.code, r.name, r.cuisine, r.address, r.lat, r.lng, r.rating_avg::float8, r.prep_time_min, r.delivery_fee_minor, r.is_open
		FROM restaurants r JOIN cities c ON c.id = r.city_id
		WHERE ($1 = '' OR r.city_id::text = $1 OR c.code = $1)
		  AND ($2 = '' OR r.name ILIKE '%'||$2||'%' OR r.cuisine ILIKE '%'||$2||'%')
		ORDER BY r.rating_avg DESC, r.name ASC`, cityID, q)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load restaurants")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, ccode, name, cuisine, addr string
		var lat, lng, rating float64
		var prep int
		var fee int64
		var open bool
		if rows.Scan(&id, &ccode, &name, &cuisine, &addr, &lat, &lng, &rating, &prep, &fee, &open) == nil {
			out = append(out, map[string]any{
				"id": id, "city_code": ccode, "name": name, "cuisine": cuisine, "address": addr,
				"lat": lat, "lng": lng, "rating_avg": rating, "prep_time_min": prep,
				"delivery_fee_minor": fee, "is_open": open,
			})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) Menu(w http.ResponseWriter, r *http.Request) {
	rid := chi.URLParam(r, "id")
	rows, err := h.pool.Query(r.Context(), `
		SELECT id::text, category, name, description, price_minor, options_json, is_available
		FROM menu_items WHERE restaurant_id = $1 ORDER BY category, name`, rid)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to load menu")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, cat, name, desc string
		var price int64
		var optsRaw []byte
		var avail bool
		if rows.Scan(&id, &cat, &name, &desc, &price, &optsRaw, &avail) == nil {
			var opts any
			_ = json.Unmarshal(optsRaw, &opts)
			out = append(out, map[string]any{
				"id": id, "category": cat, "name": name, "description": desc,
				"price_minor": price, "options": opts, "is_available": avail,
			})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	var req struct {
		RestaurantID    string  `json:"restaurant_id"`
		DeliveryAddress string  `json:"delivery_address"`
		DeliveryLat     float64 `json:"delivery_lat"`
		DeliveryLng     float64 `json:"delivery_lng"`
		PaymentMethod   string  `json:"payment_method"`
		Notes           string  `json:"notes"`
		IdempotencyKey  string  `json:"idempotency_key"`
		Items           []struct {
			MenuItemID string `json:"menu_item_id"`
			Quantity   int    `json:"quantity"`
		} `json:"items"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.RestaurantID == "" || req.DeliveryAddress == "" || len(req.Items) == 0 {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Restaurant, delivery address, and at least 1 item are required")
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

	var delivFee int64
	var isOpen bool
	var partnerUserID string
	if err := tx.QueryRow(r.Context(), `SELECT delivery_fee_minor, is_open, partner_user_id::text FROM restaurants WHERE id = $1`, req.RestaurantID).
		Scan(&delivFee, &isOpen, &partnerUserID); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Restaurant not found")
		return
	}
	if !isOpen {
		httpx.Error(w, http.StatusConflict, "restaurant_closed", "Restaurant is currently closed")
		return
	}

	var subtotal int64
	type itemSnap struct {
		id, name string
		qty      int
		price    int64
	}
	snaps := make([]itemSnap, 0, len(req.Items))
	for _, it := range req.Items {
		if it.Quantity <= 0 {
			httpx.Error(w, http.StatusBadRequest, "validation_error", "Quantity must be positive")
			return
		}
		var name string
		var price int64
		var avail bool
		if err := tx.QueryRow(r.Context(),
			`SELECT name, price_minor, is_available FROM menu_items WHERE id = $1 AND restaurant_id = $2`,
			it.MenuItemID, req.RestaurantID,
		).Scan(&name, &price, &avail); err != nil || !avail {
			httpx.Error(w, http.StatusBadRequest, "item_unavailable", "One or more menu items are unavailable")
			return
		}
		subtotal += price * int64(it.Quantity)
		snaps = append(snaps, itemSnap{id: it.MenuItemID, name: name, qty: it.Quantity, price: price})
	}
	tax := (subtotal * 500) / 10000
	total := subtotal + delivFee + tax

	orderID := uuid.NewString()
	payRes, err := h.pay.ChargeTx(r.Context(), tx, providers.ChargeRequest{
		UserID: u.UserID, IdempotencyKey: "order:" + req.IdempotencyKey, ServiceType: "food",
		ReferenceID: orderID, Method: req.PaymentMethod, AmountMinor: total, Currency: "BDT", Description: "Andiamo Food Order",
	})
	if err != nil {
		httpx.Error(w, http.StatusPaymentRequired, "payment_failed", err.Error())
		return
	}

	if _, err := tx.Exec(r.Context(),
		`INSERT INTO orders (id, customer_id, restaurant_id, status, delivery_address, delivery_lat, delivery_lng,
			subtotal_minor, delivery_fee_minor, tax_minor, total_minor, currency, payment_method, payment_status, notes)
		 VALUES ($1,$2,$3,'placed',$4,$5,$6,$7,$8,$9,$10,'BDT',$11,$12,$13)`,
		orderID, u.UserID, req.RestaurantID, req.DeliveryAddress, req.DeliveryLat, req.DeliveryLng,
		subtotal, delivFee, tax, total, req.PaymentMethod, payRes.Status, req.Notes,
	); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to create order")
		return
	}
	for _, sn := range snaps {
		_, _ = tx.Exec(r.Context(),
			`INSERT INTO order_items (order_id, menu_item_id, name_snapshot, quantity, unit_price_minor) VALUES ($1,$2,$3,$4,$5)`,
			orderID, sn.id, sn.name, sn.qty, sn.price,
		)
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Commit failed")
		return
	}

	h.notify.Notify(r.Context(), partnerUserID, "New Food Order", "A new order has been placed for your kitchen.", "food")
	h.hub.BroadcastRoom("order:"+orderID, map[string]any{"type": "order_status", "order_id": orderID, "status": "placed"})
	httpx.JSON(w, http.StatusCreated, map[string]any{
		"id": orderID, "status": "placed", "total_minor": total, "payment_status": payRes.Status,
	})
}

func (h *Handler) GetOrder(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	id := chi.URLParam(r, "id")
	var custID, restID, partnerID, restName, status, addr, cur, payMethod, payStatus string
	var sub, fee, tax, total int64
	var ca time.Time
	err := h.pool.QueryRow(r.Context(), `
		SELECT o.customer_id::text, o.restaurant_id::text, r.partner_user_id::text, r.name, o.status,
		       o.delivery_address, o.subtotal_minor, o.delivery_fee_minor, o.tax_minor, o.total_minor, o.currency, o.payment_method, o.payment_status, o.created_at
		FROM orders o JOIN restaurants r ON r.id = o.restaurant_id WHERE o.id = $1`, id,
	).Scan(&custID, &restID, &partnerID, &restName, &status, &addr, &sub, &fee, &tax, &total, &cur, &payMethod, &payStatus, &ca)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Order not found")
		return
	}
	if custID != u.UserID && partnerID != u.UserID && !auth.HasRole(u.Roles, "driver") && !auth.HasRole(u.Roles, "courier") && !auth.HasRole(u.Roles, "admin") {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Access denied")
		return
	}
	iRows, _ := h.pool.Query(r.Context(), `SELECT name_snapshot, quantity, unit_price_minor FROM order_items WHERE order_id = $1`, id)
	defer iRows.Close()
	items := make([]map[string]any, 0)
	for iRows.Next() {
		var nm string
		var q int
		var p int64
		if iRows.Scan(&nm, &q, &p) == nil {
			items = append(items, map[string]any{"name": nm, "quantity": q, "unit_price_minor": p})
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"id": id, "restaurant_id": restID, "restaurant_name": restName, "status": status,
		"delivery_address": addr, "subtotal_minor": sub, "delivery_fee_minor": fee, "tax_minor": tax,
		"total_minor": total, "currency": cur, "payment_method": payMethod, "payment_status": payStatus,
		"created_at": ca, "items": items,
	})
}

func (h *Handler) CancelOrder(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	id := chi.URLParam(r, "id")
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "DB error")
		return
	}
	defer tx.Rollback(r.Context())

	var custID, status, cur, method string
	var total int64
	if err := tx.QueryRow(r.Context(), `SELECT customer_id::text, status, currency, payment_method, total_minor FROM orders WHERE id = $1 FOR UPDATE`, id).
		Scan(&custID, &status, &cur, &method, &total); err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Order not found")
		return
	}
	if custID != u.UserID && !auth.HasRole(u.Roles, "admin") {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Access denied")
		return
	}
	if status != "placed" && status != "accepted" {
		httpx.Error(w, http.StatusConflict, "invalid_transition", "Cannot cancel order once preparation has started")
		return
	}
	if method == "wallet" || method == "card_sim" {
		if err := h.pay.RefundTx(r.Context(), tx, custID, "order_cancel:"+id, "food", id, total, cur, "Cancelled food order refund"); err != nil {
			httpx.Error(w, 500, "refund_failed", "Refund failed. No changes were saved.")
			return
		}
	}
	_, _ = tx.Exec(r.Context(), `UPDATE orders SET status = 'cancelled', updated_at = now() WHERE id = $1`, id)
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "commit_failed", "Could not confirm the transaction. Check your history before retrying.")
		return
	}
	h.hub.BroadcastRoom("order:"+id, map[string]any{"type": "order_status", "order_id": id, "status": "cancelled"})
	httpx.JSON(w, http.StatusOK, map[string]any{"status": "cancelled"})
}
