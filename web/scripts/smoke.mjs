// Drives the built app in Chrome against the mock, with real playback: what unit tests cannot see. It starts and stops its own
// server. `npm run build` first.
//   npm run smoke            all of it
//   npm run smoke -- nav     one part: play, nav, layers, search, library, wall, title, enter, settings, taste, offline, or one
//                            of the player's: live, film, trouble, around, touch, remote, quiet
import { spawn } from 'node:child_process';
import { createServer } from 'node:net';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';
import { chrome } from './chrome.mjs';
import { playerParts } from './smoke-player.mjs';

const root = fileURLToPath(new URL('..', import.meta.url));
const port = await new Promise((done) => {
  const s = createServer().listen(0, '127.0.0.1', () => {
    const { port } = s.address();
    s.close(() => done(port));
  });
});
const base = `http://127.0.0.1:${port}`;
const server = spawn(
  process.execPath,
  [
    'node_modules/vite/bin/vite.js',
    'preview',
    '--mode',
    'mock',
    '--host',
    '127.0.0.1',
    '--port',
    String(port),
    '--strictPort',
    '--bypass-lock',
  ],
  {
    cwd: root,
    env: { ...process.env, MOCK_NOW: '2026-12-22T20:10:00' },
    stdio: ['ignore', 'ignore', 'inherit'],
  },
);
const wait = (ms) => new Promise((done) => setTimeout(done, ms));
/** Until it is true, or the deadline: nothing here waits without an end. */
async function until(what, fn, ms = 8000) {
  const end = Date.now() + ms;
  for (;;) {
    const v = await fn();
    if (v) return v;
    if (Date.now() > end) throw new Error(`never happened: ${what}`);
    await wait(60);
  }
}
let passed = 0;
function ok(what, yes, seen) {
  if (!yes) throw new Error(`${what}${seen === undefined ? '' : `: ${JSON.stringify(seen)}`}`);
  passed++;
}

const browser = await chromium.launch({
  executablePath: chrome(),
  args: ['--autoplay-policy=no-user-gesture-required'],
});
/** The same browser with its own idea of sound: none before a press. */
let hushed;
const strict = async () =>
  (hushed ??= await chromium.launch({
    executablePath: chrome(),
    args: ['--autoplay-policy=document-user-activation-required'],
  }));
const VIEW = {
  desktop: { viewport: { width: 1440, height: 900 } },
  phone: { viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true },
  tv: { viewport: { width: 1920, height: 1080 } },
};
/** What was open when something failed: `SHOT=file.png` keeps a picture of it. */
let last;
async function open(frame, room, { direct = false, quiet = false } = {}) {
  const context = await (quiet ? await strict() : browser).newContext({
    ...VIEW[frame],
    serviceWorkers: direct ? 'allow' : 'block',
  });
  await context.addInitScript(
    (l) => localStorage.getItem('tl-look') ?? localStorage.setItem('tl-look', l),
    JSON.stringify({ theme: 'dark', density: 'auto', tv: frame === 'tv', lean: false }),
  );
  if (!direct) {
    // Past Chrome's own network code, which drops everything when an interface of this machine changes. Containers do that.
    await context.route(
      (u) => !u.pathname.endsWith('/api/stream'),
      async (r) => {
        try {
          await r.fulfill({ response: await r.fetch({ timeout: 60_000 }) });
        } catch {
          await r.abort().catch(() => undefined); // the page went on without it
        }
      },
    );
  }
  const page = await context.newPage();
  last = page;
  const errors = [];
  page.on('pageerror', (e) => errors.push(String(e.stack ?? e)));
  const go = async (path, mock = '') => {
    await page.goto(`${base}${path}${path.includes('?') ? '&' : '?'}room=${room}${mock ? `&mock=${mock}` : ''}`);
    await page.waitForSelector('main [data-item], main h1', { state: 'attached' });
    await wait(400);
  };
  const focus = () =>
    page.evaluate(
      () =>
        document.activeElement?.getAttribute('data-fk') ??
        document.activeElement?.textContent?.trim().slice(0, 40) ??
        '',
    );
  const video = () =>
    page.evaluate(() => {
      const v = document.querySelector('video');
      return (
        v && {
          at: v.currentTime,
          paused: v.paused,
          wide: v.videoWidth,
          shown: v.getVideoPlaybackQuality().totalVideoFrames,
        }
      );
    });
  const press = async (...keys) => {
    for (const k of keys) {
      await page.keyboard.press(k);
      await wait(90);
    }
    await wait(350);
  };
  const close = async () => {
    ok('no error on the page', errors.length === 0, errors);
    await context.close();
  };
  return { page, go, focus, video, press, close, context, base };
}

const parts = {
  async play() {
    const { page, go, video, close } = await open('desktop', 'smoke-play');
    await go('/', 'line:free,tune:900');
    await page.locator('a[data-fk="c:us:fieldhouse"]').first().click();
    await until('the tuning card', () => page.locator('.tuning .name', { hasText: 'Fieldhouse' }).count());
    await until('a moving picture', async () => {
      const v = await video();
      return v && !v.paused && v.wide > 0 && v.shown > 5;
    });
    await until('the card is gone', async () => (await page.locator('.tuning').count()) === 0);
    const before = await video();
    await page.goBack();
    await until('the small picture', () => page.locator('.host.slot').count());
    await wait(900);
    const after = await video();
    ok('the picture went on through the change of page', after.at > before.at && !after.paused, [before, after]);
    // Another channel while it plays, then back to the first with one key.
    await page.locator('a[data-fk="c:us:meridian-news"]').first().click();
    await until('the second channel', () => page.evaluate(() => document.title.startsWith('Meridian')));
    await until('its picture', async () => (await page.locator('.tuning').count()) === 0 && !(await video()).paused);
    await page.keyboard.press('z');
    await until('the last channel', () => page.evaluate(() => document.title.startsWith('Fieldhouse')));
    await page.keyboard.press('Escape');
    await wait(300);

    // A film from where it was left, and its place kept when it is closed.
    await go('/', 'line:free,tune:300');
    await page.locator('section:has(h2:has-text("Continue watching")) a[data-fk^="m:glass-weather"]').click();
    await until('the film', async () => {
      const v = await video();
      return v && v.shown > 5 && v.at > 600;
    });
    // The picture can be here before the page around it, and before it has gone to its place.
    await until('its page', () => page.locator('main.bare .page').count());
    await until('its place', async () => (await video()).at > 2280);
    const from = (await video()).at;
    await page.keyboard.press('l');
    await until('30 seconds ahead', async () => {
      const { at } = await video();
      return at > from + 20;
    });
    const left = (await video()).at;
    await page.keyboard.press('Escape');
    await until('the small picture', () => page.locator('.host.slot').count());
    await page.locator('.corner .set').hover();
    await page.locator('.over button[aria-label="Stop"]').click();
    await wait(500);
    const kept = await page.evaluate(
      async () =>
        (await (await fetch('api/library')).json()).continue.find((c) => c.key.startsWith('m:glass-weather'))?.progress
          .pos,
    );
    ok('the place was kept', Math.abs(kept - left) < 6, { kept, left });

    // Someone else has the line: a question, not an error.
    await go('/', 'line:kitchen');
    await page.locator('a[data-fk="c:us:meridian-news"]').first().click();
    await until('the question', () => page.locator('dialog[open]', { hasText: 'Mila is watching' }).count());
    await page.goBack();
    await until('home again', () => page.evaluate(() => location.pathname === '/'));
    // The provider does not answer.
    await go('/', 'line:free,media:fail');
    await page.locator('a[data-fk="c:us:meridian-news"]').first().click();
    await until(
      'the sentence',
      () => page.locator('.tuning', { hasText: "The provider isn't answering." }).count(),
      9000,
    );
    await close();
  },

  async nav() {
    const tv = await open('tv', 'smoke-tv');
    await tv.go('/', 'line:free');
    await until('focus on what leads', async () => (await tv.focus()) === 'lead');
    await tv.press('ArrowDown');
    await until('the first tile under it', async () => (await tv.focus()).startsWith('c:us:'));
    await tv.press('ArrowRight', 'ArrowRight');
    const third = await tv.focus();
    await tv.press('ArrowDown', 'ArrowDown', 'ArrowDown');
    ok('down reaches other rows', (await tv.focus()) !== third);
    await tv.press('ArrowUp', 'ArrowUp', 'ArrowUp');
    ok('a row remembers its place', (await tv.focus()) === third, await tv.focus());
    await tv.press('ArrowUp');
    ok('up again is what leads', (await tv.focus()) === 'lead', await tv.focus());
    await tv.press('ArrowUp');
    ok('and then the bar', (await tv.focus()) === 'Home', await tv.focus());
    await tv.press('ArrowDown');
    ok('down comes back to where it was', (await tv.focus()) === 'lead', await tv.focus());
    await tv.press('ArrowDown');
    ok('and further down to the tile', (await tv.focus()) === third, await tv.focus());
    await tv.page.keyboard.down('Enter');
    await wait(700);
    await tv.page.keyboard.up('Enter');
    await until('a held OK opens the menu', () => tv.page.locator('dialog.menu[open]').count());
    await tv.press('Escape');
    ok('and Back closes it', (await tv.page.locator('dialog[open]').count()) === 0 && (await tv.focus()) === third);
    // No keyboard was seen: letters to press, the answers beside them.
    await tv.page.locator('header button[aria-label="Search"]').click();
    await until('the letters', async () => (await tv.focus()) === 'a');
    await tv.press('ArrowRight', 'ArrowRight', 'Enter', 'ArrowDown', 'Enter');
    await until('two letters typed', () => tv.page.locator('.typed', { hasText: 'ci' }).count());
    await tv.press('Escape');
    ok('Back leaves the search', (await tv.page.locator('dialog[open]').count()) === 0);
    await tv.close();

    const desk = await open('desktop', 'smoke-wall');
    await desk.go('/movies/all');
    await desk.page.mouse.wheel(0, 6000);
    await wait(700);
    const link = desk.page.locator('main a[data-fk]').nth(14);
    const key = await link.getAttribute('data-fk');
    await link.click();
    await until('the title page', () => desk.page.evaluate(() => location.pathname.startsWith('/title/')));
    // The address changes with the press, the page a moment later.
    await until('a new page starts at its top', () => desk.page.evaluate(() => scrollY === 0));
    await wait(400);
    await desk.page.goBack();
    await until('the wall where it was', () =>
      desk.page.evaluate(() => location.pathname === '/movies/all' && scrollY > 3000),
    );
    await until('the same poster in focus', async () => (await desk.focus()) === key);
    await desk.press('ArrowDown');
    ok('arrows go on from there', (await desk.focus()) !== key && (await desk.focus()).startsWith('m:'));
    await desk.close();
  },

  async layers() {
    const { page, go, press, close } = await open('phone', 'smoke-layers');
    await go('/', 'line:tv');
    const depth = await page.evaluate(() => history.length);
    await page.getByRole('button', { name: /What the house/ }).click();
    await until('the house sheet', () => page.locator('dialog[open]').count());
    await page.goBack();
    await until('Back closes the sheet', async () => (await page.locator('dialog[open]').count()) === 0);
    ok('and stays on the page', await page.evaluate(() => location.pathname === '/'));
    await page.getByRole('button', { name: /people, look/ }).click();
    await until('the person sheet', () => page.locator('dialog[open]').count());
    await page.getByRole('button', { name: 'Settings', exact: true }).click();
    await until('settings', () => page.evaluate(() => location.pathname === '/settings'));
    await page.goBack();
    await until('one Back returns home', () => page.evaluate(() => location.pathname === '/'));
    ok('nothing piles up in the history', (await page.evaluate(() => history.length)) <= depth + 2);
    await press('h', 'Escape', 'h', 'Escape');
    ok(
      'opening and closing fast leaves nothing behind',
      (await page.locator('dialog[open]').count()) === 0 && (await page.evaluate(() => location.pathname === '/')),
    );
    await close();
  },

  /** Filters live in the address, Back finds the same wall, and a letter leads to its place among 100,000. */
  async wall() {
    const { page, go, close, press } = await open('desktop', 'smoke-wall');
    await go('/movies/all', 'big:1');
    const total = () => page.locator('h1').textContent();
    await until('the count', async () => /^[\d,]+ movies/.test(await total()));
    const all = await total();
    await page.getByRole('button', { name: 'Genre' }).click();
    await page.getByRole('menuitemradio', { name: /^Crime/ }).click();
    await until('crime only', async () => /crime movies/.test(await total()));
    ok('the filter is in the address', page.url().includes('genre=crime'), page.url());
    await page.getByRole('button', { name: 'Sort' }).click();
    await page.getByRole('menuitemradio', { name: 'A to Z' }).click();
    const rail = page.getByRole('slider', { name: 'Jump to a letter' });
    await until('the letters', () => rail.count());
    await rail.focus();
    for (let i = 0; i < 12; i++) await press('ArrowDown');
    const letter = await rail.getAttribute('aria-valuetext');
    // The letter starts somewhere in the first row that can be seen.
    await until('posters of that letter', async () => {
      const row = await page.evaluate(() => {
        const under = document.querySelector('.filters').getBoundingClientRect().bottom;
        const all = [...document.querySelectorAll('.cell .title')].map((t) => [
          t.getBoundingClientRect().top,
          t.textContent,
        ]);
        const top = Math.min(...all.map(([y]) => y).filter((y) => y > under));
        return all.filter(([y]) => Math.abs(y - top) < 4).map(([, t]) => t);
      });
      return row.some((t) => t.replace(/^(?:The|An?) /, '').startsWith(letter));
    });
    await wait(300);
    // One that is whole on screen, so the click itself does not scroll.
    const { key, at } = await until('a row that is whole on screen', () =>
      page.evaluate(() => {
        const under = document.querySelector('.filters').getBoundingClientRect().bottom;
        const whole = [...document.querySelectorAll('.cell a[data-item]')].filter((el) => {
          const r = el.getBoundingClientRect();
          return r.top > under && r.bottom < innerHeight;
        });
        return whole[2] && { key: whole[2].dataset.fk, at: scrollY };
      }),
    );
    await page.locator(`.cell a[data-fk="${key}"]`).click();
    await until('its page', () => page.locator('.stage h1').count());
    await page.goBack();
    await until('the same place', () => page.evaluate((y) => Math.abs(scrollY - y) < 4, at));
    await until('the same movie has the focus', () =>
      page.evaluate((k) => document.activeElement?.getAttribute('data-fk') === k, key),
    );
    await page
      .getByRole('button', { name: 'Clear all' })
      .or(page.getByRole('button', { name: /^Genre: / }))
      .first()
      .click();
    const any = page.getByRole('menuitemradio', { name: 'Any genre' });
    if (await any.count()) await any.click();
    await until('all of them again', async () => (await total()) === all);
    await close();
  },

  /** What the big button says, marks with Undo, details that come late without a jump, and bringing a movie in. */
  async title() {
    const { page, go, close } = await open('desktop', 'smoke-title');
    const main = () => page.locator('.do .main').textContent();
    await go('/title/s:cold-harbor-2025', 'line:free,details:900,fetch:4000');
    ok('no promise before the episodes are here', /Finding/.test(await main()), await main());
    const where = () => page.evaluate(() => document.querySelector('.do').getBoundingClientRect().top);
    const before = await where();
    await until('the episodes', async () => /Resume S2 E4/.test(await main()));
    ok('nothing jumped when they came', Math.abs((await where()) - before) < 2, { before, after: await where() });
    ok(
      'it opens on the season and folds what was watched',
      (await page.locator('.fold').textContent()).includes('1 to 3'),
    );

    const row = (n) => page.locator('.row', { has: page.locator(`[data-fk$="/2/${n}"]`) });
    await row(6)
      .getByRole('button', { name: /^More for/ })
      .click();
    await page.getByRole('menuitem', { name: /up to here/ }).click();
    await until('the next one moved on', async () => /Play S2 E7/.test(await main()));
    await page.getByRole('button', { name: 'Undo' }).click();
    await until('and back', async () => /S2 E4/.test(await main()));
    await page.getByRole('tab', { name: 'Season 1' }).click();
    ok('the season is in the address', page.url().includes('season=1'), page.url());
    const season = () => page.locator('.head').innerText();
    await page.getByRole('button', { name: 'Mark all as watched' }).click();
    await until('a whole season', async () => /all watched/.test(await season()));

    await go('/title/m:copper-2026', 'details:0');
    const listed = () => page.getByRole('button', { name: 'Watchlist', exact: true }).getAttribute('aria-pressed');
    const was = await listed();
    await page.getByRole('button', { name: 'Watchlist', exact: true }).click();
    await until('on the list, or off it', async () => (await listed()) !== was);
    ok(
      'the server knows',
      await until('it says so', () =>
        page.evaluate(
          async (w) => String((await (await fetch('api/titles/m:copper-2026')).json()).card.listed ?? false) !== w,
          was,
        ),
      ),
    );
    await go('/title/m:the-quiet-harbor-2024', 'details:0');
    await page.getByRole('button', { name: 'Bring it into the house' }).click();
    await until('it is coming', () => page.getByText(/Coming into the house, \d+%/).count());
    await until('it is here', () => page.getByText('It plays without the line').count(), 12_000);

    await page.locator('.copy').click();
    await page.locator('dialog .copies .copy').last().click();
    await until('another copy', async () => !(await page.locator('dialog').count()));
    await close();
  },

  /** A house from nothing: four steps to Home, then a new screen, a wrong password and a PIN. */
  async enter() {
    const { page, go, close } = await open('desktop', 'smoke-enter');
    const label = (l) => page.getByLabel(l, { exact: true });
    const press = (name) => page.getByRole('button', { name, exact: true }).click();
    await page.goto(`${base}/?room=smoke-enter&mock=boot:setup,load:2500`);
    await label('Setup token').fill('LAMP-LAMP-LAMP');
    await label('Address of your Dispatcharr or Xtream server').fill('panel.example:9900');
    await label('Username').fill('house');
    await label('Password').fill('wrong');
    await press('Test the connection');
    await until('the refusal beside the password', () => page.getByText('refused that username').count());
    await label('Password').fill('right');
    await press('Test the connection');
    await until('what it found', () => page.getByText('88,519').count());
    await label('Your name').fill('Sam');
    await label('A password for the house').fill('longer than eight');
    await press('Next');
    await until('step two', () => page.getByText('Languages you watch in').count());
    await page.goto(`${base}/`);
    await until('step two again after a reload', () => page.getByText('Languages you watch in').count());
    await press('Next');
    await until('the cities', () => page.locator('.list button').count(), 12_000);
    await page.getByPlaceholder('City or state').fill('tulsa');
    await page.getByRole('radio', { name: /Tulsa/ }).click();
    await press('Next');
    await until('the wall', () => page.locator('.wall button').count(), 12_000);
    await page.locator('.wall button').nth(2).click();
    await press('Start watching');
    await until('Home', () => page.locator('header nav').count());
    ok(
      'the favorite is kept',
      (await page.evaluate(async () => (await (await fetch('api/library')).json()).favorites.length)) === 1,
    );

    await go('/', 'boot:ready').catch(() => undefined);
    await page.goto(`${base}/?room=smoke-pin&mock=boot:signed-out`);
    await label('House password').fill('wrong');
    await press('Come in');
    await until('the wrong password', () => page.getByText("isn't the house password").count());
    await label('House password').fill('right');
    await press('Come in');
    await page.getByRole('button', { name: 'Guest' }).click();
    await until('the pad', () => page.getByText("Guest's PIN").count());
    await page.keyboard.type('9999');
    await page.keyboard.press('Enter');
    await until('the wrong PIN', () => page.getByText('Tries left: 4').count());
    await page.keyboard.type('1234');
    await page.keyboard.press('Enter');
    await until('in', () => page.locator('header nav').count());
    await close();
  },

  /** One field finds a setting and lands on it; a theme goes on at once; a kid needs a PIN on the grown-ups first. */
  async settings() {
    const { page, go, close } = await open('desktop', 'smoke-settings');
    await go('/settings');
    await page.getByLabel('Find a setting').fill('captions bigger');
    await page.locator('.hit').first().click();
    await until('the setting itself', () =>
      page.evaluate(() => document.activeElement?.closest('[data-setting]')?.dataset.setting === 'subtitle-size'),
    );
    await page.getByRole('radio', { name: 'Daylight' }).click();
    await until('daylight', () => page.evaluate(() => document.documentElement.dataset.theme === 'light'));
    await page.getByLabel('Find a setting').fill('');
    await page.getByRole('link', { name: 'Storage and recording' }).click();
    await page.getByRole('button', { name: 'More: Live TV' }).click();
    await until('saved', async () =>
      page.evaluate(async () => (await (await fetch('api/house')).json()).reelGb === 45),
    );
    await page.getByRole('link', { name: 'People' }).click();
    await page.getByRole('button', { name: 'Add someone' }).click();
    await page.getByLabel('Name', { exact: true }).fill('Ada');
    await page.getByRole('button', { name: 'Add them' }).click();
    await until('a fifth person', async () => (await page.locator('[data-setting=people] li').count()) === 5);
    await close();
  },

  async search() {
    const { page, go, focus, press, close } = await open('desktop', 'smoke-search');
    await go('/', 'line:free,tune:300');
    const field = page.locator('dialog.finder input');
    const at = () => page.evaluate(() => location.pathname + location.search);
    await page.keyboard.press('/');
    ok('the field is there with the key that asked for it', (await focus()) !== '' || (await field.count()) === 1);
    // Faster than any answer: Enter still plays what was typed.
    await page.keyboard.type('fieldh');
    await page.keyboard.press('Enter');
    await until('the channel', async () => (await at()).startsWith('/watch/c:us:fieldhouse'));
    await page.goBack();
    await until('home again', async () => (await at()).startsWith('/?') || (await at()) === '/');

    await page.keyboard.press('Control+k');
    await field.fill('');
    await page.keyboard.type('harbor');
    await until('answers', () => page.locator('.finder .cols a[data-fk^="m:"]').count());
    await wait(500); // the answer to the last letter
    await press('ArrowDown', 'ArrowDown', 'ArrowRight');
    const film = await focus();
    ok('arrows reach the movies', film.startsWith('m:'), film);
    await page.keyboard.press('Enter');
    await until('its page', async () => (await at()).startsWith('/title/m:'));
    await page.goBack();
    await until('the answers, kept behind it', async () => (await at()) === '/search?q=harbor');
    await until('and the same one in focus', async () => (await focus()) === film);
    await page.goBack();
    await until('home', async () => !(await at()).startsWith('/search'));

    await page.keyboard.press('/');
    await field.fill('');
    await page.keyboard.type('harbbor');
    await until('a wrong letter is forgiven, and said', () =>
      page.locator('.finder .said', { hasText: 'harbor' }).count(),
    );
    await page.locator('.finder .cols .row').first().hover();
    await page.locator('.finder .cols .row button[aria-label^="Add to"]:visible').first().click();
    await page.locator('.notices .act').click(); // Undo works while the sheet is open
    await until('and the notice is gone', async () => (await page.locator('.notices .notice').count()) === 0);
    ok('the search is still open', (await page.locator('dialog.finder[open]').count()) === 1);
    await field.fill('>black');
    await page.keyboard.press('Enter');
    await until('a command', () => page.evaluate(() => document.documentElement.dataset.theme === 'black'));
    await close();
  },

  async library() {
    const { page, go, press, close } = await open('desktop', 'smoke-library');
    const server = () =>
      page.evaluate(async () => (await (await fetch('api/library')).json()).favorites.slice(0, 4).map((c) => c.key));
    await go('/library/favorites', 'line:free');
    const [a, b, c] = await server();
    const box = await page.locator('[data-handle]').first().boundingBox();
    await page.mouse.move(box.x + 12, box.y + 20);
    await page.mouse.down();
    await page.mouse.move(box.x + 12, box.y + 162, { steps: 12 });
    await page.mouse.up();
    await until(
      'a channel dragged two down',
      async () => (await server()).join() === [b, c, a].concat((await server())[3]).join(),
    );
    await page.locator('li[data-key] a').nth(2).focus();
    await press('ArrowLeft', 'Enter', 'ArrowUp', 'ArrowUp', 'Enter');
    await until('and carried back with the keys', async () => (await server()).slice(0, 3).join() === [a, b, c].join());

    await go('/library/recordings', 'line:free');
    const kept = () => page.locator('[aria-labelledby=r-done] .row').count();
    const before = await kept();
    await page.locator('[aria-labelledby=r-done] button[aria-label^="More for"]').first().click();
    await page.getByRole('menuitem', { name: 'Delete', exact: true }).click();
    await until('a recording is gone from the screen', async () => (await kept()) === before - 1);
    await page.locator('.notices .act').click();
    await until('and back', async () => (await kept()) === before);
    await close();
  },

  /** "Not for me" and its way back without losing the ring, the question of what they like, and what a wall leaves out. */
  async taste() {
    const { page, go, focus, press, close } = await open('tv', 'smoke-taste');
    const server = () => page.evaluate(async () => await (await fetch('api/taste')).json());
    await go('/', 'line:free');
    const row = page.locator('section', { has: page.getByRole('heading', { name: /^Picked for/ }) });
    await row.locator('a[data-item]').nth(1).focus();
    const [gone, neighbor] = await row.locator('a[data-item]').evaluateAll((a) => [a[1].dataset.fk, a[2].dataset.fk]);
    const there = (key) => row.locator(`a[data-fk="${key}"]`).count();
    await press('ContextMenu');
    await page.getByRole('menuitem', { name: 'Not for me' }).click();
    await until('the card is gone', async () => (await there(gone)) === 0);
    await until('and the ring is on the one that moved up', async () => (await focus()) === neighbor);
    ok('the server has not been told yet', !(await server()).less.some((c) => c.key === gone));
    // On a TV the first Down after the notice goes to Undo.
    await press('ArrowDown', 'Enter');
    await until('it is back where it was', async () => (await there(gone)) === 1);
    ok('in its old place', (await row.locator('a[data-item]').nth(1).getAttribute('data-fk')) === gone);
    await row.locator(`a[data-fk="${gone}"]`).focus();
    await press('ContextMenu');
    await page.getByRole('menuitem', { name: 'Not for me' }).click();
    await until('told once Undo has passed', async () => (await server()).less.some((c) => c.key === gone), 12_000);
    await wait(500); // for the answers that follow
    ok('and it stayed away', (await there(gone)) === 0);
    await close();

    const little = await open('phone', 'smoke-ask');
    await little.go('/', 'line:free,little:1');
    const offer = () => little.page.getByRole('button', { name: /^What do you like/ });
    await offer().click();
    const offers = little.page.locator('dialog button[aria-pressed]');
    await until('titles to choose from', () => offers.count());
    const liked = () => little.page.evaluate(async () => (await (await fetch('api/taste')).json()).more.length);
    await offers.nth(0).click();
    await offers.nth(1).click();
    await until('both are kept at once', async () => (await liked()) === 2);
    await offers.nth(1).click();
    await until('and one taken back', async () => (await liked()) === 1);
    await until(
      'and the ticks say the same',
      async () => (await little.page.locator('dialog button[aria-pressed=true]').count()) === 1,
    );
    await little.page.getByRole('button', { name: 'Done' }).click();
    await little.page.getByRole('button', { name: 'Not now' }).click();
    await little.go('/', 'line:free,little:1');
    await wait(600);
    ok('not asked again here', (await offer().count()) === 0);
    await little.go('/movies/all');
    const held = little.page.locator('.held');
    await until('what is left out', async () => /left out: no English sound or subtitles/.test(await held.innerText()));
    await little.page.getByRole('button', { name: 'Show them' }).click();
    await until('all of it', () => little.page.url().includes('lang=any'));
    await little.page.getByRole('button', { name: 'Only what I can follow' }).click();
    await until('and back', () => !little.page.url().includes('lang=any'));
    await little.close();

    const you = await open('desktop', 'smoke-likes');
    await you.go('/settings/likes');
    const kept = () => you.page.locator('[data-setting=said-more] li').count();
    await until('what was said', kept);
    const before = await kept();
    await you.page.locator('[data-setting=said-more] li button[aria-label^="Take back"]').first().click();
    await until('one fewer', async () => (await kept()) === before - 1);
    await you.page.getByRole('button', { name: 'Undo' }).click();
    await until('and back', async () => (await kept()) === before);
    await you.page.getByRole('button', { name: 'Horror', exact: true }).click();
    await until('the genre is left out', () =>
      you.page.evaluate(async () => (await (await fetch('api/prefs')).json()).without?.[0] === 'horror'),
    );
    await you.close();
  },

  async offline() {
    const { page, go, context, close } = await open('desktop', 'smoke-offline', { direct: true });
    await until(
      'the service worker',
      async () => {
        await go('/', 'line:free').catch(() => undefined); // a connection that blinked: once more
        return page.evaluate(
          async () => (await navigator.serviceWorker.getRegistration())?.active?.state === 'activated',
        );
      },
      25_000,
    );
    await wait(800);
    await context.setOffline(true);
    await page.goto(`${base}/`);
    await until('the last Home without the network', () => page.locator('main a[data-item]').count());
    await until('and it says so', () => page.getByText("Can't reach Tallylamp").count());
    await context.setOffline(false);
    await close();
  },
};

Object.assign(parts, playerParts({ open, until, ok, wait }));

let failed = 0;
try {
  await until(
    'the server',
    () =>
      fetch(`${base}/api/health`)
        .then((r) => r.ok)
        .catch(() => false),
    20_000,
  );
  for (const name of process.argv[2] ? [process.argv[2]] : Object.keys(parts)) {
    const t = Date.now();
    try {
      await parts[name]();
      console.log(`ok    ${name} (${((Date.now() - t) / 1000).toFixed(1)} s)`);
    } catch (err) {
      failed++;
      console.error(`FAIL  ${name}: ${err.message}`);
      if (process.env.SHOT) await last?.screenshot({ path: process.env.SHOT }).catch(() => undefined); // the page may be gone too
    }
  }
} finally {
  await browser.close();
  await hushed?.close();
  server.kill();
}
console.log(`${passed} checks passed, ${failed} parts failed`);
process.exit(failed ? 1 : 0);
