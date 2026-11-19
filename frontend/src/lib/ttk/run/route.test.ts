import { describe, expect, it } from 'vitest';
import { GAME_PAGES, hasPage } from '$lib/shell/game_pages';

describe('the TTK / TTL route', () => {
  it('is a page of PoE1 builds only', () => {
    expect(GAME_PAGES.ttk?.label).toBe('TTK / TTL');
    expect(hasPage('poe1', 'ttk')).toBe(true);
    expect(hasPage('poe2', 'ttk')).toBe(false);
  });
});
