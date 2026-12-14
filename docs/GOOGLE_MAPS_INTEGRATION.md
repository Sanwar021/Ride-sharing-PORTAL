# Google Maps deployment notes

See [setup](GOOGLE_MAPS_SETUP.md) for separate key restrictions and account steps. The development server currently reports local. Google verification requires both keys. Browser key restrictions must cover each permitted origin individually. Limit server key use to Places API (New) and Routes API and restrict source IPs. Quota alerts alone cannot cap spending.

|Service|Billing assumption|Example monthly volume for 1,000 journeys|
|---|---|---|
|Maps JavaScript API|Dynamic Maps per map load|2,000 loads at two views each|
|Places API (New)|Autocomplete Requests and Place Details Pro due to displayName|8,000 predictions and 2,000 details before session adjustments|
|Routes API|Compute Routes Essentials for basic DRIVE|1,000 previews before retries|

These are illustrative volumes. Check [current pricing](https://developers.google.com/maps/billing-and-pricing/pricing), [Places session billing](https://developers.google.com/maps/documentation/places/web-service/usage-and-billing) and [Routes quotas](https://developers.google.com/maps/documentation/routes/usage-and-billing) against the billing account. No AI or geocoding service required.

Search sends query, city bias and session token. Details send the place ID. Routes send coordinates on estimates. The app uses simulated Haversine distance scaled by 1.28 for fares, rounded to hundredths of km with an 0.8 km minimum. Ride distance charge truncates fractional minor units, surge rounds half up, and tax truncates. The server recalculates at booking and saves the accepted amount. WebSocket updates and tracking polls do not reprice or request Google routes. Google guidance is for driving, including on bike previews.

Keep Google attribution visible. Local maps omit route geometry. A configured browser loader failure shows text fallback. Before enabling external use, review [Places policies](https://developers.google.com/maps/documentation/places/web-service/policies) and [Routes policies](https://developers.google.com/maps/documentation/routes/policies). Mixed browser/server settings, persisted address provenance, attribution of suggestions, retention and regional terms still require review. Keep both providers local until resolved.
