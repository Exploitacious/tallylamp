/**
 * What the house says on a screen and what is pressed there: a reminder that comes due, "Remind me" and "Record" on a game,
 * and the ways out when the server is gone, a page did not load or broke, or a new version is waiting.
 */
import { expect, test } from '../lib/test.ts';
import { api, breaks, FAILED } from '../lib/house.ts';
import { waitForPicture } from '../lib/picture.ts';
import { channelKey, news } from '../lib/catalog.ts';
import * as words from '../lib/words.ts';
import type { App } from '../lib/app.ts';

// The failures here are made by the browser's routing, which a service worker would go round.
test.use({ serviceWorkers: 'block' });

const reminders = (app: App) => app.api<{ key: string; title: string }[]>('GET', 'reminders');
const recordings = (app: App) => app.api<{ channel: string; card: { title: string } }[]>('GET', 'recordings');
/** Undo of the newest notice that offers one. */
const undo = (app: App) => app.page.getByRole('button', { name: words.common.undo, exact: true }).last();

test('a reminder comes up before its program, and its button plays the channel', async ({ app, panel }) => {
  const key = channelKey(news.name);
  const start = Math.floor(Date.now() / 1000) + 150;
  await app.api('PUT', `reminders/${key}@${start}`, { channel: key, start, title: 'Porch Hour', before: 5 });
  // It is due at once: the house looks every few seconds.
  const notice = app.page.getByRole('status').getByRole('group').filter({ hasText: 'Porch Hour' });
  await expect(notice).toBeVisible({ timeout: 30_000 });
  expect(await panel.ours()).toEqual([]);
  await notice.getByRole('button', { name: words.notices.watch, exact: true }).click();
  await waitForPicture(app.page);
  await expect(app.page).toHaveURL(new RegExp(`/watch/${key}$`));
  // Said once.
  await app.page.waitForTimeout(16_000);
  await expect(notice).toHaveCount(0);
});

test('"Remind me" on a program is kept, taken back, and not claimed when the server fails', async ({ app }) => {
  const key = channelKey(news.name);
  const { schedule } = await app.api<{ schedule: { s: number; t: string }[] }>('GET', `channels/${key}`);
  const later = schedule.find((p) => p.s > Date.now() / 1000 + 3600)!;
  await app.page.goto(`${app.url}/channel/${key}`);
  await app.page.locator(`[data-fk="p:${later.s}"]`).click();
  const sheet = app.page.getByRole('dialog', { name: later.t });
  const remind = sheet.getByRole('button', { name: words.notices.remindMe, exact: true });
  const set = sheet.getByRole('button', { name: words.notices.reminderSet, exact: true });

  const broken = await breaks(app.page, 'PUT', api('reminders/.+'));
  await remind.click();
  await expect(app.says(FAILED)).toBeVisible();
  await expect(remind).toBeVisible();
  expect(await reminders(app)).toEqual([]);
  await broken.mend();

  await remind.click();
  await expect.poll(async () => (await reminders(app)).map((r) => r.key)).toEqual([`${key}@${later.s}`]);
  await expect(set).toHaveAttribute('aria-pressed', 'true');
  await set.click();
  await expect.poll(() => reminders(app)).toEqual([]);
  await remind.click();
  await expect.poll(async () => (await reminders(app)).length).toBe(1);
  await undo(app).click();
  await expect.poll(() => reminders(app)).toEqual([]);
});

interface Game {
  key: string;
  title: string;
  begins: number;
  home?: { name: string };
}
/** A game well ahead whose two names no other game of the week has, and its tile on the board. */
async function gameAhead(app: App) {
  const { events } = await app.api<{ events: Game[] }>('GET', 'events?when=week');
  const sides = (g: Game) => g.title.split(/ (?:at|vs\.?) /);
  const soon = Date.now() / 1000 + 3600;
  const game = events.find(
    (g) => g.begins > soon && sides(g).every((s) => events.filter((o) => o.title.includes(s)).length === 1),
  )!;
  expect(game, 'the demo catalog has a game to come').toBeTruthy();
  await app.page.goto(`${app.url}/events/week`);
  const tile = app.page.getByRole('main').getByRole('button', { name: new RegExp(sides(game)[0]!) });
  return { game, tile: tile.first() };
}

test('"Remind me" and "Record" on a game, each taken back, and what a failing server says', async ({ app }) => {
  const { game, tile } = await gameAhead(app);
  await tile.click();
  const sheet = app.page.getByRole('dialog', { name: game.title });
  const remind = sheet.getByRole('button', { name: words.notices.remindMe, exact: true });
  const record = sheet.getByRole('button', { name: words.record.record, exact: true });

  const noReminder = await breaks(app.page, 'PUT', api('reminders/.+'));
  await remind.click();
  await expect(app.says(FAILED)).toBeVisible();
  await expect(remind).toBeVisible();
  expect(await reminders(app)).toEqual([]);
  await noReminder.mend();
  await remind.click();
  await expect.poll(async () => (await reminders(app)).map((r) => r.key)).toEqual([game.key]);
  await sheet.getByRole('button', { name: words.notices.reminderSet, exact: true }).click();
  await expect.poll(() => reminders(app)).toEqual([]);

  const noRecording = await breaks(app.page, 'POST', api('recordings'));
  await record.click();
  await expect.poll(() => noRecording.hits()).toBe(1);
  await expect(app.says(FAILED)).toBeVisible();
  await expect(record).toBeVisible();
  expect(await recordings(app)).toEqual([]);
  await noRecording.mend();
  await record.click();
  await expect.poll(async () => (await recordings(app)).map((r) => r.card.title)).toEqual([game.title]);
  const will = sheet.getByRole('button', { name: words.notices.willRecord, exact: true });
  await expect(will).toHaveAttribute('aria-pressed', 'true');
  await will.click();
  await expect.poll(() => recordings(app)).toEqual([]);
  await record.click();
  await expect.poll(async () => (await recordings(app)).length).toBe(1);
  await undo(app).click();
  await expect.poll(() => recordings(app)).toEqual([]);
});

test('the server gone is said, at the door and in the middle, and unsaid when it is back', async ({
  app,
  server,
  mistakes,
}) => {
  const said = app.says(words.notices.lost);
  // Opened while nobody answers: what was here last is drawn, and that is said.
  await app.page.route(api('.*'), (route) => route.abort('connectionrefused'));
  await app.page.reload();
  await expect(said).toBeVisible();
  await expect(app.page.getByRole('navigation').first()).toBeVisible();
  await app.page.unroute(api('.*'));
  await expect(said).toHaveCount(0, { timeout: 40_000 });
  // And gone while somebody is looking.
  await server.stop();
  await expect(said).toBeVisible({ timeout: 70_000 });
  // What the browser says of the parts of the app it could not fetch meanwhile. Open: by the code (frame/Frame.svelte
  // has no `catch` on them) such a part may stay away until the page is loaded again. Not tried.
  mistakes.length = 0;
});

test('with no server from the start there is a way to try again', async ({ app }) => {
  // Nothing of an earlier visit is here to be drawn meanwhile.
  await app.page.evaluate(() => localStorage.clear());
  await app.page.route(api('boot'), (route) => route.abort('connectionrefused'));
  await app.page.goto(app.url);
  const again = app.page.getByRole('button');
  await expect(again).toHaveCount(1);
  await app.page.unroute(api('boot'));
  await again.click();
  await expect(app.page.getByRole('navigation').first()).toBeVisible();
});

test('a page that did not load offers to load it again, and does', async ({ app, mistakes }) => {
  const part = /\/assets\/Events-[^/]*\.js$/;
  await app.page.route(part, (route) => route.abort('connectionrefused'));
  await app.nav(words.nav.events).click();
  const again = app.page.getByRole('main').getByRole('button');
  await expect(again).toHaveCount(1);
  await app.page.unroute(part);
  await Promise.all([app.page.waitForEvent('load'), again.click()]);
  await expect(app.page.getByRole('main').getByRole('tab').first()).toBeVisible();
  await expect(app.page).toHaveURL(/\/events$/);
  mistakes.length = 0; // the browser's own words about the part it could not fetch
});

test('a sheet that did not load says so, and the next press opens it', async ({ app }) => {
  // Its styles alone, which the browser asks for again: what a server that was away for a moment leaves behind.
  const part = /\/assets\/HouseSheet-[^/]*\.css$/;
  await app.page.route(part, (route) => route.abort('connectionrefused'));
  await app.page.reload();
  const lamp = app.page.getByRole('button', { name: words.house.lamp });
  const notice = app.page.getByRole('status').getByRole('group');
  await lamp.click();
  await expect(notice.getByRole('button').first(), 'it is said, with a way out').toBeVisible();
  await expect(app.page.getByRole('dialog')).toHaveCount(0);
  await app.page.unroute(part);
  await lamp.click();
  await expect(app.page.getByRole('dialog', { name: words.house.sheet })).toBeVisible();
});

test('a part whose code did not come can be loaded again from what says so', async ({ app }) => {
  const part = /\/assets\/HouseSheet-[^/]*\.js$/;
  await app.page.route(part, (route) => route.abort('connectionrefused'));
  await app.page.reload();
  const lamp = app.page.getByRole('button', { name: words.house.lamp });
  await lamp.click();
  const way = app.page.getByRole('status').getByRole('group').getByRole('button').first();
  await expect(way).toBeVisible();
  await app.page.unroute(part);
  await Promise.all([app.page.waitForEvent('load'), way.click()]);
  await lamp.click();
  await expect(app.page.getByRole('dialog', { name: words.house.sheet })).toBeVisible();
});

test('a sheet about a list that did not load does not come by itself later', async ({ app }) => {
  const made = await app.api<{ id: string }>('POST', 'lists', { name: 'Porch', keys: [] });
  // Its styles alone, as for the house's sheet above.
  const part = /\/assets\/ListSheet-[^/]*\.css$/;
  await app.page.route(part, (route) => route.abort('connectionrefused'));
  await app.page.goto(`${app.url}/library/favorites?list=${made.id}`);
  const rename = async () => {
    await app.page.getByRole('button', { name: words.lists.moreFor('Porch') }).click();
    await app.page.getByRole('menuitem', { name: words.lists.rename, exact: true }).click();
  };
  await rename();
  await expect(app.page.getByRole('status').getByRole('group').getByRole('button').first()).toBeVisible();
  await app.page.unroute(part);
  // Another page, in the same visit: that is one of the changes that asks what is wanted now.
  await app.nav(words.nav.home).click();
  await expect(app.page.locator('a.tile').first()).toBeVisible();
  await app.page.waitForTimeout(1_500); // time for a sheet that was still wanted to come: its file is on this machine
  await expect(app.page.getByRole('dialog')).toHaveCount(0);
  // Asked for again, it is there.
  await app.page.goBack();
  await rename();
  await expect(app.page.getByRole('dialog', { name: words.lists.renaming }).getByRole('textbox')).toHaveValue('Porch');
});

test('what a blink of the network drops is asked for once more: the search is not left blank', async ({ app }) => {
  await app.page.reload(); // nothing of the search is here yet
  await expect(app.page.getByRole('main')).toBeVisible();
  let asked = 0;
  await app.page.route(/\/assets\/SearchPanel-[^/]*\.css$/, (route) =>
    asked++ ? route.continue() : route.abort('connectionreset'),
  );
  await app.search(news.name);
  await expect(app.best(news.name)).toBeVisible();
  expect(asked, 'its styles were asked for again').toBeGreaterThan(1);
});

test('a search that cannot come closes and says so', async ({ app }) => {
  await app.page.reload();
  await expect(app.page.getByRole('main')).toBeVisible();
  await app.page.route(/\/assets\/SearchPanel-[^/]*\.css$/, (route) => route.abort('connectionrefused'));
  await app.page.keyboard.press('/');
  await expect(app.page.getByRole('status').getByRole('group').getByRole('button').first()).toBeVisible();
  await expect(app.searchPanel).toHaveCount(0);
});

test('a first screen whose code did not come says so, and loads again', async ({ page, server }) => {
  const part = /\/assets\/SignIn-[^/]*\.js$/;
  await page.route(part, (route) => route.abort('connectionrefused'));
  await page.goto(server.url);
  const way = page.getByRole('button');
  await expect(way).toHaveCount(1);
  await page.unroute(part);
  await Promise.all([page.waitForEvent('load'), way.click()]);
  await expect(page.locator('input[type="password"]')).toBeVisible();
});

test('a page that breaks leaves the rest of the app working', async ({ app, mistakes }) => {
  // An answer no server of ours gives: a list with nothing where a recording should be.
  const nothing = { sports: [], counts: { now: 0, today: 0, week: 0, undated: 0 }, events: [null] };
  await app.page.route(api('events'), (route) => route.fulfill({ json: nothing }));
  await app.nav(words.nav.events).click();
  const again = app.page.getByRole('main').getByRole('button');
  await expect(again).toHaveCount(2); // Try again, and the way to Home
  await expect(app.page.getByRole('navigation').first()).toBeVisible();
  expect(mistakes.length, 'what broke is in the console').toBeGreaterThan(0);
  await app.nav(words.nav.home).click();
  await expect(app.page.locator('a.tile').first()).toBeVisible();
  mistakes.length = 0;
});

test('a new version is offered, and loading it is one press', async ({ app, otherScreen }) => {
  const sofa = await otherScreen('Sofa');
  await app.page.route(api('boot'), async (route) => {
    const res = await route.fetch();
    await route.fulfill({ response: res, json: { ...(await res.json()), build: 'a-newer-build' } });
  });
  await app.page.evaluate(() => Object.assign(window, { sameVisit: true }));
  // Any change that sends the app to ask who it is again: here, the same person's choice made on another screen.
  await sofa.api('PUT', 'prefs', { languages: ['en'], stillHours: 3 });
  const notice = app.page.getByRole('status').getByRole('group');
  await expect(notice).toBeVisible({ timeout: 20_000 });
  await app.page.unroute(api('boot'));
  await Promise.all([app.page.waitForEvent('load'), notice.getByRole('button').first().click()]);
  expect(await app.page.evaluate(() => 'sameVisit' in window)).toBe(false);
  await expect(app.page.getByRole('main')).toBeVisible();
});

test('a search of the games offers another day only while there is one', async ({ app }) => {
  const main = app.page.getByRole('main');
  await app.visit('events?q=zzzz');
  await expect(main.getByRole('button', { name: 'Clear search' })).toBeVisible();
  await expect(main.getByText('Try another team or league.')).toBeVisible();
  await expect(main.getByRole('button', { name: 'Show this week' })).toHaveCount(0);
  await app.visit('events/week?q=zzzz');
  await expect(main.getByText('Try another team or league.')).toBeVisible();
  await expect(main.getByText('Try another day')).toHaveCount(0);
});
