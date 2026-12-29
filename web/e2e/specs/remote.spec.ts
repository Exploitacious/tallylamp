/**
 * TV mode in the browser, with arrows, OK and Back alone: what the ring is on is never under the small picture, this device's
 * video can be gone back to and stopped while nothing uses the provider's connection, and "Remote buttons" says a remote's
 * keys first and can be read to its end.
 */
import { expect, test } from '../lib/test.ts';
import { waitForPicture } from '../lib/picture.ts';

test.use({ viewport: { width: 1920, height: 1080 }, serviceWorkers: 'block' });

test('the small picture keeps out of the ring’s way, and Activity stops what plays', async ({ app }) => {
  const page = app.page;
  await app.api('POST', 'titles/m%3Athe-tin-meridian-2019/fetch');
  await expect
    .poll(async () => (await app.api<{ inHouse: unknown[] }>('GET', 'library')).inHouse.length, { timeout: 60_000 })
    .toBe(1);
  await page.evaluate(() => localStorage.setItem('tl-look', JSON.stringify({ tv: true })));
  await page.goto(`${app.url}/watch/m%3Athe-tin-meridian-2019`);
  await waitForPicture(page);
  // Back, once or twice, out of the player: the first may only take its controls away.
  await expect(async () => {
    await page.keyboard.press('Escape');
    await expect(page).not.toHaveURL(/\/watch\//, { timeout: 1500 });
  }).toPass();
  await app.nav('Movies').evaluate((a: HTMLElement) => a.click());
  const corner = page.getByRole('region', { name: 'Mini player' });
  await expect(corner).toBeVisible();
  await expect(page.getByRole('main').locator('a[data-item]').first()).toBeVisible();

  /** How much of the tile or button the ring is on lies under the small picture. */
  const covered = () =>
    page.evaluate(() => {
      const on = document.activeElement!;
      const it = (on.closest('li') ?? on).getBoundingClientRect();
      const small = document.querySelector('section.corner')!.getBoundingClientRect();
      const x = Math.min(it.right, small.right) - Math.max(it.left, small.left);
      const y = Math.min(it.bottom, small.bottom) - Math.max(it.top, small.top);
      return Math.max(0, x) * Math.max(0, y);
    });
  const sides = new Set<number>();
  // Along the rows to their ends, where the picture stands, and down.
  for (const key of ['ArrowDown', ...Array<string>(6).fill('ArrowRight'), 'ArrowDown', 'ArrowDown']) {
    await page.keyboard.press(key);
    await expect.poll(covered, key).toBe(0);
    sides.add(Math.round((await corner.boundingBox())!.x));
  }
  expect(sides.size, 'it moved out of the way').toBeGreaterThan(1);

  await page.keyboard.press('h');
  const activity = page.getByRole('dialog', { name: 'Activity' });
  await expect(activity.getByText('Nothing is streaming')).toBeVisible();
  await expect(activity.getByRole('button', { name: 'Return to player' })).toBeFocused();
  await page.keyboard.press('ArrowRight');
  await expect(activity.getByRole('button', { name: 'Stop', exact: true })).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(corner).toHaveCount(0);
});

test('"Remote buttons" says a remote’s keys first, and arrows read it to its end', async ({ app }) => {
  const page = app.page;
  await page.evaluate(() => localStorage.setItem('tl-look', JSON.stringify({ tv: true })));
  await page.reload();
  await expect(page.getByRole('main')).toBeVisible();
  await page.keyboard.press('?');
  const help = page.getByRole('dialog', { name: 'Remote buttons' });
  await expect(help.getByRole('heading').nth(1)).toHaveText('Remote');
  // What the ring is on is the part that scrolls: all of its ring is inside the panel, not one line across it.
  const ring = () => page.evaluate(() => parseFloat(getComputedStyle(document.activeElement!).outlineOffset));
  await expect.poll(ring).toBeLessThan(0);
  await expect(help.locator('dt').first()).toHaveText('Arrows');
  const last = help.locator('dd').last();
  await expect(last).not.toBeInViewport();
  for (let i = 0; i < 8; i++) await page.keyboard.press('ArrowDown');
  await expect(last).toBeInViewport();
  await page.keyboard.press('Escape');
  await expect(help).toHaveCount(0);
});
