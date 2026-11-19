import { test, expect, type Locator, type Page } from '@playwright/test';

import { App } from './support/app';
import { buildXml } from './support/builds';
import * as go from './support/go_model';
import { PHONE, openMore, openPhoneBuild } from './support/phone';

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
  await expect(shell.locator('[data-quick-pick]')).toHaveCount(7);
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

// the bars share the timeline's seconds: the last bar ends under the TTK marker, measured on the page's own boxes
const lastBarUnderMarker = async (shell: Locator, width: number) => {
  await shell.locator('[data-quick-pick="Tier 16 map boss"]').click();
  await expect(shell.locator('[data-chip="Tier 16 map boss"]')).toHaveAttribute('data-state', 'fresh', { timeout: 120_000 });
  const timeline = shell.locator('[data-timeline]');
  await expect(timeline).toHaveAttribute('data-fight', 'sampled');
  // "Zoom to gap" is the default when the gap is small; the shared scale is the one that lines up
  const account = shell.locator('[data-account]');
  await account.getByRole('group', { name: 'Scale' }).getByRole('button', { name: 'Shared scale' }).click();
  await expect(account).toHaveAttribute('data-scale', 'shared');
  const marker = timeline.locator('[data-plot] [data-marker="ttk"] line');
  const fill = shell.locator('[data-bar-fill="end"]');
  await expect(fill).toBeVisible();
  const m = (await marker.boundingBox())!;
  const f = (await fill.boundingBox())!;
  const markerX = m.x + m.width / 2;
  const barEnd = f.x + f.width;
  console.log(`width ${width}: TTK marker at ${markerX.toFixed(1)} px, last bar ends at ${barEnd.toFixed(1)} px`);
  expect(Math.abs(markerX - barEnd)).toBeLessThanOrEqual(1.5);

  // section 7.12 at this width, on the page's own boxes: the readout beside the plot from 1500 px, under it below; the
  // cause panel under the bars that line up with the plot; the board's spread column only from 1200 px
  const plot = (await timeline.locator('[data-plot]').boundingBox())!;
  const readout = timeline.locator('aside[data-readout]');
  if (width >= 1500) expect((await readout.boundingBox())!.x).toBeGreaterThanOrEqual(plot.x + plot.width);
  else if (width >= 640) expect((await readout.boundingBox())!.y).toBeGreaterThanOrEqual(plot.y + plot.height);
  else await expect(readout).toHaveCount(0);
  if (width >= 640) {
    const bars = (await shell.locator('[data-bars]').boundingBox())!;
    const cause = (await shell.locator('[data-cause-panel], [data-largest]').first().boundingBox())!;
    expect(cause.y).toBeGreaterThanOrEqual(bars.y + bars.height - 1);
  }
  const board = shell.locator('[data-board]');
  if ((await board.getAttribute('data-folded')) === 'true') await board.locator('[data-fold]').click();
  const spread = board.locator('[data-head="spread"]');
  if (width >= 1200) await expect(spread).toBeVisible();
  else await expect(spread).toBeHidden();
};

for (const width of [1920, 1280]) {
  test(`the last bar ends under the TTK marker at ${width} px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 1000 });
    const { app, shell } = await openPage(page);
    await lastBarUnderMarker(shell, width);
    app.assertNoErrors();
  });
}

test.describe('on a phone', () => {
  test.use(PHONE);
  test('the last bar ends under the TTK marker at 390 px', async ({ page }) => {
    const { app } = await openPhoneBuild(page);
    await (await openMore(page)).getByRole('link', { name: 'TTK / TTL' }).click();
    const shell = page.locator('[data-ttk-page]');
    await expect(shell).toBeVisible({ timeout: 30_000 });
    await lastBarUnderMarker(shell, PHONE.viewport.width);
    app.assertNoErrors();
  });
});

// a quick pick from the empty board, else from the "Add encounter" list of the unfolded board; it waits for the row
const addPick = async (shell: Locator, pick: string) => {
  const board = shell.locator('[data-board]');
  if (await shell.locator('[data-empty]').count()) await shell.locator(`[data-quick-pick="${pick}"]`).click();
  else {
    if ((await board.getAttribute('data-folded')) === 'true') await board.locator('[data-fold]').click();
    await shell.locator('[data-add]').selectOption(pick);
  }
  await expect(shell.locator(`[data-row="${pick}"], [data-chip="${pick}"]`)).toHaveCount(1, { timeout: 30_000 });
};

const rowOf = (shell: Locator, key: string) => shell.locator(`[data-row="${key}"], [data-chip="${key}"]`);

test('a build edit on another page makes the row stale, kept with its numbers, and a run makes it fresh again', async ({ page }) => {
  const { app, shell } = await openPage(page);
  await addPick(shell, 'Tier 16 rare');
  await addPick(shell, 'Tier 16 map boss');
  // the selected row runs on arrival whatever auto-run says; the other one waits for "Run all"
  const row = rowOf(shell, 'Tier 16 map boss');
  await expect(row).toHaveAttribute('data-state', 'fresh', { timeout: 120_000 });
  await shell.locator('input[data-auto-run]').uncheck();
  const before = await num(row.locator('[data-col="ttk"]'), 'data-ttk');

  await app.goTo('Config');
  await page.getByRole('checkbox', { name: 'Show options that don’t affect this build' }).check();
  await page.locator('[data-var="buffArcaneSurge"]').last().getByRole('checkbox').click();
  await app.goTo('TTK / TTL');
  const back = page.locator('[data-ttk-page]');
  const again = rowOf(back, 'Tier 16 map boss');
  await expect(again).toHaveAttribute('data-state', 'stale', { timeout: 30_000 });
  await expect(again).toHaveAttribute('data-dimmed', 'true');
  expect(await num(again.locator('[data-col="ttk"]'), 'data-ttk')).toBe(before);
  await back.locator('[data-run-all]').click();
  await expect(again).toHaveAttribute('data-state', 'fresh', { timeout: 120_000 });
  await expect(again).toHaveAttribute('data-dimmed', 'false');
  app.assertNoErrors();
});

test('a pack: kills per second on the board and in the headline agree, with its ladder or plot and per-enemy ledger', async ({ page }) => {
  const { app, shell } = await openPage(page);
  const t0 = Date.now();
  await addPick(shell, 'Tier 16 pack');
  const chip = rowOf(shell, 'Tier 16 pack');
  await expect(chip).toHaveAttribute('data-state', 'fresh', { timeout: 120_000 });
  console.log(`pack: click to fresh ${Date.now() - t0} ms`);
  const headline = shell.locator('section[data-headline]');
  await expect(headline).toHaveAttribute('data-headline', 'pack');
  const kps = await num(headline.locator('[data-kps]'), 'data-kps');
  expect(kps).toBeGreaterThan(0);
  await addPick(shell, 'Tier 16 rare');
  const row = shell.locator('[data-row="Tier 16 pack"]');
  await expect(row.locator('[data-col="kps"]')).toHaveAttribute('data-kps', String(kps), { timeout: 120_000 });
  await shell.getByRole('tab', { name: /Ledger/ }).click();
  await expect(shell.locator('[data-ledger]')).toHaveCount(8);
  app.assertNoErrors();
});

test('ranking starts on its button with progress, stops, and previews a what-if on the board', async ({ page }) => {
  const { app, shell } = await openPage(page);
  await addPick(shell, 'Tier 16 rare');
  await addPick(shell, 'Tier 16 map boss');
  await expect(rowOf(shell, 'Tier 16 rare')).toHaveAttribute('data-state', 'fresh', { timeout: 120_000 });
  await expect(rowOf(shell, 'Tier 16 map boss')).toHaveAttribute('data-state', 'fresh', { timeout: 120_000 });
  await shell.locator('[data-row="Tier 16 rare"] [data-select]').click();
  await shell.getByRole('tab', { name: /Ranking/ }).click();
  const t0 = Date.now();
  await shell.locator('[data-ranking-start]').click();
  const progress = shell.locator('[data-ranking-progress]');
  await expect(progress).toBeVisible({ timeout: 60_000 });
  await expect.poll(async () => Number(await progress.getAttribute('data-done')), { timeout: 120_000 }).toBeGreaterThanOrEqual(20);
  const done = Number(await progress.getAttribute('data-done'));
  const total = Number(await progress.getAttribute('data-total'));
  const ms = Date.now() - t0;
  console.log(`ranking: ${done} of ${total} what-ifs in ${ms} ms, ${(ms / done).toFixed(0)} ms each`);
  await shell.locator('[data-ranking-stop]').click();
  await expect(shell.locator('[data-ranking-start]')).toBeVisible();
  const base = shell.locator('[data-ranking-base]');
  console.log(
    `after stop: done ${await base.getAttribute('data-done')} of ${await base.getAttribute('data-total')}, running ${await base.getAttribute('data-running')}`
  );
  await expect(base).toContainText('stopped after');
  const first = shell.locator('[data-preview]').first();
  const whatIf = await first.getAttribute('data-preview');
  await first.click();
  const cell = shell.locator('[data-row="Tier 16 map boss"] [data-col="preview"]');
  await expect(cell).toHaveAttribute('data-preview-change', /.+/, { timeout: 120_000 });
  expect(whatIf).toBeTruthy();
  app.assertNoErrors();
});

// section 11-G's six questions: each is answered where the table says, with a value, after the stated clicks
test('the six questions are answered where the page says', async ({ page }) => {
  const { app, shell } = await openPage(page);
  await addPick(shell, 'Tier 16 map boss');
  const chip = rowOf(shell, 'Tier 16 map boss');
  await expect(chip).toHaveAttribute('data-state', 'fresh', { timeout: 120_000 });
  const headline = shell.locator('section[data-headline]');
  // how long to kill this boss: the TTK tile and the board row, no click
  expect(await num(headline, 'data-ttk')).toBeGreaterThan(0);
  expect(await num(chip, 'data-ttk')).toBeGreaterThan(0);
  // why slower than pool / DPS: the bars, no click
  await expect(shell.locator('[data-bars] [data-group="start"]').first()).toHaveAttribute('data-seconds', /\d/);
  // when the kill is locked in and when the enemy is dead: the two tiles, no click
  expect(await num(headline, 'data-ttl')).toBeGreaterThan(0);
  // which uncertain input matters: the ranged list, one click
  await shell.getByRole('tab', { name: /Assumed/ }).click();
  await expect(shell.locator('[data-assumed-tab]')).toBeVisible();
  await expect(shell.locator('[data-simulated-list] [data-owned]').first()).toBeVisible();
  // did my edit help: the status sentence and the change column, the run after an edit
  await app.goTo('Config');
  await page.getByRole('checkbox', { name: 'Show options that don’t affect this build' }).check();
  await page.locator('[data-var="buffArcaneSurge"]').last().getByRole('checkbox').click();
  await app.goTo('TTK / TTL');
  const back = page.locator('[data-ttk-page]');
  await expect(rowOf(back, 'Tier 16 map boss')).toHaveAttribute('data-state', 'fresh', { timeout: 120_000 });
  await expect(back.locator('p[data-status][data-faster]')).toBeVisible();
  await expect(back.locator('[data-chip="Tier 16 map boss"] [data-change]')).not.toHaveAttribute('data-change', 'none');
  // kills per second for a pack, and which node saves the most time: the pack headline, then the ranking tab
  await addPick(back, 'Tier 16 pack');
  await expect(rowOf(back, 'Tier 16 pack')).toHaveAttribute('data-state', 'fresh', { timeout: 120_000 });
  await back.locator('[data-row="Tier 16 pack"] [data-select]').click();
  await expect(back.locator('section[data-headline]')).toHaveAttribute('data-headline', 'pack');
  expect(await num(back.locator('section[data-headline] [data-kps]'), 'data-kps')).toBeGreaterThan(0);
  await back.getByRole('tab', { name: /Ranking/ }).click();
  await back.locator('[data-ranking-start]').click();
  await expect.poll(async () => Number(await back.locator('[data-ranking-progress]').getAttribute('data-done')), { timeout: 120_000 }).toBeGreaterThan(0);
  await back.locator('[data-ranking-stop]').click();
  await expect(back.locator('[data-ranking-base]')).toBeVisible();
  app.assertNoErrors();
});
