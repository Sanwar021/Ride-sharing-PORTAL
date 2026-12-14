import React, { useEffect, useState } from 'react';
import { KeyRound, ShieldCheck, Users, Gauge } from 'lucide-react';
import { Badge, Button, Card, ConfirmDialog, CurrencyCode, Input, MapView, Select, Skeleton, formatMoney } from '@andiamo/shared-ui';
import { api } from '../App';

export const RentalsPage: React.FC<{ currency: CurrencyCode }> = ({ currency }) => {
  const [cars, setCars] = useState<any[]>([]);
  const [category, setCategory] = useState('');
  const [selected, setSelected] = useState<any>(null);
  const [availability, setAvailability] = useState<any[]>([]);
  const [startDate, setStartDate] = useState(() => new Date(Date.now() + 86400000).toISOString().slice(0, 10));
  const [endDate, setEndDate] = useState(() => new Date(Date.now() + 3 * 86400000).toISOString().slice(0, 10));
  const [insurance, setInsurance] = useState('basic');
  const [license, setLicense] = useState('DL-BD-99421');
  const [booking, setBooking] = useState<any>(null);
  const [invoice, setInvoice] = useState<any>(null);
  const [confirmCancel, setConfirmCancel] = useState(false);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');

  useEffect(() => {
    setLoading(true);
    api.request(`/rentals/cars?category=${category}`).then((list) => {
      setCars(list);
      if (!selected && list.length > 0) selectCar(list[0]);
    }).catch((e) => setErr(e.message)).finally(() => setLoading(false));
  }, [category]);

  const selectCar = async (car: any) => {
    setSelected(car);
    setBooking(null);
    setInvoice(null);
    const av = await api.request(`/rentals/cars/${car.id}/availability`);
    setAvailability(av.booked_ranges || []);
  };

  const bookCar = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selected) return;
    setErr('');
    setBusy(true);
    try {
      const res = await api.request('/rentals', {
        method: 'POST',
        body: JSON.stringify({
          car_id: selected.id,
          start_date: startDate,
          end_date: endDate,
          insurance_plan: insurance,
          driver_license_no: license,
          payment_method: 'wallet',
        }),
      });
      setBooking(res);
      const av = await api.request(`/rentals/cars/${selected.id}/availability`);
      setAvailability(av.booked_ranges || []);
    } catch (e: any) {
      setErr(e.message);
    } finally {
      setBusy(false);
    }
  };

  const returnCar = async () => {
    if (!booking) return;
    const res = await api.request(`/rentals/${booking.id}/return`, {
      method: 'POST',
      body: JSON.stringify({ return_notes: 'Returned in clean condition', damage_fee_minor: 0 }),
    });
    setInvoice(res);
  };

  const cancelRental = async () => {
    if (!booking) return;
    setConfirmCancel(false);
    const res = await api.request(`/rentals/${booking.id}/cancel`, { method: 'POST' });
    setBooking({ ...booking, status: res.status });
    const av = await api.request(`/rentals/cars/${selected.id}/availability`);
    setAvailability(av.booked_ranges || []);
  };

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="font-display text-2xl sm:text-3xl font-semibold">Car Rentals</h1>
          <p className="text-sm text-[var(--color-muted)]">30 fleet vehicles with date-lock availability and deposit protection.</p>
        </div>
        <div className="w-48">
          <Select label="Category" value={category} onChange={(e) => setCategory(e.target.value)}>
            <option value="">All Categories</option>
            <option value="sedan">Sedan</option>
            <option value="suv">SUV</option>
            <option value="van">Van</option>
            <option value="compact">Compact</option>
            <option value="luxury">Luxury</option>
          </Select>
        </div>
      </div>

      {err && <div role="alert" className="p-3.5 rounded-[12px] bg-[var(--color-danger-soft)] text-[var(--color-danger)] text-sm">{err}</div>}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
        <div className="lg:col-span-7 grid grid-cols-1 sm:grid-cols-2 gap-3 max-h-[580px] overflow-y-auto pr-1">
          {loading ? <Skeleton className="h-48 col-span-2" /> : cars.map((c) => (
            <button
              key={c.id}
              type="button"
              onClick={() => selectCar(c)}
              className={`p-4 rounded-[16px] border text-left transition-all cursor-pointer flex flex-col justify-between gap-3 ${
                selected?.id === c.id
                  ? 'border-[var(--color-primary)] bg-[var(--color-primary-soft)] shadow-[var(--shadow-2)]'
                  : 'border-[var(--color-line)] bg-[var(--color-surface)] hover:border-[var(--color-primary)]/50'
              }`}
            >
              <div>
                <div className="flex justify-between items-start gap-2">
                  <span className="font-semibold text-sm">{c.make} {c.model}</span>
                  <Badge tone="neutral">{c.city_code}</Badge>
                </div>
                <div className="flex items-center gap-3 text-xs text-[var(--color-muted)] mt-1.5 capitalize">
                  <span>{c.category}</span>
                  <span className="inline-flex items-center gap-1"><Gauge className="w-3 h-3" /> {c.transmission}</span>
                  <span className="inline-flex items-center gap-1"><Users className="w-3 h-3" /> {c.seats}</span>
                </div>
              </div>
              <div className="flex items-baseline justify-between pt-2 border-t border-[var(--color-line)]">
                <span className="font-display font-semibold text-base tabular-nums">
                  {formatMoney(c.daily_rate_minor, 'BDT', currency)} <span className="text-xs font-normal text-[var(--color-muted)]">/ day</span>
                </span>
                <span className="text-[11px] text-[var(--color-muted)] tabular-nums">Dep. {formatMoney(c.deposit_minor, 'BDT', currency)}</span>
              </div>
            </button>
          ))}
        </div>

        <div className="lg:col-span-5">
          {selected && (
            <Card elevated className="flex flex-col gap-4 sticky top-20">
              <div className="flex items-center justify-between gap-2">
                <h2 className="font-display text-lg font-semibold flex items-center gap-2">
                  <KeyRound className="w-4 h-4 text-[var(--color-primary)]" /> {selected.make} {selected.model}
                </h2>
                <Badge tone="oro">Deposit {formatMoney(selected.deposit_minor, 'BDT', currency)}</Badge>
              </div>
              <MapView
                center={selected.city_code === 'ROM' ? [41.9028, 12.4964] : selected.city_code === 'NYC' ? [40.7128, -74.006] : [23.7949, 90.4143]}
                markers={[{
                  lat: selected.city_code === 'ROM' ? 41.9028 : selected.city_code === 'NYC' ? 40.7128 : 23.7949,
                  lng: selected.city_code === 'ROM' ? 12.4964 : selected.city_code === 'NYC' ? -74.006 : 90.4143,
                  label: `${selected.city_code} Branch`,
                  tone: 'station',
                }]}
                height="150px"
              />

              {availability.length > 0 && (
                <div className="p-3 rounded-[12px] bg-[var(--color-warning-soft)] text-xs">
                  <div className="font-semibold mb-1">Unavailable Dates (Reserved):</div>
                  {availability.map((a, i) => (
                    <div key={i} className="tabular-nums">{a.start_date} → {a.end_date} ({a.status})</div>
                  ))}
                </div>
              )}

              {!booking ? (
                <form onSubmit={bookCar} className="flex flex-col gap-3.5">
                  <div className="grid grid-cols-2 gap-3">
                    <Input label="Start Date" type="date" value={startDate} onChange={(e) => setStartDate(e.target.value)} required />
                    <Input label="End Date" type="date" value={endDate} onChange={(e) => setEndDate(e.target.value)} required />
                  </div>
                  <Select label="Insurance Add-On" value={insurance} onChange={(e) => setInsurance(e.target.value)}>
                    <option value="none">No extra coverage (৳0/day)</option>
                    <option value="basic">Basic Protection (+৳250/day)</option>
                    <option value="full">Full Zero-Deductible (+৳550/day)</option>
                  </Select>
                  <Input label="Driver License No." value={license} onChange={(e) => setLicense(e.target.value)} required />
                  <Button type="submit" loading={busy}>Reserve Vehicle</Button>
                </form>
              ) : (
                <div className="flex flex-col gap-3">
                  <div className="p-3.5 rounded-[12px] bg-[var(--color-success-soft)] text-sm flex items-center gap-2">
                    <ShieldCheck className="w-4 h-4 text-[var(--color-success)] shrink-0" />
                    <span>Status: <strong className="uppercase">{booking.status}</strong> · {booking.days} days · {formatMoney(booking.total_minor, 'BDT', currency)}</span>
                  </div>
                  {booking.status === 'reserved' && !invoice && (
                    <div className="flex gap-2">
                      <Button variant="secondary" onClick={returnCar} className="flex-1">Return & Settle Deposit</Button>
                      <Button variant="danger" onClick={() => setConfirmCancel(true)}>Cancel</Button>
                    </div>
                  )}
                  {invoice && (
                    <div className="p-3.5 rounded-[12px] border border-[var(--color-line)] text-sm">
                      <div className="font-semibold tabular-nums">Final Invoice: {formatMoney(invoice.final_invoice_minor, 'BDT', currency)}</div>
                      <div className="text-xs text-[var(--color-muted)] tabular-nums">Deposit refunded: {formatMoney(invoice.deposit_refunded_minor, 'BDT', currency)}</div>
                    </div>
                  )}
                </div>
              )}
            </Card>
          )}
        </div>
      </div>

      <ConfirmDialog
        open={confirmCancel}
        title="Cancel car rental?"
        description="Your full reservation amount and security deposit will be refunded to your wallet."
        confirmLabel="Cancel & Refund"
        onConfirm={cancelRental}
        onCancel={() => setConfirmCancel(false)}
      />
    </div>
  );
};
