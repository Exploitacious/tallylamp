/**
 * The field that finds a setting: every hit opens its page, shows its control and puts the focus there. Every entry of the index is
 * typed by a grown-up with nothing set up, by one with something of each and by a child, on a desk, a phone and a TV. A setting is
 * typed by the name the index has, and its hit is known by its address; its row has to show that name.
 */
import type { Locator, Page } from '@playwright/test';
import { ENTRIES, type Entry } from '../../src/routes/settings/entries.ts';
import type { App } from '../lib/app.ts';
import { literal } from '../lib/catalog.ts';
import { expect, test } from '../lib/test.ts';
import { Watch } from '../lib/walk.ts';

/** Tabs of the channels page: the whole tab is the place. */
const TABS = ['many', 'groups', 'changed', 'bring'];

/** Sections only a grown-up has (routes/settings/index.ts). */
const HOUSEHOLD = [
  'trakt',
  'people',
  'screens',
  'channels',
  'lineup',
  'guides',
  'connection',
  'storage',
  'online',
  'programs',
  'log',
];

/**
 * What a row says when it is not the words of its name. A row found by one name and showing another would be the wrong row, so
 * each of these is said here, and every other row must show its own name.
 */
const SHOWS: Record<string, RegExp> = {
  'trakt-account': /trakt/i,
  opensubtitles: /opensubtitles/i,
  'trakt-app': /trakt/i,
  skip: /skip back[\s\S]*skip forward/i,
  'still-screen': /inactivity timer on this device/i,
  reach: /allowed content/i,
  people: /add profile|, you/i,
  'guides-list': /provider's guide|your channels|downloading/i,
  padding: /start early[\s\S]*end late/i,
  version: /version/i,
  disk: /free/i,
  refresh: /refresh/i,
};

/** The hit of the search for one setting, once what it depends on is known. */
async function hit(page: Page, e: Entry): Promise<Locator> {
  // The one field above the places.
  await page.locator('main input').first().fill(e.name);
  await expect(page.locator('main ul[data-nav=list]').first()).not.toHaveAttribute('aria-busy', 'true');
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

/** What a reader sees and hears of a row: its words, the names of its controls and the heading over its part of the page. */
const said = (place: Locator) =>
  place.evaluate((n) =>
    [
      n.closest('section')?.querySelector('h2')?.textContent ?? '',
      (n as HTMLElement).innerText,
      ...[...n.querySelectorAll('[aria-label]')].map((x) => x.getAttribute('aria-label')),
    ].join(' '),
  );

/**
 * Types every setting's name. One that is there is found, lands on its own row, and the row shows the name it was found by.
 * One that is not is not found, and its page has no row for it either: the search and the page go by the same.
 */
async function walk(app: App, absent: Set<string>, phone: boolean, child: boolean) {
  const { page } = app;
  await open(app);
  for (const e of ENTRIES.filter((x) => !absent.has(x.id))) {
    const link = await hit(page, e);
    await expect(link, `${e.id} is not offered`).toHaveCount(1);
    await (phone ? link.tap() : link.press('Enter'));
    // A tab is a place of its own; what a child may see is chosen on the child.
    const row = TABS.includes(e.id) || e.id === 'reach' ? undefined : e.id;
    const place = await landed(page, e, row);
    if (!TABS.includes(e.id))
      await expect
        .soft(async () => expect(await said(place), `${e.id} is not named`).toMatch(SHOWS[e.id] ?? literal(e.name)))
        .toPass({ timeout: 2_000 });
    if (phone) {
      await page.goBack();
      await expect(page).toHaveURL(/\/settings$/);
    }
  }
  for (const e of ENTRIES.filter((x) => absent.has(x.id)))
    await expect(await hit(page, e), `${e.id} is offered`).toHaveCount(0);
  // And the pages themselves: none has a row that the search does not offer.
  const watch = new Watch(page, page.viewportSize()!.width);
  const sections = [...new Set(ENTRIES.map((e) => e.section))].filter((x) => !child || !HOUSEHOLD.includes(x));
  for (const section of sections) {
    await app.visit(`settings/${section}`);
    const now = new Set(await learning(app, []));
    // Channels has tabs, and what they hold.
    await expect(page.locator('main [data-setting], main [role=tab]').first()).toBeVisible();
    await watch.settle();
    // Details are fetched in the server's own time: a house that had none at the start may have some by now.
    for (const e of ENTRIES.filter(
      (x) => x.section === section && absent.has(x.id) && (x.id !== 'learned' || now.has(x.id)),
    ))
      await expect(page.locator(`main [data-setting="${e.id}"]`), `${e.id} has a row`).toHaveCount(0);
  }
}

async function open(app: App) {
  await app.page.goto(`${app.url}/settings`);
  await expect(app.page.locator('main input').first()).toBeVisible();
}

/** What has no row for whom, apart from the list of keys, which a screen that is only touched does not have. */
const rows = {
  /** A grown-up in a house with nothing set up yet. */
  nothing: ['subtitles-when', 'hidden-lists', 'start-over', 'trakt-playing', 'trakt-watchlist', 'reach'],
  /** A child with nothing watched, saved or said. */
  child: [
    ...ENTRIES.filter((e) => HOUSEHOLD.includes(e.section) || e.needs?.includes('adult')).map((e) => e.id),
    'subtitles-when',
    'hidden-lists',
    'picker',
    'without',
    'start-over',
  ],
};

/** Title details are fetched in the server's own time: whether their row is there is the server's answer. */
async function learning(app: App, ids: string[]): Promise<string[]> {
  const boot = await app.api<{ catalog: { details?: { of: number } } }>('GET', 'boot');
  return boot.catalog.details?.of ? ids : [...ids, 'learned'];
}

type Size = 'desk' | 'phone' | 'tv';

/** A screen of one size for somebody, with what a person would find there. */
async function screen(other: (n: string, k?: string, p?: string) => Promise<App>, size: Size, who: string) {
  const it = await other(`${who} ${size}`, size === 'phone' ? 'phone' : 'desktop', who);
  if (size === 'tv') {
    await it.page.setViewportSize({ width: 1920, height: 1080 });
    await it.page.addInitScript(() =>
      localStorage.setItem('tl-look', JSON.stringify({ theme: 'dark', density: 'auto', tv: true })),
    );
    await open(it);
    await expect(it.page.locator('html[data-tv]')).toHaveCount(1);
  }
  return it;
}

for (const size of ['desk', 'phone', 'tv'] as const) {
  const keys = size === 'phone' ? ['keys'] : [];

  test(`every setting offered on a ${size} has its row, for a grown-up with nothing set up`, async ({
    otherScreen,
  }) => {
    test.setTimeout(600_000);
    const it = await screen(otherScreen, size, 'Sam');
    await walk(it, new Set(await learning(it, [...rows.nothing, ...keys])), size === 'phone', false);
  });

  test(`every setting offered on a ${size} has its row, for a child with nothing`, async ({ app, otherScreen }) => {
    test.setTimeout(600_000);
    await app.addPerson('June', 'kid', 'kids');
    const it = await screen(otherScreen, size, 'June');
    await walk(it, new Set(await learning(it, [...rows.child, ...keys])), size === 'phone', true);
  });

  test(`every setting offered on a ${size} has its row, for a grown-up with something of each`, async ({
    app,
    otherScreen,
    panel,
  }) => {
    test.setTimeout(600_000);
    // Signed in while nobody is asked for a PIN yet, which a household with a child does.
    const it = await screen(otherScreen, size, 'Sam');
    await app.addPerson('Theo', 'kid', 'kids');
    const prefs = await app.api<object>('GET', 'prefs');
    await app.api('PUT', 'prefs', { ...prefs, subtitles: 'es' });
    const list = (await app.api<{ id: string; kind: string }[]>('GET', 'scopes')).find((s) => s.kind === 'group');
    await app.api('PUT', `scopes/${encodeURIComponent(list!.id)}`, { hidden: true });
    const film = (await app.api<{ cards: { key: string }[] }>('GET', 'browse/films?limit=1')).cards[0]!.key;
    await app.api('PUT', `taste/${encodeURIComponent(film)}`, { verdict: 'more' });
    // A Trakt account, connected with a code at the stand-in.
    await app.api('PUT', 'services/trakt', { clientId: 'stand-in-app' });
    const { code } = await app.api<{ code: { code: string } }>('POST', 'trakt/connect');
    expect((await fetch(`${panel.url}/_fake/trakt/_approve?code=${code.code}`)).ok).toBe(true);
    await expect.poll(async () => (await app.api<{ connected?: boolean }>('GET', 'trakt')).connected).toBe(true);

    await walk(it, new Set(await learning(it, keys)), size === 'phone', false);
    // What a child may see is chosen on the child.
    await open(it);
    await (
      await hit(
        it.page,
        ENTRIES.find((e) => e.id === 'reach')!,
      )
    ).press('Enter');
    await expect(it.page.locator('main [data-found="reach"]')).toContainText('Theo');
  });
}

test('a list of sections on a phone promises only what is on its pages', async ({ app, otherScreen }) => {
  // Signed in while nobody is asked for a PIN yet.
  const sam = await otherScreen('Phone', 'phone');
  await app.addPerson('June', 'kid', 'kids');
  const june = await otherScreen("June's phone", 'phone', 'June');
  await open(june);
  const list = june.page.getByRole('navigation', { name: 'Settings' });
  await expect(list.getByText('Device name, TV mode and visual effects')).toBeVisible();
  await expect(list.getByText('Viewing history and local cache', { exact: true })).toBeVisible();
  await expect(list.getByText('Version, catalog and licenses')).toBeVisible();
  await expect(list).not.toContainText(/backup|PIN|privacy|shortcut|hidden genres/i);

  await open(sam);
  const own = sam.page.getByRole('navigation', { name: 'Settings' });
  await expect(own.getByText('Name, privacy, PINs, TV mode and performance')).toBeVisible();
  await expect(own.getByText('Backups, viewing history and local cache')).toBeVisible();
  await expect(own.getByText('Version, catalog and licenses')).toBeVisible();
});

test('the tabs of Channels and the list they work on are in the address, so a reload keeps them', async ({ app }) => {
  const { page } = app;
  await open(app);
  await (
    await hit(
      page,
      ENTRIES.find((e) => e.id === 'groups')!,
    )
  ).press('Enter');
  const tabs = page.locator('main [role=tab]');
  await expect(tabs.nth(1)).toHaveAttribute('aria-selected', 'true');
  await tabs.nth(3).click();
  await page.reload();
  await expect(tabs.nth(3)).toHaveAttribute('aria-selected', 'true');
  await tabs.nth(0).click();
  await page.getByRole('button', { name: /^List/ }).click();
  await page.getByRole('menuitemradio', { name: /^News/ }).click();
  await app.settled();
  await page.reload();
  await expect(page.getByRole('button', { name: /^List News/ })).toBeVisible();
});

test('Automatic says what it is doing only while nothing else is chosen', async ({ app }) => {
  const { page } = app;
  await app.visit('settings/screen');
  const row = page.locator('[data-setting="lean"]').getByRole('button');
  const automatic = page.getByRole('menuitemradio', { name: /^Automatic/ });
  await row.click();
  await expect(automatic).toContainText('Adjusts visual effects to suit this device. Now full.');
  await page.getByRole('menuitemradio', { name: /^Reduced/ }).click();
  await row.click();
  // Reduced was chosen by hand: it says nothing of the device.
  await expect(automatic).toContainText('Adjusts visual effects to suit this device.');
  await expect(automatic).not.toContainText(/slow|Now/);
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

test('a restored backup says so, a child is not told to search for a PIN, and a long page on a TV starts at its top', async ({
  app,
  otherScreen,
}) => {
  const { page } = app;
  // With one profile it stays open over a restore.
  await app.visit('settings/data');
  const backup = await (await page.context().request.fetch(`${app.url}/api/export`)).body();
  await page
    .locator('main input[type=file]')
    .setInputFiles({ name: 'house.json', mimeType: 'application/json', buffer: backup });
  await page.getByRole('button', { name: 'Replace with this backup' }).click();
  await expect(app.says('Backup restored.')).toBeVisible();

  // TV mode: the list of keys is only read and taller than the window.
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.addInitScript(() =>
    localStorage.setItem('tl-look', JSON.stringify({ theme: 'dark', density: 'auto', tv: true })),
  );
  await app.visit('settings/about?at=keys');
  const found = page.locator('main [data-found="keys"]');
  await expect(found).toBeVisible();
  const height = await found.evaluate((e) => (e as HTMLElement).offsetHeight);
  expect(height, 'the list is taller than the window').toBeGreaterThan(1080);
  // Under the bar at the top, not behind it and not above the window.
  const bar = (await page.getByRole('banner').boundingBox())!;
  const heading = (await found.getByRole('heading').first().boundingBox())!;
  expect(heading.y).toBeGreaterThanOrEqual(bar.y + bar.height);
  expect(heading.y).toBeLessThan(400);
  await expect(found).toBeFocused();

  await app.addPerson('June', 'kid', 'kids');
  const june = await otherScreen("June's screen", 'desktop', 'June');
  await june.visit('settings');
  await june.page.getByLabel('Find a setting').fill('zzzz');
  const none = june.page.locator('main');
  await expect(none.getByText('No matching settings')).toBeVisible();
  await expect(none.getByText('Try a shorter word, such as theme or subtitles.')).toBeVisible();
});

test('what another device saves for the household shows on a page left open', async ({ app, otherScreen }) => {
  const { page } = app;
  const other = await otherScreen('Den');
  await other.api('POST', 'house/device', { addr: '192.0.2.10', name: 'Attic box' });
  await app.visit('settings/storage');
  const cache = page.getByRole('group', { name: 'Movie and episode cache' });
  await expect(cache).toContainText('100 GB');
  await other.api('PUT', 'house', { filmGb: 200 });
  await expect(cache).toContainText('200 GB');
  await page.getByRole('button', { name: 'More: Movie and episode cache' }).click();
  await expect(cache).toContainText('250 GB');

  // A name being typed stays, and saving it does not take back what was named meanwhile.
  await app.visit('settings/screens');
  const attic = page.getByRole('textbox', { name: '192.0.2.10' });
  await attic.fill('Loft box');
  await other.api('POST', 'house/device', { addr: '192.0.2.11', name: 'Shed box' });
  await expect(page.getByRole('textbox', { name: '192.0.2.11' })).toHaveValue('Shed box');
  await expect(attic).toHaveValue('Loft box');
  await page.getByRole('button', { name: 'Save device names' }).click();
  await expect(page.getByRole('button', { name: 'Save device names' })).toHaveCount(0);
  const { names } = await other.api<{ names: { name: string }[] }>('GET', 'house');
  expect(names.map((n) => n.name).sort()).toEqual(['Loft box', 'Shed box']);
});
