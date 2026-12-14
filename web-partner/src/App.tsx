import React, { useEffect, useState } from 'react';
import { LogOut, Store, KeyRound, Plus } from 'lucide-react';
import { ApiClient, AuthScreen, AuthUser, Badge, Button, Card, EmptyState, Input, MapView, Select, Tabs, ThemeToggle, formatMoney } from '@andiamo/shared-ui';

export const api = new ApiClient('andiamo_partner');

export default function App() {
  const [user, setUser] = useState<AuthUser | null>(() => api.getStoredUser());
  const [tab, setTab] = useState<'orders' | 'menu'>('orders');
  const [restData, setRestData] = useState<any>(null);
  const [rentalData, setRentalData] = useState<any>(null);
  const [showKitchen,setShowKitchen]=useState(false);
  const [branch,setBranch]=useState(0);
  const [itemName, setItemName] = useState('');
  const [itemCat, setItemCat] = useState('Mains');
  const [itemPrice, setItemPrice] = useState('450');
  const [err, setErr] = useState('');

  const isRest = user?.roles.includes('restaurant');
  const isRental = user?.roles.includes('rental_partner');

  const load = async () => {
    if (!user) return;
    try {
      if (isRest) setRestData(await api.request('/partner/restaurant/overview'));
      if (isRental) setRentalData(await api.request('/partner/rental/overview'));
    } catch (e: any) {
      setErr(e.message);
    }
  };

  useEffect(() => {
    load();
    const t = setInterval(load, 6000);
    return () => clearInterval(t);
  }, [user?.id]);

  if (!user) {
    return (
      <AuthScreen
        api={api}
        appTitle="Partner Operations Panel"
        appSubtitle="Manage your restaurant kitchen orders & menu, or rental car fleet."
        demoAccounts={[
          { label: 'Restaurant Partner (Marco)', email: 'restaurant@andiamo.demo', password: 'Andiamo@2026' },
          { label: 'Rental Fleet Partner (Nadia)', email: 'rental@andiamo.demo', password: 'Andiamo@2026' },
        ]}
        onSuccess={setUser}
      />
    );
  }

  const updateOrderStatus = async (id: string, status: string) => {
    setErr('');
    try {
      await api.request(`/partner/restaurant/orders/${id}/status`, { method: 'POST', body: JSON.stringify({ status }) });
      load();
    } catch (e: any) {
      setErr(e.message);
    }
  };

  const addMenuItem = async (e: React.FormEvent) => {
    e.preventDefault();
    await api.request('/partner/restaurant/menu', {
      method: 'POST',
      body: JSON.stringify({ category: itemCat, name: itemName, description: 'Chef special', price_minor: Math.round(Number(itemPrice) * 100) }),
    });
    setItemName('');
    load();
  };

  const toggleMenu = async (id: string) => {
    await api.request(`/partner/restaurant/menu/${id}/toggle`, { method: 'POST' });
    load();
  };

  const logout = async () => {
    await api.request('/auth/logout', { method: 'POST', body: JSON.stringify({ refresh_token: api.getRefreshToken() }) }).catch(() => {});
    api.clearSession();
    setUser(null);
  };

  const totalRestEarnings = restData?.orders?.reduce((s: number, o: any) => (o.status !== 'cancelled' ? s + o.total_minor : s), 0) || 0;

  return (
    <div className="min-h-screen bg-[var(--color-bg)] text-[var(--color-ink)]">
      <header className="sticky top-0 z-20 bg-[var(--color-surface)]/95 backdrop-blur border-b border-[var(--color-line)] px-4 sm:px-6 h-16 flex items-center justify-between gap-2">
        <div className="flex items-center gap-2.5 min-w-0">
          <div className="w-9 h-9 rounded-[12px] bg-[var(--color-primary)] text-[var(--on-primary)] flex items-center justify-center shrink-0">
            {isRest ? <Store className="w-5 h-5" strokeWidth={1.75} /> : <KeyRound className="w-5 h-5" strokeWidth={1.75} />}
          </div>
          <div className="min-w-0">
            <span className="font-display font-semibold text-base block leading-none truncate">ANDIAMO Partner</span>
            <span className="text-[10px] uppercase tracking-[0.16em] text-[var(--color-muted)]">{isRest ? 'Restaurant Kitchen' : 'Rental Fleet'}</span>
          </div>
        </div>
        <div className="flex items-center gap-2 shrink-0">
          <span className="hidden sm:inline text-xs text-[var(--color-muted)]">{user.full_name}</span>
          <ThemeToggle />
          <Button variant="ghost" size="sm" onClick={logout} aria-label="Sign out"><LogOut className="w-4 h-4" /></Button>
        </div>
      </header>

      <main className="max-w-7xl mx-auto p-4 sm:p-6 flex flex-col gap-6">
        {err && <div role="alert" className="p-3.5 rounded-[12px] bg-[var(--color-danger-soft)] text-[var(--color-danger)] text-sm">{err}</div>}

        {isRest && restData && (
          <>
            <div className="grid grid-cols-2 sm:grid-cols-3 gap-4">
              <Card>
                <span className="text-[11px] font-semibold uppercase tracking-wider text-[var(--color-muted)]">Total Orders</span>
                <div className="font-display text-2xl font-semibold tabular-nums mt-1">{restData.orders.length}</div>
              </Card>
              <Card>
                <span className="text-[11px] font-semibold uppercase tracking-wider text-[var(--color-muted)]">Menu Items</span>
                <div className="font-display text-2xl font-semibold tabular-nums mt-1">{restData.menu.length}</div>
              </Card>
              <Card className="col-span-2 sm:col-span-1">
                <span className="text-[11px] font-semibold uppercase tracking-wider text-[var(--color-muted)]">Gross Order Volume</span>
                <div className="font-display text-2xl font-semibold tabular-nums mt-1">{formatMoney(totalRestEarnings, 'BDT', 'BDT')}</div>
              </Card>
            </div>

            {restData.branches?.[branch] && <details open={showKitchen} onToggle={event=>setShowKitchen(event.currentTarget.open)} className="rounded-2xl bg-[var(--color-surface)] p-4">
              <summary className="min-h-[44px] cursor-pointer py-3 font-semibold">Kitchen locations</summary>
              <Select label="Kitchen" value={branch} onChange={e=>setBranch(Number(e.target.value))}>{restData.branches.map((b:any,i:number)=><option key={i} value={i}>{b.name} &middot; {b.address}</option>)}</Select>
              {showKitchen && <MapView className="mt-3" center={[restData.branches[branch].lat,restData.branches[branch].lng]} markers={[{...restData.branches[branch],label:restData.branches[branch].name,tone:'restaurant'}]} />}
            </details>}
            <Tabs
              items={[
                { id: 'orders', label: 'Live Kitchen Orders', badge: restData.orders.length },
                { id: 'menu', label: 'Menu & Availability', badge: restData.menu.length },
              ]}
              activeId={tab}
              onChange={(id) => setTab(id as any)}
            />

            {tab === 'orders' && (
              <section>
                <h1 className="font-display text-2xl font-semibold mb-3">Live Kitchen Orders</h1>
                {restData.orders.length === 0 ? (
                  <EmptyState title="No orders yet" description="Incoming customer orders will appear here in real time." />
                ) : (
                  <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
                    {restData.orders.map((o: any) => (
                      <Card key={o.id} elevated className="flex flex-col justify-between gap-3">
                        <div className="flex flex-col gap-1.5">
                          <div className="flex justify-between items-center gap-2">
                            <span className="font-semibold text-sm">{o.restaurant_name}</span>
                            <Badge tone={o.status === 'delivered' ? 'success' : o.status === 'cancelled' ? 'neutral' : 'primary'}>{o.status}</Badge>
                          </div>
                          <p className="text-xs text-[var(--color-muted)]">{o.delivery_address}</p>
                        </div>
                        <div className="flex items-center justify-between pt-2 border-t border-[var(--color-line)]">
                          <span className="font-display font-semibold tabular-nums">{formatMoney(o.total_minor, 'BDT', 'BDT')}</span>
                          <div className="flex gap-2">
                            {o.status === 'placed' && <Button size="sm" onClick={() => updateOrderStatus(o.id, 'accepted')}>Accept</Button>}
                            {o.status === 'accepted' && <Button size="sm" onClick={() => updateOrderStatus(o.id, 'preparing')}>Prepare</Button>}
                            {o.status === 'preparing' && <Button size="sm" onClick={() => updateOrderStatus(o.id, 'ready')}>Mark Ready</Button>}
                          </div>
                        </div>
                      </Card>
                    ))}
                  </div>
                )}
              </section>
            )}

            {tab === 'menu' && (
              <section className="grid grid-cols-1 lg:grid-cols-3 gap-6 items-start">
                <Card elevated>
                  <h2 className="font-display text-lg font-semibold mb-3 flex items-center gap-2"><Plus className="w-4 h-4 text-[var(--color-primary)]" /> Add Menu Item</h2>
                  <form onSubmit={addMenuItem} className="flex flex-col gap-3">
                    <Input label="Item Name" value={itemName} onChange={(e) => setItemName(e.target.value)} placeholder="Truffle Tagliolini" required />
                    <Input label="Category" value={itemCat} onChange={(e) => setItemCat(e.target.value)} required />
                    <Input label="Price (BDT)" type="number" min="10" value={itemPrice} onChange={(e) => setItemPrice(e.target.value)} required />
                    <Button type="submit">Add to Menu</Button>
                  </form>
                </Card>
                <Card className="lg:col-span-2">
                  <h2 className="font-display text-lg font-semibold mb-3">Menu Availability ({restData.menu.length} items)</h2>
                  <div tabIndex={0} className="max-h-[460px] overflow-y-auto divide-y divide-[var(--color-line)]">
                    {restData.menu.map((m: any) => (
                      <div key={m.id} className="py-3 flex items-center justify-between gap-3 text-sm">
                        <div className="min-w-0">
                          <div className="font-semibold truncate">{m.name}</div>
                          <div className="text-xs text-[var(--color-muted)] tabular-nums">{m.restaurant_name} · {m.category} · {formatMoney(m.price_minor, 'BDT', 'BDT')}</div>
                        </div>
                        <Button size="sm" variant={m.is_available ? 'secondary' : 'ghost'} onClick={() => toggleMenu(m.id)}>
                          {m.is_available ? 'Available' : 'Sold Out'}
                        </Button>
                      </div>
                    ))}
                  </div>
                </Card>
              </section>
            )}
          </>
        )}

        {isRental && rentalData && (
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-6 items-start">
            <Card>
              <h1 className="font-display text-xl font-semibold mb-3">Fleet ({rentalData.cars.length} vehicles)</h1>
              <div tabIndex={0} className="max-h-[460px] overflow-y-auto divide-y divide-[var(--color-line)]">
                {rentalData.cars.map((c: any) => (
                  <div key={c.id} className="py-3 flex justify-between items-center gap-3 text-sm">
                    <div>
                      <div className="font-semibold">{c.make} {c.model}</div>
                      <div className="text-xs text-[var(--color-muted)] capitalize">{c.category} · {c.transmission}</div>
                    </div>
                    <span className="font-display font-semibold tabular-nums">{formatMoney(c.daily_rate_minor, 'BDT', 'BDT')}/day</span>
                  </div>
                ))}
              </div>
            </Card>
            <Card>
              <h2 className="font-display text-xl font-semibold mb-3">Bookings Calendar ({rentalData.bookings.length})</h2>
              {rentalData.bookings.length === 0 ? <EmptyState title="No rental bookings yet" description="Customer reservations appear here." /> : (
                <div className="divide-y divide-[var(--color-line)]">
                  {rentalData.bookings.map((b: any) => (
                    <div key={b.id} className="py-3 flex justify-between items-center gap-3 text-sm">
                      <div>
                        <div className="font-semibold">{b.car}</div>
                        <div className="text-xs text-[var(--color-muted)] tabular-nums">{b.start_date} → {b.end_date} · {formatMoney(b.total_minor, 'BDT', 'BDT')}</div>
                      </div>
                      <Badge tone={b.status === 'cancelled' ? 'neutral' : 'primary'}>{b.status}</Badge>
                    </div>
                  ))}
                </div>
              )}
            </Card>
          </div>
        )}
      </main>
    </div>
  );
}
