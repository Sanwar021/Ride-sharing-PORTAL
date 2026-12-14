import React, { useState } from 'react';
import { ApiClient, AuthUser } from './api';
import { Button, Card, Input, SimulatedBadge, Tabs, ThemeToggle } from './components';

export const AuthScreen: React.FC<{
  api: ApiClient;
  appTitle: string;
  appSubtitle: string;
  demoAccounts?: Array<{ label: string; email: string; password: string }>;
  onSuccess: (user: AuthUser) => void;
}> = ({ api, appTitle, appSubtitle, demoAccounts = [], onSuccess }) => {
  const [mode, setMode] = useState<'password' | 'otp' | 'register'>('password');
  const [identifier, setIdentifier] = useState(demoAccounts[0]?.email || '');
  const [password, setPassword] = useState(demoAccounts[0]?.password || '');
  const [fullName, setFullName] = useState('');
  const [phone, setPhone] = useState('+8801700000001');
  const [otpCode, setOtpCode] = useState('');
  const [devOtp, setDevOtp] = useState('');
  const [otpSent, setOtpSent] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const handlePasswordLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setLoading(true);
    try {
      const data = await api.request('/auth/login', {
        method: 'POST',
        body: JSON.stringify({ identifier, password }),
      });
      api.setSession(data.access_token, data.refresh_token, data.user);
      onSuccess(data.user);
    } catch (err: any) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  const handleRegister = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setLoading(true);
    try {
      const data = await api.request('/auth/register', {
        method: 'POST',
        body: JSON.stringify({ email: identifier, password, full_name: fullName }),
      });
      api.setSession(data.access_token, data.refresh_token, data.user);
      onSuccess(data.user);
    } catch (err: any) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  const handleRequestOtp = async () => {
    setError('');
    setLoading(true);
    try {
      const data = await api.request('/auth/otp/request', {
        method: 'POST',
        body: JSON.stringify({ phone }),
      });
      setOtpSent(true);
      if (data.dev_otp) setDevOtp(data.dev_otp);
    } catch (err: any) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  const handleVerifyOtp = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setLoading(true);
    try {
      const data = await api.request('/auth/otp/verify', {
        method: 'POST',
        body: JSON.stringify({ phone, code: otpCode }),
      });
      api.setSession(data.access_token, data.refresh_token, data.user);
      onSuccess(data.user);
    } catch (err: any) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="min-h-screen flex flex-col items-center justify-center p-4 sm:p-6 bg-[var(--color-bg)]">
      <div className="w-full max-w-md flex flex-col gap-5">
        <div className="flex items-start justify-between gap-3">
          <div>
            <div className="flex items-center gap-2 mb-2">
              <span className="w-7 h-7 rounded-[8px] bg-[var(--color-primary)] text-[var(--on-primary)] font-display font-bold flex items-center justify-center text-sm">A</span>
              <span className="text-xs font-semibold uppercase tracking-[0.22em] text-[var(--color-accent)]">ANDIAMO</span>
              <SimulatedBadge label="Localhost" />
            </div>
            <h1 className="font-display text-2xl sm:text-3xl font-semibold text-[var(--color-ink)] leading-tight">{appTitle}</h1>
            <p className="text-sm text-[var(--color-muted)] mt-1">{appSubtitle}</p>
          </div>
          <ThemeToggle />
        </div>

        <Card elevated padding="lg" className="flex flex-col gap-5">
          <Tabs
            items={[
              { id: 'password', label: 'Sign In' },
              { id: 'otp', label: 'Phone OTP' },
              { id: 'register', label: 'Sign Up' },
            ]}
            activeId={mode}
            onChange={(id) => { setMode(id as any); setError(''); }}
            className="w-full justify-between"
          />

          {error && (
            <div role="alert" className="p-3 rounded-[12px] bg-[var(--color-danger-soft)] text-[var(--color-danger)] text-sm">
              {error}
            </div>
          )}

          {mode === 'password' && (
            <form onSubmit={handlePasswordLogin} className="flex flex-col gap-4">
              <Input
                label="Email or Phone"
                value={identifier}
                onChange={(e) => setIdentifier(e.target.value)}
                placeholder="customer@andiamo.demo"
                required
              />
              <Input
                label="Password"
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
              />
              <Button type="submit" loading={loading} className="w-full">
                Sign In to ANDIAMO
              </Button>
            </form>
          )}

          {mode === 'register' && (
            <form onSubmit={handleRegister} className="flex flex-col gap-4">
              <Input
                label="Full Name"
                value={fullName}
                onChange={(e) => setFullName(e.target.value)}
                placeholder="Amina Rahman"
                required
              />
              <Input
                label="Email"
                type="email"
                value={identifier}
                onChange={(e) => setIdentifier(e.target.value)}
                placeholder="you@example.com"
                required
              />
              <Input
                label="Password (min 6 chars)"
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                minLength={6}
                required
              />
              <Button type="submit" loading={loading} className="w-full">
                Create Unified Account
              </Button>
            </form>
          )}

          {mode === 'otp' && (
            <form onSubmit={handleVerifyOtp} className="flex flex-col gap-4">
              <Input
                label="Phone Number"
                value={phone}
                onChange={(e) => setPhone(e.target.value)}
                placeholder="+8801700000001"
                required
              />
              {!otpSent ? (
                <Button type="button" onClick={handleRequestOtp} loading={loading}>
                  Send Dev OTP
                </Button>
              ) : (
                <>
                  {devOtp && (
                    <div className="p-3 rounded-[12px] bg-[var(--color-accent-soft)] border border-[var(--color-accent)]/40 text-xs text-[var(--color-ink)]">
                      Development-only OTP: <strong className="font-mono text-sm">{devOtp}</strong>
                    </div>
                  )}
                  <Input
                    label="6-Digit OTP Code"
                    value={otpCode}
                    onChange={(e) => setOtpCode(e.target.value)}
                    placeholder="123456"
                    required
                  />
                  <Button type="submit" loading={loading}>
                    Verify & Sign In
                  </Button>
                </>
              )}
            </form>
          )}

          {demoAccounts.length > 0 && mode === 'password' && (
            <div className="pt-4 border-t border-[var(--color-line)]">
              <p className="text-[11px] font-semibold uppercase tracking-wider text-[var(--color-muted)] mb-2">Quick Demo Accounts</p>
              <div className="flex flex-wrap gap-2">
                {demoAccounts.map((acc) => (
                  <button
                    key={acc.email}
                    type="button"
                    onClick={() => { setIdentifier(acc.email); setPassword(acc.password); }}
                    className="min-h-[36px] px-3 py-1.5 rounded-[10px] text-xs font-medium bg-[var(--color-primary-soft)] text-[var(--color-primary)] hover:opacity-85 cursor-pointer"
                  >
                    {acc.label}
                  </button>
                ))}
              </div>
            </div>
          )}
        </Card>
      </div>
    </div>
  );
};
