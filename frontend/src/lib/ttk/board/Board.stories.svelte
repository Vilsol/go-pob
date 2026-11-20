<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';
  import { expect, userEvent, within } from 'storybook/test';
  import Board from './Board.svelte';
  import { FIXTURES, fixtureBoard, fixtureRow } from './fixtures';
  import type { BoardRow } from '../run/store';

  const { Story } = defineMeta({ title: 'TTK/Board', component: Board, parameters: { layout: 'padded' } });

  const vp = (value: 'half' | 'min' | 'target' | 'phone') => ({ viewport: { value, isRotated: false } });
  const memory = () => {
    const m = new Map<string, string>();
    return () => ({ getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) });
  };
  const unfolded = () => {
    const s = memory();
    s().setItem('ttk:board:folded', '0');
    return s;
  };
  const noop = () => {};
  const events = {
    onlink: noop,
    onadd: noop,
    onrun: noop,
    onrunall: noop,
    onautorun: noop,
    onpickbaseline: noop,
    onpin: noop,
    onunpin: noop
  };
  const baseline = { build: 'b0', label: '2 edits ago: Equip Mageblood, Allocate Heart of Flame', pinned: false };
  const status = {
    faster: 3,
    inside: 1,
    slower: 1,
    biggest: { name: FIXTURES['four-minute'].Result.Encounter.Name, seconds: 20 },
    sentence: `Since '${baseline.label}': 3 faster, 1 inside its range, 1 slower. Biggest: ${FIXTURES['four-minute'].Result.Encounter.Name} +20 s.`
  };
  const changed = () =>
    fixtureBoard({
      boss: { improvedBy: 0.6 },
      'two-hit': { improvedBy: 0.12 },
      'four-minute': { improvedBy: -20 },
      ranged: { improvedBy: 0.01 },
      pack: { improvedBy: 0.2 }
    });
  const states = (): BoardRow[] => [
    fixtureRow('boss', { state: 'running', phase: 'sampled', progress: { Run: 'r', Phase: 'sampled', StatesVisited: 14, SamplesDone: 80, SamplesTotal: 200 } }),
    fixtureRow('ranged', { index: 1, state: 'queued' }),
    fixtureRow('four-minute', { index: 2, state: 'stale' }),
    fixtureRow('two-hit', { index: 3, state: 'failed', reason: 'engine not in this version yet', noResult: true }),
    fixtureRow('not-killed', { index: 4 }),
    fixtureRow('pack', { index: 5, state: 'idle', noResult: true })
  ];
</script>

<script lang="ts">
  let rows = $state(changed());
  let selected = $state(changed()[0].key);
  const move = (from: number, to: number) => {
    const next = [...rows];
    next.splice(to, 0, ...next.splice(from, 1));
    rows = next.map((r, index) => ({ ...r, index }));
  };
</script>

<Story
  name="Every fixture"
  asChild
  globals={vp('target')}
  play={async ({ canvasElement }) => {
    const c = within(canvasElement);
    const table = c.getByRole('table');
    await expect(getComputedStyle(table).gridTemplateColumns.split(' ')).toHaveLength(10);
    await expect(within(table).getAllByRole('row')).toHaveLength(rows.length + 1);
    await expect(c.getByText(status.sentence)).toBeVisible();
    await userEvent.click(within(table).getByRole('button', { name: 'TTK' }));
    await expect(within(table).getAllByRole('row')[1]).toHaveAttribute('data-row', FIXTURES['four-minute'].Result.Encounter.Name);
  }}>
  <Board
    {rows}
    {selected}
    configSetTitle="Default"
    autoRun
    {baseline}
    {status}
    choices={[{ build: 'b1', label: '1 edit ago: Equip Mageblood' }]}
    storage={unfolded()}
    onselect={(k: string) => (selected = k)}
    onmove={move}
    {...events} />
</Story>

<Story name="Row states" asChild globals={vp('min')}>
  <Board rows={states()} selected={states()[0].key} configSetTitle="Mapping" autoRun={false} storage={unfolded()} onselect={noop} onmove={noop} {...events} />
</Story>

<Story
  name="Empty build"
  asChild
  globals={vp('min')}
  play={async ({ canvasElement }) => {
    const c = within(canvasElement);
    await expect(c.getByRole('button', { name: 'Uber Elder' })).toBeVisible();
    await expect(c.getByRole('button', { name: 'About this page' }).dataset.infoDot).toMatch(/nothing is saved to the build/);
  }}>
  <Board
    rows={[fixtureRow('boss', { key: '', saved: false, state: 'idle', noResult: true })]}
    configSetTitle="Default"
    autoRun
    storage={memory()}
    onselect={noop}
    onmove={noop}
    {...events} />
</Story>

<Story
  name="One encounter, folded"
  asChild
  globals={vp('min')}
  play={async ({ canvasElement }) => {
    const c = within(canvasElement);
    await expect(c.queryByRole('table')).toBeNull();
    await userEvent.click(c.getByRole('button', { name: 'Show board' }));
    await expect(c.getByRole('table')).toBeVisible();
  }}>
  <Board
    rows={[fixtureRow('boss', { improvedBy: 0.6 })]}
    configSetTitle="Default"
    autoRun
    {baseline}
    storage={memory()}
    onselect={noop}
    onmove={noop}
    {...events} />
</Story>

<Story
  name="Under 1200 px"
  asChild
  globals={vp('half')}
  play={async ({ canvasElement }) => {
    const c = within(canvasElement);
    const table = c.getByRole('table');
    await expect(getComputedStyle(table).gridTemplateColumns.split(' ')).toHaveLength(5);
    for (const name of ['Spread', 'Hits', '1-shot', 'vs flat', 'Range'])
      await expect(within(table).getByRole('button', { name, hidden: true })).not.toBeVisible();
    for (const name of ['TTK', 'TTL', 'Change']) await expect(within(table).getByRole('button', { name })).toBeVisible();
  }}>
  <Board
    rows={changed()}
    selected={changed()[0].key}
    configSetTitle="Default"
    autoRun
    {baseline}
    {status}
    storage={unfolded()}
    onselect={noop}
    onmove={noop}
    {...events} />
</Story>

<Story
  name="Phone"
  asChild
  globals={vp('phone')}
  play={async ({ canvasElement }) => {
    const table = within(canvasElement as HTMLElement).getByRole('table');
    await expect(window.innerWidth).toBe(390);
    const row = table.querySelector<HTMLElement>('[data-row]')!;
    await expect(row.querySelector('[data-col="range"]')).not.toBeVisible();
    await expect(row.querySelector('[data-col="ttk"]')).toBeVisible();
    await expect(row.querySelector('[data-col="change"]')).toBeVisible();
    await expect(table.querySelector('[data-phone-head]')).not.toBeVisible();
    await expect(table.scrollWidth).toBeLessThanOrEqual(table.clientWidth + 1);
  }}>
  <Board
    rows={changed()}
    selected={changed()[0].key}
    configSetTitle="Default"
    autoRun
    {baseline}
    {status}
    storage={unfolded()}
    onselect={noop}
    onmove={noop}
    {...events} />
</Story>
