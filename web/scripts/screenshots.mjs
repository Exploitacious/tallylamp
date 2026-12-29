// The pictures in README.md, made from the synthetic demo and nothing else: a fake provider, a fresh server, a
// household made up here, and Google Chrome at twice the size. Run it from the repository root with `make screenshots`,
// which builds the app first.
import { spawn } from 'node:child_process';
import { mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';
import { chrome } from './chrome.mjs';

const root = fileURLToPath(new URL('../../', import.meta.url));
const out = path.join(root, 'docs', 'shots');
const work = await mkdtemp(path.join(os.tmpdir(), 'tallylamp-shots-'));
const password = 'demo-house';
const key = 'demo-admin-key';
const children = [];

const sleep = (ms) => new Promise((done) => setTimeout(done, ms));

async function until(what, probe, ms = 180_000) {
  const end = Date.now() + ms;
  for (;;) {
    const got = await probe().catch(() => undefined);
    if (got) return got;
    if (Date.now() > end) throw new Error(`gave up waiting for ${what}`);
    await sleep(200);
  }
}

const freePort = () =>
  new Promise((done, fail) => {
    const s = net.createServer();
    s.once('error', fail);
    s.listen(0, '127.0.0.1', () => {
      const { port } = s.address();
      s.close(() => done(port));
    });
  });

function start(name, args, env) {
  const child = spawn(path.join(root, 'bin', name), args, { env, stdio: ['ignore', 'pipe', 'pipe'] });
  let text = '';
  const add = (b) => (text = (text + b).slice(-50_000));
  child.stdout.on('data', add);
  child.stderr.on('data', add);
  child.once('error', (e) => add(e.message));
  children.push(child);
  return { log: () => text };
}

// ---- the house ----

const panelPort = await freePort();
const panel = `http://127.0.0.1:${panelPort}`;
start(
  'fakepanel',
  ['-listen', `127.0.0.1:${panelPort}`, '-admin-key', key, '-share-live', '-limit-outside'],
  process.env,
);

const serverPort = await freePort();
const url = `http://127.0.0.1:${serverPort}`;
await until('the demo provider', async () => (await fetch(`${panel}/_panel/state`)).ok, 60_000);
const server = start('tallylamp', [], {
  PATH: process.env.PATH,
  HOME: work,
  TZ: process.env.TZ ?? 'America/New_York',
  TALLYLAMP_LISTEN: `127.0.0.1:${serverPort}`,
  TALLYLAMP_DATA: path.join(work, 'data'),
  TALLYLAMP_MEDIA: path.join(work, 'media'),
  TALLYLAMP_DEMO: '1',
  // The films are invented: how long they run is stated, or the table would be asked about real ones of the same name.
  TALLYLAMP_LENGTHS: 'The Tin Meridian=2;Small Hours in Vell=2',
  TALLYLAMP_PASSWORD: password,
  TALLYLAMP_PROFILE: 'Sam',
  TALLYLAMP_SOURCE_URL: panel,
  TALLYLAMP_SOURCE_USERNAME: 'demo',
  TALLYLAMP_SOURCE_PASSWORD: 'demo',
  TALLYLAMP_ENGINE_ADMIN_URL: panel,
  TALLYLAMP_ENGINE_ADMIN_KEY: key,
  TALLYLAMP_TV_USERNAME: 'tv',
  TALLYLAMP_TV_PASSWORD: 'tv',
});

await until('the server', async () => (await fetch(`${url}/api/health`)).ok, 60_000);

const control = async (what, query) => {
  const u = new URL(`/_panel/${what}`, panel);
  for (const [k, v] of Object.entries(query)) u.searchParams.set(k, v);
  const res = await fetch(u, { method: 'POST' });
  if (!res.ok) throw new Error(`fakepanel ${what}: ${res.status} ${await res.text()}`);
};

const browser = await chromium.launch({
  executablePath: chrome(),
  args: ['--autoplay-policy=no-user-gesture-required'],
});

/** A signed-in screen. look is what the app keeps per screen; scheme is evening (dark) or daylight (light). */
async function screen({ name, viewport, scheme = 'dark', phone = false, tv = false }) {
  const context = await browser.newContext({
    viewport,
    deviceScaleFactor: 2,
    isMobile: phone,
    hasTouch: phone,
    colorScheme: scheme,
    serviceWorkers: 'block',
  });
  const look = JSON.stringify({ theme: 'auto', density: 'auto', tv, lean: false });
  await context.addInitScript((l) => localStorage.setItem('tl-look', l), look);
  const call = async (method, route, data) => {
    const res = await context.request.fetch(`${url}/api/${route}`, {
      method,
      headers: { Origin: url },
      ...(data === undefined ? {} : { data }),
    });
    const text = await res.text();
    if (!res.ok()) throw new Error(`${method} ${route}: ${res.status()} ${text}`);
    return text ? JSON.parse(text) : undefined;
  };
  const boot = await call('POST', 'signin', { password, screen: name, kind: tv ? 'tv' : phone ? 'phone' : 'desktop' });
  if (boot.state === 'pick-profile') await call('POST', 'profile', { id: boot.profiles[0].id });
  const page = await context.newPage();
  page.on('pageerror', (e) => console.error(`${name}: ${e.message}`));
  return { context, page, call };
}

/** Everything that is going to be drawn is drawn: no placeholder, no picture half here. */
async function settled(page) {
  await page.waitForLoadState('networkidle', { timeout: 8_000 }).catch(() => undefined); // the event stream stays open
  await page
    .waitForFunction(() => [...document.images].every((i) => i.complete || i.loading === 'lazy'), undefined, {
      timeout: 15_000,
    })
    .catch(() => console.error('some pictures did not arrive in time'));
  await page.waitForTimeout(1_200);
}

async function open(s, to) {
  await s.page.goto(url + to);
  await s.page.getByRole('main').waitFor();
  await settled(s.page);
}

// ---- WebP, drawn by Chrome so that nothing has to be installed ----

const lab = await (await browser.newContext()).newPage();

/** Writes one picture, or several side by side, at most `width` pixels wide. */
async function save(name, pngs, width, { gap = 0, pad = 0, ground = 'transparent', radius = 0 } = {}) {
  const data = await lab.evaluate(
    async ([sources, width, gap, pad, ground, radius]) => {
      const pictures = await Promise.all(
        sources.map(async (s) => createImageBitmap(await (await fetch(`data:image/png;base64,${s}`)).blob())),
      );
      const inner = pictures.reduce((w, p) => w + p.width, 0) + gap * (pictures.length - 1);
      const full = { w: inner + 2 * pad, h: Math.max(...pictures.map((p) => p.height)) + 2 * pad };
      const k = Math.min(1, width / full.w);
      const canvas = new OffscreenCanvas(Math.round(full.w * k), Math.round(full.h * k));
      const g = canvas.getContext('2d');
      g.imageSmoothingQuality = 'high';
      g.scale(k, k);
      g.fillStyle = ground;
      g.fillRect(0, 0, full.w, full.h);
      let x = pad;
      for (const p of pictures) {
        g.save();
        g.beginPath();
        g.roundRect(x, pad, p.width, p.height, radius);
        g.clip();
        g.drawImage(p, x, pad);
        g.restore();
        x += p.width + gap;
      }
      const blob = await canvas.convertToBlob({ type: 'image/webp', quality: 0.82 });
      const bytes = new Uint8Array(await blob.arrayBuffer());
      let text = '';
      for (let i = 0; i < bytes.length; i += 32_768) text += String.fromCharCode(...bytes.subarray(i, i + 32_768));
      return btoa(text);
    },
    [pngs.map((p) => p.toString('base64')), width, gap, pad, ground, radius],
  );
  const file = path.join(out, `${name}.webp`);
  const bytes = Buffer.from(data, 'base64');
  await writeFile(file, bytes);
  console.log(`${path.relative(root, file)}  ${Math.round(bytes.length / 1024)} KB`);
}

const shot = async (name, page, width = 1920) => save(name, [await page.screenshot()], width);

try {
  await mkdir(out, { recursive: true });
  const desk = { name: 'Desk', viewport: { width: 1440, height: 900 } };
  const seed = await screen(desk);
  await until('the catalog', async () => (await seed.call('GET', 'boot')).catalog.state === 'ready');

  // ---- what a household that has used it for a while looks like ----

  const caps = { mse: true, maxHeight: 1080 };
  const watched = async (to, at) => {
    const s = await seed.call('POST', 'play', { target: { key: to }, caps, quality: 'auto' });
    await seed.call('POST', `play/${s.id}/beat`, { seq: 1, pos: at(s), state: 'playing', played: 5 });
    await seed.call('DELETE', `play/${s.id}`);
  };
  const scope = async (id, n) => (await seed.call('GET', `guide?scope=${id}&limit=40&hours=4`)).channels.slice(0, n);
  const favorites = [];
  for (const [id, n] of [
    ['news', 2],
    ['sport', 2],
    ['film', 1],
    ['kids', 1],
    ['docs', 1],
  ]) {
    for (const row of await scope(id, n)) favorites.push(row.key);
  }
  for (const k of favorites) await seed.call('PUT', `favorites/${encodeURIComponent(k)}`, {});
  for (const k of favorites.slice(0, 3).reverse()) await watched(k, () => Math.floor(Date.now() / 1000));

  const shelves = await seed.call('GET', 'shelves/films');
  const films = [...new Map(shelves.flatMap((r) => r.cards).map((c) => [c.key, c])).values()].filter((c) => c.poster);
  let begun = 0;
  for (const card of films) {
    if (begun === 4) break;
    try {
      await watched(card.key, (s) => Math.round((s.duration || 5400) * (0.2 + 0.17 * begun)));
      begun++;
    } catch (err) {
      console.error(`not begun: ${card.title}: ${err.message}`);
    }
  }
  const shows = await seed.call('GET', 'shelves/shows');
  for (const card of shows.flatMap((r) => r.cards).slice(0, 5)) {
    await seed.call('PUT', `watchlist/${encodeURIComponent(card.key)}`, {});
  }
  // The title page shown: one film of the demo, which is the same on every run. A title's plot and wide art are asked of
  // the provider when somebody opens it, so ask now.
  const lead = films.find((c) => c.title === 'The Cellar of Lorna Dalloway') ?? films[0];
  await until(
    'the details of a film',
    async () => (await seed.call('GET', `titles/${encodeURIComponent(lead.key)}`)).title.plot,
  );
  const tune = (await scope('docs', 3)).at(-1);
  // The television in the living room is on.
  const [on] = await scope('news', 1);
  const detail = await seed.call('GET', `channels/${encodeURIComponent(on.key)}`);
  const source = detail.channel.variants[0].source;
  // The films above are still coming in, and there is one connection.
  await until('the line', () => control('hold', { source, name: 'Living room TV' }).then(() => true));
  await until('the house to see the TV', async () => (await seed.call('GET', 'line')).state !== 'free', 60_000);
  const { unnamed } = await seed.call('GET', 'line');
  if (unnamed) await seed.call('POST', 'house/device', { addr: unnamed.addr, name: 'Living room TV' });
  // The theme goes with the person: here it follows the screen.
  await seed.call('PUT', 'prefs', { ...(await seed.call('GET', 'prefs')), theme: 'auto' });
  await seed.context.close();

  // ---- evening and daylight on a desk ----

  for (const [theme, scheme] of [
    ['evening', 'dark'],
    ['daylight', 'light'],
  ]) {
    const s = await screen({ ...desk, scheme });
    await open(s, '/');
    await shot(`home-${theme}`, s.page);
    await open(s, '/guide');
    await shot(`guide-${theme}`, s.page);
    await s.context.close();
  }
  {
    const s = await screen(desk);
    await open(s, '/events');
    await shot('events-evening', s.page);
    await open(s, `/title/${encodeURIComponent(lead.key)}`);
    await shot('title-evening', s.page);
    // Somebody wants something else while the TV has the line.
    await open(s, '/');
    await s.page.goto(`${url}/channel/${encodeURIComponent(tune.key)}`);
    await settled(s.page);
    await s.page
      .getByRole('main')
      .getByRole('button', { name: /^Watch/ })
      .first()
      .click();
    await s.page.locator('dialog[open]').waitFor();
    await s.page.waitForTimeout(600);
    await shot('line-evening', s.page);
    await s.context.close();
  }

  // ---- across the room ----

  {
    const s = await screen({ name: 'Den TV', viewport: { width: 1920, height: 1080 }, tv: true });
    await open(s, '/');
    await shot('tv-evening', s.page);
    await s.context.close();
  }

  // ---- phones ----

  const phones = [];
  for (const [to, scheme] of [
    ['/', 'dark'],
    ['/guide', 'light'],
    ['/events', 'dark'],
    [`/title/${encodeURIComponent(lead.key)}`, 'light'],
  ]) {
    const s = await screen({ name: 'Phone', viewport: { width: 390, height: 844 }, phone: true, scheme });
    await open(s, to);
    phones.push(await s.page.screenshot());
    await s.context.close();
  }
  await save('phones', phones, 1920, { gap: 48, radius: 56 });

  // ---- the tuning card ----

  await control('release', {});
  {
    const s = await screen(desk);
    await sleep(3_000); // the house sees that the TV has gone; anything still coming in for later gives way
    await control('config', { firstByteMs: 9_000 });
    await s.page.goto(`${url}/channel/${encodeURIComponent(tune.key)}`);
    await settled(s.page);
    await s.page
      .getByRole('main')
      .getByRole('button', { name: /^Watch/ })
      .first()
      .click();
    await s.page.waitForTimeout(2_600); // the card with its bars filling, before it says what is slow
    await shot('tuning-evening', s.page);
    await s.context.close();
  }
} catch (err) {
  console.error(server.log().split('\n').slice(-30).join('\n'));
  throw err;
} finally {
  await browser.close();
  for (const child of children) child.kill('SIGTERM');
  await Promise.all(
    children.map((c) => (c.exitCode === null && c.signalCode === null ? new Promise((d) => c.once('exit', d)) : null)),
  );
  await rm(work, { recursive: true, force: true });
}
