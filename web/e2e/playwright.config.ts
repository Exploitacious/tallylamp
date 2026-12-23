import { defineConfig } from '@playwright/test';
import { existsSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';

// Real playback needs H.264 and AAC, which Playwright's Chromium lacks, so the
// tests drive Google Chrome.
const chrome = [
  process.env.E2E_CHROME,
  path.join(os.homedir(), '.local/toolchains/chrome/opt/google/chrome/chrome'),
  '/usr/bin/google-chrome',
  '/opt/google/chrome/chrome',
].find((p) => p && existsSync(p));
if (!chrome) throw new Error('No Google Chrome found. Set E2E_CHROME to its path.');

// Outside web/, so the app's lint and format checks never read test output.
const out = process.env.E2E_OUTPUT ?? path.join(os.tmpdir(), 'tallylamp-e2e');

export default defineConfig({
  testDir: '.',
  testMatch: ['*.spec.ts', 'specs/*.spec.ts'],
  globalSetup: './lib/global-setup.ts',
  outputDir: path.join(out, 'results'),
  reporter: [['list'], ['html', { open: 'never', outputFolder: path.join(out, 'report') }]],
  // One at a time: each test runs its own panel and server, and encoding video
  // is the heavy part.
  workers: 1,
  timeout: 90_000,
  expect: { timeout: 15_000 },
  forbidOnly: !!process.env.CI,
  use: {
    launchOptions: { executablePath: chrome, args: ['--autoplay-policy=no-user-gesture-required'] },
    viewport: { width: 1440, height: 900 },
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
});
