import React, { useEffect, useState } from 'react';
import { motion, AnimatePresence } from 'framer-motion';
import { AlertCircle, Check, Inbox, Moon, Sun, X, Sparkles } from 'lucide-react';
import type { CurrencyCode } from './currency';

export const Button: React.FC<
  React.ButtonHTMLAttributes<HTMLButtonElement> & {
    variant?: 'primary' | 'secondary' | 'ghost' | 'danger' | 'oro';
    size?: 'sm' | 'md' | 'lg';
    loading?: boolean;
  }
> = ({ variant = 'primary', size = 'md', loading, children, className = '', disabled, ...rest }) => {
  const base =
    'inline-flex items-center justify-center gap-2 font-medium whitespace-normal text-center max-w-full transition-all duration-150 active:scale-[0.99] disabled:opacity-50 disabled:cursor-not-allowed cursor-pointer select-none min-h-[44px]';
  const sizes = {
    sm: 'px-3.5 py-2 text-xs rounded-[12px]',
    md: 'px-5 py-2.5 text-sm rounded-[12px]',
    lg: 'px-6 py-3.5 text-base rounded-[16px]',
  };
  const variants = {
    primary: 'bg-[var(--color-primary)] text-white hover:bg-[var(--color-primary-hover)] shadow-[var(--shadow-1)]',
    secondary: 'bg-[var(--color-primary-soft)] text-[var(--color-primary)] hover:opacity-90',
    ghost: 'bg-[var(--color-surface)] text-[var(--color-ink)] hover:bg-[var(--color-line)]/40 border border-[var(--color-line)]',
    danger: 'bg-[var(--color-danger)] text-white hover:opacity-90',
    oro: 'bg-[var(--color-accent)] text-[#0E0F11] font-semibold hover:opacity-90',
  };

  return (
    <button
      className={`${base} ${sizes[size]} ${variants[variant]} ${className}`}
      disabled={disabled || loading}
      {...rest}
    >
      {loading && (
        <span className="w-4 h-4 border-2 border-current border-t-transparent rounded-full animate-spin" aria-hidden="true" />
      )}
      {children}
    </button>
  );
};

export const Card: React.FC<
  React.HTMLAttributes<HTMLDivElement> & { elevated?: boolean; padding?: 'none' | 'sm' | 'md' | 'lg'; tone?: 'surface' | 'primary' }
> = ({ elevated, padding = 'md', tone = 'surface', className = '', children, ...rest }) => {
  const pads = { none: 'p-0', sm: 'p-3.5', md: 'p-5', lg: 'p-6' };
  const tones = {
    surface: 'bg-[var(--color-surface)] border border-[var(--color-line)] text-[var(--color-ink)]',
    primary: 'bg-[var(--color-primary)] border border-transparent text-white',
  };
  return (
    <div
      className={`${tones[tone]} rounded-[16px] ${
        elevated ? 'shadow-[var(--shadow-2)]' : 'shadow-[var(--shadow-1)]'
      } ${pads[padding]} ${className}`}
      {...rest}
    >
      {children}
    </div>
  );
};

export const Badge: React.FC<{
  tone?: 'primary' | 'success' | 'warning' | 'danger' | 'oro' | 'neutral';
  children: React.ReactNode;
  className?: string;
}> = ({ tone = 'neutral', children, className = '' }) => {
  const tones = {
    primary: 'bg-[var(--color-primary-soft)] text-[var(--color-primary)]',
    success: 'bg-[var(--color-success-soft)] text-[var(--color-success)]',
    warning: 'bg-[var(--color-warning-soft)] text-[var(--color-warning)]',
    danger: 'bg-[var(--color-danger-soft)] text-[var(--color-danger)]',
    oro: 'bg-[var(--color-accent-soft)] text-[var(--color-ink)] border border-[var(--color-accent)]/40',
    neutral: 'bg-[var(--color-line)]/60 text-[var(--color-muted)]',
  };
  return (
    <span className={`inline-flex items-center gap-1 px-2.5 py-1 rounded-full text-xs font-medium whitespace-nowrap ${tones[tone]} ${className}`}>
      {children}
    </span>
  );
};

export const SimulatedBadge: React.FC<{ label?: string }> = ({ label = 'Simulated Demo' }) => (
  <Badge tone="oro">
    <Sparkles className="w-3 h-3 shrink-0" strokeWidth={1.75} />
    {label}
  </Badge>
);

export const Input: React.FC<
  React.InputHTMLAttributes<HTMLInputElement> & { label?: string; error?: string; hint?: string }
> = ({ label, error, hint, id, className = '', ...rest }) => {
  const inputId = id || (label ? `inp-${label.toLowerCase().replace(/[^a-z0-9]+/g, '-')}` : undefined);
  return (
    <div className="flex flex-col gap-1.5 w-full min-w-0">
      {label && (
        <label htmlFor={inputId} className="text-[11px] font-semibold uppercase tracking-wider text-[var(--color-muted)]">
          {label}
        </label>
      )}
      <input
        id={inputId}
        className={`w-full min-h-[44px] px-3.5 py-2.5 rounded-[12px] bg-[var(--color-surface)] border ${
          error ? 'border-[var(--color-danger)]' : 'border-[var(--color-line)]'
        } text-[var(--color-ink)] placeholder:text-[var(--color-muted)]/70 text-sm transition-colors focus:border-[var(--color-primary)] focus:outline-none ${className}`}
        {...rest}
      />
      {error && <span className="text-xs text-[var(--color-danger)]">{error}</span>}
      {!error && hint && <span className="text-xs text-[var(--color-muted)]">{hint}</span>}
    </div>
  );
};

export const Select: React.FC<
  React.SelectHTMLAttributes<HTMLSelectElement> & { label?: string; error?: string }
> = ({ label, error, id, className = '', children, ...rest }) => {
  const selId = id || (label ? `sel-${label.toLowerCase().replace(/[^a-z0-9]+/g, '-')}` : undefined);
  return (
    <div className="flex flex-col gap-1.5 w-full min-w-0">
      {label && (
        <label htmlFor={selId} className="text-[11px] font-semibold uppercase tracking-wider text-[var(--color-muted)]">
          {label}
        </label>
      )}
      <select
        id={selId}
        className={`w-full min-h-[44px] px-3.5 py-2.5 rounded-[12px] bg-[var(--color-surface)] border border-[var(--color-line)] text-[var(--color-ink)] text-sm focus:border-[var(--color-primary)] focus:outline-none ${className}`}
        {...rest}
      >
        {children}
      </select>
      {error && <span className="text-xs text-[var(--color-danger)]">{error}</span>}
    </div>
  );
};

export const Tabs: React.FC<{
  items: Array<{ id: string; label: string; badge?: string | number }>;
  activeId: string;
  onChange: (id: string) => void;
  className?: string;
}> = ({ items, activeId, onChange, className = '' }) => (
  <div role="tablist" className={`inline-flex flex-wrap gap-1.5 p-1 rounded-[14px] bg-[var(--color-line)]/45 border border-[var(--color-line)] ${className}`}>
    {items.map((it) => {
      const active = it.id === activeId;
      return (
        <button
          key={it.id}
          role="tab"
          aria-selected={active}
          type="button"
          onClick={() => onChange(it.id)}
          className={`min-h-[38px] px-3.5 py-1.5 rounded-[10px] text-xs font-medium whitespace-nowrap transition-all cursor-pointer flex items-center gap-1.5 ${
            active
              ? 'bg-[var(--color-surface)] text-[var(--color-ink)] shadow-[var(--shadow-1)] font-semibold'
              : 'text-[var(--color-muted)] hover:text-[var(--color-ink)]'
          }`}
        >
          {it.label}
          {it.badge !== undefined && (
            <span className="px-1.5 py-0.5 rounded-full text-[10px] bg-[var(--color-primary-soft)] text-[var(--color-primary)] tabular-nums">
              {it.badge}
            </span>
          )}
        </button>
      );
    })}
  </div>
);

export const StatusStepper: React.FC<{
  steps: string[];
  currentStep: string;
}> = ({ steps, currentStep }) => {
  const idx = steps.indexOf(currentStep);
  return (
    <div className="flex items-center w-full gap-1.5 overflow-x-auto py-1" aria-label="Order progress">
      {steps.map((step, i) => {
        const done = i <= idx;
        return (
          <div key={step} className="flex items-center gap-1.5 flex-1 min-w-0">
            <div className={`w-6 h-6 rounded-full flex items-center justify-center text-[11px] font-semibold shrink-0 ${
              done ? 'bg-[var(--color-primary)] text-white' : 'bg-[var(--color-line)] text-[var(--color-muted)]'
            }`}>
              {i < idx ? <Check className="w-3.5 h-3.5" strokeWidth={2} /> : i + 1}
            </div>
            <span className={`text-[11px] capitalize truncate ${done ? 'text-[var(--color-ink)] font-semibold' : 'text-[var(--color-muted)]'}`}>
              {step.replace('_', ' ')}
            </span>
            {i < steps.length - 1 && (
              <div className={`h-[2px] flex-1 min-w-[12px] rounded-full ${i < idx ? 'bg-[var(--color-primary)]' : 'bg-[var(--color-line)]'}`} />
            )}
          </div>
        );
      })}
    </div>
  );
};

export const Skeleton: React.FC<{ className?: string }> = ({ className = 'h-6 w-full' }) => (
  <div className={`animate-pulse rounded-[12px] bg-[var(--color-line)]/60 ${className}`} aria-hidden="true" />
);

export const EmptyState: React.FC<{
  title: string;
  description: string;
  action?: React.ReactNode;
}> = ({ title, description, action }) => (
  <Card className="flex flex-col items-center justify-center text-center py-10 px-6">
    <div className="w-12 h-12 rounded-full bg-[var(--color-primary-soft)] text-[var(--color-primary)] flex items-center justify-center mb-3">
      <Inbox className="w-6 h-6" strokeWidth={1.75} />
    </div>
    <h3 className="font-display text-lg font-semibold text-[var(--color-ink)] mb-1">{title}</h3>
    <p className="text-sm text-[var(--color-muted)] max-w-sm mb-4">{description}</p>
    {action}
  </Card>
);

export const ErrorState: React.FC<{
  message: string;
  onRetry?: () => void;
}> = ({ message, onRetry }) => (
  <Card className="flex flex-col items-center justify-center text-center py-8 px-6 border-[var(--color-danger)]/40">
    <div className="w-12 h-12 rounded-full bg-[var(--color-danger-soft)] text-[var(--color-danger)] flex items-center justify-center mb-3">
      <AlertCircle className="w-6 h-6" strokeWidth={1.75} />
    </div>
    <h3 className="font-display text-lg font-semibold text-[var(--color-ink)] mb-1">Something went wrong</h3>
    <p className="text-sm text-[var(--color-muted)] max-w-sm mb-4">{message}</p>
    {onRetry && (
      <Button variant="secondary" onClick={onRetry}>
        Try Again
      </Button>
    )}
  </Card>
);

export const BottomSheet: React.FC<{
  open: boolean;
  onClose: () => void;
  title: string;
  children: React.ReactNode;
}> = ({ open, onClose, title, children }) => (
  <AnimatePresence>
    {open && (
      <div className="fixed inset-0 z-50 flex items-end md:items-center justify-center">
        <motion.div
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          onClick={onClose}
          className="fixed inset-0 bg-black/45 backdrop-blur-[2px]"
        />
        <motion.div
          role="dialog"
          aria-modal="true"
          aria-label={title}
          initial={{ y: 32, opacity: 0 }}
          animate={{ y: 0, opacity: 1 }}
          exit={{ y: 32, opacity: 0 }}
          transition={{ type: 'spring', damping: 28, stiffness: 320 }}
          className="relative z-10 w-full md:max-w-lg max-h-[88vh] overflow-y-auto bg-[var(--color-surface)] border border-[var(--color-line)] rounded-t-[24px] md:rounded-[24px] p-6 shadow-[var(--shadow-3)]"
        >
          <div className="flex items-center justify-between mb-4">
            <h2 className="font-display text-xl font-semibold text-[var(--color-ink)]">{title}</h2>
            <button
              onClick={onClose}
              aria-label="Close dialog"
              className="min-w-[44px] min-h-[44px] flex items-center justify-center rounded-full hover:bg-[var(--color-line)]/40 text-[var(--color-muted)] cursor-pointer"
            >
              <X className="w-5 h-5" strokeWidth={1.75} />
            </button>
          </div>
          {children}
        </motion.div>
      </div>
    )}
  </AnimatePresence>
);

export const ConfirmDialog: React.FC<{
  open: boolean;
  title: string;
  description: string;
  confirmLabel?: string;
  tone?: 'danger' | 'primary';
  loading?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}> = ({ open, title, description, confirmLabel = 'Confirm', tone = 'danger', loading, onConfirm, onCancel }) => (
  <BottomSheet open={open} onClose={onCancel} title={title}>
    <p className="text-sm text-[var(--color-muted)] mb-6">{description}</p>
    <div className="flex justify-end gap-3">
      <Button variant="ghost" onClick={onCancel} disabled={loading}>Keep It</Button>
      <Button variant={tone} onClick={onConfirm} loading={loading}>{confirmLabel}</Button>
    </div>
  </BottomSheet>
);

export const LiveAnnouncer: React.FC<{ message: string }> = ({ message }) => (
  <div className="sr-only" role="status" aria-live="polite" aria-atomic="true">
    {message}
  </div>
);

export const ThemeToggle: React.FC = () => {
  const [dark, setDark] = useState(() => document.documentElement.getAttribute('data-theme') === 'dark');

  useEffect(() => {
    const saved = localStorage.getItem('andiamo_theme');
    if (saved === 'dark') {
      document.documentElement.setAttribute('data-theme', 'dark');
      setDark(true);
    }
  }, []);

  const toggle = () => {
    const next = !dark;
    setDark(next);
    document.documentElement.setAttribute('data-theme', next ? 'dark' : 'light');
    localStorage.setItem('andiamo_theme', next ? 'dark' : 'light');
  };

  return (
    <button
      onClick={toggle}
      aria-label={dark ? 'Switch to light mode' : 'Switch to dark mode'}
      className="min-w-[44px] min-h-[44px] rounded-[12px] border border-[var(--color-line)] bg-[var(--color-surface)] text-[var(--color-ink)] flex items-center justify-center hover:bg-[var(--color-primary-soft)] transition-colors cursor-pointer shrink-0"
    >
      {dark ? <Sun className="w-4 h-4" strokeWidth={1.75} /> : <Moon className="w-4 h-4" strokeWidth={1.75} />}
    </button>
  );
};

export const CurrencySwitcher: React.FC<{
  value: CurrencyCode;
  onChange: (c: CurrencyCode) => void;
}> = ({ value, onChange }) => (
  <select
    aria-label="Display currency (demo rates)"
    value={value}
    onChange={(e) => onChange(e.target.value as CurrencyCode)}
    className="min-h-[44px] px-2.5 rounded-[12px] border border-[var(--color-line)] bg-[var(--color-surface)] text-[var(--color-ink)] text-xs font-semibold cursor-pointer shrink-0"
    title="Demo exchange rates"
  >
    <option value="BDT">BDT (৳)</option>
    <option value="USD">USD ($)</option>
    <option value="EUR">EUR (€)</option>
  </select>
);
