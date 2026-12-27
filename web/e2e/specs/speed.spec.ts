/**
 * What makes the app quick, counted instead of timed, so that it holds on a busy machine: how often it asks, what it loads, and what it
 * writes into the page. The times themselves: docs/PERFORMANCE.md.
 */
import type { Page } from '@playwright/test';
import { expect, test } from '../lib/test.ts';

const path = (url: string) => new URL(url).pathname;
/** Home is on screen: something leads it, and it can be pressed. */
const lead = (page: Page) => page.locator('main .lead [data-fk=lead]');

test('opening again asks once and loads nothing it does not need', async ({ app }) => {
  const { page } = app;
  // Somebody the house knows a little: a newcomer is asked what they like, which loads more.
  const films = await app.api<{ cards: { key: string }[] }>('GET', 'browse/films?limit=6');
  for (const c of films.cards) await app.api('PUT', `taste/${c.key}`, { verdict: 'more' });
  await page.goto(app.url);
  await expect(lead(page)).toBeVisible();
  for (const lean of [false, true]) {
    await page.evaluate((lean) => {
      const look = JSON.parse(localStorage.getItem('tl-look') ?? '{}') as object;
      localStorage.setItem('tl-look', JSON.stringify({ ...look, lean, tv: lean }));
    }, lean);
    const asked: string[] = [];
    const note = (r: { url(): string }) => asked.push(path(r.url()));
    page.on('request', note);
    await page.reload();
    await expect(lead(page)).toBeVisible();
    await page.waitForTimeout(2500);
    page.off('request', note);
    const answers = asked.filter((p) => p.startsWith('/api/'));
    expect(answers.sort(), lean ? 'a weak screen' : 'a strong one').toEqual(['/api/boot', '/api/stream']);
    const scripts = asked.filter((p) => p.endsWith('.js') && p.includes('/assets/'));
    expect(scripts, 'the frame and Home are one file').toHaveLength(1);
  }
  // Later, with nothing to do: a weak screen gets the player ready and stops there.
  const later: string[] = [];
  page.on('request', (r) => later.push(path(r.url())));
  await page.waitForTimeout(9000);
  expect(later.filter((p) => /Guide-|Movies-|Library-|Sheet-.*js/.test(p) && !/Conflict|\/Sheet-/.test(p))).toEqual([]);
});

test('Home is there before anybody has answered, and says nothing old as if it were now', async ({ app }) => {
  const { page } = app;
  await page.goto(app.url);
  await expect(lead(page)).toBeVisible();
  const title = await page.locator('#lead-title').innerText();
  // What was kept says that somebody else has the line. That was true once.
  await page.evaluate(() => {
    const key = Object.keys(localStorage).find((k) => k.endsWith(':screen:boot'))!;
    const kept = JSON.parse(localStorage.getItem(key)!) as { v: { line: object } };
    kept.v.line = {
      state: 'busy',
      say: 'An old story.',
      where: 'Attic',
      card: { key: 'c:x', kind: 'channel', title: 'Yesterday' },
    };
    localStorage.setItem(key, JSON.stringify(kept));
  });
  // Nothing of the server gets through any more, except the app itself.
  await page.context().route('**/api/**', () => undefined); // it hangs, which is worse than a refusal
  await page.reload();
  await expect(page.locator('#lead-title')).toHaveText(title);
  await expect(page.locator('header .lamp')).not.toContainText('Yesterday', { timeout: 2000 });
});

test('the hours of the guide move without a write to the page', async ({ app }) => {
  const { page } = app;
  await page.goto(`${app.url}/guide`);
  const grid = page.locator('.grid');
  await expect(grid.locator('.row .title').first()).toBeVisible();
  await page.waitForTimeout(1500);
  const steps = await grid.evaluate(async (el) => {
    const frame = () => new Promise((done) => requestAnimationFrame(() => setTimeout(done)));
    const seen = new MutationObserver(() => undefined);
    seen.observe(el, { subtree: true, childList: true, attributes: true, characterData: true });
    const writes: number[] = [];
    for (let i = 0; i < 9; i++) {
      el.scrollLeft += 20;
      await frame();
      await frame();
      writes.push(seen.takeRecords().length);
    }
    return writes;
  });
  // The first step makes the titles that will be cut stay in sight; after it the browser only moves what is there.
  const quiet = steps.slice(1).filter((n) => n === 0).length;
  expect(quiet, `writes in each step: ${steps.join(', ')}`).toBeGreaterThanOrEqual(5);
});

test('going on from Home does not start the app again', async ({ app }) => {
  const { page } = app;
  const problems: string[] = [];
  page.on('pageerror', (e) => problems.push(String(e)));
  await page.goto(app.url);
  await expect(lead(page)).toBeVisible();
  for (const place of ['Guide', 'Movies', 'Home', 'Library']) {
    await page.getByRole('navigation', { name: 'Main menu' }).getByRole('link', { name: place }).click();
    await expect(page.locator('main h1')).toHaveText(new RegExp(place, 'i'));
  }
  // Back while a page is still on its way: it does not come after all.
  await page.route('**/assets/Events-*.js', async (r) => {
    await new Promise((done) => setTimeout(done, 1500));
    await r.continue();
  });
  await page.getByRole('navigation', { name: 'Main menu' }).getByRole('link', { name: 'Events' }).click();
  await page.goBack();
  await page.waitForTimeout(2000);
  await expect(page.locator('main h1')).toHaveText(/Library/);
  await page.unroute('**/assets/Events-*.js');

  const back = await page.evaluate(() => history.length);
  await page.goBack();
  await expect(page.locator('main h1')).toHaveText(/Home/);
  expect(await page.evaluate(() => history.length)).toBe(back);
  expect(problems).toEqual([]);
});
