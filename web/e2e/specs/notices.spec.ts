/**
 * A notice and its Undo stay in reach while a sheet or menu is open, and lie on nothing that can be pressed in it: on a
 * phone, and on a small one with the browser's text at 200%.
 */
import type { Page } from '@playwright/test';
import { expect, test } from '../lib/test.ts';
import { waitForPicture } from '../lib/picture.ts';
import { type Shape, shaped } from '../lib/shape.ts';

test.use({ serviceWorkers: 'block' });

const shapes: Shape[] = [
  { width: 390, height: 844, touch: true },
  { width: 320, height: 640, text: 32, touch: true },
];

/** What can be pressed in the open sheet or menu and has a notice over some of it. */
const covered = (page: Page) =>
  page.evaluate(() => {
    const open = [...document.querySelectorAll('dialog[open]')].at(-1)!;
    const notices = document.querySelector('.notices')!;
    const all = [...open.querySelectorAll('button, a[href], input, [tabindex="0"]')];
    return all
      .filter((el) => !notices.contains(el))
      .filter((el) => {
        const r = el.getBoundingClientRect();
        return [0.05, 0.5, 0.95].some((x) =>
          [0.1, 0.5, 0.9].some((y) => {
            const at = document.elementFromPoint(r.left + r.width * x, r.top + r.height * y);
            return !!at && notices.contains(at);
          }),
        );
      })
      .map((el) => el.textContent!.trim() || el.getAttribute('aria-label'));
  });

for (const shape of shapes) {
  test(`a notice leaves a sheet and a menu to be pressed, ${shape.width} wide`, async ({ browser, app, mistakes }) => {
    const page = await shaped(browser, app, shape, mistakes);
    const press = (name: RegExp) =>
      // A notice may lie on the page's own button: that is the page's, and it can be scrolled.
      page
        .getByRole('main')
        .getByRole('button', { name })
        .first()
        .evaluate((b: HTMLElement) => b.click());
    const listed = async () => (await app.api<{ watchlist: unknown[] }>('GET', 'library')).watchlist.length;

    // A sheet that asks something, opened while the notice is up.
    await app.api('PUT', 'watchlist/m:small-hours-in-vell-2019');
    await page.goto(`${app.url}/title/m%3Asmall-hours-in-vell-2019`);
    await press(/watchlist/i);
    await expect(page.getByRole('status').getByText(/Removed Small Hours/)).toBeVisible();
    await press(/^play$/i);
    const sheet = page.getByRole('dialog', { name: 'This may be another movie' });
    await expect(sheet).toBeVisible();
    await expect.poll(() => covered(page)).toEqual([]);
    const undo = page.getByRole('button', { name: 'Undo' });
    await expect(undo).toBeInViewport({ ratio: 1 });
    await undo.click();
    await expect.poll(listed).toBe(1);

    // A menu from the foot of the window, under one notice and then under two.
    await page.goto(`${app.url}/movies`);
    const cards = page.getByRole('main').locator('a[href*="/title/"]');
    for (const n of [0, 1, 2]) {
      // As a long press does it: an earlier notice may lie on this card, which is the page's and can be scrolled.
      await cards.nth(n).dispatchEvent('contextmenu', { clientX: 100, clientY: 300 });
      const mark = page.getByRole('menuitem', { name: /mark as watched/i });
      await expect(mark).toBeVisible();
      await expect.poll(() => covered(page), `under ${n} notices`).toEqual([]);
      if (n) await expect(undo.last()).toBeInViewport({ ratio: 1 });
      await mark.click();
      await expect(page.getByRole('dialog')).toHaveCount(0);
    }
  });
}

// Large text on a small phone, over the small picture and the tabs: little is left above them, and a sentence that
// stood a word to a line began above the window.
test('a notice over the small picture is whole in the window at large text', async ({ browser, app, mistakes }) => {
  const page = await shaped(browser, app, { width: 320, height: 640, text: 32, touch: true }, mistakes);
  await app.api('PUT', 'watchlist/m:small-hours-in-vell-2019');
  await page.goto(`${app.url}/title/m%3Athe-tin-meridian-2019`);
  await page
    .getByRole('main')
    .getByRole('button', { name: /^play$/i })
    .click();
  await waitForPicture(page);
  await page.goBack();
  await expect(page.getByRole('region', { name: 'Mini player' })).toBeVisible();
  await page.evaluate(() => {
    history.pushState(null, '', '/title/m%3Asmall-hours-in-vell-2019');
    dispatchEvent(new PopStateEvent('popstate'));
  });
  await expect(page.getByRole('heading', { level: 1, name: 'Small Hours in Vell' })).toBeVisible();
  await page
    .getByRole('main')
    .getByRole('button', { name: /watchlist/i })
    .first()
    .evaluate((b: HTMLElement) => b.click());
  await expect(page.getByRole('status').getByText(/Removed Small Hours/)).toBeInViewport({ ratio: 1 });
  await expect(page.getByRole('button', { name: 'Undo' })).toBeInViewport({ ratio: 1 });
});

// Under the title of the list of versions there is room for less than the sentence: it is read from its beginning.
test('a sentence with nothing to press is read from its first words where a sheet leaves little room', async ({
  browser,
  app,
  mistakes,
}) => {
  await app.addPerson('Mila', 'kid', 'family');
  const { profiles } = await app.api<{ profiles: { id: string; name: string }[] }>('GET', 'boot');
  const page = await shaped(browser, app, { width: 320, height: 640, text: 32, touch: true }, mistakes);
  const asMila = { id: profiles.find((p) => p.name === 'Mila')!.id };
  await page.context().request.post(`${app.url}/api/profile`, { headers: { Origin: app.url }, data: asMila });
  await page.goto(app.url);
  await expect(page.getByRole('heading', { level: 1, name: 'Home' })).toBeAttached();
  await page.evaluate(() => {
    history.pushState(null, '', '/title/m%3Athe-tin-meridian-2019');
    dispatchEvent(new PopStateEvent('popstate'));
  });
  await page
    .getByRole('main')
    .getByRole('button', { name: /2 versions/i })
    .evaluate((b: HTMLElement) => b.click());
  await page
    .getByRole('dialog', { name: 'Versions' })
    .getByRole('button', { name: /instead of/i })
    .evaluate((b: HTMLElement) => b.click());
  const said = page.locator('.notices p').last();
  await expect(said).toHaveText('This may be another movie. An adult can play it.');
  await expect
    .poll(() =>
      said.evaluate((p) => p.getBoundingClientRect().top >= p.closest('.notices')!.getBoundingClientRect().top - 1),
    )
    .toBe(true);
});
