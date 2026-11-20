import { test, expect, type Page } from '@playwright/test';

import { App } from './support/app';
import { buildXml } from './support/builds';
import * as go from './support/go_model';

// waits on the real engine, sized for a loaded CI runner rather than this machine: a run landing, and any other worker
// answer (a card's write, a window's trace), which queues behind the runs in flight
const RUN = 300_000;
const WORKER = 120_000;

const BUILD = '0280-elementalist-fireball';

const openPage = async (page: Page) => {
  const app = await App.open(page, BUILD);
  await page.goto(`/?import=${encodeURIComponent(await go.encode(buildXml(BUILD)))}`);
  await expect(page).toHaveURL(/\/tree$/, { timeout: WORKER });
  await page.getByRole('navigation', { name: 'Build pages' }).getByRole('link', { name: 'TTK / TTL' }).click();
  const shell = page.locator('[data-ttk-page]');
  await expect(shell).toBeVisible({ timeout: WORKER });
  return { app, shell };
};

// the strip: the quick picks never hide, it never shows a scroll bar and keeps its height; the headline is one row of six
test('the encounter strip keeps its quick picks while another encounter is selected, with no scroll bar and a fixed height', async ({ page }) => {
  test.setTimeout(12 * 60_000);
  await page.setViewportSize({ width: 1920, height: 1080 });
  const { app, shell } = await openPage(page);
  const strip = shell.locator('[data-frame-band="strip"]');
  const picks = shell.locator('[data-quick-pick]');
  const box = async () => (await strip.boundingBox())!;
  const before = await box();
  expect(before.height).toBe(72);

  await shell.locator('[data-quick-pick="Tier 16 map boss"]').click();
  const boss = shell.locator('[data-card="Tier 16 map boss"]');
  await expect(boss).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
  await boss.locator('[data-select]').click();
  await expect(boss).toHaveAttribute('aria-current', 'true');
  await expect(picks).toHaveCount(7);

  // a pick while the boss is selected: the new card arrives, the picks are all still there and visible
  await shell.locator('[data-quick-pick="Tier 16 rare"]').click();
  const rare = shell.locator('[data-card="Tier 16 rare"]');
  await expect(rare).toHaveCount(1, { timeout: WORKER });
  await expect(picks).toHaveCount(7);
  for (const p of await picks.all()) await expect(p).toBeVisible();
  await expect(shell.locator('[data-copy-from-set]')).toBeVisible();
  await expect(shell.locator('[data-run-all]')).toBeVisible();
  await expect(rare).toHaveAttribute('data-state', 'fresh', { timeout: RUN });

  // no scroll bar either way, and the same box as before
  const bars = await strip.evaluate((el) => ({ x: el.offsetHeight - el.clientHeight, y: el.offsetWidth - el.clientWidth }));
  expect(bars).toEqual({ x: 0, y: 0 });
  const after = await box();
  expect([after.y, after.height]).toEqual([before.y, before.height]);
  // every card in one row, inside the strip
  const cards = await shell.locator('[data-card]').evaluateAll((els) => els.map((e) => e.getBoundingClientRect()).map((r) => [r.top, r.bottom]));
  for (const [top, bottom] of cards) {
    expect(top).toBeGreaterThanOrEqual(after.y - 0.5);
    expect(bottom).toBeLessThanOrEqual(after.y + after.height + 0.5);
  }

  // the headline: six figures side by side in one row
  const slots = await shell.locator('section[data-headline] > [data-slot]').evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().top)));
  expect(slots).toHaveLength(6);
  expect(new Set(slots).size).toBe(1);

  // the pencil opens the setup drawer in the inspector's column, Done gives the column back
  await rare.locator('[data-edit-encounter]').click();
  const drawer = shell.locator('[data-drawer]');
  await expect(drawer).toBeVisible();
  const col = (await shell.locator('[data-inspector]').boundingBox())!;
  const d = (await drawer.boundingBox())!;
  expect(Math.abs(d.x - col.x)).toBeLessThanOrEqual(1);
  expect(Math.abs(d.width - col.width)).toBeLessThanOrEqual(1);
  await expect(rare).toHaveAttribute('aria-current', 'true');
  // it covers the inspector's blocks while open, and gives them back on Done
  const blocks = shell.locator('[data-inspector-blocks]');
  const covered = await page.evaluate(() => {
    const b = document.querySelector('[data-inspector-blocks]')!.getBoundingClientRect();
    return document.elementFromPoint(b.x + b.width / 2, b.y + 20)?.closest('[data-drawer]') !== null;
  });
  expect(covered).toBe(true);
  await drawer.locator('[data-done]').click();
  await expect(drawer).toHaveCount(0);
  await expect(blocks).toBeVisible();

  // Compare holds the full board with every encounter
  await shell.getByRole('tab', { name: /^Compare/ }).click();
  await expect(shell.locator('[data-board] [data-row]')).toHaveCount(2);
  app.assertNoErrors();
});
