import React, { useEffect, useState } from 'react';
import { useParams } from 'react-router-dom';
import { Badge, Card, MapView, Skeleton } from '@andiamo/shared-ui';

const API_BASE = (import.meta as any).env?.VITE_API_URL || 'http://localhost:8080';

export const ShareTripPage: React.FC = () => {
  const { token } = useParams();
  const [trip, setTrip] = useState<any>(null);
  const [err, setErr] = useState('');

  useEffect(() => {
    const load = () => {
      fetch(`${API_BASE}/api/v1/rides/share/${token}`)
        .then((r) => r.json())
        .then((j) => {
          if (j.error) setErr(j.error.message);
          else setTrip(j.data);
        })
        .catch(() => setErr('Unable to load shared trip'));
    };
    load();
    const t = setInterval(load, 4000);
    return () => clearInterval(t);
  }, [token]);

  if (err) return <Card><p className="text-sm text-[var(--color-danger)]">{err}</p></Card>;
  if (!trip) return <Skeleton className="h-64" />;

  const markers: any[] = [
    { lat: trip.pickup_lat, lng: trip.pickup_lng, label: 'Pickup', tone: 'primary' },
    { lat: trip.dropoff_lat, lng: trip.dropoff_lng, label: 'Dropoff', tone: 'oro' },
  ];
  if (trip.driver_lat) markers.push({ lat: trip.driver_lat, lng: trip.driver_lng, label: 'Driver', tone: 'primary', pulse: true });

  return (
    <Card className="flex flex-col gap-4">
      <div className="flex items-center justify-between">
        <h1 className="font-display text-xl font-semibold">Live Shared Trip</h1>
        <Badge tone="primary">{trip.status}</Badge>
      </div>
      <p className="text-sm text-[var(--color-muted)]">{trip.pickup_address} → {trip.dropoff_address}</p>
      <MapView center={[trip.pickup_lat, trip.pickup_lng]} markers={markers} height="300px" />
    </Card>
  );
};
