/**
 * A robot walks the app. It opens every route and every page of Settings on a desk, a phone, a tablet and a TV, as a grown-up and as a
 * child, in both themes, and some of them in TV mode at a phone's width and at 960; then it presses around at random. lib/walk.ts has
 * what it looks for.
 *
 *   WALK_SEED=3,4 WALK_SECONDS=120 npx playwright test specs/walk.spec.ts -g random
 *
 * A seed decides the screen, the person and every press, and each step is written to steps.jsonl beside the test's results.
 * The same seed chooses the same again for as long as the pages come up the same; WALK_REPLAY=<steps.jsonl> with the seed
 * takes the written steps instead, whatever the pages do.
 */
import { expect, test as base } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { appendFile } from 'node:fs/promises';
import path from 'node:path';
import { root } from '../lib/paths.ts';
import { waitForPicture } from '../lib/picture.ts';
import { accounts } from '../lib/stack.ts';
import {
  type House,
  KID,
  openHouse,
  openScreen,
  reach,
  type Screen,
  type Size,
  SIZES,
  wander,
  Watch,
} from '../lib/walk.ts';

const test = base.extend<object, { house: House }>({
  // One house for all the pages that are only looked at.
  house: [
    async ({ browser }, use) => {
      const house = await openHouse(browser);
      try {
        await use(house);
        expect((await house.panel.state()).violations, 'second upstream connection').toBe(0);
      } finally {
        await house.stop();
      }
    },
    { scope: 'worker', timeout: 300_000 },
  ],
});

const source = (file: string) => readFileSync(path.join(root, 'web/src', file), 'utf8');
/** Every path of web/src/routes.ts. The pieces of the kit are not in the built app. */
const routes = [...source('routes.ts').matchAll(/path: '([^']+)'/g)]
  .map((m) => m[1]!)
  .filter((p) => !p.startsWith('/kit'));
const list = source('routes/settings/index.ts');
const sections = [
  ...list.slice(list.indexOf('const SECTIONS'), list.indexOf('\n];')).matchAll(/\bid: '([a-z]+)'/g),
].map((m) => m[1]!);
const shelves = [...source('routes/library/places.ts').matchAll(/\bid: '([a-z-]+)'/g)].map((m) => m[1]!);

/** An address for every route, with something behind it. */
function addresses(house: Pick<House, 'channel' | 'film' | 'show' | 'word'>): string[] {
  const k = encodeURIComponent;
  return [
    '/',
    '/guide',
    '/guide/fav',
    '/events',
    '/events/week',
    '/movies',
    '/movies/all',
    '/shows',
    '/shows/all',
    `/title/${k(house.film)}`,
    `/title/${k(house.show)}`,
    `/channel/${k(house.channel)}`,
    '/search',
    `/search?q=${house.word}`,
    '/library',
    ...shelves.map((s) => `/library/${s}`),
    '/settings',
    ...sections.map((s) => `/settings/${s}`),
    '/pair',
    // Last, so that the picture it starts does not go on behind the others.
    `/watch/${k(house.channel)}`,
  ];
}

test('every route and every page of Settings has an address the robot opens', () => {
  const all = addresses({ channel: 'c:x', film: 'm:x', show: 's:x', word: 'x' }).map((a) => a.split('?')[0]!);
  for (const route of routes) {
    const like = new RegExp(`^${route.replace(/\/:\w+\?/g, '(/[^/]+)?').replace(/:\w+\*?/g, '[^/]+')}$`);
    expect(
      all.some((a) => like.test(a)),
      `${route} has no address in walk.spec.ts`,
    ).toBe(true);
  }
  expect(sections.length).toBeGreaterThan(10);
  expect(shelves.length).toBeGreaterThan(5);
});

// A robot that sees nothing passes everything: each thing it looks for, put on a page of its own.
test('the robot sees what it is looking for', async ({ browser }) => {
  const context = await browser.newContext({ viewport: { width: 400, height: 600 } });
  const page = await context.newPage();
  const watch = new Watch(page, 400);
  const at = 'position:absolute;width:100px;height:40px';
  await page.route('http://walk.test/**', (route) =>
    route.request().url().endsWith('/api/no')
      ? route.fulfill({ status: 500, json: { error: { code: 'no', message: 'Nobody ever says this.' } } })
      : route.request().url().endsWith('/api/overtaken')
        ? route.fulfill({ status: 410, json: { error: { code: 'superseded', message: 'Nor this.' } } })
        : route.fulfill({
            contentType: 'text/html',
            body: `<main>
            <div style="width:60px;overflow:hidden;white-space:nowrap">A sentence that is cut off at the side</div>
            <p style="font-size:9px">Small words</p>
            <button style="${at};left:0;top:200px">One</button>
            <button style="${at};left:50px;top:220px">Two</button>
            <button style="width:40px;height:40px"></button>
            <div style="width:900px;height:4px"></div>
            <button class="t-label" style="width:80px;height:40px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis">Mark all as watched</button>
            <button class="button" style="width:120px"><span style="display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:1;overflow:hidden">Save the weekly schedule</span></button>
            <button class="chip" style="width:40px;overflow-wrap:anywhere">Documentary</button>
            <button class="button" style="width:40px;height:40px"><span style="position:absolute;width:1px;overflow:hidden;white-space:nowrap;clip-path:inset(50%)">Words for a reader alone</span></button>
            <script>fetch('/api/no'); fetch('/api/overtaken'); setTimeout(() => missing.thing)</script>
          </main>`,
          }),
  );
  await page.goto('http://walk.test/');
  await watch.settle();
  await watch.errors();
  await watch.layout();
  await watch.names();
  const kinds = [...new Set([...watch.problems].map((p) => p.split(':')[0]))].sort();
  expect(kinds).toEqual(['action', 'cut', 'error', 'over', 'small', 'unnamed', 'unsaid', 'wide']);
  // All three ways of cutting an action's words.
  const actions = [...watch.problems].filter((p) => p.startsWith('action')).join(' ');
  expect(actions).toContain('ellipsis');
  expect(actions).toContain('last lines');
  expect(actions).toContain('in two');
  // Words that only a screen reader gets, beside a drawing, are not cut off: they are not shown.
  expect(actions).not.toContain('reader alone');
  // What the page itself overtook needs no sentence.
  expect([...watch.problems].filter((p) => p.startsWith('unsaid') && p.includes('/api/overtaken'))).toEqual([]);
  await context.close();
});

/** Opens one page and looks at all of it, a window at a time. */
async function look(screen: Screen, url: string) {
  const { page, watch } = screen;
  await page.goto(url);
  await watch.all();
  for (let n = 0; n < 4; n++) {
    const more = await page.evaluate(() => {
      const was = scrollY;
      scrollBy(0, innerHeight * 0.8);
      return scrollY > was + 20;
    });
    if (!more) break;
    await watch.settle(2_000);
    await watch.layout();
  }
  await watch.errors();
}

for (const size of Object.keys(SIZES) as Size[])
  for (const who of [accounts.profile, KID])
    test(`every page on a ${size}, as ${who}`, async ({ browser, house }) => {
      test.setTimeout(900_000);
      const problems: string[] = [];
      for (const theme of ['dark', 'light'] as const) {
        const screen = await openScreen(browser, house, size, who, theme);
        try {
          for (const to of addresses(house)) {
            await look(screen, `${house.server.url}${to}`);
            // On the player the arrows change channel and volume, so there is nowhere for them to lead.
            if (size === 'tv' && theme === 'dark' && !to.startsWith('/watch/')) {
              await screen.page.goto(`${house.server.url}${to}`);
              await screen.watch.settle();
              await reach(screen);
              await screen.watch.errors();
            }
          }
          await expect(screen.page.locator('html')).toHaveAttribute('data-theme', theme);
        } finally {
          problems.push(...[...screen.watch.problems].map((p) => `${theme}: ${p}`));
          await screen.close();
        }
      }
      expect(problems).toEqual([]);
    });

// TV mode in other widths than the TV's own: a phone's window, where it keeps the phone's layout, and the narrowest
// television. A few addresses, those with the most beside each other. The names say which part of CI walks each.
for (const [on, size, width] of [
  ['a phone', 'phone', 390],
  ['a tv', 'tv', 960],
] as const)
  test(`TV mode on ${on}, ${width} wide`, async ({ browser, house }) => {
    test.setTimeout(600_000);
    const screen = await openScreen(browser, house, size, accounts.profile, 'dark', width);
    const k = encodeURIComponent;
    const some = [
      '/',
      '/guide',
      '/events',
      '/movies',
      `/title/${k(house.show)}`,
      `/channel/${k(house.channel)}`,
      `/search?q=${house.word}`,
      '/library',
      '/library/recordings',
      '/library/history',
      '/settings/screen',
    ];
    try {
      for (const to of some) {
        await look(screen, `${house.server.url}${to}`);
        await screen.page.goto(`${house.server.url}${to}`);
        await screen.watch.settle();
        await reach(screen);
        await screen.watch.errors();
      }
      expect([...screen.watch.problems]).toEqual([]);
      // What was walked was TV mode, in the layout that goes with the width.
      await expect(screen.page.locator('html[data-remote]')).toHaveCount(1);
      await expect(screen.page.locator('html[data-tv]')).toHaveCount(width < 960 ? 0 : 1);
    } finally {
      await screen.close();
    }
  });

// The player with its statistics open is at no address of its own, so the walk above never measures it.
for (const size of ['phone', 'tablet'] as const)
  test(`playback statistics have a place of their own on a ${size} held upright`, async ({ browser, house }) => {
    const screen = await openScreen(browser, house, size, accounts.profile, 'dark');
    const { page, watch } = screen;
    try {
      await page.goto(`${house.server.url}/watch/${encodeURIComponent(house.channel)}`);
      const stats = page.locator('aside:has(dl)');
      await waitForPicture(page);
      await page.keyboard.press('i');
      await expect(stats).toBeVisible();
      await watch.all();
      expect([...watch.problems]).toEqual([]);
      // The title leads to the channel, and Quality opens: a press gets to each.
      await page.locator('a.titles').click({ trial: true, timeout: 5_000 });
      await page.getByRole('button', { name: /quality/i }).click({ trial: true, timeout: 5_000 });
    } finally {
      await screen.close();
    }
  });

test('the door: signing in and saying who is watching, on every size', async ({ browser, house }) => {
  test.setTimeout(300_000);
  const problems: string[] = [];
  for (const [size, how] of Object.entries(SIZES)) {
    const { kind: _, ...options } = how;
    const context = await browser.newContext(options);
    const page = await context.newPage();
    const watch = new Watch(page, options.viewport.width);
    await page.goto(house.server.url);
    await expect(page.locator('input[type=password]')).toBeVisible();
    await watch.all();
    await page.locator('input[type=password]').fill('not the password');
    await page.locator('input[type=password]').press('Enter');
    await watch.all();
    await page.locator('input[type=password]').fill(accounts.password);
    await page.locator('input[type=password]').press('Enter');
    await expect(page.locator('input[type=password]')).toHaveCount(0);
    await watch.all();
    problems.push(...[...watch.problems].map((p) => `${size}: ${p}`));
    await context.close();
  }
  expect(problems).toEqual([]);
});

const seeds = (process.env.WALK_SEED ?? '1').split(',').map(Number);
const seconds = Number(process.env.WALK_SECONDS ?? 60);

for (const seed of seeds)
  test(`presses at random, seed ${seed}`, async ({ browser }, testInfo) => {
    test.setTimeout((seconds + 600) * 1_000);
    // Seeds 1 to 3, which CI walks, are a phone, a TV and a desk; 4 to 7 are the same sizes again for the child.
    const size = (['tablet', 'phone', 'tv', 'desk'] as const)[seed % 4]!;
    const who = Math.floor(seed / 4) % 2 ? KID : accounts.profile;
    const theme = seed % 5 === 0 ? 'light' : 'dark';
    const steps = testInfo.outputPath('steps.jsonl');
    await appendFile(steps, `${JSON.stringify({ seed, size, who, theme })}\n`);
    // A house of its own: the robot changes what it finds.
    const house = await openHouse(browser);
    try {
      const screen = await openScreen(browser, house, size, who, theme);
      const taken = await wander(screen, house, {
        seed,
        seconds,
        who,
        paths: addresses(house),
        steps,
        again: process.env.WALK_REPLAY,
      });
      await screen.watch.names();
      await screen.watch.errors();
      const problems = [...screen.watch.problems];
      await screen.close();
      testInfo.annotations.push({ type: 'walk', description: `${size}, ${who}, ${theme}: ${taken} steps` });
      console.log(`seed ${seed}: ${size}, ${who}, ${theme}: ${taken} steps, ${problems.length} problems; ${steps}`);
      expect((await house.panel.state()).violations, 'second upstream connection').toBe(0);
      expect(problems, `the steps are in ${steps}`).toEqual([]);
    } finally {
      await house.stop();
    }
  });
