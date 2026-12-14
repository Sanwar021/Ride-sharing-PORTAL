import React, { useEffect, useState } from 'react';
import { BarChart, Bar, XAxis, YAxis, Tooltip, ResponsiveContainer } from 'recharts';
import { Download, LogOut, Shield } from 'lucide-react';
import {
  ApiClient, AuthScreen, AuthUser, Badge, Button, Card,
  ConfirmDialog, Input, MapView, Tabs, ThemeToggle, formatMoney,
} from '@andiamo/shared-ui';

export const api = new ApiClient('andiamo_admin');
const API_BASE = (import.meta as any).env?.VITE_API_URL || 'http://localhost:8080';

export default function App() {
  const [user, setUser] = useState<AuthUser | null>(() => api.getStoredUser());
  const [tab, setTab] = useState<'overview' | 'approvals' | 'pricing' | 'users' | 'audit'>('overview');
  const [kpis, setKpis] = useState<any>(null);
  const [liveTrips, setLiveTrips] = useState<any[]>([]);
  const [approvals, setApprovals] = useState<any[]>([]);
  const [pricing, setPricing] = useState<any[]>([]);
  const [coupons, setCoupons] = useState<any[]>([]);
  const [users, setUsers] = useState<any[]>([]);
  const [audit, setAudit] = useState<any[]>([]);
  const [couponCode, setCouponCode] = useState('');
  const [couponVal, setCouponVal] = useState('15');
  const [rejectTarget, setRejectTarget] = useState<string | null>(null);

  const [exportError,setExportError]=useState('');
  const download=async()=>{
    setExportError('');
    try {
      const response=await fetch(API_BASE+'/api/v1/admin/reports/export.csv',{headers:{Authorization:'Bearer '+api.getAccessToken()}});
      if(!response.ok) throw Error();
      const url=URL.createObjectURL(await response.blob());
      const link=document.createElement('a');
      link.href=url;
      link.download='andiamo-report.csv';
      link.click();
      setTimeout(()=>URL.revokeObjectURL(url),1000);
    } catch { setExportError('Export failed. Check your connection and sign in again.'); }
  };
  const loadAll = async () => {
    if (!user) return;
    const [k, lt, ap, pr, cp, us, au] = await Promise.all([
      api.request('/admin/kpis'),
      api.request('/admin/live-trips'),
      api.request('/admin/approvals'),
      api.request('/admin/pricing'),
      api.request('/admin/coupons'),
      api.request('/admin/users'),
      api.request('/admin/audit-logs'),
    ]);
    setKpis(k); setLiveTrips(lt); setApprovals(ap); setPricing(pr); setCoupons(cp); setUsers(us); setAudit(au);
  };

  useEffect(() => { loadAll(); }, [user?.id]);

  if (!user) {
    return (
      <AuthScreen
        api={api}
        appTitle="Admin Operations Console"
        appSubtitle="Monitor all 7 services, approvals, pricing, refunds & audit logs."
        demoAccounts={[
          { label: 'Demo Admin (Sofia)', email: 'admin@andiamo.demo', password: 'Andiamo@2026' },
        ]}
        onSuccess={setUser}
      />
    );
  }

  const decide = async (id: string, status: 'approved' | 'rejected') => {
    await api.request(`/admin/approvals/${id}/decision`, { method: 'POST', body: JSON.stringify({ status }) });
    setRejectTarget(null);
    loadAll();
  };

  const bumpSurge = async (id: string, current: number) => {
    const next = current >= 1.5 ? 1.0 : Number((current + 0.25).toFixed(2));
    await api.request(`/admin/pricing/${id}`, { method: 'PATCH', body: JSON.stringify({ surge_multiplier: next, base_fare_minor: 0 }) });
    loadAll();
  };

  const createCoupon = async (e: React.FormEvent) => {
    e.preventDefault();
    await api.request('/admin/coupons', { method: 'POST', body: JSON.stringify({ code: couponCode.toUpperCase(), discount_value: Number(couponVal) }) });
    setCouponCode('');
    loadAll();
  };

  const logout = async () => {
    await api.request('/auth/logout', { method: 'POST', body: JSON.stringify({ refresh_token: api.getRefreshToken() }) }).catch(() => {});
    api.clearSession();
    setUser(null);
  };

  const pendingApprovals = approvals.filter((a) => a.verification_status === 'pending').length;

  return (
    <div className="min-h-screen bg-[var(--color-bg)] text-[var(--color-ink)]">
      <header className="sticky top-0 z-20 bg-[var(--color-surface)]/95 backdrop-blur border-b border-[var(--color-line)] px-4 sm:px-6 h-16 flex items-center justify-between gap-2">
        <div className="flex items-center gap-2.5 min-w-0">
          <div className="w-9 h-9 rounded-[12px] bg-[var(--color-primary)] text-[var(--on-primary)] flex items-center justify-center shrink-0">
            <Shield className="w-5 h-5" strokeWidth={1.75} />
          </div>
          <div className="min-w-0">
            <span className="font-display font-semibold text-base block leading-none truncate">ANDIAMO Admin</span>
            <span className="hidden sm:block text-[10px] uppercase tracking-[0.16em] text-[var(--color-muted)]">Operations</span>
          </div>
        </div>
        <div className="flex items-center gap-1 shrink-0">
          <Button variant="secondary" size="sm" aria-label="CSV Export" onClick={download}>
            <Download className="w-4 h-4" /> <span className="hidden sm:inline">CSV Export</span>
          </Button>
          <ThemeToggle />
          <Button variant="ghost" size="sm" onClick={logout} aria-label="Sign out"><LogOut className="w-4 h-4" /></Button>
        </div>
      </header>

      <main className="max-w-7xl mx-auto p-4 sm:p-6 flex flex-col gap-6">
        {exportError && <p role="alert">{exportError}</p>}
        <Tabs
          items={[
            { id: 'overview', label: 'Overview & Live Ops' },
            { id: 'approvals', label: 'Approvals', badge: pendingApprovals },
            { id: 'pricing', label: 'Pricing & Promos' },
            { id: 'users', label: 'Users & RBAC', badge: users.length },
            { id: 'audit', label: 'Audit Log' },
          ]}
          activeId={tab}
          onChange={(id) => setTab(id as any)}
        />

        {tab === 'overview' && kpis && (
          <>
            <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
              <Card><span className="text-[11px] font-semibold uppercase tracking-wider text-[var(--color-muted)]">Total Users</span><div className="font-display text-xl sm:text-3xl font-semibold tabular-nums mt-1">{kpis.users}</div></Card>
              <Card><span className="text-[11px] font-semibold uppercase tracking-wider text-[var(--color-muted)]">Approved Drivers</span><div className="font-display text-xl sm:text-3xl font-semibold tabular-nums mt-1">{kpis.approved_drivers}</div></Card>
              <Card><span className="text-[11px] font-semibold uppercase tracking-wider text-[var(--color-muted)]">Active Live Trips</span><div className="font-display text-xl sm:text-3xl font-semibold tabular-nums mt-1">{liveTrips.length}</div></Card>
              <Card><span className="text-[11px] font-semibold uppercase tracking-wider text-[var(--color-muted)]">Settled GMV</span><div className="font-display text-xl sm:text-3xl font-semibold tabular-nums mt-1">{formatMoney(kpis.gmv_minor, 'BDT', 'BDT')}</div></Card>
            </div>
            <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
              <Card elevated>
                <h2 className="font-display text-lg font-semibold mb-3">Service Volume (All 7 Services)</h2>
                <div className="h-64 min-w-0 overflow-hidden">
                  <ResponsiveContainer width="100%" height="100%">
                    <BarChart data={kpis.service_breakdown}>
                      <XAxis dataKey="name" stroke="var(--color-muted)" />
                      <YAxis stroke="var(--color-muted)" allowDecimals={false} />
                      <Tooltip contentStyle={{background:"var(--color-surface)",borderColor:"var(--color-line)",color:"var(--color-ink)"}} cursor={{fill:"var(--color-primary-soft)"}}/>
                      <Bar dataKey="count" fill="var(--color-primary)" radius={[8, 8, 0, 0]} />
                    </BarChart>
                  </ResponsiveContainer>
                    <p className="sr-only">{kpis.service_breakdown.map((s:any)=>s.name+" "+s.count).join(", ")}</p>
                </div>
              </Card>
              <Card elevated>
                <h2 className="font-display text-lg font-semibold mb-3">Live Trip Map</h2>
                <MapView
                  center={[23.8103, 90.4125]}
                  markers={liveTrips.map((t) => ({ lat: t.lat, lng: t.lng, label: `${t.service_type}: ${t.status}`, tone: 'primary', pulse: true }))}
                  height="256px"
                />
              </Card>
            </div>
          </>
        )}

        {tab === 'approvals' && (
          <Card>
            <h2 className="font-display text-xl font-semibold mb-4">Driver & Courier Approvals</h2>
            <div className="divide-y divide-[var(--color-line)]">
              {approvals.map((a) => (
                <div key={a.id} className="py-3 flex flex-wrap items-center justify-between gap-3 text-sm">
                  <div>
                    <div className="font-semibold">{a.full_name} <span className="text-xs font-normal text-[var(--color-muted)]">({a.email})</span></div>
                    <div className="text-xs text-[var(--color-muted)] font-mono">License: {a.license_no}</div>
                  </div>
                  <div className="flex items-center gap-2">
                    <Badge tone={a.verification_status === 'approved' ? 'success' : a.verification_status === 'rejected' ? 'danger' : 'warning'}>
                      {a.verification_status}
                    </Badge>
                    <Button size="sm" variant="secondary" onClick={() => decide(a.id, 'approved')}>Approve</Button>
                    <Button size="sm" variant="danger" onClick={() => setRejectTarget(a.id)}>Reject</Button>
                  </div>
                </div>
              ))}
            </div>
          </Card>
        )}

        {tab === 'pricing' && (
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-6 items-start">
            <Card>
              <h2 className="font-display text-xl font-semibold mb-4">Pricing & Surge Rules</h2>
              <div className="divide-y divide-[var(--color-line)]">
                {pricing.map((p) => (
                  <div key={p.id} className="py-3 flex items-center justify-between gap-3 text-sm">
                    <div>
                      <div className="font-semibold capitalize">{p.service_type} · {p.vehicle_class.replace('_', ' ')}</div>
                      <div className="text-xs text-[var(--color-muted)] tabular-nums">Base {formatMoney(p.base_fare_minor, 'BDT', 'BDT')} · Surge {p.surge_multiplier}x</div>
                    </div>
                    <Button size="sm" variant="secondary" onClick={() => bumpSurge(p.id, p.surge_multiplier)}>
                      Cycle Surge ({p.surge_multiplier}x)
                    </Button>
                  </div>
                ))}
              </div>
            </Card>
            <Card>
              <h2 className="font-display text-xl font-semibold mb-4">Promotions & Coupons</h2>
              <form onSubmit={createCoupon} className="flex flex-wrap sm:flex-nowrap gap-2 items-end mb-4">
                <Input label="Code" placeholder="NEWCODE" value={couponCode} onChange={(e) => setCouponCode(e.target.value)} required />
                <Input label="% Off" type="number" value={couponVal} onChange={(e) => setCouponVal(e.target.value)} required />
                <Button type="submit" className="shrink-0">Add</Button>
              </form>
              <div className="divide-y divide-[var(--color-line)]">
                {coupons.map((c) => (
                  <div key={c.id} className="py-2.5 flex justify-between text-sm">
                    <span className="font-mono font-semibold">{c.code}</span>
                    <span className="tabular-nums">{c.discount_type === 'percent' ? `${c.discount_value}%` : formatMoney(c.discount_value, 'BDT', 'BDT')} ({c.service_scope})</span>
                  </div>
                ))}
              </div>
            </Card>
          </div>
        )}

        {tab === 'users' && (
          <Card>
            <h2 className="font-display text-xl font-semibold mb-4">Users & RBAC ({users.length})</h2>
            <div tabIndex={0} role="region" aria-label="Users" className="overflow-x-auto">
              <table className="w-full text-left text-sm border-collapse">
                <thead>
                  <tr className="border-b border-[var(--color-line)] text-[11px] uppercase tracking-wider text-[var(--color-muted)]">
                    <th className="py-2.5 pr-4">Name</th>
                    <th className="py-2.5 pr-4">Email</th>
                    <th className="py-2.5 pr-4">Roles</th>
                    <th className="py-2.5 text-right">Wallet</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--color-line)]">
                  {users.map((u) => (
                    <tr key={u.id}>
                      <td className="py-2.5 pr-4 font-semibold">{u.full_name}</td>
                      <td className="py-2.5 pr-4 text-xs text-[var(--color-muted)]">{u.email}</td>
                      <td className="py-2.5 pr-4"><Badge tone="primary">{u.roles}</Badge></td>
                      <td className="py-2.5 text-right font-semibold tabular-nums">{formatMoney(u.wallet_balance_minor, 'BDT', 'BDT')}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Card>
        )}

        {tab === 'audit' && (
          <Card>
            <h2 className="font-display text-xl font-semibold mb-4">Audit Logs</h2>
            <div className="divide-y divide-[var(--color-line)] max-h-[520px] overflow-y-auto">
              {audit.length===0 && <p className="text-sm text-[var(--color-muted)]">No audit events recorded yet. Approval and pricing changes will appear here.</p>}
              {audit.map((a) => (
                <div key={a.id} className="py-3 text-sm flex flex-wrap justify-between gap-2">
                  <div>
                    <Badge tone="neutral" className="mr-2">{a.action}</Badge>
                    <span className="text-xs text-[var(--color-muted)]">{a.entity_type} ({a.entity_id}) by {a.actor}</span>
                  </div>
                  <span className="text-xs text-[var(--color-muted)] tabular-nums">{new Date(a.created_at).toLocaleString()}</span>
                </div>
              ))}
            </div>
          </Card>
        )}
      </main>

      <ConfirmDialog
        open={rejectTarget !== null}
        title="Reject partner application?"
        description="The driver will be unable to go online until re-approved. This action is recorded in the audit log."
        confirmLabel="Reject Partner"
        onConfirm={() => rejectTarget && decide(rejectTarget, 'rejected')}
        onCancel={() => setRejectTarget(null)}
      />
    </div>
  );
}
