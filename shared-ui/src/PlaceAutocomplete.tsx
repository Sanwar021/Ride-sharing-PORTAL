import React, { useEffect, useRef, useState } from 'react';
import { MapPin, Search } from 'lucide-react';
import type { ApiClient } from './api';

export interface SelectedPlace {
  place_id: string;
  name: string;
  address: string;
  city_code?: string;
  lat: number;
  lng: number;
  provider?: string;
}

export const PlaceAutocomplete: React.FC<{
  api: ApiClient;
  label?: string;
  cityCode?: string;
  placeholder?: string;
  value?: SelectedPlace | null;
  onSelect: (place: SelectedPlace) => void;
}> = ({ api, label, cityCode = '', placeholder = 'Search place or landmark...', value, onSelect }) => {
  const [query, setQuery] = useState(value?.name || '');
  const [open, setOpen] = useState(false);
  const [items, setItems] = useState<SelectedPlace[]>([]);
  const [provider, setProvider] = useState('');
  const [loading, setLoading] = useState(false);
  const [err, setErr] = useState('');
  const sessionRef = useRef<string>(Math.random().toString(36).slice(2));
  const wrapRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (value?.name) setQuery(value.name);
  }, [value?.place_id, value?.name]);

  useEffect(() => {
    const onDocClick = (e: MouseEvent) => {
      if (wrapRef.current && !wrapRef.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', onDocClick);
    return () => document.removeEventListener('mousedown', onDocClick);
  }, []);

  useEffect(() => {
    if (!open) return;
    let current = true;
    const t = setTimeout(async () => {
      setLoading(true);
      setErr('');
      try {
        const res = await api.request<{ provider: string; suggestions: SelectedPlace[] }>(
          `/maps/autocomplete?q=${encodeURIComponent(query)}&city=${encodeURIComponent(cityCode)}&session_token=${sessionRef.current}`
        );
        if (!current) return;
        setItems(res.suggestions || []);
        setProvider(res.provider || 'local_seeded');
      } catch (e: any) {
        if(current) setErr(e.message);
      } finally {
        if(current) setLoading(false);
      }
    }, 260);
    return () => { current=false; clearTimeout(t); };
  }, [query, cityCode, open]);

  const choose = async (item: SelectedPlace) => {
    setOpen(false);
    if (item.provider === 'local_seeded' && Number.isFinite(item.lat) && Number.isFinite(item.lng)) {
      setQuery(item.name);
      onSelect(item);
      return;
    }
    try {
      const full = await api.request<SelectedPlace>(`/maps/place/${encodeURIComponent(item.place_id)}?session_token=${sessionRef.current}`);
      sessionRef.current = Math.random().toString(36).slice(2);
      setQuery(full.name);
      onSelect(full);
    } catch {
      setErr('Could not load this location. Please select it again.');
      setOpen(true);
    }
  };

  return (
    <div ref={wrapRef} onBlur={e=>{if(!e.currentTarget.contains(e.relatedTarget))setOpen(false)}} onKeyDown={e=>{
      const input=wrapRef.current?.querySelector('input');
      const options=Array.from(wrapRef.current?.querySelectorAll('button') || []);
      if(e.key==='Escape'){e.preventDefault();input?.focus();setOpen(false)}
      if(e.key==='ArrowDown'||e.key==='ArrowUp'){
        e.preventDefault();
        if(!open){setOpen(true);return}
        const i=options.indexOf(e.target as HTMLButtonElement);
        (options[i+(e.key==='ArrowDown'?1:-1)]||input)?.focus();
      }
    }} className="relative flex flex-col gap-1.5 w-full">
      {label && (
        <label className="text-[11px] font-semibold uppercase tracking-wider text-[var(--color-muted)]">{label}</label>
      )}
      <div className="relative flex items-center">
        <Search className="w-4 h-4 text-[var(--color-muted)] absolute left-3 pointer-events-none" strokeWidth={1.75} />
        <input
          type="text"
          value={query}
          onFocus={() => setOpen(true)}
          onChange={(e) => { setQuery(e.target.value); setOpen(true); }}
          placeholder={placeholder}
          aria-label={label || placeholder}
          className="w-full min-h-[44px] pl-9 pr-3.5 py-2.5 rounded-[12px] bg-[var(--color-surface)] border border-[var(--color-line)] text-[var(--color-ink)] text-sm focus:border-[var(--color-primary)] "
        />
      </div>

      {open && (
        <div
          role="group" aria-label="Location suggestions"
          className="absolute top-full left-0 right-0 mt-1 z-40 max-h-60 overflow-y-auto rounded-[14px] border border-[var(--color-line)] bg-[var(--color-surface)] shadow-[var(--shadow-3)] p-1.5"
        >
          <div className="px-2.5 py-1 text-[10px] font-semibold uppercase tracking-wider text-[var(--color-muted)] flex justify-between">
            <span>{loading ? 'Searching...' : 'Suggestions'}</span>
            <span>{provider === 'google_places' ? 'Google Places' : 'Local Places'}</span>
          </div>
          {err && <div className="px-2.5 py-2 text-xs text-[var(--color-danger)]">{err}</div>}
          {!loading && items.length === 0 && (
            <div className="px-2.5 py-3 text-xs text-[var(--color-muted)]">No matching places found.</div>
          )}
          {items.map((it) => (
            <button
              key={it.place_id}
              type="button"
              
              onClick={() => choose(it)}
              className="w-full text-left px-2.5 py-2 rounded-[10px] hover:bg-[var(--color-primary-soft)] flex items-start gap-2 cursor-pointer"
            >
              <MapPin className="w-4 h-4 text-[var(--color-primary)] shrink-0 mt-0.5" strokeWidth={1.75} />
              <div className="min-w-0">
                <div className="text-xs font-semibold text-[var(--color-ink)] truncate">{it.name}</div>
                <div className="text-[11px] text-[var(--color-muted)] truncate">{it.city_code ? `${it.city_code} · ` : ''}{it.address}</div>
              </div>
            </button>
          ))}
        </div>
      )}
    </div>
  );
};
