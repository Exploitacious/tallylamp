/**
 * What a kid may see is chosen by a grown-up in the app, and then held on every way there is to it on the kid's screen:
 * the walls, the search, the games, the guide, and an address typed by hand (AGENTS.md T4).
 */
import { expect, test } from '../lib/test.ts';
import { waitForPicture } from '../lib/picture.ts';
import { channelKey, news } from '../lib/catalog.ts';
import type { App } from '../lib/app.ts';

interface Card {
  key: string;
  title: string;
}
const browse = async (app: App, shelf: 'films' | 'shows', query = '') =>
  (await app.api<{ cards: Card[] }>('GET', `browse/${shelf}?limit=60${query}`)).cards;
const games = async (app: App) => (await app.api<{ events: Card[] }>('GET', 'events?when=week')).events;
const guide = async (app: App) =>
  (await app.api<{ channels: { key: string }[] }>('GET', 'guide?scope=mine&limit=500')).channels.map((c) => c.key);
const found = async (app: App, title: string) => {
  const r = await app.api<{ top?: Card; groups: { cards: Card[] }[] }>('GET', `search?q=${encodeURIComponent(title)}`);
  return [r.top, ...r.groups.flatMap((g) => g.cards)].filter(Boolean).map((c) => c!.title);
};
const reachable = async (app: App, path: string) =>
  (await app.page.context().request.get(`${app.url}/api/${path}`)).status();

/** The grown-up opens the kid in Settings and chooses. The form's third choice is what they may see. */
async function choose(app: App, kid: string, nth: 0 | 1) {
  await app.page.goto(`${app.url}/settings/people`);
  await app.page
    .locator('[data-setting="people"]')
    .getByRole('button', { name: new RegExp(`^${kid}`) })
    .click();
  const form = app.page.getByRole('dialog', { name: kid, exact: true });
  await form.getByRole('radiogroup').nth(2).getByRole('radio').nth(nth).click();
  await form.locator('footer').getByRole('button').last().click();
  await expect(app.page.locator('dialog[open]')).toHaveCount(0);
}

/**
 * Does something, waits for the server's answer about it and for it to be drawn. What is not on the page
 * means nothing before the page has what it was going to get.
 */
async function answered(app: App, path: string, does: () => Promise<unknown>) {
  const answer = app.page.waitForResponse((r) => r.url().includes(`/api/${path}`));
  await does();
  await answer;
  await app.page.waitForTimeout(500);
}

/** The wall of one kind, narrowed to one name: the links of that name on it. */
async function onWall(app: App, wall: 'movies' | 'shows', title: string) {
  const shelf = wall === 'movies' ? 'films' : 'shows';
  await answered(app, `browse/${shelf}`, () => app.page.goto(`${app.url}/${wall}/all?q=${encodeURIComponent(title)}`));
  return app.page.getByRole('main').getByRole('link', { name: new RegExp(title) });
}

/** The search's own page, with something typed into it: the lines that name it. */
async function searched(app: App, words: string) {
  await app.page.goto(app.url);
  await answered(app, 'search?', () => app.search(words));
  return app.searchPanel.getByText(words, { exact: true });
}

test('a kid sees on every way what was chosen for them, and more when more is chosen', async ({
  app,
  otherScreen,
  panel,
}) => {
  test.setTimeout(200_000);
  await app.addPerson('Theo', 'kid', 'family');
  await choose(app, 'Theo', 0); // kids' things
  const theo = await otherScreen("Theo's tablet", 'desktop', 'Theo');

  // Something a kid's choice leaves out and a family's does not: a horror film, a news channel, a game.
  const [film] = await browse(app, 'films', '&genre=horror');
  const [show] = await browse(app, 'shows', '&genre=crime');
  const [game] = await games(app);
  const channel = channelKey(news.name);
  expect(film && show && game, 'the demo catalog has a horror film, a crime show and a game').toBeTruthy();
  // A tile names the two sides apart, not the game in one line.
  const side = game!.title.split(/ (?:at|vs\.?) /)[0]!;
  const [own] = await browse(theo, 'films');
  expect(own, 'and something for kids').toBeTruthy();

  // The walls.
  await expect(await onWall(theo, 'movies', own!.title)).not.toHaveCount(0);
  await expect(await onWall(theo, 'movies', film!.title)).toHaveCount(0);
  await expect(await onWall(theo, 'shows', show!.title)).toHaveCount(0);
  expect((await browse(theo, 'films', '&genre=horror')).map((c) => c.key)).toEqual([]);

  // The search.
  await expect(await searched(theo, film!.title)).toHaveCount(0);
  expect(await found(theo, film!.title)).not.toContain(film!.title);
  await expect(await searched(theo, news.name)).toHaveCount(0);
  expect(await found(theo, news.name)).not.toContain(news.name);

  // The games and the guide.
  expect(await games(theo)).toEqual([]);
  await answered(theo, 'events', () => theo.page.goto(`${theo.url}/events/week`));
  await expect(theo.page.getByText(side, { exact: true })).toHaveCount(0);
  expect(await guide(theo)).not.toContain(channel);
  await answered(theo, 'guide', () => theo.page.goto(`${theo.url}/guide`));
  await expect(theo.page.getByText(news.name, { exact: true })).toHaveCount(0);

  // Addresses typed by hand. Nothing of it opens, and nothing is asked of the provider.
  await answered(theo, 'titles/', () => theo.page.goto(`${theo.url}/title/${film!.key}`));
  await expect(theo.page.getByRole('heading', { name: film!.title })).toHaveCount(0);
  expect(await reachable(theo, `titles/${film!.key}`)).toBeGreaterThanOrEqual(400);
  await answered(theo, 'channels/', () => theo.page.goto(`${theo.url}/channel/${channel}`));
  await expect(theo.page.getByRole('heading', { name: news.name })).toHaveCount(0);
  await answered(theo, 'play', () => theo.page.goto(`${theo.url}/watch/${channel}`));
  await expect(theo.page.getByRole('button').first()).toBeVisible(); // it says why, with a way on
  expect(await panel.ours()).toEqual([]);

  // The grown-up chooses everything for the family: the same screen has it, on the same ways.
  await choose(app, 'Theo', 1);
  await expect.poll(() => guide(theo)).toContain(channel);
  await expect(await onWall(theo, 'movies', film!.title)).not.toHaveCount(0);
  await expect(await searched(theo, news.name)).not.toHaveCount(0);
  expect((await games(theo)).length).toBeGreaterThan(0);
  await answered(theo, 'events', () => theo.page.goto(`${theo.url}/events/week`));
  await expect(theo.page.getByText(side, { exact: true }).first()).toBeVisible();
  await answered(theo, 'guide', () => theo.page.goto(`${theo.url}/guide`));
  await expect(theo.page.getByText(news.name, { exact: true }).first()).toBeVisible();
  await theo.page.goto(`${theo.url}/title/${film!.key}`);
  await expect(theo.page.getByRole('heading', { level: 1, name: film!.title })).toBeVisible();
  await theo.page.goto(`${theo.url}/watch/${channel}`);
  await waitForPicture(theo.page);
  expect(await panel.ours()).toHaveLength(1);
});
