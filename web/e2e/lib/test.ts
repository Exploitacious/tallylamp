/**
 * The fixtures. Each test gets its own panel and server, and every test ends by
 * checking that the panel never saw a second connection (AGENTS.md T1).
 */
import { type BrowserContext, expect, type Page, test as base, type TestInfo } from '@playwright/test';
import { writeFile } from 'node:fs/promises';
import { App } from './app.ts';
import { Panel } from './panel.ts';
import { type Proc, startPanel, startServer } from './stack.ts';

export async function attachLog(testInfo: TestInfo, name: string, proc: Proc) {
  if (testInfo.status !== testInfo.expectedStatus) {
    const file = testInfo.outputPath(name);
    await writeFile(file, proc.log());
    await testInfo.attach(name, { path: file, contentType: 'text/plain' });
  }
}

/** What Chrome itself says when an address answers with an error the specs provoke, or the network of this machine changes. */
const EXPECTED = /Failed to load resource|ERR_NETWORK_CHANGED/;

interface Fixtures {
  /** What the server is told besides, for a spec that needs it: test.use({ told: { TALLYLAMP_…: '…' } }). */
  told: Record<string, string>;
  /** A fakepanel alone. */
  panel: Panel;
  /** A server set up against that panel. */
  server: Proc;
  /** The first screen, signed in and on Home. */
  app: App;
  /** Another browser of the same household: a second screen. */
  otherScreen: (name: string, kind?: string, profile?: string) => Promise<App>;
  mistakes: string[];
}

export function listen(page: Page, into: string[]) {
  page.on('pageerror', (e) => into.push(`${e.name}: ${e.message}`));
  page.on('console', (m) => {
    if (m.type() === 'error' && !EXPECTED.test(m.text())) into.push(m.text());
  });
}

export const test = base.extend<Fixtures>({
  // eslint-disable-next-line no-empty-pattern -- Playwright reads the fixtures it needs out of this pattern
  panel: async ({}, use, testInfo) => {
    const proc = await startPanel();
    const panel = new Panel(proc.url);
    try {
      await use(panel);
      const { violations, log } = await panel.state();
      expect(violations, `second upstream connection:\n${JSON.stringify(log.slice(-20), null, 1)}`).toBe(0);
    } finally {
      await attachLog(testInfo, 'fakepanel.log', proc);
      await proc.stop();
    }
  },

  told: [{}, { option: true }],

  server: async ({ panel, told }, use, testInfo) => {
    const proc = await startServer(panel.url, { env: told });
    try {
      await use(proc);
    } finally {
      await attachLog(testInfo, 'server.log', proc);
      await proc.stop();
    }
  },

  /** What went wrong on the pages, in the browser's words. */
  mistakes: async ({ server: _ }, use) => {
    const all: string[] = [];
    await use(all);
    expect(all, 'errors in the browser').toEqual([]);
  },

  app: async ({ page, server, mistakes }, use) => {
    listen(page, mistakes);
    const app = new App(page, server.url);
    await app.signIn();
    await use(app);
  },

  otherScreen: async ({ browser, server, mistakes }, use) => {
    const contexts: BrowserContext[] = [];
    await use(async (name, kind = 'desktop', profile) => {
      const phone = kind === 'phone';
      const context = await browser.newContext({
        viewport: phone ? { width: 390, height: 844 } : { width: 1280, height: 800 },
        ...(phone ? { hasTouch: true, isMobile: true } : {}),
      });
      contexts.push(context);
      const page = await context.newPage();
      listen(page, mistakes);
      const app = new App(page, server.url);
      await app.signIn(name, kind, profile);
      return app;
    });
    await Promise.all(contexts.map((c) => c.close()));
  },
});

export { expect };

/** Note how long something took, for the report. */
export async function timed<T>(testInfo: TestInfo, what: string, run: () => Promise<T>): Promise<T> {
  const start = Date.now();
  const got = await run();
  testInfo.annotations.push({ type: 'timing', description: `${what}: ${Date.now() - start} ms` });
  return got;
}
