import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { test, expect, type Locator, type Page } from '@playwright/test';

import { App } from './support/app';
import { buildXml } from './support/builds';
import * as go from './support/go_model';
import { PHONE, openMore, openPhoneBuild } from './support/phone';

// waits on the real engine, sized for a loaded CI runner rather than this machine: a run landing, and any other worker
// answer (a card's write, a window's trace), which queues behind the runs in flight
const RUN = 300_000;
const WORKER = 120_000;
// a test here waits on up to four runs
test.describe.configure({ timeout: 20 * 60_000 });

const BUILD = '0280-elementalist-fireball';

const openPage = async (page: Page, xml = buildXml(BUILD), name = BUILD) => {
  const app = await App.open(page, name);
  await page.goto(`/?import=${encodeURIComponent(await go.encode(xml))}`);
  await expect(page).toHaveURL(/\/tree$/, { timeout: WORKER });
  const tab = page.getByRole('navigation', { name: 'Build pages' }).getByRole('link', { name: 'TTK / TTL' });
  await expect(tab).toHaveAttribute('title', 'Time to kill / time to lethal');
  await tab.click();
  await expect(page).toHaveURL(/\/ttk$/);
  const shell = page.locator('[data-ttk-page]');
  await expect(shell).toBeVisible({ timeout: WORKER });
  return { app, shell };
};

const num = async (l: Locator, attr: string) => Number(await l.getAttribute(attr));
const near = (a: number, b: number) => expect(Math.abs(a - b)).toBeLessThanOrEqual(1e-9 * Math.max(1, Math.abs(a), Math.abs(b)));

test('the TTK / TTL page opens from the top bar with the empty state, runs the Config enemy and writes nothing', { tag: '@smoke' }, async ({ page }) => {
  const { app, shell } = await openPage(page);
  // the first-open explanation sits behind the info dot beside the quick picks
  await expect(shell.locator('[data-empty] [data-info-dot]').first()).toHaveAttribute('data-info-dot', /time to kill/);
  await expect(shell.locator('[data-quick-pick]')).toHaveCount(7);
  const row = shell.locator('[data-card]');
  await expect(row).toHaveCount(1, { timeout: WORKER });
  await expect(row).toHaveAttribute('data-saved', 'false');
  // the Config page's enemy runs in the page's own worker through the real engine
  await expect(row).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
  const ttk = await num(row, 'data-ttk');
  expect(ttk).toBeGreaterThan(0);
  near(await num(shell.locator('section[data-headline]'), 'data-ttk'), ttk);

  expect(await go.decode(await app.exportCode()), 'opening the page writes no encounter').not.toContain('gopobEncounters');
  app.assertNoErrors();
});

test('a quick-pick encounter runs to a real result that every panel agrees on', async ({ page }) => {
  const { app, shell } = await openPage(page);
  await shell.locator('[data-quick-pick="Tier 16 map boss"]').click();

  const chip = shell.locator('[data-card="Tier 16 map boss"]');
  await expect(chip).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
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
  await expect(shell.locator('[data-card="Tier 16 map boss"]')).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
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

  // the readout and the cause panel sit in the fight band's inspector column: beside the plot and the bars from 1100 px,
  // under them below; the board's spread column only from 1200 px
  const plot = (await timeline.locator('[data-plot]').boundingBox())!;
  const readout = (await shell.locator('[data-inspector] section[data-readout]').boundingBox())!;
  const cause = (await shell.locator('[data-inspector] [data-cause-panel]').first().boundingBox())!;
  const bars = (await shell.locator('[data-bars]').boundingBox())!;
  if (width >= 1100) {
    expect(readout.x).toBeGreaterThanOrEqual(plot.x + plot.width);
    expect(cause.x).toBeGreaterThanOrEqual(bars.x + bars.width);
  } else {
    expect(readout.y).toBeGreaterThanOrEqual(bars.y + bars.height - 1);
    expect(cause.y).toBeGreaterThanOrEqual(readout.y + readout.height - 1);
  }
  await shell.getByRole('tab', { name: /^Compare/ }).click();
  const spread = shell.locator('[data-board] [data-head="spread"]');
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
    await expect(shell).toBeVisible({ timeout: WORKER });
    await lastBarUnderMarker(shell, PHONE.viewport.width);
    app.assertNoErrors();
  });
});

// a quick pick, always in the strip; it waits for the encounter's card
const addPick = async (shell: Locator, pick: string) => {
  await shell.locator(`[data-quick-pick="${pick}"]`).click();
  await expect(shell.locator(`[data-card="${pick}"]`)).toHaveCount(1, { timeout: WORKER });
};

const rowOf = (shell: Locator, key: string) => shell.locator(`[data-card="${key}"]`);

test('a build edit on another page makes the row stale, kept with its numbers, and a run makes it fresh again', async ({ page }) => {
  const { app, shell } = await openPage(page);
  await addPick(shell, 'Tier 16 rare');
  await addPick(shell, 'Tier 16 map boss');
  // the selected row runs on arrival whatever auto-run says; the other one waits for "Run all"
  const row = rowOf(shell, 'Tier 16 map boss');
  await expect(row).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
  await shell.locator('[data-auto-run]').click();
  await expect(shell.locator('[data-auto-run]')).toHaveAttribute('aria-pressed', 'false');
  const before = await num(row, 'data-ttk');

  await app.goTo('Config');
  await page.getByRole('checkbox', { name: 'Show options that don’t affect this build' }).check();
  await page.locator('[data-var="buffArcaneSurge"]').last().getByRole('checkbox').click();
  await app.goTo('TTK / TTL');
  const back = page.locator('[data-ttk-page]');
  const again = rowOf(back, 'Tier 16 map boss');
  await expect(again).toHaveAttribute('data-state', 'stale', { timeout: WORKER });
  await expect(again).toHaveAttribute('data-dimmed', 'true');
  expect(await num(again, 'data-ttk')).toBe(before);
  await back.locator('[data-run-all]').click();
  await expect(again).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
  await expect(again).toHaveAttribute('data-dimmed', 'false');
  app.assertNoErrors();
});

// a build whose rage runs by rule: the fight's count changes often, and a card selected while its addition still waits
// to run lands its sampled result, then shows fresh rather than queued
test('a rage build: an encounter selected as it is added lands its sampled fight, with rage simulated', async ({ page }) => {
  const RAGE = '0018-berserker-heavy-strike';
  const { app, shell } = await openPage(page, buildXml(RAGE), RAGE);
  await addPick(shell, 'Tier 16 map boss');
  const row = rowOf(shell, 'Tier 16 map boss');
  await row.locator('[data-select]').click();
  await expect(row).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
  await expect(shell.locator('[data-timeline]')).toHaveAttribute('data-fight', 'sampled');
  await shell.getByRole('tab', { name: /^Simulated/ }).click();
  await expect(shell.locator('[data-owned="stacks:rage"]')).toHaveAttribute('data-simulated', 'true');
  app.assertNoErrors();
});

test('a pack: kills per second on the board and in the headline agree, with its ladder or plot and per-enemy ledger', async ({ page }) => {
  const { app, shell } = await openPage(page);
  const t0 = Date.now();
  await addPick(shell, 'Tier 16 pack');
  const chip = rowOf(shell, 'Tier 16 pack');
  await expect(chip).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
  console.log(`pack: click to fresh ${Date.now() - t0} ms`);
  const headline = shell.locator('section[data-headline]');
  await expect(headline).toHaveAttribute('data-headline', 'pack');
  const kps = await num(headline.locator('[data-slot="kps"]'), 'data-value');
  expect(kps).toBeGreaterThan(0);
  await addPick(shell, 'Tier 16 rare');
  await expect(rowOf(shell, 'Tier 16 pack')).toHaveAttribute('data-kps', String(kps), { timeout: RUN });
  await shell.getByRole('tab', { name: /Ledger/ }).click();
  await expect(shell.locator('[data-ledger]')).toHaveCount(8);
  app.assertNoErrors();
});

test('ranking starts on its button with progress, stops, and previews a what-if on the board', async ({ page }) => {
  const { app, shell } = await openPage(page);
  await addPick(shell, 'Tier 16 rare');
  await addPick(shell, 'Tier 16 map boss');
  await expect(rowOf(shell, 'Tier 16 rare')).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
  await expect(rowOf(shell, 'Tier 16 map boss')).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
  await shell.locator('[data-card="Tier 16 rare"] [data-select]').click();
  await shell.getByRole('tab', { name: /Ranking/ }).click();
  const t0 = Date.now();
  await shell.locator('[data-ranking-start]').click();
  const progress = shell.locator('[data-ranking-progress]');
  await expect(progress).toBeVisible({ timeout: WORKER });
  await expect.poll(async () => Number(await progress.getAttribute('data-done')), { timeout: RUN }).toBeGreaterThanOrEqual(20);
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
  await shell.getByRole('tab', { name: /^Compare/ }).click();
  const cell = shell.locator('[data-board] [data-row="Tier 16 map boss"] [data-col="preview"]');
  await expect(cell).toHaveAttribute('data-preview-change', /.+/, { timeout: RUN });
  expect(whatIf).toBeTruthy();
  app.assertNoErrors();
});

// section 11-G's six questions: each is answered where the table says, with a value, after the stated clicks
test('the six questions are answered where the page says', async ({ page }) => {
  const { app, shell } = await openPage(page);
  await addPick(shell, 'Tier 16 map boss');
  const chip = rowOf(shell, 'Tier 16 map boss');
  await expect(chip).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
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
  await shell.getByRole('tab', { name: /Simulated/ }).click();
  await expect(shell.locator('[data-simulated-list] [data-owned]').first()).toBeVisible();
  // did my edit help: the status sentence and the change column, the run after an edit
  await app.goTo('Config');
  await page.getByRole('checkbox', { name: 'Show options that don’t affect this build' }).check();
  await page.locator('[data-var="buffArcaneSurge"]').last().getByRole('checkbox').click();
  await app.goTo('TTK / TTL');
  const back = page.locator('[data-ttk-page]');
  await expect(rowOf(back, 'Tier 16 map boss')).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
  await expect(back.locator('[data-card="Tier 16 map boss"] [data-card-change]')).toHaveCount(1);
  await back.getByRole('tab', { name: /^Compare/ }).click();
  await expect(back.locator('p[data-status][data-faster]')).toBeVisible();
  // kills per second for a pack, and which node saves the most time: the pack headline, then the ranking tab
  await addPick(back, 'Tier 16 pack');
  await expect(rowOf(back, 'Tier 16 pack')).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
  await back.locator('[data-card="Tier 16 pack"] [data-select]').click();
  await expect(back.locator('section[data-headline]')).toHaveAttribute('data-headline', 'pack');
  expect(await num(back.locator('section[data-headline] [data-slot="kps"]'), 'data-value')).toBeGreaterThan(0);
  await back.getByRole('tab', { name: /Ranking/ }).click();
  await back.locator('[data-ranking-start]').click();
  await expect.poll(async () => Number(await back.locator('[data-ranking-progress]').getAttribute('data-done')), { timeout: RUN }).toBeGreaterThan(0);
  await back.locator('[data-ranking-stop]').click();
  await expect(back.locator('[data-ranking-base]')).toBeVisible();
  app.assertNoErrors();
});

// the cost of ranking the whole tree in the browser, end to end with the default options: a timing, so opt-in
test('a whole-tree ranking runs to its end, its estimated rows marked', async ({ page }) => {
  test.skip(process.env.E2E_TTK_RANK_WHOLE !== '1', 'a timing run: E2E_TTK_RANK_WHOLE=1');
  test.setTimeout(30 * 60_000);
  const load = () => readFileSync('/proc/loadavg', 'utf8').split(' ').slice(0, 3).join(' ');
  const { app, shell } = await openPage(page);
  await addPick(shell, 'Tier 16 rare');
  await expect(rowOf(shell, 'Tier 16 rare')).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
  await shell.getByRole('tab', { name: /Ranking/ }).click();
  const before = load();
  const t0 = Date.now();
  await shell.locator('[data-ranking-start]').click();
  await expect(shell.locator('[data-rank]').first()).toBeVisible({ timeout: 25 * 60_000 });
  const first = Date.now() - t0;
  await expect(shell.locator('[data-ranking-start]')).toBeVisible({ timeout: 25 * 60_000 });
  const end = Date.now() - t0;
  const base = shell.locator('[data-ranking-base]');
  const done = await num(base, 'data-done');
  const total = await num(base, 'data-total');
  const rows = shell.locator('[data-rank-id]');
  const estimates = await rows.evaluateAll((els) => els.filter((e) => (e as HTMLElement).dataset.estimate === 'true').length);
  const marks = await shell.locator('[data-estimate="true"] [data-estimate-mark]').count();
  console.log(
    `whole-tree ranking: ${total} what-ifs, first rows ${first} ms, end ${end} ms, ${estimates} estimated, error ${await shell.locator('[data-estimate-caption]').getAttribute('data-error')} s; load ${before} -> ${load()}`
  );
  expect(done).toBe(total);
  expect(marks).toBe(estimates);
  expect(await shell.locator('[data-estimate="false"] [data-estimate-mark]').count()).toBe(0);
  app.assertNoErrors();
});

// the benchmark build's Full DPS schedules five skills, and the exact hits-to-kill table convolves one skill's hits
// only, so its short kills never draw the ladder; a one-skill build one-shots a tier 16 rare
test('a one-shot of a stock rare keeps its plot and draws the hit ladder in the plot’s box from the real engine', async ({ page }) => {
  const xml = readFileSync(resolve(import.meta.dirname, '../../testdata/many-builds/10.xml'), 'utf8');
  const { app, shell } = await openPage(page, xml, 'one-skill-frost-blades');
  await addPick(shell, 'Tier 16 rare');
  await expect(rowOf(shell, 'Tier 16 rare')).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
  const timeline = shell.locator('[data-timeline]');
  await expect(timeline).toHaveAttribute('data-timeline', 'plot');
  await timeline.getByRole('group', { name: "What the plot's box shows" }).getByRole('button', { name: 'Hit ladder' }).click();
  await expect(timeline).toHaveAttribute('data-timeline', 'ladder');
  await expect(timeline.locator('[data-plot-alt] [data-ladder="single"] [data-ladder-summary]')).toBeVisible();
  app.assertNoErrors();
});

// a ranged input on a stock enemy: Magma Barrier's size is a range until checked in game
test('a rare with Magma Barrier at area level 83 lists the barrier as a ranged input, low and high', async ({ page }) => {
  const { app, shell } = await openPage(page);
  await addPick(shell, 'Tier 16 rare');
  const row = rowOf(shell, 'Tier 16 rare');
  await expect(row).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
  await row.locator('[data-edit-encounter]').click();
  await shell.locator('[data-add-mod]').click();
  await shell.locator('[data-offer="MonsterModMagmaBarrier"]').click();
  await expect(shell.locator('[data-mod="MonsterModMagmaBarrier"]')).toBeVisible();
  // the setup drawer overlays the page below 1500 px
  await shell.locator('[data-drawer]').press('Escape');
  await expect(shell.locator('[data-backdrop]')).toBeHidden();
  await shell.getByRole('tab', { name: /Assumed/ }).click();
  const input = shell.locator('[data-ranged="mod:MonsterModMagmaBarrier"]');
  await expect(input).toBeVisible({ timeout: WORKER });
  const low = await num(input, 'data-low');
  const high = await num(input, 'data-high');
  expect(high).toBeGreaterThan(low);
  expect(await num(input, 'data-swing')).toBeGreaterThan(0);
  app.assertNoErrors();
});

// how long each step of a run holds the worker in the browser: the averaged fight landing, then the full result,
// per stock encounter; a timing, so opt-in
for (const pick of ['Tier 16 rare', 'Tier 16 pack', 'Tier 16 map boss']) {
  test(`the phases of a run on ${pick}, timed in the browser`, async ({ page }) => {
    test.skip(process.env.E2E_TTK_STEPS !== '1', 'a timing run: E2E_TTK_STEPS=1');
    const load = () => readFileSync('/proc/loadavg', 'utf8').split(' ').slice(0, 3).join(' ');
    const { app, shell } = await openPage(page);
    await expect(shell.locator('[data-card]')).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
    await page.evaluate(() => {
      const w = window as unknown as { __ttkMarks: [string, number][] };
      w.__ttkMarks = [];
      const root = document.querySelector('[data-ttk-page]')!;
      new MutationObserver(() => {
        const h = root.querySelector('section[data-headline]')?.getAttribute('data-headline') ?? 'none';
        const fight = root.querySelector('[data-timeline]')?.getAttribute('data-fight') ?? '';
        const mark = `${h}|${fight}|${root.querySelector('[data-card]')?.getAttribute('data-state') ?? ''}`;
        const last = w.__ttkMarks.at(-1);
        if (!last || last[0] !== mark) w.__ttkMarks.push([mark, performance.now()]);
      }).observe(root, { subtree: true, attributes: true, childList: true });
    });
    const before = load();
    const t0 = await page.evaluate(() => performance.now());
    await addPick(shell, pick);
    await expect(rowOf(shell, pick)).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
    const marks = await page.evaluate(() => (window as unknown as { __ttkMarks: [string, number][] }).__ttkMarks);
    console.log(`${pick}: load ${before} -> ${load()}`);
    for (const [m, at] of marks) console.log(`  ${(at - t0).toFixed(0)} ms ${m}`);
    app.assertNoErrors();
  });
}
