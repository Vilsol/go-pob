import { describe, expect, it } from 'vitest';
import { hits, percent, seconds, signedSeconds } from './format';

describe('the formats of the time-to-kill page', () => {
  it('writes time with two decimals under 10 s, one to 100 s, then minutes and seconds', () => {
    expect(seconds(8.4)).toBe('8.40 s');
    expect(seconds(9.996)).toBe('10.0 s');
    expect(seconds(26.405)).toBe('26.4 s');
    expect(seconds(99.96)).toBe('1:40');
    expect(seconds(232)).toBe('3:52');
    expect(seconds(600)).toBe('10:00');
    expect(seconds(-0.52)).toBe('−0.52 s');
    expect(seconds(-0.001)).toBe('0.00 s');
  });

  it('signs a time added or removed', () => {
    expect(signedSeconds(0.31)).toBe('+0.31 s');
    expect(signedSeconds(-0.52)).toBe('−0.52 s');
    expect(signedSeconds(0)).toBe('0.00 s');
    expect(signedSeconds(-21.4)).toBe('−21.4 s');
  });

  it('writes hits exactly to 999, then in thousands', () => {
    expect(hits(139)).toBe('139');
    expect(hits(999)).toBe('999');
    expect(hits(2.0304)).toBe('2.03');
    expect(hits(1600)).toBe('1.6k');
    expect(hits(1930)).toBe('1.9k');
  });

  it('writes fractions as percentages', () => {
    expect(percent(0.12)).toBe('12%');
    expect(percent(0.0909)).toBe('9.09%');
    expect(percent(0)).toBe('0%');
    expect(percent(5e-12)).toBe('<0.01%');
  });
});
