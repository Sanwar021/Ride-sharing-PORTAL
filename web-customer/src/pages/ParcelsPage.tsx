import React, { useEffect, useState } from 'react';
import { Package, Search, ShieldCheck } from 'lucide-react';
import { Badge, Button, Card, CurrencyCode, Input, MapView, PlaceAutocomplete, Select, StatusStepper, formatMoney } from '@andiamo/shared-ui';
import { api } from '../App';

const PARCEL_STEPS = ['created', 'assigned', 'in_transit', 'delivered'];

export const ParcelsPage: React.FC<{ currency: CurrencyCode }> = ({ currency }) => {
  const [places, setPlaces] = useState<any[]>([]);
  const [pickupId, setPickupId] = useState('');
  const [dropoffId, setDropoffId] = useState('');
  const [recipientName, setRecipientName] = useState('Karim Hossain');
  const [recipientPhone, setRecipientPhone] = useState('+8801711223344');
  const [sizeTier, setSizeTier] = useState('medium');
  const [speedTier, setSpeedTier] = useState('express');
  const [weightKg, setWeightKg] = useState('2.5');
  const [isFragile, setIsFragile] = useState(true);
  const [isInsured, setIsInsured] = useState(true);
  const [estimate, setEstimate] = useState<any>(null);
  const [created, setCreated] = useState<any>(null);
  const [trackCode, setTrackCode] = useState('');
  const [tracked, setTracked] = useState<any>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');

  useEffect(() => {
    api.request('/places').then((list) => {
      setPlaces(list);
      const dac = list.filter((p: any) => p.city_code === 'DAC');
      if (dac.length >= 2) {
        setPickupId(dac[0].id);
        setDropoffId(dac[2]?.id || dac[1].id);
      }
    });
  }, []);

  const pickup = places.find((p) => p.id === pickupId);
  const dropoff = places.find((p) => p.id === dropoffId);

  useEffect(()=>setEstimate(null),[pickupId,dropoffId,sizeTier,speedTier,weightKg,isFragile,isInsured]);
  const getEstimate = async () => {
    try {
    if (!pickup || !dropoff) return;
    setErr('');
    const res = await api.request('/parcels/estimate', {
      method: 'POST',
      body: JSON.stringify({
        pickup_lat: pickup.lat, pickup_lng: pickup.lng,
        dropoff_lat: dropoff.lat, dropoff_lng: dropoff.lng,
        size_tier: sizeTier, speed_tier: speedTier, weight_kg: Number(weightKg),
        is_fragile: isFragile, is_insured: isInsured,
      }),
    });
    setEstimate(res);
    } catch(e:any){setErr(e.message)}
  };

  const createParcel = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!pickup || !dropoff) return;
    setErr('');
    setBusy(true);
    try {
      const res = await api.request('/parcels', {
        method: 'POST',
        body: JSON.stringify({
          pickup_address: pickup.name, pickup_lat: pickup.lat, pickup_lng: pickup.lng,
          dropoff_address: dropoff.name, dropoff_lat: dropoff.lat, dropoff_lng: dropoff.lng,
          recipient_name: recipientName, recipient_phone: recipientPhone,
          size_tier: sizeTier, speed_tier: speedTier, weight_kg: Number(weightKg),
          is_fragile: isFragile, is_insured: isInsured, payment_method: 'wallet',
        }),
      });
      const full = await api.request(`/parcels/${res.id}`);
      setCreated(full);
      setTrackCode(full.tracking_code);
    } catch (e: any) {
      setErr(e.message);
    } finally {
      setBusy(false);
    }
  };

  const track = async (e?: React.FormEvent) => {
    e?.preventDefault();
    if (!trackCode) return;
    setErr('');
    try {
      const res = await api.request(`/parcels/track/${encodeURIComponent(trackCode)}`);
      setTracked(res);
    } catch (e: any) {
      setErr(e.message);
    }
  };

  return (
    <div className="flex flex-col gap-5">
      <div>
        <h1 className="font-display text-2xl sm:text-3xl font-semibold">Parcel & Courier</h1>
        <p className="text-sm text-[var(--color-muted)]">Send packages or products to any person with recipient OTP proof of delivery.</p>
      </div>
      {err && <div role="alert" className="p-3.5 rounded-[12px] bg-[var(--color-danger-soft)] text-[var(--color-danger)] text-sm">{err}</div>}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
        <Card elevated className="lg:col-span-7 flex flex-col gap-4">
          <h2 className="font-display text-lg font-semibold">Create Shipment</h2>
          <form onSubmit={createParcel} className="flex flex-col gap-3.5">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              {([pickup,dropoff] as const).map((place,i) => <PlaceAutocomplete key={i} api={api} label={i ? 'Drop-off' : 'Pickup'} value={place && {...place,place_id:place.id}} onSelect={p=>{
                setPlaces(prev=>[...prev.filter(v=>v.id!==p.place_id),{...p,id:p.place_id}]);
                (i ? setDropoffId : setPickupId)(p.place_id);
              }} />)}
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <Input label="Recipient Name" value={recipientName} onChange={(e) => setRecipientName(e.target.value)} required />
              <Input label="Recipient Phone" value={recipientPhone} onChange={(e) => setRecipientPhone(e.target.value)} required />
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <Select label="Size Tier" value={sizeTier} onChange={(e) => setSizeTier(e.target.value)}>
                <option value="small">Small (up to 3kg)</option>
                <option value="medium">Medium (up to 10kg)</option>
                <option value="large">Large (up to 25kg)</option>
              </Select>
              <Select label="Delivery Speed" value={speedTier} onChange={(e) => setSpeedTier(e.target.value)}>
                <option value="standard">Standard</option>
                <option value="express">Express (+40%)</option>
              </Select>
              <Input label="Weight (kg)" type="number" step="0.5" min="0.5" value={weightKg} onChange={(e) => setWeightKg(e.target.value)} />
            </div>
            <div className="flex flex-wrap gap-4 text-xs pt-1">
              <label className="flex items-center gap-2 cursor-pointer min-h-[32px]"><input type="checkbox" checked={isFragile} onChange={(e) => setIsFragile(e.target.checked)} /> Fragile handling (+৳50)</label>
              <label className="flex items-center gap-2 cursor-pointer min-h-[32px]"><input type="checkbox" checked={isInsured} onChange={(e) => setIsInsured(e.target.checked)} /> Parcel insurance (+৳75)</label>
            </div>
            <div className="flex flex-wrap gap-2.5 pt-2">
              <Button type="button" variant="secondary" onClick={getEstimate}>Calculate Price</Button>
              <Button type="submit" loading={busy}>Create Shipment</Button>
            </div>
            {estimate && (
              <div className="p-3 rounded-[12px] bg-[var(--color-primary-soft)] text-sm font-semibold tabular-nums text-[var(--color-primary)]">
                Estimated Price ({estimate.distance_km} km · ~{estimate.duration_min} min): {formatMoney(estimate.price_minor, 'BDT', currency)}
              </div>
            )}
          </form>
        </Card>

        <div className="lg:col-span-5 flex flex-col gap-4">
          {pickup && dropoff && (
            <MapView
              center={[pickup.lat, pickup.lng]} polyline={estimate?.guidance?.provider==="google_routes"?estimate.guidance.polyline:[]}
              markers={[
                { lat: pickup.lat, lng: pickup.lng, label: `Pickup: ${pickup.name}`, tone: 'primary' },
                { lat: dropoff.lat, lng: dropoff.lng, label: `Dropoff: ${dropoff.name}`, tone: 'oro' },
              ]}
              height="200px"
            />
          )}
          {created && (
            <Card elevated className="flex flex-col gap-3 border-[var(--color-primary)]">
              <div className="flex items-center justify-between">
                <span className="font-mono font-bold text-base">{created.tracking_code}</span>
                <Badge tone="primary">{created.status}</Badge>
              </div>
              <StatusStepper steps={PARCEL_STEPS} currentStep={created.status} />
              <div className="p-3 rounded-[12px] bg-[var(--color-accent-soft)] flex items-center justify-between text-xs">
                <span className="flex items-center gap-1.5 font-medium"><ShieldCheck className="w-4 h-4 text-[var(--color-accent)]" /> Recipient Delivery OTP</span>
                <strong className="font-mono text-base tracking-widest">{created.delivery_otp}</strong>
              </div>
              <div className="flex flex-col gap-1.5 border-t border-[var(--color-line)] pt-2 text-xs">
                {created.events?.map((ev: any, i: number) => (
                  <div key={i} className="flex justify-between gap-2">
                    <span className="font-semibold capitalize">{ev.status}</span>
                    <span className="text-[var(--color-muted)]">{ev.note}</span>
                  </div>
                ))}
              </div>
            </Card>
          )}
          <Card>
            <h2 className="font-display text-lg font-semibold mb-3 flex items-center gap-2"><Package className="w-4 h-4 text-[var(--color-primary)]" /> Track Shipment</h2>
            <form onSubmit={track} className="flex gap-2 items-end">
              <Input label="Tracking Code" placeholder="AND-XXXXXXXX" value={trackCode} onChange={(e) => setTrackCode(e.target.value)} />
              <Button type="submit" className="shrink-0"><Search className="w-4 h-4" /> Track</Button>
            </form>
            {tracked && (
              <div className="mt-3 p-3.5 rounded-[12px] bg-[var(--color-primary-soft)] text-sm flex flex-col gap-1.5">
                <div className="flex justify-between items-center font-semibold">
                  <span className="font-mono">{tracked.tracking_code}</span>
                  <Badge tone="primary">{tracked.status}</Badge>
                </div>
                <div className="text-xs text-[var(--color-muted)]">{tracked.pickup_address} → {tracked.dropoff_address}</div>
              </div>
            )}
          </Card>
        </div>
      </div>
    </div>
  );
};
