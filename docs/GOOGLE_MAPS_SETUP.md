# Google Maps setup and current verification

All four Vite apps now read the root `.env`. Only `VITE_` variables are exposed to the browser; keep the server key in `GOOGLE_MAPS_SERVER_KEY`.

1. In your Google Cloud project, enable Maps JavaScript API, Places API (New), and Routes API with account-owner billing authorization.
2. Create a browser key restricted to Maps JavaScript API and HTTP referrers `http://127.0.0.1:5173/*` through port 5176, plus each equivalent localhost URL.
3. Create a separate server key restricted to Places API (New) and Routes API, with appropriate server IP restrictions.
4. Set `VITE_GOOGLE_MAPS_BROWSER_KEY` and `GOOGLE_MAPS_SERVER_KEY` in the ignored root `.env`; set both `VITE_MAPS_PROVIDER=auto` and `MAPS_PROVIDER=auto`.
5. Restart the four Vite apps and backend. Check browser map attribution, select a place, request a route, and confirm the actual response provider. Configuration diagnostics alone do not prove a successful API call.
6. Configure quotas and budget alerts. Alerts do not cap spending.

No keys were supplied, so live Google Maps/Places/Routes verification is BLOCKED. Local fallback remains available. Do not paste keys into source or commit `.env`.

Changes: root environment loading, ten-second browser loader timeout, late authentication failure fallback, safe plain-text marker popups, and failed place-detail selection handling.

Pricing correction: the existing Place Details field mask includes `displayName`, which triggers the Pro SKU, not Essentials. See https://developers.google.com/maps/documentation/places/web-service/place-details and https://developers.google.com/maps/documentation/places/web-service/usage-and-billing . Browser loading/error guidance: https://developers.google.com/maps/documentation/javascript/load-maps-js-api and https://developers.google.com/maps/documentation/javascript/error-messages .

Production builds passed after these changes. Full screen coverage, provider-content isolation on fallback, and live provider verification remain unfinished; earlier broad PASS reports must not be used to establish these checks.
