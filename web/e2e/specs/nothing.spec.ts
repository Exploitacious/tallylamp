/**
 * A page says that there is nothing only when the server has said so, and says why only what it knows: for a child,
 * whose few shows fill no shelf, and for somebody whose languages the provider has next to nothing in.
 */
import type { Page } from '@playwright/test';
import { expect, test } from '../lib/test.ts';
import type { App } from '../lib/app.ts';
import { literal } from '../lib/catalog.ts';

// The answers are held back and looked at, which a service worker would take out of sight.
test.use({ serviceWorkers: 'block' });

const SIZES = [
  { name: 'desk', width: 1440, height: 900, tv: false },
  { name: 'phone', width: 390, height: 844, tv: false },
  { name: 'tv', width: 1920, height: 1080, tv: true },
];

async function look(page: Page, size: (typeof SIZES)[number]) {
  await page.setViewportSize(size);
  await page.evaluate((tv) => {
    const had = JSON.parse(localStorage.getItem('tl-look') ?? '{"theme":"dark","density":"auto"}') as object;
    localStorage.setItem('tl-look', JSON.stringify({ ...had, tv }));
  }, size.tv);
}

const prefs = async (app: App, change: Record<string, unknown>) =>
  app.api('PUT', 'prefs', { ...(await app.api<object>('GET', 'prefs')), ...change });

const names = async (app: App, shelf: 'films' | 'shows') =>
  (await app.api<{ cards: { title: string }[] }>('GET', `browse/${shelf}?limit=60`)).cards.map((c) => c.title);

/** Every heading that says something is not there: what an empty page puts up. */
const missing = (page: Page) => page.getByRole('main').getByRole('heading', { name: /^(No |Nothing )/ });

test('a child sees the few shows there are for them, on every size and in both themes', async ({
  app,
  otherScreen,
}) => {
  test.setTimeout(200_000);
  await app.addPerson('June', 'kid', 'kids');
  const june = await otherScreen("June's desk", 'desktop', 'June');
  const shows = await names(june, 'shows');
  expect(shows.length, 'the demo catalog has a few shows for a young child').toBeGreaterThan(0);
  const { page } = june;
  const main = page.getByRole('main');
  for (const theme of ['dark', 'light'] as const)
    for (const size of SIZES) {
      await prefs(june, { theme });
      await look(page, size);
      await june.visit('shows');
      // The count above and the shows under it agree.
      await expect(main.getByRole('link', { name: literal(`Everything ${shows.length}`) })).toBeVisible();
      await expect(main.getByRole('link', { name: `See all ${shows.length} shows` })).toBeVisible();
      // A shelf draws what is in sight and a little more: across a desk that is all of them.
      for (const show of size.name === 'desk' ? shows : shows.slice(0, 2))
        await expect(
          main.getByRole('link', { name: literal(show) }).first(),
          `${show} on a ${size.name}`,
        ).toBeVisible();
      await expect(missing(page), `on a ${size.name}, ${theme}`).toHaveCount(0);
    }
});

test('a child is not told that the provider lists no games, when there are some for others', async ({
  app,
  otherScreen,
}) => {
  await app.addPerson('June', 'kid', 'kids');
  const all = await app.api<{ events: object[] }>('GET', 'events?when=week');
  expect(all.events.length, 'the demo provider lists games').toBeGreaterThan(0);
  const june = await otherScreen("June's desk", 'desktop', 'June');
  await june.visit('events');
  const main = june.page.getByRole('main');
  await expect(main.getByRole('heading', { name: 'No games today' })).toBeVisible();
  await expect(main.getByText('Only games this profile may watch appear here.')).toBeVisible();
  await expect(main.getByText(/provider lists them/)).toHaveCount(0);
});

test('a sport with no games today is not said to mean that there are no games', async ({ app }) => {
  const sports = (await app.api<{ sports: { id: string }[] }>('GET', 'events?when=week')).sports;
  const today = (await app.api<{ sports: { id: string }[] }>('GET', 'events?when=today')).sports.map((s) => s.id);
  const gone = sports.find((s) => !today.includes(s.id));
  expect(gone, 'the demo provider has a sport that is on this week and not today').toBeTruthy();
  await app.visit(`events?sport=${gone!.id}`);
  const main = app.page.getByRole('main');
  await expect(main.getByRole('heading', { name: /today in this sport/ })).toBeVisible();
  await main.getByRole('button', { name: 'Show all sports' }).click();
  await expect(missing(app.page)).toHaveCount(0);
});

test('with a language the provider has nothing in, each page says that and no more', async ({ app }) => {
  test.setTimeout(150_000);
  const [film] = await names(app, 'films');
  await prefs(app, { languages: ['fi'], follow: 'spoken' });
  const { page } = app;
  const main = page.getByRole('main');

  await app.visit('movies');
  await expect(main.getByRole('heading', { name: 'No movies found' })).toBeVisible();
  await expect(main.getByRole('link', { name: 'Show all languages' })).toBeVisible();

  // Nothing is still loading: what is empty is empty because of the language.
  await app.visit('');
  await expect(main.getByRole('heading', { name: 'Nothing to show yet' })).toBeVisible();
  await expect(main.getByText(/as they load/)).toHaveCount(0);
  await expect(main.getByRole('link', { name: 'Browse all channels' })).toBeVisible();

  await app.visit('guide');
  await expect(main.getByRole('heading', { name: 'No channels in your languages' })).toBeVisible();
  await expect(main.getByText(/provider has no channels/)).toHaveCount(0);
  await main.getByRole('button', { name: 'Show other languages' }).click();
  await expect(missing(page)).toHaveCount(0);

  // The guide of a phone is a list of its own, with its own words.
  await page.setViewportSize({ width: 390, height: 844 });
  await app.visit('guide');
  await expect(main.getByRole('heading', { name: 'No channels in your languages' })).toBeVisible();
  await main.getByRole('button', { name: 'Show other languages' }).click();
  await expect(missing(page)).toHaveCount(0);
  await page.setViewportSize({ width: 1440, height: 900 });

  await app.visit(`search?q=${encodeURIComponent(film!)}`);
  await expect(page.getByRole('heading', { name: /^No results for .* in your languages$/ })).toBeVisible();

  // What there is to choose from is nothing, which is no reason to say that it is still on its way.
  await app.visit('settings/likes');
  await expect(main.locator('[data-setting="watched-genres"]')).toBeVisible();
  await expect(main.locator('[data-setting="picker"]')).toHaveCount(0);
});

test('nothing is said to be missing before the server has answered', async ({ app }) => {
  test.setTimeout(150_000);
  const { page } = app;
  // What this device keeps from a visit with nothing to show.
  await prefs(app, { languages: ['fi'], follow: 'spoken' });
  await app.visit('movies');
  await expect(missing(page)).toHaveCount(1);
  await app.visit('');
  await expect(missing(page)).toHaveCount(1);
  await prefs(app, { languages: ['en'], follow: 'read' });

  let let_go: () => void;
  const held = new Promise<void>((done) => (let_go = done));
  await page.route(/\/api\/(home|shelves|browse|events|guide)\b/, async (route) => {
    await held;
    await route.continue();
  });
  for (const path of ['', 'movies', 'shows', 'events', 'guide', 'movies/all']) {
    await app.visit(path);
    await expect(page.getByRole('main')).toBeVisible();
    // Long enough for what the device keeps to be read and drawn.
    await page.waitForTimeout(1_000);
    await expect(missing(page), `/${path}, before the answer`).toHaveCount(0);
  }
  let_go!();
  await app.visit('movies');
  await expect(page.getByRole('main').getByRole('link', { name: /^See all/ })).toBeVisible();
  await expect(missing(page)).toHaveCount(0);
});
