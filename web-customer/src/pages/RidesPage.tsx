import React, { useEffect, useState } from 'react';
import { useLocation, useSearchParams } from 'react-router-dom';
import { Bike, Car, MapPin, Share2, ShieldAlert, Star, CheckCircle2 } from 'lucide-react';
import {
  Badge, Button, Card, ConfirmDialog, CurrencyCode, Input, LiveAnnouncer,
  MapView, PlaceAutocomplete, Select, SelectedPlace, SimulatedBadge, Skeleton, StatusStepper, formatMoney,
} from '@andiamo/shared-ui';
import { api } from '../App';

const RIDE_STEPS = ['searching', 'accepted', 'arrived', 'in_progress', 'completed'];

export const RidesPage: React.FC<{ currency: CurrencyCode }> = ({ currency }) => {
  const [params] = useSearchParams();
  const [serviceType, setServiceType] = useState<'car' | 'bike'>(params.get('type') === 'bike' ? 'bike' : 'car');
  const destination = useLocation().state?.destination as SelectedPlace | undefined;
  const [cityCode, setCityCode] = useState(destination?.city_code || 'DAC');
  const [pickupPlace, setPickupPlace] = useState<SelectedPlace | null>(null);
  const [dropoffPlace, setDropoffPlace] = useState<SelectedPlace | null>(null);
  const [loadingPlaces, setLoadingPlaces] = useState(true);
  const [estimate, setEstimate] = useState<any>(null);
  const [selectedClass, setSelectedClass] = useState('car_economy');
  const [paymentMethod, setPaymentMethod] = useState('wallet');
  const [couponCode, setCouponCode] = useState('');
  const [simulateDriver, setSimulateDriver] = useState(true);
  const [activeRide, setActiveRide] = useState<any>(null);
  const [driverPos, setDriverPos] = useState<{ lat: number; lng: number } | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [confirmCancel, setConfirmCancel] = useState(false);
  const [ratingScore, setRatingScore] = useState(5);
  const [ratingComment, setRatingComment] = useState('');
  const [tipMajor, setTipMajor] = useState('0');
  const [rated, setRated] = useState(false);
  const [sosSent, setSosSent] = useState(false);

  useEffect(() => {
    setLoadingPlaces(true); setEstimate(null);
    api.request(`/places?city_id=${cityCode}`).then((list) => {
      if (list.length >= 2) {
        setPickupPlace({ place_id: list[0].id, name: list[0].name, address: list[0].address, city_code: list[0].city_code, lat: list[0].lat, lng: list[0].lng });
        const dLat = Number(params.get('dest_lat'));
        const dLng = Number(params.get('dest_lng'));
        const dName = params.get('dest_name');
        if (destination && (destination.city_code || 'DAC') === cityCode) setDropoffPlace(destination);
        else if (dLat && dLng && dName) {
          setDropoffPlace({ place_id: 'home-dest', name: dName, address: dName, lat: dLat, lng: dLng });
        } else {
          setDropoffPlace({ place_id: list[1].id, name: list[1].name, address: list[1].address, city_code: list[1].city_code, lat: list[1].lat, lng: list[1].lng });
        }
      }
    }).catch((e) => setError(e.message)).finally(() => setLoadingPlaces(false));
  }, [cityCode]);

  useEffect(() => {
    setSelectedClass(serviceType === 'bike' ? 'bike' : 'car_economy');
    setEstimate(null);
  }, [serviceType]);

  const pickup = pickupPlace;
  const dropoff = dropoffPlace;

  const fetchEstimate = async () => {
    if (!pickup || !dropoff) return;
    setError('');
    setBusy(true);
    try {
      const data = await api.request('/rides/estimate', {
        method: 'POST',
        body: JSON.stringify({
          service_type: serviceType,
          pickup_lat: pickup.lat, pickup_lng: pickup.lng,
          dropoff_lat: dropoff.lat, dropoff_lng: dropoff.lng,
          coupon_code: couponCode,
        }),
      });
      setEstimate(data);
      requestAnimationFrame(()=>document.getElementById('ride-options')?.focus());
    } catch (e: any) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  };

  const requestRide = async () => {
    if (!pickup || !dropoff) return;
    setError('');
    setBusy(true);
    try {
      const ride = await api.request('/rides', {
        method: 'POST',
        body: JSON.stringify({
          service_type: serviceType,
          vehicle_class: selectedClass,
          pickup_address: pickup.name, pickup_lat: pickup.lat, pickup_lng: pickup.lng,
          dropoff_address: dropoff.name, dropoff_lat: dropoff.lat, dropoff_lng: dropoff.lng,
          payment_method: paymentMethod,
          coupon_code: couponCode,
          simulate_driver: simulateDriver,
        }),
      });
      const full = await api.request(`/rides/${ride.id}`);
      setDriverPos(null); setActiveRide(full);
      setRated(false);
      setSosSent(false);
    } catch (e: any) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  };

  useEffect(() => {
    if (!activeRide?.id) return;
    const unsub = api.connectWS([`ride:${activeRide.id}`], (msg) => {
      if (msg.type === 'driver_location') {
        setDriverPos({ lat: msg.lat, lng: msg.lng });
      } else if (msg.type === 'ride_status') {
        api.request(`/rides/${activeRide.id}`).then(setActiveRide).catch(() => {});
      }
    });
    const timer = setInterval(() => {
      if (activeRide.status !== 'completed' && activeRide.status !== 'cancelled') {
        api.request(`/rides/${activeRide.id}`).then(setActiveRide).catch(() => {});
      }
    }, 3000);
    return () => { unsub(); clearInterval(timer); };
  }, [activeRide?.id, activeRide?.status]);

  const cancelRide = async () => {
    if (!activeRide) return;
    setConfirmCancel(false);
    try {
      await api.request(`/rides/${activeRide.id}/cancel`, { method: 'POST', body: JSON.stringify({ reason: 'Customer cancelled' }) });
      const updated = await api.request(`/rides/${activeRide.id}`);
      setActiveRide(updated);
    } catch (e: any) {
      setError(e.message);
    }
  };

  const triggerSOS = async () => {
    if (!activeRide) return;
    await api.request(`/rides/${activeRide.id}/sos`, { method: 'POST' });
    setSosSent(true);
  };

  const submitRating = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!activeRide) return;
    const tipMinor = Math.max(0, Math.round(Number(tipMajor || 0) * 100));
    await api.request(`/rides/${activeRide.id}/rate`, {
      method: 'POST',
      body: JSON.stringify({ score: ratingScore, comment: ratingComment, tip_minor: tipMinor }),
    });
    setRated(true);
  };

  const markers: any[] = [];
  if (pickup) markers.push({ lat: pickup.lat, lng: pickup.lng, label: `Pickup: ${pickup.name}`, tone: 'primary' });
  if (dropoff) markers.push({ lat: dropoff.lat, lng: dropoff.lng, label: `Dropoff: ${dropoff.name}`, tone: 'oro' });
  if (driverPos) markers.push({ lat: driverPos.lat, lng: driverPos.lng, label: 'Driver', tone: 'primary', pulse: true });
  else if (activeRide?.driver_lat) markers.push({ lat: activeRide.driver_lat, lng: activeRide.driver_lng, label: 'Driver', tone: 'primary', pulse: true });

  return (
    <div className="flex flex-col gap-5">
      <LiveAnnouncer message={activeRide ? `Ride status updated to ${activeRide.status}` : ''} />

      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="font-display text-2xl sm:text-3xl font-semibold">Car & Bike Rides</h1>
          <p className="text-sm text-[var(--color-muted)]">Choose your pickup and destination to compare fares.</p>
        </div>
        <div className="flex gap-2">
          <Button aria-pressed={serviceType==="car"} variant={serviceType === 'car' ? 'primary' : 'ghost'} size="sm" onClick={() => setServiceType('car')}>
            <Car className="w-4 h-4" strokeWidth={1.75} /> Car
          </Button>
          <Button aria-pressed={serviceType==='bike'} variant={serviceType === 'bike' ? 'primary' : 'ghost'} size="sm" onClick={() => setServiceType('bike')}>
            <Bike className="w-4 h-4" strokeWidth={1.75} /> Bike
          </Button>
        </div>
      </div>

      {error && (
        <div role="alert" className="p-3.5 rounded-[12px] bg-[var(--color-danger-soft)] text-[var(--color-danger)] text-sm">
          {error}
        </div>
      )}

      <div className="ride-layout">
        <div className="lg:col-span-7">
          <MapView
            center={pickup ? [pickup.lat, pickup.lng] : [23.8103, 90.4125]}
            markers={markers}
            polyline={estimate?.guidance?.provider === "google_routes" ? estimate.polyline : []}
            height="100%"
          />
        </div>

        <div className="lg:col-span-5 flex flex-col gap-4">
          {!activeRide ? (
            <Card elevated className="rounded-[24px] flex flex-col gap-4">
              {loadingPlaces ? (
                <div className="flex flex-col gap-3">
                  <Skeleton className="h-11" />
                  <Skeleton className="h-11" />
                  <Skeleton className="h-11" />
                </div>
              ) : (
                <>
                  <Select label="City" value={cityCode} onChange={(e) => { setCityCode(e.target.value); setEstimate(null); }}>
                    <option value="DAC">Dhaka (BDT)</option>
                    <option value="ROM">Rome (EUR)</option>
                    <option value="NYC">New York (USD)</option>
                  </Select>
                  <PlaceAutocomplete api={api} label="Pickup Location" cityCode={cityCode} value={pickupPlace} onSelect={(pl) => { setPickupPlace(pl); setEstimate(null); }} />
                  <PlaceAutocomplete api={api} label="Drop-off Location" cityCode={cityCode} value={dropoffPlace} onSelect={(pl) => { setDropoffPlace(pl); setEstimate(null); }} />
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <Input label="Promo Code" value={couponCode} onChange={(e) => setCouponCode(e.target.value)} placeholder="WELCOME20" />
                    <Select label="Payment" value={paymentMethod} onChange={(e) => setPaymentMethod(e.target.value)}>
                      <option value="wallet">Andiamo Wallet</option>
                      <option value="card_sim">Card (Simulated)</option>
                      <option value="cash">Cash</option>
                    </Select>
                  </div>
                  <label className="flex items-center gap-2 text-xs text-[var(--color-muted)] cursor-pointer min-h-[32px]">
                    <input type="checkbox" checked={simulateDriver} onChange={(e) => setSimulateDriver(e.target.checked)} />
                    Simulate a driver for this trip
                  </label>
                  <Button variant={estimate ? "secondary" : "primary"} onClick={fetchEstimate} loading={busy}>
                    <MapPin className="w-4 h-4" strokeWidth={1.75} /> Estimate Fare & Route
                  </Button>

                  {estimate && (
                    <div id="ride-options" tabIndex={-1} aria-label="Ride options" className="scroll-mt-24 flex flex-col gap-2.5 pt-3 border-t border-[var(--color-line)]">
                      <div className="flex justify-between text-xs text-[var(--color-muted)] tabular-nums">
                        <span>Fare distance: {estimate.distance_km} km</span>
                        <span>Est. Time: ~{estimate.duration_min} min</span>
                      </div>
                      {estimate.guidance?.provider === "google_routes" ? <p className="text-sm">Google Maps &middot; Driving estimate {estimate.guidance.distance_km} km &middot; {estimate.guidance.duration_min} min</p> : <p className="text-sm">Simulated distance and ETA &middot; Road guidance unavailable</p>}
                      {serviceType === "bike" && <p>One passenger &middot; Wear a helmet before departure.</p>}
                      {estimate.options.map((opt: any) => (
                        <button
                          key={opt.vehicle_class}
                          type="button"
                          aria-pressed={selectedClass === opt.vehicle_class} onClick={() => setSelectedClass(opt.vehicle_class)}
                          className={`p-3.5 rounded-[14px] border text-left flex items-center justify-between cursor-pointer transition-colors ${
                            selectedClass === opt.vehicle_class
                              ? 'border-[var(--color-primary)] bg-[var(--color-primary-soft)]'
                              : 'border-[var(--color-line)] hover:bg-[var(--color-line)]/20'
                          }`}
                        >
                          <div>
                            <div className="font-semibold text-base capitalize flex items-center gap-2">{serviceType==='bike'?<Bike/>:<Car/>}{opt.vehicle_class.replace('_', ' ')}</div>
                            <div className="text-[11px] text-[var(--color-muted)] tabular-nums">
                              Surge {opt.surge_multiplier}x · Tax {formatMoney(opt.tax_minor, 'BDT', currency)}
                            </div>
                          </div>
                          <div className="font-display font-semibold text-base tabular-nums">
                            {formatMoney(opt.total_minor, 'BDT', currency)}
                          </div>
                        </button>
                      ))}
                      <Button onClick={requestRide} loading={busy} className="mt-1">
                        Confirm & Request {serviceType === 'bike' ? 'Bike' : 'Car'}
                      </Button>
                    </div>
                  )}
                </>
              )}
            </Card>
          ) : (
            <Card elevated className="rounded-[24px] flex flex-col gap-4">
              <div className="flex items-center justify-between">
                <Badge tone={activeRide.status === 'completed' ? 'success' : activeRide.status === 'cancelled' ? 'neutral' : 'primary'}>
                  {activeRide.status.replace('_', ' ').toUpperCase()}
                </Badge>
                <SimulatedBadge label={simulateDriver ? "Simulated ride" : "Driver updates"} />
              </div>

              {activeRide.status !== 'cancelled' && (
                <StatusStepper steps={RIDE_STEPS} currentStep={activeRide.status} />
              )}

              {["accepted","arrived","searching"].includes(activeRide.status) && <div className="p-3.5 rounded-[14px] bg-[var(--color-accent-soft)] border border-[var(--color-accent)]/40 flex items-center justify-between">
                <div>
                  <span className="text-xs font-semibold block">Trip-Start OTP</span>
                  <span className="text-[11px] text-[var(--color-muted)]">Share with your driver at pickup</span>
                </div>
                <span className="font-mono font-bold text-xl tracking-widest tabular-nums">{activeRide.otp_code}</span>
              </div>}
              {activeRide.status === "completed" && <section aria-label="Trip receipt" className="rounded-2xl bg-[var(--color-primary-soft)] p-4 text-sm"><h2 className="text-xl">Trip receipt</h2><p>{activeRide.pickup_address} &rarr; {activeRide.dropoff_address}</p><p>{activeRide.distance_km} km &middot; {activeRide.duration_min} min &middot; {activeRide.payment_status}</p></section>}

              {activeRide.driver_name && (
                <div className="p-3 rounded-[12px] bg-[var(--color-bg)] border border-[var(--color-line)] text-sm flex flex-col gap-0.5">
                  <span className="font-semibold">{activeRide.driver_name}</span>
                  <span className="text-xs text-[var(--color-muted)]">{activeRide.vehicle_name} · {activeRide.vehicle_plate}</span>
                </div>
              )}

              <div className="text-sm border-t border-[var(--color-line)] pt-3 flex justify-between items-center">
                <span className="text-[var(--color-muted)]">Total Fare ({activeRide.payment_method})</span>
                <span className="font-display text-lg font-semibold tabular-nums">{formatMoney(activeRide.total_minor, 'BDT', currency)}</span>
              </div>

              <div className="flex flex-wrap gap-2">
                {['searching', 'accepted', 'arrived'].includes(activeRide.status) && (
                  <Button variant="danger" size="sm" onClick={() => setConfirmCancel(true)}>Cancel Ride</Button>
                )}
                <Button variant="danger" size="sm" onClick={triggerSOS}>
                  <ShieldAlert className="w-4 h-4" strokeWidth={1.75} /> {sosSent ? 'SOS Dispatched' : 'SOS'}
                </Button>
                <a
                  href={`/share/${activeRide.share_token}`}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1.5 px-3.5 min-h-[44px] rounded-[12px] border border-[var(--color-line)] bg-[var(--color-surface)] text-xs font-medium text-[var(--color-ink)] no-underline hover:bg-[var(--color-line)]/30"
                >
                  <Share2 className="w-4 h-4" strokeWidth={1.75} /> Share Trip
                </a>
              </div>

              {activeRide.status === 'completed' && !rated && (
                <form onSubmit={submitRating} className="pt-3 border-t border-[var(--color-line)] flex flex-col gap-3">
                  <div className="flex items-center gap-2 text-sm font-semibold">
                    <CheckCircle2 className="w-4 h-4 text-[var(--color-success)]" /> Receipt Paid ({activeRide.payment_status})
                  </div>
                  <div className="flex items-center gap-1">
                    {[1, 2, 3, 4, 5].map((s) => (
                      <button key={s} type="button" onClick={() => setRatingScore(s)} className="min-w-[40px] min-h-[40px] flex items-center justify-center cursor-pointer" aria-label={`Rate ${s} stars`}>
                        <Star className={`w-5 h-5 ${s <= ratingScore ? 'fill-[var(--color-accent)] text-[var(--color-accent)]' : 'text-[var(--color-muted)]'}`} />
                      </button>
                    ))}
                  </div>
                  <Input label="Comment" value={ratingComment} onChange={(e) => setRatingComment(e.target.value)} placeholder="Smooth ride!" />
                  <Input label="Optional Tip (BDT)" type="number" min="0" value={tipMajor} onChange={(e) => setTipMajor(e.target.value)} />
                  <Button type="submit">Submit Rating & Tip</Button>
                </form>
              )}

              {(activeRide.status === 'completed' || activeRide.status === 'cancelled') && (
                <Button variant="secondary" onClick={() => { setActiveRide(null); setEstimate(null); setDriverPos(null); }}>
                  Book Another Ride
                </Button>
              )}
            </Card>
          )}
        </div>
      </div>

      <ConfirmDialog
        open={confirmCancel}
        title="Cancel this ride?"
        description="Your driver dispatch will be stopped. You can request a new ride anytime."
        confirmLabel="Cancel Ride"
        onConfirm={cancelRide}
        onCancel={() => setConfirmCancel(false)}
      />
    </div>
  );
};
