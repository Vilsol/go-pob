import { test, expect, type Locator } from '@playwright/test';

import { App } from './support/app';
import { buildXml } from './support/builds';
import * as go from './support/go_model';
import { measureBands, moved, type Box } from '../src/lib/ttk/frame/geometry';

// waits on the real engine, sized for a loaded CI runner rather than this machine: a run landing, and any other worker
// answer (a card's write, a window's trace), which queues behind the runs in flight
const RUN = 300_000;
const WORKER = 120_000;

const BUILD = '0280-elementalist-fireball';

const rowOf = (shell: Locator, key: string) => shell.locator(`[data-card="${key}"]`);

const addPick = async (shell: Locator, pick: string) => {
  await shell.locator(`[data-quick-pick="${pick}"]`).click();
  await expect(rowOf(shell, pick)).toHaveCount(1, { timeout: WORKER });
};

const select = async (shell: Locator, pick: string) => {
  await shell.locator(`[data-card="${pick}"] [data-select]`).click();
  await expect(shell.locator('section[data-headline]')).not.toHaveAttribute('data-headline', 'none');
};

// the strip and the headline keep their boxes and fit them whatever they hold: every encounter kind the engine gives this
// build, running and stale results, every detail tab and the setup drawer. Within one encounter nothing moves; the fight
// band is as tall as its content, the detail band follows it and the page scrolls. Nothing is wider than its band.
test('the TTK / TTL page: no band moves or scrolls inside, and nothing overflows, at 1920, 1280 and 390 px', async ({ page }) => {
  test.setTimeout(20 * 60_000);
  await page.setViewportSize({ width: 1920, height: 1080 });
  const app = await App.open(page, BUILD);
  await page.goto(`/?import=${encodeURIComponent(await go.encode(buildXml(BUILD)))}`);
  await expect(page).toHaveURL(/\/tree$/, { timeout: WORKER });
  const tab = page.getByRole('navigation', { name: 'Build pages' }).getByRole('link', { name: 'TTK / TTL' });
  await tab.click();
  const shell = page.locator('[data-ttk-page]');
  await expect(shell).toBeVisible({ timeout: WORKER });
  await expect(shell.locator('[data-card]')).toHaveAttribute('data-state', 'fresh', { timeout: RUN });

  let base: Record<string, Box> = {};
  let mine: Record<string, Box> = {};
  let gap = 0;
  const record = async () => {
    base = mine = (await page.evaluate(measureBands)).bands;
    gap = base.detail.y - base.fight.y - base.fight.height;
  };
  // the selected encounter's own boxes, once its panels have laid out
  const recordMine = async () => {
    let last = '';
    await expect
      .poll(async () => {
        const now = JSON.stringify((await page.evaluate(measureBands)).bands);
        const same = now === last;
        last = now;
        return same;
      })
      .toBe(true);
    mine = JSON.parse(last) as Record<string, Box>;
  };
  const check = async (step: string, fixed = true, ownBoxes = true) => {
    const now = await page.evaluate(measureBands);
    expect(Object.keys(now.bands), step).toEqual(['strip', 'headline', 'fight', 'detail']);
    if (fixed) {
      expect(moved({ strip: base.strip, headline: base.headline }, now.bands), step).toEqual([]);
      if (ownBoxes) expect(moved(mine, now.bands), step).toEqual([]);
      expect(Math.abs(now.bands.detail.y - now.bands.fight.y - now.bands.fight.height - gap), step).toBeLessThanOrEqual(1);
      expect(now.tall, step).toEqual([]);
    }
    expect(now.wide, step).toEqual([]);
    expect(now.overflowX, step).toBe(0);
    expect(now.axis, step).toEqual([]);
    expect(now.cut, step).toEqual([]);
  };

  await record();
  await check('the Config enemy');
  // a pick runs at once: the running row is measured before its result lands
  for (const pick of ['Tier 16 map boss', 'Tier 16 rare', 'Tier 16 pack']) {
    await addPick(shell, pick);
    await check(`${pick}, running`, true, false);
    await expect(rowOf(shell, pick)).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
    await check(`${pick}, fresh`, true, false);
  }
  const cycle = async (width: number, fixed: boolean) => {
    for (const pick of ['Tier 16 map boss', 'Tier 16 rare', 'Tier 16 pack']) {
      await select(shell, pick);
      // a selected encounter may run again for its sampled fights: its boxes are the ones it settles in
      await expect(rowOf(shell, pick)).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
      await recordMine();
      await check(`${width}: ${pick}`, fixed);
    }
    for (const t of await shell.getByRole('tab').all()) {
      await t.click();
      await check(`${width}: tab ${await t.textContent()}`, fixed);
    }
    await shell.locator('[data-card][aria-current="true"] [data-edit-encounter]').click();
    await expect(shell.locator('[data-drawer]')).toBeVisible();
    await check(`${width}: drawer open`, fixed);
    await shell.locator('[data-drawer]').press('Escape');
    await expect(shell.locator('[data-drawer]')).toHaveCount(0);
    await check(`${width}: drawer closed`, fixed);
  };
  await cycle(1920, true);

  // a build edit elsewhere makes the selected row stale; it is shown dimmed in the same boxes
  await page.getByRole('navigation', { name: 'Build pages' }).getByRole('link', { name: 'Config' }).click();
  await page.getByRole('checkbox', { name: 'Show options that don’t affect this build' }).check();
  await page.locator('[data-var="buffArcaneSurge"]').last().getByRole('checkbox').click();
  await tab.click();
  await expect(shell).toBeVisible();
  await check('after a build edit, stale or re-running', true, false);

  await page.setViewportSize({ width: 1280, height: 900 });
  await expect(shell.locator('[data-frame-band="fight"]')).toBeVisible();
  for (const pick of ['Tier 16 map boss', 'Tier 16 rare', 'Tier 16 pack'])
    await expect(rowOf(shell, pick)).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
  await record();
  await cycle(1280, true);

  // below 1100 px the bands stack at their content's height: only nothing may be wider than its band
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(page.locator('[data-ttk-page]')).toBeVisible({ timeout: WORKER });
  await expect(rowOf(page.locator('[data-ttk-page]'), 'Tier 16 pack')).toHaveAttribute('data-state', 'fresh', { timeout: RUN });
  await cycle(390, false);
  app.assertNoErrors();
});
