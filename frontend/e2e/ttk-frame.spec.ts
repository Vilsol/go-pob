import { test, expect, type Locator } from '@playwright/test';

import { App } from './support/app';
import { buildXml } from './support/builds';
import * as go from './support/go_model';
import { measureBands, moved, type Box } from '../src/lib/ttk/frame/geometry';

const BUILD = '0280-elementalist-fireball';

const rowOf = (shell: Locator, key: string) => shell.locator(`[data-row="${key}"], [data-chip="${key}"]`);

const unfold = async (shell: Locator) => {
  const board = shell.locator('[data-board]');
  if ((await board.getAttribute('data-folded')) === 'true') await board.locator('[data-fold]').click();
};

const addPick = async (shell: Locator, pick: string) => {
  if (await shell.locator('[data-empty]').count()) await shell.locator(`[data-quick-pick="${pick}"]`).click();
  else {
    await unfold(shell);
    await shell.locator('[data-add]').selectOption(pick);
  }
  await expect(rowOf(shell, pick)).toHaveCount(1, { timeout: 30_000 });
};

const select = async (shell: Locator, pick: string) => {
  await unfold(shell);
  await shell.locator(`[data-row="${pick}"] [data-select]`).click();
  await expect(shell.locator('section[data-headline]')).not.toHaveAttribute('data-headline', 'none');
};

// the four bands keep their boxes whatever they hold: every encounter kind the engine gives this build, running and
// stale results, every detail tab and the setup drawer; and nothing on the page is wider than its band
test('the TTK / TTL page: no band moves or resizes, and nothing overflows, at 1920, 1280 and 390 px', async ({ page }) => {
  test.setTimeout(8 * 60_000);
  await page.setViewportSize({ width: 1920, height: 1080 });
  const app = await App.open(page, BUILD);
  await page.goto(`/?import=${encodeURIComponent(await go.encode(buildXml(BUILD)))}`);
  await expect(page).toHaveURL(/\/tree$/, { timeout: 60_000 });
  const tab = page.getByRole('navigation', { name: 'Build pages' }).getByRole('link', { name: 'TTK / TTL' });
  await tab.click();
  const shell = page.locator('[data-ttk-page]');
  await expect(shell).toBeVisible({ timeout: 30_000 });
  await expect(shell.locator('[data-row]')).toHaveAttribute('data-state', 'fresh', { timeout: 120_000 });

  let base: Record<string, Box> = {};
  const record = async () => (base = (await page.evaluate(measureBands)).bands);
  const check = async (step: string, fixed = true) => {
    const now = await page.evaluate(measureBands);
    expect(Object.keys(now.bands), step).toEqual(['strip', 'headline', 'fight', 'detail']);
    if (fixed) expect(moved(base, now.bands), step).toEqual([]);
    expect(now.wide, step).toEqual([]);
    expect(now.overflowX, step).toBe(0);
  };

  await record();
  await check('the Config enemy');
  // a pick runs at once: the running row is measured before its result lands
  for (const pick of ['Tier 16 map boss', 'Tier 16 rare', 'Tier 16 pack']) {
    await addPick(shell, pick);
    await check(`${pick}, running`);
    await expect(rowOf(shell, pick)).toHaveAttribute('data-state', 'fresh', { timeout: 120_000 });
    await check(`${pick}, fresh`);
  }
  const cycle = async (width: number, fixed: boolean) => {
    for (const pick of ['Tier 16 map boss', 'Tier 16 rare', 'Tier 16 pack']) {
      await select(shell, pick);
      await check(`${width}: ${pick}`, fixed);
    }
    for (const t of await shell.getByRole('tab').all()) {
      await t.click();
      await check(`${width}: tab ${await t.textContent()}`, fixed);
    }
    await shell.locator('[data-edit-encounter]').click();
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
  await check('after a build edit, stale or re-running');

  await page.setViewportSize({ width: 1280, height: 900 });
  await expect(shell.locator('[data-frame-band="fight"]')).toBeVisible();
  for (const pick of ['Tier 16 map boss', 'Tier 16 rare', 'Tier 16 pack'])
    await expect(rowOf(shell, pick)).toHaveAttribute('data-state', 'fresh', { timeout: 120_000 });
  await record();
  await cycle(1280, true);

  // below 1100 px the bands stack at their content's height: only nothing may be wider than its band
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(page.locator('[data-ttk-page]')).toBeVisible({ timeout: 30_000 });
  await expect(rowOf(page.locator('[data-ttk-page]'), 'Tier 16 pack')).toHaveAttribute('data-state', 'fresh', { timeout: 120_000 });
  await cycle(390, false);
  app.assertNoErrors();
});
