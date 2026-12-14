import React, { useEffect, useState } from 'react';
import { Bell, History, LifeBuoy, MapPin, Tag, Trash2, User, Wallet } from 'lucide-react';
import { AuthUser, Badge, Button, Card, CurrencyCode, EmptyState, Input, Select, SimulatedBadge, Tabs, formatMoney } from '@andiamo/shared-ui';
import { api } from '../App';

export const WalletPage: React.FC<{ currency: CurrencyCode; onBalanceChange: (bal: number) => void }> = ({ currency, onBalanceChange }) => {
  const [wallet, setWallet] = useState<any>(null);
  const [amountMajor, setAmountMajor] = useState('5000');

  const load = () => api.request('/wallet').then((w) => { setWallet(w); onBalanceChange(w.balance_minor); });
  useEffect(() => { load(); }, []);

  const topup = async (e: React.FormEvent) => {
    e.preventDefault();
    await api.request('/wallet/topup', {
      method: 'POST',
      body: JSON.stringify({ amount_minor: Math.round(Number(amountMajor) * 100) }),
    });
    load();
  };

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h1 className="font-display text-2xl sm:text-3xl font-semibold flex items-center gap-2"><Wallet className="w-6 h-6 text-[var(--color-primary)]" /> Unified Wallet</h1>
        <SimulatedBadge label="Simulated Ledger" />
      </div>
      {wallet && (
        <>
          <Card elevated className="flex flex-col sm:flex-row sm:items-end justify-between gap-4">
            <div>
              <span className="text-[11px] font-semibold uppercase tracking-wider text-[var(--color-muted)]">Available Balance</span>
              <div className="font-display text-3xl sm:text-4xl font-semibold tabular-nums mt-1">{formatMoney(wallet.balance_minor, 'BDT', currency)}</div>
            </div>
            <form onSubmit={topup} className="flex gap-2 items-end">
              <Input label="Top-Up (BDT)" type="number" min="100" value={amountMajor} onChange={(e) => setAmountMajor(e.target.value)} />
              <Button type="submit" className="shrink-0">Add Funds</Button>
            </form>
          </Card>
          <Card>
            <h2 className="font-display text-lg font-semibold mb-3">Ledger Entries</h2>
            <div className="flex flex-col divide-y divide-[var(--color-line)]">
              {wallet.ledger?.map((l: any) => (
                <div key={l.id} className="py-3 flex justify-between items-center gap-3 text-sm">
                  <div>
                    <div className="font-medium">{l.description}</div>
                    <div className="text-xs text-[var(--color-muted)]">{l.entry_type} · {new Date(l.created_at).toLocaleString()}</div>
                  </div>
                  <div className={`font-semibold tabular-nums shrink-0 ${l.entry_type === 'debit' || l.entry_type === 'payout' ? 'text-[var(--color-danger)]' : 'text-[var(--color-success)]'}`}>
                    {l.entry_type === 'debit' || l.entry_type === 'payout' ? '-' : '+'}{formatMoney(l.amount_minor, 'BDT', currency)}
                  </div>
                </div>
              ))}
            </div>
          </Card>
        </>
      )}
    </div>
  );
};

export const HistoryPage: React.FC<{ currency: CurrencyCode }> = ({ currency }) => {
  const [items, setItems] = useState<any[]>([]);
  const [filter, setFilter] = useState('all');
  useEffect(() => { api.request('/history').then(setItems); }, []);

  const visible = filter === 'all' ? items : items.filter((i) => i.service === filter);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="font-display text-2xl sm:text-3xl font-semibold flex items-center gap-2"><History className="w-6 h-6 text-[var(--color-primary)]" /> Unified Activity</h1>
        <Tabs
          items={[
            { id: 'all', label: 'All' },
            { id: 'ride', label: 'Rides' },
            { id: 'food', label: 'Food' },
            { id: 'parcel', label: 'Parcels' },
            { id: 'rental', label: 'Rentals' },
            { id: 'intercity', label: 'Intercity' },
            { id: 'flight', label: 'Flights' },
          ]}
          activeId={filter}
          onChange={setFilter}
        />
      </div>
      {visible.length === 0 ? (
        <EmptyState title="No trips or orders here" description="Your rides, food orders, parcels, rentals, intercity & flight bookings appear here." />
      ) : visible.map((it) => (
        <Card key={it.id} padding="sm" className="flex items-center justify-between gap-3">
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <Badge tone="primary">{it.service}</Badge>
              <Badge tone={it.status === 'cancelled' ? 'danger' : 'neutral'}>{it.status}</Badge>
            </div>
            <div className="font-medium text-sm mt-1 truncate">{it.title}</div>
            <div className="text-xs text-[var(--color-muted)]">{new Date(it.created_at).toLocaleString()}</div>
          </div>
          <div className="font-display font-semibold tabular-nums shrink-0">{formatMoney(it.total_minor, it.currency || 'BDT', currency)}</div>
        </Card>
      ))}
    </div>
  );
};

export const NotificationsPage: React.FC = () => {
  const [list, setList] = useState<any[]>([]);
  const load = () => api.request('/notifications').then(setList);
  useEffect(() => { load(); }, []);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-center justify-between">
        <h1 className="font-display text-2xl sm:text-3xl font-semibold flex items-center gap-2"><Bell className="w-6 h-6 text-[var(--color-primary)]" /> Notifications</h1>
        <Button variant="secondary" size="sm" onClick={() => api.request('/notifications/read', { method: 'POST' }).then(load)}>Mark All Read</Button>
      </div>
      {list.length === 0 ? <EmptyState title="All caught up" description="No notifications yet." /> : list.map((n) => (
        <Card key={n.id} padding="sm" className={!n.is_read ? 'border-[var(--color-primary)]' : ''}>
          <div className="flex justify-between items-center">
            <span className="font-semibold text-sm">{n.title}</span>
            <Badge>{n.category}</Badge>
          </div>
          <p className="text-xs text-[var(--color-muted)] mt-1">{n.body}</p>
        </Card>
      ))}
    </div>
  );
};

export const SupportPage: React.FC = () => {
  const [tickets, setTickets] = useState<any[]>([]);
  const [selected, setSelected] = useState<any>(null);
  const [msgs, setMsgs] = useState<any[]>([]);
  const [subject, setSubject] = useState('');
  const [body, setBody] = useState('');
  const [reply, setReply] = useState('');

  const load = () => api.request('/support/tickets').then(setTickets);
  useEffect(() => { load(); }, []);

  const openTicket = async (t: any) => {
    setSelected(t);
    setMsgs(await api.request(`/support/tickets/${t.id}/messages`));
  };

  const create = async (e: React.FormEvent) => {
    e.preventDefault();
    const t = await api.request('/support/tickets', { method: 'POST', body: JSON.stringify({ subject, message: body }) });
    setSubject(''); setBody('');
    await load();
    openTicket(t);
  };

  const sendReply = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selected || !reply) return;
    await api.request(`/support/tickets/${selected.id}/messages`, { method: 'POST', body: JSON.stringify({ message: reply }) });
    setReply('');
    setMsgs(await api.request(`/support/tickets/${selected.id}/messages`));
  };

  return (
    <div className="flex flex-col gap-5">
      <h1 className="font-display text-2xl sm:text-3xl font-semibold flex items-center gap-2"><LifeBuoy className="w-6 h-6 text-[var(--color-primary)]" /> Support Center</h1>
      <div className="grid grid-cols-1 md:grid-cols-2 gap-5 items-start">
        <Card>
          <h2 className="font-display text-lg font-semibold mb-3">Open a Ticket</h2>
          <form onSubmit={create} className="flex flex-col gap-3">
            <Input label="Subject" value={subject} onChange={(e) => setSubject(e.target.value)} placeholder="Issue with trip or wallet" required />
            <Input label="Message" value={body} onChange={(e) => setBody(e.target.value)} placeholder="Describe how we can help..." required />
            <Button type="submit">Submit Ticket</Button>
          </form>
          <div className="mt-4 pt-4 border-t border-[var(--color-line)] flex flex-col gap-2">
            {tickets.map((t) => (
              <button key={t.id} type="button" onClick={() => openTicket(t)} className="p-3 rounded-[12px] border border-[var(--color-line)] text-left flex justify-between items-center cursor-pointer hover:border-[var(--color-primary)]">
                <span className="text-sm font-medium">{t.subject}</span>
                <Badge tone="primary">{t.status}</Badge>
              </button>
            ))}
          </div>
        </Card>
        <Card>
          <h2 className="font-display text-lg font-semibold mb-3">Ticket Conversation</h2>
          {!selected ? <p className="text-sm text-[var(--color-muted)]">Select a ticket to view messages.</p> : (
            <div className="flex flex-col gap-3">
              <div className="flex flex-col gap-2 max-h-64 overflow-y-auto">
                {msgs.map((m) => (
                  <div key={m.id} className="p-3 rounded-[12px] bg-[var(--color-primary-soft)] text-sm">
                    <div className="text-xs font-semibold">{m.sender_name}</div>
                    <div>{m.message}</div>
                  </div>
                ))}
              </div>
              <form onSubmit={sendReply} className="flex gap-2 items-end">
                <Input placeholder="Type reply..." value={reply} onChange={(e) => setReply(e.target.value)} />
                <Button type="submit" className="shrink-0">Send</Button>
              </form>
            </div>
          )}
        </Card>
      </div>
    </div>
  );
};

export const ProfilePage: React.FC<{
  user: AuthUser;
  onUserUpdate: (u: AuthUser) => void;
}> = ({ user, onUserUpdate }) => {
  const [fullName, setFullName] = useState(user.full_name);
  const [prefCurrency, setPrefCurrency] = useState<CurrencyCode>(user.preferred_currency);
  const [savedPlaces, setSavedPlaces] = useState<any[]>([]);
  const [placeLabel, setPlaceLabel] = useState('');
  const [placeAddress, setPlaceAddress] = useState('');
  const [promoCode, setPromoCode] = useState('WELCOME20');
  const [promoResult, setPromoResult] = useState<any>(null);
  const [promoErr, setPromoErr] = useState('');
  const [savedMsg, setSavedMsg] = useState('');

  const loadPlaces = () => api.request('/saved-places').then(setSavedPlaces).catch(() => {});
  useEffect(() => { loadPlaces(); }, []);

  const saveProfile = async (e: React.FormEvent) => {
    e.preventDefault();
    const updated = await api.request('/auth/me', {
      method: 'PATCH',
      body: JSON.stringify({ full_name: fullName, preferred_currency: prefCurrency }),
    });
    onUserUpdate(updated);
    setSavedMsg('Profile saved.');
    setTimeout(() => setSavedMsg(''), 2500);
  };

  const addPlace = async (e: React.FormEvent) => {
    e.preventDefault();
    await api.request('/saved-places', {
      method: 'POST',
      body: JSON.stringify({ label: placeLabel, address: placeAddress, lat: 23.7949, lng: 90.4143 }),
    });
    setPlaceLabel(''); setPlaceAddress('');
    loadPlaces();
  };

  const deletePlace = async (id: string) => {
    await api.request(`/saved-places/${id}`, { method: 'DELETE' });
    loadPlaces();
  };

  const checkPromo = async (e: React.FormEvent) => {
    e.preventDefault();
    setPromoErr('');
    setPromoResult(null);
    try {
      const res = await api.request(`/coupons/validate?code=${encodeURIComponent(promoCode)}`);
      setPromoResult(res);
    } catch (err: any) {
      setPromoErr(err.message);
    }
  };

  return (
    <div className="flex flex-col gap-5">
      <h1 className="font-display text-2xl sm:text-3xl font-semibold flex items-center gap-2"><User className="w-6 h-6 text-[var(--color-primary)]" /> Profile, Places & Promos</h1>
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-5 items-start">
        <Card>
          <h2 className="font-display text-lg font-semibold mb-3">Account Settings</h2>
          <form onSubmit={saveProfile} className="flex flex-col gap-3">
            <Input label="Full Name" value={fullName} onChange={(e) => setFullName(e.target.value)} required />
            <Select label="Default Currency" value={prefCurrency} onChange={(e) => setPrefCurrency(e.target.value as CurrencyCode)}>
              <option value="BDT">BDT (৳)</option>
              <option value="USD">USD ($)</option>
              <option value="EUR">EUR (€)</option>
            </Select>
            <Button type="submit">Save Preferences</Button>
            {savedMsg && <span className="text-xs text-[var(--color-success)] font-medium">{savedMsg}</span>}
          </form>
        </Card>

        <Card>
          <h2 className="font-display text-lg font-semibold mb-3 flex items-center gap-2"><MapPin className="w-4 h-4 text-[var(--color-primary)]" /> Saved Places</h2>
          <form onSubmit={addPlace} className="flex flex-col gap-2.5 mb-4">
            <Input label="Label" placeholder="Gym / Parents" value={placeLabel} onChange={(e) => setPlaceLabel(e.target.value)} required />
            <Input label="Address" placeholder="Banani Road 11, Dhaka" value={placeAddress} onChange={(e) => setPlaceAddress(e.target.value)} required />
            <Button type="submit" variant="secondary">Add Saved Place</Button>
          </form>
          <div className="flex flex-col divide-y divide-[var(--color-line)]">
            {savedPlaces.map((sp) => (
              <div key={sp.id} className="py-2.5 flex items-center justify-between gap-2 text-sm">
                <div>
                  <div className="font-semibold">{sp.label}</div>
                  <div className="text-xs text-[var(--color-muted)]">{sp.address}</div>
                </div>
                <button type="button" onClick={() => deletePlace(sp.id)} aria-label={`Delete ${sp.label}`} className="min-w-[36px] min-h-[36px] flex items-center justify-center text-[var(--color-danger)] cursor-pointer">
                  <Trash2 className="w-4 h-4" />
                </button>
              </div>
            ))}
          </div>
        </Card>

        <Card>
          <h2 className="font-display text-lg font-semibold mb-3 flex items-center gap-2"><Tag className="w-4 h-4 text-[var(--color-accent)]" /> Promotions</h2>
          <form onSubmit={checkPromo} className="flex gap-2 items-end mb-3">
            <Input label="Check Promo Code" value={promoCode} onChange={(e) => setPromoCode(e.target.value)} placeholder="WELCOME20" />
            <Button type="submit" variant="secondary" className="shrink-0">Verify</Button>
          </form>
          {promoErr && <div className="text-xs text-[var(--color-danger)]">{promoErr}</div>}
          {promoResult && (
            <div className="p-3 rounded-[12px] bg-[var(--color-success-soft)] text-xs">
              <strong>{promoResult.code}</strong> is active ({promoResult.discount_type === 'percent' ? `${promoResult.discount_value}% off` : `${promoResult.discount_value / 100} BDT off`} · Scope: {promoResult.service_scope})
            </div>
          )}
          <div className="mt-3 text-xs text-[var(--color-muted)]">
            Try seeded codes: <span className="font-mono">WELCOME20</span>, <span className="font-mono">ANDIAMO500</span>, <span className="font-mono">FOOD15</span>, <span className="font-mono">FLY10</span>
          </div>
        </Card>
      </div>
    </div>
  );
};
