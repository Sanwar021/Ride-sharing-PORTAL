# Responsive and release QA plan

Preserve React, Vite, Tailwind, shared semantic tokens, routes and business behavior.

Test customer routes /, /rides, /food, /parcels, /rentals, /intercity, /flights, /wallet, /history, /notifications, /support, /profile and authenticated driver, admin, and partner views.

Viewport matrix: 320x740, 360x800, 390x844, 430x900, 768x1024, 1024x768, 1280x900, 1440x900, 1920x1080. Exercise light and dark themes. Measure document overflow and capture failures before fixes. Inspect representative rendered screenshots. Verify navigation, form sizing, keyboard focus, dialogs and touch targets.

Run existing Go integration/security/concurrency tests, Playwright smoke suite, production build and available type/lint commands. Keep test coverage distinct from full workflow coverage. Live Google checks require credentials; local results cannot establish live provider success.

Audit security boundaries, dependencies, secret exposure, realtime recovery and complete service journeys separately; record unexecuted requirements as unverified, never PASS. Preserve existing data and running services.
