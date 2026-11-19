import { test, expect, type Locator, type Page } from '@playwright/test';

import { App } from './support/app';
import { buildXml } from './support/builds';
import * as go from './support/go_model';

const BUILD = '0280-elementalist-fireball';

const openPage = async (page: Page) => {
  const xml = buildXml(BUILD);
  const app = await App.open(page, BUILD);
  await page.goto(`/?import=${encodeURIComponent(await go.encode(xml))}`);
  await expect(page).toHaveURL(/\/tree$/, { timeout: 60_000 });
  const tab = page.getByRole('navigation', { name: 'Build pages' }).getByRole('link', { name: 'TTK / TTL' });
  await expect(tab).toHaveAttribute('title', 'Time to kill / time to lethal');
  await tab.click();
  await expect(page).toHaveURL(/\/ttk$/);
  const shell = page.locator('[data-ttk-page]');
  await expect(shell).toBeVisible({ timeout: 30_000 });
  return { app, shell };
};

const num = async (l: Locator, attr: string) => Number(await l.getAttribute(attr));
const near = (a: number, b: number) => expect(Math.abs(a - b)).toBeLessThanOrEqual(1e-9 * Math.max(1, Math.abs(a), Math.abs(b)));

test('the TTK / TTL page opens from the top bar with the empty state, runs the Config enemy and writes nothing', { tag: '@smoke' }, async ({ page }) => {
  const { app, shell } = await openPage(page);
  await expect(shell.locator('[data-empty]')).toContainText('time to kill');
  await expect(shell.locator('[data-quick-pick]')).toHaveCount(5);
  const row = shell.locator('[data-row]');
  await expect(row).toHaveCount(1, { timeout: 60_000 });
  await expect(row).toHaveAttribute('data-saved', 'false');
  // the Config page's enemy runs in the page's own worker through the real engine
  await expect(row).toHaveAttribute('data-state', 'fresh', { timeout: 120_000 });
  const ttk = await num(row.locator('[data-col="ttk"]'), 'data-ttk');
  expect(ttk).toBeGreaterThan(0);
  near(await num(shell.locator('section[data-headline]'), 'data-ttk'), ttk);

  expect(await go.decode(await app.exportCode()), 'opening the page writes no encounter').not.toContain('gopobEncounters');
  app.assertNoErrors();
});

test('a quick-pick encounter runs to a real result that every panel agrees on', async ({ page }) => {
  const { app, shell } = await openPage(page);
  await shell.locator('[data-quick-pick="Tier 16 map boss"]').click();

  // one saved encounter folds the board to a chip
  const chip = shell.locator('[data-chip="Tier 16 map boss"]');
  await expect(chip).toHaveAttribute('data-state', 'fresh', { timeout: 120_000 });
  const headline = shell.locator('section[data-headline]');
  await expect(headline).not.toHaveAttribute('data-headline', 'none');
  const ttk = await num(headline, 'data-ttk');
  expect(ttk).toBeGreaterThan(0);
  near(await num(chip, 'data-ttk'), ttk);

  // the timeline shows the median sampled fight once the sampled phase has landed; its TTK marker and the bars agree
  const timeline = shell.locator('[data-timeline]');
  await expect(timeline).toBeVisible();
  const end = shell.locator('[data-bar="end"]');
  const exact = shell.locator('[data-exact-sentence]');
  // a map boss takes this build many hits: the plot, not the hit ladder
  await expect(timeline).toHaveAttribute('data-timeline', 'plot');
  await expect(exact).toHaveCount(0);
  await expect(timeline).toHaveAttribute('data-fight', 'sampled');
  const marker = timeline.locator('[data-plot] [data-marker="ttk"]');
  const shown = await num(marker, 'data-t');
  near(await num(end, 'data-seconds'), shown);
  const bars = shell.locator('[data-bars] [data-bar]:not([data-bar="end"])');
  const seconds = await bars.evaluateAll((els) => els.map((e) => Number((e as HTMLElement).dataset.seconds ?? 0)));
  expect(Math.abs(seconds.reduce((a, b) => a + b, 0) - shown)).toBeLessThan(1e-6 * shown);

  // the averaged fight is the headline's: switched to it, the marker sits at the headline's TTK
  await timeline.getByRole('group', { name: 'Which fight is shown' }).getByRole('button', { name: 'Averaged' }).click();
  await expect(timeline).toHaveAttribute('data-fight', 'averaged');
  near(await num(timeline.locator('[data-plot] [data-marker="ttk"]'), 'data-t'), ttk);

  expect(await go.decode(await app.exportCode())).toContain('gopobEncounters');
  app.assertNoErrors();
});
