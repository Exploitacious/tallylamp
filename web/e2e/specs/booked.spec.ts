/**
 * Two ways a recording was lost. An Undo from before somebody else's say took away their booking; and fifteen minutes booked
 * by hand stood for the whole program, so that it could not be recorded and "Cancel recording" removed the fifteen minutes.
 */
import { expect, test } from '../lib/test.ts';
import { channelKey, other } from '../lib/catalog.ts';
import * as words from '../lib/words.ts';
import type { App } from '../lib/app.ts';

interface Rec {
  id: number;
  channel: string;
  start: number;
  stop: number;
  card: { title: string };
}
const list = (app: App) => app.api<Rec[]>('GET', 'recordings');
const titles = async (app: App) => (await list(app)).map((r) => r.card.title).sort();
const ids = async (app: App) => (await list(app)).map((r) => r.id);
const undo = (app: App) => app.page.getByRole('button', { name: words.common.undo, exact: true });
/** Time enough for what another device did to be heard of and read. */
const SOON = { timeout: 4_000 };

interface Game {
  key: string;
  title: string;
  begins: number;
}
/** A game well ahead whose two names no other game of the week has, and its sheet. */
async function gameAhead(app: App) {
  const { events } = await app.api<{ events: Game[] }>('GET', 'events?when=week');
  const sides = (g: Game) => g.title.split(/ (?:at|vs\.?) /);
  const soon = Date.now() / 1000 + 3600;
  const game = events.find(
    (g) => g.begins > soon && sides(g).every((s) => events.filter((o) => o.title.includes(s)).length === 1),
  )!;
  expect(game, 'the demo catalog has a game to come').toBeTruthy();
  await app.page.goto(`${app.url}/events/week`);
  await app.page
    .getByRole('main')
    .getByRole('button', { name: new RegExp(sides(game)[0]!) })
    .first()
    .click();
  return { game, sheet: app.page.getByRole('dialog', { name: game.title }) };
}

test("a game's Undo goes once another device has canceled it, and never takes that device's booking", async ({
  app,
  otherScreen,
}) => {
  const { game, sheet } = await gameAhead(app);
  await sheet.getByRole('button', { name: words.record.record, exact: true }).click();
  await expect.poll(() => titles(app)).toEqual([game.title]);
  const [mine] = await list(app);
  // Held while somebody is at it: it would not go by its time.
  await undo(app).hover();
  // Its own booking, read again, leaves it be.
  await expect(sheet.getByRole('button', { name: words.record.willRecord, exact: true })).toBeVisible();
  await app.page.waitForTimeout(1_500);
  await expect(undo(app)).toBeVisible();

  const phone = await otherScreen('Phone', 'phone');
  await phone.api('DELETE', `recordings/${mine!.id}`);
  await expect(undo(app)).toHaveCount(0, SOON);
  await expect(sheet.getByRole('button', { name: words.record.record, exact: true })).toBeVisible();

  const theirs = await phone.api<Rec>('POST', 'recordings', {
    channel: mine!.channel,
    start: mine!.start,
    stop: mine!.stop,
    title: game.title,
    event: game.key,
  });
  await expect(sheet.getByRole('button', { name: words.record.willRecord, exact: true })).toBeVisible();
  await expect(undo(app)).toHaveCount(0);
  expect(await ids(app)).toEqual([theirs.id]);
});

interface Program {
  s: number;
  e: number;
  t: string;
}
const channel = channelKey(other.name);
/** One that is well ahead, with its row on the channel's page. */
async function programAhead(app: App) {
  const { schedule } = await app.api<{ schedule: Program[] }>('GET', `channels/${channel}`);
  const now = Date.now() / 1000;
  const p = schedule.find(
    (x) => x.s > now + 3600 && x.e - x.s >= 1800 && schedule.filter((o) => o.t === x.t).length === 1,
  )!;
  expect(p, 'the demo catalog has a program of half an hour or more to come').toBeTruthy();
  await app.page.goto(`${app.url}/channel/${channel}`);
  const rows = app.page.getByRole('region', { name: words.record.schedule, exact: true });
  return { p, row: rows.getByRole('listitem').filter({ hasText: p.t }) };
}

test('fifteen minutes booked by hand are not the program: "Record" stays, and a cancel names what goes', async ({
  app,
}) => {
  const name = 'Last fifteen minutes';
  const { p, row } = await programAhead(app);
  await app.api('POST', 'recordings', { channel, start: p.e - 900, stop: p.e, title: name });

  await expect(row.getByRole('button', { name: words.stretch.mark })).toBeVisible();
  await row.getByRole('button', { name: words.stretch.mark }).click();
  const sheet = app.page.getByRole('dialog', { name: p.t });
  const button = (n: string) => sheet.getByRole('button', { name: n });
  const record = sheet.getByRole('button', { name: words.record.record, exact: true });
  await expect(sheet.getByText(words.stretch.will(name))).toBeVisible();
  await expect(record).toBeVisible();
  await expect(button(words.stretch.cancel(name))).toBeVisible();
  await expect(button(words.record.willRecord)).toHaveCount(0);

  // "Record" books the whole program, and the fifteen minutes stay.
  await record.click();
  await expect.poll(() => titles(app)).toEqual([p.t, name].sort());
  await expect(sheet.getByText(words.stretch.will(name))).toHaveCount(0);
  await button(words.record.willRecord).click();
  await expect.poll(() => titles(app)).toEqual([name]);

  // And what is canceled by its name is all that goes.
  await button(words.stretch.cancel(name)).click();
  await expect(app.says(words.stretch.canceled(name))).toBeVisible();
  await expect.poll(() => titles(app)).toEqual([]);
});

test('"Cancel recording" on a menu that was open meanwhile leaves the booking another device made since', async ({
  app,
  otherScreen,
}) => {
  const { p, row } = await programAhead(app);
  const book = (from: App) => from.api<Rec>('POST', 'recordings', { channel, start: p.s, stop: p.e, title: p.t });
  const mine = await book(app);
  await expect(row.getByRole('button', { name: /Will be recorded/ })).toBeVisible();
  await row.getByRole('button', { name: /Will be recorded/ }).click({ button: 'right' });
  const item = app.page.getByRole('menuitem', { name: words.record.willRecord }); // its key follows its words
  await expect(item).toBeVisible();

  const phone = await otherScreen('Phone', 'phone');
  await phone.api('DELETE', `recordings/${mine.id}`);
  const theirs = await book(phone);
  await item.click();
  // What the menu spoke of is gone, and that is said; the new booking is untouched.
  await expect(app.says('This recording no longer exists.')).toBeVisible();
  expect(await ids(app)).toEqual([theirs.id]);
});

test('a long booking name pushes no button of the guide off the screen, and a longer booking says its hours', async ({
  app,
}) => {
  const name = 'Kestrel Point Comets at Pinehollow Vipers';
  const { p } = await programAhead(app);
  const stretch = await app.api<Rec>('POST', 'recordings', { channel, start: p.e - 900, stop: p.e, title: name });
  const reader = app.page.getByRole('region', { name: words.stretch.reader });
  // The guide may still be on its way to that hour when the pointer arrives: it is moved again until the bar says so.
  const point = async () => {
    await app.page.goto(`${app.url}/guide?q=${other.name}&at=${p.s}`);
    const box = app.page.getByRole('gridcell').filter({ hasText: p.t }).first();
    await expect(async () => {
      await box.hover({ position: { x: 20, y: 10 } });
      await box.hover({ position: { x: 60, y: 30 } });
      await expect(reader).toContainText(p.t, { timeout: 1_000 });
    }).toPass();
  };
  // Two computers, and a narrower window where the bar has its buttons beside the title.
  for (const size of [
    { width: 1440, height: 900 },
    { width: 1280, height: 720 },
    { width: 768, height: 1024 },
  ]) {
    await app.page.setViewportSize(size);
    await point();
    await expect(reader).toContainText(words.stretch.will(name));
    await expect(reader.getByRole('button', { name: words.stretch.cancel(name) })).toBeVisible();
    for (const button of await reader.getByRole('button').all())
      await expect(button).toBeInViewport({ ratio: 1 });
    // Nothing of the bar stands outside it: no row of buttons pushes the words off the bottom.
    const spills = () => reader.evaluate((r) => r.scrollHeight - r.clientHeight);
    await expect.poll(spills, `${size.width} by ${size.height}`).toBeLessThanOrEqual(1);
  }

  // A booking of more than the program: its button names it, and its hours are said beside.
  await app.api('DELETE', `recordings/${stretch.id}`);
  await app.api('POST', 'recordings', { channel, start: p.s - 3600, stop: p.e + 3600, title: 'All night' });
  await point();
  await expect(reader).toContainText(words.stretch.whole('All night'));
  await expect(reader.getByRole('button', { name: words.stretch.cancel('All night') })).toBeVisible();
});

test('a stretch named after its program is a stretch all the same', async ({ app }) => {
  const { p, row } = await programAhead(app);
  await app.api('POST', 'recordings', { channel, start: p.e - 900, stop: p.e, title: p.t });
  await row.getByRole('button', { name: words.stretch.mark }).click();
  const sheet = app.page.getByRole('dialog', { name: p.t });
  await expect(sheet.getByText(words.stretch.will(p.t))).toBeVisible();
  await expect(sheet.getByRole('button', { name: words.stretch.cancel(p.t) })).toBeVisible();
  await sheet.getByRole('button', { name: words.record.record, exact: true }).click();
  await expect.poll(async () => (await list(app)).length).toBe(2);
});
