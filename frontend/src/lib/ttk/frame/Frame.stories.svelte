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

  // every encounter kind, every tab, the setup drawer open and closed: no band moves or resizes, nothing is wider than
  // its band, and the document never scrolls sideways
  const play =
    (width: number, fixed: boolean) =>
    async ({ canvasElement }: { canvasElement: HTMLElement }) => {
      const root = canvasElement;
      await expect(innerWidth).toBe(width);
      await waitFor(() => expect(root.querySelector('[data-timeline]')).not.toBeNull());
      await frame();
      const first = measureBands(root);
      await expect(Object.keys(first.bands)).toEqual(['strip', 'headline', 'fight', 'detail']);
      const check = async (step: string) => {
        await frame();
        const now = measureBands(root);
        if (fixed) await expect(moved(first.bands, now.bands), step).toEqual([]);
        await expect(now.wide, step).toEqual([]);
        await expect(now.overflowX, step).toBe(0);
      };
      await check('first render');
      for (const kind of ['two-hit', 'pack', 'not-killed', 'stale', 'running', 'boss']) {
        await userEvent.click(root.querySelector<HTMLElement>(`[data-pick-kind="${kind}"]`)!);
        await waitFor(() => expect(root.querySelector('[data-ttk-page]')!.getAttribute('data-kind')).toBe(kind));
        await check(kind);
      }
      for (const tab of root.querySelectorAll<HTMLElement>('[data-frame-band="detail"] [role="tab"]')) {
        await userEvent.click(tab);
        await check(`tab ${tab.textContent}`);
      }
      await userEvent.click(root.querySelector<HTMLElement>('[data-card][aria-current="true"] [data-edit-encounter]')!);
      await waitFor(() => expect(root.querySelector('[data-drawer]')).not.toBeNull());
      await check('drawer open');
      if (fixed) {
        // docked, the drawer covers the inspector column and nothing else
        const col = root.querySelector('[data-inspector]')!.getBoundingClientRect();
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
