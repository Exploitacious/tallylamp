import type { Page } from '@playwright/test';
import path from 'node:path';
import { expect, test } from '../lib/test.ts';
import { beacon, waitForPicture } from '../lib/picture.ts';
import { film, literal, nightly } from '../lib/catalog.ts';
import { frame } from '../lib/words.ts';
import type { App } from '../lib/app.ts';

/** Pictures of the pages, when somebody asks for them by naming a folder (E2E_SHOTS), as in second.spec.ts. */
async function shot(page: Page, name: string, how: { fullPage?: boolean } = {}) {
  if (process.env.E2E_SHOTS) await page.screenshot({ path: path.join(process.env.E2E_SHOTS, `${name}.png`), ...how });
}

interface Window {
  channels: { key: string; name: string; catchup?: number }[];
  rows: { t: string; s: number; e: number }[][];
}

/** A channel that keeps the past, with something it showed earlier today and something that is still to come. */
async function aChannel(app: App) {
  const now = Math.floor(Date.now() / 1000);
  const from = Math.floor((now - 4 * 3600) / 1800) * 1800;
  const w = await app.api<Window>('GET', `guide?scope=mine&limit=100&hours=8&from=${from}`);
  for (const [n, c] of w.channels.entries()) {
    const past = w.rows[n]!.find((p) => p.e < now - 3600 && p.s >= from);
    const ahead = w.rows[n]!.find((p) => p.s > now + 900);
    if ((c.catchup ?? 0) > 0 && past && ahead && past.t !== ahead.t) return { key: c.key, name: c.name, past, ahead };
  }
  throw new Error('no channel with catch-up, a past program and one to come');
}

const tab = (app: App, name: RegExp) =>
  app.page.getByRole('navigation', { name: 'Library' }).getByRole('link', { name }).first();

test('a program is saved for later, played from the list, taken off and brought back', async ({ app, panel }) => {
  const { page } = app;
  const c = await aChannel(app);

  // One that is to come, from its sheet on the channel's page.
  await page.goto(`${app.url}/channel/${encodeURIComponent(c.key)}?at=${c.ahead.s}`);
  await page
    .getByRole('region', { name: 'Schedule' })
    .locator(`[data-s="${c.ahead.s}"]`)
    .getByRole('button')
    .first()
    .click();
  await app.sheet.getByRole('button', { name: 'Add to watchlist' }).click();
  await expect(app.sheet.getByRole('button', { name: 'Remove from watchlist' })).toBeVisible();
  await page.keyboard.press('Escape');

  // One that has been on, found by the search: in its own group, or as the best answer when it was on only once.
  await page.goto(`${app.url}/search?q=${encodeURIComponent(c.past.t)}`);
  const best = page.getByRole('region', { name: frame.bestAnswer });
  await expect(best).toBeVisible({ timeout: 30_000 });
  const earlier = page.getByRole('region', { name: /^Earlier/ }).locator('.row');
  const found = (await earlier.count()) ? earlier.first() : best;
  await found.hover();
  await found.getByRole('button', { name: 'Add to watchlist' }).click();
  await expect(found.getByRole('button', { name: 'Remove from watchlist' })).toBeVisible();

  await app.nav('Library').click();
  await tab(app, /^Watchlist/).click();
  const programs = page.getByRole('region', { name: 'Programs' });
  await expect(programs).toContainText(c.ahead.t);
  await expect(programs).toContainText(/\. On (at )?/);
  await expect(programs).toContainText(/Available until /);
  await shot(page, 'watchlist', { fullPage: true });

  // What has been on plays from the archive.
  await programs
    .getByRole('link')
    .filter({ hasText: /Available until/ })
    .first()
    .click();
  await waitForPicture(page, 30_000);
  expect((await beacon(page)).kind).toBe('archive');
  expect(await panel.ours()).toHaveLength(1);
  await page.goBack();

  // Emptying the programs, and having them back.
  await page.getByRole('button', { name: 'Clear watchlist', exact: true }).click();
  await page.getByRole('menuitem', { name: '2 programs' }).click();
  await expect(programs).toBeHidden();
  await page.getByRole('button', { name: 'Undo' }).last().click();
  await expect(programs).toContainText(c.ahead.t);
});

test('a program that is the best answer is saved for later there, and from its menu on a TV', async ({ app }) => {
  const { page } = app;
  const c = await aChannel(app);
  // At some hours a program that has been on is the best answer, at others it is one of a group: here it is the best.
  await page.route(/\/api\/search\?/, async (route) => {
    const res = await route.fetch();
    const body = (await res.json()) as { top?: { kind: string }; groups: { id: string; cards: { kind: string }[] }[] };
    const past = body.groups.find((g) => g.id === 'past')?.cards[0];
    if (past) {
      body.top = past;
      body.groups = body.groups.filter((g) => g.id !== 'past');
    }
    await route.fulfill({ response: res, json: body });
  });
  await page.goto(`${app.url}/search?q=${encodeURIComponent(c.past.t)}`);
  const best = page.getByRole('region', { name: frame.bestAnswer });
  await best.getByRole('button', { name: 'Add to watchlist' }).click();
  await expect(best.getByRole('button', { name: 'Remove from watchlist' })).toBeVisible();
  // Undo is told to the button too.
  await page.getByRole('button', { name: 'Undo' }).last().click();
  await expect(best.getByRole('button', { name: 'Add to watchlist' })).toBeVisible();

  // On a TV the rows have no buttons of their own, so the menu has to offer it.
  await page.unrouteAll({ behavior: 'wait' });
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.addInitScript(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  await page.goto(`${app.url}/search?q=${encodeURIComponent(c.ahead.t)}`);
  const row = page.locator('#results a[data-item][href*="?at="]').first();
  await expect(row).toBeVisible();
  await row.focus();
  await page.keyboard.press('Shift+F10');
  await page.getByRole('menuitem', { name: 'Add to watchlist' }).click();
  await expect(page.getByText(/^Added .* to your watchlist\.$/)).toBeVisible();
});

test('the history leaves out what can no longer be played', async ({ app, panel }) => {
  test.setTimeout(300_000);
  const { page } = app;
  // A movie, which stays in the lists, and a recording that is deleted after it was watched.
  const title = await film(panel);
  await app.watch(title);
  await page.waitForTimeout(33_000); // shorter visits are not history
  await app.close();
  const news = await app.api<{ top: { key: string } }>('GET', `search?q=${encodeURIComponent(nightly.name)}`);
  const rec = await app.api<{ id: number }>('POST', 'recordings', {
    channel: news.top.key,
    start: 0,
    stop: 0,
    title: 'Porch Hour',
  });
  const state = async () =>
    (await app.api<{ id: number; since?: number }[]>('GET', 'recordings')).find((r) => r.id === rec.id);
  await expect.poll(async () => (await state())?.since ?? 0, { timeout: 60_000 }).toBeGreaterThan(0);
  await page.waitForTimeout(40_000);
  await app.api('POST', `recordings/${rec.id}/stop`);
  await page.goto(`${app.url}/library/recordings`);
  await page
    .getByRole('link', { name: /Porch Hour/ })
    .first()
    .click();
  await waitForPicture(page);
  await page.waitForTimeout(34_000);
  await app.close();

  await page.goto(app.url);
  await app.nav('Library').click();
  await tab(app, /^History/).click();
  const days = page.locator('.days');
  await expect(days).toContainText('Porch Hour');
  await expect(days).toContainText(literal(title));
  await app.api('DELETE', `recordings/${rec.id}`);
  const saved = page.waitForResponse((r) => r.url().endsWith('/api/prefs') && r.request().method() === 'PUT');
  await page.getByRole('switch', { name: /Show playable items only/ }).click();
  await expect(days).not.toContainText('Porch Hour');
  await saved;
  await expect(days).toContainText(literal(title));
  await shot(page, 'history', { fullPage: true });
  // The person's choice: it holds after a reload.
  await page.reload();
  await expect(page.getByRole('switch', { name: /Show playable items only/ })).toBeChecked();
  await expect(days).not.toContainText('Porch Hour');
});

test('on a phone the history still offers to watch a program again', async ({ app }) => {
  test.setTimeout(300_000);
  const { page } = app;
  const c = await aChannel(app);
  await page.goto(`${app.url}/watch/${encodeURIComponent(c.key)}`);
  await waitForPicture(page, 30_000);
  await page.waitForTimeout(125_000); // a channel is history after two minutes: less is surfing
  await app.close();
  await page.setViewportSize({ width: 390, height: 844 });
  const touch = await page.context().newCDPSession(page);
  await touch.send('Emulation.setDeviceMetricsOverride', {
    width: 390,
    height: 844,
    deviceScaleFactor: 1,
    mobile: true,
  });
  await touch.send('Emulation.setTouchEmulationEnabled', { enabled: true });
  await page.goto(`${app.url}/library/history`);
  expect(await page.evaluate(() => matchMedia('(hover: none)').matches), 'a screen that nothing hovers over').toBe(
    true,
  );
  const days = page.locator('.days');
  await expect(days.getByRole('button', { name: 'Watch again' }).first()).toBeVisible({ timeout: 30_000 });
  await expect(days.locator('.tools').first()).toHaveCSS('opacity', '1'); // a transparent button counts as visible
  await shot(page, 'history-phone', { fullPage: true });
});

test('a remote alone sets the time of a weekly schedule', async ({ app }) => {
  const { page } = app;
  await page.setViewportSize({ width: 960, height: 540 });
  await page.addInitScript(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  await page.goto(`${app.url}/library/recordings`);
  await page.getByRole('button', { name: 'Set a weekly schedule' }).first().press('Enter');
  await app.sheet.getByPlaceholder('Search channels').fill(nightly.name);
  await app.sheet.getByRole('button', { name: nightly.name, exact: true }).press('Enter');

  // Down to the hour, and OK: from here on nothing but what a remote has.
  const here = () => page.evaluate(() => document.activeElement?.getAttribute('aria-label') ?? '');
  for (let i = 0; i < 30 && !(await here()).endsWith('Start time, hour'); i++) await app.key('ArrowDown');
  if ((await here()).startsWith('Less')) await app.key('ArrowRight');
  await expect(app.sheet.getByRole('button', { name: 'More: Start time, hour' })).toBeFocused();
  await app.key('Enter'); // from nothing to the hour it is
  await app.key('Enter'); // and one on
  const hour = (new Date().getHours() + 1) % 24;
  await expect(app.sheet.getByRole('button', { name: 'More: Start time, hour' })).toBeFocused();
  await expect(app.sheet.getByText(/every day from .* on Marigold/i)).toBeVisible();
  await shot(page, 'by-the-clock-tv');
  await app.sheet.getByRole('button', { name: 'Save schedule' }).press('Enter');
  await expect
    .poll(async () => (await app.api<{ rule: { at?: string } }[]>('GET', 'series'))[0]?.rule.at)
    .toBe(`${String(hour === 0 ? 23 : hour).padStart(2, '0')}:00`);
});

test('a time is recorded every day, and a single recording is given days', async ({ app }) => {
  const { page } = app;
  await app.nav('Library').click();
  await tab(app, /^Recordings/).click();
  await page.getByRole('button', { name: 'Set a weekly schedule' }).first().click();
  // It repeats, and says so before anything is entered: by day of the week, not by date.
  await expect(app.sheet.getByRole('heading', { name: 'Set a weekly schedule' })).toBeVisible();
  await expect(app.sheet.getByRole('radio', { name: 'By day and time' })).toHaveAttribute('aria-checked', 'true');
  await expect(app.sheet.getByText('Record at the same time every week on the days you choose.')).toBeVisible();
  await app.sheet.getByPlaceholder('Search channels').fill(nightly.name);
  await app.sheet.getByRole('button', { name: nightly.name, exact: true }).click();
  const soon = new Date(Date.now() + 2 * 3600_000).toTimeString().slice(0, 5);
  await app.sheet.getByLabel('Start time', { exact: true }).fill(soon);
  await expect(app.sheet.getByText(/every day from .* to .* on Marigold/i)).toBeVisible();
  await shot(page, 'by-the-clock-form');
  await app.choose('Save schedule');
  // Without a name it is called after its channel, and the page says its hour with it.
  await expect(page.getByRole('heading', { level: 1, name: new RegExp(`^${nightly.name} at \\d`) })).toBeVisible();
  await expect(page.getByText(/from .* to .* on Marigold/).first()).toBeVisible();
  await shot(page, 'by-the-clock', { fullPage: true });

  // A recording of its own: given some days, the list says when it goes.
  const news = await app.api<{ top: { key: string } }>('GET', `search?q=${encodeURIComponent(nightly.name)}`);
  const rec = await app.api<{ id: number; channel: string }>('POST', 'recordings', {
    channel: news.top.key,
    start: 0,
    stop: 0,
    title: 'Porch Hour',
  });
  await expect
    .poll(
      async () =>
        (await app.api<{ id: number; since?: number }[]>('GET', 'recordings')).find((r) => r.id === rec.id)?.since ?? 0,
      {
        timeout: 60_000,
      },
    )
    .toBeGreaterThan(0);
  await page.waitForTimeout(6_000);
  await app.api('POST', `recordings/${rec.id}/stop`);
  await page.goto(`${app.url}/library/recordings`);
  await page
    .getByRole('button', { name: /^More for / })
    .last()
    .click();
  await page.getByRole('menuitem', { name: /Auto-delete/ }).click();
  await page
    .getByRole('menuitemcheckbox', { name: 'After 7 days' })
    .or(page.getByRole('menuitem', { name: 'After 7 days' }))
    .or(page.getByRole('menuitemradio', { name: 'After 7 days' }))
    .first()
    .click();
  await expect(page.getByText(/deletes on /i).first()).toBeVisible();
  await shot(page, 'recordings', { fullPage: true });
});

test('a screen leaves its log, the connections are said, and the search lists all of a kind', async ({ app }) => {
  const { page } = app;
  const boot = await app.api<{ screen: { id: string } }>('GET', 'boot');
  await app.api('POST', `screens/${boot.screen.id}/logs`, {
    about: 'The picture stopped',
    text: '12:00:01 player: GET http://provider.example:8080/live/someone/secret/1.ts\n12:00:02 player: stopped',
  });
  await page.goto(`${app.url}/settings/screens`);
  await expect(page.getByText('Desk: The picture stopped')).toBeVisible();
  await shot(page, 'logs', { fullPage: true });
  await page.getByRole('button', { name: 'View log', exact: true }).click();
  await expect(app.sheet).toContainText('player: stopped');
  await expect(app.sheet).not.toContainText('provider.example');
  await shot(page, 'log-read');
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: 'Delete the log from Desk' }).click();
  await expect(page.getByText('Desk: The picture stopped')).toBeHidden();

  await page.goto(`${app.url}/settings/connection`);
  await expect(page.getByText('The provider allows 1 connection at once.')).toBeVisible({ timeout: 30_000 });

  // A word that more answer than a shelf holds.
  let found: { q: string; id: string; total: number } | undefined;
  for (const q of 'abcdefghijklmnopqrstuvwxyz') {
    const r = await app.api<{ groups: { id: string; total: number }[] }>('GET', `search?q=${q}`);
    const g = r.groups.find((g) => (g.id === 'channels' || g.id === 'films') && g.total > 13);
    if (g) {
      found = { q, id: g.id, total: g.total };
      break;
    }
  }
  expect(found, 'a word with more answers than a shelf holds').toBeDefined();
  await page.goto(`${app.url}/search?q=${found!.q}`);
  const what = found!.id === 'films' ? 'movies' : 'channels';
  const shelf = page.getByRole('region', { name: found!.id === 'films' ? /^Movies/ : /^Channels/ }).first();
  await shelf.getByRole('button', { name: new RegExp(`^All [\\d,]+ ${what}$`) }).click();
  await expect.poll(async () => shelf.locator('.row').count()).toBeGreaterThan(13);
  await shot(page, 'search-all');
});

test('Undo on a channel list puts back the channels its press took off, and nothing else', async ({ app }) => {
  const { page } = app;
  const { channels } = await app.api<Window>('GET', 'guide?scope=mine&limit=4');
  const [one, two, three] = channels as [Window['channels'][0], Window['channels'][0], Window['channels'][0]];
  const list = await app.api<{ id: string }>('POST', 'lists', { name: 'Nightly', keys: [one.key, two.key] });
  const now = async () =>
    (await app.api<{ id: string; name: string; keys: string[] }[]>('GET', 'lists')).find((l) => l.id === list.id)!;
  await page.goto(`${app.url}/library/favorites?list=${encodeURIComponent(list.id)}`);
  const takeOff = async (name: string) => {
    await page.getByRole('main').getByRole('link').filter({ hasText: name }).first().click({ button: 'right' });
    await page.getByRole('menuitem', { name: /^Remove from / }).click();
  };
  const undo = page.getByRole('button', { name: 'Undo' });

  // Two presses: each has its own Undo, and both are good.
  await takeOff(one.name);
  await expect(undo).toHaveCount(1);
  await takeOff(two.name);
  await expect(undo).toHaveCount(2);
  await undo.first().click();
  await expect.poll(async () => (await now()).keys).toEqual([one.key]);
  await undo.click();
  await expect.poll(async () => (await now()).keys).toEqual([one.key, two.key]);

  // Another device renames the list and adds a channel before the press is taken back.
  await takeOff(one.name);
  await expect(undo).toHaveCount(1);
  await app.api('PUT', `lists/${list.id}`, { name: 'Weekend', keys: [two.key, three.key] });
  await undo.click();
  await expect.poll(async () => (await now()).keys).toEqual([one.key, two.key, three.key]);
  expect((await now()).name).toBe('Weekend');
});

test('a new order of a channel list keeps what another screen put on it, and leaves off what it took off', async ({
  app,
}) => {
  const { page } = app;
  const { channels } = await app.api<Window>('GET', 'guide?scope=mine&limit=4');
  const [one, two, three] = channels as [Window['channels'][0], Window['channels'][0], Window['channels'][0]];
  const list = await app.api<{ id: string }>('POST', 'lists', { name: 'Kitchen', keys: [one.key, two.key] });
  const keys = async () =>
    (await app.api<{ id: string; keys: string[] }[]>('GET', 'lists')).find((l) => l.id === list.id)!.keys;
  await page.goto(`${app.url}/library/favorites?list=${encodeURIComponent(list.id)}`);
  const channel = (name: string) => page.getByRole('main').getByRole('link').filter({ hasText: name }).first();
  const move = async (name: string, how: string) => {
    await channel(name).click({ button: 'right' });
    await page.getByRole('menuitem', { name: how, exact: true }).click();
  };
  await expect(channel(two.name)).toBeVisible();
  // From here on the page shows what it has read, the list and its cards: a slow connection.
  await page.route(/\/api\/(library$|guide\?.*scope=list)/, () => undefined);

  await app.api('PUT', `lists/${list.id}`, { name: 'Kitchen', keys: [one.key, two.key, three.key] });
  await move(two.name, 'Move up');
  await expect.poll(keys).toEqual([two.key, one.key, three.key]);

  await app.api('PUT', `lists/${list.id}`, { name: 'Kitchen', keys: [two.key, three.key] });
  const saved = page.waitForResponse((r) => r.url().includes('/api/lists/') && r.request().method() === 'PUT');
  await move(one.name, 'Move up');
  await saved;
  expect(await keys()).toEqual([two.key, three.key]);
  await page.unrouteAll({ behavior: 'ignoreErrors' });
});

test('a list changed elsewhere shows it without a press, and its open menu keeps the version it was opened on', async ({
  app,
  otherScreen,
}) => {
  const { page } = app;
  const { channels } = await app.api<Window>('GET', 'guide?scope=mine&limit=4');
  const [one, two] = channels as [Window['channels'][0], Window['channels'][0]];
  const list = await app.api<{ id: string }>('POST', 'lists', { name: 'Evenings', keys: [one.key] });
  await page.goto(`${app.url}/library/favorites?list=${encodeURIComponent(list.id)}`);
  const rows = page.getByRole('list', { name: 'Evenings' });
  await expect(rows.getByRole('listitem')).toHaveCount(1);
  await page.getByRole('button', { name: 'More for the list Evenings' }).click();
  const drop = page.getByRole('menuitem', { name: 'Delete list' });
  await expect(drop).toBeVisible();

  const phone = await otherScreen('Phone', 'phone');
  await phone.api('PUT', `lists/${list.id}`, { name: 'Evenings', keys: [one.key, two.key] });
  await expect(rows.getByRole('listitem')).toHaveCount(2);
  await expect(page.getByRole('navigation', { name: 'Lists' }).locator('[aria-current]')).toContainText('2');
  await drop.click();
  await expect(app.says('Evenings was changed meanwhile, so it was not deleted.')).toBeVisible();
  const kept = await app.api<{ id: string; keys: string[] }[]>('GET', 'lists');
  expect(kept.find((l) => l.id === list.id)?.keys).toEqual([one.key, two.key]);
});
