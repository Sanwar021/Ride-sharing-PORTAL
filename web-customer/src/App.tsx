import React, { useEffect, useState } from 'react';
import { Route, Routes, Link, useLocation, useNavigate } from 'react-router-dom';
import {
  Car, Bike, Utensils, Package, KeyRound, Train, Plane,
  Wallet, History, LifeBuoy, Bell, LogOut, User, ArrowRight,
} from 'lucide-react';
import { ApiClient, AuthScreen, AuthUser, Badge, Button, Card, CurrencyCode, CurrencySwitcher, DemoRate, PlaceAutocomplete, ThemeToggle, formatMoney } from '@andiamo/shared-ui';
import { RidesPage } from './pages/RidesPage';
import { ShareTripPage } from './pages/ShareTripPage';
import { FoodPage } from './pages/FoodPage';
import { ParcelsPage } from './pages/ParcelsPage';
import { RentalsPage } from './pages/RentalsPage';
import { IntercityPage } from './pages/IntercityPage';
import { FlightsPage } from './pages/FlightsPage';
import { HistoryPage, NotificationsPage, ProfilePage, SupportPage, WalletPage } from './pages/AccountPages';

export const api = new ApiClient('andiamo_customer');

export default function App() {
  const [user, setUser] = useState<AuthUser | null>(() => api.getStoredUser());
  const [currency, setCurrency] = useState<CurrencyCode>(() => (api.getStoredUser()?.preferred_currency as CurrencyCode) || 'BDT');
  const [rates, setRates] = useState<DemoRate[]>([]);
  const loc = useLocation();
  const navigate = useNavigate();

  useEffect(() => {
    api.request<DemoRate[]>('/exchange-rates').then(setRates).catch(() => {});
  }, []);

  if (loc.pathname.startsWith('/share/')) {
    return (
      <div className="min-h-screen bg-[var(--color-bg)] text-[var(--color-ink)] p-4 max-w-2xl mx-auto">
        <Routes>
          <Route path="/share/:token" element={<ShareTripPage />} />
        </Routes>
      </div>
    );
  }

  if (!user) {
    return (
      <AuthScreen
        api={api}
        appTitle="Every Journey, One App"
        appSubtitle="Sign in to book rides, food, parcels, rentals, intercity & flights."
        demoAccounts={[
          { label: 'Demo Customer (Amina)', email: 'customer@andiamo.demo', password: 'Andiamo@2026' },
        ]}
        onSuccess={(u) => {
          setUser(u);
          setCurrency((u.preferred_currency as CurrencyCode) || 'BDT');
        }}
      />
    );
  }

  const logout = async () => {
    await api.request('/auth/logout', { method: 'POST', body: JSON.stringify({ refresh_token: api.getRefreshToken() }) }).catch(() => {});
    api.clearSession();
    setUser(null);
  };

  const primaryMobility = [
    { to: '/rides?type=car', label: 'Car Ride', icon: Car, desc: 'Economy, Premier & XL sedans with live driver tracking' },
    { to: '/rides?type=bike', label: 'Bike Ride', icon: Bike, desc: 'Fast city moto dispatch with trip-start OTP' },
  ];

  const travelAndDaily = [
    { to: '/food', label: 'Food', icon: Utensils, desc: '25 curated kitchens' },
    { to: '/parcels', label: 'Parcel', icon: Package, desc: 'Same-day OTP courier' },
    { to: '/rentals', label: 'Car Rental', icon: KeyRound, desc: '30 fleet vehicles' },
    { to: '/intercity', label: 'Intercity', icon: Train, desc: 'Bus, rail & transfer' },
    { to: '/flights', label: 'Flights', icon: Plane, desc: 'Simulated air search' },
  ];

  return (
    <div className="min-h-screen bg-[var(--color-bg)] text-[var(--color-ink)] pb-24 md:pb-10">
      <header className="sticky top-0 z-30 bg-[var(--color-surface)]/95 backdrop-blur border-b border-[var(--color-line)]">
        <div className="max-w-6xl mx-auto px-4 h-16 flex items-center justify-between gap-2">
          <Link to="/" className="flex items-center gap-2.5 no-underline text-[var(--color-ink)] shrink-0">
            <span className="w-9 h-9 rounded-[12px] bg-[var(--color-primary)] text-white font-display font-bold flex items-center justify-center text-lg">A</span>
            <div>
              <span className="font-display font-semibold text-lg leading-none block">ANDIAMO</span>
              <span className="hidden sm:block text-[10px] uppercase tracking-[0.18em] text-[var(--color-muted)]">Every journey, one app</span>
            </div>
          </Link>

          <nav aria-label="Desktop navigation" className="hidden lg:flex items-center gap-1">
            {[
              { to: '/rides', label: 'Rides' },
              { to: '/food', label: 'Food' },
              { to: '/parcels', label: 'Parcels' },
              { to: '/rentals', label: 'Rentals' },
              { to: '/intercity', label: 'Intercity' },
              { to: '/flights', label: 'Flights' },
              { to: '/history', label: 'Activity' },
              { to: '/support', label: 'Support' },
            ].map((n) => (
              <Link
                key={n.to}
                to={n.to}
                className={`px-3 py-2 rounded-[10px] text-xs font-medium no-underline whitespace-nowrap ${
                  loc.pathname === n.to ? 'bg-[var(--color-primary-soft)] text-[var(--color-primary)] font-semibold' : 'text-[var(--color-muted)] hover:text-[var(--color-ink)]'
                }`}
              >
                {n.label}
              </Link>
            ))}
          </nav>

          <div className="flex items-center gap-1.5 sm:gap-2">
            <CurrencySwitcher value={currency} onChange={setCurrency} />
            <ThemeToggle />
            <Link to="/wallet" className="hidden sm:inline-flex items-center gap-1.5 px-3 min-h-[44px] rounded-[12px] bg-[var(--color-primary-soft)] text-[var(--color-primary)] text-xs font-semibold tabular-nums no-underline">
              <Wallet className="w-4 h-4" strokeWidth={1.75} />
              {formatMoney(user.wallet_balance_minor, 'BDT', currency, rates)}
            </Link>
            <Link to="/profile" aria-label="Profile & Settings" className="hidden sm:flex min-w-[44px] min-h-[44px] rounded-[12px] border border-[var(--color-line)] bg-[var(--color-surface)] text-[var(--color-ink)] items-center justify-center hover:bg-[var(--color-primary-soft)]">
              <User className="w-4 h-4" strokeWidth={1.75} />
            </Link>
            <Button variant="ghost" size="sm" onClick={logout} aria-label="Sign out" className="px-3">
              <LogOut className="w-4 h-4" strokeWidth={1.75} />
            </Button>
          </div>
        </div>
      </header>

      <main className="max-w-6xl mx-auto px-4 py-6">
        <Routes>
          <Route path="/" element={
            <div className="flex flex-col gap-7">
              <section className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-stretch">
                <Card elevated className="lg:col-span-8 flex flex-col justify-between gap-5 border-[var(--color-line)]">
                  <div>
                    <Badge tone="oro" className="mb-3">Buongiorno, {user.full_name.split(' ')[0]}</Badge>
                    <h1 className="font-display text-3xl sm:text-4xl font-semibold leading-tight">Where are we going today?</h1>
                    <p className="text-sm text-[var(--color-muted)] mt-2 max-w-xl">
                      One account and one unified wallet across seven mobility, courier, dining, and travel services in Dhaka, Rome, and New York.
                    </p>
                  </div>
                  <div className="flex flex-col gap-3 pt-2">
                    <div className="max-w-md">
                      <PlaceAutocomplete
                        api={api}
                        placeholder="Where to? Search Dhaka, Rome, or New York..."
                        onSelect={(pl) => navigate(`/rides?type=car&dest_lat=${pl.lat}&dest_lng=${pl.lng}&dest_name=${encodeURIComponent(pl.name)}`)}
                      />
                    </div>
                    <div className="flex flex-wrap gap-2.5">
                      <Link to="/rides?type=car" className="no-underline"><Button>Book a Ride <ArrowRight className="w-4 h-4" /></Button></Link>
                      <Link to="/food" className="no-underline"><Button variant="secondary">Order Food</Button></Link>
                      <Link to="/flights" className="no-underline"><Button variant="ghost">Search Flights</Button></Link>
                    </div>
                  </div>
                </Card>

                <Card elevated tone="primary" className="lg:col-span-4 flex flex-col justify-between gap-4">
                  <div>
                    <span className="text-[11px] font-semibold uppercase tracking-[0.16em] text-white/75 block">Unified Wallet</span>
                    <div className="font-display text-3xl font-semibold tabular-nums mt-1">
                      {formatMoney(user.wallet_balance_minor, 'BDT', currency, rates)}
                    </div>
                    <p className="text-xs text-white/75 mt-1">Shared across rides, food, parcels, rentals, intercity & flights.</p>
                  </div>
                  <div className="flex gap-2">
                    <Link to="/wallet" className="no-underline flex-1">
                      <Button variant="oro" className="w-full">Manage Wallet</Button>
                    </Link>
                    <Link to="/profile" className="no-underline">
                      <Button variant="ghost" className="bg-white/10 text-white border-white/20 hover:bg-white/20">Promos</Button>
                    </Link>
                  </div>
                </Card>
              </section>

              <section aria-label="City Mobility">
                <h2 className="font-display text-xl font-semibold mb-3">On-Demand Mobility</h2>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                  {primaryMobility.map((s) => {
                    const Icon = s.icon;
                    return (
                      <Link key={s.label} to={s.to} className="no-underline">
                        <Card className="h-full hover:border-[var(--color-primary)] transition-all flex items-center gap-4">
                          <div className="w-12 h-12 rounded-[14px] bg-[var(--color-primary-soft)] text-[var(--color-primary)] flex items-center justify-center shrink-0">
                            <Icon className="w-6 h-6" strokeWidth={1.75} />
                          </div>
                          <div className="flex-1 min-w-0">
                            <div className="font-display font-semibold text-base text-[var(--color-ink)]">{s.label}</div>
                            <div className="text-xs text-[var(--color-muted)] mt-0.5">{s.desc}</div>
                          </div>
                          <ArrowRight className="w-4 h-4 text-[var(--color-muted)] shrink-0" />
                        </Card>
                      </Link>
                    );
                  })}
                </div>
              </section>

              <section aria-label="Delivery and Travel">
                <h2 className="font-display text-xl font-semibold mb-3">Delivery, Rentals & Travel</h2>
                <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 gap-3">
                  {travelAndDaily.map((s) => {
                    const Icon = s.icon;
                    return (
                      <Link key={s.label} to={s.to} className="no-underline">
                        <Card className="h-full hover:border-[var(--color-primary)] transition-all flex flex-col gap-3">
                          <div className="w-10 h-10 rounded-[12px] bg-[var(--color-primary-soft)] text-[var(--color-primary)] flex items-center justify-center">
                            <Icon className="w-5 h-5" strokeWidth={1.75} />
                          </div>
                          <div>
                            <div className="font-semibold text-sm text-[var(--color-ink)]">{s.label}</div>
                            <div className="text-xs text-[var(--color-muted)] mt-0.5">{s.desc}</div>
                          </div>
                        </Card>
                      </Link>
                    );
                  })}
                </div>
              </section>
            </div>
          } />
          <Route path="/rides" element={<RidesPage currency={currency} />} />
          <Route path="/food" element={<FoodPage currency={currency} />} />
          <Route path="/parcels" element={<ParcelsPage currency={currency} />} />
          <Route path="/rentals" element={<RentalsPage currency={currency} />} />
          <Route path="/intercity" element={<IntercityPage currency={currency} />} />
          <Route path="/flights" element={<FlightsPage currency={currency} />} />
          <Route path="/wallet" element={<WalletPage currency={currency} onBalanceChange={(bal) => setUser({ ...user, wallet_balance_minor: bal })} />} />
          <Route path="/history" element={<HistoryPage currency={currency} />} />
          <Route path="/notifications" element={<NotificationsPage />} />
          <Route path="/support" element={<SupportPage />} />
          <Route path="/profile" element={<ProfilePage user={user} onUserUpdate={(u) => { setUser(u); setCurrency(u.preferred_currency); }} />} />
        </Routes>
      </main>

      <nav aria-label="Mobile navigation" className="md:hidden fixed bottom-0 inset-x-0 bg-[var(--color-surface)] border-t border-[var(--color-line)] flex justify-around py-1.5 z-30">
        {[
          { to: '/', label: 'Home', icon: Car },
          { to: '/history', label: 'Activity', icon: History },
          { to: '/wallet', label: 'Wallet', icon: Wallet },
          { to: '/profile', label: 'Profile', icon: User },
          { to: '/support', label: 'Support', icon: LifeBuoy },
        ].map((item) => {
          const Icon = item.icon;
          const active = loc.pathname === item.to;
          return (
            <Link key={item.to} to={item.to} className={`flex flex-col items-center justify-center min-w-[56px] min-h-[44px] text-[11px] no-underline ${active ? 'text-[var(--color-primary)] font-semibold' : 'text-[var(--color-muted)]'}`}>
              <Icon className="w-5 h-5 mb-0.5" strokeWidth={1.75} />
              {item.label}
            </Link>
          );
        })}
      </nav>
    </div>
  );
}
