package partner

import (
	"net/http"
	"time"

	"github.com/andiamo/backend/internal/auth"
	"github.com/andiamo/backend/internal/httpx"
	"github.com/andiamo/backend/internal/ws"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	pool *pgxpool.Pool
	hub  *ws.Hub
}

func NewHandler(pool *pgxpool.Pool, hub *ws.Hub) *Handler {
	return &Handler{pool: pool, hub: hub}
}

func (h *Handler) RestaurantOverview(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	rows, _ := h.pool.Query(r.Context(), `
		SELECT o.id::text, r.name, o.status, o.delivery_address, o.total_minor, o.currency, o.created_at
		FROM orders o JOIN restaurants r ON r.id = o.restaurant_id
		WHERE r.partner_user_id = $1 ORDER BY o.created_at DESC LIMIT 50`, u.UserID)
	defer rows.Close()
	orders := make([]map[string]any, 0)
	for rows.Next() {
		var id, rn, st, addr, cur string
		var tot int64
		var ca time.Time
		if rows.Scan(&id, &rn, &st, &addr, &tot, &cur, &ca) == nil {
			orders = append(orders, map[string]any{
				"id": id, "restaurant_name": rn, "status": st, "delivery_address": addr,
				"total_minor": tot, "currency": cur, "created_at": ca,
			})
		}
	}

	mRows, _ := h.pool.Query(r.Context(), `
		SELECT m.id::text, m.restaurant_id::text, r.name, m.category, m.name, m.price_minor, m.is_available
		FROM menu_items m JOIN restaurants r ON r.id = m.restaurant_id
		WHERE r.partner_user_id = $1 ORDER BY r.name, m.category, m.name LIMIT 60`, u.UserID)
	defer mRows.Close()
	menu := make([]map[string]any, 0)
	for mRows.Next() {
		var id, rid, rn, cat, nm string
		var p int64
		var av bool
		if mRows.Scan(&id, &rid, &rn, &cat, &nm, &p, &av) == nil {
			menu = append(menu, map[string]any{
				"id": id, "restaurant_id": rid, "restaurant_name": rn, "category": cat,
				"name": nm, "price_minor": p, "is_available": av,
			})
		}
	}
	locations, err := h.pool.Query(r.Context(), `SELECT name,address,lat,lng FROM restaurants WHERE partner_user_id=$1 ORDER BY name`, u.UserID)
	if err != nil {
		httpx.Error(w, 500, "db_error", "Locations unavailable")
		return
	}
	defer locations.Close()
	branches := make([]map[string]any, 0)
	for locations.Next() {
		var name, address string
		var lat, lng float64
		if locations.Scan(&name, &address, &lat, &lng) == nil {
			branches = append(branches, map[string]any{"name": name, "address": address, "lat": lat, "lng": lng})
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"orders": orders, "menu": menu, "branches": branches})
}

func (h *Handler) UpdateOrderStatus(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	id := chi.URLParam(r, "id")
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "Invalid request body")
		return
	}
	allowed := map[string]string{"accepted": "placed", "preparing": "accepted", "ready": "preparing"}
	prev, ok := allowed[req.Status]
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "invalid_status", "Partner can transition to accepted, preparing, or ready")
		return
	}
	res, err := h.pool.Exec(r.Context(), `
		UPDATE orders o SET status = $1, updated_at = now()
		FROM restaurants r
		WHERE o.id = $2 AND o.restaurant_id = r.id AND r.partner_user_id = $3 AND o.status = $4`,
		req.Status, id, u.UserID, prev,
	)
	if err != nil || res.RowsAffected() == 0 {
		httpx.Error(w, http.StatusConflict, "invalid_transition", "Order not found, not yours, or invalid status transition")
		return
	}
	h.hub.BroadcastRoom("order:"+id, map[string]any{"type": "order_status", "order_id": id, "status": req.Status})
	if req.Status == "ready" {
		h.hub.BroadcastRoom("driver:dispatch", map[string]any{"type": "order_ready", "order_id": id})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"status": req.Status})
}

func (h *Handler) AddMenuItem(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	var req struct {
		RestaurantID string `json:"restaurant_id"`
		Category     string `json:"category"`
		Name         string `json:"name"`
		Description  string `json:"description"`
		PriceMinor   int64  `json:"price_minor"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Name == "" || req.PriceMinor <= 0 {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Name and positive price_minor are required")
		return
	}
	if req.RestaurantID == "" {
		_ = h.pool.QueryRow(r.Context(), `SELECT id::text FROM restaurants WHERE partner_user_id = $1 LIMIT 1`, u.UserID).Scan(&req.RestaurantID)
	}
	// Verify tenant ownership
	var owner string
	if err := h.pool.QueryRow(r.Context(), `SELECT partner_user_id::text FROM restaurants WHERE id = $1`, req.RestaurantID).Scan(&owner); err != nil || owner != u.UserID {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Restaurant does not belong to you")
		return
	}
	id := uuid.NewString()
	_, err := h.pool.Exec(r.Context(),
		`INSERT INTO menu_items (id, restaurant_id, category, name, description, price_minor) VALUES ($1,$2,$3,$4,$5,$6)`,
		id, req.RestaurantID, req.Category, req.Name, req.Description, req.PriceMinor,
	)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to add menu item")
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"id": id, "name": req.Name})
}

func (h *Handler) ToggleMenuItem(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	id := chi.URLParam(r, "id")
	res, err := h.pool.Exec(r.Context(), `
		UPDATE menu_items m SET is_available = NOT m.is_available
		FROM restaurants r WHERE m.id = $1 AND m.restaurant_id = r.id AND r.partner_user_id = $2`, id, u.UserID)
	if err != nil || res.RowsAffected() == 0 {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Menu item not found or not yours")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"toggled": true})
}

func (h *Handler) RentalOverview(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	cRows, _ := h.pool.Query(r.Context(), `
		SELECT id::text, make, model, year, category, transmission, daily_rate_minor, is_available
		FROM rental_cars WHERE partner_user_id = $1 ORDER BY make, model`, u.UserID)
	defer cRows.Close()
	cars := make([]map[string]any, 0)
	for cRows.Next() {
		var id, mk, md, cat, tr string
		var yr int
		var rate int64
		var av bool
		if cRows.Scan(&id, &mk, &md, &yr, &cat, &tr, &rate, &av) == nil {
			cars = append(cars, map[string]any{
				"id": id, "make": mk, "model": md, "year": yr, "category": cat,
				"transmission": tr, "daily_rate_minor": rate, "is_available": av,
			})
		}
	}

	bRows, _ := h.pool.Query(r.Context(), `
		SELECT rn.id::text, rc.make || ' ' || rc.model, rn.status, rn.start_date::text, rn.end_date::text, rn.total_minor
		FROM rentals rn JOIN rental_cars rc ON rc.id = rn.car_id
		WHERE rc.partner_user_id = $1 ORDER BY rn.created_at DESC LIMIT 40`, u.UserID)
	defer bRows.Close()
	bookings := make([]map[string]any, 0)
	for bRows.Next() {
		var id, car, st, sd, ed string
		var tot int64
		if bRows.Scan(&id, &car, &st, &sd, &ed, &tot) == nil {
			bookings = append(bookings, map[string]any{
				"id": id, "car": car, "status": st, "start_date": sd, "end_date": ed, "total_minor": tot,
			})
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"cars": cars, "bookings": bookings})
}
