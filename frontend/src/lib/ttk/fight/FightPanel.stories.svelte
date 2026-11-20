<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';
  import { expect, userEvent, waitFor, within } from 'storybook/test';
  import type { result } from '$lib/types';
  import boss from '../../../../../ttk/result/testdata/boss.json';
  import twoHit from '../../../../../ttk/result/testdata/two-hit.json';
  import pack from '../../../../../ttk/result/testdata/pack.json';
  import notKilled from '../../../../../ttk/result/testdata/not-killed.json';
  import FightPanel from './FightPanel.svelte';

  const { Story } = defineMeta({ title: 'TTK/Fight panel', component: FightPanel, parameters: { layout: 'fullscreen' } });
  const vp = (value: 'target' | 'min' | 'phone') => ({ viewport: { value, isRotated: false } });

  const fx = {
    boss: boss as unknown as result.ResultPlain,
    twoHit: twoHit as unknown as result.ResultPlain,
    pack: pack as unknown as result.ResultPlain,
    notKilled: notKilled as unknown as result.ResultPlain
  };
  const ghost = {
    GhostEndSeconds: fx.boss.Median!.EndSeconds + 0.6,
    GhostPoolDamage: fx.boss.Median!.Overview.PoolMinDamage,
    Causes: fx.boss.Median!.Dead.Rows!.map((r) => ({ Cause: r.Cause, Seconds: r.Seconds * (r.Cause === 'immune' ? 0.8 : 1.1) }))
  } as unknown as result.SummaryPlain;

  const frame = () => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
  const box = (el: Element | null) => el!.getBoundingClientRect();
  const q = (el: HTMLElement, sel: string) => el.querySelector<HTMLElement>(sel);

  // a time is the same x on the plot, the tracks and the bars: the TTK marker, the end of the last track and the end of
  // the result's bar agree within a pixel
  const oneAxis = async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const el = canvasElement;
    await waitFor(() => expect(q(el, '[data-plot] [data-marker="ttk"] line')).not.toBeNull());
    const scale = within(q(el, '[data-account]')!).getByRole('group', { name: 'Scale' });
    await userEvent.click(within(scale).getByRole('button', { name: 'Shared scale' }));
    await frame();
    const marker = box(q(el, '[data-plot] [data-marker="ttk"] line'));
    const markerX = marker.x + marker.width / 2;
    const trackEnd = box(q(el, '[data-track="pace"] [data-pace-end]')).right;
    const end = box(q(el, '[data-bar-fill="end"]')).right;
    await expect(Math.abs(markerX - trackEnd), `marker ${markerX}, track ${trackEnd}`).toBeLessThanOrEqual(1);
    await expect(Math.abs(markerX - end), `marker ${markerX}, end bar ${end}`).toBeLessThanOrEqual(1);
    // on a phone a track's name is never cut
    if (innerWidth < 520)
      for (const n of el.querySelectorAll<HTMLElement>('[data-tracks] [data-track] .rl .name'))
        await expect(n.scrollWidth - n.clientWidth, n.textContent ?? '').toBeLessThanOrEqual(1);
    // the 100% label sits under the pool line it names
    const svg = box(q(el, '[data-plot] svg'));
    await expect(box(q(el, '[data-level-label="full"]')).top - svg.top).toBeGreaterThanOrEqual(18);
    // every cause row's bar area spans exactly the plot's width
    const plot = box(q(el, '[role="slider"][aria-label="Fight timeline cursor"]'));
    const rows = [...el.querySelectorAll('[data-bars] .bars-row .bar')].map((b) => box(b));
    await expect(rows.length).toBeGreaterThan(2);
    for (const r of rows) await expect(Math.max(Math.abs(r.left - plot.left), Math.abs(r.right - plot.right))).toBeLessThanOrEqual(1);
    // and the zoom strip's TTK flag
    const flag = box(q(el, '[data-overview] [data-flag="ttk"]'));
    await expect(Math.abs(markerX - flag.x)).toBeLessThanOrEqual(1);
    // a time inside the fight too: TTL on the plot, on the zoom strip and on the result's bar, and the phase boundary on
    // the plot and on the enemy track
    const ttl = box(q(el, '[data-plot] [data-marker="ttl"] line'));
    const ttlX = ttl.x + ttl.width / 2;
    await expect(Math.abs(ttlX - box(q(el, '[data-overview] [data-flag="ttl"]')).x)).toBeLessThanOrEqual(1);
    await expect(Math.abs(ttlX - box(q(el, '[data-lethal-mark]')).x)).toBeLessThanOrEqual(1);
    const phase = box(q(el, '[data-plot] [data-phase-boundary]'));
    const strip = box(q(el, '[data-track="enemy"] [data-phase-boundary]'));
    await expect(Math.abs(phase.x + phase.width / 2 - (strip.x + strip.width / 2))).toBeLessThanOrEqual(1);
  };

  // the plot's box keeps its size for every encounter and both of its views
  const plotBox = (el: HTMLElement) => {
    const b = box(q(el, '[role="slider"][aria-label="Fight timeline cursor"]'));
    return [Math.round(b.width), Math.round(b.height)];
  };
</script>

<script lang="ts">
  import FightHarness from './FightHarness.svelte';
</script>

<Story name="Boss · one axis at 1920" asChild globals={vp('target')} play={oneAxis}>
  <FightHarness result={fx.boss} baseline={ghost} />
</Story>

<Story name="Boss · one axis at 1280" asChild globals={vp('min')} play={oneAxis}>
  <FightHarness result={fx.boss} baseline={ghost} />
</Story>

<Story name="Boss · one axis on a phone" asChild globals={vp('phone')} play={oneAxis}>
  <FightHarness result={fx.boss} baseline={ghost} />
</Story>

<Story
  name="Boss · scrub, zoom and select"
  asChild
  globals={vp('target')}
  play={async ({ canvasElement }) => {
    const el = canvasElement as HTMLElement;
    const plot = q(el, '[role="slider"][aria-label="Fight timeline cursor"]')!;
    await waitFor(() => expect(q(el, '[data-readout]')).not.toBeNull());
    const b = box(plot);
    // hovering puts one cursor through the plot and every track, each with its own value
    await userEvent.pointer({ target: plot, coords: { clientX: b.x + b.width * 0.4, clientY: b.y + b.height / 2 } });
    await waitFor(() => expect(q(el, '[data-readout]')!.dataset.readout).toBe('cursor'));
    await expect(q(el, '[data-tip]')).not.toBeNull();
    const cursors = el.querySelectorAll('[data-tracks] [data-track-cursor]').length;
    await expect(cursors).toBe(el.querySelectorAll('[data-tracks] [data-track]:not([data-group="constant"])').length);
    await expect(Number(q(el, '[data-track="pace"] [data-track-value]')!.dataset.trackValue)).toBeGreaterThanOrEqual(0);
    // the wheel zooms the plot and every track about the pointer; a double click on the strip shows the whole fight
    plot.dispatchEvent(new WheelEvent('wheel', { deltaY: -100, clientX: b.x + b.width * 0.4, clientY: b.y + 20, bubbles: true, cancelable: true }));
    await waitFor(() => expect(Number(q(el, '[data-timeline]')!.dataset.viewEnd)).toBeLessThan(fx.boss.Median!.EndSeconds));
    await userEvent.dblClick(q(el, '[data-overview]')!);
    await waitFor(() => expect(Number(q(el, '[data-timeline]')!.dataset.viewStart)).toBe(0));
    // a drag selects a window, named on the Reset chip and summed in the inspector once the pointer leaves
    await userEvent.pointer([
      { keys: '[MouseLeft>]', target: plot, coords: { clientX: b.x + b.width * 0.2, clientY: b.y + 40 } },
      { target: plot, coords: { clientX: b.x + b.width * 0.5, clientY: b.y + 40 } },
      { keys: '[/MouseLeft]', target: plot, coords: { clientX: b.x + b.width * 0.5, clientY: b.y + 40 } }
    ]);
    await waitFor(() => expect(q(el, '[data-reset]')).not.toBeNull());
    await userEvent.unhover(plot);
    await waitFor(() => expect(q(el, '[data-readout]')!.dataset.readout).toBe('selection'));
    await userEvent.dblClick(plot);
    await waitFor(() => expect(q(el, '[data-reset]')).toBeNull());
  }}>
  <FightHarness result={fx.boss} baseline={ghost} />
</Story>

<Story
  name="Every encounter keeps the plot, in one box"
  asChild
  globals={vp('target')}
  play={async ({ canvasElement }) => {
    const el = canvasElement as HTMLElement;
    await waitFor(() => expect(q(el, '[data-timeline]')).not.toBeNull());
    const first = plotBox(el);
    for (const view of ['Hit ladder', 'Plot']) {
      await userEvent.click(within(el).getByRole('button', { name: view }));
      await expect(plotBox(el)).toEqual(first);
    }
  }}>
  <FightHarness result={fx.twoHit} />
</Story>

<Story name="Pack · plot and enemies" asChild globals={vp('target')}>
  <FightHarness result={fx.pack} />
</Story>

<Story name="Not killed" asChild globals={vp('target')}>
  <FightHarness result={fx.notKilled} />
</Story>

<Story name="Boss · colour by change" asChild globals={vp('min')}>
  <FightHarness result={fx.boss} baseline={ghost} />
</Story>
