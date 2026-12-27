import { expect, test, timed } from '../lib/test.ts';
import { beacon, behindLive, waitForPicture } from '../lib/picture.ts';
import { news } from '../lib/catalog.ts';

test('search and play a channel', async ({ app, panel }, info) => {
  const ids = await panel.channelIds(news.rows);
  const picture = await timed(info, 'search, Enter, picture', async () => app.watch(news.name));
  expect(picture.height).toBeGreaterThan(0);

  const live = await beacon(app.page);
  expect(live.kind).toBe('live');
  expect(ids.map((id) => id % 4096)).toContain(live.id);
  expect(behindLive(live), 'a tune starts near the live edge').toBeLessThan(20);
  await app.wake();
  await expect(app.page.getByRole('button', { name: 'Live', exact: true })).toBeVisible();
  expect(await panel.ours()).toHaveLength(1);
});

test('a misspelled name still finds it', async ({ app }) => {
  await app.search('meridain news');
  await expect(app.best(news.name)).toBeVisible();
});

test('favorite a channel and find it again', async ({ app }) => {
  await app.watch(news.name);
  await app.key('b'); // docs/DESIGN.md: B favorite
  await expect(app.says(`Added ${news.name} to Favorites`)).toBeVisible();
  await app.close();

  await app.nav('Home').click();
  const row = app.page.getByRole('region', { name: 'Channels you watch' });
  await expect(row.getByText(news.name).first()).toBeVisible();

  await app.nav('Guide').click();
  await app.page
    .getByRole('navigation', { name: 'Channels' })
    .getByRole('button', { name: /favorites/i })
    .click();
  await expect(app.page.getByRole('main').getByText(news.name).first()).toBeVisible();

  await app.page.reload();
  await app.nav('Library').click();
  await expect(app.page.getByRole('main').getByText(news.name).first()).toBeVisible();
  // And from there it plays with one press.
  await app.page
    .getByRole('main')
    .getByRole('link', { name: new RegExp(news.name) })
    .first()
    .click();
  await waitForPicture(app.page);
});

test('up and down change the channel, and back again', async ({ app, panel }) => {
  await app.watch(news.name);
  const first = (await beacon(app.page)).id;
  await app.key('ArrowUp');
  await expect.poll(async () => (await beacon(app.page)).id, { timeout: 20_000 }).not.toBe(first);
  await waitForPicture(app.page);
  await app.key('z'); // the channel before this one
  await expect.poll(async () => (await beacon(app.page)).id, { timeout: 20_000 }).toBe(first);
  expect(await panel.ours()).toHaveLength(1);
});

test('reload while playing goes on where it was', async ({ app, panel }) => {
  await app.watch(news.name);
  const id = (await beacon(app.page)).id;
  await app.page.reload();
  await waitForPicture(app.page);
  const live = await beacon(app.page);
  expect(live.id).toBe(id);
  expect(behindLive(live)).toBeLessThan(20);
  expect(await panel.ours()).toHaveLength(1);
});
