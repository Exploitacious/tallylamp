/** A second picture, watching privately, another app that plays it, and the settings for them. */
import { expect, test } from '../lib/test.ts';
import { waitForPicture } from '../lib/picture.ts';
import { film, news } from '../lib/catalog.ts';
import type { App } from '../lib/app.ts';

/** Where pictures of the pages go when somebody asks for them. */
const shots = process.env.E2E_SHOTS;

async function shot(app: App, name: string) {
  if (!shots) return;
  // The colors alone: a reload would end what plays.
  for (const theme of ['light', 'dark']) {
    await app.page.evaluate((t) => (document.documentElement.dataset.theme = t), theme);
    await app.page.mouse.move(400, 300);
    await app.page.mouse.move(420, 320, { steps: 3 });
    await app.page.waitForTimeout(600);
    await app.page.screenshot({ path: `${shots}/${name}-${theme}.png` });
  }
}

const keyOf = async (app: App, name: string) =>
  (await app.api<{ top: { key: string } }>('GET', `search?q=${encodeURIComponent(name)}`)).top.key;

/** A movie that has come into the house, so that it can stand beside anything. */
async function fetched(app: App, title: string): Promise<string> {
  const key = await keyOf(app, title);
  await app.api('POST', `titles/${key}/fetch`, {});
  await expect
    .poll(async () => (await app.api<{ inHouse: { key: string }[] }>('GET', 'library')).inHouse.map((c) => c.key), {
      timeout: 60_000,
    })
    .toContain(key);
  return key;
}

async function more(app: App, item: RegExp) {
  await app.wake();
  await app.page.getByRole('button', { name: 'More', exact: true }).click();
  await app.page.getByRole('menuitem', { name: item }).click();
}

const playing = (app: App) =>
  app.page.evaluate(
    () => [...document.querySelectorAll('video')].filter((v) => !v.paused && v.currentTime > 0.5).length,
  );

async function secondPicture(app: App, title: string, channel: string) {
  await app.page.goto(`${app.url}/watch/${encodeURIComponent(channel)}`);
  await waitForPicture(app.page);
  await more(app, /Second video/);
  const choice = app.sheet.getByRole('button', { name: new RegExp(title) });
  await expect(choice).toBeVisible();
  await shot(app, app.page.viewportSize()!.width < 600 ? 'picker-phone' : 'picker-desktop');
  await choice.click();
  const corner = app.page.getByRole('region', { name: /^Second video:/ });
  await expect(corner).toBeVisible();
  await expect.poll(() => playing(app), { timeout: 30_000 }).toBe(2);
  return corner;
}

test('a second picture stands beside the channel, and takes nothing from it', async ({ app, otherScreen, panel }) => {
  const title = await film(panel, 'mp4');
  await fetched(app, title);
  const channel = await keyOf(app, news.name);
  const corner = await secondPicture(app, title, channel);
  await shot(app, 'second-desktop');
  // It has a session of its own, and the line still has the one channel.
  expect(await panel.ours()).toHaveLength(1);
  await app.wake();
  await corner.getByRole('button', { name: 'Listen to this video' }).click();
  await expect
    .poll(() => app.page.evaluate(() => [...document.querySelectorAll('video')].filter((v) => !v.muted).length))
    .toBe(1);
  await app.page.waitForTimeout(7000); // both beat
  await expect(corner).toBeVisible();
  await corner.getByRole('button', { name: 'Close second video' }).click();
  await expect(corner).toBeHidden();
  await expect.poll(() => playing(app)).toBe(1);

  const phone = await otherScreen('Phone', 'phone');
  const small = await secondPicture(phone, title, channel);
  await shot(phone, 'second-phone');
  await phone.page.getByRole('button', { name: 'Minimize player' }).click(); // leaving the player takes it away
  await expect(small).toBeHidden();
});

test('the way back to the last channel does not stand on the second picture', async ({ app, panel }) => {
  const title = await film(panel, 'mp4');
  await fetched(app, title);
  const corner = await secondPicture(app, title, await keyOf(app, news.name));
  await app.wake();
  await corner.getByRole('button', { name: 'Move to another corner' }).click(); // from the upper right to the lower right
  await app.wake();
  await app.page.getByRole('button', { name: 'Channel up' }).click();
  const back = app.page.getByRole('button', { name: `Back to ${news.name}` });
  await expect(back).toBeVisible();
  await expect(corner).toBeVisible();
  // With the controls up the way back is raised over them, to where that corner is.
  await app.wake();
  await app.page.waitForTimeout(500);
  const [a, b] = [(await back.boundingBox())!, (await corner.boundingBox())!];
  const apart = a.x + a.width <= b.x || b.x + b.width <= a.x || a.y + a.height <= b.y || b.y + b.height <= a.y;
  expect(apart, `the way back ${JSON.stringify(a)} and the second picture ${JSON.stringify(b)}`).toBe(true);
});
test('watching privately says that something is on, not what', async ({ app, otherScreen }) => {
  const channel = await keyOf(app, news.name);
  await app.page.goto(`${app.url}/watch/${encodeURIComponent(channel)}`);
  await waitForPicture(app.page);
  await more(app, /Private viewing/);
  await expect(app.page.getByText('Private viewing', { exact: true })).toBeVisible();
  const tv = await otherScreen('Sofa', 'desktop');
  await expect.poll(async () => (await tv.api<{ say: string }>('GET', 'line')).say).toBe('Desk: something');
  await shot(app, 'private-desktop');
  await shot(tv, 'private-other');

  await app.page.goto(`${app.url}/settings/screen`);
  const off = app.page.getByRole('switch', { name: 'Private viewing' });
  await expect(off).toBeChecked();
  await shot(app, 'settings-screen');
  await off.click();
  await expect(off).not.toBeChecked();
  await app.page.goto(`${app.url}/settings/you`);
  await app.page.getByRole('button', { name: /Inactivity timer/ }).click();
  await app.page
    .getByRole('option', { name: 'After 15 minutes' })
    .or(app.page.getByRole('menuitem', { name: 'After 15 minutes' }))
    .or(app.page.getByRole('menuitemradio', { name: 'After 15 minutes' }))
    .first()
    .click();
  await expect.poll(async () => (await app.api<{ stillMinutes?: number }>('GET', 'prefs')).stillMinutes).toBe(15);
});

test('another app gets an address that plays without signing in', async ({ app, panel, playwright }) => {
  const channel = await keyOf(app, news.name);
  await app.page.goto(`${app.url}/watch/${encodeURIComponent(channel)}`);
  await waitForPicture(app.page);
  await more(app, /Open in another app/);
  const address = app.sheet.getByLabel('Stream URL');
  await expect(address).toHaveValue(new RegExp(`^${app.url}/m/`));
  await shot(app, 'outside-desktop');
  const stranger = await playwright.request.newContext(); // no cookie
  const list = await stranger.get(await address.inputValue());
  expect(list.status()).toBe(200);
  expect(await list.text()).toContain('#EXTM3U');
  await stranger.dispose();
  expect(await panel.ours()).toHaveLength(1);
});
