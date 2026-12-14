export interface AuthUser {
  id: string;
  email: string;
  phone: string;
  full_name: string;
  avatar_url: string;
  preferred_currency: 'BDT' | 'USD' | 'EUR';
  city_id?: string;
  wallet_balance_minor: number;
  roles: string[];
}

const API_BASE = (import.meta as any).env?.VITE_API_URL || 'http://localhost:8080';
const WS_BASE = (import.meta as any).env?.VITE_WS_URL || 'ws://localhost:8080/ws';

export class ApiClient {
  private storagePrefix: string;

  constructor(storagePrefix = 'andiamo') {
    this.storagePrefix = storagePrefix;
  }

  getAccessToken(): string | null {
    return localStorage.getItem(`${this.storagePrefix}_access`);
  }

  getRefreshToken(): string | null {
    return localStorage.getItem(`${this.storagePrefix}_refresh`);
  }

  setSession(access: string, refresh: string, user: AuthUser) {
    localStorage.setItem(`${this.storagePrefix}_access`, access);
    localStorage.setItem(`${this.storagePrefix}_refresh`, refresh);
    localStorage.setItem(`${this.storagePrefix}_user`, JSON.stringify(user));
  }

  getStoredUser(): AuthUser | null {
    const raw = localStorage.getItem(`${this.storagePrefix}_user`);
    if (!raw) return null;
    try {
      return JSON.parse(raw);
    } catch {
      return null;
    }
  }

  clearSession() {
    localStorage.removeItem(`${this.storagePrefix}_access`);
    localStorage.removeItem(`${this.storagePrefix}_refresh`);
    localStorage.removeItem(`${this.storagePrefix}_user`);
  }

  private async tryRefresh(): Promise<boolean> {
    const refresh = this.getRefreshToken();
    if (!refresh) return false;
    try {
      const res = await fetch(`${API_BASE}/api/v1/auth/refresh`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refresh_token: refresh }),
      });
      if (!res.ok) {
        this.clearSession();
        return false;
      }
      const json = await res.json();
      if (json.data?.access_token) {
        this.setSession(json.data.access_token, json.data.refresh_token, json.data.user);
        return true;
      }
      return false;
    } catch {
      return false;
    }
  }

  async request<T = any>(path: string, init: RequestInit = {}): Promise<T> {
    const headers: Record<string, string> = {
      ...(init.headers as Record<string, string> || {}),
    };
    if (!(init.body instanceof FormData) && !headers['Content-Type']) {
      headers['Content-Type'] = 'application/json';
    }
    const token = this.getAccessToken();
    if (token) {
      headers['Authorization'] = `Bearer ${token}`;
    }

    let res = await fetch(`${API_BASE}/api/v1${path}`, { ...init, headers });
    if (res.status === 401 && this.getRefreshToken()) {
      const refreshed = await this.tryRefresh();
      if (refreshed) {
        headers['Authorization'] = `Bearer ${this.getAccessToken()}`;
        res = await fetch(`${API_BASE}/api/v1${path}`, { ...init, headers });
      }
    }

    const json = await res.json().catch(() => ({}));
    if (!res.ok) {
      const msg = json?.error?.message || `Request failed (${res.status})`;
      throw new Error(msg);
    }
    return json.data as T;
  }

  connectWS(rooms: string[], onMessage: (msg: any) => void, onStatus?: (connected: boolean) => void): () => void {
    let closed = false;
    let ws: WebSocket | null = null;
    let retryTimer: any = null;

    const connect = () => {
      if (closed) return;
      const token = this.getAccessToken();
      if (!token) return;
      ws = new WebSocket(`${WS_BASE}?token=${encodeURIComponent(token)}`);
      ws.onopen = () => {
        onStatus?.(true);
        for (const room of rooms) {
          ws?.send(JSON.stringify({ action: 'subscribe', room }));
        }
      };
      ws.onmessage = (ev) => {
        try {
          onMessage(JSON.parse(ev.data));
        } catch {
          // ignore malformed frames
        }
      };
      ws.onclose = () => {
        onStatus?.(false);
        if (!closed) {
          retryTimer = setTimeout(connect, 2500);
        }
      };
    };

    connect();
    return () => {
      closed = true;
      clearTimeout(retryTimer);
      ws?.close();
    };
  }
}
