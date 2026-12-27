/** What can lose what a household saved, pressed as a person presses it: import, clear the history, start fresh. */
import { readFile, writeFile } from 'node:fs/promises';
import type { Page, TestInfo } from '@playwright/test';
import { expect, test } from '../lib/test.ts';
import { api, breaks, FAILED } from '../lib/house.ts';
import { channelKey, film, news } from '../lib/catalog.ts';
import type { App } from '../lib/app.ts';

// The failures here are made by the browser's routing, which a service worker would go round.
test.use({ serviceWorkers: 'block' });

const item = (page: Page, id: string) => page.locator(`[data-setting="${id}"]`);

const people = async (app: App) =>
  (await app.api<{ profiles: { name: string }[] }>('GET', 'boot')).profiles.map((p) => p.name).sort();
const favorites = async (app: App) =>
  (await app.api<{ favorites: { key: string }[] }>('GET', 'library')).favorites.map((c) => c.key);

/** Saves the file with the page's own link, and says where it went. */
async function exported(app: App, testInfo: TestInfo): Promise<string> {
  await app.page.goto(`${app.url}/settings/data`);
  const [download] = await Promise.all([
    app.page.waitForEvent('download'),
    item(app.page, 'export').getByRole('link').click(),
  ]);
  const file = testInfo.outputPath('house.json');
  await download.saveAs(file);
  return file;
}

/** Choose a file as a person does: the button opens the browser's own picker. */
async function choose(app: App, file: string) {
  const picker = app.page.waitForEvent('filechooser');
  await item(app.page, 'import').getByRole('button').click();
  await (await picker).setFiles(file);
}

test('an import replaces what is here only when it is said twice, and a server that fails changes nothing', async ({
  app,
}, testInfo) => {
  const fav = channelKey(news.name);
  await app.addPerson('Robin');
  await app.api('PUT', `favorites/${fav}`);
  const file = await exported(app, testInfo);
  const text = await readFile(file, 'utf8');
  expect(text).not.toContain('e2e-house-password');
  expect(text).not.toContain('e2e-admin-key');

  // Things change afterwards: the file is older than the house.
  await app.api('DELETE', `favorites/${fav}`);
  await app.addPerson('Ghost');
  await app.page.reload();

  const importing = item(app.page, 'import');
  await choose(app, file);
  await expect(importing).toContainText('Robin'); // it says who is in the file before it does anything
  // The second button leaves it as it is.
  await importing.getByRole('button').nth(1).click();
  await expect(importing.getByRole('button')).toHaveCount(1);
  await expect(importing).not.toContainText('Robin');
  expect(await people(app)).toEqual(['Ghost', 'Robin', 'Sam']);
  expect(await favorites(app)).toEqual([]);

  // The first one, while the server fails: said, and nothing changed. The file stays chosen.
  await choose(app, file);
  const broken = await breaks(app.page, 'POST', api('import'));
  await importing.getByRole('button').first().click();
  await expect(importing.getByRole('alert')).toContainText(FAILED);
  expect(broken.hits()).toBe(1);
  expect(await people(app)).toEqual(['Ghost', 'Robin', 'Sam']);
  expect(await favorites(app)).toEqual([]);
  await broken.mend();

  // And for real.
  await importing.getByRole('button').first().click();
  await expect.poll(() => people(app), { message: 'the people of the file' }).toEqual(['Robin', 'Sam']);
  // Whoever is at this screen is asked who they are, or stays Sam: either way the app goes on.
  await app.page.goto(`${app.url}/settings/data`);
  await expect(
    item(app.page, 'import')
      .or(app.page.getByRole('button', { name: 'Sam' }))
      .first(),
  ).toBeVisible();
  await app.signIn();
  expect(await favorites(app)).toEqual([fav]);
});

// Open: the recorder reads the recordings and series rules once, when it starts, and an import does not tell it. Until
// Tallylamp is restarted the list after "replace everything" is the old one (and by the code, internal/keep, a change to
// one of those would write its old row back over the file's). This test is expected to fail until the recorder reads
// again after an import; when it passes, Playwright says so, and the `test.fail` line goes.
test('an import brings back the recordings of the file, without a restart', async ({ app }, testInfo) => {
  test.fail();
  const now = Math.floor(Date.now() / 1000);
  const titles = async () =>
    (await app.api<{ card: { title: string } }[]>('GET', 'recordings')).map((r) => r.card.title);
  const add = (title: string, at: number) =>
    app.api<{ id: number }>('POST', 'recordings', { channel: channelKey(news.name), start: at, stop: at + 900, title });
  const first = await add('Kept Appointment', now + 7200);
  const file = await exported(app, testInfo);
  await app.api('DELETE', `recordings/${first.id}`);
  await add('Later Addition', now + 20_000);

  await choose(app, file);
  await item(app.page, 'import').getByRole('button').first().click();
  await expect.poll(async () => (await app.api<{ state: string }>('GET', 'boot')).state).not.toBe('signed-out');
  await app.signIn();
  expect(await titles()).toEqual(['Kept Appointment']);
});

test('a file that is not an export is refused, and nothing changes', async ({ app }, testInfo) => {
  await app.addPerson('Robin');
  await app.page.goto(`${app.url}/settings/data`);
  const importing = item(app.page, 'import');
  const write = async (name: string, body: string) => {
    const file = testInfo.outputPath(name);
    await writeFile(file, body);
    return file;
  };
  // Not one at all: refused here, before the server hears of it.
  let sent = 0;
  app.page.on('request', (r) => r.url().endsWith('/api/import') && sent++);
  for (const [name, body] of [
    ['notes.json', '{"hello": 1}'],
    ['torn.json', '{"format": 1, "tables": {"prof'],
  ] as const) {
    await choose(app, await write(name, body));
    await expect(importing.getByRole('alert')).toContainText(name);
    await expect(importing.getByRole('button')).toHaveCount(1); // there is nothing to confirm
  }
  expect(sent).toBe(0);
  // One that the server will not take: an export of this house with nobody in it but a child. Her row has every column a
  // real one has, so that the missing grown-up is the only thing wrong with the file.
  const real = JSON.parse(await readFile(await exported(app, testInfo), 'utf8')) as {
    format: number;
    tables: { profiles: Record<string, unknown>[] };
  };
  const kid = { ...real.tables.profiles[0]!, name: 'Kit', kind: 'kid' };
  await choose(app, await write('orphans.json', JSON.stringify({ format: real.format, tables: { profiles: [kid] } })));
  const [answer] = await Promise.all([
    app.page.waitForResponse((r) => r.url().endsWith('/api/import')),
    importing.getByRole('button').first().click(),
  ]);
  expect(answer.status()).toBe(422);
  expect(((await answer.json()) as { error: { code: string } }).error.code).toBe('not_an_export');
  await expect(importing.getByRole('alert')).not.toBeEmpty();
  expect(sent).toBe(1);
  expect(await people(app)).toEqual(['Robin', 'Sam']);
});

test('clearing the history asks first, and takes the history alone', async ({ app, panel }) => {
  test.setTimeout(150_000);
  const title = await film(panel);
  await app.watch(title);
  const history = async () => (await app.api<{ items: unknown[] }>('GET', 'history')).items.length;
  // History is what somebody watched for half a minute or more, so half a minute has to go by.
  await expect.poll(history, { timeout: 70_000, intervals: [2_000] }).toBe(1);
  await app.close();
  const fav = channelKey(news.name);
  await app.api('PUT', `favorites/${fav}`);
  const going = async () => (await app.api<{ continue: unknown[] }>('GET', 'library')).continue.length;
  expect(await history()).toBe(1);
  expect(await going()).toBe(1);

  await app.page.goto(`${app.url}/settings/data`);
  const clear = item(app.page, 'clear');
  await clear.getByRole('button').click();
  await expect(clear.getByRole('button')).toHaveCount(2);
  // The second keeps it.
  await clear.getByRole('button').nth(1).click();
  await expect(clear.getByRole('button')).toHaveCount(1);
  expect(await history()).toBe(1);

  // The first clears it; a server that fails leaves it, says so, and the question stays.
  await clear.getByRole('button').click();
  const broken = await breaks(app.page, 'DELETE', api('history'));
  await clear.getByRole('button').first().click();
  await expect(app.says(FAILED)).toBeVisible();
  expect(broken.hits()).toBe(1);
  expect(await history()).toBe(1);
  await broken.mend();

  await clear.getByRole('button').first().click();
  await expect.poll(history).toBe(0);
  await expect(clear.getByRole('button')).toHaveCount(1);
  // The place in the film and the favorite are not history.
  expect(await going()).toBe(1);
  expect(await favorites(app)).toEqual([fav]);
  await app.page.reload();
  expect(await history()).toBe(0);
});

test('starting fresh drops what this screen keeps and nothing the house does', async ({ app }) => {
  const fav = channelKey(news.name);
  await app.api('PUT', `favorites/${fav}`);
  await app.page.goto(`${app.url}/settings/data`);
  await expect(item(app.page, 'kept')).toBeVisible();
  // Something of a person, as the app keeps it, and something of the look of this screen.
  await app.page.evaluate(() => {
    localStorage.setItem('tl:zz:marker', '1');
    localStorage.setItem('tl-corner', '{"corner":"tl","wide":20}');
  });
  const kept = () =>
    app.page.evaluate(() => [localStorage.getItem('tl:zz:marker'), localStorage.getItem('tl-corner')] as const);
  await Promise.all([app.page.waitForEvent('load'), item(app.page, 'kept').getByRole('button').click()]);
  await expect(item(app.page, 'kept')).toBeVisible(); // loaded again, still signed in
  expect(await kept()).toEqual([null, '{"corner":"tl","wide":20}']);
  expect(await favorites(app)).toEqual([fav]);
  expect((await app.api<{ state: string }>('GET', 'boot')).state).toBe('ready');
});
