package docs

import (
	"net/http"
)

func OpenAPIJSON(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(openAPISpec))
}

func SwaggerUI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <title>ANDIAMO API Docs</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.ui = SwaggerUIBundle({ url: '/openapi.json', dom_id: '#swagger-ui' });
  </script>
</body>
</html>`))
}

const openAPISpec = `{
  "openapi": "3.0.3",
  "info": {
    "title": "ANDIAMO Multi-Service Mobility & Travel API",
    "version": "1.0.0",
    "description": "Localhost demonstration API. Payments, flights, routing, and OTP run via local simulators."
  },
  "servers": [{ "url": "http://localhost:8080/api/v1" }],
  "components": {
    "securitySchemes": {
      "bearerAuth": { "type": "http", "scheme": "bearer", "bearerFormat": "JWT" }
    }
  },
  "paths": {
    "/auth/register": { "post": { "summary": "Register customer account" } },
    "/auth/login": { "post": { "summary": "Login with email/phone and password" } },
    "/auth/otp/request": { "post": { "summary": "Request simulated SMS OTP" } },
    "/auth/otp/verify": { "post": { "summary": "Verify OTP and sign in" } },
    "/auth/refresh": { "post": { "summary": "Rotate refresh token" } },
    "/auth/me": { "get": { "summary": "Get current user", "security": [{"bearerAuth": []}] } },
    "/cities": { "get": { "summary": "List seeded cities" } },
    "/places": { "get": { "summary": "Search seeded places" } },
    "/wallet": { "get": { "summary": "Get wallet balance and ledger", "security": [{"bearerAuth": []}] } },
    "/wallet/topup": { "post": { "summary": "Simulated wallet top-up", "security": [{"bearerAuth": []}] } },
    "/rides/estimate": { "post": { "summary": "Estimate car/bike ride fare and route", "security": [{"bearerAuth": []}] } },
    "/rides": { "post": { "summary": "Request a ride and start dispatch/simulator", "security": [{"bearerAuth": []}] } },
    "/restaurants": { "get": { "summary": "Discover restaurants" } },
    "/orders": { "post": { "summary": "Place food order", "security": [{"bearerAuth": []}] } },
    "/parcels": { "post": { "summary": "Create parcel shipment", "security": [{"bearerAuth": []}] } },
    "/rentals/cars": { "get": { "summary": "Search rental fleet" } },
    "/rentals": { "post": { "summary": "Book rental car (concurrency safe)", "security": [{"bearerAuth": []}] } },
    "/intercity/routes": { "get": { "summary": "List intercity bus/train/private routes" } },
    "/intercity/tickets": { "post": { "summary": "Book intercity ticket or traveler parcel", "security": [{"bearerAuth": []}] } },
    "/flights/search": { "get": { "summary": "Search simulated flights" } },
    "/flights/bookings": { "post": { "summary": "Book simulated flight and issue PNR", "security": [{"bearerAuth": []}] } },
    "/admin/kpis": { "get": { "summary": "Admin KPIs", "security": [{"bearerAuth": []}] } }
  }
}`
