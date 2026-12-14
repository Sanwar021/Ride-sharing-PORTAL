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

let googleLoadPromise: Promise<boolean> | null = null;

function loadGoogleMapsJS(): Promise<boolean> {
  if (MAPS_MODE === 'local' || !GOOGLE_KEY) return Promise.resolve(false);
  if ((window as any).google?.maps) return Promise.resolve(true);
  if (googleLoadPromise) return googleLoadPromise;

  googleLoadPromise = new Promise((resolve) => {
    (window as any).gm_authFailure = () => resolve(false);
    const script = document.createElement('script');
    script.src = `https://maps.googleapis.com/maps/api/js?key=${encodeURIComponent(GOOGLE_KEY)}`;
    script.async = true;
    script.defer = true;
    script.onload = () => resolve(Boolean((window as any).google?.maps));
    script.onerror = () => resolve(false);
    document.head.appendChild(script);
  });
  return googleLoadPromise;
}

function markerColor(tone?: MapMarker['tone']): string {
  switch (tone) {
    case 'oro':
    case 'airport':
      return '#C9A24B';
    case 'danger':
      return '#D62F2F';
    case 'restaurant':
    case 'station':
      return '#1F9D63';
    default:
      return '#0F3D2E';
  }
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
    loadGoogleMapsJS().then((ok) => {
      if (!cancelled) setProvider(ok ? 'google' : 'local');
    });
    return () => { cancelled = true; };
  }, []);

  // Initialize & cleanup map instance based on active provider
  useEffect(() => {
    if (!containerRef.current || provider === 'loading') return;

    if (provider === 'google') {
      const gm = (window as any).google.maps;
      const map = new gm.Map(containerRef.current, {
        center: { lat: center[0], lng: center[1] },
        zoom,
        mapTypeControl: false,
        streetViewControl: false,
        fullscreenControl: false,
      });
      gmapRef.current = map;
      return () => {
        gOverlaysRef.current.forEach((o) => o.setMap?.(null));
        gOverlaysRef.current = [];
        gmapRef.current = null;
      };
    }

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
          strokeColor: '#0F3D2E',
          strokeOpacity: 0.9,
          strokeWeight: 4,
          map,
        });
        gOverlaysRef.current.push(line);
        const bounds = new gm.LatLngBounds();
        path.forEach((pt) => bounds.extend(pt));
        map.fitBounds(bounds, 36);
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
            strokeColor: '#FFFFFF',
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
      group.clearLayers();

      if (polyline.length > 1) {
        const latlngs = polyline.map((p) => [p.lat, p.lng] as [number, number]);
        L.polyline(latlngs, { color: '#0F3D2E', weight: 4, opacity: 0.85 }).addTo(group);
        map.fitBounds(L.latLngBounds(latlngs), { padding: [32, 32] });
      } else {
        map.setView(center, zoom);
      }

      for (const m of markers) {
        const color = markerColor(m.tone);
        const icon = L.divIcon({
          className: 'andiamo-map-marker',
          html: `<div style="position:relative;width:18px;height:18px;">
            ${m.pulse ? `<span class="andiamo-pin-pulse" style="position:absolute;inset:-4px;border-radius:9999px;background:${color};opacity:0.45;"></span>` : ''}
            <span style="position:relative;display:block;width:18px;height:18px;border-radius:9999px;background:${color};border:3px solid #FFFFFF;box-shadow:0 2px 6px rgba(0,0,0,0.3);"></span>
          </div>`,
          iconSize: [18, 18],
          iconAnchor: [9, 9],
        });
        const marker = L.marker([m.lat, m.lng], { icon }).addTo(group);
        if (m.label) marker.bindPopup(m.label);
      }
    }
  }, [provider, center[0], center[1], zoom, JSON.stringify(markers), JSON.stringify(polyline)]);

  return (
    <div className={`relative w-full rounded-[16px] overflow-hidden border border-[var(--color-line)] bg-[var(--color-primary-soft)] ${className}`} style={{ height }}>
      <div ref={containerRef} className="w-full h-full" aria-label="Interactive route map" />
      {showDiagnostics && provider !== 'loading' && (
        <div className="pointer-events-none absolute top-2.5 right-2.5 z-[400] px-2.5 py-1 rounded-full text-[10px] font-semibold bg-[var(--color-surface)]/90 text-[var(--color-ink)] border border-[var(--color-line)] shadow-[var(--shadow-1)]">
          {provider === 'google' ? 'Google Maps' : 'Local Map (OSM)'}
        </div>
      )}
    </div>
  );
};
