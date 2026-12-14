import React, { useEffect, useState } from 'react';
import { LogOut, Navigation, ShieldCheck, Car, Utensils, Package, Power, WifiOff, MapPinOff } from 'lucide-react';
import {
  ApiClient, AuthScreen, AuthUser, Badge, Button, Card, ConfirmDialog,
  EmptyState, Input, LiveAnnouncer, MapView, Skeleton, StatusStepper, Tabs, ThemeToggle, formatMoney,
} from '@andiamo/shared-ui';

export const api = new ApiClient('andiamo_driver');

export default function App() {
  const [user, setUser] = useState<AuthUser | null>(() => api.getStoredUser());
  const [tab, setTab] = useState<'jobs' | 'earnings' | 'docs'>('jobs');
  const [profile, setProfile] = useState<any>(null);
  const [jobs, setJobs] = useState<any>(null);
  const [earnings, setEarnings] = useState<any>(null);
  const [docs, setDocs] = useState<any[]>([]);
  const [otpInputs, setOtpInputs] = useState<Record<string, string>>({});
  const [confirmPayout, setConfirmPayout] = useState(false);
  const [statusAnnouncement, setStatusAnnouncement] = useState('');
  const [gpsStatus, setGpsStatus] = useState<'checking' | 'granted' | 'denied' | 'unavailable'>('checking');
  const [isNetworkOnline, setIsNetworkOnline] = useState(() => navigator.onLine);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    const onOnline = () => setIsNetworkOnline(true);
    const onOffline = () => setIsNetworkOnline(false);
    window.addEventListener('online', onOnline);
    window.addEventListener('offline', onOffline);
    if (!navigator.geolocation) {
      setGpsStatus('unavailable');
    } else {
      navigator.geolocation.getCurrentPosition(
        () => setGpsStatus('granted'),
        () => setGpsStatus('denied'),
        { timeout: 3000 }
      );
    }
    return () => {
      window.removeEventListener('online', onOnline);
      window.removeEventListener('offline', onOffline);
    };
  }, []);

  const loadAll = async () => {
    if (!user) return;
    setLoading(true);
    try {
      const [p, j, e, d] = await Promise.all([
        api.request('/driver/profile'),
        api.request('/driver/jobs'),
        api.request('/driver/earnings'),
        api.request('/driver/documents'),
      ]);
      setProfile(p);
      setJobs(j);
      setEarnings(e);
      setDocs(d);
    } catch (err: any) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (!user) return;
    loadAll();
    const unsub = api.connectWS(['driver:dispatch'], (msg) => {
      if (msg.type === 'ride_request') setStatusAnnouncement('New ride request available');
      loadAll();
    });
    const t = setInterval(loadAll, 5000);
    return () => { unsub(); clearInterval(t); };
  }, [user?.id]);

  if (!user) {
    return (
      <AuthScreen
        api={api}
        appTitle="Driver & Courier Partner"
        appSubtitle="Go online, accept rides, food deliveries & parcels."
        demoAccounts={[
          { label: 'Demo Driver (Tariqul)', email: 'driver@andiamo.demo', password: 'Andiamo@2026' },
        ]}
        onSuccess={setUser}
      />
    );
  }

  const toggleOnline = async () => {
    if (!profile) return;
    setError('');
    try {
      await api.request('/driver/availability', {
        method: 'POST',
        body: JSON.stringify({ is_online: !profile.is_online }),
      });
      setStatusAnnouncement(!profile.is_online ? 'You are now online' : 'You are now offline');
      await loadAll();
    } catch (e: any) {
      setError(e.message);
    }
  };

  const act = async (path: string, body?: any) => {
    setError('');
    try {
      await api.request(path, {
        method: 'POST',
        body: body ? JSON.stringify(body) : undefined,
      });
      await loadAll();
    } catch (e: any) {
      setError(e.message);
    }
  };

  const logout = async () => {
    await api.request('/auth/logout', { method: 'POST', body: JSON.stringify({ refresh_token: api.getRefreshToken() }) }).catch(() => {});
    api.clearSession();
    setUser(null);
  };

  const totalJobs = (jobs?.rides?.length || 0) + (jobs?.orders?.length || 0) + (jobs?.parcels?.length || 0);

  return (
    <div className="min-h-screen bg-[var(--color-bg)] text-[var(--color-ink)] pb-16">
      <LiveAnnouncer message={statusAnnouncement} />

      <header className="sticky top-0 z-20 bg-[var(--color-surface)]/95 backdrop-blur border-b border-[var(--color-line)] px-4 h-16 flex items-center justify-between">
        <div className="flex items-center gap-2.5">
          <div className="w-9 h-9 rounded-[12px] bg-[var(--color-primary)] text-[var(--on-primary)] flex items-center justify-center">
            <Navigation className="w-5 h-5" strokeWidth={1.75} />
          </div>
          <div>
            <span className="font-display font-semibold text-base block leading-none">ANDIAMO</span>
            <span className="text-[10px] uppercase tracking-[0.16em] text-[var(--color-muted)]">Driver & Courier</span>
          </div>
        </div>
        <div className="flex items-center gap-2">
          <ThemeToggle />
          <Button variant="ghost" size="sm" onClick={logout} aria-label="Sign out"><LogOut className="w-4 h-4" /></Button>
        </div>
      </header>

      <main className="max-w-xl mx-auto p-4 flex flex-col gap-4">
        {!isNetworkOnline && (
          <div role="alert" className="p-3 rounded-[12px] bg-[var(--color-danger-soft)] text-[var(--color-danger)] text-xs font-medium flex items-center gap-2">
            <WifiOff className="w-4 h-4 shrink-0" /> Connection lost. Realtime dispatch paused until network reconnects.
          </div>
        )}
        {(gpsStatus === 'denied' || gpsStatus === 'unavailable') && (
          <div role="status" className="p-3 rounded-[12px] bg-[var(--color-warning-soft)] text-[var(--color-ink)] text-xs flex items-center gap-2">
            <MapPinOff className="w-4 h-4 text-[var(--color-warning)] shrink-0" />
            <span>GPS {gpsStatus === 'denied' ? 'permission denied' : 'unavailable'} — using last known city coordinates.</span>
          </div>
        )}
        {error && (
          <div role="alert" className="p-3.5 rounded-[12px] bg-[var(--color-danger-soft)] text-[var(--color-danger)] text-sm">
            {error}
          </div>
        )}

        <Card elevated className="flex items-center justify-between gap-3">
          <div>
            <h1 className="font-display text-xl font-semibold">{user.full_name}</h1>
            <div className="flex flex-wrap items-center gap-2 mt-1">
              <Badge tone={profile?.verification_status === 'approved' ? 'success' : 'warning'}>
                <ShieldCheck className="w-3.5 h-3.5" /> {profile?.verification_status || 'loading'}
              </Badge>
              {profile && <span className="text-xs font-medium text-[var(--color-muted)] tabular-nums">★ {profile.rating_avg} ({profile.rating_count})</span>}
            </div>
          </div>
          <Button
            variant={profile?.is_online ? 'primary' : 'secondary'}
            size="md"
            onClick={toggleOnline}
            aria-pressed={!!profile?.is_online} className="min-w-[120px] shrink-0"
          >
            <Power className="w-4 h-4" />
            {profile?.is_online ? 'Go offline' : 'Go Online'}
          </Button>
        </Card>

        <Tabs
          items={[
            { id: 'jobs', label: 'Active Queue', badge: totalJobs },
            { id: 'earnings', label: 'Earnings' },
            { id: 'docs', label: 'Vehicle & Docs' },
          ]}
          activeId={tab}
          onChange={(id) => setTab(id as any)}
          className="w-full justify-between"
        />

        {tab === 'jobs' && (
          loading && !jobs ? <Skeleton className="h-48" /> : (
            <div className="flex flex-col gap-4">
              {profile && (
                <MapView
                  center={[profile.current_lat || 23.7949, profile.current_lng || 90.4143]}
                  markers={[{ lat: profile.current_lat || 23.7949, lng: profile.current_lng || 90.4143, label: 'Your Location', tone: 'primary', pulse: profile.is_online }]}
                  height="clamp(240px,32vh,360px)"
                />
              )}
              <section className="flex flex-col gap-2.5">
                <h2 className="font-display text-lg font-semibold flex items-center gap-2">
                  <Car className="w-4 h-4 text-[var(--color-primary)]" /> Rides ({jobs?.rides?.length || 0})
                </h2>
                {(!jobs?.rides || jobs.rides.length === 0) ? (
                  <EmptyState title="No active rides" description="Stay online to receive incoming car or bike ride requests." />
                ) : (
                  jobs.rides.map((r: any) => (
                    <Card key={r.id} elevated className="flex flex-col gap-3">
                      <div className="flex justify-between items-center">
                        <Badge tone="primary">{r.service_type.toUpperCase()} · {r.status.replace('_', ' ')}</Badge>
                        <span className="font-display font-semibold text-lg tabular-nums">{formatMoney(r.total_minor, 'BDT', 'BDT')}</span>
                      </div>
                      <StatusStepper steps={['searching', 'accepted', 'arrived', 'in_progress', 'completed']} currentStep={r.status} />
                      <div className="text-sm bg-[var(--color-bg)] p-3 rounded-[12px] border border-[var(--color-line)]">
                        <div className="font-semibold">{r.pickup_address}</div>
                        <div className="text-xs text-[var(--color-muted)] mt-0.5">→ {r.dropoff_address} ({r.distance_km} km)</div>
                      </div>
                      <div className="flex flex-wrap gap-2">
                        {r.status === 'searching' && (
                          <>
                            <Button size="lg" className="flex-1" onClick={() => act(`/driver/rides/${r.id}/accept`)}>Accept Ride</Button>
                            <Button size="lg" variant="ghost" onClick={() => act(`/driver/rides/${r.id}/decline`)}>Decline</Button>
                          </>
                        )}
                        {r.status === 'accepted' && (
                          <Button size="lg" className="w-full" onClick={() => act(`/driver/rides/${r.id}/arrive`)}>Mark Arrived at Pickup</Button>
                        )}
                        {r.status === 'arrived' && (
                          <div className="flex gap-2 w-full items-end">
                            <Input
                              label="Customer Trip-Start OTP"
                              placeholder="4-digit OTP"
                              value={otpInputs[r.id] || ''}
                              onChange={(e) => setOtpInputs({ ...otpInputs, [r.id]: e.target.value })}
                            />
                            <Button size="lg" className="shrink-0" onClick={() => act(`/driver/rides/${r.id}/start`, { otp: otpInputs[r.id] || '' })}>
                              Start Trip
                            </Button>
                          </div>
                        )}
                        {r.status === 'in_progress' && (
                          <Button size="lg" className="w-full" onClick={() => act(`/driver/rides/${r.id}/complete`)}>Complete & Collect Fare</Button>
                        )}
                      </div>
                    </Card>
                  ))
                )}
              </section>

              {jobs?.orders?.length > 0 && (
                <section className="flex flex-col gap-2.5">
                  <h2 className="font-display text-lg font-semibold flex items-center gap-2">
                    <Utensils className="w-4 h-4 text-[var(--color-primary)]" /> Food Deliveries ({jobs.orders.length})
                  </h2>
                  {jobs.orders.map((o: any) => (
                    <Card key={o.id} className="flex flex-col gap-2.5">
                      <div className="flex justify-between items-center">
                        <span className="font-semibold text-sm">{o.restaurant_name}</span>
                        <Badge tone="oro">{o.status}</Badge>
                      </div>
                      <p className="text-xs text-[var(--color-muted)]">Deliver to: {o.delivery_address}</p>
                      <div className="flex gap-2">
                        {o.status === 'ready' && <Button size="md" className="flex-1" onClick={() => act(`/driver/orders/${o.id}/accept`)}>Claim Delivery</Button>}
                        {o.status === 'ready' && <Button size="md" variant="secondary" onClick={() => act(`/driver/orders/${o.id}/pickup`)}>Mark Picked Up</Button>}
                        {o.status === 'picked_up' && <Button size="md" className="w-full" onClick={() => act(`/driver/orders/${o.id}/deliver`)}>Mark Delivered</Button>}
                      </div>
                    </Card>
                  ))}
                </section>
              )}

              {jobs?.parcels?.length > 0 && (
                <section className="flex flex-col gap-2.5">
                  <h2 className="font-display text-lg font-semibold flex items-center gap-2">
                    <Package className="w-4 h-4 text-[var(--color-primary)]" /> Parcels ({jobs.parcels.length})
                  </h2>
                  {jobs.parcels.map((p: any) => (
                    <Card key={p.id} className="flex flex-col gap-2.5">
                      <div className="flex justify-between items-center">
                        <span className="font-mono text-xs font-bold">{p.tracking_code}</span>
                        <Badge tone="primary">{p.status}</Badge>
                      </div>
                      <p className="text-xs text-[var(--color-muted)]">{p.pickup_address} → {p.dropoff_address} ({p.recipient_name})</p>
                      <div className="flex flex-wrap gap-2">
                        {p.status === 'created' && <Button size="md" className="w-full" onClick={() => act(`/driver/parcels/${p.id}/accept`)}>Accept Parcel</Button>}
                        {p.status === 'assigned' && <Button size="md" className="w-full" onClick={() => act(`/driver/parcels/${p.id}/pickup`)}>Mark In Transit</Button>}
                        {p.status === 'in_transit' && (
                          <div className="flex gap-2 w-full items-end">
                            <Input
                              label="Recipient OTP"
                              placeholder="4-digit OTP"
                              value={otpInputs[p.id] || ''}
                              onChange={(e) => setOtpInputs({ ...otpInputs, [p.id]: e.target.value })}
                            />
                            <Button size="md" className="shrink-0" onClick={() => act(`/driver/parcels/${p.id}/deliver`, { otp: otpInputs[p.id] || '' })}>
                              Confirm POD
                            </Button>
                          </div>
                        )}
                      </div>
                    </Card>
                  ))}
                </section>
              )}
            </div>
          )
        )}

        {tab === 'earnings' && earnings && (
          <Card elevated className="flex flex-col gap-4">
            <h2 className="font-display text-xl font-semibold">Earnings & Payouts</h2>
            <div className="grid grid-cols-2 gap-3">
              <div className="p-4 rounded-[14px] bg-[var(--color-primary-soft)]">
                <span className="text-xs text-[var(--color-muted)] block">Today</span>
                <div className="font-display text-2xl font-semibold tabular-nums mt-0.5">{formatMoney(earnings.today_minor, 'BDT', 'BDT')}</div>
              </div>
              <div className="p-4 rounded-[14px] bg-[var(--color-accent-soft)]">
                <span className="text-xs text-[var(--color-muted)] block">Wallet Balance</span>
                <div className="font-display text-2xl font-semibold tabular-nums mt-0.5">{formatMoney(earnings.wallet_minor, 'BDT', 'BDT')}</div>
              </div>
            </div>
            <div className="text-xs text-[var(--color-muted)] tabular-nums">
              Completed rides: <strong>{earnings.completed_rides}</strong> · Weekly total: <strong>{formatMoney(earnings.week_minor, 'BDT', 'BDT')}</strong>
            </div>
            <Button size="lg" onClick={() => setConfirmPayout(true)}>
              Request Simulated Payout (৳500)
            </Button>
          </Card>
        )}

        {tab === 'docs' && (
          <div className="flex flex-col gap-3">
            <Card>
              <h2 className="font-display text-lg font-semibold mb-2">Registered Vehicles</h2>
              {profile?.vehicles?.map((v: any) => (
                <div key={v.id} className="flex justify-between items-center py-2.5 border-b border-[var(--color-line)] last:border-none text-sm">
                  <div>
                    <div className="font-semibold">{v.make} {v.model}</div>
                    <div className="text-xs text-[var(--color-muted)] capitalize">{v.vehicle_type.replace('_', ' ')} · {v.color}</div>
                  </div>
                  <Badge tone={v.is_active ? 'success' : 'neutral'} className="font-mono">{v.plate_no}</Badge>
                </div>
              ))}
            </Card>
            <Card>
              <h2 className="font-display text-lg font-semibold mb-2">Verification Documents</h2>
              {docs.length === 0 ? (
                <p className="text-xs text-[var(--color-muted)]">License <span className="font-mono">{profile?.license_no}</span> verified during onboarding.</p>
              ) : docs.map((d) => (
                <div key={d.id} className="flex justify-between py-2 text-sm">
                  <span>{d.file_name}</span>
                  <Badge>{d.status}</Badge>
                </div>
              ))}
            </Card>
          </div>
        )}
      </main>

      <ConfirmDialog
        open={confirmPayout}
        title="Request simulated payout?"
        description="৳500 will be debited from your partner wallet into your simulated bank payout ledger."
        confirmLabel="Confirm Payout"
        tone="primary"
        onConfirm={() => { setConfirmPayout(false); act('/driver/payouts', { amount_minor: 50000 }); }}
        onCancel={() => setConfirmPayout(false)}
      />
    </div>
  );
}
