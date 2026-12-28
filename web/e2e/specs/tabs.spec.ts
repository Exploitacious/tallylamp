/**
 * Two tabs of one browser. The server takes them for one device and tells a device nothing of its own writes, so the tabs
 * have to keep each other right: what was marked, who is here, what plays.
 */
import { expect, test } from '../lib/test.ts';
import { channelKey, news, other } from '../lib/catalog.ts';
import { waitForPicture } from '../lib/picture.ts';

test('a star and a switch of profile in one tab reach the other', async ({ app }) => {
  const { page } = app;
  await app.addPerson('Ada');
  const channel = `${app.url}/channel/${encodeURIComponent(channelKey(other.name))}`;
  await page.goto(channel);
  const second = await page.context().newPage();
  await second.goto(channel);
  // What the other tab listens with comes once it has settled.
  await second.waitForLoadState('networkidle').catch(() => undefined);

  await second.getByRole('button', { name: 'Add to favorites' }).click();
  await expect(page.getByRole('button', { name: 'Remove from favorites' })).toBeVisible();
  await page.getByRole('button', { name: 'Remove from favorites' }).click();
  await expect(second.getByRole('button', { name: 'Add to favorites' })).toBeVisible();

  await second.getByRole('button', { name: 'Add to favorites' }).click();
  await expect(second.getByRole('button', { name: 'Undo' })).toBeVisible();
  await page.getByRole('button', { name: /^Sam: profiles/ }).click();
  await app.sheet.getByRole('button', { name: /Ada/ }).click();
  await expect(page.getByRole('button', { name: /^Ada: profiles/ })).toBeVisible();
  await expect(second.getByRole('button', { name: /^Ada: profiles/ })).toBeVisible();
  await expect(second.getByRole('button', { name: 'Undo' })).toHaveCount(0);
  await expect(second.getByRole('button', { name: 'Add to favorites' })).toBeVisible();
});

test('playing in a second tab tells the first where it went, and offers it back', async ({ app }) => {
  const { page } = app;
  await page.goto(`${app.url}/watch/${encodeURIComponent(channelKey(other.name))}`);
  await waitForPicture(page, 30_000);
  const second = await page.context().newPage();
  await second.goto(`${app.url}/watch/${encodeURIComponent(channelKey(news.name))}`);
  await waitForPicture(second, 30_000);

  await expect(page.getByText(`This device switched to ${news.name} in another tab.`)).toBeVisible();
  await page.getByRole('button', { name: 'Resume' }).click();
  await waitForPicture(page, 30_000);
  await expect(second.getByText(`This device switched to ${other.name} in another tab.`)).toBeVisible();
});
