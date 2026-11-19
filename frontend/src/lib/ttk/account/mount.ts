import { afterEach, beforeAll, expect } from 'vitest';
import { cleanup } from '@testing-library/svelte';

// shared by the mounted tests of these panels: cleanup, and no window error may pass unnoticed
export const guardMounts = () => {
  const errors: string[] = [];
  beforeAll(() => {
    window.addEventListener('error', (e) => errors.push(e.error ? String(e.error) : e.message));
  });
  afterEach(cleanup);
  afterEach(() => {
    expect(errors.splice(0, errors.length), 'the mounted panel threw').toEqual([]);
  });
};

export const num = (el: Element, attr: string) => Number((el as HTMLElement).dataset[attr]);

export const near = (a: number, b: number) => expect(Math.abs(a - b)).toBeLessThanOrEqual(1e-9 * Math.max(1, Math.abs(a), Math.abs(b)));
