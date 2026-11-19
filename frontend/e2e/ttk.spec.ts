import { test, expect } from '@playwright/test';

import { App } from './support/app';
import { buildXml } from './support/builds';
import * as go from './support/go_model';

test('the TTK / TTL page opens from the top bar with the empty state and writes nothing', { tag: '@smoke' }, async ({ page }) => {
  const file = '0280-elementalist-fireball';
  const xml = buildXml(file);
  const app = await App.open(page, file);
  await page.goto(`/?import=${encodeURIComponent(await go.encode(xml))}`);
  await expect(page).toHaveURL(/\/tree$/, { timeout: 60_000 });

  await page.getByRole('navigation', { name: 'Build pages' }).getByRole('link', { name: 'TTK / TTL' }).click();
  await expect(page).toHaveURL(/\/ttk$/);
  const shell = page.locator('[data-ttk-page]');
  await expect(shell).toBeVisible({ timeout: 30_000 });
  await expect(shell.locator('[data-empty]')).toContainText('time to kill (TTK)');
  await expect(shell.locator('[data-quick-pick]')).toHaveCount(5);
  await expect(shell.locator('[data-row]')).toHaveCount(1, { timeout: 60_000 });
  await expect(shell.locator('[data-row]')).toHaveAttribute('data-saved', 'false');
  // the engine is not built in yet: the Config enemy's row runs in the page's own worker and says why it failed
  await expect(shell.locator('[data-row] [data-reason]')).toContainText('engine', { timeout: 120_000 });

  expect(await go.decode(await app.exportCode()), 'opening the page writes no encounter').not.toContain('gopobEncounters');
  app.assertNoErrors();
});
