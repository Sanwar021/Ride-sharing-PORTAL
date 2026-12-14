import React, { useEffect, useState } from 'react';
import { Route, Routes, Link, useLocation, useNavigate } from 'react-router-dom';
import {
  Car, Bike, Utensils, Package, KeyRound, Train, Plane,
  Wallet, History, LifeBuoy, Bell, LogOut, User, ArrowRight,
} from 'lucide-react';
import { ApiClient, AuthScreen, AuthUser, Badge, Button, Card, CurrencyCode, CurrencySwitcher, DemoRate, PlaceAutocomplete, ThemeToggle, formatMoney } from '@andiamo/shared-ui';
import { Landing } from './Landing';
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

  if (!user && loc.pathname === "/") return <Landing/>;
  if (!user) {
    return (
      <>
      <Link className="auth-back" to="/">&larr; ANDIAMO</Link>
      <AuthScreen
        api={api}
        appTitle="Every Journey, One App"
        appSubtitle="Sign in to book rides, food, parcels, rentals, intercity & flights."
        demoAccounts={[
          { label: 'Demo Customer (Amina)', email: 'customer@andiamo.demo', password: 'Andiamo@2026' },
        ]}
        onSuccess={(u) => {
          if(loc.pathname==="/login")navigate("/",{replace:true});
          setUser(u);
          setCurrency((u.preferred_currency as CurrencyCode) || 'BDT');
        }}
      />
      </>
    );
  }

  const logout = async () => {
    await api.request('/auth/logout', { method: 'POST', body: JSON.stringify({ refresh_token: api.getRefreshToken() }) }).catch(() => {});
    api.clearSession();
    setUser(null);navigate("/");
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
    <div className="min-h-screen bg-[var(--color-bg)] text-[var(--color-ink)] pb-24 lg:pb-10">
      <header className="sticky top-0 z-30 bg-[var(--color-surface)]/95 backdrop-blur border-b border-[var(--color-line)]">
        <div className="max-w-6xl mx-auto px-4 h-16 flex items-center justify-between gap-2">
          <Link to="/" className="flex items-center gap-2.5 no-underline text-[var(--color-ink)] shrink-0">
            <strong className="brand-name">ANDIAMO</strong>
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
            <div className="hub">
              <section className="start-trip">
                <p>Hi, {user.full_name.split(' ')[0]}</p>
                <h1>Where are we going today?</h1>
                <PlaceAutocomplete api={api} placeholder="Where to?" onSelect={pl=>navigate('/rides?type=car',{state:{destination:pl}})}/>
                <Link to="/rides?type=car">Book a Ride <ArrowRight size={18}/></Link>
              </section>
              <img className="hub-photo" src="/motion.png" alt="Black sedan on a city street"/>
              <section className="quick-services"><h2>Services</h2><div>
                {[...primaryMobility,...travelAndDaily].map(({to,icon:Icon,label,desc})=>
                  <Link key={label} to={to} title={desc}><span><Icon size={29} strokeWidth={1.7}/></span>{label}</Link>)}
              </div></section>
              <section className="balance">
                <Wallet/><Link to="/wallet"><small>Unified Wallet</small><strong>{formatMoney(user.wallet_balance_minor,'BDT',currency,rates)}</strong></Link>
                <Link to="/profile">Promos</Link>
                <Link to="/wallet">Manage Wallet <ArrowRight size={17}/></Link>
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

      <nav aria-label="Mobile navigation" className="lg:hidden fixed bottom-0 inset-x-0 bg-[var(--color-surface)] border-t border-[var(--color-line)] flex justify-around py-1.5 z-30">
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
