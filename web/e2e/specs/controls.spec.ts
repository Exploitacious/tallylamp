/**
 * Controls that did not do what they looked like doing. A refused request is made up here with a sentence of its own, so that the
 * test goes by that sentence and by the structure of the page, not by the app's words.
 */
import type { Locator, Page } from '@playwright/test';
import { news } from '../lib/catalog.ts';
import { waitForPicture } from '../lib/picture.ts';
import { expect, test } from '../lib/test.ts';
import type { App } from '../lib/app.ts';

const NO = 'The test refused this one.';

/** From here on the server says no to this, and why. */
async function refuse(page: Page, method: string, url: string) {
  await page.route(url, (route) =>
    route.request().method() === method
      ? route.fulfill({ status: 500, json: { error: { code: 'test', message: NO } } })
      : route.fallback(),
  );
}
const said = (page: Page) => page.getByText(NO).first();
/**
 * A sheet that closed over the refusal is gone a quarter of a second later, and until then everything in it still reads as
 * before: looked at any sooner, this would pass whether it stayed or not.
 */
async function stillOpen(page: Page, field: Locator, value: string) {
  await expect(said(page)).toBeVisible();
  await page.waitForTimeout(1_500);
  await expect(field).toHaveValue(value);
}
/** What stands at the bottom of the screen: the sentences after something was done. */
const notices = (page: Page) => page.locator('[role=status][popover]');
/** The rows of the menu that is open, in the order they stand. */
const rows = (page: Page) => page.locator('dialog.menu [role^=menuitem]');
const channel = async (app: App) =>
  (await app.api<{ channels: { key: string }[] }>('GET', 'guide?scope=mine&limit=1')).channels[0]!.key;

test('the list of keys names the skips with the seconds somebody chose', async ({ app }) => {
  const prefs = await app.api<object>('GET', 'prefs');
  await app.api('PUT', 'prefs', { ...prefs, skipBack: 25, skipAhead: 45 });
  await app.page.goto(`${app.url}/settings/about`);
  const keys = app.page.locator('[data-setting="keys"]');
  await expect(keys).toContainText(/\b25\b/);
  await expect(keys).toContainText(/\b45\b/);
});

test('a subtitle size from elsewhere is shown as it is in Settings and is not changed by looking', async ({ app }) => {
  const prefs = await app.api<object>('GET', 'prefs');
  await app.api('PUT', 'prefs', { ...prefs, subtitleSize: 150 });
  await app.page.goto(`${app.url}/settings/you`);
  const size = app.page.locator('[data-setting="subtitle-size"]');
  await expect(size.locator('output')).toContainText('150');
  await app.page.waitForTimeout(1_000); // a change of preference is sent a moment after it was made
  expect((await app.api<{ subtitleSize: number }>('GET', 'prefs')).subtitleSize).toBe(150);
  // Pressing goes one step from what is shown.
  await size.locator('button').first().click();
  await expect(size.locator('output')).toContainText('125');
  await expect.poll(async () => (await app.api<{ subtitleSize: number }>('GET', 'prefs')).subtitleSize).toBe(125);
});

test('the player steps the subtitle size as Settings does, from a size that was set elsewhere', async ({ app }) => {
  const prefs = await app.api<object>('GET', 'prefs');
  await app.api('PUT', 'prefs', { ...prefs, subtitles: 'es', subtitleSize: 130 });
  // A movie of the demo catalog that comes with Spanish captions.
  const film = (await app.api<{ cards: { key: string }[] }>('GET', 'browse/films?limit=3')).cards[1]!.key;
  await app.page.goto(`${app.url}/watch/${encodeURIComponent(film)}`);
  await expect(app.page.getByText(/en español/).first()).toBeVisible({ timeout: 40_000 });
  await app.key('c');
  const size = app.sheet.getByRole('group', { name: /subtitle size/i });
  await expect(size.locator('output')).toHaveText('130%');
  await size.locator('button').last().click();
  await expect(size.locator('output')).toHaveText('150%');
  await expect.poll(async () => (await app.api<{ subtitleSize: number }>('GET', 'prefs')).subtitleSize).toBe(150);
  // As far as it goes, with keys alone as a remote has them: the button is off there and the focus stays on it.
  const more = size.locator('button').last();
  await more.focus();
  for (let i = 0; i < 5; i++) await app.key('Enter');
  await expect(size.locator('output')).toHaveText('250%');
  await expect(more).toBeDisabled();
  await expect(more).toBeFocused();
});

test('TV mode in a window as narrow as a phone keeps its top bar within the window', async ({ app }) => {
  const { page } = app;
  for (const width of [320, 390]) {
    await page.setViewportSize({ width, height: 844 });
    // Said after the window has changed: the app writes what it holds back when that happens.
    await page.evaluate(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
    await page.goto(app.url);
    await expect(page.locator('html[data-tv]')).toHaveCount(1);
    const bar = page.locator('header[data-fixed]');
    const places = bar.getByRole('navigation');
    await expect(places).toBeVisible();
    // The name, the buttons and the line of places each lie within the window, and within the bar's own height.
    const out = await bar.evaluate((header) => {
      const room = header.getBoundingClientRect();
      return [...header.querySelectorAll(':scope > a, :scope > nav, :scope > div > button')]
        .map((e) => ({ is: e.getAttribute('aria-label') ?? e.tagName, r: e.getBoundingClientRect() }))
        .filter(
          ({ r }) => r.left < -1 || r.right > innerWidth + 1 || r.top < room.top - 1 || r.bottom > room.bottom + 1,
        )
        .map(({ is }) => is);
    });
    expect(out, `${width} wide`).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth), `${width} wide`).toBeLessThanOrEqual(width);
    // What the line of places does not show at once is still come to.
    const last = places.getByRole('link').last();
    await last.focus();
    await expect(last).toBeInViewport({ ratio: 0.9 });
  }
});

test('long team names are read in full on the events board, on a computer and on a TV', async ({ app }) => {
  const { page } = app;
  await page.route(/\/api\/events(\?|$)/, async (route) => {
    const res = await route.fetch();
    const body = (await res.json()) as { events: { home?: { name: string }; away?: { name: string } }[] };
    for (const e of body.events)
      if (e.home && e.away) {
        e.away.name = 'Arkansas-Pine Bluff Golden Lions';
        e.home.name = 'Saint Francis Brooklyn Terriers';
      }
    await route.fulfill({ response: res, json: body });
  });
  for (const [width, height, tv] of [
    [1440, 900, false],
    [1920, 1080, true],
  ] as const) {
    await page.setViewportSize({ width, height });
    await page.evaluate((on) => localStorage.setItem('tl-look', JSON.stringify({ theme: 'dark', tv: on })), tv);
    await page.goto(`${app.url}/events/week`);
    const names = page.locator('[data-item] .who > span:not(.small)');
    await expect(names.filter({ hasText: 'Terriers' }).first()).toBeVisible();
    // Neither at the side nor below: every name is all there.
    const cut = await names.evaluateAll((all) =>
      all
        // Teams' names. A tournament's title is another matter: it can be a sentence.
        .filter((e) => /Lions$|Terriers$/.test(e.textContent ?? ''))
        .filter((e) => e.scrollWidth > e.clientWidth + 1 || e.scrollHeight > e.clientHeight + 1)
        .map((e) => e.textContent),
    );
    expect(cut, `${width} wide`).toEqual([]);
  }
});

test('who else is watching is a list, not something to press', async ({ app, otherScreen }) => {
  await app.watch(news.name);
  const sofa = await otherScreen('Sofa');
  await sofa.enter(news.name);
  await waitForPicture(sofa.page);
  await app.wake();
  const who = app.page.locator('.who button');
  await expect(who).toBeVisible({ timeout: 20_000 });
  await who.click();
  await expect(rows(app.page)).toHaveCount(1);
  await expect(app.page.locator('dialog.menu button')).toHaveCount(0);
  // Forced: it says of itself that it is not to be pressed, and a finger does not ask.
  await rows(app.page).first().click({ force: true });
  await expect(rows(app.page)).toHaveCount(1); // nothing to do, so nothing is done
});

test("a screen's new name that was refused stays typed", async ({ app }) => {
  const { page } = app;
  await page.goto(`${app.url}/settings/screens`);
  await refuse(page, 'PUT', '**/api/screens/*');
  const screens = page.locator('[data-setting="screens"]');
  await screens.locator('li button').first().click();
  // Rename stands before signing out.
  await page.locator('dialog.menu [role=menuitem]').first().click();
  await screens.locator('input').fill('Study');
  await screens.locator('input').press('Enter');
  await stillOpen(page, screens.locator('input'), 'Study');
});

/** A list called Evenings, which the server will not rename. */
async function stubborn(app: App) {
  const key = await channel(app);
  const list = await app.api<{ id: string }>('POST', 'lists', { name: 'Evenings', keys: [key] });
  await refuse(app.page, 'PUT', '**/api/lists/*');
  return list.id;
}
async function rename(page: Page, to: string) {
  // Changing the name stands first in a list's menu.
  await page.locator('dialog.menu [role=menuitem]').first().click();
  const field = page.locator('dialog[open] input');
  await expect(field).toHaveValue('Evenings');
  await field.fill(to);
  await field.press('Enter');
  await stillOpen(page, field, to);
}

test("a list's new name that was refused in the guide stays typed", async ({ app }) => {
  const id = await stubborn(app);
  await app.page.goto(`${app.url}/guide`);
  await app.page.locator(`[data-fk="scope:${id}"]`).click({ button: 'right' });
  await rename(app.page, 'Mornings');
});

test("a list's new name that was refused in the library stays typed", async ({ app }) => {
  const id = await stubborn(app);
  await app.page.goto(`${app.url}/library/favorites?list=${encodeURIComponent(id)}`);
  await app.page.getByRole('button', { name: /Evenings/ }).click();
  await rename(app.page, 'Nights');
});

test('a screen that could not be signed out is not called signed out', async ({ app, otherScreen }) => {
  await otherScreen('Sofa');
  const { page } = app;
  await page.goto(`${app.url}/settings/screens`);
  await refuse(page, 'DELETE', '**/api/screens/*');
  const row = page.locator('[data-setting="screens"] li').filter({ hasText: 'Sofa' });
  await row.locator('button').click();
  await page.locator('dialog.menu [role=menuitem]').nth(1).click();
  await row.locator('button').first().click(); // yes
  await expect(said(page)).toBeVisible();
  // Read once: a sentence that was said goes away by itself, so one that is waited out would pass.
  expect(await notices(page).textContent()).not.toContain('Sofa');
  await expect(row).toBeVisible();
});

test('locking again that did not happen is said', async ({ app }) => {
  const { page } = app;
  const boot = await app.api<{ profile: { id: string; name: string }; screen: { id: string } }>('GET', 'boot');
  await app.api('PUT', `profiles/${boot.profile.id}`, {
    name: boot.profile.name,
    kind: 'adult',
    color: 'news',
    pin: '2468',
  });
  await app.api('PUT', `screens/${boot.screen.id}/locks`, { settings: true, minutes: 10, start: false });
  await app.api('POST', 'unlock', { pin: '2468', what: 'settings' });
  await page.goto(`${app.url}/settings/screen`);
  await refuse(page, 'DELETE', '**/api/unlock');
  await page.locator('section:has([data-setting="pin-settings"]) > button').click();
  await expect(said(page)).toBeVisible();
});

test('a recording by time that was refused keeps its form', async ({ app }) => {
  const { page } = app;
  await page.goto(`${app.url}/channel/${encodeURIComponent(await channel(app))}`);
  await refuse(page, 'POST', '**/api/recordings');
  await page.locator('main header button').last().click();
  // By time stands last before hiding the channel.
  await page.locator('dialog.menu [role=menuitem]').nth(-2).click();
  const name = page.locator('#by-time input:not([type=time])');
  await name.fill('Harbor News');
  await name.press('Enter');
  await stillOpen(page, name, 'Harbor News');
});

test('two movies that could not be made one stay where they were', async ({ app, panel }) => {
  const { page } = app;
  const films = (await app.api<{ cards: { key: string; title: string }[] }>('GET', 'browse/films?limit=2')).cards;
  expect((await panel.movies()).length).toBeGreaterThan(1);
  const at = `${app.url}/title/${encodeURIComponent(films[0]!.key)}`;
  await page.goto(at);
  await refuse(page, 'POST', '**/api/titles/regroup');
  await page.locator('main .copy').click();
  await page.locator('dialog[open] footer button, dialog[open] .actions button').last().click();
  await page.locator('dialog[open] input').fill(films[1]!.title);
  await page.locator('dialog[open] .other').first().click();
  await stillOpen(page, page.locator('dialog[open] input'), films[1]!.title);
  await expect(page).toHaveURL(at);
});

test('a program that could not be taken off the watchlist stays on it', async ({ app }) => {
  const { page } = app;
  const guide = await app.api<{ channels: { key: string }[]; rows: { s: number }[][] }>(
    'GET',
    'guide?scope=mine&limit=1&hours=12',
  );
  const next = guide.rows[0]!.find((p) => p.s > Date.now() / 1000 + 600)!;
  await app.api('PUT', `watchlist/${encodeURIComponent(guide.channels[0]!.key)}@${next.s}`);
  // One that is not to be had anymore is taken off without a way back.
  await page.route('**/api/library', async (route) => {
    const res = await route.fetch();
    const body = (await res.json()) as { programs?: { state: string }[] };
    for (const p of body.programs ?? []) p.state = 'gone';
    await route.fulfill({ response: res, json: body });
  });
  await refuse(page, 'DELETE', '**/api/watchlist/*');
  await page.goto(`${app.url}/library/watchlist`);
  const row = page.locator('section[aria-labelledby="w-programs"] button');
  await row.last().click();
  await expect(said(page)).toBeVisible();
  await expect(row.first()).toBeVisible();
});

test('a page of settings that did not load says why', async ({ app }) => {
  const { page } = app;
  for (const [section, path] of [
    ['programs', 'tokens'],
    ['online', 'services'],
    ['trakt', 'trakt'],
  ] as const) {
    await refuse(page, 'GET', `**/api/${path}`);
    await page.goto(`${app.url}/settings/${section}`);
    await expect(said(page), section).toBeVisible();
  }
});

test('the words of the wait for a picture can be read on a phone', async ({ app, panel }) => {
  const { page } = app;
  await page.setViewportSize({ width: 390, height: 844 });
  const key = await channel(app);
  // Long enough for the card to stand with its words.
  await panel.config({ firstByteMs: 15_000 });
  await page.goto(`${app.url}/watch/${encodeURIComponent(key)}`);
  const texts = page.locator('.tuning p, .tuning p *');
  await expect.poll(async () => (await texts.allTextContents()).join('').length).toBeGreaterThan(0);
  // The size of what holds the letters: the line around them only says where they stand.
  const sizes = await texts.evaluateAll((all) =>
    all
      .filter((e) => [...e.childNodes].some((n) => n.nodeType === 3 && n.textContent?.trim()))
      .map((e) => parseFloat(getComputedStyle(e).fontSize)),
  );
  expect(sizes.length).toBeGreaterThan(0);
  expect(Math.min(...sizes)).toBeGreaterThanOrEqual(12);
});

test('the buttons above the recordings can be come to with a remote', async ({ app }) => {
  const { page } = app;
  const now = Math.floor(Date.now() / 1000);
  await app.api('POST', 'recordings', {
    channel: await channel(app),
    start: now + 3600,
    stop: now + 7200,
    title: 'Harbor Night',
    fromReel: false,
  });
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.evaluate(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  await page.goto(`${app.url}/library/recordings`);
  await page.locator('main [data-fk^="r:"]').first().focus();
  await page.keyboard.press('ArrowUp');
  await expect.poll(() => page.evaluate(() => !!document.activeElement?.closest('main .part header'))).toBe(true);
});

test('a remote comes to every result, also where a list is several across', async ({ app }) => {
  const { page } = app;
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.evaluate(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  await page.goto(`${app.url}/search?q=the`);
  const results = page.locator('#results a[data-item]');
  await expect(results.first()).toBeVisible();
  // One kind of thing has the whole width to itself.
  await page.locator('#results').getByRole('radio').nth(1).click();
  const across = () =>
    results.evaluateAll((all) => new Set(all.map((a) => Math.round(a.getBoundingClientRect().left))).size);
  await expect.poll(across).toBeGreaterThan(1);
  const row = await across();
  const at = () => results.evaluateAll((all) => all.indexOf(document.activeElement as HTMLElement));
  await results.first().focus();
  for (let i = 1; i < row; i++) {
    await page.keyboard.press('ArrowRight');
    await expect.poll(at).toBe(i);
  }
  // Past the last one there is nothing, and the focus stays.
  await page.keyboard.press('ArrowRight');
  await page.waitForTimeout(300);
  expect(await at()).toBe(row - 1);
  await page.keyboard.press('ArrowLeft');
  await expect.poll(at).toBe(row - 2);
});

test('TV mode on a phone stays readable, so that it can be switched off again', async ({ app }) => {
  const { page } = app;
  await page.setViewportSize({ width: 390, height: 844 });
  await page.evaluate(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  await page.goto(`${app.url}/settings/screen`);
  await expect(page.locator('html[data-tv]')).toHaveCount(1);
  const row = page.locator('[data-setting="tv"] *');
  await expect(row.first()).toBeVisible();
  const sizes = await row.evaluateAll((all) =>
    all
      .filter((e) => [...e.childNodes].some((n) => n.nodeType === 3 && n.textContent?.trim()))
      .map((e) => parseFloat(getComputedStyle(e).fontSize)),
  );
  expect(sizes.length).toBeGreaterThan(0);
  expect(Math.min(...sizes)).toBeGreaterThanOrEqual(12);
});

test('the smallest subtitles on a phone can still be read', async ({ app }) => {
  const { page } = app;
  const prefs = await app.api<object>('GET', 'prefs');
  await app.api('PUT', 'prefs', { ...prefs, subtitles: 'es', subtitleSize: 75 });
  await page.setViewportSize({ width: 390, height: 844 });
  // A movie of the demo catalog that comes with Spanish captions.
  const film = (await app.api<{ cards: { key: string }[] }>('GET', 'browse/films?limit=3')).cards[1]!.key;
  await page.goto(`${app.url}/watch/${encodeURIComponent(film)}`);
  const line = page.getByText(/en español/).first();
  await expect(line).toBeVisible({ timeout: 40_000 });
  expect(await line.evaluate((e) => parseFloat(getComputedStyle(e).fontSize))).toBeGreaterThanOrEqual(12);
});
