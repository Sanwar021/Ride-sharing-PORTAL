export type CurrencyCode = 'BDT' | 'USD' | 'EUR';

export interface DemoRate {
  base_currency: CurrencyCode;
  target_currency: CurrencyCode;
  rate: number;
  is_demo: boolean;
  updated_at: string;
}

const FALLBACK_RATES: Record<string, number> = {
  'BDT->BDT': 1,
  'BDT->USD': 0.0084,
  'BDT->EUR': 0.0078,
  'USD->USD': 1,
  'USD->BDT': 119.5,
  'USD->EUR': 0.92,
  'EUR->EUR': 1,
  'EUR->BDT': 129.0,
  'EUR->USD': 1.09,
};

export function formatMoney(
  minorUnits: number,
  fromCurrency: CurrencyCode = 'BDT',
  displayCurrency: CurrencyCode = 'BDT',
  rates?: DemoRate[]
): string {
  let rate = FALLBACK_RATES[`${fromCurrency}->${displayCurrency}`] ?? 1;
  if (rates && rates.length > 0) {
    const found = rates.find(
      (r) => r.base_currency === fromCurrency && r.target_currency === displayCurrency
    );
    if (found) rate = found.rate;
  }

  const major = (minorUnits / 100) * rate;
  const symbols: Record<CurrencyCode, string> = {
    BDT: '৳',
    USD: '$',
    EUR: '€',
  };

  const formatted = new Intl.NumberFormat('en-US', {
    minimumFractionDigits: displayCurrency === 'BDT' ? 0 : 2,
    maximumFractionDigits: displayCurrency === 'BDT' ? 0 : 2,
  }).format(major);

  return `${symbols[displayCurrency]}${formatted}`;
}
