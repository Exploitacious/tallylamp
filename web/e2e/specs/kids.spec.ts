/** T4: a child reaches only what they are allowed, on every way there is to it. */
import { expect, test } from '../lib/test.ts';
import { waitForPicture } from '../lib/picture.ts';
import { literal, news } from '../lib/catalog.ts';

test('a child finds and plays their own things, and nothing else', async ({ app, otherScreen, panel }) => {
  const ids = await panel.channelIds(news.rows);
  const grown = await app.api<{ rows: unknown[]; total: number }>('GET', 'guide?scope=mine&limit=5');
  await app.addPerson('Theo', 'kid', 'kids');
  const theo = await otherScreen("Theo's tablet", 'tablet', 'Theo');

  await theo.search(news.name);
  await expect(theo.searchPanel.getByRole('heading', { name: /^No results for/ })).toBeVisible();
  await theo.page.keyboard.press('Escape');
  await theo.page.waitForTimeout(500); // the search's step in the browser's history is on its way out

  // By its address it is not there either, and nothing opens at the provider.
  const key = `c:us:${news.name.toLowerCase().replace(' ', '-')}`;
  await theo.page.goto(`${theo.url}/watch/${encodeURIComponent(key)}`);
  await expect(theo.says(/ask an adult/i)).toBeVisible();
  expect(await panel.ours()).toEqual([]);
  expect(ids.length).toBeGreaterThan(0);

  // Their own channels are there, and play.
  const guide = await theo.api<{ total: number; channels: { name: string }[] }>('GET', 'guide?scope=mine&limit=50');
  expect(guide.total).toBeGreaterThan(0);
  expect(guide.total).toBeLessThan(grown.total);
  await theo.page.goto(theo.url);
  await theo.enter(guide.channels[0]!.name);
  await waitForPicture(theo.page);

  // The lamp on their screen says nothing about what a grown-up watches.
  await theo.close();
  await app.watch(news.name);
  await expect(theo.page.getByText(literal(news.name))).toHaveCount(0);

  // Settings of the house are not theirs, and leaving the profile on a shared screen takes a PIN.
  await theo.page.goto(`${theo.url}/settings`);
  // Their own places first: a page that is not there yet has no Connection on it either.
  const places = theo.page.getByRole('main').getByRole('navigation');
  await expect(places.locator('a[href$="/settings/you"]')).toBeVisible();
  await expect(places.locator('a[href$="/settings/connection"]')).toHaveCount(0);
  await theo.page.getByRole('button', { name: /^Theo: profiles/ }).click();
  await theo.sheet.getByRole('button', { name: /Sam/ }).click();
  await expect(theo.says(/PIN/)).toBeVisible();
});

test("wrong PINs on a child's screen do not lock the grown-up out elsewhere", async ({ app, otherScreen }) => {
  await app.addPerson('Theo', 'kid', 'kids');
  const theo = await otherScreen("Theo's tablet", 'tablet', 'Theo');
  const { profiles } = await app.api<{ profiles: { id: string; name: string }[] }>('GET', 'boot');
  const sam = profiles.find((p) => p.name === 'Sam')!.id;
  const tries = async (on: typeof app, pin: string) => {
    const res = await on.page.context().request.post(`${on.url}/api/profile`, {
      headers: { Origin: on.url },
      data: { id: sam, pin },
    });
    return `${res.status()} ${await res.text()}`;
  };
  for (let i = 0; i < 4; i++) expect(await tries(theo, '0000')).toMatch(/^403 .*Incorrect PIN/);
  expect(await tries(theo, '0000')).toMatch(/^429 .*Too many incorrect PIN attempts\. Try again on this device/);
  expect(await tries(theo, '2468')).toMatch(/^429/);
  // The living room, a moment later.
  const sofa = await otherScreen('Sofa', 'desktop', 'Theo');
  expect(await tries(sofa, '2468')).toMatch(/^200/);
});

test('a child who is refused lands somewhere alive', async ({ app, otherScreen }) => {
  await app.addPerson('Theo', 'kid', 'kids');
  await app.watch(news.name);
  const theo = await otherScreen("Theo's tablet", 'tablet', 'Theo');
  const guide = await theo.api<{ channels: { key: string; name: string }[] }>('GET', 'guide?scope=mine&limit=5');
  // From an address, so there is nothing of ours behind the player.
  await theo.page.goto(`${theo.url}/watch/${encodeURIComponent(guide.channels[0]!.key)}`);
  await expect(theo.sheet).toContainText('Sam is watching something on Desk');
  await theo.choose(/ask to switch/i);
  await app.question.getByRole('button', { name: /keep watching/i }).click();
  await expect(theo.sheet).toContainText('Sam is still watching.');
  await expect(theo.sheet.getByRole('button', { name: /notify me when available/i })).toBeVisible();
  await theo.page.keyboard.press('Escape');
  await expect(theo.page.getByRole('main').getByRole('heading', { level: 1, name: 'Home' })).toBeAttached();
  await expect(theo.page.locator('a.tile').first()).toBeVisible();
  await theo.page.waitForTimeout(500); // the sheet's step in the browser's history is on its way out

  // Sam takes the line for something else while Theo watches: he hears who, and not what.
  await app.api('POST', 'line/stop', {});
  await expect(app.says(/turned it off/)).toBeVisible();
  await app.page.goto(app.url); // which is no reason to start it again
  await theo.enter(guide.channels[0]!.name);
  await waitForPicture(theo.page);
  await app.enter(news.name);
  await app.choose(/^switch now/i);
  await expect(theo.says('Sam switched to something else. Your place is saved.')).toBeVisible({ timeout: 20_000 });
});

test("a grown-up's picture ends when a child takes the screen", async ({ app, panel }) => {
  await app.addPerson('Theo', 'kid', 'kids');
  await app.watch(news.name);
  await app.page.keyboard.press('Escape');
  await expect(app.small).toBeVisible();
  /** What the browser's own tools show of what was looked for and watched. */
  const kept = () =>
    app.page.evaluate(() =>
      [...Object.keys(localStorage), ...Object.keys(sessionStorage)].filter((k) =>
        /^tl(:recent:|-(shapes|tracks|left)$)/.test(k),
      ),
    );
  await expect.poll(kept).not.toEqual([]);
  await app.page.getByRole('button', { name: /^Sam: profiles/ }).click();
  await app.sheet.getByRole('button', { name: /Theo/ }).click();
  await expect(app.page.getByRole('button', { name: /^Theo: profiles/ })).toBeVisible();
  await expect(app.small).toHaveCount(0);
  await expect.poll(() => panel.ours(), { timeout: 20_000 }).toEqual([]);
  expect(await kept()).toEqual([]);
});
