// @vitest-environment jsdom
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, within } from '@testing-library/svelte';
import { createRawSnippet, tick } from 'svelte';
import type { enemy } from '$lib/types';
import type { BoardRow } from '../run/store';
import Setup from './Setup.svelte';
import { FIXTURES, MODS, STOCK, fixtureRow, fixtureSets } from '../board/fixtures';
import { SAMPLE_DERIVED } from './fixtures';
import type { ViewStorage } from '../board/view_state';
import { DrawerControl, drawerContext } from './drawer.svelte';

afterEach(cleanup);
const pageErrors: string[] = [];
beforeAll(() => {
  window.addEventListener('error', (e) => pageErrors.push(e.error ? String(e.error) : e.message));
});
afterEach(() => {
  expect(pageErrors.splice(0, pageErrors.length), 'the mounted setup threw').toEqual([]);
});

const memory = (init: Record<string, string> = {}): (() => ViewStorage) => {
  const m = new Map(Object.entries(init));
  return () => ({ getItem: (k) => m.get(k) ?? null, setItem: (k, v) => void m.set(k, v) });
};

const mount = (row: BoardRow | undefined, extra: Record<string, unknown> = {}) => {
  const on = { onedit: vi.fn(), onskills: vi.fn() };
  const control = new DrawerControl();
  const view = render(Setup, {
    props: {
      row,
      stock: STOCK,
      mods: MODS,
      enemyStats: SAMPLE_DERIVED,
      sets: fixtureSets,
      configSet: 1,
      configSetTitle: 'Default',
      storage: memory(),
      ...on,
      ...extra
    },
    context: drawerContext(control)
  });
  // the page opens the drawer from an encounter card's pencil
  const open = async () => {
    control.open = true;
    await tick();
  };
  const drawer = () => view.container.querySelector<HTMLElement>('[data-drawer]')!;
  const last = () => on.onedit.mock.lastCall![1] as enemy.Encounter;
  return { view, on, open, drawer, last, control };
};

const typeInto = async (input: HTMLInputElement, value: string) => {
  await fireEvent.focus(input);
  input.value = value;
  await fireEvent.input(input);
  await fireEvent.change(input);
  await fireEvent.keyDown(input, { key: 'Enter' });
  await fireEvent.blur(input);
};

describe('the drawer', () => {
  it('opens when the page says so, names the encounter, and Done or Escape closes it', async () => {
    const { open, drawer, control, view } = mount(fixtureRow('boss'));
    expect(drawer()).toBeNull();
    await open();
    expect(drawer().querySelector('h2')!.textContent).toBe('Edit · Uber Elder (toy)');
    await fireEvent.click(drawer().querySelector('[data-done]')!);
    expect(control.open).toBe(false);
    expect(drawer()).toBeNull();
    await open();
    await fireEvent.keyDown(drawer(), { key: 'Escape' });
    expect(drawer()).toBeNull();
    expect(view.container.querySelector('[data-summary-line]'), 'the card says what the encounter is').toBeNull();
  });

  it('pins beside the result and remembers it', async () => {
    const storage = memory();
    const a = mount(fixtureRow('boss'), { storage });
    await a.open();
    await fireEvent.click(a.drawer().querySelector('[data-pin-drawer]')!);
    expect(a.view.container.querySelector('[data-setup]')!.getAttribute('data-pinned')).toBe('true');
    expect(storage().getItem('ttk:setup:pinned')).toBe('1');
  });

  it('docked in a column, it is marked for the column to place', async () => {
    const b = mount(fixtureRow('boss'), { docked: true });
    expect(b.view.container.querySelector('[data-setup]')!.hasAttribute('data-docked')).toBe(true);
    expect(b.drawer()).toBeNull();
    await b.open();
    expect(b.drawer()).not.toBeNull();
  });

  it('renders its children, the result panels, with or without an encounter', () => {
    const children = createRawSnippet(() => ({ render: () => '<p data-child>panels</p>' }));
    expect(mount(undefined, { children }).view.container.querySelector('[data-child]')).not.toBeNull();
    cleanup();
    expect(mount(fixtureRow('boss'), { children }).view.container.querySelector('[data-child]')).not.toBeNull();
  });

  it('writes nothing until the user edits', async () => {
    const { on, open } = mount(fixtureRow('boss'));
    await open();
    for (const f of Object.values(on)) expect(f).not.toHaveBeenCalled();
  });

  it('is compact: a label on the left and the value right-aligned in every row', async () => {
    const { open, drawer } = mount(fixtureRow('pack'));
    await open();
    const rows = [...drawer().querySelectorAll<HTMLElement>('.field')];
    expect(rows.length).toBeGreaterThan(10);
    for (const r of rows) expect(r.children.length, r.textContent!).toBe(2);
    expect(drawer().querySelector('p'), 'no sentence in the drawer').toBeNull();
  });
});

describe('the enemy', () => {
  it('groups the searchable picker: uber fights, pinnacle bosses, map bosses, monsters, custom', async () => {
    const { open, drawer, on, last, view } = mount(fixtureRow('boss'));
    await open();
    await fireEvent.click(drawer().querySelector('[data-enemy-current]')!);
    const groups = [...drawer().querySelectorAll<HTMLElement>('[data-group]')].map((g) => g.dataset.group);
    expect(groups).toEqual(['uber', 'pinnacle', 'map-boss', 'monster', 'custom']);
    const search = within(drawer()).getByRole<HTMLInputElement>('searchbox', { name: 'Search enemies' });
    search.value = 'maven';
    await fireEvent.input(search);
    const picks = [...drawer().querySelectorAll<HTMLElement>('[data-pick]')].map((p) => p.dataset.pick);
    expect(picks).toEqual(['maven-uber', 'maven']);
    await fireEvent.click(drawer().querySelector('[data-pick="maven"]')!);
    expect(on.onedit).toHaveBeenCalledOnce();
    expect(on.onedit.mock.lastCall![0]).toBe(0);
    expect(last().Enemy).toEqual({ Stock: 'maven', Variety: '', Level: 0, Rarity: '' });
    expect(view.container.querySelector('[data-enemy-picker]')).toBeNull();
  });

  it('marks the stock fights a run would refuse until the game data has their tables', async () => {
    const { open, drawer } = mount(fixtureRow('boss'), { enemyWaits: [{ ID: 'maven-uber', Waits: ['MapDeviceRecipes'] }] });
    await open();
    await fireEvent.click(drawer().querySelector('[data-enemy-current]')!);
    const uber = drawer().querySelector<HTMLElement>('[data-pick="maven-uber"]')!;
    expect(uber.dataset.waits).toBe('MapDeviceRecipes');
    expect(uber.textContent).toContain('waits');
    expect(drawer().querySelector<HTMLElement>('[data-pick="maven"]')!.dataset.waits).toBeUndefined();
  });

  it('gives a monster its area level and rarity', async () => {
    const row = fixtureRow('pack');
    const { open, drawer, last } = mount(row);
    await open();
    await fireEvent.click(within(drawer()).getByRole('button', { name: 'unique' }));
    expect(last().Enemy.Rarity).toBe('unique');
  });

  it('shows each derived value with its source and the unchecked mark, and the phases', async () => {
    const { open, drawer } = mount(fixtureRow('boss'));
    await open();
    const life = drawer().querySelector<HTMLElement>('[data-value="Life"]')!;
    expect(Number(life.dataset.low)).toBe(96_400_000);
    expect(Number(life.dataset.high)).toBe(111_800_000);
    // the source sits behind the row's info dot
    const tip = life.querySelector<HTMLElement>('[data-info-dot]')!.dataset.infoDot!;
    expect(tip).toContain('MonsterVarieties and the life table');
    expect(tip).toContain('Not checked in game.');
    expect(life.dataset.unchecked).toBe('true');
    expect(drawer().querySelector<HTMLElement>('[data-value="Armour"]')!.dataset.unchecked).toBeUndefined();
    const phases = [...drawer().querySelectorAll<HTMLElement>('[data-phase]')];
    expect(phases.map((p) => [p.dataset.phase, Number(p.dataset.immune)])).toEqual([
      ['Phase 1', 0],
      ['Phase 2', 2]
    ]);
  });

  it('forks to a custom enemy when a derived value is edited, and Reset to stock undoes it', async () => {
    const row = fixtureRow('boss');
    const { open, drawer, last, view } = mount(row);
    await open();
    expect(drawer().querySelector<HTMLButtonElement>('[data-reset]')!.disabled).toBe(true);
    const input = within(drawer().querySelector<HTMLElement>('[data-value="Cold"]')!).getByRole<HTMLInputElement>('spinbutton');
    await typeInto(input, '75');
    expect(last().Enemy.Custom).toEqual({ Name: 'Uber Elder', Resistances: { Fire: 50, Cold: 75, Lightning: 50, Chaos: 30 } });
    expect(last().Enemy.Stock).toBe(row.encounter.Enemy.Stock);

    const forked: BoardRow = { ...row, encounter: last() };
    await view.rerender({ row: forked });
    const cold = drawer().querySelector<HTMLElement>('[data-value="Cold"]')!;
    expect(cold.dataset.custom).toBe('75');
    expect(cold.querySelector<HTMLElement>('[data-info-dot]')!.dataset.infoDot).toMatch(/^Custom; stock /);
    await fireEvent.click(drawer().querySelector('[data-reset]')!);
    expect(last().Enemy.Custom).toBeUndefined();
  });

  it('says when the stock values are not available, and still takes typed values', async () => {
    const { open, drawer } = mount(fixtureRow('boss'), { enemyStats: undefined });
    await open();
    expect(drawer().querySelector<HTMLElement>('[data-derived]')!.dataset.derived).toBe('none');
    expect(drawer().querySelector('[data-value="Life"] [data-info-dot]')).toBeNull();
    expect(drawer().querySelector('[data-value="Life"] input')).not.toBeNull();
  });
});

describe('the monster mods', () => {
  it('lists the chosen mods with their marks, greys the ones that cannot change kill time, and removes', async () => {
    const row = fixtureRow('boss', { mods: ['MonsterImmunePeriod', 'MonsterMovementSpeed'] });
    const { open, drawer, last } = mount(row);
    await open();
    const immune = drawer().querySelector<HTMLElement>('[data-mod="MonsterImmunePeriod"]')!;
    expect(immune.querySelector('[data-timed]')).not.toBeNull();
    expect(immune.querySelector('[data-wiki]')).not.toBeNull();
    const inert = drawer().querySelector<HTMLElement>('[data-mod="MonsterMovementSpeed"]')!;
    expect(inert.dataset.inert).toBe('true');
    expect(inert.className).toContain('text-text-3');
    await fireEvent.click(drawer().querySelector('[data-remove-mod="MonsterMovementSpeed"]')!);
    expect(last().Mods).toEqual(['MonsterImmunePeriod']);
  });

  it('adds from a picker over the catalogue that leaves out the chosen ones', async () => {
    const row = fixtureRow('boss', { mods: ['MonsterImmunePeriod'] });
    const { open, drawer, last } = mount(row);
    await open();
    await fireEvent.click(drawer().querySelector('[data-add-mod]')!);
    const offered = [...drawer().querySelectorAll<HTMLElement>('[data-offer]')].map((o) => o.dataset.offer);
    expect(offered).toEqual(MODS.map((m) => m.ID).filter((id) => id !== 'MonsterImmunePeriod'));
    await fireEvent.click(drawer().querySelector('[data-offer="MonsterEnergyShieldReturns"]')!);
    expect(last().Mods).toEqual(['MonsterImmunePeriod', 'MonsterEnergyShieldReturns']);
  });
});

describe('the encounter settings', () => {
  it('sets the start, the delays, and a pack count and targets per action', async () => {
    const row = fixtureRow('pack');
    const { open, drawer, last } = mount(row);
    await open();
    expect(drawer().querySelector<HTMLElement>('[data-start]')!.dataset.start).toBe('warm');
    await fireEvent.click(within(drawer()).getByRole('button', { name: 'Cold' }));
    expect(last().Settings.Start).toBe('cold');
    await typeInto(within(drawer()).getByRole('spinbutton', { name: 'Action delay in seconds' }), '0.1');
    expect(last().Settings.ActionDelay).toBe(0.1);
    await typeInto(within(drawer()).getByRole('spinbutton', { name: 'Targets per action' }), '4');
    expect(last().Settings.TargetsPerAction).toBe(4);
  });

  it('has no pack settings for a boss, and lists the rotation read-only with a link to the Skills page', async () => {
    const row = fixtureRow('boss');
    const { open, drawer, on } = mount(row);
    await open();
    expect(drawer().querySelector('[data-setting="count"]')).toBeNull();
    const skills = [...drawer().querySelectorAll<HTMLElement>('[data-skill]')].map((s) => s.dataset.skill);
    expect(skills).toEqual(FIXTURES.boss.Result.Rotation!.map((r) => r.Skill));
    expect(drawer().querySelector('[data-rotation] input')).toBeNull();
    await fireEvent.click(drawer().querySelector('[data-open-skills]')!);
    expect(on.onskills).toHaveBeenCalledOnce();
  });

  it('saves the unsaved row by its first edit', async () => {
    const row = fixtureRow('boss', { key: '', saved: false, state: 'idle', noResult: true });
    const { open, drawer, on } = mount(row);
    await open();
    await fireEvent.click(within(drawer()).getByRole('button', { name: 'Warm' }));
    expect(on.onedit.mock.lastCall![0]).toBeUndefined();
  });
});
