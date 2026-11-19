import type { TimeWindow } from './scale';

// round tick steps (1, 2, 5 times a power of ten) about every `every` pixels
export const ticks = (w: TimeWindow, width: number, every = 90): number[] => {
  const size = w.end - w.start;
  if (!(size > 0) || !(width > 0)) return [];
  const raw = size / Math.max(1, Math.floor(width / every));
  const pow = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 5, 10].map((m) => m * pow).find((s) => s >= raw) ?? raw;
  // a fight over 100 s reads in minutes and seconds, so its ticks fall on whole 10 s, 30 s or minutes
  const s = size >= 100 ? ([10, 30, 60, 120, 300, 600].find((v) => v >= raw) ?? step) : step;
  const out: number[] = [];
  for (let t = Math.ceil(w.start / s) * s; t <= w.end + s * 1e-9; t += s) out.push(Math.round(t / s) * s);
  return out;
};
