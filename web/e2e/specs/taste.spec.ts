/** What somebody likes, and what their languages leave out: said once, it stays said, and nothing is out of reach. */
import { expect, test } from '../lib/test.ts';

interface Cards {
  cards: { key: string }[];
  held?: number;
}

test('“Not for me” takes a card off its shelf, also after a reload', async ({ app }) => {
  const { page } = app;
  const shelf = page
    .locator('section', { has: page.getByRole('heading', { name: 'New movies', exact: true }) })
    .first();
  const card = shelf.locator('a[data-fk]').first();
  await expect(card).toBeVisible();
  const key = (await card.getAttribute('data-fk'))!;

  await card.focus();
  await app.key('.'); // the card's menu
  await page.getByRole('menuitem', { name: 'Not for me' }).click();
  await expect(shelf.locator(`a[data-fk="${key}"]`)).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Undo' })).toBeVisible();

  // Reloaded before Undo has passed: what was said goes with the page.
  await page.reload();
  await expect
    .poll(async () => (await app.api<{ less: { key: string }[] }>('GET', 'taste')).less.map((c) => c.key))
    .toEqual([key]);
  await expect(shelf.locator('a[data-fk]').first()).toBeVisible();
  await expect(shelf.locator(`a[data-fk="${key}"]`)).toHaveCount(0);
});

test('a wall says what it left out, and “Show all languages” brings it', async ({ app }) => {
  const { page } = app;
  // A film the provider files as English that is spoken in Korean: the title page is where that is found out.
  const found = await app.api<{ top?: { key: string } }>('GET', 'search?q=paper+ferry');
  const key = found.top!.key;
  await expect
    .poll(async () => (await app.api<{ speech?: string }>('GET', `titles/${key}`)).speech ?? '')
    .toMatch(/^Korean/);
  const prefs = await app.api<object>('GET', 'prefs');
  await app.api('PUT', 'prefs', { ...prefs, follow: 'spoken' });
  await expect.poll(async () => (await app.api<Cards>('GET', 'browse/films?q=paper+ferry')).held ?? 0).toBe(1);

  await page.goto(`${app.url}/movies/all?q=paper+ferry`);
  const main = page.getByRole('main');
  const ferry = main.locator(`a[data-fk="${key}"]`);
  await expect(main.getByText('1 left out: not spoken in English')).toBeVisible();
  await expect(ferry).toHaveCount(0);
  await main.getByRole('button', { name: 'Show all languages' }).first().click();
  await expect(ferry).toBeVisible();
  await expect(main.getByText('Nothing is left out here.')).toBeVisible();
  await main.getByRole('button', { name: 'Only spoken in my languages' }).click();
  await expect(main.getByText('1 left out: not spoken in English')).toBeVisible();
  await expect(ferry).toHaveCount(0);
});

test('channels in other languages have a list of their own in the guide', async ({ app }) => {
  const { page } = app;
  const scopes = await app.api<{ id: string; count: number }[]>('GET', 'scopes');
  const count = scopes.find((s) => s.id === 'other-languages')?.count ?? 0;
  expect(count, 'the demo catalog has channels in French and Spanish').toBeGreaterThan(0);
  const names = async (scope: string) =>
    (await app.api<{ channels: { name: string }[] }>('GET', `guide?scope=${scope}&limit=100`)).channels.map(
      (c) => c.name,
    );
  const others = await names('other-languages');
  expect(await names('mine')).not.toContain(others[0]);

  await page.goto(`${app.url}/guide`);
  await page.getByRole('button', { name: /^Other languages/ }).click();
  await expect(page).toHaveURL(/\/guide\/other-languages$/);
  await expect(page.getByRole('main').getByText(others[0]!, { exact: true }).first()).toBeVisible();
});
