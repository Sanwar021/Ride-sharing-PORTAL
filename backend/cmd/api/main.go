package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/andiamo/backend"
	"github.com/andiamo/backend/internal/admin"
	"github.com/andiamo/backend/internal/auth"
	"github.com/andiamo/backend/internal/config"
	"github.com/andiamo/backend/internal/core"
	"github.com/andiamo/backend/internal/db"
	"github.com/andiamo/backend/internal/docs"
	"github.com/andiamo/backend/internal/driver"
	"github.com/andiamo/backend/internal/flights"
	"github.com/andiamo/backend/internal/food"
	"github.com/andiamo/backend/internal/httpx"
	"github.com/andiamo/backend/internal/intercity"
	"github.com/andiamo/backend/internal/parcels"
	"github.com/andiamo/backend/internal/partner"
	"github.com/andiamo/backend/internal/providers"
	"github.com/andiamo/backend/internal/rentals"
	"github.com/andiamo/backend/internal/rides"
	"github.com/andiamo/backend/internal/seed"
	"github.com/andiamo/backend/internal/ws"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()

	if err := db.Migrate(cfg.DatabaseURL, backend.MigrationsFS); err != nil {
		log.Fatalf("Migration failed: %v", err)
	}
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Database connection failed: %v", err)
	}
	defer pool.Close()

	if err := seed.Run(ctx, pool); err != nil {
		log.Fatalf("Seed failed: %v", err)
	}

	otpProv := providers.DevLogOTPProvider{AppEnv: cfg.AppEnv}
	payProv := providers.SimulatedPaymentProvider{}
	mapsProv := providers.NewHybridMapsProvider(cfg.MapsProvider, cfg.GoogleMapsServerKey, pool)
	authSvc := auth.NewService(pool, cfg, otpProv)

	var hub *ws.Hub
	hub = ws.NewHub(cfg.CORSOrigins, authSvc.ValidateToken, roomAccess(pool))

	notifyProv := providers.InAppNotificationProvider{
		Pool: pool,
		Push: func(userID string, payload any) {
			hub.SendToUser(userID, payload)
		},
	}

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
	// Local clients connect directly. Do not trust forwarded address headers.
	r.Use(middleware.Recoverer)
	r.Use(httpx.SecurityHeaders)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.CORSOrigins,
		AllowedMethods:   []string{"GET", "POST", "PATCH", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "Idempotency-Key"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	mapsLimiter := httpx.NewRateLimiter(3, 12)
	authLimiter := httpx.NewRateLimiter(10, 30)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "andiamo-api", "env": cfg.AppEnv})
	})
	r.Get("/openapi.json", docs.OpenAPIJSON)
	r.Get("/docs", docs.SwaggerUI)
	r.Get("/ws", hub.ServeWS)

	r.Route("/api/v1", func(api chi.Router) {
		// Public discovery
		api.Get("/cities", coreH.Cities)
		api.Get("/places", coreH.Places)
		api.With(mapsLimiter.Middleware).Get("/maps/diagnostics", coreH.MapsDiagnostics)
		api.With(mapsLimiter.Middleware).Get("/maps/autocomplete", coreH.MapsAutocomplete)
		api.With(mapsLimiter.Middleware).Get("/maps/place/{id}", coreH.MapsPlaceDetails)
		api.Get("/exchange-rates", coreH.ExchangeRates)
		api.Get("/rides/share/{token}", ridesH.ShareView)
		api.Get("/restaurants", foodH.Restaurants)
		api.Get("/restaurants/{id}/menu", foodH.Menu)
		api.Get("/parcels/track/{code}", parcelsH.TrackByCode)
		api.Get("/rentals/cars", rentalsH.Cars)
		api.Get("/rentals/cars/{id}/availability", rentalsH.Availability)
		api.Get("/intercity/routes", intercityH.Routes)
		api.Get("/intercity/schedules", intercityH.Schedules)
		api.Get("/intercity/schedules/{id}/seats", intercityH.Seats)
		api.Get("/flights/search", flightsH.Search)
		api.Get("/flights/calendar", flightsH.FareCalendar)

		// Auth with rate limiting
		api.Group(func(ag chi.Router) {
			ag.Use(authLimiter.Middleware)
			ag.Post("/auth/register", authSvc.Register)
			ag.Post("/auth/login", authSvc.Login)
			ag.Post("/auth/otp/request", authSvc.RequestOTP)
			ag.Post("/auth/otp/verify", authSvc.VerifyOTP)
			ag.Post("/auth/refresh", authSvc.Refresh)
			ag.Post("/auth/logout", authSvc.Logout)
		})

		// Authenticated routes
		api.Group(func(pr chi.Router) {
			pr.Use(authSvc.RequireAuth)
			pr.Get("/auth/me", authSvc.Me)
			pr.Patch("/auth/me", authSvc.UpdateProfile)

			pr.Get("/saved-places", coreH.SavedPlaces)
			pr.Post("/saved-places", coreH.CreateSavedPlace)
			pr.Delete("/saved-places/{id}", coreH.DeleteSavedPlace)

			pr.Get("/wallet", coreH.Wallet)
			pr.Post("/wallet/topup", coreH.WalletTopup)
			pr.Get("/coupons/validate", coreH.ValidateCoupon)

			pr.Get("/notifications", coreH.Notifications)
			pr.Post("/notifications/read", coreH.MarkNotificationsRead)
			pr.Get("/history", coreH.History)

			pr.Get("/support/tickets", coreH.SupportTickets)
			pr.Post("/support/tickets", coreH.CreateSupportTicket)
			pr.Get("/support/tickets/{id}/messages", coreH.SupportMessages)
			pr.Post("/support/tickets/{id}/messages", coreH.AddSupportMessage)

			pr.Post("/documents", coreH.UploadDocument)
			pr.Get("/documents/{id}", coreH.GetDocument)

			// Rides
			pr.With(mapsLimiter.Middleware).Post("/rides/estimate", ridesH.Estimate)
			pr.Post("/rides", ridesH.Create)
			pr.Get("/rides/{id}", ridesH.Get)
			pr.Post("/rides/{id}/cancel", ridesH.Cancel)
			pr.Post("/rides/{id}/sos", ridesH.SOS)
			pr.Post("/rides/{id}/rate", ridesH.Rate)

			// Food
			pr.Post("/orders", foodH.CreateOrder)
			pr.Get("/orders/{id}", foodH.GetOrder)
			pr.Post("/orders/{id}/cancel", foodH.CancelOrder)

			// Parcels
			pr.With(mapsLimiter.Middleware).Post("/parcels/estimate", parcelsH.Estimate)
			pr.Post("/parcels", parcelsH.Create)
			pr.Get("/parcels/{id}", parcelsH.Get)

			// Rentals
			pr.Post("/rentals", rentalsH.Create)
			pr.Post("/rentals/{id}/return", rentalsH.ReturnCar)
			pr.Post("/rentals/{id}/cancel", rentalsH.Cancel)

			// Intercity
			pr.Post("/intercity/seats/hold", intercityH.HoldSeat)
			pr.Post("/intercity/tickets", intercityH.BookTicket)
			pr.Post("/intercity/tickets/{id}/cancel", intercityH.CancelTicket)

			// Flights
			pr.Post("/flights/bookings", flightsH.Book)
			pr.Get("/flights/bookings/{pnr}", flightsH.GetBooking)
			pr.Post("/flights/bookings/{pnr}/change", flightsH.ChangeBooking)
			pr.Post("/flights/bookings/{pnr}/cancel", flightsH.CancelBooking)

			// Driver & Courier
			pr.Group(func(dr chi.Router) {
				dr.Use(auth.RequireRole("driver", "courier", "admin"))
				dr.Get("/driver/profile", driverH.Profile)
				dr.Post("/driver/availability", driverH.SetAvailability)
				dr.Get("/driver/jobs", driverH.Jobs)
				dr.Post("/driver/rides/{id}/accept", driverH.AcceptRide)
				dr.Post("/driver/rides/{id}/decline", driverH.DeclineRide)
				dr.Post("/driver/rides/{id}/arrive", driverH.ArriveRide)
				dr.Post("/driver/rides/{id}/start", driverH.StartRide)
				dr.Post("/driver/rides/{id}/complete", driverH.CompleteRide)
				dr.Post("/driver/orders/{id}/accept", driverH.AcceptOrder)
				dr.Post("/driver/orders/{id}/pickup", driverH.PickupOrder)
				dr.Post("/driver/orders/{id}/deliver", driverH.DeliverOrder)
				dr.Post("/driver/parcels/{id}/accept", driverH.AcceptParcel)
				dr.Post("/driver/parcels/{id}/pickup", driverH.PickupParcel)
				dr.Post("/driver/parcels/{id}/deliver", driverH.DeliverParcel)
				dr.Get("/driver/earnings", driverH.Earnings)
				dr.Post("/driver/payouts", driverH.Payout)
				dr.Get("/driver/documents", driverH.Documents)
			})

			// Partner (Restaurant & Rental)
			pr.Group(func(pt chi.Router) {
				pt.Use(auth.RequireRole("restaurant", "rental_partner", "admin"))
				pt.Get("/partner/restaurant/overview", partnerH.RestaurantOverview)
				pt.Post("/partner/restaurant/orders/{id}/status", partnerH.UpdateOrderStatus)
				pt.Post("/partner/restaurant/menu", partnerH.AddMenuItem)
				pt.Post("/partner/restaurant/menu/{id}/toggle", partnerH.ToggleMenuItem)
				pt.Get("/partner/rental/overview", partnerH.RentalOverview)
			})

			// Admin
			pr.Group(func(ad chi.Router) {
				ad.Use(auth.RequireRole("admin"))
				ad.Get("/admin/kpis", adminH.KPIs)
				ad.Get("/admin/live-trips", adminH.LiveTrips)
				ad.Get("/admin/approvals", adminH.Approvals)
				ad.Post("/admin/approvals/{id}/decision", adminH.DecideApproval)
				ad.Get("/admin/users", adminH.Users)
				ad.Get("/admin/pricing", adminH.PricingRules)
				ad.Patch("/admin/pricing/{id}", adminH.UpdatePricingRule)
				ad.Get("/admin/coupons", adminH.Coupons)
				ad.Post("/admin/coupons", adminH.CreateCoupon)
				ad.Get("/admin/audit-logs", adminH.AuditLogs)
				ad.Get("/admin/reports/export.csv", adminH.ExportCSV)
			})
		})
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("[ANDIAMO] API listening on http://localhost:%s (docs at /docs)", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

func roomAccess(pool *pgxpool.Pool) ws.RoomAuthorizer {
	return func(userID string, roles []string, room string) bool {
		if room == "admin:live" {
			return auth.HasRole(roles, "admin")
		}
		if room == "driver:dispatch" {
			return auth.HasRole(roles, "driver") || auth.HasRole(roles, "courier") || auth.HasRole(roles, "admin")
		}
		kind, id, ok := strings.Cut(room, ":")
		if !ok || len(id) != 36 {
			return false
		}
		var query string
		switch kind {
		case "ride":
			query = `SELECT EXISTS(SELECT 1 FROM rides r LEFT JOIN drivers d ON d.id=r.driver_id WHERE r.id=$1 AND (r.customer_id=$2 OR d.user_id=$2))`
		case "order":
			query = `SELECT EXISTS(SELECT 1 FROM orders o JOIN restaurants s ON s.id=o.restaurant_id LEFT JOIN drivers d ON d.id=o.courier_id WHERE o.id=$1 AND (o.customer_id=$2 OR d.user_id=$2 OR s.partner_user_id=$2))`
		case "parcel":
			query = `SELECT EXISTS(SELECT 1 FROM parcels p LEFT JOIN drivers d ON d.id=p.courier_id WHERE p.id=$1 AND (p.sender_id=$2 OR d.user_id=$2))`
		default:
			return false
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		var permitted bool
		return pool.QueryRow(ctx, query, id, userID).Scan(&permitted) == nil && permitted
	}
}
