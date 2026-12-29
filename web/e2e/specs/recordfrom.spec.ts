/**
 * Recording from everywhere it can be asked for: the channel's page, a program's sheet, a row of the schedule, the player,
 * and by the clock. Each is checked by what the server holds, taken back again, and tried while the server fails.
 */
import { expect, test } from '../lib/test.ts';
import { api, breaks, FAILED } from '../lib/house.ts';
import { channelKey, news } from '../lib/catalog.ts';
import * as words from '../lib/words.ts';
import type { App } from '../lib/app.ts';

// The failures here are made by the browser's routing, which a service worker would go round.
test.use({ serviceWorkers: 'block' });

const channel = channelKey(news.name);
interface Rec {
  id: number;
  state: string;
  channel: string;
  start: number;
  stop: number;
  card: { title: string };
}
const list = (app: App) => app.api<Rec[]>('GET', 'recordings');
const brief = async (app: App) => (await list(app)).map((r) => `${r.state} ${r.card.title}`).sort();

interface Program {
  s: number;
  e: number;
  t: string;
}
/** What the channel's page lists: the program that is on, and one well ahead. */
async function programs(app: App) {
  const { schedule } = await app.api<{ schedule: Program[] }>('GET', `channels/${channel}`);
  const now = Date.now() / 1000;
  const on = schedule.find((p) => p.s <= now && now < p.e)!;
  const later = schedule.filter((p) => p.s > on.e && p.t !== on.t);
  return { on, later: later[0]!, after: later.find((p) => p.t !== later[0]!.t)! };
}
const openChannel = (app: App) => app.page.goto(`${app.url}/channel/${channel}`);
const button = (where: ReturnType<App['page']['getByRole']>, name: string) =>
  where.getByRole('button', { name, exact: true });
const undo = (app: App) => app.page.getByRole('button', { name: words.common.undo, exact: true });

test("the channel's page records what is on, takes it back, and says when the server cannot", async ({
  app,
  panel,
}) => {
  const { on } = await programs(app);
  await openChannel(app);
  const now = app.page.getByRole('region', { name: words.record.onNow, exact: true });

  const broken = await breaks(app.page, 'POST', api('recordings'));
  await button(now, words.record.record).click();
  await expect(app.says(FAILED)).toBeVisible();
  await expect(button(now, words.record.record)).toBeVisible(); // not left looking as if it records
  expect(await list(app)).toEqual([]);
  await broken.mend();

  await button(now, words.record.record).click();
  await expect.poll(() => brief(app)).toEqual([`recording ${on.t}`]);
  await expect(button(now, words.record.recording)).toHaveAttribute('aria-pressed', 'true');
  await openChannel(app);
  await expect(button(now, words.record.recording)).toBeVisible();

  // The same button takes it back.
  await button(now, words.record.recording).click();
  await expect.poll(() => brief(app)).toEqual([]);
  await expect.poll(() => panel.ours(), { timeout: 20_000 }).toEqual([]);
  // And so does Undo, on the notice.
  await button(now, words.record.record).click();
  await expect.poll(() => brief(app)).toEqual([`recording ${on.t}`]);
  await undo(app).click();
  await expect.poll(() => brief(app)).toEqual([]);
  await expect(button(now, words.record.record)).toBeVisible();
});

test("a program's sheet records it for later, and takes it back", async ({ app }) => {
  const { later } = await programs(app);
  await openChannel(app);
  const schedule = app.page.getByRole('region', { name: words.record.schedule, exact: true });
  await schedule.locator(`[data-fk="p:${later.s}"]`).click(); // what is still to come opens its sheet
  const sheet = app.page.getByRole('dialog', { name: later.t });

  const broken = await breaks(app.page, 'POST', api('recordings'));
  await button(sheet, words.record.record).click();
  await expect(app.says(FAILED)).toBeVisible();
  await expect(button(sheet, words.record.record)).toBeVisible();
  expect(await list(app)).toEqual([]);
  await broken.mend();

  await button(sheet, words.record.record).click();
  await expect.poll(() => brief(app)).toEqual([`scheduled ${later.t}`]);
  expect((await list(app))[0]).toMatchObject({ channel, start: later.s, stop: later.e });
  await button(sheet, words.record.willRecord).click();
  await expect.poll(() => brief(app)).toEqual([]);
  await expect(button(sheet, words.record.record)).toBeVisible();
});

test('a row of the schedule records and takes back its own program and no other', async ({ app }) => {
  const { later, after } = await programs(app);
  await openChannel(app);
  const row = (p: Program) => app.page.locator(`li[data-s="${p.s}"]`);
  await button(row(later), words.record.record).click();
  await button(row(after), words.record.record).click();
  await expect.poll(() => brief(app)).toEqual([`scheduled ${after.t}`, `scheduled ${later.t}`].sort());
  await app.page.reload();

  const broken = await breaks(app.page, 'DELETE', api('recordings/\\d+'));
  await button(row(later), words.record.dontRecord).click();
  await expect(app.says(FAILED)).toBeVisible();
  await expect(button(row(later), words.record.dontRecord)).toBeVisible(); // still on
  expect(await list(app)).toHaveLength(2);
  await broken.mend();

  await button(row(later), words.record.dontRecord).click();
  await expect.poll(() => brief(app)).toEqual([`scheduled ${after.t}`]);
  await expect(button(row(later), words.record.record)).toBeVisible();
  await expect(button(row(after), words.record.dontRecord)).toBeVisible();
});

test("the player's button records what plays and stops it again, keeping it", async ({ app }) => {
  const { on } = await programs(app);
  await app.watch(news.name);
  const recordButton = () => app.page.getByRole('button', { name: words.record.recordOrKeep, exact: true });
  const recording = app.page.getByRole('button', { name: words.record.playerRecording(on.t) });
  /** The first item of its menu is the program: record it, or stop. */
  const first = async (of: ReturnType<typeof recordButton>) => {
    await app.wake();
    await of.click();
    await app.page.getByRole('menuitem').first().click();
  };

  const broken = await breaks(app.page, 'POST', api('recordings'));
  await first(recordButton());
  await expect(app.says(FAILED)).toBeVisible();
  expect(await list(app)).toEqual([]);
  await broken.mend();

  await first(recordButton());
  await expect.poll(() => brief(app)).toEqual([`recording ${on.t}`]);
  await expect(recording).toBeAttached();
  await app.page.waitForTimeout(5_000);
  await first(recording);
  await expect
    .poll(() => brief(app))
    .toEqual([expect.stringMatching(new RegExp(`^(done|partial) `)) as unknown as string]);
  await app.wake();
  await expect(recordButton()).toBeVisible();
});

test('a time is recorded on the channel, whatever the guide says', async ({ app }) => {
  await openChannel(app);
  await app.page.getByRole('button', { name: words.record.more, exact: true }).click();
  await app.page.getByRole('menuitem', { name: words.record.byTime }).click();
  const sheet = app.page.locator('dialog[open]').last();
  const submit = sheet.getByRole('button', { name: words.record.record, exact: true });
  const clock = (ahead: number) => new Date(Date.now() + ahead * 60_000).toTimeString().slice(0, 5);
  // Late in the evening the start is after midnight, and the day has to say so: on today it would be a time long over. E2E_LATE=1 tries that at any hour.
  const day = async () => {
    if (!process.env.E2E_LATE && new Date(Date.now() + 90 * 60_000).getDate() === new Date().getDate()) return;
    await sheet.getByRole('button', { name: /^Day/ }).click();
    await app.page.getByRole('menu').getByText('Tomorrow', { exact: true }).click();
  };
  await day();
  await sheet.getByLabel(words.record.from, { exact: true }).fill(clock(90));
  await sheet.getByLabel(words.record.to, { exact: true }).fill(clock(90));
  // A time that ends where it starts is a day long, which is more than one recording may be.
  await expect(submit).toBeDisabled();
  await sheet.getByLabel(words.record.to, { exact: true }).fill(clock(150));
  await expect(submit).toBeEnabled();
  await sheet.getByLabel(words.record.name, { exact: true }).fill('Kitchen Radio Hour');

  // A server that fails: said, and the form stays with what was typed, to be sent again.
  const broken = await breaks(app.page, 'POST', api('recordings'));
  await submit.click();
  await expect(app.says(FAILED)).toBeVisible();
  expect(broken.hits()).toBe(1);
  await app.page.waitForTimeout(600); // a sheet that closes takes a moment to be gone
  await expect(app.page.locator('dialog[open]')).toHaveCount(1);
  await expect(sheet.getByLabel(words.record.name, { exact: true })).toHaveValue('Kitchen Radio Hour');
  expect(await list(app)).toEqual([]);
  await broken.mend();

  // Cancel leaves nothing.
  await sheet.getByRole('button', { name: words.common.cancel, exact: true }).click();
  await expect(app.page.locator('dialog[open]')).toHaveCount(0);
  expect(await list(app)).toEqual([]);

  await app.page.getByRole('button', { name: words.record.more, exact: true }).click();
  await app.page.getByRole('menuitem', { name: words.record.byTime }).click();
  await day();
  await sheet.getByLabel(words.record.from, { exact: true }).fill(clock(90));
  await sheet.getByLabel(words.record.to, { exact: true }).fill(clock(150));
  await sheet.getByLabel(words.record.name, { exact: true }).fill('Kitchen Radio Hour');
  await submit.click();
  await expect.poll(() => brief(app)).toEqual(['scheduled Kitchen Radio Hour']);
  const [rec] = await list(app);
  expect(rec!.channel).toBe(channel);
  expect(rec!.stop - rec!.start).toBe(3600);
  await expect(app.page.locator('dialog[open]')).toHaveCount(0);
});
