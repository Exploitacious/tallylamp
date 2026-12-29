/** A provider that fails gets a sentence within a deadline, never a spinner that stays. */
import { expect, test } from '../lib/test.ts';
import { waitForPicture } from '../lib/picture.ts';
import { news } from '../lib/catalog.ts';
import type { FaultMode } from '../lib/panel.ts';

/** docs/LINE.md has the words; the tuning card fails by 25 s when nothing at all arrives (docs/DESIGN.md). */
const cases: { mode: FaultMode; says: RegExp }[] = [
  { mode: 'refuse', says: /provider connection is busy/i },
  { mode: 'stall', says: /can't reach the provider|is temporarily unavailable/i },
  { mode: 'error', says: /can't reach the provider|is temporarily unavailable/i },
  { mode: '404', says: /is temporarily unavailable/i },
];

for (const { mode, says } of cases) {
  test(`provider ${mode}: a sentence, not a spinner`, async ({ app, panel }) => {
    await panel.fail('*', mode);
    await app.enter(news.name);
    await expect(app.says(says)).toBeVisible({ timeout: 35_000 });
    const again = app.page.getByRole('button', { name: 'Try again' }).first();
    await expect(again).toBeVisible();
    // It does not hold on to the line while it says so.
    await expect.poll(async () => JSON.stringify(await panel.ours()), { timeout: 5_000 }).toBe('[]');

    // Once the provider recovers, trying again plays.
    await panel.fail('*', 'off');
    await again.click();
    await waitForPicture(app.page);
  });
}

test('a stream that breaks off is picked up again without a word', async ({ app, panel }) => {
  await app.watch(news.name);
  const [conn] = await panel.ours();
  await panel.release(conn!.id);
  await expect.poll(async () => (await panel.ours())[0]?.id, { timeout: 15_000 }).not.toBe(conn!.id);
  await waitForPicture(app.page);
  await expect(app.page.getByRole('alert')).toHaveCount(0);
});

test('a house that goes away is said, and it goes on when it is back', async ({ app }) => {
  await app.watch(news.name);
  await app.page.context().setOffline(true);
  await expect(app.says(/offline|can't reach/i)).toBeVisible({ timeout: 70_000 });
  await app.page.context().setOffline(false);
  await waitForPicture(app.page, 40_000);
});
