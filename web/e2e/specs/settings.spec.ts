/**
 * The field that finds a setting: every hit opens its page, shows its control and puts the focus there. Every entry of the index is
 * pressed, in a house with nothing set up yet and in one with everything, by a grown-up and a child, on a desk, a phone and a TV.
 * Nothing here goes by the words on screen: a setting is typed by the name the index has, and its hit is known by its address.
 */
import type { Locator, Page } from '@playwright/test';
import { ENTRIES, type Entry } from '../../src/routes/settings/entries.ts';
import type { App } from '../lib/app.ts';
import { expect, test } from '../lib/test.ts';

/** Tabs of the channels page: the whole tab is the place. */
const TABS = ['many', 'groups', 'changed', 'bring'];

/** Settings that are not on their page because of another setting are not offered either: here, with subtitles automatic. */
const HIDDEN = ['subtitles-when'];

/** Where a hit lands when the setting has no row of its own in a house with nothing set up. */
const NOTHING_YET: Record<string, string> = {
  // The house of a test has not set out to learn anything yet.
  learned: 'curator',
  'hidden-lists': 'groups-by',
  'start-over': 'said',
  reach: 'add',
};

/** The hit of the search for one setting, on whatever page of Settings is open. */
async function hit(page: Page, e: Entry): Promise<Locator> {
  // The one field above the places.
  await page.locator('main input').first().fill(e.name);
  return page.locator(`main a[href$="/settings/${e.section}?at=${e.id}"]`);
}

/** The page is the right one, the place is lit on it and in sight, and the focus is inside and in sight too. */
async function landed(page: Page, e: { id: string; section: string }, row?: string): Promise<Locator> {
  await expect(page, e.id).toHaveURL(new RegExp(`/settings/${e.section}\\?at=${e.id}$`));
  const place = page.locator(`main [data-found="${e.id}"]`);
  await expect(place, e.id).toHaveCount(1);
  await expect
    .poll(() => place.evaluate((n) => n.contains(document.activeElement)), { message: `${e.id}: focus is not there` })
    .toBe(true);
  await expect(page.locator(':focus'), e.id).toBeInViewport();
  if (row !== undefined) expect(await place.getAttribute('data-setting'), e.id).toBe(row);
  return place;
}

/** Presses every hit from a page where the field is at hand, and says where each one must be. */
async function walk(page: Page, entries: Entry[], standIns: Record<string, string>) {
  for (const e of entries) {
    const link = await hit(page, e);
    await link.press('Enter');
    const row = standIns[e.id] ?? (TABS.includes(e.id) || e.id === 'reach' ? undefined : e.id);
    await landed(page, e, row);
  }
}

async function open(app: App) {
  await app.page.goto(`${app.url}/settings`);
  await expect(app.page.locator('main input').first()).toBeVisible();
}

test('every hit lands on its control, in a house with nothing set up yet', async ({ app }) => {
  test.setTimeout(300_000);
  await open(app);
  for (const id of HIDDEN)
    await expect(
      await hit(
        app.page,
        ENTRIES.find((e) => e.id === id)!,
      ),
      id,
    ).toHaveCount(0);
  await walk(
    app.page,
    ENTRIES.filter((e) => !HIDDEN.includes(e.id)),
    NOTHING_YET,
  );
});

test('every hit lands on its own row once there is something to show in it', async ({ app }) => {
  test.setTimeout(300_000);
  await app.addPerson('Theo', 'kid', 'kids');
  const prefs = await app.api<object>('GET', 'prefs');
  await app.api('PUT', 'prefs', { ...prefs, subtitles: 'es' });
  const list = (await app.api<{ id: string; kind: string }[]>('GET', 'scopes')).find((s) => s.kind === 'group');
  await app.api('PUT', `scopes/${encodeURIComponent(list!.id)}`, { hidden: true });
  const film = (await app.api<{ cards: { key: string }[] }>('GET', 'browse/films?limit=1')).cards[0]!.key;
  await app.api('PUT', `taste/${encodeURIComponent(film)}`, { verdict: 'more' });

  await open(app);
  await walk(app.page, ENTRIES, { learned: NOTHING_YET.learned! });
  // What a kid may see is chosen on the kid.
  await (
    await hit(
      app.page,
      ENTRIES.find((e) => e.id === 'reach')!,
    )
  ).press('Enter');
  await expect(app.page.locator('main [data-found="reach"]')).toContainText('Theo');
});

test('a child is offered hits that land, and only those', async ({ app, otherScreen }) => {
  test.setTimeout(300_000);
  await app.addPerson('Theo', 'kid', 'kids');
  const theo = await otherScreen("Theo's desk", 'desktop', 'Theo');
  await open(theo);
  let offered = 0;
  for (const e of ENTRIES) {
    const link = await hit(theo.page, e);
    if (!(await link.count())) continue;
    offered++;
    await link.press('Enter');
    await landed(theo.page, e);
  }
  // Their look, their screen and their data: none of the house.
  expect(offered).toBeGreaterThan(20);
  expect(offered).toBeLessThan(ENTRIES.length / 2);
});

test('every hit lands on a TV, from where the arrows go on', async ({ app }) => {
  test.setTimeout(300_000);
  const { page } = app;
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.evaluate(() =>
    localStorage.setItem('tl-look', JSON.stringify({ theme: 'dark', density: 'auto', tv: true })),
  );
  await open(app);
  await expect(page.locator('html[data-tv]')).toHaveCount(1);
  for (const e of ENTRIES.filter((x) => !HIDDEN.includes(x.id))) {
    await (await hit(page, e)).press('Enter');
    await landed(page, e, NOTHING_YET[e.id] ?? (TABS.includes(e.id) ? undefined : e.id));
  }
});

test('every hit lands on a phone, and Back returns to the field', async ({ otherScreen }) => {
  test.setTimeout(300_000);
  const phone = await otherScreen('Phone', 'phone');
  const { page } = phone;
  await open(phone);
  for (const e of ENTRIES.filter((x) => !HIDDEN.includes(x.id))) {
    const link = await hit(page, e);
    // A screen that is only touched has no keys to list.
    if (e.keyboard) {
      await expect(link).toHaveCount(0);
      continue;
    }
    await link.tap();
    await landed(page, e);
    await page.goBack();
    await expect(page).toHaveURL(/\/settings$/);
  }
});

test('a hit lands also while its page is open already, and from its address', async ({ app }) => {
  const { page } = app;
  const entry = (id: string) => ENTRIES.find((e) => e.id === id)!;
  await page.goto(`${app.url}/settings/channels?at=groups`);
  await landed(page, entry('groups'));
  // The page is open on another tab by now: the same hit brings its own back.
  const tabs = page.locator('main [role=tab]');
  await tabs.nth(2).click();
  await expect(tabs.nth(2)).toHaveAttribute('aria-selected', 'true');
  await expect(tabs.nth(2)).toBeFocused();
  await (await hit(page, entry('groups'))).press('Enter');
  await landed(page, entry('groups'));
  await expect(tabs.nth(1)).toHaveAttribute('aria-selected', 'true');
  await (await hit(page, entry('bring'))).press('Enter');
  await landed(page, entry('bring'));
  await expect(tabs.nth(3)).toHaveAttribute('aria-selected', 'true');

  // A tab pressed afterwards keeps the focus: a hit is landed once.
  await tabs.nth(1).click();
  await tabs.nth(3).click();
  await expect(tabs.nth(3)).toBeFocused();

  // Two on one page, one after the other: only the latest is marked.
  await page.goto(`${app.url}/settings/you?at=subtitle-size`);
  await landed(page, entry('subtitle-size'), 'subtitle-size');
  await (await hit(page, entry('theme'))).press('Enter');
  await landed(page, entry('theme'), 'theme');
  await expect(page.locator('main [data-lit]')).toHaveCount(1);
});
