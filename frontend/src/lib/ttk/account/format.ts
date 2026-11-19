// the page's number formats (section 7.12): time under 10 s with two decimals, 10 to 100 s with one, above that
// minutes and seconds; hits exact to 999, then 1.6k

const MINUS = '−';

const magnitude = (a: number): string => {
  if (Number(a.toFixed(2)) < 10) return `${a.toFixed(2)} s`;
  if (Number(a.toFixed(1)) < 100) return `${a.toFixed(1)} s`;
  const whole = Math.round(a);
  return `${Math.floor(whole / 60)}:${String(whole % 60).padStart(2, '0')}`;
};

const isZero = (s: number) => Number(Math.abs(s).toFixed(2)) === 0;

export const seconds = (s: number): string => (s < 0 && !isZero(s) ? MINUS : '') + magnitude(Math.abs(s));

export const signedSeconds = (s: number): string => (isZero(s) ? '' : s > 0 ? '+' : MINUS) + magnitude(Math.abs(s));

export const hits = (n: number): string => {
  if (Math.round(n) >= 1000) return `${(n / 1000).toFixed(1)}k`;
  return Number.isInteger(n) ? String(n) : n.toFixed(2);
};

export const signedHits = (n: number): string => (n > 0 ? '+' : n < 0 ? MINUS : '') + hits(Math.abs(n));

export const percent = (f: number): string => {
  const p = f * 100;
  if (p === 0) return '0%';
  if (Math.abs(p) < 0.01) return '<0.01%';
  if (Math.abs(p) < 10) return `${p.toFixed(2).replace(/\.?0+$/, '')}%`;
  return `${p.toFixed(1).replace(/\.0$/, '')}%`;
};

const compact = new Intl.NumberFormat('en', { notation: 'compact', maximumSignificantDigits: 3 });

export const damage = (d: number): string => compact.format(d);
