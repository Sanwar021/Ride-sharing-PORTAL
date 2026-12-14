package parcels

import (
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

func computeParcelPrice(distKm float64, sizeTier, speedTier string, weightKg float64, fragile, insured bool) int64 {
	base := int64(8000)
	if sizeTier == "medium" {
		base = 14000
	} else if sizeTier == "large" {
		base = 22000
	}
	distFee := int64(math.Round(distKm*100)) * 20
	weightFee := int64(math.Round(weightKg*1000)) * 1500 / 1000
	price := base + distFee + weightFee
	if speedTier == "express" {
		price = (price * 140) / 100
	}
	if fragile {
		price += 5000
	}
	if insured {
		price += 7500
	}
	return price
}

func (h *Handler) Estimate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PickupLat  float64 `json:"pickup_lat"`
		PickupLng  float64 `json:"pickup_lng"`
		DropoffLat float64 `json:"dropoff_lat"`
		DropoffLng float64 `json:"dropoff_lng"`
		SizeTier   string  `json:"size_tier"`
		SpeedTier  string  `json:"speed_tier"`
		WeightKg   float64 `json:"weight_kg"`
		IsFragile  bool    `json:"is_fragile"`
		IsInsured  bool    `json:"is_insured"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "Invalid request body")
		return
	}
	if req.SizeTier == "" {
		req.SizeTier = "small"
	}
	if req.SpeedTier == "" {
		req.SpeedTier = "standard"
	}
	if req.WeightKg <= 0 {
		req.WeightKg = 1
	}
	route := (providers.HaversineMapsProvider{}).Route(r.Context(), providers.LatLng{Lat: req.PickupLat, Lng: req.PickupLng}, providers.LatLng{Lat: req.DropoffLat, Lng: req.DropoffLng}, 28)
	guidance := h.maps.Route(r.Context(), providers.LatLng{Lat: req.PickupLat, Lng: req.PickupLng}, providers.LatLng{Lat: req.DropoffLat, Lng: req.DropoffLng}, 28)
	price := computeParcelPrice(route.DistanceKm, req.SizeTier, req.SpeedTier, req.WeightKg, req.IsFragile, req.IsInsured)
	httpx.JSON(w, http.StatusOK, map[string]any{
		"guidance": guidance, "distance_km": route.DistanceKm, "duration_min": route.DurationMin,
		"price_minor": price, "currency": "BDT",
	})
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	var req struct {
		PickupAddress  string  `json:"pickup_address"`
		PickupLat      float64 `json:"pickup_lat"`
		PickupLng      float64 `json:"pickup_lng"`
		DropoffAddress string  `json:"dropoff_address"`
		DropoffLat     float64 `json:"dropoff_lat"`
		DropoffLng     float64 `json:"dropoff_lng"`
		RecipientName  string  `json:"recipient_name"`
		RecipientPhone string  `json:"recipient_phone"`
		SizeTier       string  `json:"size_tier"`
		WeightKg       float64 `json:"weight_kg"`
		IsFragile      bool    `json:"is_fragile"`
		IsInsured      bool    `json:"is_insured"`
		SpeedTier      string  `json:"speed_tier"`
		PaymentMethod  string  `json:"payment_method"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.PickupAddress == "" || req.DropoffAddress == "" || req.RecipientName == "" || req.RecipientPhone == "" {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Pickup, dropoff, and recipient name/phone are required")
		return
	}
	if req.SizeTier == "" {
		req.SizeTier = "small"
	}
	if req.SpeedTier == "" {
		req.SpeedTier = "standard"
	}
	if req.WeightKg <= 0 {
		req.WeightKg = 1
	}
	if req.PaymentMethod == "" {
		req.PaymentMethod = "wallet"
	}

	route := (providers.HaversineMapsProvider{}).Route(r.Context(), providers.LatLng{Lat: req.PickupLat, Lng: req.PickupLng}, providers.LatLng{Lat: req.DropoffLat, Lng: req.DropoffLng}, 28)
	price := computeParcelPrice(route.DistanceKm, req.SizeTier, req.SpeedTier, req.WeightKg, req.IsFragile, req.IsInsured)

	raw := make([]byte, 4)
	_, _ = rand.Read(raw)
	trackCode := "AND-" + strings.ToUpper(hex.EncodeToString(raw))
	n, _ := rand.Int(rand.Reader, big.NewInt(9000))
	otp := fmt.Sprintf("%04d", n.Int64()+1000)

	pid := uuid.NewString()
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "DB error")
		return
	}
	defer tx.Rollback(r.Context())

	if _, err := h.pay.ChargeTx(r.Context(), tx, providers.ChargeRequest{
		UserID: u.UserID, IdempotencyKey: "parcel:" + pid, ServiceType: "parcel",
		ReferenceID: pid, Method: req.PaymentMethod, AmountMinor: price, Currency: "BDT", Description: "Andiamo Parcel " + trackCode,
	}); err != nil {
		httpx.Error(w, http.StatusPaymentRequired, "payment_failed", err.Error())
		return
	}

	if _, err := tx.Exec(r.Context(),
		`INSERT INTO parcels (id, sender_id, tracking_code, status, pickup_address, pickup_lat, pickup_lng, dropoff_address, dropoff_lat, dropoff_lng,
			recipient_name, recipient_phone, size_tier, weight_kg, is_fragile, is_insured, speed_tier, price_minor, currency, delivery_otp)
		 VALUES ($1,$2,$3,'created',$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,'BDT',$18)`,
		pid, u.UserID, trackCode, req.PickupAddress, req.PickupLat, req.PickupLng, req.DropoffAddress, req.DropoffLat, req.DropoffLng,
		req.RecipientName, req.RecipientPhone, req.SizeTier, req.WeightKg, req.IsFragile, req.IsInsured, req.SpeedTier, price, otp,
	); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to create parcel")
		return
	}
	_, _ = tx.Exec(r.Context(), `INSERT INTO parcel_events (parcel_id, from_status, to_status, actor_id, note) VALUES ($1,'new','created',$2,'Shipment created')`, pid, u.UserID)
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "commit_failed", "Could not confirm the transaction. Check your history before retrying.")
		return
	}

	h.hub.BroadcastRoom("driver:dispatch", map[string]any{"type": "parcel_created", "parcel_id": pid, "tracking_code": trackCode})
	httpx.JSON(w, http.StatusCreated, map[string]any{
		"id": pid, "tracking_code": trackCode, "status": "created", "price_minor": price, "delivery_otp": otp,
	})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	id := chi.URLParam(r, "id")
	var senderID, tc, status, pa, da, rname, rphone, size, speed, cur, otp string
	var courierUserID, podDocID *string
	var wt float64
	var frag, ins bool
	var price int64
	var ca time.Time
	err := h.pool.QueryRow(r.Context(), `
		SELECT p.sender_id::text, d.user_id::text, p.tracking_code, p.status, p.pickup_address, p.dropoff_address,
		       p.recipient_name, p.recipient_phone, p.size_tier, p.weight_kg::float8, p.is_fragile, p.is_insured,
		       p.speed_tier, p.price_minor, p.currency, p.delivery_otp, p.pod_photo_doc_id::text, p.created_at
		FROM parcels p LEFT JOIN drivers d ON d.id = p.courier_id WHERE p.id = $1`, id,
	).Scan(&senderID, &courierUserID, &tc, &status, &pa, &da, &rname, &rphone, &size, &wt, &frag, &ins, &speed, &price, &cur, &otp, &podDocID, &ca)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Parcel not found")
		return
	}
	isCourier := courierUserID != nil && *courierUserID == u.UserID
	if senderID != u.UserID && !isCourier && !auth.HasRole(u.Roles, "admin") {
		httpx.Error(w, http.StatusForbidden, "forbidden", "Access denied")
		return
	}
	evRows, _ := h.pool.Query(r.Context(), `SELECT to_status, note, created_at FROM parcel_events WHERE parcel_id = $1 ORDER BY created_at ASC`, id)
	defer evRows.Close()
	events := make([]map[string]any, 0)
	for evRows.Next() {
		var ts, nt string
		var tca time.Time
		if evRows.Scan(&ts, &nt, &tca) == nil {
			events = append(events, map[string]any{"status": ts, "note": nt, "created_at": tca})
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"id": id, "tracking_code": tc, "status": status, "pickup_address": pa, "dropoff_address": da,
		"recipient_name": rname, "recipient_phone": rphone, "size_tier": size, "weight_kg": wt,
		"is_fragile": frag, "is_insured": ins, "speed_tier": speed, "price_minor": price, "currency": cur,
		"delivery_otp": otp, "pod_photo_doc_id": podDocID, "created_at": ca, "events": events,
	})
}

func (h *Handler) TrackByCode(w http.ResponseWriter, r *http.Request) {
	code := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "code")))
	var id, status, pa, da string
	var ca time.Time
	err := h.pool.QueryRow(r.Context(), `SELECT id::text, status, pickup_address, dropoff_address, created_at FROM parcels WHERE tracking_code = $1`, code).
		Scan(&id, &status, &pa, &da, &ca)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Tracking code not found")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"id": id, "tracking_code": code, "status": status, "pickup_address": pa, "dropoff_address": da, "created_at": ca,
	})
}
