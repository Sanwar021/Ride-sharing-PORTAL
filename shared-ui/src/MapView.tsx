import React, { useEffect, useRef, useState } from 'react';
import L from 'leaflet';

export interface MapMarker {
  lat: number;
  lng: number;
  label?: string;
  tone?: 'primary' | 'oro' | 'danger' | 'restaurant' | 'airport' | 'station';
  pulse?: boolean;
}

const GOOGLE_KEY = ((import.meta as any).env?.VITE_GOOGLE_MAPS_BROWSER_KEY || '').trim();
const MAPS_MODE = ((import.meta as any).env?.VITE_MAPS_PROVIDER || 'auto').toLowerCase();

let rejected = false;
let googleLoadPromise: Promise<boolean> | null = null;

function loadGoogleMapsJS(): Promise<boolean> {
  if (rejected || MAPS_MODE === 'local' || !GOOGLE_KEY) return Promise.resolve(false);
  if ((window as any).google?.maps) return Promise.resolve(true);
  if (googleLoadPromise) return googleLoadPromise;

  googleLoadPromise = new Promise((resolve) => {
    const finish = (ok: boolean) => { clearTimeout(timeout); resolve(ok); };
    const timeout = window.setTimeout(() => finish(false), 10000);
    (window as any).gm_authFailure = () => {
      rejected = true;
      finish(false);
      window.dispatchEvent(new Event('andiamo:maps-auth-failure'));
    };
    const script = document.createElement('script');
    script.src = `https://maps.googleapis.com/maps/api/js?key=${encodeURIComponent(GOOGLE_KEY)}`;
    script.async = true;
    script.defer = true;
    script.onload = () => finish(Boolean((window as any).google?.maps));
    script.onerror = () => finish(false);
    document.head.appendChild(script);
  });
  return googleLoadPromise;
}

function mapColor(name:string) {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
}
function markerColor(tone?:MapMarker['tone']){
  return mapColor(tone==='danger'?'--danger-action':tone==='oro'?'--map-end':'--map-pin');
}

export const MapView: React.FC<{
  center: [number, number];
  zoom?: number;
  markers?: MapMarker[];
  polyline?: Array<{ lat: number; lng: number }>;
  height?: string;
  className?: string;
  showDiagnostics?: boolean;
}> = ({ center, zoom = 13, markers = [], polyline = [], height = '260px', className = '', showDiagnostics = true }) => {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const leafletMapRef = useRef<L.Map | null>(null);
  const leafletLayerRef = useRef<L.LayerGroup | null>(null);
  const gmapRef = useRef<any>(null);
  const gOverlaysRef = useRef<any[]>([]);
  const [provider, setProvider] = useState<'loading' | 'google' | 'local'>('loading');

  useEffect(() => {
    let cancelled = false;
    const onAuthFailure = () => setProvider('local');
    window.addEventListener('andiamo:maps-auth-failure', onAuthFailure);
    loadGoogleMapsJS().then((ok) => {
      if (!cancelled) setProvider(ok ? 'google' : 'local');
    });
    return () => { cancelled = true; window.removeEventListener('andiamo:maps-auth-failure', onAuthFailure); };
  }, []);

  // Initialize & cleanup map instance based on active provider
  useEffect(() => {
    if (!containerRef.current || provider === 'loading') return;

    if (provider === 'google') {
      const gm = (window as any).google.maps;
      const map = new gm.Map(containerRef.current, {
        center: { lat: center[0], lng: center[1] },
        zoom,
        styles: [{stylers:[{saturation:-100}]}],
        mapTypeControl: false,
        streetViewControl: false,
        fullscreenControl: false,
      });
      gmapRef.current = map;
      return () => {
        gOverlaysRef.current.forEach((o) => o.setMap?.(null));
        gOverlaysRef.current = [];
        gm.event.clearInstanceListeners(map);
        gmapRef.current = null;
      };
    }

    if (GOOGLE_KEY && MAPS_MODE !== "local") return;
    const map = L.map(containerRef.current, { zoomControl: true, attributionControl: true }).setView(center, zoom);
    L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png', {
      maxZoom: 19,
      attribution: '&copy; OpenStreetMap',
    }).addTo(map);
    leafletLayerRef.current = L.layerGroup().addTo(map);
    leafletMapRef.current = map;
    return () => {
      map.remove();
      leafletMapRef.current = null;
      leafletLayerRef.current = null;
    };
  }, [provider]);

  const [dimensions, setDimensions] = useState('');
  useEffect(() => {
    const node = containerRef.current;
    if (!node) return;
    const observer = new ResizeObserver(([entry]) => {
      const {width,height} = entry.contentRect;
      if(width && height) setDimensions(width+'x'+height);
    });
    observer.observe(node);
    return () => observer.disconnect();
  },[provider]);

  // Update markers & polyline
  useEffect(() => {
    if (provider === 'google' && gmapRef.current) {
      const gm = (window as any).google.maps;
      const map = gmapRef.current;
      gOverlaysRef.current.forEach((o) => o.setMap?.(null));
      gOverlaysRef.current = [];

      if (polyline.length > 1) {
        const path = polyline.map((p) => ({ lat: p.lat, lng: p.lng }));
        const line = new gm.Polyline({
          path,
          geodesic: true,
          strokeColor: mapColor('--map-pin'),
          strokeOpacity: 0.9,
          strokeWeight: 4,
          map,
        });
        gOverlaysRef.current.push(line);
        const bounds = new gm.LatLngBounds();
        path.forEach((pt) => bounds.extend(pt));
        map.fitBounds(bounds, 36);
      } else if (markers.length > 1) {
        const bounds = new gm.LatLngBounds();
        markers.forEach(m=>bounds.extend({lat:m.lat,lng:m.lng}));
        map.fitBounds(bounds,52);
      } else {
        map.setCenter({ lat: center[0], lng: center[1] });
        map.setZoom(zoom);
      }

      for (const m of markers) {
        const mk = new gm.Marker({
          position: { lat: m.lat, lng: m.lng },
          map,
          title: m.label || '',
          icon: {
            path: gm.SymbolPath.CIRCLE,
            scale: m.pulse ? 9 : 7,
            fillColor: markerColor(m.tone),
            fillOpacity: 1,
            strokeColor: mapColor('--map-ring'),
            strokeWeight: 2.5,
          },
        });
        gOverlaysRef.current.push(mk);
      }
      return;
    }

    if (provider === 'local' && leafletMapRef.current && leafletLayerRef.current) {
      const map = leafletMapRef.current;
      const group = leafletLayerRef.current;
      map.invalidateSize({pan:false});
      group.clearLayers();

      if (markers.length > 1) map.fitBounds(L.latLngBounds(markers.map(m => L.latLng(m.lat,m.lng))),{paddingTopLeft:[61,52],paddingBottomRight:[42,45],maxZoom:16,animate:false});
      else map.setView(center,zoom);

      for (const m of markers) {
        const color = markerColor(m.tone);
        const icon = L.divIcon({
          className: 'andiamo-map-marker',
          html: `<div style="position:relative;margin:9px;width:26px;height:26px;">
            ${m.pulse ? `<span class="andiamo-pin-pulse" style="position:absolute;inset:-4px;border-radius:9999px;background:${color};opacity:0.45;"></span>` : ''}
            <span style="position:relative;display:grid;place-items:center;width:26px;height:26px;border-radius:${m.tone==="oro"?"6px":"50%"};color:var(--map-ring);font:700 12px var(--font-sans);background:${color};border:3px solid var(--map-ring);box-shadow:0 2px 6px var(--photo-shade);">${m.label?.startsWith("Pickup")?"A":m.label?.startsWith("Drop")?"B":m.pulse?"&bull;":""}</span>
          </div>`,
          iconSize: [44, 44],
          iconAnchor: [22, 22],
        });
        const marker = L.marker([m.lat, m.lng], { icon }).addTo(group);
        marker.getElement()?.setAttribute('aria-label',m.label || 'Location');
        if (m.label) {
          const label = document.createElement('span');
          label.textContent = m.label;
          marker.bindPopup(label);
        }
      }
    }
  }, [dimensions, provider, center[0], center[1], zoom, JSON.stringify(markers), JSON.stringify(polyline)]);

  if (provider === "local" && GOOGLE_KEY && MAPS_MODE !== "local") return <div role="status" className="rounded-2xl p-4 bg-[var(--color-primary-soft)]">Map unavailable. You can continue using the addresses.{markers.map((m,i)=><p key={i}>{m.label}</p>)}</div>;
  return (
    <div className={`isolate relative w-full rounded-[16px] overflow-hidden border border-[var(--color-line)] bg-[var(--color-primary-soft)] ${className}`} style={{ height }}>
      <div ref={containerRef} className="w-full h-full" aria-label="Interactive route map" />
      {showDiagnostics && provider !== 'loading' && (
        <div className="pointer-events-none absolute top-2.5 right-2.5 z-[400] px-2.5 py-1 rounded-full text-[10px] font-semibold bg-[var(--color-surface)]/90 text-[var(--color-ink)] border border-[var(--color-line)] shadow-[var(--shadow-1)]">
          {provider === 'google' ? 'Google Maps' : 'Local Map (OSM)'}
        </div>
      )}
    </div>
  );
};
