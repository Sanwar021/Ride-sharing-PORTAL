import React, { useEffect, useState } from 'react';
import { ShoppingBag, Utensils, Plus, Minus, CheckCircle2, Clock } from 'lucide-react';
import {
  Badge, Button, Card, ConfirmDialog, CurrencyCode, EmptyState,
  Input, LiveAnnouncer, MapView, PlaceAutocomplete, Select, Skeleton, StatusStepper, formatMoney,
} from '@andiamo/shared-ui';
import { api } from '../App';

const FOOD_STEPS = ['placed', 'accepted', 'preparing', 'ready', 'picked_up', 'delivered'];

export const FoodPage: React.FC<{ currency: CurrencyCode }> = ({ currency }) => {
  const [restaurants, setRestaurants] = useState<any[]>([]);
  const [selectedRest, setSelectedRest] = useState<any>(null);
  const [menu, setMenu] = useState<any[]>([]);
  const [catFilter, setCatFilter] = useState('All');
  const [cart, setCart] = useState<Record<string, { item: any; qty: number }>>({});
  const [address, setAddress] = useState('Gulshan 2 Circle, Dhaka');
  const [payMethod, setPayMethod] = useState('wallet');
  const [activeOrder, setActiveOrder] = useState<any>(null);
  const [loading, setLoading] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [confirmCancel, setConfirmCancel] = useState(false);
  const [q, setQ] = useState('');
  const [err, setErr] = useState('');

  useEffect(() => {
    setLoading(true);
    api.request(`/restaurants?q=${encodeURIComponent(q)}`)
      .then((list) => {
        setRestaurants(list);
        if (!selectedRest && list.length > 0) selectRestaurant(list[0]);
      })
      .catch((e) => setErr(e.message))
      .finally(() => setLoading(false));
  }, [q]);

  const selectRestaurant = async (rest: any) => {
    setSelectedRest(rest);
    setCart({});
    setCatFilter('All');
    const items = await api.request(`/restaurants/${rest.id}/menu`);
    setMenu(items);
  };

  useEffect(() => {
    if (!activeOrder?.id) return;
    const unsub = api.connectWS([`order:${activeOrder.id}`], () => {
      api.request(`/orders/${activeOrder.id}`).then(setActiveOrder).catch(() => {});
    });
    const t = setInterval(() => {
      if (activeOrder.status !== 'delivered' && activeOrder.status !== 'cancelled') {
        api.request(`/orders/${activeOrder.id}`).then(setActiveOrder).catch(() => {});
      }
    }, 3500);
    return () => { unsub(); clearInterval(t); };
  }, [activeOrder?.id, activeOrder?.status]);

  const updateCart = (item: any, delta: number) => {
    setCart((prev) => {
      const cur = prev[item.id]?.qty || 0;
      const next = cur + delta;
      const copy = { ...prev };
      if (next <= 0) delete copy[item.id];
      else copy[item.id] = { item, qty: next };
      return copy;
    });
  };

  const cartItems = Object.values(cart);
  const subtotal = cartItems.reduce((s, c) => s + c.item.price_minor * c.qty, 0);
  const categories = ['All', ...Array.from(new Set(menu.map((m) => m.category)))];
  const filteredMenu = catFilter === 'All' ? menu : menu.filter((m) => m.category === catFilter);

  const placeOrder = async () => {
    if (!selectedRest || cartItems.length === 0) return;
    setErr('');
    setSubmitting(true);
    try {
      const res = await api.request('/orders', {
        method: 'POST',
        body: JSON.stringify({
          restaurant_id: selectedRest.id,
          delivery_address: address,
          delivery_lat: 23.7949,
          delivery_lng: 90.4143,
          payment_method: payMethod,
          items: cartItems.map((c) => ({ menu_item_id: c.item.id, quantity: c.qty })),
        }),
      });
      const full = await api.request(`/orders/${res.id}`);
      setActiveOrder(full);
      setCart({});
    } catch (e: any) {
      setErr(e.message);
    } finally {
      setSubmitting(false);
    }
  };

  const cancelOrder = async () => {
    if (!activeOrder) return;
    setConfirmCancel(false);
    try {
      await api.request(`/orders/${activeOrder.id}/cancel`, { method: 'POST' });
      const full = await api.request(`/orders/${activeOrder.id}`);
      setActiveOrder(full);
    } catch (e: any) {
      setErr(e.message);
    }
  };

  return (
    <div className="flex flex-col gap-5">
      <LiveAnnouncer message={activeOrder ? `Food order status: ${activeOrder.status}` : ''} />

      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="font-display text-2xl sm:text-3xl font-semibold">Food Booking & Delivery</h1>
          <p className="text-sm text-[var(--color-muted)]">25 curated kitchens with live preparation & courier tracking.</p>
        </div>
        <div className="w-full sm:w-72">
          <Input placeholder="Search restaurants or cuisine..." value={q} onChange={(e) => setQ(e.target.value)} />
        </div>
      </div>

      {err && <div role="alert" className="p-3.5 rounded-[12px] bg-[var(--color-danger-soft)] text-[var(--color-danger)] text-sm">{err}</div>}

      {activeOrder && (
        <Card elevated className="border-[var(--color-primary)] flex flex-col gap-3">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2">
              <CheckCircle2 className="w-5 h-5 text-[var(--color-primary)]" />
              <span className="font-display font-semibold text-lg">{activeOrder.restaurant_name}</span>
            </div>
            <Badge tone={activeOrder.status === 'delivered' ? 'success' : activeOrder.status === 'cancelled' ? 'neutral' : 'primary'}>
              {activeOrder.status.replace('_', ' ').toUpperCase()}
            </Badge>
          </div>
          {activeOrder.status !== 'cancelled' && <StatusStepper steps={FOOD_STEPS} currentStep={activeOrder.status} />}
          <div className="flex flex-wrap items-center justify-between gap-2 text-sm pt-2 border-t border-[var(--color-line)]">
            <span className="text-xs text-[var(--color-muted)]">Delivering to: {activeOrder.delivery_address}</span>
            <div className="flex items-center gap-3">
              <span className="font-display font-semibold tabular-nums">{formatMoney(activeOrder.total_minor, 'BDT', currency)}</span>
              {['placed', 'accepted'].includes(activeOrder.status) && (
                <Button size="sm" variant="danger" onClick={() => setConfirmCancel(true)}>Cancel Order</Button>
              )}
            </div>
          </div>
        </Card>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
        <div className="kitchens lg:col-span-4 flex gap-2.5 overflow-x-auto lg:flex-col lg:max-h-[580px] lg:overflow-y-auto pr-1">
          {loading ? <Skeleton className="h-48" /> : restaurants.length === 0 ? (
            <EmptyState title="No restaurants found" description="Try clearing your search filter." />
          ) : restaurants.map((r) => (
            <button
              key={r.id}
              type="button"
              aria-pressed={selectedRest?.id===r.id} onClick={() => selectRestaurant(r)}
              className={`shrink-0 rounded-[16px] border text-left transition-all cursor-pointer ${
                selectedRest?.id === r.id
                  ? 'border-[var(--color-primary)] bg-[var(--color-primary-soft)] shadow-[var(--shadow-2)]'
                  : 'border-[var(--color-line)] bg-[var(--color-surface)] hover:border-[var(--color-primary)]/50'
              }`}
            >
              <div className="p-3.5 flex flex-col gap-1.5">
                <div className="flex justify-between items-start gap-2">
                  <span className="font-semibold text-sm leading-snug">{r.name}</span>
                  <Badge tone="oro">★ {r.rating_avg}</Badge>
                </div>
                <div className="flex items-center gap-2 text-xs text-[var(--color-muted)]">
                  <span>{r.city_code}</span>
                  <span>·</span>
                  <span>{r.cuisine}</span>
                  <span>·</span>
                  <span className="inline-flex items-center gap-1 tabular-nums"><Clock className="w-3 h-3" /> {r.prep_time_min}m</span>
                </div>
              </div>
            </button>
          ))}
        </div>

        <div className="lg:col-span-5 flex flex-col gap-3">
          {selectedRest && (
            <>
              <Card padding="sm" className="flex flex-col gap-2 bg-[var(--color-primary-soft)]/50">
                <div className="flex items-center justify-between">
                  <h2 className="font-display text-lg font-semibold flex items-center gap-2">
                    <Utensils className="w-4 h-4 text-[var(--color-primary)]" /> {selectedRest.name}
                  </h2>
                  <Badge tone={selectedRest.is_open ? 'success' : 'neutral'}>{selectedRest.is_open ? 'Open' : 'Closed'}</Badge>
                </div>
                <MapView
                  center={[selectedRest.lat, selectedRest.lng]}
                  markers={[{ lat: selectedRest.lat, lng: selectedRest.lng, label: selectedRest.name, tone: 'restaurant' }]}
                  height="150px"
                />
                <div className="flex gap-1.5 overflow-x-auto pb-1">
                  {categories.map((cat) => (
                    <button
                      key={cat}
                      type="button"
                      onClick={() => setCatFilter(cat)}
                      className={`shrink-0 px-3 py-1 rounded-full text-xs font-medium whitespace-nowrap cursor-pointer ${
                        catFilter === cat ? 'bg-[var(--color-primary)] text-[var(--on-primary)]' : 'bg-[var(--color-surface)] border border-[var(--color-line)] text-[var(--color-muted)]'
                      }`}
                    >
                      {cat}
                    </button>
                  ))}
                </div>
              </Card>

              <div className="flex flex-col gap-2.5 max-h-[500px] overflow-y-auto pr-1">
                {filteredMenu.map((m) => (
                  <Card key={m.id} padding="sm" className="flex items-center justify-between gap-3">
                    <div className="min-w-0">
                      <div className="text-[10px] font-semibold uppercase tracking-wider text-[var(--color-muted)]">{m.category}</div>
                      <div className="font-semibold text-sm">{m.name}</div>
                      <div className="text-xs text-[var(--color-muted)] line-clamp-2">{m.description}</div>
                      <div className="font-display font-semibold text-sm tabular-nums mt-1">{formatMoney(m.price_minor, 'BDT', currency)}</div>
                    </div>
                    <div className="flex items-center gap-1.5 shrink-0">
                      <Button size="sm" variant="ghost" onClick={() => updateCart(m, -1)} aria-label={`Remove ${m.name}`}><Minus className="w-3.5 h-3.5" /></Button>
                      <span className="w-6 text-center text-sm font-semibold tabular-nums">{cart[m.id]?.qty || 0}</span>
                      <Button size="sm" variant="secondary" onClick={() => updateCart(m, 1)} aria-label={`Add ${m.name}`}><Plus className="w-3.5 h-3.5" /></Button>
                    </div>
                  </Card>
                ))}
              </div>
            </>
          )}
        </div>

        <div className="lg:col-span-3">
          <Card elevated className="flex flex-col gap-3 sticky top-20">
            <h2 className="font-display text-lg font-semibold flex items-center gap-2">
              <ShoppingBag className="w-4 h-4 text-[var(--color-primary)]" /> Your Cart
            </h2>
            {cartItems.length === 0 ? (
              <p className="text-xs text-[var(--color-muted)]">Select dishes from the menu to build your order.</p>
            ) : (
              <>
                <div className="flex flex-col gap-2 text-sm">
                  {cartItems.map((c) => (
                    <div key={c.item.id} className="flex justify-between gap-2">
                      <span className="truncate">{c.qty}× {c.item.name}</span>
                      <span className="tabular-nums shrink-0">{formatMoney(c.item.price_minor * c.qty, 'BDT', currency)}</span>
                    </div>
                  ))}
                </div>
                <PlaceAutocomplete
                  api={api}
                  label="Delivery Address"
                  placeholder="Search delivery landmark..."
                  onSelect={(pl) => setAddress(`${pl.name}${pl.address ? ', ' + pl.address : ''}`)}
                />
                <Select label="Payment" value={payMethod} onChange={(e) => setPayMethod(e.target.value)}>
                  <option value="wallet">Andiamo Wallet</option>
                  <option value="card_sim">Card (Simulated)</option>
                  <option value="cash">Cash on Delivery</option>
                </Select>
                <div className="flex justify-between font-semibold text-sm pt-2 border-t border-[var(--color-line)]">
                  <span>Subtotal (+ fee & tax)</span>
                  <span className="tabular-nums">{formatMoney(subtotal, 'BDT', currency)}</span>
                </div>
                <Button onClick={placeOrder} loading={submitting}>Place Order</Button>
              </>
            )}
          </Card>
        </div>
      </div>

      <ConfirmDialog
        open={confirmCancel}
        title="Cancel food order?"
        description="Your wallet payment will be refunded immediately since preparation has not started."
        confirmLabel="Cancel & Refund"
        onConfirm={cancelOrder}
        onCancel={() => setConfirmCancel(false)}
      />
    </div>
  );
};
