// @vitest-environment jsdom

import { afterEach, describe, expect, it } from 'vitest';
import { cleanup, render } from '@testing-library/svelte';
import { readFile } from 'node:fs/promises';
import type { result } from '$lib/types';
import Headline from '../headline/Headline.svelte';
import Timeline from '../timeline/Timeline.svelte';
import { fixtureRow } from '../board/fixtures';

globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};
afterEach(cleanup);

const text = (el: Element | null | undefined) => el?.textContent?.replace(/\s+/g, ' ').trim();

// the headline counts the main skill's hits to kill in the averaged fight; the inspector counts every hit of every skill
// in the fight shown. A pack's skill hits several enemies per use, so the two differ, and each label says which it is.
describe('the two hit counts', () => {
  it('a pack: the headline and the inspector say which hits they count', async () => {
    const r = JSON.parse(await readFile(`${import.meta.dirname}/../../../../../ttk/result/testdata/pack.json`, 'utf8')) as result.ResultPlain;
    const row = fixtureRow('pack');
    expect(row.result!.Hits.ExpectedHits).toBe(r.Hits.ExpectedHits);
    const shown = r.Median!;
    expect(shown.Overview.HitCount).not.toBe(r.Hits.ExpectedHits);

    const head = render(Headline, { props: { row } }).container.querySelector<HTMLElement>('[data-slot="hits"]')!;
    expect(Number(head.dataset.value)).toBe(r.Hits.ExpectedHits);
    expect(text(head.querySelector('.stat-label'))).toBe('Hits to kill');

    const tl = render(Timeline, { props: { result: r, viewport: { width: 1920, height: 1080 } } }).container;
    const item = tl.querySelector<HTMLElement>('[data-readout] [data-item="hits"]')!;
    expect(Number(item.dataset.value)).toBe(shown.Overview.HitCount);
    expect(text(item.querySelector('dt'))).toBe('Hits · all skills');
  });
});
