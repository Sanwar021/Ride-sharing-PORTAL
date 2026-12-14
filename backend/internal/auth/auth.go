package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/andiamo/backend/internal/config"
	"github.com/andiamo/backend/internal/httpx"
	"github.com/andiamo/backend/internal/providers"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

type ctxKey string

const userCtxKey ctxKey = "auth_user"

type Claims struct {
	UserID string   `json:"uid"`
	Roles  []string `json:"roles"`
	jwt.RegisteredClaims
}

type AuthUser struct {
	UserID string
	Roles  []string
}

func FromContext(ctx context.Context) (AuthUser, bool) {
	u, ok := ctx.Value(userCtxKey).(AuthUser)
	return u, ok
}

func HasRole(roles []string, target string) bool {
	for _, r := range roles {
		if r == target {
			return true
		}
	}
	return false
}

type Service struct {
	pool *pgxpool.Pool
	cfg  config.Config
	otp  providers.OTPProvider
}

func NewService(pool *pgxpool.Pool, cfg config.Config, otp providers.OTPProvider) *Service {
	return &Service{pool: pool, cfg: cfg, otp: otp}
}

func (s *Service) ValidateToken(tokenStr string) (string, []string, bool) {
	tok, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(s.cfg.JWTSecret), nil
	})
	if err != nil || !tok.Valid {
		return "", nil, false
	}
	claims, ok := tok.Claims.(*Claims)
	if !ok {
		return "", nil, false
	}
	return claims.UserID, claims.Roles, true
}

func (s *Service) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hdr := r.Header.Get("Authorization")
		if !strings.HasPrefix(hdr, "Bearer ") {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "Missing or invalid authorization header")
			return
		}
		uid, roles, ok := s.ValidateToken(strings.TrimPrefix(hdr, "Bearer "))
		if !ok {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "Invalid or expired access token")
			return
		}
		ctx := context.WithValue(r.Context(), userCtxKey, AuthUser{UserID: uid, Roles: roles})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func RequireRole(allowed ...string) func(http.Handler) http.Handler {
	allowedSet := make(map[string]bool, len(allowed))
	for _, a := range allowed {
		allowedSet[a] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, ok := FromContext(r.Context())
			if !ok {
				httpx.Error(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
				return
			}
			for _, role := range u.Roles {
				if allowedSet[role] {
					next.ServeHTTP(w, r)
					return
				}
			}
			httpx.Error(w, http.StatusForbidden, "forbidden", "You do not have permission for this action")
		})
	}
}

func (s *Service) issueTokens(ctx context.Context, userID string, roles []string, ua, ip string) (string, string, error) {
	now := time.Now().UTC()
	claims := Claims{
		UserID: userID,
		Roles:  roles,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(s.cfg.JWTAccessTTLMin) * time.Minute)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	access, err := tok.SignedString([]byte(s.cfg.JWTSecret))
	if err != nil {
		return "", "", err
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	refresh := hex.EncodeToString(raw)
	hash := sha256Hex(refresh)
	exp := now.Add(time.Duration(s.cfg.JWTRefreshTTLHr) * time.Hour)

	if _, err := s.pool.Exec(ctx,
		`INSERT INTO sessions (user_id, refresh_token_hash, user_agent, ip_address, expires_at) VALUES ($1,$2,$3,$4,$5)`,
		userID, hash, ua, ip, exp,
	); err != nil {
		return "", "", err
	}
	return access, refresh, nil
}

func (s *Service) loadUserPayload(ctx context.Context, userID string) (map[string]any, []string, error) {
	var email, phone, fullName, avatar, currency string
	var cityID *string
	var bal int64
	var active bool
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(email,''), COALESCE(phone,''), full_name, avatar_url, preferred_currency, city_id::text, wallet_balance_minor, is_active
		 FROM users WHERE id = $1`, userID,
	).Scan(&email, &phone, &fullName, &avatar, &currency, &cityID, &bal, &active)
	if err != nil {
		return nil, nil, err
	}
	if !active {
		return nil, nil, errors.New("account disabled")
	}
	rows, err := s.pool.Query(ctx, `SELECT role FROM user_roles WHERE user_id = $1 ORDER BY role`, userID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var roles []string
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err == nil {
			roles = append(roles, r)
		}
	}
	return map[string]any{
		"id":                   userID,
		"email":                email,
		"phone":                phone,
		"full_name":            fullName,
		"avatar_url":           avatar,
		"preferred_currency":   currency,
		"city_id":              cityID,
		"wallet_balance_minor": bal,
		"roles":                roles,
	}, roles, nil
}

// Handlers

func (s *Service) Register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Phone    string `json:"phone"`
		Password string `json:"password"`
		FullName string `json:"full_name"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "Invalid request body")
		return
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.Phone = strings.TrimSpace(req.Phone)
	req.FullName = strings.TrimSpace(req.FullName)
	if req.FullName == "" || (req.Email == "" && req.Phone == "") || len(req.Password) < 6 {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Full name, email or phone, and password (min 6 chars) are required")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), 12)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "server_error", "Could not process password")
		return
	}

	tx, err := s.pool.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Database error")
		return
	}
	defer tx.Rollback(r.Context())

	var cityID string
	_ = tx.QueryRow(r.Context(), `SELECT id::text FROM cities WHERE code = 'DAC' LIMIT 1`).Scan(&cityID)

	uid := uuid.NewString()
	var emailPtr, phonePtr *string
	if req.Email != "" {
		emailPtr = &req.Email
	}
	if req.Phone != "" {
		phonePtr = &req.Phone
	}
	var cityPtr *string
	if cityID != "" {
		cityPtr = &cityID
	}

	_, err = tx.Exec(r.Context(),
		`INSERT INTO users (id, email, phone, password_hash, full_name, city_id) VALUES ($1,$2,$3,$4,$5,$6)`,
		uid, emailPtr, phonePtr, string(hash), req.FullName, cityPtr,
	)
	if err != nil {
		httpx.Error(w, http.StatusConflict, "already_exists", "An account with that email or phone already exists")
		return
	}
	if _, err := tx.Exec(r.Context(), `INSERT INTO user_roles (user_id, role) VALUES ($1, 'customer')`, uid); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to assign role")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to save user")
		return
	}

	userMap, roles, err := s.loadUserPayload(r.Context(), uid)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "server_error", "Failed to load profile")
		return
	}
	access, refresh, err := s.issueTokens(r.Context(), uid, roles, r.UserAgent(), httpx.ClientIP(r))
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "server_error", "Failed to issue tokens")
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{
		"access_token":  access,
		"refresh_token": refresh,
		"user":          userMap,
	})
}

func (s *Service) Login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Identifier string `json:"identifier"`
		Password   string `json:"password"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "Invalid request body")
		return
	}
	id := strings.TrimSpace(strings.ToLower(req.Identifier))
	if id == "" || req.Password == "" {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Email/phone and password are required")
		return
	}

	var uid, pwHash string
	var active bool
	err := s.pool.QueryRow(r.Context(),
		`SELECT id::text, password_hash, is_active FROM users WHERE LOWER(email) = $1 OR phone = $1 LIMIT 1`, id,
	).Scan(&uid, &pwHash, &active)
	if err != nil || !active {
		httpx.Error(w, http.StatusUnauthorized, "invalid_credentials", "Invalid credentials")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(pwHash), []byte(req.Password)); err != nil {
		httpx.Error(w, http.StatusUnauthorized, "invalid_credentials", "Invalid credentials")
		return
	}

	userMap, roles, err := s.loadUserPayload(r.Context(), uid)
	if err != nil {
		httpx.Error(w, http.StatusUnauthorized, "invalid_credentials", "Account unavailable")
		return
	}
	access, refresh, err := s.issueTokens(r.Context(), uid, roles, r.UserAgent(), httpx.ClientIP(r))
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "server_error", "Failed to issue tokens")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"access_token":  access,
		"refresh_token": refresh,
		"user":          userMap,
	})
}

func (s *Service) RequestOTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone string `json:"phone"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "Invalid request body")
		return
	}
	phone := strings.TrimSpace(req.Phone)
	if len(phone) < 6 {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Valid phone number is required")
		return
	}

	n, _ := rand.Int(rand.Reader, big.NewInt(900000))
	code := fmt.Sprintf("%06d", n.Int64()+100000)

	_, err := s.pool.Exec(r.Context(),
		`INSERT INTO otp_challenges (phone, code_hash, expires_at) VALUES ($1, $2, $3)`,
		phone, sha256Hex(code), time.Now().UTC().Add(5*time.Minute),
	)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Could not create OTP challenge")
		return
	}
	if err := s.otp.SendOTP(r.Context(), phone, code); err != nil {
		httpx.Error(w, 503, "sms_unavailable", "SMS is unavailable. Sign in with your password.")
		return
	}

	resp := map[string]any{
		"sent":       true,
		"expires_in": 300,
	}
	if s.cfg.AppEnv == "development" {
		resp["dev_otp"] = code
		resp["dev_notice"] = "Development mode only: OTP shown for local testing"
	}
	httpx.JSON(w, http.StatusOK, resp)
}

func (s *Service) VerifyOTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone    string `json:"phone"`
		Code     string `json:"code"`
		FullName string `json:"full_name"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "Invalid request body")
		return
	}
	phone := strings.TrimSpace(req.Phone)
	code := strings.TrimSpace(req.Code)

	var challID, codeHash string
	var attempts int
	var exp time.Time
	err := s.pool.QueryRow(r.Context(),
		`SELECT id::text, code_hash, attempts, expires_at FROM otp_challenges
		 WHERE phone = $1 ORDER BY created_at DESC LIMIT 1`, phone,
	).Scan(&challID, &codeHash, &attempts, &exp)
	if err != nil || time.Now().UTC().After(exp) || attempts >= 5 {
		httpx.Error(w, http.StatusUnauthorized, "otp_invalid", "OTP expired or unavailable")
		return
	}
	if sha256Hex(code) != codeHash {
		_, _ = s.pool.Exec(r.Context(), `UPDATE otp_challenges SET attempts = attempts + 1 WHERE id = $1`, challID)
		httpx.Error(w, http.StatusUnauthorized, "otp_invalid", "Incorrect OTP code")
		return
	}
	result, claimErr := s.pool.Exec(r.Context(), `UPDATE otp_challenges SET consumed_at = now() WHERE id = $1 AND consumed_at IS NULL AND expires_at > now() AND attempts < 5`, challID)
	if claimErr != nil || result.RowsAffected() != 1 {
		httpx.Error(w, 401, "otp_invalid", "OTP expired or unavailable")
		return
	}

	var uid string
	err = s.pool.QueryRow(r.Context(), `SELECT id::text FROM users WHERE phone = $1`, phone).Scan(&uid)
	if err != nil {
		// Create new customer account for first-time OTP user
		uid = uuid.NewString()
		name := strings.TrimSpace(req.FullName)
		if name == "" {
			name = "Andiamo Traveler"
		}
		pwHash, _ := bcrypt.GenerateFromPassword([]byte(uuid.NewString()), 10)
		var cityID *string
		var cid string
		if s.pool.QueryRow(r.Context(), `SELECT id::text FROM cities WHERE code='DAC' LIMIT 1`).Scan(&cid) == nil {
			cityID = &cid
		}
		if _, err := s.pool.Exec(r.Context(),
			`INSERT INTO users (id, phone, password_hash, full_name, city_id) VALUES ($1,$2,$3,$4,$5)`,
			uid, phone, string(pwHash), name, cityID,
		); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to create account")
			return
		}
		_, _ = s.pool.Exec(r.Context(), `INSERT INTO user_roles (user_id, role) VALUES ($1,'customer')`, uid)
	}

	userMap, roles, err := s.loadUserPayload(r.Context(), uid)
	if err != nil {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized", "Account unavailable")
		return
	}
	access, refresh, err := s.issueTokens(r.Context(), uid, roles, r.UserAgent(), httpx.ClientIP(r))
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "server_error", "Failed to issue tokens")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"access_token":  access,
		"refresh_token": refresh,
		"user":          userMap,
	})
}

func (s *Service) Refresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.RefreshToken == "" {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "refresh_token is required")
		return
	}
	hash := sha256Hex(req.RefreshToken)
	var sessID, uid string
	var revokedAt *time.Time
	var exp time.Time
	err := s.pool.QueryRow(r.Context(),
		`SELECT id::text, user_id::text, revoked_at, expires_at FROM sessions WHERE refresh_token_hash = $1`, hash,
	).Scan(&sessID, &uid, &revokedAt, &exp)
	if err != nil {
		httpx.Error(w, http.StatusUnauthorized, "invalid_refresh", "Invalid refresh token")
		return
	}
	if revokedAt != nil {
		// Reuse detected: revoke all active sessions for user
		_, _ = s.pool.Exec(r.Context(), `UPDATE sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, uid)
		httpx.Error(w, http.StatusUnauthorized, "token_reused", "Session revoked for security")
		return
	}
	if time.Now().UTC().After(exp) {
		httpx.Error(w, http.StatusUnauthorized, "refresh_expired", "Refresh token expired")
		return
	}
	_, _ = s.pool.Exec(r.Context(), `UPDATE sessions SET revoked_at = now() WHERE id = $1`, sessID)

	userMap, roles, err := s.loadUserPayload(r.Context(), uid)
	if err != nil {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized", "Account unavailable")
		return
	}
	access, refresh, err := s.issueTokens(r.Context(), uid, roles, r.UserAgent(), httpx.ClientIP(r))
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "server_error", "Failed to rotate token")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"access_token":  access,
		"refresh_token": refresh,
		"user":          userMap,
	})
}

func (s *Service) Logout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	_ = httpx.DecodeJSON(r, &req)
	if req.RefreshToken != "" {
		_, _ = s.pool.Exec(r.Context(), `UPDATE sessions SET revoked_at = now() WHERE refresh_token_hash = $1`, sha256Hex(req.RefreshToken))
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"logged_out": true})
}

func (s *Service) Me(w http.ResponseWriter, r *http.Request) {
	u, _ := FromContext(r.Context())
	userMap, _, err := s.loadUserPayload(r.Context(), u.UserID)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "User not found")
		return
	}
	httpx.JSON(w, http.StatusOK, userMap)
}

func (s *Service) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	u, _ := FromContext(r.Context())
	var req struct {
		FullName          string  `json:"full_name"`
		PreferredCurrency string  `json:"preferred_currency"`
		CityID            *string `json:"city_id"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "Invalid request body")
		return
	}
	if req.PreferredCurrency != "" && req.PreferredCurrency != "BDT" && req.PreferredCurrency != "USD" && req.PreferredCurrency != "EUR" {
		httpx.Error(w, http.StatusBadRequest, "validation_error", "Currency must be BDT, USD, or EUR")
		return
	}
	_, err := s.pool.Exec(r.Context(),
		`UPDATE users SET
			full_name = COALESCE(NULLIF($1,''), full_name),
			preferred_currency = COALESCE(NULLIF($2,''), preferred_currency),
			city_id = COALESCE($3, city_id),
			updated_at = now()
		 WHERE id = $4`,
		strings.TrimSpace(req.FullName), req.PreferredCurrency, req.CityID, u.UserID,
	)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", "Failed to update profile")
		return
	}
	userMap, _, _ := s.loadUserPayload(r.Context(), u.UserID)
	httpx.JSON(w, http.StatusOK, userMap)
}

func sha256Hex(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}
