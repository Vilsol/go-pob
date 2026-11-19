import { describe, expect, it } from 'vitest';
import { amountText, deltaText, hitsText, percentText, ratioText, signedPercentText, timeText } from './format';

describe('the page formats', () => {
  it('writes times with two decimals under 10 s, one to 100 s, then minutes and seconds', () => {
    expect(timeText(0.3)).toBe('0.30 s');
    expect(timeText(8.4)).toBe('8.40 s');
    expect(timeText(9.999)).toBe('10.0 s');
    expect(timeText(14.25)).toBe('14.3 s');
    expect(timeText(99.9)).toBe('99.9 s');
    expect(timeText(99.96)).toBe('1:40');
    expect(timeText(242)).toBe('4:02');
    expect(timeText(600)).toBe('10:00');
    expect(timeText(-0.6)).toBe('−0.60 s');
  });

  it('writes hits exactly to 999, then in thousands', () => {
    expect(hitsText(2)).toBe('2');
    expect(hitsText(138.6)).toBe('139');
    expect(hitsText(999)).toBe('999');
    expect(hitsText(1600)).toBe('1.6k');
  });

  it('signs changes', () => {
    expect(deltaText(-0.6)).toBe('−0.60 s');
    expect(deltaText(-14.2)).toBe('−14 s');
    expect(deltaText(1.2)).toBe('+1.20 s');
    expect(deltaText(0)).toBe('0 s');
    expect(deltaText(-130)).toBe('−2:10');
    expect(signedPercentText(-0.07)).toBe('−7%');
    expect(signedPercentText(0.004)).toBe('0%');
  });

  it('writes ratios, percents and amounts', () => {
    expect(ratioText(1.9)).toBe('×1.90');
    expect(percentText(0.1216)).toBe('12%');
    expect(amountText(16_900_000)).toBe('16.9M');
    expect(amountText(1_450_000)).toBe('1.45M');
    expect(amountText(950)).toBe('950');
  });
});
