<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';
  import { expect, userEvent, waitFor } from 'storybook/test';
  import type { result } from '$lib/types';
  import boss from '../../../../../ttk/result/testdata/boss.json';
  import twoHit from '../../../../../ttk/result/testdata/two-hit.json';
  import pack from '../../../../../ttk/result/testdata/pack.json';
  import notKilled from '../../../../../ttk/result/testdata/not-killed.json';
  import Frame from './Frame.svelte';
  import { measureBands, moved } from './geometry';

  const { Story } = defineMeta({ title: 'TTK/Frame', component: Frame, parameters: { layout: 'fullscreen' } });
  const vp = (value: 'target' | 'min' | 'phone') => ({ viewport: { value, isRotated: false } });

  const frame = () => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
  // an encounter's panels lay out over a few frames (the plot takes its width first): its boxes once they stop changing
  const settled = async (root: HTMLElement) => {
    await document.fonts.ready;
    let last = JSON.stringify(measureBands(root).bands);
    for (let still = 0, i = 0; still < 3 && i < 60; i++) {
      await frame();
      const now = JSON.stringify(measureBands(root).bands);
      still = now === last ? still + 1 : 0;
      last = now;
    }
    return measureBands(root);
  };

  // every encounter kind, every tab, the setup drawer open and closed: the strip and the headline never move, resize or
  // hold more than they show; within one encounter nothing moves; the fight band takes its content's height and the
  // detail band follows it; nothing is wider than its band, and the document never scrolls sideways
  const play =
    (width: number, fixed: boolean) =>
    async ({ canvasElement }: { canvasElement: HTMLElement }) => {
      const root = canvasElement;
      await expect(innerWidth).toBe(width);
      await waitFor(() => expect(root.querySelector('[data-timeline]')).not.toBeNull());
      const first = await settled(root);
      await expect(Object.keys(first.bands)).toEqual(['strip', 'headline', 'fight', 'detail']);
      const gap = first.bands.detail.y - first.bands.fight.y - first.bands.fight.height;
      let mine = first.bands;
      const check = async (step: string) => {
        await frame();
        const now = measureBands(root);
        if (fixed) {
          await expect(moved({ strip: first.bands.strip, headline: first.bands.headline }, now.bands), step).toEqual([]);
          await expect(moved(mine, now.bands), step).toEqual([]);
          await expect(now.bands.detail.y - now.bands.fight.y - now.bands.fight.height, step).toBeCloseTo(gap, 0);
          await expect(now.tall.join(' | '), step).toBe('');
        }
        await expect(now.wide, step).toEqual([]);
        await expect(now.overflowX, step).toBe(0);
        await expect(now.axis, step).toEqual([]);
        await expect(now.cut, step).toEqual([]);
      };
      await check('first render');
      // inside one encounter: a hover, a zoom, a selection and the view switch move nothing
      if (fixed) {
        const plot = root.querySelector<HTMLElement>('[role="slider"][aria-label="Fight timeline cursor"]')!;
        const b = plot.getBoundingClientRect();
        const at = (f: number) => ({ clientX: b.x + b.width * f, clientY: b.y + 40 });
        await userEvent.pointer({ target: plot, coords: at(0.4) });
        await waitFor(() => expect(root.querySelector<HTMLElement>('[data-readout]')!.dataset.readout).toBe('cursor'));
        await check('hover');
        plot.dispatchEvent(new WheelEvent('wheel', { deltaY: -100, ...at(0.4), bubbles: true, cancelable: true }));
        await waitFor(() => expect(Number(root.querySelector<HTMLElement>('[data-timeline]')!.dataset.viewStart)).toBeGreaterThan(0));
        await check('zoom');
        await userEvent.dblClick(root.querySelector<HTMLElement>('[data-overview]')!);
        await userEvent.pointer([
          { keys: '[MouseLeft>]', target: plot, coords: at(0.2) },
          { target: plot, coords: at(0.5) },
          { keys: '[/MouseLeft]', target: plot, coords: at(0.5) }
        ]);
        await waitFor(() => expect(root.querySelector('[data-reset]')).not.toBeNull());
        await userEvent.unhover(plot);
        await check('selection');
        await userEvent.dblClick(plot);
        await waitFor(() => expect(root.querySelector('[data-reset]')).toBeNull());
        await check('selection cleared');
      }
      let switched = 0;
      for (const kind of ['two-hit', 'pack', 'not-killed', 'stale', 'running', 'queued', 'unsaved', 'boss']) {
        await userEvent.click(root.querySelector<HTMLElement>(`[data-pick-kind="${kind}"]`)!);
        await waitFor(() => expect(root.querySelector('[data-ttk-page]')!.getAttribute('data-kind')).toBe(kind));
        mine = (await settled(root)).bands;
        await check(kind);
        for (const view of root.querySelectorAll<HTMLElement>('[data-fight-panel] [role="group"] button[aria-pressed="false"]')) {
          if (!['Hit ladder', 'Enemies'].includes(view.textContent?.trim() ?? '')) continue;
          await userEvent.click(view);
          switched++;
          await check(`${kind}: ${view.textContent}`);
        }
      }
      await expect(switched, 'a second view of the plot').toBeGreaterThan(0);
      for (const tab of root.querySelectorAll<HTMLElement>('[data-frame-band="detail"] [role="tab"]')) {
        await userEvent.click(tab);
        await check(`tab ${tab.textContent}`);
        // the Compare table: one line per encounter
        if (fixed && tab.textContent?.startsWith('Compare')) {
          const rows = [...root.querySelectorAll<HTMLElement>('[data-frame-band="detail"] [data-row]')].map((x) => x.getBoundingClientRect().height);
          await expect(rows.length).toBeGreaterThan(3);
          await expect(Math.max(...rows), 'Compare row height').toBeLessThanOrEqual(40);
        }
      }
      await userEvent.click(root.querySelector<HTMLElement>('[data-card][aria-current="true"] [data-edit-encounter]')!);
      await waitFor(() => expect(root.querySelector('[data-drawer]')).not.toBeNull());
      await check('drawer open');
      if (fixed) {
        // docked, the drawer covers the inspector's visible column and nothing else
        const col = root.querySelector('[data-inspector-scroll]')!.getBoundingClientRect();
        const d = root.querySelector('[data-drawer]')!.getBoundingClientRect();
        const off = [d.x - col.x, d.y - col.y, d.width - col.width, d.height - col.height].filter((v) => Math.abs(v) > 1);
        await expect(off).toEqual([]);
      }
      await userEvent.keyboard('{Escape}');
      await waitFor(() => expect(root.querySelector('[data-drawer]')).toBeNull());
      await check('drawer closed');
    };
</script>

<script lang="ts">
  import FrameHarness from './FrameHarness.svelte';

  const results = {
    boss: boss as unknown as result.ResultPlain,
    'two-hit': twoHit as unknown as result.ResultPlain,
    pack: pack as unknown as result.ResultPlain,
    'not-killed': notKilled as unknown as result.ResultPlain
  };
</script>

<Story name="Every kind at 1920" asChild globals={vp('target')} play={play(1920, true)}>
  <FrameHarness {results} />
</Story>

<Story name="Every kind at 1280" asChild globals={vp('min')} play={play(1280, true)}>
  <FrameHarness {results} />
</Story>

<Story name="Every kind on a phone" asChild globals={vp('phone')} play={play(390, false)}>
  <FrameHarness {results} />
</Story>
