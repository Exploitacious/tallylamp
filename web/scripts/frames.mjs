// How much of a frame the guide takes while it scrolls: 9,000 channels by a week, wheel and flight, plain and slowed down six times.
// Needs a running mock of the built app:
//   npm run build && npm run preview -- --port 5312
//   node scripts/frames.mjs --base http://localhost:5312
// Only some of it: --only weak. Or a real house: --base http://tv.local:9292 --password "..." --scope country:us
// Budgets: docs/PERFORMANCE.md. What counts is the work of the page's own thread for each frame, because a machine without a graphics
// card draws slowly whatever we do, and only what comes on top of a frame in which nothing moves: turning the wheel from outside and
// counting frames cost something too. A slowed run is slowed from this machine at rest (--rest, see speed.mjs). Exits 1 when the work is over budget, when a row that had arrived was not drawn, or when too much is drawn.
import { chromium } from 'playwright-core';
import { chrome } from './chrome.mjs';

const arg = (name, or) => {
  const i = process.argv.indexOf(`--${name}`);
  return i < 0 ? or : process.argv[i + 1];
};
const base = arg('base', 'http://localhost:5312');
const browser = await chromium.launch({ executablePath: chrome(), args: ['--no-sandbox'] });
let bad = 0;
const say = (ok, what) => {
  if (!ok) bad++;
  console.log(`${ok ? 'ok  ' : 'OVER'} ${what}`);
};

async function run(
  name,
  { slow, budget, tv = false, by, turns = 90, path = `/guide/${encodeURIComponent(arg('scope', 'group:*'))}` },
) {
  if (!name.includes(arg('only', ''))) return;
  const context = await browser.newContext({
    viewport: tv ? { width: 1920, height: 1080 } : { width: 1440, height: 900 },
    serviceWorkers: 'block',
  });
  await context.addInitScript(
    (l) => localStorage.setItem('tl-look', l),
    // A weak screen is a lean one: it finds that out by itself after three long frames.
    JSON.stringify({ theme: 'dark', density: 'auto', tv, lean: slow > 1 }),
  );
  const password = arg('password');
  if (password) {
    const post = async (path, data) =>
      (await context.request.post(`${base}/api/${path}`, { headers: { Origin: base }, data })).json();
    const boot = await post('signin', { password, screen: 'Frames', kind: 'desktop' });
    if (boot.state === 'pick-profile') await post('profile', { id: boot.profiles[0].id });
  }
  const page = await context.newPage();
  await page.goto(`${base}${path}?room=frames`);
  await page.waitForSelector('.grid .row .title');
  await page.waitForTimeout(1500);
  const cdp = await context.newCDPSession(page);
  await cdp.send('Performance.enable');
  const now = await page.evaluate(() => {
    const turns = [];
    let x = 1;
    for (let n = 0; n < 41; n++) {
      const t = performance.now();
      for (let i = 0; i < 1e5; i++) x = (x * 48271) % 2147483647;
      turns.push((performance.now() - t) * 60);
    }
    return turns.sort((a, b) => a - b)[x === 0 ? 0 : 20];
  });
  await cdp.send('Emulation.setCPUThrottlingRate', { rate: Math.max(1, (slow * Number(arg('rest', 85))) / now) });
  await page.evaluate((check) => {
    window.frames = [];
    window.most = 0;
    window.blank = 0;
    const grid = document.querySelector('.grid');
    const look = (t) => {
      window.frames.push(t);
      window.going = requestAnimationFrame(look);
      if (!check) return; // looking costs time too, so the slowed runs only count
      const rows = grid.querySelectorAll('.row:not([hidden])');
      window.most = Math.max(window.most, rows.length);
      const top = grid.scrollTop;
      const high = rows[0]?.offsetHeight ?? 48;
      const here = new Set([...rows].map((r) => Math.round(parseFloat(r.style.top) / high)));
      for (let i = Math.floor(top / high); i < Math.floor((top + grid.clientHeight - 32) / high); i++)
        if (!here.has(i)) window.blank++;
    };
    requestAnimationFrame(look);
  }, slow === 1);
  const read = async () => {
    const { metrics } = await cdp.send('Performance.getMetrics');
    return Object.fromEntries(metrics.map((m) => [m.name, m.value]));
  };
  await page.mouse.move(tv ? 900 : 900, tv ? 800 : 500);
  const count = () => page.evaluate(() => window.frames.length);
  const turn = async (n, by) => {
    for (let i = 0; i < n; i++) {
      await page.mouse.wheel(...by(i));
      await page.evaluate(() => new Promise(requestAnimationFrame));
    }
  };
  const [z, f0] = [await read(), await count()];
  await turn(30, () => [0, 0]);
  const [y, f1] = [await read(), await count()];
  const still = ((y.TaskDuration - z.TaskDuration) * 1000) / (f1 - f0);
  await page.evaluate(() => (window.frames = []));
  const a = await read();
  await turn(turns, by);
  await page.waitForTimeout(300);
  const b = await read();
  const seen = await page.evaluate(() => {
    cancelAnimationFrame(window.going);
    const f = window.frames;
    const gaps = f
      .slice(1)
      .map((t, i) => t - f[i])
      .sort((x, y) => x - y);
    return {
      n: f.length,
      most: window.most,
      blank: window.blank,
      p95: gaps[Math.floor(gaps.length * 0.95)],
      boxes: document.querySelectorAll('.grid .box:not([hidden])').length,
      nodes: document.querySelectorAll('*').length,
    };
  });
  const ms = (k) => ((b[k] - a[k]) * 1000) / seen.n;
  // Everything on the page's own thread: script, style, layout, paint and handing it over.
  const work = ms('TaskDuration') - still;
  say(
    work <= budget,
    `${name}: ${work.toFixed(1)} of ${budget} ms a frame (script ${ms('ScriptDuration').toFixed(1)}, style ${ms('RecalcStyleDuration').toFixed(1)}, layout ${ms('LayoutDuration').toFixed(1)}; ${still.toFixed(1)} more for an empty one); frames ${seen.p95.toFixed(0)} ms apart at p95 here`,
  );
  if (slow === 1) {
    say(seen.blank === 0, `${name}: ${seen.blank} rows in sight that were not in the document`);
    say(
      seen.most <= 40,
      `${name}: ${seen.most} of 40 rows and ${seen.boxes} boxes in the document, ${seen.nodes} elements on the page`,
    );
  }
  await context.close();
}

const down = () => [0, 120];
const across = () => [90, 0];
const both = (i) => [i % 3 ? 40 : 0, 90];
const fly = () => [0, 900];
/** One row after another, the way a remote moves: the fastest a television is ever asked. */
const step = () => [0, 48];
await run('rows', { slow: 1, budget: 8, by: down });
await run('hours', { slow: 1, budget: 8, by: across });
await run('both ways', { slow: 1, budget: 8, by: both });
await run('flying', { slow: 1, budget: 8, by: fly });
await run('rows, weak', { slow: 6, budget: 16, by: step });
await run('hours, weak', { slow: 6, budget: 16, by: () => [30, 0] });
await run('rows, weak TV', { slow: 6, budget: 16, by: step, tv: true });
await browser.close();
process.exit(bad ? 1 : 0);
