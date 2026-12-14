import React, { useEffect, useState } from 'react';
import { Plane, Ticket, Clock, Info } from 'lucide-react';
import { Badge, Button, Card, ConfirmDialog, CurrencyCode, Input, Select, SimulatedBadge, formatMoney } from '@andiamo/shared-ui';
import { api } from '../App';

export const FlightsPage: React.FC<{ currency: CurrencyCode }> = ({ currency }) => {
  const [tripType, setTripType] = useState<'one_way' | 'round_trip' | 'multi_city'>('one_way');
  const [origin, setOrigin] = useState('DAC');
  const [dest, setDest] = useState('DXB');
  const [cabin, setCabin] = useState('economy');
  const [offers, setOffers] = useState<any[]>([]);
  const [calendar, setCalendar] = useState<any[]>([]);
  const [selectedOffer, setSelectedOffer] = useState<any>(null);
  const [paxName, setPaxName] = useState('Amina Rahman');
  const [passport4, setPassport4] = useState('4821');
  const [nationality, setNationality] = useState('Bangladeshi');
  const [seatNo, setSeatNo] = useState('12A');
  const [mealPref, setMealPref] = useState('standard');
  const [extraBag, setExtraBag] = useState('0');
  const [booking, setBooking] = useState<any>(null);
  const [pnrLookup, setPnrLookup] = useState('');
  const [confirmAction, setConfirmAction] = useState<'change' | 'cancel' | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');

  const search = async () => {
    setErr('');
    setBusy(true);
    try {
      const [list, cal] = await Promise.all([
        api.request(`/flights/search?origin=${origin}&dest=${dest}&cabin=${cabin}`),
        api.request(`/flights/calendar?origin=${origin}&dest=${dest}`),
      ]);
      setOffers(list);
      setCalendar(cal);
    } catch (e: any) {
      setErr(e.message);
    } finally {
      setBusy(false);
    }
  };

  useEffect(() => { search(); }, []);

  const bookFlight = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedOffer) return;
    setErr('');
    setBusy(true);
    try {
      const res = await api.request('/flights/bookings', {
        method: 'POST',
        body: JSON.stringify({
          trip_type: tripType,
          offer_ids: [selectedOffer.offer_id],
          payment_method: 'wallet',
          passengers: [{
            full_name: paxName, dob: '1994-05-12', passport_last4: passport4,
            nationality, seat_no: seatNo, meal_pref: mealPref, extra_baggage_kg: Number(extraBag || 0),
          }],
        }),
      });
      const full = await api.request(`/flights/bookings/${res.pnr}`);
      setBooking(full);
    } catch (e: any) {
      setErr(e.message);
    } finally {
      setBusy(false);
    }
  };

  const lookupPnr = async (e?: React.FormEvent) => {
    e?.preventDefault();
    if (!pnrLookup) return;
    setErr('');
    try {
      const full = await api.request(`/flights/bookings/${encodeURIComponent(pnrLookup)}`);
      setBooking(full);
    } catch (e: any) {
      setErr(e.message);
    }
  };

  const executeConfirm = async () => {
    if (!booking || !confirmAction) return;
    const act = confirmAction;
    setConfirmAction(null);
    if (act === 'change') {
      await api.request(`/flights/bookings/${booking.pnr}/change`, { method: 'POST' });
    } else {
      await api.request(`/flights/bookings/${booking.pnr}/cancel`, { method: 'POST' });
    }
    const full = await api.request(`/flights/bookings/${booking.pnr}`);
    setBooking(full);
  };

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="font-display text-2xl sm:text-3xl font-semibold">Air Ticket Booking</h1>
          <p className="text-sm text-[var(--color-muted)]">Compare demo fares and choose your seat.</p>
        </div>
        <SimulatedBadge label="SIMULATED FLIGHTS — NOT REAL TICKETS" />
      </div>

      {err && <div role="alert" className="p-3.5 rounded-[12px] bg-[var(--color-danger-soft)] text-[var(--color-danger)] text-sm">{err}</div>}

      <Card elevated>
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3 items-end">
          <Select label="Trip Type" value={tripType} onChange={(e) => setTripType(e.target.value as any)}>
            <option value="one_way">One-way</option>
            <option value="round_trip">Round-trip</option>
            <option value="multi_city">Multi-city</option>
          </Select>
          <Select label="From" value={origin} onChange={(e) => setOrigin(e.target.value)}>
            <option value="DAC">DAC (Dhaka)</option>
            <option value="FCO">FCO (Rome)</option>
            <option value="JFK">JFK (New York)</option>
            <option value="DXB">DXB (Dubai)</option>
            <option value="SIN">SIN (Singapore)</option>
          </Select>
          <Select label="To" value={dest} onChange={(e) => setDest(e.target.value)}>
            <option value="DXB">DXB (Dubai)</option>
            <option value="SIN">SIN (Singapore)</option>
            <option value="FCO">FCO (Rome)</option>
            <option value="JFK">JFK (New York)</option>
            <option value="LHR">LHR (London)</option>
            <option value="DAC">DAC (Dhaka)</option>
          </Select>
          <Select label="Cabin" value={cabin} onChange={(e) => setCabin(e.target.value)}>
            <option value="economy">Economy</option>
            <option value="business">Business</option>
            <option value="first">First</option>
          </Select>
          <Button onClick={search} loading={busy} className="w-full"><Plane className="w-4 h-4" /> Search Flights</Button>
        </div>
      </Card>

      {calendar.length > 0 && (
        <div className="flex gap-2 overflow-x-auto pb-1" role="region" tabIndex={0} aria-label="Fare calendar">
          {calendar.slice(0, 7).map((c) => (
            <div key={c.date} className="shrink-0 w-[126px] p-3 rounded-[12px] border border-[var(--color-line)] bg-[var(--color-surface)] text-center">
              <div className="text-[11px] text-[var(--color-muted)] tabular-nums">{c.date}</div>
              <div className="font-semibold text-xs tabular-nums mt-0.5">{formatMoney(c.min_fare_minor, 'BDT', currency)}</div>
            </div>
          ))}
        </div>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
        <div className="lg:col-span-7 flex flex-col gap-2.5 max-h-[540px] overflow-y-auto pr-1">
          {offers.map((o) => (
            <button
              key={o.offer_id}
              type="button"
              onClick={() => { setSelectedOffer(o); setBooking(null); }}
              className={`p-4 rounded-[16px] border text-left transition-all cursor-pointer flex flex-col sm:flex-row sm:items-center justify-between gap-3 ${
                selectedOffer?.offer_id === o.offer_id
                  ? 'border-[var(--color-primary)] bg-[var(--color-primary-soft)] shadow-[var(--shadow-2)]'
                  : 'border-[var(--color-line)] bg-[var(--color-surface)] hover:border-[var(--color-primary)]/50'
              }`}
            >
              <div>
                <div className="flex items-center gap-2">
                  <span className="font-semibold text-sm">{o.airline_name}</span>
                  <span className="font-mono text-xs text-[var(--color-muted)]">{o.flight_number}</span>
                  <Badge tone="oro">SIMULATED</Badge>
                </div>
                <div className="flex flex-wrap items-center gap-2 text-xs text-[var(--color-muted)] mt-1.5 tabular-nums">
                  <span className="font-semibold text-[var(--color-ink)]">{o.origin_code} → {o.dest_code}</span>
                  <span>·</span>
                  <span className="inline-flex items-center gap-1"><Clock className="w-3 h-3" /> {Math.floor(o.duration_min / 60)}h {o.duration_min % 60}m</span>
                  <span>·</span>
                  <span>{o.aircraft}</span>
                  <span>·</span>
                  <span>{o.seats_left} left</span>
                </div>
              </div>
              <div className="text-left sm:text-right shrink-0">
                <div className="font-display font-semibold text-lg tabular-nums">{formatMoney(o.fare_minor, o.currency, currency)}</div>
                <div className="text-[11px] text-[var(--color-muted)] capitalize">{o.cabin_class}</div>
              </div>
            </button>
          ))}
        </div>

        <div className="lg:col-span-5 flex flex-col gap-4">
          <Card>
            <form onSubmit={lookupPnr} className="flex gap-2 items-end">
              <Input label="Manage Existing PNR" placeholder="e.g. SIM8A1F" value={pnrLookup} onChange={(e) => setPnrLookup(e.target.value)} />
              <Button type="submit" variant="secondary" className="shrink-0">Find PNR</Button>
            </form>
          </Card>

          {selectedOffer && !booking && (
            <Card elevated className="flex flex-col gap-3.5">
              <div className="flex items-center justify-between">
                <h2 className="font-display text-lg font-semibold">Passenger & Add-ons</h2>
                <Badge tone="neutral">{selectedOffer.flight_number}</Badge>
              </div>
              <div className="p-2.5 rounded-[10px] bg-[var(--color-bg)] border border-[var(--color-line)] text-[11px] text-[var(--color-muted)] flex items-start gap-2">
                <Info className="w-4 h-4 shrink-0 text-[var(--color-primary)] mt-0.5" />
                <span>Includes 20kg checked bag. Change fee: ৳1,500 · Cancel fee: ৳2,000 (simulated).</span>
              </div>
              <form onSubmit={bookFlight} className="flex flex-col gap-3">
                <Input label="Passenger Full Name" value={paxName} onChange={(e) => setPaxName(e.target.value)} required />
                <div className="grid grid-cols-2 gap-3">
                  <Input label="Passport Last 4" value={passport4} onChange={(e) => setPassport4(e.target.value)} maxLength={4} required />
                  <Input label="Nationality" value={nationality} onChange={(e) => setNationality(e.target.value)} required />
                </div>
                <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
                  <Select label="Seat" value={seatNo} onChange={(e) => setSeatNo(e.target.value)}>
                    <option value="12A">12A (Window)</option>
                    <option value="12C">12C (Aisle)</option>
                    <option value="14F">14F (Window)</option>
                  </Select>
                  <Select label="Meal" value={mealPref} onChange={(e) => setMealPref(e.target.value)}>
                    <option value="standard">Standard</option>
                    <option value="halal">Halal (+৳650)</option>
                    <option value="vegetarian">Veg (+৳650)</option>
                  </Select>
                  <Select label="Extra Bag" value={extraBag} onChange={(e) => setExtraBag(e.target.value)}>
                    <option value="0">0 kg</option>
                    <option value="10">10 kg (+৳1,500)</option>
                    <option value="20">20 kg (+৳3,000)</option>
                  </Select>
                </div>
                <Button type="submit" loading={busy}>Pay (Simulated) & Issue PNR</Button>
              </form>
            </Card>
          )}

          {booking && (
            <Card elevated className="border-[var(--color-accent)] flex flex-col gap-3">
              <div className="flex items-center justify-between">
                <span className="font-mono font-bold text-lg flex items-center gap-2">
                  <Ticket className="w-5 h-5 text-[var(--color-accent)]" /> {booking.pnr}
                </span>
                <Badge tone={booking.status === 'cancelled' ? 'neutral' : 'success'}>{booking.status}</Badge>
              </div>
              <div className="p-2.5 rounded-[10px] bg-[var(--color-accent-soft)] text-[11px] font-semibold text-[var(--color-ink)]">
                {booking.disclaimer}
              </div>
              <div className="text-xs flex flex-col gap-1.5 border-t border-[var(--color-line)] pt-2.5">
                {booking.passengers?.map((p: any, i: number) => (
                  <div key={i}>{p.full_name} · Seat <strong className="font-mono">{p.seat_no}</strong> · {p.meal_pref} · +{p.extra_baggage_kg}kg</div>
                ))}
                <div className="font-display font-semibold text-base tabular-nums mt-1">
                  Total Paid: {formatMoney(booking.total_minor, booking.currency, currency)}
                </div>
                {booking.refund_minor > 0 && (
                  <div className="text-[var(--color-success)] font-semibold tabular-nums">
                    Refunded to Wallet: {formatMoney(booking.refund_minor, booking.currency, currency)}
                  </div>
                )}
              </div>
              {booking.status !== 'cancelled' && (
                <div className="flex flex-wrap gap-2 pt-1">
                  <Button size="sm" variant="secondary" onClick={() => setConfirmAction('change')}>Change (৳1,500 fee)</Button>
                  <Button size="sm" variant="danger" onClick={() => setConfirmAction('cancel')}>Cancel & Refund</Button>
                </div>
              )}
            </Card>
          )}
        </div>
      </div>

      <ConfirmDialog
        open={confirmAction !== null}
        title={confirmAction === 'change' ? 'Confirm flight change?' : 'Cancel simulated flight booking?'}
        description={
          confirmAction === 'change'
            ? 'A simulated change fee of ৳1,500 will be charged to your wallet.'
            : 'A simulated cancellation fee of ৳2,000 applies; the remaining balance will be refunded to your wallet.'
        }
        confirmLabel={confirmAction === 'change' ? 'Pay Change Fee' : 'Cancel & Refund'}
        tone={confirmAction === 'change' ? 'primary' : 'danger'}
        onConfirm={executeConfirm}
        onCancel={() => setConfirmAction(null)}
      />
    </div>
  );
};
