<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';
  import { expect, userEvent, within } from 'storybook/test';
  import type { result } from '$lib/types';
  import boss from '../../../../../ttk/result/testdata/boss.json';
  import twoHit from '../../../../../ttk/result/testdata/two-hit.json';
  import fourMinute from '../../../../../ttk/result/testdata/four-minute.json';
  import ranged from '../../../../../ttk/result/testdata/ranged.json';
  import pack from '../../../../../ttk/result/testdata/pack.json';
  import notKilled from '../../../../../ttk/result/testdata/not-killed.json';
  import Timeline from './Timeline.svelte';

  const { Story } = defineMeta({
    title: 'Pages/TTK/Timeline',
    component: Timeline,
    parameters: { layout: 'padded' },
    globals: { viewport: { value: 'target', isRotated: false } }
  });

  const fx = {
    boss: boss as unknown as result.ResultPlain,
    twoHit: twoHit as unknown as result.ResultPlain,
    fourMinute: fourMinute as unknown as result.ResultPlain,
    ranged: ranged as unknown as result.ResultPlain,
    pack: pack as unknown as result.ResultPlain,
    notKilled: notKilled as unknown as result.ResultPlain
  };

  const wide = { width: 1920, height: 1080 };
  const root = (el: HTMLElement) => el.querySelector<HTMLElement>('[data-timeline]')!;
  const marker = (el: HTMLElement, name: string) => el.querySelector<HTMLElement>(`[data-plot] [data-marker="${name}"]`);
  const t = (e: HTMLElement | null) => Number(e?.dataset.t);
  const ghost = {
    GhostEndSeconds: fx.boss.Averaged!.EndSeconds + 0.6,
    GhostPoolDamage: fx.boss.Averaged!.Overview.PoolMinDamage
  } as unknown as result.SummaryPlain;
</script>

<Story
  name="Boss · median fight"
  args={{ result: fx.boss, viewport: wide }}
  play={async ({ canvasElement }) => {
    const el = canvasElement as HTMLElement;
    await expect(root(el).dataset.pick).toBe('median');
    await expect(t(marker(el, 'ttk'))).toBe(fx.boss.Median!.DeadSeconds);
    await expect(t(marker(el, 'avg-ttl'))).toBe(fx.boss.Averaged!.LethalSeconds);
    await expect(el.querySelectorAll('[data-bin]').length).toBe(fx.boss.Sampled!.Bins!.length);
    const slider = within(el).getByRole('slider', { name: 'Fight timeline cursor' });
    slider.focus();
    await userEvent.keyboard('[[');
    await expect(Number(el.querySelector<HTMLElement>('[data-readout]')!.dataset.t)).toBe(fx.boss.Median!.LethalSeconds);
    await userEvent.keyboard('{Escape}');
  }} />

<Story name="Boss · averaged fight" args={{ result: fx.boss, fight: fx.boss.Averaged, viewport: wide }} />

<Story
  name="Boss · window, highlight and ghost"
  args={{ result: fx.boss, viewport: wide, baseline: ghost, highlight: { spans: [{ StartSeconds: 3.3, EndSeconds: 4.8 }], tracks: ['phase'] } }}
  play={async ({ canvasElement }) => {
    const el = canvasElement as HTMLElement;
    await expect(el.querySelector('[data-ghost="baseline"]')).not.toBeNull();
    await expect(el.querySelector('[data-plot] [data-highlight]')).not.toBeNull();
    await userEvent.click(within(within(el).getByRole('group', { name: 'Zoom presets' })).getByRole('button', { name: 'Phase 2' }));
    await expect(Number(root(el).dataset.viewStart)).toBeGreaterThan(0);
    await userEvent.dblClick(within(el).getByRole('slider', { name: 'Fight timeline cursor' }));
    await expect(Number(root(el).dataset.viewStart)).toBe(0);
  }} />

<Story
  name="Two hits · hit ladder"
  args={{ result: fx.twoHit, viewport: wide }}
  play={async ({ canvasElement }) => {
    const el = canvasElement as HTMLElement;
    await expect(root(el).dataset.timeline).toBe('ladder');
    await expect(Number(el.querySelector<HTMLElement>('[data-slot]')!.dataset.t)).toBe(fx.twoHit.Hits.Outcomes![0].Seconds);
    await expect(el.querySelectorAll('[data-hit-row]').length).toBe(fx.twoHit.Median!.Overview.HitMarks!.length);
  }} />

<Story
  name="Four minutes"
  args={{ result: fx.fourMinute, viewport: wide }}
  play={async ({ canvasElement }) => {
    const el = canvasElement as HTMLElement;
    await expect(t(marker(el, 'ttk'))).toBe(fx.fourMinute.Median!.DeadSeconds);
    await expect(within(el).getByRole('button', { name: 'Last 10 s' })).toBeVisible();
  }} />

<Story
  name="Ranged input"
  args={{ result: fx.ranged, viewport: wide }}
  play={async ({ canvasElement }) => {
    const el = canvasElement as HTMLElement;
    await expect(t(marker(el, 'ranged-high'))).toBe(fx.ranged.Ranged!.AllHigh.DeadSeconds);
  }} />

<Story
  name="Pack · ladder per kind"
  args={{ result: fx.pack, viewport: wide }}
  play={async ({ canvasElement }) => {
    const el = canvasElement as HTMLElement;
    await expect(el.querySelectorAll('[data-ladder-kind]').length).toBe(fx.pack.Pack!.Kinds!.length);
    await expect(el.querySelectorAll('[data-ladder] [data-enemy]').length).toBe(fx.pack.Pack!.Enemies!.length);
  }} />

<Story
  name="Not killed"
  args={{ result: fx.notKilled, viewport: wide }}
  play={async ({ canvasElement }) => {
    const el = canvasElement as HTMLElement;
    await expect(marker(el, 'ttk')).toBeNull();
    await expect(t(marker(el, 'cap'))).toBe(fx.notKilled.Status.CapSeconds);
  }} />

<Story
  name="Boss · 1400 px, readout as a strip"
  args={{ result: fx.boss, viewport: { width: 1400, height: 1000 } }}
  globals={{ viewport: { value: 'mid', isRotated: false } }}
  play={async ({ canvasElement }) => {
    await expect((canvasElement as HTMLElement).querySelector<HTMLElement>('[data-readout]')!.dataset.form).toBe('strip');
  }} />

<Story
  name="Boss · 1100 px, presets in a menu"
  args={{ result: fx.boss, viewport: { width: 1100, height: 1000 } }}
  play={async ({ canvasElement }) => {
    await expect(within(canvasElement as HTMLElement).getByRole('button', { name: 'Zoom' })).toBeVisible();
  }} />

<Story
  name="Boss · phone"
  args={{ result: fx.boss, viewport: { width: 390, height: 769 } }}
  globals={{ viewport: { value: 'phone', isRotated: false } }}
  play={async ({ canvasElement }) => {
    const el = canvasElement as HTMLElement;
    await expect(root(el).dataset.width).toBe('phone');
    await expect(el.querySelector<HTMLElement>('[data-tracks]')!.dataset.list).toBe('true');
  }} />

<Story
  name="Boss · short screen"
  args={{ result: fx.boss, viewport: { width: 1920, height: 700 } }}
  play={async ({ canvasElement }) => {
    const heads = [...(canvasElement as HTMLElement).querySelectorAll<HTMLElement>('[data-group-header]')];
    await expect(heads.filter((h) => h.getAttribute('aria-expanded') === 'true').map((h) => h.dataset.groupHeader)).toEqual(['pace']);
  }} />

<Story
  name="Boss · folded"
  args={{ result: fx.boss, viewport: wide }}
  play={async ({ canvasElement }) => {
    const el = canvasElement as HTMLElement;
    await userEvent.click(within(el).getByRole('button', { name: 'Fold' }));
    await expect(el.querySelector<HTMLElement>('[data-strip]')!.getAttribute('height')).toBe('48');
    await expect(t(el.querySelector<HTMLElement>('[data-strip] [data-marker="ttk"]'))).toBe(fx.boss.Median!.DeadSeconds);
    await userEvent.click(within(el).getByRole('button', { name: 'Unfold' }));
  }} />
