/**
 * A reload right after a choice: the page that opens asks who is here before the save that was on its way has landed, and
 * still shows what was chosen. The server has it in the end.
 */
import { expect, test } from '../lib/test.ts';

// The save is held back, which a service worker would take out of sight.
test.use({ serviceWorkers: 'block' });

test('a choice still on its way when the page is loaded again is there afterwards, and is saved', async ({ app }) => {
  const { page } = app;
  const size = async () => (await app.api<{ subtitleSize: number }>('GET', 'prefs')).subtitleSize;
  const before = await size();
  await app.visit('settings/you');
  const stepper = page.locator('[data-setting="subtitle-size"]');
  await expect(stepper).toContainText(`${before}%`);
  // The save is still on its way when the page is loaded again, and the next page asks who is here before it has landed:
  // that answer says what was there before. A save that leaves with a page can't be held back from here, so the answer is
  // made to be that old.
  let reloading = false;
  let held = true;
  await page.route(/\/api\/prefs$/, async (route) => {
    if (route.request().method() !== 'PUT' || !held) await route.continue();
  });
  await page.route(/\/api\/boot\b/, async (route) => {
    if (!reloading) return route.continue();
    reloading = false;
    held = false;
    const response = await route.fetch();
    const boot = (await response.json()) as { prefs: { subtitleSize: number } };
    boot.prefs.subtitleSize = before;
    await route.fulfill({ response, json: boot });
  });
  await stepper.getByRole('button').last().click();
  await stepper.getByRole('button').last().click();
  await expect(stepper).toContainText(`${before + 50}%`);
  reloading = true;
  await page.reload();
  await expect(stepper).toContainText(`${before + 50}%`);
  await expect.poll(size).toBe(before + 50);
  await expect(stepper).toContainText(`${before + 50}%`);
});
