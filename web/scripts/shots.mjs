// Pictures of the app on every frame, for looking at and for reviews. Needs a running mock:
//   MOCK_NOW=2026-12-22T20:10:00 npm run mock -- --port 5311
//   node scripts/shots.mjs --base http://localhost:5311 --out shots --pages /,/guide,/movies/all --frames desktop,phone,tv --themes dark,light
// `--mock line:tv` sets the house up first. Exits 1 when a page logs an error.
import { mkdirSync } from 'node:fs';
import { chromium } from 'playwright-core';
import { chrome } from './chrome.mjs';

const arg = (name, or) => {
  const i = process.argv.indexOf(`--${name}`);
  return i < 0 ? or : process.argv[i + 1];
};
const base = arg('base', 'http://localhost:5173');
const out = arg('out', 'shots');
const FRAMES = {
  desktop: { viewport: { width: 1440, height: 900 } },
  phone: { viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true },
  tv: { viewport: { width: 1920, height: 1080 } },
};
mkdirSync(out, { recursive: true });
const browser = await chromium.launch({
  executablePath: chrome(),
  args: ['--autoplay-policy=no-user-gesture-required'],
});
let bad = 0;
for (const frame of arg('frames', 'desktop,phone,tv').split(',')) {
  for (const theme of arg('themes', 'dark,light').split(',')) {
    const context = await browser.newContext({
      ...FRAMES[frame],
      colorScheme: theme === 'light' ? 'light' : 'dark',
      reducedMotion: arg('motion', 'no-preference'),
    });
    const look = JSON.stringify({
      theme: theme === 'black' ? 'black' : 'auto',
      density: 'auto',
      tv: frame === 'tv',
      lean: false,
    });
    await context.addInitScript((l) => localStorage.getItem('tl-look') ?? localStorage.setItem('tl-look', l), look);
    // Past Chrome's own network code: it drops every connection when an interface of this machine changes, and containers do that.
    await context.route(
      (u) => !u.pathname.endsWith('/api/stream'),
      async (r) => {
        try {
          await r.fulfill({ response: await r.fetch() });
        } catch {
          await r.abort().catch(() => undefined); // the page went on without waiting for it
        }
      },
    );
    const page = await context.newPage();
    const where = { now: '' };
    page.on('console', (m) => {
      if (
        m.type() !== 'error' ||
        /ERR_NETWORK_CHANGED|ERR_BLOCKED_BY_LOCAL|websocket|Vite server|api\/stream/i.test(m.text() + m.location().url)
      )
        return;
      bad++;
      console.error(`${where.now}: ${m.text()} ${m.location().url}`);
    });
    page.on('pageerror', (e) => {
      bad++;
      console.error(`${where.now}: ${e.stack ?? e}`);
    });
    for (const path of arg('pages', '/').split(',')) {
      where.now = `${frame} ${theme} ${path}`;
      const url = new URL(path, base);
      url.searchParams.set('room', arg('room', 'shots'));
      if (arg('mock')) url.searchParams.set('mock', arg('mock'));
      await page.goto(url.href);
      await page.waitForLoadState('networkidle').catch(() => undefined); // the event stream never goes idle on some pages
      await page.waitForTimeout(Number(arg('wait', '500')));
      const name = `${path.replace(/^\//, '').replace(/[^\w-]+/g, '_') || 'home'}-${frame}-${theme}`;
      await page.screenshot({ path: `${out}/${name}.png`, fullPage: arg('full') === '1' });
      console.log(`${out}/${name}.png`);
    }
    await context.close();
  }
}
await browser.close();
process.exit(bad ? 1 : 0);
