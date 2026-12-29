/**
 * Controls that did not do what they looked like doing. A refused request is made up here with a sentence of its own, so that the
 * test goes by that sentence and by the structure of the page, not by the app's words.
 */
import type { Locator, Page } from '@playwright/test';
import { channelKey, news, other } from '../lib/catalog.ts';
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

test('TV mode keeps the usual layout in a window narrower than a television, and follows the window', async ({
  app,
}) => {
  const { page } = app;
  await page.setViewportSize({ width: 390, height: 844 });
  // Said after the window has changed: the app writes what it holds back when that happens.
  await page.addInitScript(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  // Every value the attribute has from the first paint on: a layout drawn and then taken back would jump.
  await page.addInitScript(() => {
    const drawn: boolean[] = [];
    Object.assign(window, { __drawn: drawn });
    new MutationObserver(() => drawn.push(document.documentElement.hasAttribute('data-tv'))).observe(document, {
      attributes: true,
      subtree: true,
      attributeFilter: ['data-tv', 'data-remote'],
    });
  });
  const drawn = () => page.evaluate(() => [...new Set((window as unknown as { __drawn: boolean[] }).__drawn)]);
  const tabs = page.locator('nav[data-fixed]');
  const tv = page.locator('html[data-tv]');
  for (const [width, across] of [
    [390, false],
    [959, false],
    [960, true],
  ] as const) {
    await page.setViewportSize({ width, height: 844 });
    await page.goto(app.url);
    await expect(tabs).toHaveCount(across ? 0 : 1);
    expect(await drawn(), `${width} wide`).toEqual([across]);
    await expect(page.locator('html[data-remote]')).toHaveCount(1);
  }
  // Turned or resized, it changes where it stands.
  await page.setViewportSize({ width: 768, height: 1024 });
  await expect(tv).toHaveCount(0);
  await expect(tabs).toBeVisible();
  await page.setViewportSize({ width: 1280, height: 800 });
  await expect(tv).toHaveCount(1);
  await expect(tabs).toHaveCount(0);
});

test("TV mode on a phone: the switch says on, and arrows come to the places at the phone's foot", async ({ app }) => {
  const { page } = app;
  await page.setViewportSize({ width: 390, height: 844 });
  await page.addInitScript(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  await page.goto(`${app.url}/settings/screen`);
  await expect(page.locator('[data-setting="tv"] button')).toContainText('On');
  await expect(page.locator('html[data-tv]')).toHaveCount(0);
  const at = (where: string) => page.evaluate((w) => !!document.activeElement?.closest(w), where);
  // Down, past the last thing of the page, and back up into it.
  await expect.poll(() => at('main')).toBe(true);
  for (let i = 0; i < 60 && !(await at('nav[data-fixed]')); i++) await page.keyboard.press('ArrowDown');
  expect(await at('nav[data-fixed]')).toBe(true);
  // Along the places, and no further than the last one.
  for (let i = 0; i < 6; i++) await page.keyboard.press('ArrowRight');
  await expect(page.locator('nav[data-fixed] a').last()).toBeFocused();
  await page.keyboard.press('ArrowUp');
  expect(await at('main')).toBe(true);
  // A line of tabs that goes sideways: what the arrows come to in it stands wholly in the window, ring and all.
  await page.goto(`${app.url}/library/recordings`);
  await expect.poll(() => at('main [role=navigation]')).toBe(true);
  await expect
    .poll(() => page.evaluate(() => document.activeElement!.getBoundingClientRect().left))
    .toBeGreaterThanOrEqual(8);
});

test('TV mode just under a television wide: arrows come to the far end of a line, and from the guide to the places', async ({
  app,
}) => {
  const { page } = app;
  await page.setViewportSize({ width: 959, height: 900 });
  await page.addInitScript(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  // A button alone at the other end of its line, with more of the page below: Right is for the line.
  await page.goto(`${app.url}/settings`);
  await page.locator('header button').first().focus();
  await page.keyboard.press('ArrowRight');
  await expect(page.locator('header .right button').first()).toBeFocused();
  await page.goto(`${app.url}/movies/all`);
  const line = page.locator('main .bar');
  await line.getByRole('button').first().focus();
  await page.keyboard.press('ArrowRight');
  await expect(line.getByRole('button').last()).toBeFocused();
  // The guide keeps Down to itself: the places at the foot are one more Up from the bar.
  await page.goto(`${app.url}/guide`);
  const at = (where: string) => page.evaluate((w) => !!document.activeElement?.closest(w), where);
  await expect.poll(() => at('main')).toBe(true);
  for (let i = 0; i < 8 && !(await at('nav[data-fixed]')); i++) await page.keyboard.press('ArrowUp');
  await expect(page.locator('nav[data-fixed] [aria-current]')).toBeFocused();
});

test('TV mode on a phone held upright: up and down in the player move among its buttons', async ({ app }) => {
  const { page } = app;
  await page.setViewportSize({ width: 390, height: 844 });
  await page.addInitScript(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  await page.goto(`${app.url}/watch/${encodeURIComponent(await channel(app))}`);
  await waitForPicture(page);
  const watching = page.url();
  // Down the whole page to the last buttons, on the same channel all the way.
  const more = page.getByRole('button', { name: 'More', exact: true });
  for (let i = 0; i < 8 && !(await more.evaluate((e) => e === document.activeElement)); i++) {
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('ArrowRight');
    await page.keyboard.press('ArrowRight');
    await page.keyboard.press('ArrowRight');
  }
  await expect(more).toBeFocused();
  expect(page.url()).toBe(watching);
  // Nothing lies over the picture here, so Back has nothing to put away first: one press leaves.
  await page.keyboard.press('Escape');
  await expect.poll(() => new URL(page.url()).pathname).toBe('/');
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
    await page.addInitScript((on) => localStorage.setItem('tl-look', JSON.stringify({ theme: 'dark', tv: on })), tv);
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
  await page.addInitScript(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  await page.goto(`${app.url}/library/recordings`);
  await page.locator('main [data-fk^="r:"]').first().focus();
  await page.keyboard.press('ArrowUp');
  await expect.poll(() => page.evaluate(() => !!document.activeElement?.closest('main .part header'))).toBe(true);
});

test('on a television, the top and the bottom of the Library rail are where the arrows stop', async ({ app }) => {
  const { page } = app;
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.addInitScript(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  await page.goto(`${app.url}/library`);
  const rail = page.locator('main nav a');
  await expect(rail.first()).toBeVisible();
  const above = page.locator('header').getByRole('link', { name: 'Library' });
  await above.focus();
  await page.keyboard.press('ArrowUp');
  await expect(above).toBeFocused();
  await rail.last().focus();
  await page.keyboard.press('ArrowDown');
  await expect(rail.last()).toBeFocused();
});

test('a remote comes to every result, also where a list is several across', async ({ app }) => {
  const { page } = app;
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.addInitScript(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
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

test('above the guide in TV mode the words keep their room, also in a window that is not as wide as a TV', async ({
  app,
}) => {
  const { page } = app;
  for (const [width, height] of [
    [960, 900],
    [960, 720],
    [960, 540],
    [1280, 900],
    [1920, 1080],
  ] as const) {
    await page.setViewportSize({ width, height });
    // Before the page begins: the app writes what it holds back when the window changes.
    await page.addInitScript(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
    await page.goto(`${app.url}/guide`);
    const words = page.locator('main .top .what');
    await expect(words.locator('p').nth(1)).toBeVisible();
    const box = await page.locator('main .top').evaluate((top) => {
      const [what, set] = [...top.children].map((e) => e.getBoundingClientRect());
      const facts = top.querySelector('.facts')!;
      return {
        what: what!.width,
        right: set!.right,
        shape: set!.width / set!.height,
        cut: facts.scrollWidth - what!.width,
      };
    });
    const at = `${width} by ${height}: ${JSON.stringify(box)}`;
    expect(box.what, at).toBeGreaterThan(width * 0.4);
    expect(box.right, at).toBeLessThanOrEqual(width);
    expect(box.shape, at).toBeCloseTo(16 / 9, 1);
  }
});

test('what is only read is found in TV mode with its heading in sight', async ({ app }) => {
  const { page } = app;
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.addInitScript(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  for (const at of ['keys', 'licenses']) {
    await page.goto(`${app.url}/settings/about?at=${at}`);
    const heading = page.locator(`[data-setting="${at}"] h2`);
    await expect(heading).toBeInViewport({ ratio: 1 });
    const under = () =>
      heading.evaluate(
        (h) =>
          h.getBoundingClientRect().top - document.querySelector('header[data-fixed]')!.getBoundingClientRect().bottom,
      );
    await expect.poll(under, at).toBeGreaterThanOrEqual(0);
  }
});

test('the bar under the guide sets the state of a recording apart from the channel', async ({ app }) => {
  const { page } = app;
  const on = page.locator('main .reader .what');
  await page.goto(`${app.url}/guide`);
  await page.locator('main [role=gridcell], main [role=row] [data-s]').first().waitFor();
  await page.keyboard.press('ArrowRight');
  await page.keyboard.press('ArrowRight');
  await page.locator('main .reader').getByRole('button', { name: 'Record', exact: true }).click();
  await expect(on).toContainText(/(Recording|recorded|to record|conflict), \S/);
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

test('TV mode: the highlight goes on to a neighbor when what was pressed is gone', async ({ app }) => {
  const { page } = app;
  const channel = await app.api<{ channels: { key: string; name: string }[] }>('GET', 'guide?scope=mine&limit=2');
  for (const c of channel.channels) await app.api('PUT', `favorites/${encodeURIComponent(c.key)}`);
  const start = Math.floor(Date.now() / 1000) + 3 * 3600;
  for (const [title, at] of [
    ['Porch Hour', start],
    ['Attic Hour', start + 3600],
  ] as const)
    await app.api('POST', 'recordings', { channel: channel.channels[0]!.key, start: at, stop: at + 1800, title });
  await page.addInitScript(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  const onSomething = () =>
    expect
      .poll(() => page.evaluate(() => document.activeElement?.tagName), 'nothing is highlighted')
      .toMatch(/^(A|BUTTON|INPUT)$/);

  // A button that another takes the place of.
  await page.goto(`${app.url}/library/favorites`);
  await page.getByRole('button', { name: 'Select multiple' }).press('Enter');
  await onSomething();
  await page.getByRole('button', { name: 'Done' }).press('Enter');
  await onSomething();

  // A row that goes, taken off from its menu.
  await page.goto(`${app.url}/library/recordings`);
  const row = page.getByRole('button').filter({ hasText: 'Porch Hour' });
  await row.focus();
  await app.key('Shift+F10');
  await page.getByRole('menuitem', { name: 'Cancel recording' }).press('Enter');
  await expect(row).toBeHidden();
  await onSomething();

  // A choice in a sheet, which the form takes the place of.
  await page.getByRole('button', { name: 'Set a weekly schedule' }).first().press('Enter');
  await app.sheet.getByPlaceholder('Search channels').fill(channel.channels[0]!.name);
  await app.sheet.getByRole('button', { name: channel.channels[0]!.name, exact: true }).press('Enter');
  await expect(app.sheet.getByText('Days', { exact: true }).first()).toBeVisible();
  await expect
    .poll(() => page.evaluate(() => !!document.activeElement?.closest('dialog button, dialog input')))
    .toBe(true);
});

test('TV mode: Back from a program’s details lands on the program the menu was opened from', async ({ app }) => {
  const { page } = app;
  await page.addInitScript(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  await page.goto(`${app.url}/channel/${encodeURIComponent(await channel(app))}`);
  const program = page.getByRole('region', { name: 'Schedule' }).locator('[data-fk^="p:"]').nth(2);
  await program.focus();
  await app.key('Shift+F10');
  await page.getByRole('menuitem', { name: 'Program details' }).press('Enter');
  await expect(app.sheet).toBeVisible();
  await app.key('Escape');
  await expect(app.sheet).toHaveCount(0);
  await expect(program).toBeFocused();
});

test('TV mode: closing the channel list over live TV leaves OK with something to press', async ({ app }) => {
  const { page } = app;
  await page.addInitScript(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  await page.goto(`${app.url}/watch/${encodeURIComponent(await channel(app))}`);
  await waitForPicture(page, 30_000);
  const list = page.getByRole('button', { name: 'Channel list', exact: true });
  await app.key('Enter');
  await list.press('Enter');
  await expect(page.getByRole('region', { name: 'Channels' })).toBeVisible();
  await app.key('Escape');
  await expect(list).toBeFocused();
});

test('signed-in devices that can’t be loaded are said so, with a way to try again', async ({ app }) => {
  const { page } = app;
  await refuse(page, 'GET', '**/api/screens');
  await page.goto(`${app.url}/settings/screens`);
  const devices = page.locator('[data-setting="screens"]');
  await expect(devices).toContainText(NO);
  await page.unroute('**/api/screens');
  await devices.getByRole('button', { name: 'Try again' }).click();
  await expect(devices).toContainText('This device');
});

test('the guide opened at an hour is there, also when its listings come while it is on its way', async ({ app }) => {
  const page = app.page;
  await page.setViewportSize({ width: 1280, height: 720 });
  type Listed = { schedule: { s: number; e: number; t: string }[] };
  const { schedule } = await app.api<Listed>('GET', `channels/${channelKey(other.name)}`);
  // Out of sight from now, and near enough to glide there.
  const then = schedule.find((p) => p.s > Date.now() / 1000 + 3 * 3600 && p.s % 1800 === 0)!;
  const head = page.getByRole('rowheader').filter({ hasText: other.name });
  const cell = page.getByRole('gridcell').filter({ hasText: then.t }).first();
  for (let i = 0; i < 4; i++) {
    await page.goto(`${app.url}/guide?q=${other.name}&at=${then.s}`);
    const off = async () => {
      if (!(await cell.count())) return 9999;
      const [a, b] = [(await head.boundingBox())!, (await cell.boundingBox())!];
      return Math.abs(Math.round(b.x - a.x - a.width));
    };
    await expect.poll(off, 'how far the program is from where the hours begin').toBeLessThanOrEqual(4);
    await page.waitForTimeout(400);
    expect(await off(), 'and there it stays').toBeLessThanOrEqual(4);
  }
});

test("a provider's groups are told apart in the guide's list: their names are whole", async ({ app }) => {
  await app.page.setViewportSize({ width: 1440, height: 900 });
  await app.page.goto(`${app.url}/guide`);
  const lists = app.page.locator('nav.rail');
  await lists.locator('button[aria-expanded="false"]').click();
  const names = lists.locator('.scope .name');
  await expect.poll(() => names.count()).toBeGreaterThan(40);
  const cut = await names.evaluateAll((all) =>
    all
      .filter((n) => n.scrollHeight > n.clientHeight + 2 || n.scrollWidth > n.clientWidth + 1)
      .map((n) => n.textContent),
  );
  expect(cut).toEqual([]);
});

test('the bar under the guide follows when the listing of the box that is selected comes in', async ({ app }) => {
  const { page } = app;
  await page.setViewportSize({ width: 1280, height: 720 });
  let hold = false;
  const held: (() => void)[] = [];
  await page.route('**/api/guide?**', async (route) => {
    if (hold) await new Promise<void>((go) => held.push(go));
    await route.continue();
  });
  await page.goto(`${app.url}/guide`);
  const reader = page.getByRole('region', { name: 'About the program' });
  await expect(reader.getByRole('button', { name: 'Program details' })).toBeVisible();
  hold = true;
  const details = reader.getByRole('button', { name: 'Program details' });
  await expect(async () => {
    await page.keyboard.press('ArrowRight');
    await expect(details).toBeHidden({ timeout: 100 });
  }).toPass(); // as far as nothing is known yet
  hold = false;
  held.forEach((go) => go());
  await expect(details).toBeVisible();
});
