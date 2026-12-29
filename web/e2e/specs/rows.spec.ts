/**
 * A row of a list: everything a pointer can do on it is in its menu, for a remote; on a narrow phone it still says which
 * channel, which program and when; and the sentence the search says to a screen reader is about what is shown.
 */
import type { Page } from '@playwright/test';
import { expect, test } from '../lib/test.ts';
import { film } from '../lib/catalog.ts';
import { frame } from '../lib/words.ts';
import type { App } from '../lib/app.ts';

// One answer is changed by the browser's routing, which a service worker would go round.
test.use({ serviceWorkers: 'block' });

/** Watched for a while, as far as the server can tell: a line in the history. */
async function watched(app: App, key: string): Promise<void> {
  const s = await app.api<{ id: string }>('POST', 'play', {
    target: { key },
    caps: { mse: true, maxHeight: 1080 },
    quality: 'auto',
  });
  // A beat counts for five seconds at most when it follows the last one at once.
  for (let seq = 1; seq <= 8; seq++)
    await app.api('POST', `play/${s.id}/beat`, { seq, pos: seq * 5, state: 'playing', played: 5, ahead: 30, drops: 0 });
  await app.api('DELETE', `play/${s.id}`);
}
const films = async (app: App, n: number) =>
  (await app.api<{ cards: { key: string; title: string }[] }>('GET', `browse/films?limit=${n}`)).cards;

const focused = (page: Page) => page.evaluate(() => document.activeElement?.textContent?.trim() ?? '');

test('with a remote, one entry of the history can be removed and brought back', async ({ app, panel }) => {
  await film(panel);
  const two = await films(app, 2);
  for (const c of two) await watched(app, c.key);
  const { page } = app;
  await page.addInitScript(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  await app.visit('library/history');
  const rows = page.getByRole('main').locator('a[data-item]');
  await expect(rows).toHaveCount(2);
  const gone = (await rows.first().textContent())!.trim();

  await rows.first().focus();
  await page.keyboard.press('.');
  const remove = page.getByRole('menuitem', { name: 'Remove from history' });
  await remove.focus();
  await page.keyboard.press('Enter');
  await expect(rows).toHaveCount(1);
  // The focus stands on the row that is left, not at the top of the page.
  await expect(rows.first()).toBeFocused();
  expect(await focused(page)).not.toBe(gone);

  await page.getByRole('button', { name: 'Undo', exact: true }).click();
  await expect(rows).toHaveCount(2);
});

test('a recent search is removed from its menu, with a way back', async ({ app }) => {
  const { page } = app;
  await page.evaluate(async () => {
    const boot = (await (await fetch('api/boot')).json()) as { profile: { id: string } };
    localStorage.setItem(`tl:recent:${boot.profile.id}`, '["harbor","lumen"]');
  });
  await page.reload();
  await expect(page.getByRole('main')).toBeVisible(); // before that nothing listens for a key
  await page.keyboard.press('/');
  const asked = (words: string) => app.searchPanel.getByRole('button', { name: words, exact: true });
  await asked('harbor').click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Remove from recent searches' }).click();
  await expect(asked('harbor')).toHaveCount(0);
  await expect(asked('lumen')).toBeFocused();
  await page.getByRole('button', { name: 'Undo', exact: true }).click();
  await expect(asked('harbor')).toBeVisible();
});

test('a search that led somewhere is offered again, and one that did not is not', async ({ app, panel }) => {
  const title = await film(panel);
  const { page } = app;
  await app.search('harb');
  await expect(app.searchPanel.getByRole('region', { name: frame.bestAnswer })).toBeVisible();
  await page.keyboard.press('Escape');
  await app.open(title);
  await page.reload();
  await expect(page.getByRole('main')).toBeVisible(); // before that nothing listens for a key
  await page.keyboard.press('/');
  await app.searchPanel.getByRole('searchbox').fill('');
  await expect(app.searchPanel.getByRole('button', { name: title, exact: true })).toBeVisible();
  await expect(app.searchPanel.getByRole('button', { name: 'harb', exact: true })).toHaveCount(0);
});

/** Those of which not every word is on the screen: ended by an ellipsis, or squeezed to nothing. */
const whole = (page: Page, selector: string) =>
  page
    .locator(selector)
    .evaluateAll((all) =>
      all
        .filter((el) => !el.clientWidth || el.scrollWidth > el.clientWidth + 1 || el.scrollHeight > el.clientHeight + 2)
        .map((el) => `${el.clientWidth}px: ${el.textContent!.trim()}`),
    );

test('on a narrow phone a row still says what it is', async ({ app, panel }) => {
  const title = await film(panel);
  const found = await app.api<{ top: { key: string } }>('GET', `search?q=${encodeURIComponent(title)}`);
  await watched(app, found.top.key);
  const guide = await app.api<{ channels: { key: string }[] }>('GET', 'guide?scope=mine&limit=3');
  for (const c of guide.channels) await app.api('PUT', `favorites/${encodeURIComponent(c.key)}`);
  const first = encodeURIComponent(guide.channels[0]!.key);
  await app.api('PUT', `channels/${first}`, { name: 'Harbor World Documentary' });
  const week = await app.api<{ events: { home?: { key?: string } }[] }>('GET', 'events?when=week');
  await app.api('PUT', `follows/${encodeURIComponent(week.events.find((e) => e.home?.key)!.home!.key!)}`);

  const { page } = app;
  // A team with a long name: the names of the demo catalog are all short.
  await page.route(/\/api\/library$/, async (route) => {
    const answer = await route.fetch();
    const json = (await answer.json()) as { teams: { name: string }[] };
    for (const t of json.teams) t.name = `${t.name} International Athletic Association`;
    await route.fulfill({ response: answer, json });
  });
  for (const width of [390, 320]) {
    await page.setViewportSize({ width, height: 844 });
    await app.visit('library/history');
    await expect(page.getByRole('main').locator('a[data-item]')).toHaveCount(1);
    expect(await whole(page, 'main a[data-item] .t-label'), `history at ${width}`).toEqual([]);
    // The seven days of its chart stay in their card.
    const past = await page.getByRole('region', { name: 'Watched in the last seven days' }).evaluate((card) => {
      const edge = card.getBoundingClientRect().right - parseFloat(getComputedStyle(card).paddingRight);
      return Math.max(...[...card.querySelectorAll('li')].map((d) => d.getBoundingClientRect().right)) - edge;
    });
    expect(past, `the chart at ${width}`).toBeLessThanOrEqual(1);
    await expect(page.getByRole('button', { name: /^Remove .* from history$/ })).toBeVisible();

    await app.visit('library/favorites');
    await expect(page.getByRole('main').locator('a[data-item]')).toHaveCount(3);
    expect(await whole(page, 'main a[data-item] .t-label'), `favorites at ${width}`).toEqual([]);
    // And no logo lies over a name: it has the width its column has, not the one it was drawn for.
    const over = await page
      .getByRole('main')
      .locator('a[data-item]')
      .evaluateAll(
        (rows) =>
          rows.filter(
            (row) =>
              row.querySelector('.art-box > *')!.getBoundingClientRect().right >
              row.querySelector('.words')!.getBoundingClientRect().left,
          ).length,
      );
    expect(over, `logos over names at ${width}`).toBe(0);

    await app.visit(`channel/${first}`);
    const days = page.getByRole('region', { name: 'Schedule' });
    await expect(days.locator('button[data-item]').first()).toBeVisible();
    expect(await whole(page, 'main h1'), `the channel's name at ${width}`).toEqual([]);
    expect(await whole(page, 'main button[data-item] .name > .cut'), `the schedule at ${width}`).toEqual([]);

    await app.visit('library/teams');
    await expect(page.getByRole('button', { name: /^Stop following/ })).toBeInViewport({ ratio: 1 });
    const wide = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
    expect(wide, `teams at ${width} are wider than the phone`).toBeLessThanOrEqual(0);
  }
});

test('why a recording is incomplete or was missed can be read on every screen', async ({ app }) => {
  const guide = await app.api<{ channels: { key: string }[] }>('GET', 'guide?scope=mine&limit=1');
  const start = Math.floor(Date.now() / 1000) + 86_400;
  const booked = { channel: guide.channels[0]!.key, start, stop: start + 1800, title: 'Porch Hour' };
  await app.api('POST', 'recordings', booked);
  const short = 'Starts 30 minutes late. Ends 60 minutes early. Stopped at 10:00 PM.';
  const never = 'Your server was turned off for the whole of this program, so nothing of it was recorded.';

  const { page } = app;
  // Both states take hours to come about on a real server: the answer is changed on its way here.
  await page.route(/\/api\/library$/, async (route) => {
    const answer = await route.fetch();
    const json = (await answer.json()) as { recordings: { id: number; state: string; note?: string }[] };
    const [one] = json.recordings;
    json.recordings = [
      { ...one!, state: 'partial', note: short },
      { ...one!, id: one!.id + 1, state: 'missed', note: never },
    ];
    await route.fulfill({ response: answer, json });
  });
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: 844 });
    await app.visit('library/recordings');
    for (const why of [short, never]) {
      const said = page.getByRole('main').getByText(why);
      await expect(said, `at ${width}`).toBeVisible();
      expect(await said.evaluate((el) => el.scrollWidth - el.clientWidth), `cut at ${width}`).toBeLessThanOrEqual(1);
    }
  }
});

test('the search says what it shows, also when one kind of thing is chosen', async ({ app }) => {
  const found = await app.api<{ top: { kind: string }; groups: { id: string }[] }>('GET', 'search?q=the');
  expect(found.top.kind, 'the best answer is no channel').not.toBe('channel');
  expect(found.groups.map((g) => g.id)).toContain('channels');
  await app.search('the');
  const said = app.searchPanel.getByRole('status');
  await expect(said).toHaveText(/^\d+ results?\. .+ is first\.$/);
  await app.searchPanel.getByRole('radio', { name: /^Channels/ }).click();
  await expect(app.searchPanel.getByRole('region', { name: 'Top result' })).toHaveCount(0);
  await expect(said).toHaveText(/^\d+ results? in Channels\.$/);
});
