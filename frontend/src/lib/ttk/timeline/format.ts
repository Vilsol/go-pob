// the page's text formats (section 7.12)

const round = (v: number, places: number) => Math.round(v * 10 ** places) / 10 ** places;

// under 10 s two decimals, 10 to 100 s one decimal, above that minutes and seconds
export const timeText = (s: number): string => {
  if (!Number.isFinite(s)) return '-';
  const sign = s < 0 ? '-' : '';
  const a = Math.abs(s);
  if (round(a, 2) < 10) return `${sign}${a.toFixed(2)} s`;
  if (round(a, 1) < 100) return `${sign}${a.toFixed(1)} s`;
  const whole = Math.round(a);
  return `${sign}${Math.floor(whole / 60)}:${String(whole % 60).padStart(2, '0')}`;
};

// hits are exact to 999, then 1.6k; an expected count keeps two decimals
export const hitsText = (n: number): string => {
  if (!Number.isFinite(n)) return '-';
  if (Math.abs(n) >= 999.5) return `${round(n / 1000, 1)}k`;
  return Number.isInteger(n) ? String(n) : String(round(n, 2));
};

export const percentText = (f: number): string => {
  if (!Number.isFinite(f)) return '-';
  const p = f * 100;
  if (p !== 0 && Math.abs(p) < 0.1) return p > 0 ? '<0.1%' : '>-0.1%';
  if (Math.abs(p) < 1 && p !== 0) return `${round(p, 1)}%`;
  return `${Math.round(p)}%`;
};

// damage to three significant figures: 950, 16.9k, 1.45M, 5.16B
export const damageText = (d: number): string => {
  if (!Number.isFinite(d)) return '-';
  const a = Math.abs(d);
  const units: [number, string][] = [
    [1e9, 'B'],
    [1e6, 'M'],
    [1e3, 'k']
  ];
  for (const [size, unit] of units) {
    if (a >= size) {
      const v = d / size;
      return `${Number(v.toPrecision(3))}${unit}`;
    }
  }
  return String(Math.round(d));
};

// the current resolution of the plot: "1 px = 20 ms"
export const resolutionText = (secondsPerPixel: number): string => {
  if (!Number.isFinite(secondsPerPixel) || secondsPerPixel <= 0) return '';
  const ms = secondsPerPixel * 1000;
  if (ms < 1000) return `1 px = ${Number(ms.toPrecision(2))} ms`;
  return `1 px = ${timeText(secondsPerPixel)}`;
};

export const rateText = (perSecond: number) => `${Number(perSecond.toPrecision(2))}/s`;
