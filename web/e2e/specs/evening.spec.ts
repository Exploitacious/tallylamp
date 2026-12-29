/**
 * What ends a picture, or moves it: the sleep timer, "still watching", the small player on a phone, and the sheet about who
 * has the line, also over somebody else's picture. Each is held to what the panel says is open at the provider.
 */
import type { CDPSession } from '@playwright/test';
import { expect, test } from '../lib/test.ts';
import { api, breaks, FAILED, withEnv } from '../lib/house.ts';
import { beacon, picture, waitForPicture } from '../lib/picture.ts';
import { channelKey, news, other } from '../lib/catalog.ts';
import * as words from '../lib/words.ts';
import type { App } from '../lib/app.ts';
import type { Panel } from '../lib/panel.ts';

// The failures here are made by the browser's routing, which a service worker would go round.
test.use({ serviceWorkers: 'block' });

const playing = async (app: App) => (await picture(app.page))?.paused === false;
const lineHeld = async (panel: Panel) => (await panel.ours()).length;

test('the sleep timer stops the picture and gives the line back; off, it does not', async ({ app, panel }) => {
  await app.page.clock.install(); // the timer is the browser's, so the browser's clock is moved
  await app.page.goto(app.url);
  await app.watch(news.name);
  const choose = async (what: string) => {
    await app.wake();
    await app.page.getByRole('button', { name: words.player.more, exact: true }).click();
    await app.page.getByRole('menuitem', { name: words.player.sleepTimer }).click();
    await app.page.getByRole('menuitemradio', { name: what, exact: true }).click();
  };
  await choose(words.player.minutes15);
  await choose(words.player.off);
  await app.page.clock.fastForward('16:00');
  await app.page.waitForTimeout(2_000);
  await waitForPicture(app.page);
  expect(await lineHeld(panel)).toBe(1);

  await choose(words.player.minutes15);
  await app.page.clock.fastForward('14:00');
  await waitForPicture(app.page);
  expect(await lineHeld(panel), 'a minute is left').toBe(1);
  await app.page.clock.fastForward('01:05');
  await expect.poll(() => playing(app), { timeout: 20_000 }).toBe(false);
  await expect.poll(() => lineHeld(panel), { timeout: 20_000 }).toBe(0);
});

test('when to be asked "still watching" is chosen per person and per screen, and is what each play says', async ({
  app,
}) => {
  const prefs = async () => (await app.api<{ stillHours: number }>('GET', 'prefs')).stillHours;
  await app.page.goto(`${app.url}/settings/you?at=still`);
  const person = app.page.locator('[data-setting="still"]').getByRole('button');
  const pick = async (from: ReturnType<typeof app.page.locator>, label: string) => {
    await from.click();
    await app.page.getByRole('menuitemradio', { name: label, exact: true }).click();
  };
  const was = await prefs();

  const broken = await breaks(app.page, 'PUT', api('prefs'));
  await pick(person, words.player.never);
  await expect(app.says(FAILED)).toBeVisible();
  await expect(person).not.toContainText(words.player.never); // back to what the server has
  expect(await prefs()).toBe(was);
  await broken.mend();

  await pick(person, words.player.hours2);
  await expect.poll(prefs).toBe(2);
  await pick(person, words.player.never);
  await expect.poll(prefs).toBe(0);
  await app.page.reload();
  await expect(person).toContainText(words.player.never);

  // The screen's own choice goes before the person's, and travels with what is played.
  await app.page.goto(`${app.url}/settings/screen?at=still-screen`);
  const screen = app.page.locator('[data-setting="still-screen"]').getByRole('button');
  const asked = async () => {
    const request = app.page.waitForRequest((r) => r.method() === 'POST' && r.url().endsWith('/api/play'));
    await app.watch(news.name);
    const body = (await request).postDataJSON() as { still?: number };
    await app.close();
    return body.still;
  };
  await pick(screen, words.player.hours2);
  await expect(screen).toContainText(words.player.hours2);
  await app.page.goto(app.url);
  expect(await asked()).toBe(2);
  await app.page.goto(`${app.url}/settings/screen?at=still-screen`);
  await pick(screen, words.player.asEach);
  await app.page.goto(app.url);
  expect(await asked()).toBeUndefined();
});

// A screen is asked after hours. The server has a knob for these tests that asks after seconds instead, whenever it
// would ask at all (TALLYLAMP_TEST_STILL_AFTER, internal/config).
const soon = withEnv({ TALLYLAMP_TEST_STILL_AFTER: '6s' });

soon(
  '"still watching" is not asked when the answer is never, and keeps the picture on when answered',
  async ({ app, panel }) => {
    const hours = (stillHours: number) => app.api('PUT', 'prefs', { languages: ['en'], stillHours });
    await hours(0); // never
    await app.watch(news.name);
    await app.page.waitForTimeout(12_000);
    await expect(app.question).toHaveCount(0);
    await app.close();

    await hours(2);
    await app.page.reload();
    await app.watch(news.name);
    await expect(app.question).toBeVisible({ timeout: 30_000 });
    await waitForPicture(app.page); // the question never stops the picture by itself
    await app.question.getByRole('button').first().click();
    await expect(app.question).toHaveCount(0);
    await app.page.waitForTimeout(3_000);
    await waitForPicture(app.page);
    expect(await lineHeld(panel)).toBe(1);
  },
);

/** A finger drawn across something on the screen, from the middle of it. */
async function swipe(touch: CDPSession, from: { x: number; y: number }, dx: number) {
  const at = (x: number) => [{ x, y: from.y }];
  await touch.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: at(from.x) });
  for (let i = 1; i <= 8; i++) {
    await touch.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: at(from.x + (dx * i) / 8) });
    await new Promise((done) => setTimeout(done, 60)); // slowly: a fast flick counts for more than its length
  }
  await touch.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
}

test('the small player on a phone: a little push stays, a swipe across stops it and frees the line', async ({
  app: _desk,
  otherScreen,
  panel,
}) => {
  const phone = await otherScreen('Pocket', 'phone');
  await phone.page.goto(`${phone.url}/watch/${channelKey(news.name)}`);
  await waitForPicture(phone.page, 30_000);
  await phone.page.goBack();
  await phone.page.goto(phone.url);
  await phone.page.getByRole('banner').waitFor();
  // Loaded again, the small picture is there again.
  const small = phone.page.getByRole('region', { name: words.frame.smallPlayer, exact: true });
  await expect(small).toBeVisible({ timeout: 30_000 });
  await expect.poll(() => lineHeld(panel)).toBe(1);
  const touch = await phone.page.context().newCDPSession(phone.page);
  const middle = async () => {
    const box = (await small.boundingBox())!;
    return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
  };

  await swipe(touch, await middle(), 60);
  await phone.page.waitForTimeout(1_500);
  await expect(small).toBeVisible();
  expect(await lineHeld(panel)).toBe(1);
  await expect(phone.page).not.toHaveURL(/\/watch\//); // nor was it taken for a press

  await swipe(touch, await middle(), 260);
  await expect(small).toHaveCount(0);
  await expect.poll(() => lineHeld(panel), { timeout: 20_000 }).toBe(0);

  // And its own button does the same.
  await phone.page.goto(`${phone.url}/watch/${channelKey(news.name)}`);
  await waitForPicture(phone.page, 30_000);
  await phone.page.goBack();
  await expect(small).toBeVisible();
  await small.getByRole('button', { name: words.frame.stop, exact: true }).click();
  await expect(small).toHaveCount(0);
  await expect.poll(() => lineHeld(panel), { timeout: 20_000 }).toBe(0);
});

test("the sheet about the line stops somebody else's picture, after asking, and says when it cannot", async ({
  app,
  otherScreen,
  panel,
}) => {
  const sofa = await otherScreen('Sofa');
  await sofa.watch(news.name);
  await app.page.getByRole('button', { name: words.house.lamp }).click();
  const sheet = app.page.getByRole('dialog', { name: words.house.sheet, exact: true });
  const stop = sheet.getByRole('button', { name: words.house.stopIt, exact: true });
  await stop.click();
  // Two ways now, where the one button was: the first stops it, the second leaves it on.
  const ways = sheet.locator('section').first().getByRole('button');
  await ways.last().click();
  await expect(stop).toBeVisible();
  await waitForPicture(sofa.page);
  expect(await lineHeld(panel)).toBe(1);

  await stop.click();
  const broken = await breaks(app.page, 'POST', api('line/stop'));
  await ways.nth(-2).click();
  await expect(app.says(FAILED)).toBeVisible();
  await waitForPicture(sofa.page);
  await broken.mend();

  await stop.click();
  await ways.nth(-2).click();
  await expect.poll(() => lineHeld(panel), { timeout: 20_000 }).toBe(0);
  await expect.poll(() => playing(sofa), { timeout: 20_000 }).toBe(false);
});

test("from the sheet, somebody else's picture is brought here, moved there and stopped", async ({
  app,
  otherScreen,
  panel,
}) => {
  const sofa = await otherScreen('Sofa');
  await sofa.watch(news.name);
  const sheet = app.page.getByRole('dialog', { name: words.house.sheet, exact: true });
  const open = async () => {
    await app.page.getByRole('button', { name: words.house.lamp }).click();
    await expect(sheet).toBeVisible();
  };
  const onScreen = async (on: App) => (await beacon(on.page)).id;
  const ids = async (rows: RegExp) => (await panel.channelIds(rows)).map((i) => i % 4096);

  // Play here: the same channel, over the same one connection.
  await open();
  await sheet.getByRole('button', { name: words.house.playHere, exact: true }).click();
  await waitForPicture(app.page);
  expect(await ids(news.rows)).toContain(await onScreen(app));
  expect(await lineHeld(panel)).toBe(1);
  await app.close();
  await waitForPicture(sofa.page);

  // Something else here, then sent there.
  await sofa.page.goto(sofa.url);
  await waitForPicture(sofa.page); // it goes on in the small player, and stopped before that it would take the line again
  await app.api('POST', 'line/stop', {});
  await app.watch(other.name);
  await app.page.keyboard.press('Escape');
  await open();
  await sheet.getByRole('button', { name: words.house.control('Sofa'), exact: true }).click();
  await app.page.getByRole('menuitem', { name: words.house.move }).click();
  await waitForPicture(sofa.page, 30_000);
  await expect.poll(async () => (await ids(other.rows)).includes(await onScreen(sofa))).toBe(true);
  expect(await lineHeld(panel)).toBe(1);

  // And stopped there from here.
  await app.page.keyboard.press('Escape');
  await app.small.hover();
  await app.small.getByRole('button', { name: words.frame.stop, exact: true }).click();
  await waitForPicture(sofa.page);
  await open();
  await sheet.getByRole('button', { name: words.house.control('Sofa'), exact: true }).click();
  await app.page.getByRole('menuitem', { name: words.house.stop, exact: true }).click();
  await expect.poll(() => playing(sofa), { timeout: 20_000 }).toBe(false);
  await expect.poll(() => lineHeld(panel), { timeout: 20_000 }).toBe(0);
});
