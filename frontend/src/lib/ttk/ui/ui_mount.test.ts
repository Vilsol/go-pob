// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render } from '@testing-library/svelte';
import { createRawSnippet } from 'svelte';
import InfoDot from './InfoDot.svelte';
import Sourced from './Sourced.svelte';
import Stat from './Stat.svelte';
import SlotFlash from './SlotFlash.svelte';
import { portal } from './tip';

afterEach(cleanup);
const text = (s: string) => createRawSnippet(() => ({ render: () => `<span>${s}</span>` }));
const tip = () => document.body.querySelector<HTMLElement>('[role="tooltip"]');

describe('InfoDot', () => {
  it('shows its tooltip at once on hover and on focus, describes the dot by it, and closes on leave and blur', async () => {
    const { getByRole } = render(InfoDot, { props: { text: 'Time to kill.', label: 'About TTK' } });
    const dot = getByRole('button', { name: 'About TTK' });
    expect(tip()).toBeNull();
    await fireEvent.mouseEnter(dot);
    expect(tip()?.textContent?.trim()).toBe('Time to kill.');
    expect(dot.getAttribute('aria-describedby')).toBe(tip()!.id);
    await fireEvent.mouseLeave(dot);
    expect(tip()).toBeNull();
    await fireEvent.focus(dot);
    expect(tip()).not.toBeNull();
    await fireEvent.blur(dot);
    expect(tip()).toBeNull();
    expect(dot.hasAttribute('aria-describedby')).toBe(false);
  });

  it('floats its tooltip outside the page flow, so no ancestor clips it', async () => {
    const { getByRole, container } = render(InfoDot, { props: { text: 'x' } });
    await fireEvent.mouseEnter(getByRole('button'));
    expect(container.contains(tip())).toBe(true);
    expect(tip()!.className).toMatch(/\bfixed\b/);
  });
});

describe('Sourced', () => {
  it('a value with a source and a click: a button, the source and the action on hover, the callback on click', async () => {
    const onclick = vi.fn();
    const { container } = render(Sourced, { props: { source: 'From the game tables.', go: 'Opens Calcs', onclick, children: text('2.53M') } });
    const value = container.querySelector<HTMLElement>('[data-sourced]')!;
    expect(value.tagName).toBe('BUTTON');
    expect(value.className).toMatch(/\bsourced\b/);
    await fireEvent.mouseEnter(value);
    expect(tip()!.textContent!.replace(/\s+/g, ' ').trim()).toBe('From the game tables. Opens Calcs.');
    await fireEvent.click(value);
    expect(onclick).toHaveBeenCalledOnce();
    expect(tip()).toBeNull();
  });

  it('a value with a source and no click: focusable, underlined, the source on focus', async () => {
    const { container } = render(Sourced, { props: { source: 'From the boss sheet.', children: text('2') } });
    const value = container.querySelector<HTMLElement>('[data-sourced]')!;
    expect(value.tagName).toBe('SPAN');
    expect(value.tabIndex).toBe(0);
    expect(value.className).toMatch(/\bsourced\b/);
    await fireEvent.focus(value);
    expect(tip()!.textContent!.trim()).toBe('From the boss sheet.');
  });

  it('a value with no source: the bare value, no underline, no tooltip', async () => {
    const { container } = render(Sourced, { props: { children: text('63') } });
    const value = container.querySelector<HTMLElement>('[data-sourced]')!;
    expect(value.dataset.sourced).toBe('none');
    expect(value.className).not.toMatch(/\bsourced\b/);
    await fireEvent.mouseEnter(value);
    expect(tip()).toBeNull();
  });
});

describe('Stat', () => {
  it('a label with its info dot, the number with its unit and tone, and one sub-line', () => {
    const { container } = render(Stat, {
      props: { label: 'TTK', info: 'Time to kill.', value: '18.3', unit: 's', tone: 'ttk', sub: '17.6 – 19.4', 'data-stat': 'ttk' }
    });
    const stat = container.querySelector<HTMLElement>('[data-stat="ttk"]')!;
    expect(stat.querySelector('.stat-label')!.textContent).toBe('TTK');
    expect(stat.querySelector('[data-info-dot]')!.getAttribute('aria-label')).toBe('About TTK');
    const value = stat.querySelector<HTMLElement>('.stat-value')!;
    expect(value.textContent!.replace(/\s+/g, ' ').trim()).toBe('18.3 s');
    expect(value.className).toMatch(/\bvalue-ttk\b/);
    expect(value.dataset.sourced).toBe('none');
    expect(stat.querySelector('.stat-sub')!.textContent).toBe('17.6 – 19.4');
  });

  it('no info dot or sub-line unless given, and a source makes the number a Sourced value', async () => {
    const onsource = vi.fn();
    const { container } = render(Stat, { props: { label: 'Hits', value: '63', source: 'The averaged fight.', onsource } });
    expect(container.querySelector('[data-info-dot]')).toBeNull();
    expect(container.querySelector('.stat-sub')).toBeNull();
    const value = container.querySelector<HTMLElement>('.stat-value')!;
    expect(value.dataset.sourced).toBe('The averaged fight.');
    await fireEvent.click(value);
    expect(onsource).toHaveBeenCalledOnce();
  });
});

describe('SlotFlash', () => {
  const media = (reduce: boolean) =>
    vi.spyOn(window, 'matchMedia').mockImplementation((q: string) => ({ matches: reduce && q.includes('reduce'), media: q }) as MediaQueryList);

  it('outlines its slot once when the key changes, not on the first render', async () => {
    window.matchMedia ??= (() => ({ matches: false })) as unknown as typeof window.matchMedia;
    const spy = media(false);
    const { container, rerender } = render(SlotFlash, { props: { key: 'a', children: text('a') } });
    const slot = container.querySelector<HTMLElement>('.slot-flash')!;
    expect(slot.hasAttribute('data-flash')).toBe(false);
    await rerender({ key: 'a', children: text('a') });
    expect(slot.hasAttribute('data-flash')).toBe(false);
    await rerender({ key: 'b', children: text('b') });
    expect(slot.dataset.flash).toBe('on');
    spy.mockRestore();
  });

  it('never flashes under reduced motion', async () => {
    window.matchMedia ??= (() => ({ matches: false })) as unknown as typeof window.matchMedia;
    const spy = media(true);
    const { container, rerender } = render(SlotFlash, { props: { key: 'a', children: text('a') } });
    await rerender({ key: 'b', children: text('b') });
    expect(container.querySelector<HTMLElement>('.slot-flash')!.hasAttribute('data-flash')).toBe(false);
    spy.mockRestore();
  });
});

describe('portal', () => {
  it('moves the node into the target, back home when the target goes, and removes it on destroy', () => {
    const home = document.body.appendChild(document.createElement('div'));
    const node = home.appendChild(document.createElement('p'));
    const target = document.body.appendChild(document.createElement('div'));
    const p = portal(node, target);
    expect(node.parentNode).toBe(target);
    p.update(undefined);
    expect(node.parentNode).toBe(home);
    p.update(target);
    p.destroy();
    expect(node.isConnected).toBe(false);
    home.remove();
    target.remove();
  });
});
