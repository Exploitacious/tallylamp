/**
 * The one server the house's channels come from. A login that does not work must never take the place of one that does, and
 * what the server is started with cannot be typed over.
 */
import { expect, test } from '../lib/test.ts';
import { api, bare, breaks, FAILED } from '../lib/house.ts';
import { waitForPicture } from '../lib/picture.ts';
import { news } from '../lib/catalog.ts';
import * as words from '../lib/words.ts';
import type { App } from '../lib/app.ts';

// The failures here are made by the browser's routing, which a service worker would go round.
test.use({ serviceWorkers: 'block' });

interface Source {
  url: string;
  username: string;
  hasTv?: boolean;
  hasAdmin?: boolean;
}
const source = async (app: App) => (await app.api<{ source: Source }>('GET', 'house')).source;
const field = (app: App, name: string | RegExp) => app.page.getByRole('main').getByLabel(name, { exact: true });
const buttons = (app: App) => {
  const save = app.page.locator('main form button[type="submit"]');
  const only = save.locator('xpath=following-sibling::button');
  return { save, test: only, result: save.locator('xpath=following-sibling::*[@role="status"]') };
};

test('what the server is started with is shown and cannot be typed over', async ({ app }) => {
  await app.page.goto(`${app.url}/settings/connection`);
  for (const name of [
    words.connection.address,
    words.connection.username,
    words.connection.password,
    words.connection.tvUsername,
    words.connection.tvPassword,
    words.connection.key,
  ])
    await expect(app.page.getByRole('main').getByLabel(name, { exact: typeof name === 'string' })).toBeDisabled();
  const { save, test: tryIt, result } = buttons(app);
  await expect(save).toBeDisabled();
  await expect(app.page.locator('[data-setting="source"] input[type="password"]')).toHaveValue('');
  await tryIt.click();
  await expect(result).toContainText(/\d/); // it says how many it found
});

bare(
  'a wrong login is said and not saved, and the channels go on coming from the one that works',
  async ({ house: app, panel }) => {
    await app.page.goto(`${app.url}/settings/connection`);
    const { save, test: tryIt, result } = buttons(app);
    const was = await source(app);
    expect(was).toMatchObject({ url: panel.url, username: 'demo' });
    await expect(save).toBeDisabled(); // nothing was changed

    await field(app, words.connection.username).fill('demo');
    await field(app, words.connection.password).fill('not the password');
    await tryIt.click();
    await expect(result).not.toBeEmpty();
    await expect(result).not.toContainText(/\d{2}/); // no counts
    // "Test and save" asks first, is refused, and goes no further.
    let saves = 0;
    app.page.on('request', (r) => r.method() === 'PUT' && r.url().endsWith('/api/house') && saves++);
    const refused = app.page.waitForResponse((r) => r.url().endsWith('/api/setup/test'));
    await save.click();
    expect((await refused).ok()).toBe(false);
    await expect(result).not.toContainText(/\d{2}/);
    await app.page.waitForTimeout(1_000);
    expect(saves).toBe(0);
    expect(await source(app)).toEqual(was);

    // The server itself failing, with the right password typed: still nothing saved.
    await field(app, words.connection.password).fill('demo');
    const testing = await breaks(app.page, 'POST', api('setup/test'));
    await save.click();
    await expect(result).toContainText(FAILED);
    expect(testing.hits()).toBe(1);
    await testing.mend();
    const saving = await breaks(app.page, 'PUT', api('house'));
    await field(app, words.connection.password).fill('demo'); // the last answer goes when somebody types
    await expect(result).toHaveCount(0);
    await save.click();
    await expect.poll(() => saving.hits()).toBe(1);
    await expect(app.says(FAILED)).toBeVisible();
    expect(await source(app)).toEqual(was);
    await saving.mend();

    // Somewhere that is no server at all.
    await field(app, words.connection.address).fill('http://127.0.0.1:9');
    await field(app, words.connection.password).fill('demo');
    await save.click();
    await expect(result).not.toBeEmpty();
    await app.page.waitForTimeout(1_000);
    expect(await source(app)).toEqual(was);
    await app.page.reload();
    await expect(field(app, words.connection.address)).toHaveValue(panel.url);
    await app.watch(news.name);
    await waitForPicture(app.page);
    await app.close();

    // A login that works takes its place, and the password is not sent back.
    await app.page.goto(`${app.url}/settings/connection`);
    await field(app, words.connection.username).fill('tv');
    await field(app, words.connection.password).fill('tv');
    await save.click();
    await expect.poll(async () => (await source(app)).username).toBe('tv');
    await app.page.reload();
    await expect(field(app, words.connection.username)).toHaveValue('tv');
    await expect(field(app, words.connection.password)).toHaveValue('');
  },
);
