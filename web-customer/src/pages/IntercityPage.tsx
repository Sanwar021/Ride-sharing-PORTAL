import React, { useEffect, useState } from 'react';
import { QrCode, Train, Clock } from 'lucide-react';
import { Badge, Button, Card, ConfirmDialog, CurrencyCode, Input, formatMoney } from '@andiamo/shared-ui';
import { api } from '../App';

export const IntercityPage: React.FC<{ currency: CurrencyCode }> = ({ currency }) => {
  const [schedules, setSchedules] = useState<any[]>([]);
  const [modeFilter, setModeFilter] = useState<'all' | 'bus' | 'train' | 'private_transfer'>('all');
  const [selectedSched, setSelectedSched] = useState<any>(null);
  const [seats, setSeats] = useState<any[]>([]);
  const [selectedSeat, setSelectedSeat] = useState<any>(null);
  const [paxName, setPaxName] = useState('Amina Rahman');
  const [paxPhone, setPaxPhone] = useState('+8801700000001');
  const [sendParcel, setSendParcel] = useState(false);
  const [parcelDesc, setParcelDesc] = useState('');
  const [recName, setRecName] = useState('');
  const [recPhone, setRecPhone] = useState('');
  const [ticket, setTicket] = useState<any>(null);
  const [confirmCancel, setConfirmCancel] = useState(false);
  const [err, setErr] = useState('');

  useEffect(() => {
    api.request('/intercity/schedules').then((list) => {
      setSchedules(list);
      if (list.length > 0) loadSeats(list[0]);
    });
  }, []);

  const loadSeats = async (sched: any) => {
    setSelectedSched(sched);
    setSelectedSeat(null);
    setTicket(null);
    const list = await api.request(`/intercity/schedules/${sched.id}/seats`);
    setSeats(list);
  };

  const holdAndSelectSeat = async (seat: any) => {
    if (seat.status === 'booked') return;
    setErr('');
    try {
      await api.request('/intercity/seats/hold', { method: 'POST', body: JSON.stringify({ seat_id: seat.id }) });
      setSelectedSeat(seat);
      const list = await api.request(`/intercity/schedules/${selectedSched.id}/seats`);
      setSeats(list);
    } catch (e: any) {
      setErr(e.message);
    }
  };

  const bookTicket = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedSched || !selectedSeat) return;
    setErr('');
    try {
      const t = await api.request('/intercity/tickets', {
        method: 'POST',
        body: JSON.stringify({
          schedule_id: selectedSched.id,
          seat_id: selectedSeat.id,
          passenger_name: paxName,
          passenger_phone: paxPhone,
          payment_method: 'wallet',
          is_traveler_parcel: sendParcel,
          parcel_desc: parcelDesc,
          recipient_name: recName,
          recipient_phone: recPhone,
        }),
      });
      setTicket(t);
    } catch (e: any) {
      setErr(e.message);
    }
  };

  const cancelTicket = async () => {
    if (!ticket) return;
    setConfirmCancel(false);
    try {
    const res = await api.request(`/intercity/tickets/${ticket.id}/cancel`, { method: 'POST' });
    setTicket({ ...ticket, status: res.status, refund_minor: res.refund_minor });
    setSelectedSeat(null);
    if (selectedSched) setSeats(await api.request(`/intercity/schedules/${selectedSched.id}/seats`));
    } catch(e:any){setErr(e.message)}
  };

  const visibleSchedules = modeFilter === 'all' ? schedules : schedules.filter((s) => s.mode === modeFilter);

  // Group seats into rows of 4 (2 left + aisle + 2 right)
  const seatRows: any[][] = [];
  for (let i = 0; i < seats.length; i += 4) {
    seatRows.push(seats.slice(i, i + 4));
  }

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="font-display text-2xl sm:text-3xl font-semibold">Intercity & Person Travel</h1>
          <p className="text-sm text-[var(--color-muted)]">Bus, rail, private transfer, and Send-with-Traveler handoff.</p>
        </div>
        <div className="flex flex-wrap gap-1.5">
          {(['all', 'bus', 'train', 'private_transfer'] as const).map((m) => (
            <Button key={m} size="sm" variant={modeFilter === m ? 'primary' : 'ghost'} onClick={() => setModeFilter(m)}>
              {m === 'all' ? 'All Modes' : m.replace('_', ' ')}
            </Button>
          ))}
        </div>
      </div>

      {err && <div role="alert" className="p-3.5 rounded-[12px] bg-[var(--color-danger-soft)] text-[var(--color-danger)] text-sm">{err}</div>}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
        <div className="lg:col-span-5 flex flex-col gap-2.5 max-h-[560px] overflow-y-auto pr-1">
          {visibleSchedules.map((s) => (
            <button
              key={s.id}
              type="button"
              onClick={() => loadSeats(s)}
              className={`p-4 rounded-[16px] border text-left transition-all cursor-pointer ${
                selectedSched?.id === s.id
                  ? 'border-[var(--color-primary)] bg-[var(--color-primary-soft)] shadow-[var(--shadow-2)]'
                  : 'border-[var(--color-line)] bg-[var(--color-surface)] hover:border-[var(--color-primary)]/50'
              }`}
            >
              <div className="flex justify-between items-center gap-2">
                <span className="font-semibold text-sm">{s.origin_label} → {s.dest_label}</span>
                <Badge tone="neutral">{s.mode.replace('_', ' ')}</Badge>
              </div>
              <div className="flex items-center gap-2 text-xs text-[var(--color-muted)] mt-1">
                <span>{s.operator_name}</span>
                <span>·</span>
                <span className="inline-flex items-center gap-1 tabular-nums"><Clock className="w-3 h-3" /> {new Date(s.departure_at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}</span>
                <span>·</span>
                <span className="tabular-nums">{s.seats_left} seats left</span>
              </div>
              <div className="font-display font-semibold text-base tabular-nums mt-2">{formatMoney(s.base_fare_minor, s.currency, currency)}</div>
            </button>
          ))}
        </div>

        <div className="lg:col-span-7">
          {selectedSched && (
            <Card elevated className="flex flex-col gap-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h2 className="font-display text-lg font-semibold flex items-center gap-2">
                  <Train className="w-4 h-4 text-[var(--color-primary)]" /> {selectedSched.vehicle_label}
                </h2>
                <div className="flex items-center gap-3 text-[11px] text-[var(--color-muted)]">
                  <span className="inline-flex items-center gap-1"><span className="w-3 h-3 rounded bg-[var(--color-surface)] border border-[var(--color-line)] inline-block" /> Open</span>
                  <span className="inline-flex items-center gap-1"><span className="w-3 h-3 rounded bg-[var(--color-accent-soft)] border border-[var(--color-accent)] inline-block" /> Held</span>
                  <span className="inline-flex items-center gap-1"><span className="w-3 h-3 rounded bg-[var(--color-primary)] inline-block" /> Selected</span>
                  <span className="inline-flex items-center gap-1"><span className="w-3 h-3 rounded bg-[var(--color-line)] inline-block" /> Booked</span>
                </div>
              </div>

              <div className="p-4 rounded-[16px] bg-[var(--color-bg)] border border-[var(--color-line)] flex flex-col gap-2 max-w-sm mx-auto w-full">
                <div className="text-[10px] uppercase tracking-widest text-center text-[var(--color-muted)] pb-1 border-b border-[var(--color-line)]">
                  Front / Driver
                </div>
                {seatRows.map((row, rIdx) => (
                  <div key={rIdx} className="grid grid-cols-5 gap-2 items-center">
                    {row.slice(0, 2).map((st) => (
                      <button
                        key={st.id}
                        type="button"
                        disabled={st.status === 'booked'}
                        onClick={() => holdAndSelectSeat(st)}
                        className={`min-h-[40px] rounded-[10px] text-xs font-mono font-semibold border cursor-pointer ${
                          selectedSeat?.id === st.id
                            ? 'bg-[var(--color-primary)] text-[var(--on-primary)] border-[var(--color-primary)]'
                            : st.status === 'booked'
                            ? 'bg-[var(--color-line)] text-[var(--color-muted)] cursor-not-allowed'
                            : st.status === 'held'
                            ? 'bg-[var(--color-accent-soft)] border-[var(--color-accent)]'
                            : 'bg-[var(--color-surface)] border-[var(--color-line)] hover:border-[var(--color-primary)]'
                        }`}
                      >
                        {st.seat_no}
                      </button>
                    ))}
                    <div className="text-center text-[10px] text-[var(--color-muted)]">│</div>
                    {row.slice(2, 4).map((st) => (
                      <button
                        key={st.id}
                        type="button"
                        disabled={st.status === 'booked'}
                        onClick={() => holdAndSelectSeat(st)}
                        className={`min-h-[40px] rounded-[10px] text-xs font-mono font-semibold border cursor-pointer ${
                          selectedSeat?.id === st.id
                            ? 'bg-[var(--color-primary)] text-[var(--on-primary)] border-[var(--color-primary)]'
                            : st.status === 'booked'
                            ? 'bg-[var(--color-line)] text-[var(--color-muted)] cursor-not-allowed'
                            : st.status === 'held'
                            ? 'bg-[var(--color-accent-soft)] border-[var(--color-accent)]'
                            : 'bg-[var(--color-surface)] border-[var(--color-line)] hover:border-[var(--color-primary)]'
                        }`}
                      >
                        {st.seat_no}
                      </button>
                    ))}
                  </div>
                ))}
              </div>

              {selectedSeat && !ticket && (
                <form onSubmit={bookTicket} className="flex flex-col gap-3.5 pt-3 border-t border-[var(--color-line)]">
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <Input label="Passenger Name" value={paxName} onChange={(e) => setPaxName(e.target.value)} required />
                    <Input label="Phone" value={paxPhone} onChange={(e) => setPaxPhone(e.target.value)} required />
                  </div>
                  <label className="flex items-center gap-2 text-xs cursor-pointer min-h-[32px]">
                    <input type="checkbox" checked={sendParcel} onChange={(e) => setSendParcel(e.target.checked)} />
                    Send a small parcel with this traveler (requires recipient handoff code)
                  </label>
                  {sendParcel && (
                    <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
                      <Input label="Parcel Description" value={parcelDesc} onChange={(e) => setParcelDesc(e.target.value)} placeholder="Documents / Gift" />
                      <Input label="Recipient Name" value={recName} onChange={(e) => setRecName(e.target.value)} />
                      <Input label="Recipient Phone" value={recPhone} onChange={(e) => setRecPhone(e.target.value)} />
                    </div>
                  )}
                  <Button type="submit">Confirm Seat {selectedSeat.seat_no} & Issue QR Ticket</Button>
                </form>
              )}

              {ticket && (
                <div className="p-4 rounded-[16px] bg-[var(--color-primary-soft)] border border-[var(--color-primary)]/30 flex flex-col gap-2">
                  <div className="flex items-center justify-between">
                    <span className="font-mono font-bold text-base flex items-center gap-2"><QrCode className="w-5 h-5" /> {ticket.qr_code}</span>
                    <Badge tone={ticket.status === 'cancelled' ? 'neutral' : 'success'}>{ticket.status}</Badge>
                  </div>
                  <div className="text-xs tabular-nums">Seat {ticket.seat_no} · {formatMoney(ticket.fare_minor, ticket.currency, currency)}</div>
                  {ticket.status === "cancelled" && <p role="status">Refunded to wallet {formatMoney(ticket.refund_minor,ticket.currency,currency)}</p>}
                  {ticket.handoff_code && (
                    <div className="text-xs font-semibold">Traveler Parcel Handoff Code: <span className="font-mono">{ticket.handoff_code}</span> ({ticket.handoff_status})</div>
                  )}
                  {ticket.status === 'confirmed' && (
                    <Button variant="danger" size="sm" onClick={() => setConfirmCancel(true)} className="self-start mt-1">
                      Cancel Ticket (85% Refund)
                    </Button>
                  )}
                </div>
              )}
            </Card>
          )}
        </div>
      </div>

      <ConfirmDialog
        open={confirmCancel}
        title="Cancel intercity ticket?"
        description="Per intercity cancellation rules, 85% of the fare will be refunded to your wallet (15% cancellation fee)."
        confirmLabel="Cancel & Refund 85%"
        onConfirm={cancelTicket}
        onCancel={() => setConfirmCancel(false)}
      />
    </div>
  );
};
