package providers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// --- MapsProvider ---

type LatLng struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

type RouteResult struct {
	DistanceKm  float64  `json:"distance_km"`
	DurationMin int      `json:"duration_min"`
	Polyline    []LatLng `json:"polyline"`
}

type MapsProvider interface {
	Route(ctx context.Context, origin, dest LatLng, speedKmh float64) RouteResult
}

type HaversineMapsProvider struct{}

func (HaversineMapsProvider) Route(_ context.Context, origin, dest LatLng, speedKmh float64) RouteResult {
	if speedKmh <= 0 {
		speedKmh = 28
	}
	const R = 6371.0
	dLat := (dest.Lat - origin.Lat) * math.Pi / 180
	dLng := (dest.Lng - origin.Lng) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(origin.Lat*math.Pi/180)*math.Cos(dest.Lat*math.Pi/180)*
			math.Sin(dLng/2)*math.Sin(dLng/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	dist := math.Max(0.8, math.Round(R*c*1.28*100)/100)
	dur := int(math.Max(4, math.Round((dist/speedKmh)*60)))

	steps := 12
	poly := make([]LatLng, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		// slight curve offset for visual realism
		curve := math.Sin(t*math.Pi) * 0.0025
		poly = append(poly, LatLng{
			Lat: origin.Lat + (dest.Lat-origin.Lat)*t + curve,
			Lng: origin.Lng + (dest.Lng-origin.Lng)*t - curve*0.5,
		})
	}
	return RouteResult{DistanceKm: dist, DurationMin: dur, Polyline: poly}
}

// --- OTPProvider ---

type OTPProvider interface {
	SendOTP(ctx context.Context, phone, code string) error
}

type DevLogOTPProvider struct {
	AppEnv string
}

func (p DevLogOTPProvider) SendOTP(_ context.Context, phone, code string) error {
	if p.AppEnv == "development" {
		log.Printf("[SIMULATED-SMS-DEV] OTP for %s is %s (expires in 5m)", phone, code)
	} else {
		log.Printf("[OTP-PROVIDER] Dispatched OTP challenge to %s", phone)
	}
	return nil
}

// --- PaymentProvider ---

type ChargeRequest struct {
	UserID         string
	IdempotencyKey string
	ServiceType    string
	ReferenceID    string
	Method         string // wallet, card_sim, cash
	AmountMinor    int64
	Currency       string
	Description    string
	SimulateFail   bool
}

type PaymentResult struct {
	PaymentID   string `json:"payment_id"`
	Status      string `json:"status"`
	ProviderRef string `json:"provider_ref"`
}

type PaymentProvider interface {
	ChargeTx(ctx context.Context, tx pgx.Tx, req ChargeRequest) (PaymentResult, error)
	RefundTx(ctx context.Context, tx pgx.Tx, userID, idempotencyKey, serviceType, referenceID string, amountMinor int64, currency, reason string) error
}

type SimulatedPaymentProvider struct{}

func (SimulatedPaymentProvider) ChargeTx(ctx context.Context, tx pgx.Tx, req ChargeRequest) (PaymentResult, error) {
	if req.AmountMinor < 0 {
		return PaymentResult{}, errors.New("amount cannot be negative")
	}
	// Check idempotency first
	var existingID, existingStatus, existingRef string
	err := tx.QueryRow(ctx,
		`SELECT id, status, provider_ref FROM payments WHERE idempotency_key = $1`,
		req.IdempotencyKey,
	).Scan(&existingID, &existingStatus, &existingRef)
	if err == nil {
		if existingStatus == "failed" {
			return PaymentResult{PaymentID: existingID, Status: existingStatus, ProviderRef: existingRef}, errors.New("simulated payment failed")
		}
		return PaymentResult{PaymentID: existingID, Status: existingStatus, ProviderRef: existingRef}, nil
	}

	if req.SimulateFail {
		pid := uuid.NewString()
		ref := "SIM-FAIL-" + pid[:8]
		_, _ = tx.Exec(ctx,
			`INSERT INTO payments (id, user_id, idempotency_key, service_type, reference_id, method, amount_minor, currency, status, provider_ref)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'failed',$9)`,
			pid, req.UserID, req.IdempotencyKey, req.ServiceType, req.ReferenceID, req.Method, req.AmountMinor, req.Currency, ref,
		)
		return PaymentResult{PaymentID: pid, Status: "failed", ProviderRef: ref}, errors.New("simulated card decline")
	}

	if req.Method == "wallet" && req.AmountMinor > 0 {
		var bal int64
		if err := tx.QueryRow(ctx, `SELECT wallet_balance_minor FROM users WHERE id = $1 FOR UPDATE`, req.UserID).Scan(&bal); err != nil {
			return PaymentResult{}, fmt.Errorf("lock wallet: %w", err)
		}
		if bal < req.AmountMinor {
			return PaymentResult{}, errors.New("insufficient wallet balance")
		}
		newBal := bal - req.AmountMinor
		if _, err := tx.Exec(ctx, `UPDATE users SET wallet_balance_minor = $1, updated_at = now() WHERE id = $2`, newBal, req.UserID); err != nil {
			return PaymentResult{}, err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO wallet_ledger (user_id, idempotency_key, entry_type, amount_minor, balance_after_minor, currency, reference_type, reference_id, description)
			 VALUES ($1,$2,'debit',$3,$4,$5,$6,$7,$8)`,
			req.UserID, "ledger:"+req.IdempotencyKey, req.AmountMinor, newBal, req.Currency, req.ServiceType, req.ReferenceID, req.Description,
		); err != nil {
			return PaymentResult{}, err
		}
	}

	pid := uuid.NewString()
	ref := fmt.Sprintf("SIM-%s-%s", req.Method, pid[:8])
	if _, err := tx.Exec(ctx,
		`INSERT INTO payments (id, user_id, idempotency_key, service_type, reference_id, method, amount_minor, currency, status, provider_ref)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'succeeded',$9)`,
		pid, req.UserID, req.IdempotencyKey, req.ServiceType, req.ReferenceID, req.Method, req.AmountMinor, req.Currency, ref,
	); err != nil {
		return PaymentResult{}, err
	}
	return PaymentResult{PaymentID: pid, Status: "succeeded", ProviderRef: ref}, nil
}

func (SimulatedPaymentProvider) RefundTx(ctx context.Context, tx pgx.Tx, userID, idempotencyKey, serviceType, referenceID string, amountMinor int64, currency, reason string) error {
	if amountMinor <= 0 {
		return nil
	}
	var existing string
	if err := tx.QueryRow(ctx, `SELECT id FROM wallet_ledger WHERE idempotency_key = $1`, "refund:"+idempotencyKey).Scan(&existing); err == nil {
		return nil
	}
	var bal int64
	if err := tx.QueryRow(ctx, `SELECT wallet_balance_minor FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&bal); err != nil {
		return err
	}
	newBal := bal + amountMinor
	if _, err := tx.Exec(ctx, `UPDATE users SET wallet_balance_minor = $1, updated_at = now() WHERE id = $2`, newBal, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO wallet_ledger (user_id, idempotency_key, entry_type, amount_minor, balance_after_minor, currency, reference_type, reference_id, description)
		 VALUES ($1,$2,'refund',$3,$4,$5,$6,$7,$8)`,
		userID, "refund:"+idempotencyKey, amountMinor, newBal, currency, serviceType, referenceID, reason,
	); err != nil {
		return err
	}
	_, _ = tx.Exec(ctx,
		`UPDATE payments SET status = 'refunded' WHERE service_type = $1 AND reference_id = $2 AND status = 'succeeded'`,
		serviceType, referenceID,
	)
	return nil
}

// --- NotificationProvider ---

type NotificationProvider interface {
	Notify(ctx context.Context, userID, title, body, category string)
}

type InAppNotificationProvider struct {
	Pool *pgxpool.Pool
	Push func(userID string, payload any)
}

func (n InAppNotificationProvider) Notify(ctx context.Context, userID, title, body, category string) {
	id := uuid.NewString()
	_, err := n.Pool.Exec(ctx,
		`INSERT INTO notifications (id, user_id, title, body, category) VALUES ($1,$2,$3,$4,$5)`,
		id, userID, title, body, category,
	)
	if err == nil && n.Push != nil {
		n.Push(userID, map[string]any{
			"type":       "notification",
			"id":         id,
			"title":      title,
			"body":       body,
			"category":   category,
			"created_at": time.Now().UTC(),
		})
	}
}
