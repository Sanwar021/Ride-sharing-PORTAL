package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/andiamo/backend"
	"github.com/andiamo/backend/internal/admin"
	"github.com/andiamo/backend/internal/auth"
	"github.com/andiamo/backend/internal/config"
	"github.com/andiamo/backend/internal/core"
	"github.com/andiamo/backend/internal/db"
	"github.com/andiamo/backend/internal/driver"
	"github.com/andiamo/backend/internal/flights"
	"github.com/andiamo/backend/internal/food"
	"github.com/andiamo/backend/internal/intercity"
	"github.com/andiamo/backend/internal/parcels"
	"github.com/andiamo/backend/internal/partner"
	"github.com/andiamo/backend/internal/providers"
	"github.com/andiamo/backend/internal/rentals"
	"github.com/andiamo/backend/internal/rides"
	"github.com/andiamo/backend/internal/seed"
	"github.com/andiamo/backend/internal/ws"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func setupTestServer(t *testing.T) (http.Handler, *pgxpool.Pool) {
	t.Helper()
	cfg := config.Load()
	cfg.AppEnv = "development"
	ctx := context.Background()
	// Use a fresh, test-owned schema. Never seed or spend from the development account.
	parent, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Fatal("test database connection unavailable")
	}
	schema := "qa_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = parent.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		parent.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		defer parent.Close()
		if _, err := parent.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	uri, err := url.Parse(cfg.DatabaseURL)
	if err != nil {
		t.Fatal("invalid database URL")
	}
	query := uri.Query()
	query.Set("search_path", schema)
	uri.RawQuery = query.Encode()
	cfg.DatabaseURL = uri.String()
	if err := db.Migrate(cfg.DatabaseURL, backend.MigrationsFS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := seed.Run(ctx, pool); err != nil {
		t.Fatalf("seed: %v", err)
	}

	otpProv := providers.DevLogOTPProvider{AppEnv: "development"}
	payProv := providers.SimulatedPaymentProvider{}
	mapsProv := providers.NewHybridMapsProvider("local", "", pool)
	authSvc := auth.NewService(pool, cfg, otpProv)
	hub := ws.NewHub(cfg.CORSOrigins, authSvc.ValidateToken, roomAccess(pool))
	notifyProv := providers.InAppNotificationProvider{Pool: pool}

	coreH := core.NewHandler(pool, cfg, payProv, notifyProv, mapsProv)
	ridesH := rides.NewHandler(pool, mapsProv, payProv, notifyProv, hub)
	driverH := driver.NewHandler(pool, payProv, notifyProv, hub)
	foodH := food.NewHandler(pool, payProv, notifyProv, hub)
	parcelsH := parcels.NewHandler(pool, mapsProv, payProv, notifyProv, hub)
	rentalsH := rentals.NewHandler(pool, payProv, notifyProv)
	intercityH := intercity.NewHandler(pool, payProv, notifyProv)
	flightsH := flights.NewHandler(pool, payProv, notifyProv)
	partnerH := partner.NewHandler(pool, hub)
	adminH := admin.NewHandler(pool, payProv)

	r := chi.NewRouter()
	r.Route("/api/v1", func(api chi.Router) {
		api.Get("/places", coreH.Places)
		api.Get("/maps/diagnostics", coreH.MapsDiagnostics)
		api.Get("/maps/autocomplete", coreH.MapsAutocomplete)
		api.Get("/maps/place/{id}", coreH.MapsPlaceDetails)
		api.Get("/restaurants", foodH.Restaurants)
		api.Get("/restaurants/{id}/menu", foodH.Menu)
		api.Get("/rentals/cars", rentalsH.Cars)
		api.Get("/intercity/schedules", intercityH.Schedules)
		api.Get("/intercity/schedules/{id}/seats", intercityH.Seats)
		api.Get("/flights/search", flightsH.Search)
		api.Post("/auth/otp/request", authSvc.RequestOTP)
		api.Post("/auth/otp/verify", authSvc.VerifyOTP)
		api.Post("/auth/login", authSvc.Login)
		api.Post("/auth/refresh", authSvc.Refresh)

		api.Group(func(pr chi.Router) {
			pr.Use(authSvc.RequireAuth)
			pr.Get("/wallet", coreH.Wallet)
			pr.Post("/wallet/topup", coreH.WalletTopup)
			pr.Post("/rides/estimate", ridesH.Estimate)
			pr.Post("/rides", ridesH.Create)
			pr.Get("/rides/{id}", ridesH.Get)
			pr.Post("/rides/{id}/rate", ridesH.Rate)
			pr.Post("/orders", foodH.CreateOrder)
			pr.Post("/parcels", parcelsH.Create)
			pr.Post("/rentals", rentalsH.Create)
			pr.Post("/rentals/{id}/return", rentalsH.ReturnCar)
			pr.Post("/intercity/seats/hold", intercityH.HoldSeat)
			pr.Post("/intercity/tickets", intercityH.BookTicket)
			pr.Post("/intercity/tickets/{id}/cancel", intercityH.CancelTicket)
			pr.Post("/flights/bookings", flightsH.Book)
			pr.Get("/flights/bookings/{pnr}", flightsH.GetBooking)
			pr.Post("/flights/bookings/{pnr}/cancel", flightsH.CancelBooking)

			pr.Group(func(dr chi.Router) {
				dr.Use(auth.RequireRole("driver", "courier", "admin"))
				dr.Post("/driver/rides/{id}/accept", driverH.AcceptRide)
				dr.Post("/driver/rides/{id}/arrive", driverH.ArriveRide)
				dr.Post("/driver/rides/{id}/start", driverH.StartRide)
				dr.Post("/driver/rides/{id}/complete", driverH.CompleteRide)
				dr.Post("/driver/orders/{id}/accept", driverH.AcceptOrder)
				dr.Post("/driver/orders/{id}/pickup", driverH.PickupOrder)
				dr.Post("/driver/orders/{id}/deliver", driverH.DeliverOrder)
				dr.Post("/driver/parcels/{id}/accept", driverH.AcceptParcel)
				dr.Post("/driver/parcels/{id}/pickup", driverH.PickupParcel)
				dr.Post("/driver/parcels/{id}/deliver", driverH.DeliverParcel)
			})
			pr.Group(func(pt chi.Router) {
				pt.Use(auth.RequireRole("restaurant", "rental_partner", "admin"))
				pt.Post("/partner/restaurant/orders/{id}/status", partnerH.UpdateOrderStatus)
			})
			pr.Group(func(ad chi.Router) {
				ad.Use(auth.RequireRole("admin"))
				ad.Get("/admin/kpis", adminH.KPIs)
			})
		})
	})
	return r, pool
}

func doReq(h http.Handler, method, path, token string, body any) (int, map[string]any) {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	var out map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	return rr.Code, out
}

func loginAs(t *testing.T, h http.Handler, email string) (string, string) {
	t.Helper()
	code, res := doReq(h, "POST", "/auth/login", "", map[string]string{
		"identifier": email, "password": "Andiamo@2026",
	})
	if code != 200 {
		t.Fatalf("login %s failed: %d %v", email, code, res)
	}
	data := res["data"].(map[string]any)
	return data["access_token"].(string), data["refresh_token"].(string)
}

func TestAllRolesAndSecurityBoundaries(t *testing.T) {
	h, pool := setupTestServer(t)
	defer pool.Close()

	custTok, custRef := loginAs(t, h, "customer@andiamo.demo")
	drvTok, _ := loginAs(t, h, "driver@andiamo.demo")
	restTok, _ := loginAs(t, h, "restaurant@andiamo.demo")
	rentTok, _ := loginAs(t, h, "rental@andiamo.demo")
	admTok, _ := loginAs(t, h, "admin@andiamo.demo")

	// Cross-role RBAC checks
	if c, _ := doReq(h, "GET", "/admin/kpis", custTok, nil); c != 403 {
		t.Fatalf("expected 403 for customer on admin/kpis, got %d", c)
	}
	if c, _ := doReq(h, "GET", "/admin/kpis", admTok, nil); c != 200 {
		t.Fatalf("expected 200 for admin on admin/kpis, got %d", c)
	}
	_ = drvTok
	_ = restTok
	_ = rentTok

	// Refresh token rotation & reuse detection
	c, r1 := doReq(h, "POST", "/auth/refresh", "", map[string]string{"refresh_token": custRef})
	if c != 200 {
		t.Fatalf("refresh failed: %d %v", c, r1)
	}
	// Reuse old refresh token -> must fail 401
	if c2, _ := doReq(h, "POST", "/auth/refresh", "", map[string]string{"refresh_token": custRef}); c2 != 401 {
		t.Fatalf("expected 401 on refresh token reuse, got %d", c2)
	}
}

func TestEndToEndServicesAndConcurrency(t *testing.T) {
	h, pool := setupTestServer(t)
	defer pool.Close()

	custTok, _ := loginAs(t, h, "customer@andiamo.demo")
	drvTok, _ := loginAs(t, h, "driver@andiamo.demo")
	restTok, _ := loginAs(t, h, "restaurant@andiamo.demo")

	// 1. Idempotent Wallet Topup
	idem := uuid.NewString()
	c1, _ := doReq(h, "POST", "/wallet/topup", custTok, map[string]any{"amount_minor": 10000, "idempotency_key": idem})
	c2, r2 := doReq(h, "POST", "/wallet/topup", custTok, map[string]any{"amount_minor": 10000, "idempotency_key": idem})
	if c1 != 200 || c2 != 200 || r2["data"].(map[string]any)["idempotent_replay"] != true {
		t.Fatalf("idempotency check failed: %d %d %v", c1, c2, r2)
	}

	// 2. Ride E2E (Customer + Driver)
	for _, pair := range [][2]string{{"car", "car_economy"}, {"bike", "bike"}} {
		c, rideRes := doReq(h, "POST", "/rides", custTok, map[string]any{
			"service_type": pair[0], "vehicle_class": pair[1],
			"pickup_address": "Gulshan 2", "pickup_lat": 23.7949, "pickup_lng": 90.4143,
			"dropoff_address": "DAC Airport", "dropoff_lat": 23.8433, "dropoff_lng": 90.3978,
			"payment_method": "wallet", "simulate_driver": false,
		})
		if c != 201 {
			t.Fatalf("create ride failed: %d %v", c, rideRes)
		}
		rideData := rideRes["data"].(map[string]any)
		rideID := rideData["id"].(string)
		var owner, other string
		if err := pool.QueryRow(context.Background(), `SELECT customer_id::text,(SELECT id::text FROM users WHERE email='restaurant@andiamo.demo') FROM rides WHERE id=$1`, rideID).Scan(&owner, &other); err != nil {
			t.Fatal(err)
		}
		allowed := roomAccess(pool)
		if !allowed(owner, []string{"customer"}, "ride:"+rideID) || allowed(other, []string{"customer"}, "ride:"+rideID) || allowed(owner, nil, "admin:live") || allowed(owner, nil, "unknown:"+rideID) {
			t.Fatal("room access mismatch")
		}
		otp := rideData["otp_code"].(string)

		if c, _ := doReq(h, "POST", "/driver/rides/"+rideID+"/accept", drvTok, nil); c != 200 {
			t.Fatalf("driver accept failed: %d", c)
		}
		if c, _ := doReq(h, "POST", "/driver/rides/"+rideID+"/arrive", drvTok, nil); c != 200 {
			t.Fatalf("driver arrive failed: %d", c)
		}
		if c, _ := doReq(h, "POST", "/driver/rides/"+rideID+"/start", drvTok, map[string]string{"otp": otp}); c != 200 {
			t.Fatalf("driver start failed: %d", c)
		}
		if c, _ := doReq(h, "POST", "/driver/rides/"+rideID+"/complete", drvTok, nil); c != 200 {
			t.Fatalf("driver complete failed: %d", c)
		}

	}
	// 3. Food E2E
	_, rests := doReq(h, "GET", "/restaurants", "", nil)
	restID := rests["data"].([]any)[0].(map[string]any)["id"].(string)
	_, menu := doReq(h, "GET", "/restaurants/"+restID+"/menu", "", nil)
	itemID := menu["data"].([]any)[0].(map[string]any)["id"].(string)
	c, ordRes := doReq(h, "POST", "/orders", custTok, map[string]any{
		"restaurant_id": restID, "delivery_address": "Gulshan 2", "delivery_lat": 23.79, "delivery_lng": 90.41,
		"payment_method": "wallet", "items": []map[string]any{{"menu_item_id": itemID, "quantity": 1}},
	})
	if c != 201 {
		t.Fatalf("order failed: %d %v", c, ordRes)
	}
	ordID := ordRes["data"].(map[string]any)["id"].(string)
	doReq(h, "POST", "/partner/restaurant/orders/"+ordID+"/status", restTok, map[string]string{"status": "accepted"})
	doReq(h, "POST", "/partner/restaurant/orders/"+ordID+"/status", restTok, map[string]string{"status": "preparing"})
	doReq(h, "POST", "/partner/restaurant/orders/"+ordID+"/status", restTok, map[string]string{"status": "ready"})
	doReq(h, "POST", "/driver/orders/"+ordID+"/accept", drvTok, nil)
	doReq(h, "POST", "/driver/orders/"+ordID+"/pickup", drvTok, nil)
	if c, _ := doReq(h, "POST", "/driver/orders/"+ordID+"/deliver", drvTok, nil); c != 200 {
		t.Fatalf("deliver food failed: %d", c)
	}

	// 4. Parcel E2E
	c, pclRes := doReq(h, "POST", "/parcels", custTok, map[string]any{
		"pickup_address": "Banani", "pickup_lat": 23.79, "pickup_lng": 90.40,
		"dropoff_address": "Dhanmondi", "dropoff_lat": 23.75, "dropoff_lng": 90.37,
		"recipient_name": "Karim", "recipient_phone": "+8801711111111",
		"size_tier": "small", "speed_tier": "express", "weight_kg": 1.5, "payment_method": "wallet",
	})
	if c != 201 {
		t.Fatalf("parcel create failed: %d", c)
	}
	pclID := pclRes["data"].(map[string]any)["id"].(string)
	pclOTP := pclRes["data"].(map[string]any)["delivery_otp"].(string)
	doReq(h, "POST", "/driver/parcels/"+pclID+"/accept", drvTok, nil)
	doReq(h, "POST", "/driver/parcels/"+pclID+"/pickup", drvTok, nil)
	if c, _ := doReq(h, "POST", "/driver/parcels/"+pclID+"/deliver", drvTok, map[string]string{"otp": pclOTP}); c != 200 {
		t.Fatalf("parcel deliver failed: %d", c)
	}

	// 5. Concurrency Test: 10 simultaneous requests for the SAME rental car & dates
	_, cars := doReq(h, "GET", "/rentals/cars", "", nil)
	carID := cars["data"].([]any)[0].(map[string]any)["id"].(string)
	baseDay := time.Now().AddDate(1, 0, int(time.Now().Unix()%300))
	sdStr := baseDay.Format("2006-01-02")
	edStr := baseDay.AddDate(0, 0, 2).Format("2006-01-02")
	var rentalSuccess int32
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			code, _ := doReq(h, "POST", "/rentals", custTok, map[string]any{
				"car_id": carID, "start_date": sdStr, "end_date": edStr,
				"insurance_plan": "basic", "driver_license_no": fmt.Sprintf("DL-%d", idx),
			})
			if code == 201 {
				atomic.AddInt32(&rentalSuccess, 1)
			}
		}(i)
	}
	wg.Wait()
	if rentalSuccess != 1 {
		t.Fatalf("expected EXACTLY 1 concurrent rental booking to succeed, got %d", rentalSuccess)
	}

	// 6. Concurrency Test: 10 simultaneous requests for the SAME intercity seat
	_, scheds := doReq(h, "GET", "/intercity/schedules", "", nil)
	schedID := scheds["data"].([]any)[0].(map[string]any)["id"].(string)
	_, seats := doReq(h, "GET", "/intercity/schedules/"+schedID+"/seats", "", nil)
	var seatID string
	for _, rawSeat := range seats["data"].([]any) {
		sm := rawSeat.(map[string]any)
		if sm["status"] == "available" {
			seatID = sm["id"].(string)
			break
		}
	}
	if seatID == "" {
		t.Fatalf("no available seat found for concurrency test")
	}
	var seatSuccess int32
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, _ := doReq(h, "POST", "/intercity/tickets", custTok, map[string]any{
				"schedule_id": schedID, "seat_id": seatID,
				"passenger_name": "Test Pax", "passenger_phone": "+8801700000001",
			})
			if code == 201 {
				atomic.AddInt32(&seatSuccess, 1)
			}
		}()
	}
	wg.Wait()
	if seatSuccess != 1 {
		t.Fatalf("expected EXACTLY 1 concurrent intercity seat booking to succeed, got %d", seatSuccess)
	}

	// 7. Flights E2E (search -> book PNR -> cancel & refund)
	_, fltRes := doReq(h, "GET", "/flights/search?origin=DAC&dest=DXB&cabin=economy", "", nil)
	offerID := fltRes["data"].([]any)[0].(map[string]any)["offer_id"].(string)
	c, bkRes := doReq(h, "POST", "/flights/bookings", custTok, map[string]any{
		"trip_type": "one_way", "offer_ids": []string{offerID}, "payment_method": "wallet",
		"passengers": []map[string]any{{"full_name": "Amina Rahman", "dob": "1994-05-12", "passport_last4": "4821", "nationality": "BD", "seat_no": "12A"}},
	})
	if c != 201 {
		t.Fatalf("flight book failed: %d %v", c, bkRes)
	}
	pnr := bkRes["data"].(map[string]any)["pnr"].(string)
	if c, _ := doReq(h, "POST", "/flights/bookings/"+pnr+"/cancel", custTok, nil); c != 200 {
		t.Fatalf("flight cancel failed: %d", c)
	}
}

func TestMapsCitiesFallbackAndCrossCityGuard(t *testing.T) {
	h, pool := setupTestServer(t)
	defer pool.Close()

	custTok, _ := loginAs(t, h, "customer@andiamo.demo")

	// 1. Diagnostics endpoint
	c, diag := doReq(h, "GET", "/maps/diagnostics", "", nil)
	if c != 200 || diag["data"].(map[string]any)["active_provider"] != "local" {
		t.Fatalf("unexpected diagnostics: %d %v", c, diag)
	}

	// 2. Place autocomplete in Dhaka, Rome, New York
	for _, tc := range []struct{ q, city string }{
		{"Gulshan", "DAC"},
		{"Colosseum", "ROM"},
		{"Times", "NYC"},
	} {
		code, res := doReq(h, "GET", fmt.Sprintf("/maps/autocomplete?q=%s&city=%s", tc.q, tc.city), "", nil)
		sugs := res["data"].(map[string]any)["suggestions"].([]any)
		if code != 200 || len(sugs) == 0 {
			t.Fatalf("autocomplete failed for %s/%s: %d %v", tc.q, tc.city, code, res)
		}
	}

	// 3. Invalid cross-city local ride (Dhaka -> Rome) must be rejected 400
	cCross, resCross := doReq(h, "POST", "/rides", custTok, map[string]any{
		"service_type": "car", "vehicle_class": "car_economy",
		"pickup_address": "Gulshan 2, Dhaka", "pickup_lat": 23.7949, "pickup_lng": 90.4143,
		"dropoff_address": "Colosseum, Rome", "dropoff_lat": 41.8902, "dropoff_lng": 12.4922,
		"payment_method": "wallet",
	})
	if cCross != 400 || resCross["error"].(map[string]any)["code"] != "cross_city_not_supported" {
		t.Fatalf("expected 400 cross_city_not_supported, got %d %v", cCross, resCross)
	}

	// 4. Invalid Google key graceful fallback
	badProv := providers.NewHybridMapsProvider("auto", "INVALID_TEST_KEY", pool)
	rt, used := badProv.RouteWithProvider(context.Background(), providers.LatLng{Lat: 23.7949, Lng: 90.4143}, providers.LatLng{Lat: 23.8433, Lng: 90.3978}, 28)
	if used != "local_haversine" || rt.DistanceKm <= 0 {
		t.Fatalf("expected graceful fallback to local_haversine, got %s dist=%v", used, rt.DistanceKm)
	}
}

func TestSingleUseOTP(t *testing.T) {
	h, pool := setupTestServer(t)
	defer pool.Close()
	phone := "+8801700000001"
	status, resp := doReq(h, "POST", "/auth/otp/request", "", map[string]string{"phone": phone})
	if status != 200 {
		t.Fatal(status)
	}
	payload := map[string]any{"phone": phone, "code": resp["data"].(map[string]any)["dev_otp"]}
	results := make(chan int, 8)
	for i := 0; i < 8; i++ {
		go func() { c, _ := doReq(h, "POST", "/auth/otp/verify", "", payload); results <- c }()
	}
	wins := 0
	for i := 0; i < 8; i++ {
		switch c := <-results; c {
		case 200:
			wins++
		case 401:
		default:
			t.Errorf("unexpected status %d", c)
		}
	}
	if wins != 1 {
		t.Fatalf("expected one login, got %d", wins)
	}
}
