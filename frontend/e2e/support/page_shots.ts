// mise run page-shots: opens one page of the app headless on a committed build, waits for it to settle and writes one
// PNG per width, for people to look at; it asserts nothing and is not part of any test run
import { existsSync, mkdirSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { tmpdir } from 'node:os';
import { test, type Page } from '@playwright/test';
import { App } from './app';
import { buildXml } from './builds';
import * as go from './go_model';
import { measureBands } from '../../src/lib/ttk/frame/geometry';

const env = process.env;
const route = (env.SHOTS_ROUTE || 'ttk').replace(/^\/+|\/+$/g, '');
const build = env.SHOTS_BUILD || '0280-elementalist-fireball';
const out = resolve(env.SHOTS_OUT || resolve(tmpdir(), 'page-shots'));
const widths = (env.SHOTS_WIDTHS || '1920,1280,390').split(',').map((w) => Number(w.trim()));
const picks = (env.SHOTS_PICKS || '')
  .split(',')
  .map((p) => p.trim())
  .filter(Boolean);
if (widths.some((w) => !Number.isInteger(w) || w < 320)) throw new Error(`REFUSING: --widths takes whole pixel widths of 320 or more, got ${env.SHOTS_WIDTHS}`);
const select = env.SHOTS_SELECT || '';
const tab = env.SHOTS_TAB || '';
const drawer = env.SHOTS_DRAWER === 'true';
const scroll = env.SHOTS_SCROLL || '';
const measure = env.SHOTS_MEASURE === 'true';
if ((picks.length || select || tab || drawer || measure) && route !== 'ttk')
  throw new Error('REFUSING: --picks, --select, --tab, --drawer and --measure are for the ttk page only');

const xmlOf = (b: string) => (b.endsWith('.xml') ? readFileSync(resolve(b), 'utf8') : buildXml(b));
const heightOf = (w: number) => (w >= 1100 ? 1080 : w >= 640 ? 900 : 844);

// the page has settled: no calculation is pending, nothing on the page is still loading, its text
// and geometry hold still and, on the ttk page, every encounter's run has landed
const settled = async (page: Page) => {
  await page.waitForFunction(() => document.documentElement.dataset.calcPending !== '1', undefined, { timeout: 180_000 });
  if (route === 'ttk') {
    await page.locator('[data-ttk-page]').waitFor({ timeout: 60_000 });
    await page.waitForFunction(
      () => {
        const rows = [...document.querySelectorAll<HTMLElement>('[data-ttk-page] [data-card]')];
        return rows.length > 0 && rows.every((r) => !['running', 'queued', 'stale'].includes(r.dataset.state ?? ''));
      },
      undefined,
      { timeout: 300_000 }
    );
  }
  await page.evaluate(() => document.fonts.ready);
  let last = '';
  for (let i = 0; ; i++) {
    if (i === 480) throw new Error(`REFUSING: /${route} did not settle in two minutes (still loading, or still moving)`);
    await page.waitForTimeout(250);
    const now = await page.evaluate(() => {
      const root = document.querySelector('.page') ?? document.body;
      if (root.querySelector('[aria-busy=true]') || document.documentElement.dataset.calcPending === '1') return '';
      let geo = 0;
      for (const el of root.querySelectorAll('*')) {
        const r = el.getBoundingClientRect();
        geo += r.left + 2 * r.top + 3 * r.width + 5 * r.height;
      }
      return `${root.textContent}|${Math.round(geo)}`;
    });
    if (now && now === last) break;
    last = now;
  }
  await page.waitForTimeout(400);
};

const openRoute = async (page: Page) => {
  const link = page.locator(`a[href$="/${route}"]:visible`).first();
  if (await link.count()) await link.click();
  else {
    await page.getByRole('navigation', { name: 'Pages', exact: true }).getByRole('button', { name: 'More' }).click();
    await page.getByRole('dialog', { name: 'More' }).locator(`a[href$="/${route}"]`).click();
  }
  await page.waitForURL(new RegExp(`/${route}$`));
};

test(`page shots of /${route}`, async ({ page }) => {
  test.setTimeout(20 * 60_000);
  if (!existsSync(out)) mkdirSync(out, { recursive: true });
  await page.setViewportSize({ width: Math.max(...widths), height: heightOf(Math.max(...widths)) });
  await App.open(page, build);
  await page.goto(`/?import=${encodeURIComponent(await go.encode(xmlOf(build)))}`);
  await page.waitForURL(/\/tree$/, { timeout: 120_000 });
  await openRoute(page);
  // a pick adds one saved card (its name may differ from the pick's)
  for (const pick of picks) {
    const saved = await page.locator('[data-card][data-saved="true"]').count();
    await page.locator(`[data-quick-pick="${pick}"]`).click();
    await page.locator('[data-card][data-saved="true"]').nth(saved).waitFor({ timeout: 60_000 });
  }
  if (select) await page.locator(`[data-card="${select}"] [data-select]`).click();
  if (tab) await page.getByRole('tab', { name: new RegExp(`^${tab}`) }).click();
  for (const width of [...widths].sort((a, b) => b - a)) {
    await page.setViewportSize({ width, height: heightOf(width) });
    // crossing the phone breakpoint remounts the shell, and on a phone the page is reached from the More sheet
    if (!new URL(page.url()).pathname.endsWith(`/${route}`)) await openRoute(page);
    await settled(page);
    if (drawer && !(await page.locator('[data-drawer]').count())) {
      await page.locator('[data-card][aria-current="true"] [data-edit-encounter]').click();
      await page.locator('[data-drawer]').waitFor();
    }
    if (measure) console.log(`page-shots: measure ${width} ${JSON.stringify(await page.evaluate(measureBands))}`);
    if (scroll) {
      const found = await page.locator(scroll).first().count();
      if (!found) throw new Error(`REFUSING: --scroll ${scroll} matches nothing on the page`);
      await page
        .locator(scroll)
        .first()
        .evaluate((el) => el.scrollIntoView({ block: 'start' }));
      await page.waitForTimeout(300);
    }
    const file = resolve(out, `${route}-${width}.png`);
    await page.screenshot({ path: file });
    console.log(`page-shots: ${file} (${width}x${heightOf(width)})`);
    // the page scrolls inside its main element: one more shot, as tall as all of it
    if (!scroll) {
      const tall = await page.evaluate(() => {
        const main = document.querySelector('main');
        return main ? Math.ceil(innerHeight - main.clientHeight + main.scrollHeight) : 0;
      });
      if (tall > heightOf(width)) {
        await page.setViewportSize({ width, height: Math.min(tall, 12_000) });
        await page.waitForTimeout(300);
        const full = resolve(out, `${route}-${width}-full.png`);
        await page.screenshot({ path: full });
        console.log(`page-shots: ${full} (${width}x${Math.min(tall, 12_000)}, the whole page)`);
        await page.setViewportSize({ width, height: heightOf(width) });
      }
    }
  }
});
