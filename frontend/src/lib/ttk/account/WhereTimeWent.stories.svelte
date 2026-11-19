<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';
  import { expect, fn, userEvent, within } from 'storybook/test';
  import type { result } from '$lib/types';
  import WhereTimeWent from './WhereTimeWent.svelte';
  import { RESULTS } from './fixtures';

  const { Story } = defineMeta({
    title: 'TTK/Where the time went',
    component: WhereTimeWent,
    parameters: { layout: 'padded' },
    globals: { viewport: { value: 'target', isRotated: false } },
    args: { onhover: fn(), onzoom: fn(), onhold: fn(), onselectline: fn(), onclearbrush: fn() }
  });

  const onhover = fn();
  const onzoom = fn();

  const vp = (value: 'min' | 'target' | 'phone') => ({ viewport: { value, isRotated: false } });

  const boss = RESULTS.boss;
  const baseline = { Causes: boss.Averaged!.Dead.Rows!.map((r) => ({ Cause: r.Cause, Seconds: r.Seconds * (r.Cause === 'immune' ? 1.4 : 1.1) })) };

  const four = RESULTS.fourMinute;
  const bucket = four.Averaged!.Buckets![1];
  const brushed = {
    StartSeconds: bucket.StartSeconds,
    EndSeconds: bucket.EndSeconds,
    Account: {
      ...four.Averaged!.Dead,
      Basis: 'window',
      StartSeconds: bucket.StartSeconds,
      EndSeconds: bucket.EndSeconds,
      Rows: four.Averaged!.Dead.Rows!.map((r) => ({ ...r, Seconds: r.BucketSeconds![1], BucketSeconds: undefined, Spans: undefined }))
    }
  } as unknown as result.WindowPlain;

  const box = (el: Element) => el.getBoundingClientRect();
  const parts = (el: HTMLElement) => {
    const c = within(el);
    return { c, bars: el.querySelector<HTMLElement>('[data-bars]')!, panel: el.querySelector<HTMLElement>('[data-cause-panel]')! };
  };
</script>

<Story
  name="Boss · median fight · target"
  args={{ result: boss, baseline: baseline as unknown as result.SummaryPlain, onhover, onzoom }}
  globals={vp('target')}
  play={async ({ canvasElement }) => {
    const { c, bars, panel } = parts(canvasElement as HTMLElement);
    await expect(c.getByRole('heading', { name: /Where the 8.25 s went/ })).toBeVisible();
    await expect(box(panel).left).toBeGreaterThanOrEqual(box(bars).right - 1);
    await userEvent.hover(bars.querySelector<HTMLElement>('[data-cause="stacks"]')!);
    await expect(onhover).toHaveBeenCalledWith('stacks', expect.any(Array));
    await userEvent.click(bars.querySelector<HTMLElement>('[data-cause="immune"]')!);
    await expect(onzoom).toHaveBeenCalledWith('immune', expect.any(Array));
    await expect((canvasElement as HTMLElement).querySelector('[data-cause-panel="immune"]')).not.toBeNull();
  }} />

<Story
  name="Boss · averaged fight · narrow"
  args={{ result: boss, fight: boss.Averaged }}
  globals={vp('min')}
  play={async ({ canvasElement }) => {
    const { bars, panel } = parts(canvasElement as HTMLElement);
    await expect(box(panel).top).toBeGreaterThanOrEqual(box(bars).bottom - 1);
  }} />

<Story
  name="Boss · phone"
  args={{ result: boss, fight: boss.Averaged }}
  globals={vp('phone')}
  play={async ({ canvasElement }) => {
    const row = (canvasElement as HTMLElement).querySelector<HTMLElement>('[data-bar][data-cause="stacks"]')!;
    const [name, track, , lever] = [...row.children] as HTMLElement[];
    await expect(box(track).top).toBeGreaterThanOrEqual(box(name).bottom - 1);
    await expect(box(lever).top).toBeGreaterThanOrEqual(box(track).bottom - 1);
    await expect(box(track).width).toBeGreaterThan(box(row).width * 0.8);
  }} />

<Story name="Boss · explain TTL" args={{ result: boss, fight: boss.Averaged, explain: 'lethal' }} />

<Story name="Two hits · one sentence" args={{ result: RESULTS.twoHit }} />

<Story name="Four minutes" args={{ result: RESULTS.fourMinute }} />

<Story
  name="Four minutes · brushed window"
  args={{ result: four, fight: four.Averaged, brushed }}
  play={async ({ canvasElement }) => {
    await expect(within(canvasElement as HTMLElement).getByText(/on their own scale/)).toBeVisible();
  }} />

<Story name="Ranged" args={{ result: RESULTS.ranged, fight: RESULTS.ranged.Averaged }} />

<Story
  name="Pack · zoom to gap"
  args={{ result: RESULTS.pack, fight: RESULTS.pack.Averaged }}
  play={async ({ canvasElement }) => {
    await expect((canvasElement as HTMLElement).querySelector<HTMLElement>('[data-account]')!.dataset.scale).toBe('gap');
  }} />

<Story name="Not killed" args={{ result: RESULTS.notKilled }} />

<Story name="Map index" args={{ result: RESULTS.map, selectedLine: 'boss' }} />
