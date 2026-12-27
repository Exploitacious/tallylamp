/**
 * What the tests of dangerous things share: a server that fails on demand, a server that nothing
 * in its environment has set up, and the sentences the failing one says.
 */
import type { Page } from '@playwright/test';
import { attachLog, expect, listen, test as base } from './test.ts';
import { App } from './app.ts';
import type { Panel } from './panel.ts';
import { accounts, type Proc, startServer } from './stack.ts';

/**
 * What a broken server says in these tests. The app shows a server's own sentence, so a test that
 * looks for this one does not depend on how the app words anything.
 */
export const FAILED = 'The shelf fell over, says the test.';

export interface Break {
  /** How many requests were answered with the failure. */
  hits: () => number;
  /** The server answers again. */
  mend: () => Promise<void>;
}

/**
 * Requests of one method to one address of the API are answered with a failure, and never reach
 * the server: what is read back from the server afterwards is what was there before. Specs that
 * use this block the service worker, so that no request goes round the browser's routing.
 */
export async function breaks(page: Page, method: string, path: RegExp, status = 500): Promise<Break> {
  let hits = 0;
  const handler: Parameters<Page['route']>[1] = async (route) => {
    if (route.request().method() !== method) return route.fallback();
    hits++;
    await route.fulfill({ status, json: { error: { code: 'test_broke', message: FAILED } } });
  };
  await page.route(path, handler);
  return { hits: () => hits, mend: () => page.unroute(path, handler) };
}

/** An address of the API, whatever server and whatever query. */
export const api = (path: string) => new RegExp(`/api/${path}(\\?.*)?$`);

/**
 * The same fixtures, with a server that has no password, source or anything else in its
 * environment: it shows the first run, and nothing is locked against typing. `house` is its first
 * screen, set up as the setup page would and signed in. Its password is the usual one.
 */
export const bare = base.extend<{ house: App }>({
  server: async ({ panel }, use, testInfo) => {
    const proc = await startServer(panel.url, { bare: true });
    try {
      await use(proc);
    } finally {
      await attachLog(testInfo, 'server.log', proc);
      await proc.stop();
    }
  },
  house: async ({ page, server, panel, mistakes }, use) => {
    listen(page, mistakes);
    const app = new App(page, server.url);
    await setUp(app, server, panel);
    await use(app);
  },
});

/** The usual fixtures, with something more in the server's environment. */
export const withEnv = (env: Record<string, string>) =>
  base.extend({
    server: async ({ panel }, use, testInfo) => {
      const proc = await startServer(panel.url, { env });
      try {
        await use(proc);
      } finally {
        await attachLog(testInfo, 'server.log', proc);
        await proc.stop();
      }
    },
  });

/** Sets the household up by the API, with the panel as its source, and opens Home. */
export async function setUp(app: App, server: Proc, panel: Panel) {
  await app.api('POST', 'setup', {
    token: setupToken(server.log()),
    password: accounts.password,
    profile: accounts.profile,
    source: { url: panel.url, username: 'demo', password: 'demo' },
    zone: Intl.DateTimeFormat().resolvedOptions().timeZone,
  });
  await app.ready();
  await app.page.goto(app.url);
  await expect(app.page.getByRole('main')).toBeVisible();
}

/** The token the server printed for whoever sets it up. */
export function setupToken(log: string): string {
  const token = /enter this setup token:\s+(\S+)/.exec(log)?.[1];
  if (!token) throw new Error(`the server printed no setup token:\n${log.slice(-2000)}`);
  return token;
}
