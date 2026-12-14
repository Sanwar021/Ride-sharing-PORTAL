# ANDIAMO — Design System & Component Guide

## 1. Brand Philosophy
Italian editorial elegance paired with US consumer clarity: calm, high-contrast, generous whitespace, and zero decorative clutter.

## 2. Semantic Color Tokens (`shared-ui/src/tokens.css`)

| Token | Light | Dark | Usage |
|---|---|---|---|
| `--color-primary` | `#0F3D2E` (Verde Bosco) | `#2E8B69` | Primary CTAs, active tabs, map route line |
| `--color-primary-soft` | `#E3EEE8` (Verde Mist) | `#153127` | Selected chips, secondary buttons, status pills |
| `--color-bg` | `#F7F4EE` (Ivory) | `#0D1110` | App canvas background |
| `--color-surface` | `#FFFFFF` | `#151B19` | Cards, sheets, headers, inputs |
| `--color-ink` | `#0E0F11` | `#F4F2EC` | Primary text |
| `--color-muted` | `#5C6066` | `#A3AAA7` | Metadata, labels, secondary copy (WCAG AA on Ivory & Surface) |
| `--color-line` | `#E6E2D9` | `#28332F` | 1px hairlines and dividers |
| `--color-accent` | `#C9A24B` (Oro) | `#D9B45C` | Restrained premium emphasis, focus-visible ring, simulated badges |
| `--color-danger` | `#D62F2F` (Rosso Corsa) | `#EF4E4E` | Destructive actions, SOS, validation errors |
| `--color-success` | `#1F9D63` | `#29B875` | Completed/verified states |
| `--color-warning` | `#B8790E` | `#F0AA2E` | Pending/caution states |

## 3. Typography & Spacing
- **Display**: `Fraunces` (`font-display`) for screen titles, section headers, and hero numerals.
- **Interface**: `Inter` for labels, forms, body text, and tables.
- **Numerals**: `.tabular-nums` (`font-variant-numeric: tabular-nums`) on all prices, times, OTPs, and KPIs.
- **Spacing**: 8-point grid (`8, 16, 24, 32, 48px`) with 4px adjustments (`4, 12, 20px`).
- **Radii**: `12px` (buttons/inputs), `16px` (cards/maps), `24px` (bottom sheets/dialogs).
- **Icons**: `lucide-react` with `strokeWidth={1.75}`.

## 4. Shared Components (`@andiamo/shared-ui`)
- **Controls**: `Button` (min-height `44px`, 5 variants, loading spinner), `Input`, `Select`, `Tabs`, `ThemeToggle`, `CurrencySwitcher`.
- **Feedback & Overlays**: `Badge`, `SimulatedBadge`, `StatusStepper`, `Skeleton`, `EmptyState`, `ErrorState`, `BottomSheet`, `ConfirmDialog`, `LiveAnnouncer` (`aria-live="polite"`).
- **Domain**: `MapView` (Leaflet + OSM), `AuthScreen` (Password, Phone OTP, Sign Up).
- **Tailwind v4 Integration**: Every app `src/index.css` includes `@source "../../shared-ui/src";` so all shared component utility classes compile into every app bundle.
