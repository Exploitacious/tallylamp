// How fast the app opens again, opens the guide and answers a remote, on a running house, and how much work that is. With two addresses
// the two are measured in turn within the same minutes, which is the only fair way to compare them on a machine that is also doing
// something else.
//   node scripts/speed.mjs --base http://tv.local:9292 --password "..." [--against http://other:9292] [--rounds 7]
//                          [--only desktop,phone,tv,weak] [--what reopen,guide,shelf] [--rest 85]
// How to read it: docs/PERFORMANCE.md. `best` is the machine's floor and is held against the budget; the work and the requests do not
// depend on how busy the machine is. Exits 1 when a best run is over budget.
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { chromium } from 'playwright-core';
import { chrome } from './chrome.mjs';

const arg = (name, or) => {
  const i = process.argv.indexOf(`--${name}`);
  return i < 0 ? or : process.argv[i + 1];
};
const bases = [arg('base', 'http://127.0.0.1:9292'), arg('against')].filter(Boolean);
const rounds = Number(arg('rounds', 7));
const only = arg('only');
const what = arg('what', 'reopen guide shelf');
const FRAMES = {
  desktop: { slow: 1, reopen: 150, guide: 150, shelf: 50, context: { viewport: { width: 1440, height: 900 } } },
  phone: {
    slow: 2,
    reopen: 200,
    guide: 300,
    context: { viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true },
  },
  tv: { slow: 4, reopen: 400, guide: 600, shelf: 50, context: { viewport: { width: 1920, height: 1080 } }, tv: true },
  weak: { slow: 6, reopen: 400, guide: 600, shelf: 50, context: { viewport: { width: 1920, height: 1080 } }, tv: true },
};
const wait = (ms) => new Promise((done) => setTimeout(done, ms));
const mid = (a) => [...a].sort((x, y) => x - y)[Math.floor(a.length / 2)];

/** Runs in the page before anything of ours: when the first thing somebody can press was on the glass. */
function watchFirst() {
  window.speed = {};
  // Found at the start of a frame, it is drawn in that frame.
  const look = () => {
    if (document.querySelector('main .lead button, main [data-item]'))
      setTimeout(() => (window.speed.first ??= performance.now()));
    else requestAnimationFrame(look);
  };
  requestAnimationFrame(look);
}
/** A fixed piece of work, in milliseconds: how fast this machine is at this moment. The middle of many short turns. */
const unit = (page) =>
  page.evaluate(() => {
    const turns = [];
    let x = 1;
    for (let n = 0; n < 41; n++) {
      const t = performance.now();
      for (let i = 0; i < 1e5; i++) x = (x * 48271) % 2147483647;
      turns.push((performance.now() - t) * 60);
    }
    return turns.sort((a, b) => a - b)[x === 0 ? 0 : 20];
  });
/** The same piece on this machine with nothing else to do. A slowed run is slowed from there, not from however busy it is now. */
const REST = Number(arg('rest', 85));

/** A browser with a disk, as people have: compiled scripts are kept there from one visit to the next. */
async function enter(base, f) {
  const dir = mkdtempSync(join(tmpdir(), 'speed-'));
  const context = await chromium.launchPersistentContext(dir, {
    executablePath: chrome(),
    args: ['--no-sandbox'],
    ...f.context,
  });
  await context.addInitScript(
    (l) => localStorage.getItem('tl-look') ?? localStorage.setItem('tl-look', l),
    JSON.stringify({ theme: 'dark', density: 'auto', ...(f.tv ? { tv: true, lean: true } : {}) }),
  );
  await context.addInitScript(watchFirst);
  const post = async (path, data) =>
    (await context.request.post(`${base}/api/${path}`, { headers: { Origin: base }, data })).json();
  const boot = await post('signin', { password: arg('password', ''), screen: 'Speed', kind: 'desktop' });
  if (boot.state === 'pick-profile') await post('profile', { id: boot.profiles[0].id });
  // A few times, so that the service worker is in, the last answers are kept and the scripts are compiled.
  for (let i = 0; i < 3; i++) {
    const page = await context.newPage();
    await page.goto(base);
    await wait(4000);
    await page.close();
  }
  return { context, leave: () => context.close().then(() => rmSync(dir, { recursive: true, force: true })) };
}

async function once(context, base, f) {
  const page = await context.newPage();
  const asked = [];
  page.on('request', (r) => asked.push([new URL(r.url()).pathname, Date.now()]));
  const cdp = await context.newCDPSession(page);
  await cdp.send('Performance.enable');
  const now = await unit(page);
  await cdp.send('Emulation.setCPUThrottlingRate', { rate: Math.max(1, (f.slow * REST) / now) });
  const read = async () =>
    Object.fromEntries((await cdp.send('Performance.getMetrics')).metrics.map((m) => [m.name, m.value]));
  const spent = (a, b) =>
    Object.fromEntries(
      ['Script', 'RecalcStyle', 'Layout', 'Task']
        .map((k) => [k, (b[`${k}Duration`] - a[`${k}Duration`]) * 1000])
        .concat([['layouts', b.LayoutCount - a.LayoutCount]]),
    );
  const zero = await read();
  const began = Date.now();
  await page.goto(base, { waitUntil: 'commit' });
  // Asked afterwards: a question from outside costs the page more than some of its own work.
  await wait(900 + 300 * f.slow);
  const first = await page.evaluate(() => window.speed.first);
  const kinds = (test) => asked.filter(([p]) => test.test(p)).length;
  const out = {
    unit: now,
    reopen: first,
    early: asked.filter(([, at]) => at - began <= first + 20).length,
    code: kinds(/\/assets\/.*\.js$/),
    api: kinds(/\/api\//),
    opened: spent(zero, await read()),
  };
  const box = (sel, text) =>
    page.evaluate(
      ([sel, text]) => {
        const el = [...document.querySelectorAll(sel)].find((x) => !text || x.textContent.trim() === text);
        const r = el?.getBoundingClientRect();
        return r && { x: r.x + r.width / 2, y: r.y + r.height / 2 };
      },
      [sel, text],
    );
  if (what.includes('shelf') && f.shelf) {
    // Along the first shelf with the arrow key, each press after the last one has settled.
    await wait(1500);
    await page.evaluate(() => document.querySelector('.shelf [data-item]')?.focus());
    await page.evaluate(() => {
      window.speed.keys = [];
      addEventListener(
        'keydown',
        () => {
          const t = performance.now();
          requestAnimationFrame(() => setTimeout(() => window.speed.keys.push(performance.now() - t)));
        },
        true,
      );
    });
    const a = await read();
    for (let i = 0; i < 7; i++) {
      await page.keyboard.press('ArrowRight');
      await wait(320);
    }
    const keys = await page.evaluate(() => window.speed.keys);
    out.shelf = mid(keys);
    out.pressed = spent(a, await read());
  }
  if (what.includes('guide')) {
    // Everything that loads by itself has. The mouse or the ring rests on the link before it is pressed; a finger does not.
    await wait(f.tv ? 1500 : 6000);
    const at = await box('nav a', 'Guide');
    if (f.tv) await page.evaluate(() => [...document.querySelectorAll('nav a')][1].focus());
    else if (!f.context.hasTouch) await page.mouse.move(at.x, at.y);
    if (!f.context.hasTouch) await wait(300 + 100 * f.slow);
    const a = await read();
    await page.evaluate(() => {
      const link = [...document.querySelectorAll('nav a')].find((x) => x.textContent.trim() === 'Guide');
      const t = performance.now();
      link.click();
      const look = () =>
        document.querySelector('.grid .row .title, .list [data-item]')
          ? setTimeout(() => (window.speed.guide = performance.now() - t))
          : requestAnimationFrame(look);
      requestAnimationFrame(look);
    });
    await wait(900 + 250 * f.slow);
    out.guide = (await page.evaluate(() => window.speed.guide)) ?? NaN;
    out.guided = spent(a, await read());
  }
  await page.close();
  return out;
}

let bad = 0;
for (const [name, f] of Object.entries(FRAMES)) {
  if (only && !only.split(',').includes(name)) continue;
  const places = [];
  for (const base of bases) places.push(await enter(base, f));
  const runs = bases.map(() => []);
  for (let n = 0; n < rounds; n++)
    for (const [i, base] of bases.entries()) runs[i].push(await once(places[i].context, base, f));
  for (const part of ['reopen', 'shelf', 'guide']) {
    if (!what.includes(part) || !f[part]) continue;
    for (const [i, base] of bases.entries()) {
      const of = (fn) => runs[i].map(fn);
      const best = Math.min(...of((r) => r[part]));
      const least = (k, sum) => Math.min(...of((r) => r[sum][k])).toFixed(0);
      const sum = { reopen: 'opened', shelf: 'pressed', guide: 'guided' }[part];
      if (i === 0 && !(best <= f[part])) bad++;
      const asked =
        part === 'reopen'
          ? `${mid(of((r) => r.early))} requests before it, ${mid(of((r) => r.code))} scripts and ${mid(of((r) => r.api))} answers in all; `
          : '';
      console.log(
        `${best <= f[part] ? 'ok  ' : 'OVER'} ${name.padEnd(8)}${part.padEnd(7)}best ${best.toFixed(0)}, middle ${mid(of((r) => r[part])).toFixed(0)} of ${f[part]} ms | ${asked}work ${least('Task', sum)} ms: script ${least('Script', sum)}, style ${least('RecalcStyle', sum)}, layout ${least('Layout', sum)} in ${mid(of((r) => r[sum].layouts))} | ${base}`,
      );
    }
  }
  const drag = runs.flat().map((r) => r.unit);
  console.log(
    `     the machine: ${mid(drag).toFixed(0)} ms for the fixed piece of work, ${REST} at rest; ${name} is slowed ${f.slow} times from there`,
  );
  for (const p of places) await p.leave();
}
process.exit(bad ? 1 : 0);
