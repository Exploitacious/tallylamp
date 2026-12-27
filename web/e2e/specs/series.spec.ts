import { expect, test } from '../lib/test.ts';
import { beacon, behindLive, waitForPicture } from '../lib/picture.ts';
import { nightly } from '../lib/catalog.ts';

/** The day of the week an evening belongs to, as the form names it: it ends at five in the morning. */
const tonight = () => new Date(Date.now() - 5 * 3600_000).toLocaleDateString('en-US', { weekday: 'short' });
const clock = () => new Date().toTimeString().slice(0, 5);

test('a show that is away is recorded once the guide has it, and plays from where it begins', async ({
  app,
  panel,
}) => {
  test.setTimeout(420_000);
  const { page } = app;
  await app.nav('Library').click();
  await page
    .getByRole('navigation', { name: 'Library' })
    .getByRole('link', { name: /^Recordings/ })
    .click();

  // Half a minute of a person's time.
  await page.getByRole('button', { name: 'Record a series' }).first().click();
  await app.sheet.getByLabel('Show title', { exact: true }).fill('the porch light with ada park');
  await app.sheet.getByPlaceholder('Search channels').fill(nightly.name);
  await app.sheet.getByRole('button', { name: nightly.name, exact: true }).click();
  await app.sheet.getByRole('button', { name: tonight(), exact: true }).click();
  await app.sheet.getByLabel('Approximate start time', { exact: true }).fill(clock());
  await expect(app.sheet.getByLabel('Keywords in the listing')).toHaveValue('Ada Park');
  await app.sheet.getByRole('button', { name: /more options/i }).click();
  const after = app.sheet.getByRole('group', { name: 'End late' });
  while (!(await after.getByText('None', { exact: true }).isVisible())) await after.getByRole('button').first().click();
  await expect(
    app.sheet.getByText(/^The Porch Light, \w+days or any night with Ada Park, around .* on Marigold/),
  ).toBeVisible();
  await app.choose('Record series');

  await expect(page.getByRole('heading', { level: 1, name: 'The Porch Light' })).toBeVisible();
  await expect(app.says(/^No upcoming recordings\. The guide goes up to /)).toBeVisible();

  // The guide moves on.
  const start = Math.floor(Date.now() / 1000) + 90;
  const [row] = await panel.channelIds(nightly.rows);
  await panel.program(`live:${row}`, { title: 'The Porch Light', start, stop: start + 30, desc: 'Ada Park hosts.' });
  await app.api('POST', 'house/refresh');
  await expect(app.says(/^No upcoming recordings/)).toBeHidden({ timeout: 30_000 });
  await expect(page.getByRole('button', { name: /The Porch Light/ }).first()).toBeVisible();

  // It is recorded, with nobody there to do it.
  const play = app.button(/^Play/);
  await expect(play).toBeVisible({ timeout: 300_000 });
  await expect.poll(async () => (await panel.ours()).length).toBe(0);
  await play.click();
  await waitForPicture(page);
  // What is on the reel is dated up to 15 s back (internal/live), so this is the program's beginning, not the minute before it.
  const first = Date.now() / 1000 - behindLive(await beacon(page)) - start;
  expect(first).toBeGreaterThan(-3);
  expect(first).toBeLessThan(25);

  // The minute before it is still there.
  await app.wake();
  for (let i = 0; i < 4; i++) await app.key('j');
  await expect
    .poll(async () => Date.now() / 1000 - behindLive(await beacon(page)) - start, { timeout: 20_000 })
    .toBeLessThan(first - 15);
});
