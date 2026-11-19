// the page's text formats (section 7.12)

const MINUS = '−';

// under 10 s two decimals, 10 to 100 s one decimal, above that minutes and seconds
export const timeText = (s: number): string => {
  const a = Math.abs(s);
  const sign = s < 0 ? MINUS : '';
  if (a < 9.995) return `${sign}${a.toFixed(2)} s`;
  if (a < 99.95) return `${sign}${a.toFixed(1)} s`;
  const whole = Math.round(a);
  return `${sign}${Math.floor(whole / 60)}:${String(whole % 60).padStart(2, '0')}`;
};

// a signed change in time: "+1.20 s", "−14 s" past ten seconds reads in whole seconds as the status sentence does
export const deltaText = (s: number): string => {
  if (s === 0) return '0 s';
  const a = Math.abs(s);
  const sign = s < 0 ? MINUS : '+';
  if (a >= 100) return sign + timeText(a);
  return `${sign}${a >= 10 ? a.toFixed(0) : a.toFixed(2)} s`;
};

// exact to 999, then thousands with one decimal
export const hitsText = (n: number): string => {
  const r = Math.round(n);
  return r <= 999 ? String(r) : `${(r / 1000).toFixed(1)}k`;
};

// expected hits as a fraction, for kills of a few hits where the fraction is the signal
export const expectedHitsText = (n: number): string => n.toFixed(2);

export const percentText = (fraction: number): string => `${Math.round(fraction * 100)}%`;

export const signedPercentText = (fraction: number): string => {
  const p = Math.round(fraction * 100);
  return `${p > 0 ? '+' : p < 0 ? MINUS : ''}${Math.abs(p)}%`;
};

export const ratioText = (r: number): string => `×${r.toFixed(2)}`;

export const rateText = (perSecond: number): string => `${perSecond.toFixed(perSecond < 10 ? 2 : 1)}/s`;

// damage and pool sizes: 16.9M, 96.4M, 1.45k
export const amountText = (n: number): string => {
  const a = Math.abs(n);
  const units: [number, string][] = [
    [1e9, 'B'],
    [1e6, 'M'],
    [1e3, 'k']
  ];
  for (const [size, unit] of units) if (a >= size) return `${(n / size).toFixed(a / size < 10 ? 2 : 1)}${unit}`;
  return n.toFixed(0);
};

export { TTK_TITLE, TTL_TITLE } from '../run/headline';
