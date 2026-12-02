import { test, expect, type Locator, type Page } from '@playwright/test';

import { App } from './support/app';
import { buildXml } from './support/builds';
import * as go from './support/go_model';

// waits on the real engine, sized for a loaded CI runner rather than this machine: a run landing, and any other worker
// answer (a card's write, a window's trace), which queues behind the runs in flight
const RUN = 300_000;
const WORKER = 120_000;

const BUILD = '0280-elementalist-fireball';
const PICKS = ['Tier 16 map boss', 'Tier 16 rare', 'Tier 16 pack'];

const rowOf = (shell: Locator, key: string) => shell.locator(`[data-card="${key}"]`);

const addPick = async (shell: Locator, pick: string) => {
  await shell.locator(`[data-quick-pick="${pick}"]`).click();
  await expect(rowOf(shell, pick)).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
};

const select = async (shell: Locator, pick: string) => {
  await shell.locator(`[data-card="${pick}"] [data-select]`).click();
  await expect(shell.locator('section[data-headline]')).not.toHaveAttribute('data-headline', 'none');
};

const openPage = async (page: Page) => {
  const app = await App.open(page, BUILD);
  await page.goto(`/?import=${encodeURIComponent(await go.encode(buildXml(BUILD)))}`);
  await expect(page).toHaveURL(/\/tree$/, { timeout: WORKER });
  await page.getByRole('navigation', { name: 'Build pages' }).getByRole('link', { name: 'TTK / TTL' }).click();
  const shell = page.locator('[data-ttk-page]');
  await expect(shell).toBeVisible({ timeout: WORKER });
  return { app, shell };
};

const centre = (b: { x: number; width: number }) => b.x + b.width / 2;

// a time is one x on the plot, the tracks and the cause rows: the TTK marker, the end of the pace track and the end of
// the result's bar agree within a pixel, measured on the page's own boxes
const oneAxis = async (shell: Locator, width: number) => {
  const account = shell.locator('[data-account]');
  await account.getByRole('group', { name: 'Scale' }).getByRole('button', { name: 'Shared scale' }).click();
  await expect(account).toHaveAttribute('data-scale', 'shared');
  const marker = centre((await shell.locator('[data-plot] [data-marker="ttk"] line').boundingBox())!);
  const track = await shell.locator('[data-track="pace"] [data-pace-end]').boundingBox();
  const end = (await shell.locator('[data-bar-fill="end"]').boundingBox())!;
  const ttl = centre((await shell.locator('[data-plot] [data-marker="ttl"] line').boundingBox())!);
  const lethal = (await shell.locator('[data-lethal-mark]').boundingBox())!;
  console.log(
    `${width} px: TTK marker ${marker.toFixed(1)}, pace track end ${(track!.x + track!.width).toFixed(1)}, end bar ${(end.x + end.width).toFixed(1)}`
  );
  expect(Math.abs(marker - (track!.x + track!.width))).toBeLessThanOrEqual(1);
  expect(Math.abs(marker - (end.x + end.width))).toBeLessThanOrEqual(1);
  expect(Math.abs(ttl - centre(lethal))).toBeLessThanOrEqual(1);
  // every cause row's bar area spans exactly the plot's width
  const plot = (await shell.getByRole('slider', { name: 'Fight timeline cursor' }).boundingBox())!;
  const rows = await shell.locator('[data-bars] .bars-row .bar').evaluateAll((els) => els.map((e) => e.getBoundingClientRect()).map((r) => [r.left, r.right]));
  expect(rows.length).toBeGreaterThan(1);
  for (const [left, right] of rows) expect(Math.max(Math.abs(left - plot.x), Math.abs(right - plot.x - plot.width))).toBeLessThanOrEqual(1);
};

test('the fight panel: one time axis, one cursor, a selection with its totals, and one plot box for every encounter', async ({ page }) => {
  test.setTimeout(20 * 60_000);
  await page.setViewportSize({ width: 1920, height: 1080 });
  const { app, shell } = await openPage(page);
  for (const pick of PICKS) await addPick(shell, pick);

  for (const width of [1920, 1280, 390]) {
    await page.setViewportSize({ width, height: width >= 1100 ? 1000 : 844 });
    const s = page.locator('[data-ttk-page]');
    await expect(s).toBeVisible({ timeout: WORKER });
    await select(s, 'Tier 16 map boss');
    await oneAxis(s, width);

    // the plot's box is the same size for every encounter and both of its views
    const plot = s.getByRole('slider', { name: 'Fight timeline cursor' });
    const box = async () => {
      const b = (await plot.boundingBox())!;
      return [Math.round(b.width), Math.round(b.height)];
    };
    const first = await box();
    for (const pick of ['Tier 16 rare', 'Tier 16 pack']) {
      await select(s, pick);
      expect(await box(), pick).toEqual(first);
      const views = s.getByRole('group', { name: "What the plot's box shows" });
      if (await views.count()) {
        await views.getByRole('button').nth(1).click();
        await expect(s.locator('[data-plot-alt]')).toBeVisible();
        expect(await box(), `${pick}, second view`).toEqual(first);
        await views.getByRole('button', { name: 'Plot' }).click();
      }
    }
    await select(s, 'Tier 16 map boss');
  }

  // the page scrolls, not the fight band: scrolled into the band, the inspector stays at the top of the scrolled area
  // and is never taller than it
  await page.setViewportSize({ width: 1920, height: 600 });
  // leaving the phone width remounts the page in the desktop frame: until it has, the main element found is the phone's,
  // on its way out, and its padding reads as nothing
  const mainEl = page.locator('main.page-main', { has: page.locator('[data-frame-band="fight"]') });
  await expect(mainEl.locator('[data-inspector-scroll]')).toBeVisible({ timeout: WORKER });
  const padding = await mainEl.evaluate((m) => parseFloat(getComputedStyle(m).paddingTop));
  expect(padding).toBeGreaterThanOrEqual(0);
  await mainEl.evaluate((m) => {
    const band = m.querySelector('[data-frame-band="fight"]')!;
    m.scrollTop += band.getBoundingClientRect().top - m.getBoundingClientRect().top + 100;
  });
  const main = (await mainEl.boundingBox())!;
  const inspector = (await shell.locator('[data-inspector-scroll]').boundingBox())!;
  const band = (await shell.locator('[data-frame-band="fight"]').boundingBox())!;
  expect(band.y, 'the band starts above the scrolled area').toBeLessThan(main.y);
  expect(band.y + band.height, 'the band reaches past the inspector').toBeGreaterThan(main.y + main.height);
  expect(inspector.height).toBeLessThanOrEqual(main.height - 2 * padding + 1);
  expect(Math.abs(inspector.y - main.y - padding), 'inspector top at the scrolled area').toBeLessThanOrEqual(1);
  await mainEl.evaluate((m) => (m.scrollTop = 0));
  await page.setViewportSize({ width: 1920, height: 1080 });

  // hovering scrubs one cursor through the plot and every track, and the inspector reads the state there
  const plot = shell.getByRole('slider', { name: 'Fight timeline cursor' });
  const b = (await plot.boundingBox())!;
  await page.mouse.move(b.x + b.width * 0.5, b.y + b.height / 2);
  await expect(shell.locator('[data-inspector] section[data-readout]')).toHaveAttribute('data-readout', 'cursor');
  const cursors = shell.locator('[data-tracks] [data-track-cursor]');
  await expect(cursors).toHaveCount(await shell.locator('[data-tracks] [data-track]:not([data-group="constant"])').count());
  const x = centre((await shell.locator('[data-plot] [data-cursor]').boundingBox())!);
  for (const c of await cursors.all()) expect(Math.abs(centre((await c.boundingBox())!) - x)).toBeLessThanOrEqual(1);

  // a drag selects a window: the worker answers it, the Reset chip names it and the inspector sums it
  await page.mouse.move(b.x + b.width * 0.3, b.y + 40);
  await page.mouse.down();
  await page.mouse.move(b.x + b.width * 0.6, b.y + 40, { steps: 5 });
  await page.mouse.up();
  await expect(shell.locator('[data-reset]')).toBeVisible();
  await page.mouse.move(b.x, b.y - 150);
  const readout = shell.locator('[data-inspector] section[data-readout]');
  await expect(readout).toHaveAttribute('data-readout', 'selection');
  await expect(readout.locator('[data-item="hits"]')).toHaveAttribute('data-value', /^\d+$/, { timeout: WORKER });
  await expect(shell.locator('[data-account]')).toHaveAttribute('data-basis', 'window', { timeout: WORKER });
  await plot.dblclick();
  await expect(shell.locator('[data-reset]')).toHaveCount(0);
  await page.mouse.move(b.x, b.y - 150);
  await expect(readout).toHaveAttribute('data-readout', 'totals');
  app.assertNoErrors();
});
