/**
 * What is kept and what is promised: an Undo gives back exactly what was there, nothing is called done before the server has
 * said so, a recording says what will really happen, a refused save keeps what was typed, and a PIN the household asked for
 * is asked before its settings are shown.
 */
import type { Page, Route } from '@playwright/test';
import { expect, test } from '../lib/test.ts';
import { api } from '../lib/house.ts';
import { channelKey, news, other, show, unkept } from '../lib/catalog.ts';
import { waitForPicture } from '../lib/picture.ts';
import * as words from '../lib/words.ts';
import type { App } from '../lib/app.ts';

// Refusals are made by the browser's routing, which a service worker would go round.
test.use({ serviceWorkers: 'block' });

interface Episode {
  key: string;
  seen?: boolean;
  progress?: { pos: number; dur: number };
}
interface TitlePage {
  seasons?: { number: number; episodes: Episode[] }[];
}

const undo = (page: Page) => page.getByRole('button', { name: words.common.undo, exact: true });

/** What is on screen this moment, without waiting for it to go: a notice that is there for a moment counts. */
async function notSaid(page: Page, what: RegExp): Promise<void> {
  expect(await page.getByText(what).count(), `said before the server had: ${what.source}`).toBe(0);
  expect(await undo(page).count(), 'no Undo before the server has said yes').toBe(0);
}

/** A request to the API is held for a moment and then refused; the server never hears of it. */
async function refused(page: Page, method: string, path: RegExp, say: string, after = 600) {
  const handler = async (route: Route) => {
    if (route.request().method() !== method) return route.fallback();
    await new Promise((done) => setTimeout(done, after));
    await route.fulfill({ status: 409, json: { error: { code: 'test_broke', message: say } } });
  };
  await page.route(path, handler);
  return () => page.unroute(path, handler);
}

const episodes = async (app: App, show: string) =>
  (await app.api<TitlePage>('GET', `titles/${encodeURIComponent(show)}`)).seasons!.flatMap((s) => s.episodes);

/** Leaves somebody in the middle of an episode, as a screen that played it for a while does. */
async function partWay(app: App, key: string, pos: number): Promise<void> {
  const no = { nativeHls: false, hevc: false, hevc10: false, av1: false, ac3: false, eac3: false, hdr: false };
  const caps = { ...no, mse: true, maxHeight: 1080 };
  const s = await app.api<{ id: string }>('POST', 'play', { target: { key }, caps, quality: 'auto' });
  await app.api('POST', `play/${s.id}/beat`, {
    seq: 1,
    pos,
    state: 'paused',
    played: 40,
    ahead: 0,
    drops: 0,
    act: 'seek',
  });
  await app.api('DELETE', `play/${s.id}`);
}

test('Undo after marking a whole show gives back every episode mark and place', async ({ app, panel }) => {
  await app.open(await show(panel));
  const key = decodeURIComponent(new URL(app.page.url()).pathname.split('/').pop()!);
  const rows = app.page.getByRole('region', { name: 'Episodes' });
  await expect(rows.getByRole('listitem').first()).toBeVisible();
  const all = await episodes(app, key);
  const [first, , third] = all;

  await app.api('PUT', `seen/${first!.key.split('/').map(encodeURIComponent).join('/')}`);
  await partWay(app, third!.key, 95);
  await app.page.reload();
  const had = await episodes(app, key);
  expect(had[0]).toMatchObject({ key: first!.key, seen: true });
  expect(had[2]!.progress?.pos).toBeGreaterThan(30);

  await app.page.getByRole('main').getByRole('button', { name: 'Mark as watched', exact: true }).first().click();
  await expect(app.says(/is marked as watched\./)).toBeVisible();
  await expect.poll(async () => (await episodes(app, key)).every((e) => e.seen)).toBe(true);
  await undo(app.page).click();
  await expect
    .poll(async () => (await episodes(app, key)).filter((e) => e.seen).map((e) => e.key))
    .toEqual([first!.key]);
  await app.page.reload();
  const now = await episodes(app, key);
  expect(now.filter((e) => e.seen).map((e) => e.key)).toEqual([first!.key]);
  expect(now[1]!.seen ?? false).toBe(false);
  expect(now[2]!.progress, 'the place in the third episode is back').toEqual(had[2]!.progress);
  await expect(rows.getByRole('button', { name: 'Watched. Press to mark as unwatched.' })).toHaveCount(1);
});

test('nothing is called done before the server has said yes, and a refusal leaves only the reason', async ({
  app,
  panel,
}) => {
  const title = await show(panel);
  await app.open(title);
  const main = app.page.getByRole('main');
  const watched = main.getByRole('button', { name: /^(Mark as watched|Watched)$/ }).first();
  const listed = main.getByRole('button', { name: 'Watchlist', exact: true });
  const success = /marked as watched|Added .* to your watchlist|Added .* to Favorites|Reminder set for/;
  const cases = [
    { path: api('seen/.+'), mark: watched, say: 'Not watched, says the test.' },
    { path: api('watchlist/.+'), mark: listed, say: 'Not listed, says the test.' },
  ];
  for (const c of cases) {
    const mend = await refused(app.page, 'PUT', c.path, c.say);
    await c.mark.click();
    await expect(c.mark, 'the mark changes at once').toHaveAttribute('aria-pressed', 'true');
    await notSaid(app.page, success);
    await expect(app.says(c.say)).toBeVisible();
    await notSaid(app.page, success);
    await expect(c.mark).toHaveAttribute('aria-pressed', 'false');
    await mend();
  }

  // A favorite and a reminder, from the channel's page.
  await app.visit(`channel/${encodeURIComponent(channelKey(news.name))}`);
  const star = main.getByRole('button', { name: /favorite/i }).first();
  const mendStar = await refused(app.page, 'PUT', api('favorites/.+'), 'Not that star, says the test.');
  await star.click();
  await notSaid(app.page, success);
  await expect(app.says('Not that star, says the test.')).toBeVisible();
  await notSaid(app.page, success);
  await mendStar();

  const mendBell = await refused(app.page, 'PUT', api('reminders/.+'), 'No bell, says the test.');
  // What is still to come has a bell in its row of the schedule.
  const bell = main.getByRole('button', { name: /^Remind me/ }).first();
  await bell.click();
  await notSaid(app.page, success);
  await expect(app.says('No bell, says the test.')).toBeVisible();
  await notSaid(app.page, success);
  await mendBell();
});

test('a recording that will not happen is never promised', async ({ app }) => {
  const now = Math.floor(Date.now() / 1000);
  // "Record even if someone is watching": it comes before anything asked for later.
  const first = {
    channel: channelKey(news.name),
    start: now + 600,
    stop: now + 4 * 3600,
    title: 'Night Watch',
    must: true,
  };
  await app.api('POST', 'recordings', first);
  // The provider keeps nothing of this one, so what has no room is lost, not saved later.
  await app.visit(`channel/${encodeURIComponent(channelKey(unkept.name))}`);
  await app.page.getByRole('button', { name: words.record.more }).first().click();
  await app.page.getByRole('menuitem', { name: words.record.byTime }).click();
  await app.sheet.getByLabel(words.record.name).fill('Porch Hour');
  await app.sheet.getByRole('button', { name: 'Record', exact: true }).click();
  const said = app.page.getByRole('status').filter({ hasText: 'Porch Hour' });
  await expect(said).toContainText('Recording conflict for Porch Hour.');
  await expect(said).toContainText('Night Watch');
  await expect(said).not.toContainText('will be recorded');
  // On a phone the sentences have the width of the notice, with Undo under them: beside it they stood in a column of a few words.
  await app.page.setViewportSize({ width: 390, height: 844 });
  const note = said.locator('.notice').filter({ hasText: 'Porch Hour' });
  const [all, text] = [(await note.boundingBox())!, (await note.locator('p').boundingBox())!];
  expect(text.width / all.width, 'the share of the notice its words have').toBeGreaterThan(0.66);
  expect((await note.getByRole('button', { name: words.common.undo }).boundingBox())!.y).toBeGreaterThan(text.y);
});

test('a refused channel name keeps the sheet, the text and the focus', async ({ app }) => {
  // Changed already, so that the sheet also offers to go back to the provider's: three buttons under it.
  await app.api('PUT', `channels/${encodeURIComponent(channelKey(other.name))}`, { number: 900 });
  await app.visit(`channel/${encodeURIComponent(channelKey(other.name))}`);
  await app.page.getByRole('button', { name: 'Edit channel' }).click();
  const name = app.sheet.getByLabel('Name');
  await name.fill('My demo station');
  const mend = await refused(app.page, 'PUT', api('channels/[^/]+'), 'Demo edit rejected.', 300);
  await app.sheet.getByRole('button', { name: 'Done' }).click();
  await expect(app.says('Demo edit rejected.')).toBeVisible();
  await app.page.waitForTimeout(600);
  await expect(app.page.locator('dialog[open]')).toHaveCount(1);
  await expect(name).toHaveValue('My demo station');
  await expect(name).toBeFocused();
  // On a phone the three of them take rows of their own, where side by side each word had a line.
  await app.page.setViewportSize({ width: 390, height: 844 });
  const under = app.sheet.locator('footer button');
  await expect(under).toHaveCount(3);
  for (const b of await under.all()) expect((await b.boundingBox())!.height, await b.innerText()).toBeLessThan(48);
  await app.page.setViewportSize({ width: 1440, height: 900 });
  // Escape waits for the same answer.
  await app.page.keyboard.press('Escape');
  await app.page.waitForTimeout(900);
  await expect(app.page.locator('dialog[open]')).toHaveCount(1);
  await expect(name).toHaveValue('My demo station');
  await expect(name).toBeFocused();
  await mend();
  await app.sheet.getByRole('button', { name: 'Done' }).click();
  await expect(app.page.locator('dialog[open]')).toHaveCount(0);
  await expect(app.page.getByRole('heading', { name: 'My demo station' })).toBeVisible();
});

test('household settings ask for the PIN before they are shown', async ({ app }) => {
  const boot = await app.api<{ profile: { id: string; name: string }; screen: { id: string } }>('GET', 'boot');
  await app.api('PUT', `profiles/${boot.profile.id}`, {
    name: boot.profile.name,
    kind: 'adult',
    color: 'news',
    pin: '2468',
  });
  await app.api('PUT', `screens/${boot.screen.id}/locks`, { minutes: 0, settings: true });
  await app.api('DELETE', 'unlock');
  const pad = app.page.getByRole('dialog', { name: 'Adult PIN' });
  const add = app.page.getByRole('button', { name: 'Add profile' });
  for (const section of [
    'people',
    'screens',
    'channels',
    'lineup',
    'guides',
    'connection',
    'storage',
    'online',
    'programs',
    'log',
  ]) {
    await app.visit(`settings/${section}`);
    await expect(pad, section).toBeVisible();
    await app.page.keyboard.press('Escape');
    await expect(pad).toHaveCount(0);
    await expect(app.page.getByRole('main').getByRole('button', { name: 'Enter PIN' }), section).toBeVisible();
    await expect(add).toHaveCount(0);
  }
  // This device's own settings need no PIN.
  await app.visit('settings/screen');
  await expect(app.page.getByRole('switch', { name: words.pin.askSettings })).toBeVisible();
  await expect(pad).toHaveCount(0);

  await app.visit('settings/people');
  for (const d of '2468') await pad.getByRole('button', { name: d, exact: true }).click();
  await pad
    .getByRole('button', { name: /^(OK|Unlock)$/ })
    .click()
    .catch(() => undefined);
  await expect(add).toBeVisible();
  // Loaded again, once the closed pad has taken its step back in the history: a reload meanwhile is given up.
  await app.visit('settings/people');
  await expect(add, 'the PIN holds for its time').toBeVisible();

  // The backup is a link: closed again, it asks before anything is saved, where it saved the refusal as the file.
  await app.api('DELETE', 'unlock');
  await app.visit('settings/data');
  const saved = app.page.waitForEvent('download');
  await app.page.getByRole('main').getByRole('link', { name: 'Download backup' }).click();
  await expect(pad).toBeVisible();
  for (const d of '2468') await pad.getByRole('button', { name: d, exact: true }).click();
  await pad
    .getByRole('button', { name: /^(OK|Unlock)$/ })
    .click()
    .catch(() => undefined);
  expect((await saved).suggestedFilename()).toMatch(/^tallylamp-\d{4}-\d{2}-\d{2}\.json$/);

  // A hit of the settings search on a locked page lands on its setting once the PIN is in, not back on the hit.
  await app.api('DELETE', 'unlock');
  await app.visit('settings/screen');
  await app.page.getByPlaceholder('Find a setting').fill('password');
  await app.page.locator('a.hit', { hasText: 'Household password' }).click();
  await expect(pad).toBeVisible();
  for (const d of '2468') await pad.getByRole('button', { name: d, exact: true }).click();
  await pad
    .getByRole('button', { name: /^(OK|Unlock)$/ })
    .click()
    .catch(() => undefined);
  await expect(pad).toHaveCount(0);
  const onIt = () => app.page.evaluate(() => !!document.activeElement?.closest('[data-found]'));
  await expect.poll(onIt, { message: 'the focus is on the setting', timeout: 5_000 }).toBe(true);
});

test('two presses on Watchlist leave the second, also when the first is slow to arrive', async ({ app }) => {
  const { page } = app;
  const films = await app.api<{ cards: { key: string; title: string }[] }>('GET', 'browse/films?limit=1');
  const film = films.cards[0]!;
  await app.open(film.title);
  const listed = page.getByRole('main').getByRole('button', { name: 'Watchlist', exact: true });
  await expect(listed).toHaveAttribute('aria-pressed', 'false');

  // The first write is held up on its way to the server; whatever is sent after it is not.
  let held = false;
  await page.route(api('watchlist/.+'), async (route) => {
    if (!held) {
      held = true;
      await new Promise((done) => setTimeout(done, 980));
    }
    await route.continue();
  });
  const answered: string[] = [];
  page.on('response', (r) => {
    if (r.url().includes('/api/watchlist/')) answered.push(r.request().method());
  });
  await listed.click();
  await expect(listed).toHaveAttribute('aria-pressed', 'true');
  await listed.click();

  await expect.poll(() => answered.length).toBe(2);
  await expect(app.says(/^Removed .* from your watchlist\.$/)).toBeVisible();
  await expect(app.says(/^Added .* to your watchlist\.$/)).toHaveCount(0);
  await page.reload();
  await expect(listed).toHaveAttribute('aria-pressed', 'false');
  expect((await app.api<{ watchlist: { key: string }[] }>('GET', 'library')).watchlist).toEqual([]);
});

/** A PIN that opens for ten minutes, typed on this device, which is shared and so asks. The clock is the browser's. */
async function pinned(app: App, what: 'channels' | 'settings') {
  const boot = await app.api<{ profile: { id: string; name: string }; screen: { id: string } }>('GET', 'boot');
  const sam = { name: boot.profile.name, kind: 'adult', color: 'news', pin: '2468' };
  await app.api('PUT', `profiles/${boot.profile.id}`, sam);
  await app.api('PUT', `screens/${boot.screen.id}/locks`, { minutes: 10, settings: true });
  await app.api('POST', 'unlock', { pin: '2468', what });
}
/** From here the server answers nothing, and ten minutes pass at once. */
async function expire(page: Page) {
  await page.route(/\/api\//, () => undefined);
  await page.clock.fastForward('10:05');
}

test('household settings shut at the second the PIN runs out, without waiting for the server', async ({ app }) => {
  const { page } = app;
  await page.clock.install();
  await pinned(app, 'settings');
  await app.visit('settings/people');
  const add = page.getByRole('button', { name: 'Add profile' });
  await expect(add).toBeVisible();

  await expire(page);
  await expect(page.getByRole('main').getByRole('button', { name: 'Enter PIN' })).toBeVisible({ timeout: 5_000 });
  await expect(add).toHaveCount(0);
});

/** A PIN has opened the locked news channel for ten minutes. Returns what is on there now. */
async function openedNews(app: App) {
  await pinned(app, 'channels');
  const key = channelKey(news.name);
  await app.api('PUT', `channels/${encodeURIComponent(key)}`, { locked: true });
  const guide = await app.api<{ channels: { key: string }[]; rows: { s: number; e: number; t: string }[][] }>(
    'GET',
    `guide?scope=mine&limit=100`,
  );
  const now = Date.now() / 1000;
  const row = guide.rows[guide.channels.findIndex((c) => c.key === key)]!;
  return { key, on: row.find((p) => p.s <= now && p.e > now)!.t };
}

test('what a PIN opened is gone from the page and the search when its time is over', async ({ app }) => {
  const { page } = app;
  await page.clock.install();
  const { key, on } = await openedNews(app);

  await app.visit(`channel/${encodeURIComponent(key)}`);
  const main = page.getByRole('main');
  await expect(main.getByText(on).first()).toBeVisible();
  await app.search(news.name);
  await expect(app.best(news.name)).toContainText(on);

  await expire(page);
  await expect(app.searchPanel.getByText(on)).toHaveCount(0, { timeout: 5_000 });
  await expect(main.getByText(on)).toHaveCount(0);
});

test('what a PIN opened is gone from the guide when its time is over', async ({ app }) => {
  const { page } = app;
  await page.clock.install();
  const { on } = await openedNews(app);
  await app.visit('guide');
  const main = page.getByRole('main');
  await expect(main.getByText(on).first()).toBeVisible();

  await expire(page);
  await expect(main.getByText(on)).toHaveCount(0, { timeout: 5_000 });
});

/** A shared screen that asks every time, with the news channel locked. Returns how to open it, for two minutes. */
async function asksEveryTime(app: App) {
  const boot = await app.api<{ profile: { id: string; name: string }; screen: { id: string } }>('GET', 'boot');
  const sam = { name: boot.profile.name, kind: 'adult', color: 'news', pin: '2468' };
  await app.api('PUT', `profiles/${boot.profile.id}`, sam);
  await app.api('PUT', `screens/${boot.screen.id}/locks`, { minutes: 0 });
  const key = channelKey(news.name);
  await app.api('PUT', `channels/${encodeURIComponent(key)}`, { locked: true });
  return () => app.api('POST', 'unlock', { pin: '2468', what: 'channels', key });
}

test('a channel that was left names nothing behind the PIN pad when somebody comes back to it', async ({ app }) => {
  const { page } = app;
  const open = await asksEveryTime(app);
  await open();
  const key = channelKey(news.name);
  // By way of its own page, whose answer this device then holds.
  await page.goto(`${app.url}/channel/${encodeURIComponent(key)}`);
  await page
    .getByRole('main')
    .getByRole('button', { name: /^Watch/ })
    .first()
    .click();
  await waitForPicture(page, 30_000);
  const now = Date.now() / 1000;
  const guide = await app.api<{ channels: { key: string }[]; rows: { s: number; e: number; t: string }[][] }>(
    'GET',
    `guide?scope=mine&limit=100`,
  );
  const on = guide.rows[guide.channels.findIndex((c) => c.key === key)]!.find((p) => p.s <= now && p.e > now)!.t;
  await app.wake();
  await expect(page.getByText(on).first()).toBeVisible();

  const pad = page.getByRole('dialog', { name: 'Adult PIN' });
  const shut = async () => (await app.api<{ locks: { keyUntil?: number } }>('GET', 'boot')).locks.keyUntil;
  // One channel on and one back, then on again and back to the one before: both come from what this device holds.
  // The third time at once, before this device has heard that the channel is shut again.
  for (const [i, back] of ['ArrowDown', 'Backspace', 'ArrowDown'].entries()) {
    if (i === 2)
      await page.route(/\/api\/boot/, async (route) => {
        await new Promise((done) => setTimeout(done, 20_000));
        await route.continue().catch(() => undefined);
      });
    await app.key('ArrowUp');
    await expect(page.getByText(on)).toHaveCount(0);
    await waitForPicture(page, 30_000);
    await expect.poll(shut).toBeFalsy();
    await app.key(back);
    await expect(pad, back).toBeVisible();
    await expect(page.getByText(on), back).toHaveCount(0);
    if (i === 2) return;
    for (const d of '2468') await pad.getByRole('button', { name: d, exact: true }).click();
    await pad.getByRole('button', { name: /^(OK|Unlock)$/ }).click();
    await waitForPicture(page, 30_000);
    await app.wake();
    await expect(page.getByText(on).first()).toBeVisible();
  }
});

test('a page that shows nothing a PIN opened is left as it is when its time is over', async ({ app }) => {
  const { page } = app;
  await page.clock.install();
  const open = await asksEveryTime(app);
  await open();
  const twoMinutes = async () => {
    await page.route(/\/api\//, () => undefined);
    await page.clock.fastForward('02:01');
    // A redraw would have been done by the next frame.
    await page.clock.runFor(500);
  };

  // What somebody is typing in a sheet stays.
  await app.visit('settings/people');
  await page.getByRole('button', { name: 'Add profile' }).click();
  const name = page.getByRole('dialog').getByRole('textbox').first();
  await name.fill('Robin');
  await twoMinutes();
  expect(await name.count(), 'the sheet is still there').toBe(1);
  await expect(name).toHaveValue('Robin');
  await page.keyboard.press('Escape');

  // And a page somebody has scrolled stays where it is.
  await page.unroute(/\/api\//);
  await open();
  await page.setViewportSize({ width: 390, height: 600 });
  await app.visit(`channel/${encodeURIComponent(channelKey(other.name))}`);
  await expect(page.getByRole('main').getByRole('heading', { name: other.name, level: 1 })).toBeVisible();
  await expect.poll(() => page.evaluate(() => document.body.scrollHeight)).toBeGreaterThan(1200);
  await page.evaluate(() => scrollTo(0, 500));
  await twoMinutes();
  expect(await page.evaluate(() => scrollY)).toBe(500);
});
