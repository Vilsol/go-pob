// @vitest-environment jsdom

import { describe, expect, it } from 'vitest';
import { render } from '@testing-library/svelte';
import { GAME_PAGES, hasPage } from '$lib/shell/game_pages';
import { moreTabs, PHONE_PAGES, routeTabs } from '$lib/design/mobile/mobile';
import NavTabs from '$lib/design/NavTabs.svelte';
import { stepLabel } from '$lib/go/undo';
import { ENCOUNTERS_SOURCE } from './encounters';

describe('the TTK / TTL route', () => {
  it('is a page of PoE1 builds only', () => {
    expect(GAME_PAGES.ttk?.label).toBe('TTK / TTL');
    expect(hasPage('poe1', 'ttk')).toBe(true);
    expect(hasPage('poe2', 'ttk')).toBe(false);
  });

  it("carries its full names as the top bar tab's tooltip", () => {
    const { container } = render(NavTabs, { tabs: [{ label: 'TTK / TTL', title: GAME_PAGES.ttk.title, href: '/ttk' }], current: '/tree' });
    expect(container.querySelector('a[href="/ttk"]')?.getAttribute('title')).toBe('Time to kill / time to lethal');
  });

  it("joins the phone frame's More tabs", () => {
    const tab = routeTabs(moreTabs, '/b').find((t) => t.label === 'TTK / TTL');
    expect(tab?.href).toBe('/b/ttk');
    expect(PHONE_PAGES['TTK / TTL'].route).toBe('ttk');
  });

  it('names an encounter edit in the undo history', () => {
    expect(stepLabel(ENCOUNTERS_SOURCE)).toMatchObject({ action: 'Edited the encounters', page: 'TTK / TTL' });
  });
});
