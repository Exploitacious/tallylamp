/**
 * Taking a recording away, in each state it can be in: with the Undo that goes with it, without
 * it, and when the server fails. What counts is what the server has once the chance to undo has
 * passed, and what the page shows after a reload.
 */
import { expect, test } from '../lib/test.ts';
import { api, breaks, FAILED } from '../lib/house.ts';
import { channelKey, news, other, unkept } from '../lib/catalog.ts';
import * as words from '../lib/words.ts';
import type { App } from '../lib/app.ts';

// The failures here are made by the browser's routing, which a service worker would go round.
test.use({ serviceWorkers: 'block' });

/** The app tells the server this long after the press, so that Undo is still good until then. */
const SENT_AFTER = 6_200;

interface Rec {
  id: number;
  state: string;
  since?: number;
  card: { title: string };
}
const list = (app: App) => app.api<Rec[]>('GET', 'recordings');
const titles = async (app: App) => (await list(app)).map((r) => r.card.title).sort();
const stateOf = async (app: App, title: string) => (await list(app)).find((r) => r.card.title === title)?.state;

const channel = channelKey(news.name);
/** One that is still to come, a while from now. */
const scheduled = (app: App, title: string, hours: number) => {
  const now = Math.floor(Date.now() / 1000);
  const start = now + hours * 3600;
  return app.api<Rec>('POST', 'recordings', { channel, start, stop: start + 1800, title });
};
/** One that is being recorded, with something of it here. */
async function running(app: App, title: string): Promise<Rec> {
  const rec = await app.api<Rec>('POST', 'recordings', { channel, start: 0, stop: 0, title });
  await expect.poll(async () => (await list(app)).find((r) => r.id === rec.id)?.since ?? 0).toBeGreaterThan(0);
  return rec;
}

const open = (app: App) => app.visit('library/recordings');
const menuItem = (app: App, name: string) => app.page.getByRole('menuitem', { name, exact: true });
const undo = (app: App) => app.page.getByRole('button', { name: words.common.undo, exact: true });
/** A part of the page, by the heading or name it has. */
const part = (app: App, name: string) => app.page.getByRole('region', { name, exact: true });

/** Past the moment the server would have been told, and a little more. */
const passed = (app: App) => app.page.waitForTimeout(SENT_AFTER + 1_500);

test('a recording to come is cancelled, unless Undo is pressed, and it stays when the server fails', async ({
  app,
}) => {
  await scheduled(app, 'Night Watch', 2);
  await scheduled(app, 'Late Watch', 5);
  await open(app);
  const coming = part(app, words.recordings.coming);
  await expect(coming.getByRole('listitem')).toHaveCount(2);
  const night = () => app.page.getByRole('button', { name: words.recordings.cancelNamed('Night Watch') });

  await night().click();
  await expect(coming.getByRole('listitem')).toHaveCount(1);
  await undo(app).click();
  await expect(coming.getByRole('listitem')).toHaveCount(2);
  await passed(app);
  expect(await titles(app)).toEqual(['Late Watch', 'Night Watch']);

  // From the row's menu, and this time it is let pass. Only the one pressed goes.
  await coming
    .getByRole('button', { name: /Night Watch/ })
    .first()
    .click();
  await menuItem(app, words.recordings.cancel).click();
  await expect.poll(() => titles(app), { timeout: 15_000 }).toEqual(['Late Watch']);
  await open(app);
  await expect(coming.getByRole('listitem')).toHaveCount(1);
  await expect(coming).toContainText('Late Watch');

  const broken = await breaks(app.page, 'DELETE', api('recordings/\\d+'));
  await app.page.getByRole('button', { name: words.recordings.cancelNamed('Late Watch') }).click();
  await expect(coming).toHaveCount(0); // gone from the screen at once
  await expect(app.says(FAILED)).toBeVisible({ timeout: 15_000 });
  await expect(coming).toContainText('Late Watch'); // and back, because it is still there
  expect(broken.hits()).toBe(1);
  expect(await titles(app)).toEqual(['Late Watch']);
});

test('stop and delete: Undo keeps it recording, and letting it pass takes it away', async ({ app, panel }) => {
  await running(app, 'Porch Hour');
  await open(app);
  const now = part(app, words.recordings.now);
  const stopAndDelete = async () => {
    await now.getByRole('button', { name: words.recordings.moreFor('Porch Hour') }).click();
    await menuItem(app, words.recordings.stopAndDelete).click();
  };

  await stopAndDelete();
  await expect(now).toHaveCount(0);
  await undo(app).click();
  await expect(now).toBeVisible();
  await passed(app);
  expect(await stateOf(app, 'Porch Hour')).toBe('recording');

  const broken = await breaks(app.page, 'DELETE', api('recordings/\\d+'));
  await stopAndDelete();
  await expect(app.says(FAILED)).toBeVisible({ timeout: 15_000 });
  await expect(now).toBeVisible();
  expect(await stateOf(app, 'Porch Hour')).toBe('recording');
  await broken.mend();

  await stopAndDelete();
  await expect.poll(() => titles(app), { timeout: 15_000 }).toEqual([]);
  // The provider is let go with it.
  await expect.poll(() => panel.ours(), { timeout: 20_000 }).toEqual([]);
  await open(app);
  await expect(part(app, words.recordings.now)).toHaveCount(0);
});

test('stop and keep ends the recording and keeps it, and a server that fails leaves it running', async ({
  app,
  panel,
}) => {
  await running(app, 'Porch Hour');
  await app.page.waitForTimeout(3_000);
  await open(app);
  const now = part(app, words.recordings.now);
  const stop = now.getByRole('button', { name: words.recordings.stopAndKeep });

  const broken = await breaks(app.page, 'POST', api('recordings/\\d+/stop'));
  await stop.click();
  await expect(app.says(FAILED)).toBeVisible();
  expect(broken.hits()).toBe(1);
  expect(await stateOf(app, 'Porch Hour')).toBe('recording');
  await expect(now).toBeVisible();
  await broken.mend();

  await stop.click();
  await expect.poll(() => stateOf(app, 'Porch Hour')).toMatch(/^(done|partial)$/);
  await expect(now).toHaveCount(0);
  await expect(part(app, words.recordings.done)).toContainText('Porch Hour');
  await expect.poll(() => panel.ours(), { timeout: 20_000 }).toEqual([]);
  await open(app);
  await expect(part(app, words.recordings.done)).toContainText('Porch Hour');
});

test('a recording that is here is deleted only when Undo has passed', async ({ app }) => {
  const rec = await running(app, 'Porch Hour');
  await app.page.waitForTimeout(3_000);
  await app.api('POST', `recordings/${rec.id}/stop`);
  await open(app);
  const done = part(app, words.recordings.done);
  const remove = async () => {
    await done.getByRole('button', { name: words.recordings.moreFor('Porch Hour') }).click();
    await menuItem(app, words.recordings.delete).click();
  };

  await remove();
  await expect(done).toHaveCount(0);
  await undo(app).click();
  await expect(done).toContainText('Porch Hour');
  await passed(app);
  expect(await titles(app)).toEqual(['Porch Hour']);

  // Leaving the page before the chance has passed does not lose the press: it is sent then.
  await remove();
  await app.page.goto(`${app.url}/library/history`);
  await expect.poll(() => titles(app), { timeout: 15_000 }).toEqual([]);
  await open(app);
  await expect(app.page.getByRole('main')).not.toContainText('Porch Hour');
});

test('what was missed is taken off the list, with Undo', async ({ app, panel }) => {
  // Another app has the line for the whole of it, and the provider keeps nothing of this channel, so this one comes and
  // goes without a picture.
  const [id] = await panel.channelIds(other.rows);
  await panel.hold(`live:${id}`);
  await app.api('PUT', 'house', { padStart: 0, padStop: 0 }); // by default a recording runs over by five minutes
  const now = Math.floor(Date.now() / 1000);
  const lost = { channel: channelKey(unkept.name), start: now + 1, stop: now + 8, title: 'Lost Hour' };
  await app.api('POST', 'recordings', lost);
  await expect.poll(() => stateOf(app, 'Lost Hour'), { timeout: 45_000 }).toBe('missed');
  await open(app);
  const missed = part(app, words.recordings.missed);
  const off = app.page.getByRole('button', { name: words.recordings.takeOffNamed('Lost Hour') });

  await off.click();
  await expect(missed).toHaveCount(0);
  await undo(app).click();
  await expect(missed).toContainText('Lost Hour');
  await passed(app);
  expect(await titles(app)).toEqual(['Lost Hour']);

  // Through the row's own menu, let pass.
  await missed
    .getByRole('button', { name: /Lost Hour/ })
    .first()
    .click();
  await menuItem(app, words.recordings.takeOff).click();
  await expect.poll(() => titles(app), { timeout: 15_000 }).toEqual([]);
  await open(app);
  await expect(app.page.getByRole('main')).not.toContainText('Lost Hour');
});

test('the guide says "Recording," and then the channel, with a space between them', async ({ app }) => {
  // The first row of the guide is the one chosen as it opens: what is on there now, recorded as its button does it.
  const key = channelKey(other.name);
  const { schedule } = await app.api<{ schedule: { s: number; e: number; t: string }[] }>('GET', `channels/${key}`);
  const now = Date.now() / 1000;
  const on = schedule.find((p) => p.s <= now && p.e > now)!;
  await app.api('POST', 'recordings', { channel: key, start: on.s, stop: on.e, title: on.t });
  await app.visit('guide');
  await expect(app.page.getByRole('region', { name: 'About the program' })).toContainText(
    new RegExp(`Recording until \\d+:\\d\\d [AP]M, ${other.name}, `),
  );
});

test("one's own change, still on its way, does not keep a cancel from going, also over a reload", async ({ app }) => {
  await scheduled(app, 'Night Watch', 2);
  await scheduled(app, 'Late Watch', 5);
  await open(app);
  const coming = part(app, words.recordings.coming);
  const priority = async (title: string) => {
    await coming
      .getByRole('button', { name: new RegExp(title) })
      .first()
      .click();
    await menuItem(app, 'Record even if someone is watching').click();
  };
  const cancel = (title: string) => app.page.getByRole('button', { name: words.recordings.cancelNamed(title) }).click();

  // Held before it reaches the server: the cancel waits behind it and goes with what it makes of the recording.
  await app.page.route(api('recordings/\\d+'), async (route) => {
    if (route.request().method() !== 'PUT') return route.fallback();
    await new Promise((done) => setTimeout(done, 2_500));
    await route.continue();
  });
  await priority('Night Watch');
  await cancel('Night Watch');
  await expect.poll(() => titles(app), { timeout: 20_000 }).toEqual(['Late Watch']);

  // The server has the change and its answer never comes: the page is left while both wait.
  await app.page.unrouteAll({ behavior: 'ignoreErrors' });
  let there = false;
  await app.page.route(api('recordings/\\d+'), async (route) => {
    if (route.request().method() !== 'PUT') return route.fallback();
    await route.fetch();
    there = true;
  });
  await priority('Late Watch');
  await expect.poll(() => there).toBe(true);
  await cancel('Late Watch');
  await open(app); // the page is loaded anew
  await expect.poll(() => titles(app), { timeout: 20_000 }).toEqual([]);
  await app.page.unrouteAll({ behavior: 'ignoreErrors' });
});

test('beside a long recording the hint of the search field is whole, or one whole word', async ({ app }) => {
  const { page } = app;
  const hint = page.getByRole('banner').getByRole('button', { name: 'Search', exact: true });
  const said = () =>
    hint.evaluate((el) =>
      [...el.querySelectorAll('span')]
        .filter((s) => s.clientWidth)
        .map((s) => [s.textContent, s.scrollWidth - el.clientWidth < 0]),
    );
  await page.goto(app.url);
  await expect.poll(async () => (await said())[0]).toEqual(['Search channels, games, movies', true]);
  await running(app, 'The Lighthouse Keepers of Northern Ravensport at Large');
  await expect(page.getByRole('banner').getByText(/until \d/)).toBeVisible();
  await expect.poll(async () => (await said())[0]).toEqual(['Search', true]);
  const box = (await hint.boundingBox())!;
  const word = (await hint.getByText('Search', { exact: true }).boundingBox())!;
  expect(word.x + word.width).toBeLessThanOrEqual(box.x + box.width);
});
