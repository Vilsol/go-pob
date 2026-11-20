import { defineConfig } from '@playwright/test';
import { resolve } from 'node:path';
import base from '../playwright.config';

// mise run page-shots: screenshots to look at, never a test; the e2e config's server, browser and data routing, one worker
export default defineConfig({
  ...base,
  testDir: '.',
  testMatch: 'page_shots.ts',
  outputDir: resolve(import.meta.dirname, '../.results/page-shots'),
  grepInvert: undefined,
  workers: 1,
  globalSetup: undefined,
  globalTeardown: undefined
});
