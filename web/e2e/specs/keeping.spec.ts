/**
 * What makes recordings go: deleting a show's watched episodes, ending the rule that records it, letting one go by itself
 * after some days, how much room the house gives them, and the question of what gives way when a recording is due.
 */
import { expect, test } from '../lib/test.ts';
import { api, breaks, FAILED } from '../lib/house.ts';
import { channelKey, news, unkept } from '../lib/catalog.ts';
import { waitForPicture } from '../lib/picture.ts';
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
  series?: number;
  goAfter?: number;
  goes?: string;
  card: { title: string; key: string };
}
const list = (app: App) => app.api<Rec[]>('GET', 'recordings');
const ids = async (app: App) => (await list(app)).map((r) => r.id).sort((a, b) => a - b);
const series = (app: App) => app.api<{ id: number; title: string }[]>('GET', 'series');

/** Records what is on for a few seconds, then ends it: there is something to keep. */
async function recorded(app: App, title: string, rule = false): Promise<number> {
  const channel = channelKey(news.name);
  const rec = await app.api<Rec>('POST', 'recordings', { channel, start: 0, stop: 0, title, series: rule });
  await expect.poll(async () => (await list(app)).find((r) => r.id === rec.id)?.since ?? 0).toBeGreaterThan(0);
  await app.page.waitForTimeout(3_000);
  await app.api('POST', `recordings/${rec.id}/stop`);
  return rec.id;
}

const menuItem = (app: App, name: string | RegExp) =>
  app.page.getByRole('menuitem', { name }).or(app.page.getByRole('menuitemradio', { name })).first();
const undo = (app: App) => app.page.getByRole('button', { name: words.common.undo, exact: true });
const passed = (app: App) => app.page.waitForTimeout(SENT_AFTER + 1_500);

test("a show's watched episodes are deleted, the others stay, and the rule is ended with Undo", async ({ app }) => {
  const old = await recorded(app, 'Porch Hour', true);
  const fresh = await recorded(app, 'Porch Hour', true);
  expect(old).not.toBe(fresh);
  await app.api('PUT', `seen/r:${old}`);
  const [rule] = await series(app);
  await app.visit('library/recordings');
  await app.page
    .getByRole('link', { name: /Porch Hour/ })
    .first()
    .click();
  const episodes = app.page.getByRole('region', { name: words.recordings.episodes, exact: true });
  await expect(episodes.getByRole('link')).toHaveCount(2);
  const more = async (item: RegExp) => {
    await app.page.getByRole('button', { name: words.recordings.moreFor('Porch Hour') }).click();
    await menuItem(app, item).click();
  };

  await more(words.recordings.deleteWatched);
  await expect(episodes.getByRole('link')).toHaveCount(1);
  await undo(app).click();
  await expect(episodes.getByRole('link')).toHaveCount(2);
  await passed(app);
  expect(await ids(app)).toEqual([old, fresh]);

  const broken = await breaks(app.page, 'DELETE', api('recordings/\\d+'));
  await more(words.recordings.deleteWatched);
  await expect(app.says(FAILED)).toBeVisible({ timeout: 15_000 });
  await expect(episodes.getByRole('link')).toHaveCount(2);
  await broken.mend();

  await more(words.recordings.deleteWatched);
  await expect.poll(() => ids(app), { timeout: 15_000 }).toEqual([fresh]);
  await app.page.reload();
  await expect(episodes.getByRole('link')).toHaveCount(1);

  // Stop recording the show: the rule goes, what was recorded stays.
  await more(words.recordings.stopShow);
  await undo(app).click();
  await passed(app);
  expect((await series(app)).map((s) => s.id)).toEqual([rule!.id]);

  await app.page
    .getByRole('link', { name: /Porch Hour/ })
    .first()
    .click();
  const broke = await breaks(app.page, 'DELETE', api('series/\\d+'));
  await more(words.recordings.stopShow);
  await expect(app.says(FAILED)).toBeVisible({ timeout: 15_000 });
  expect((await series(app)).map((s) => s.id)).toEqual([rule!.id]);
  await broke.mend();

  await app.page
    .getByRole('link', { name: /Porch Hour/ })
    .first()
    .click();
  await more(words.recordings.stopShow);
  await expect.poll(() => series(app), { timeout: 15_000 }).toEqual([]);
  expect(await ids(app)).toEqual([fresh]);
  await app.visit('library/recordings');
  await expect(app.page.getByRole('main')).toContainText('Porch Hour');
});

test('a recording is given days, by its own choice and by the house, and keeps them', async ({ app }) => {
  const id = await recorded(app, 'Porch Hour');
  const one = async () => (await list(app)).find((r) => r.id === id)!;
  await app.visit('library/recordings');
  const choose = async (label: string) => {
    await app.page.getByRole('button', { name: words.recordings.moreFor('Porch Hour') }).click();
    await menuItem(app, words.recordings.goesByItself).click();
    await app.page.getByRole('menuitemradio', { name: label, exact: true }).click();
  };

  await choose(words.recordings.afterDays(7));
  await expect.poll(async () => (await one()).goAfter).toBe(7);
  const goes = (await one()).goes!;
  expect(goes).toBeTruthy(); // the server says when, and the row shows it
  await app.page.reload();
  await expect(app.page.getByRole('main')).toContainText(goes, { ignoreCase: true }); // it stands inside a line

  const broken = await breaks(app.page, 'PUT', api('recordings/\\d+/goes'));
  await choose(words.recordings.never);
  await expect(app.says(FAILED)).toBeVisible();
  expect((await one()).goAfter).toBe(7);
  await broken.mend();

  await choose(words.recordings.never);
  await expect.poll(async () => (await one()).goAfter).toBe(-1);
  expect((await one()).goes ?? '').toBe('');
  await choose(words.recordings.asTheHouse);
  await expect.poll(async () => (await one()).goAfter ?? 0).toBe(0);

  // The house's own choice, which this recording now follows.
  await app.visit('settings/storage?at=record-days');
  const house = async () => (await app.api<{ recordDays: number }>('GET', 'house')).recordDays;
  const days = app.page.locator('[data-setting="record-days"]').getByRole('button');
  await days.click();
  await app.page.getByRole('menuitemradio', { name: words.recordings.afterDays(30), exact: true }).click();
  await expect.poll(house).toBe(30);
  expect((await one()).goes).toBeTruthy();
  await app.page.reload();
  await expect(days).toContainText(words.recordings.afterDays(30));
  await days.click();
  await app.page.getByRole('menuitemradio', { name: words.recordings.never, exact: true }).click();
  await expect.poll(house).toBe(0);
  expect((await one()).goes ?? '').toBe('');
});

test('the steppers for room and for padding save each press, and go back when the server fails', async ({ app }) => {
  await app.visit('settings/storage');
  type House = Record<'reelGb' | 'reelHours' | 'filmGb' | 'padStart' | 'padStop', number>;
  const house = () => app.api<House>('GET', 'house');
  const was = await house();
  /** The stepper's two buttons, less and more, and what it shows. */
  const stepper = (item: string, nth = 0) => {
    const group = app.page.locator(`[data-setting="${item}"]`).getByRole('group').nth(nth);
    return {
      less: group.getByRole('button').first(),
      more: group.getByRole('button').nth(1),
      shows: group.getByRole('status'),
    };
  };
  const rows = [
    ['reelGb', stepper('reel', 0)],
    ['reelHours', stepper('reel', 1)],
    ['filmGb', stepper('films', 0)],
    ['padStart', stepper('padding', 0)],
    ['padStop', stepper('padding', 1)],
  ] as const;
  for (const [field, row] of rows) {
    await row.more.click();
    await expect.poll(async () => (await house())[field], { message: field }).toBeGreaterThan(was[field]);
  }
  const more = await house();
  await app.page.reload();
  for (const [field, row] of rows) {
    await expect(row.shows).toContainText(String(more[field]));
    await row.less.click();
    await expect.poll(async () => (await house())[field], { message: field }).toBeLessThan(more[field]);
  }

  const now = await house();
  const broken = await breaks(app.page, 'PUT', api('house'));
  const reel = stepper('reel', 0);
  const shown = await reel.shows.textContent();
  await reel.more.click();
  await expect(app.says(FAILED)).toBeVisible();
  expect(broken.hits()).toBe(1);
  await expect(reel.shows).toHaveText(shown!);
  expect((await house()).reelGb).toBe(now.reelGb);
});

test('a recording due while somebody watches is asked about: they give way, or it is left out', async ({
  app,
  panel,
}) => {
  test.setTimeout(150_000);
  await app.api('PUT', 'house', { padStart: 0, padStop: 0 });
  await app.watch(news.name);
  const due = (title: string, seconds: number) => {
    const start = Math.floor(Date.now() / 1000) + seconds;
    return app.api<Rec>('POST', 'recordings', { channel: channelKey(unkept.name), start, stop: start + 1800, title });
  };
  const state = async (title: string) => (await list(app)).find((r) => r.card.title === title)?.state;

  // The second answer keeps the picture and leaves the recording out.
  await due('Left Out', 240);
  await expect(app.question).toBeVisible({ timeout: 45_000 });
  await app.question.getByRole('button').nth(1).click();
  await expect.poll(() => state('Left Out')).toBe('missed');
  await expect(app.question).toHaveCount(0);
  await waitForPicture(app.page);
  expect(await panel.ours()).toHaveLength(1);

  // The first one agrees: at the time the screen goes over to it, and it is recorded from there.
  await due('Given Way', 25);
  await expect(app.question).toBeVisible({ timeout: 20_000 });
  await app.question.getByRole('button').first().click();
  await expect.poll(() => state('Given Way'), { timeout: 45_000 }).toBe('recording');
  await expect(app.page).toHaveURL(new RegExp(`/watch/${channelKey(unkept.name)}$`), { timeout: 30_000 });
  await waitForPicture(app.page, 30_000);
  expect(await panel.ours()).toHaveLength(1);
});

test('a menu left open deletes the episodes it counted, not those watched since', async ({ app, otherScreen }) => {
  const old = await recorded(app, 'Porch Hour', true);
  const fresh = await recorded(app, 'Porch Hour', true);
  await app.api('PUT', `seen/r:${old}`);
  await app.visit('library/recordings');
  await app.page
    .getByRole('link', { name: /Porch Hour/ })
    .first()
    .click();
  const main = app.page.getByRole('main');
  await expect(main).toContainText('1 unwatched');
  await app.page.getByRole('button', { name: words.recordings.moreFor('Porch Hour') }).click();
  const offered = menuItem(app, 'Delete 1 watched episode');
  await expect(offered).toBeVisible();

  const phone = await otherScreen('Phone', 'phone');
  await phone.api('PUT', `seen/r:${fresh}`);
  await expect(main).toContainText('all watched'); // under the menu that is open
  await offered.click();
  await expect.poll(() => ids(app), { timeout: 15_000 }).toEqual([fresh]);
  await passed(app);
  expect(await ids(app)).toEqual([fresh]);
});
