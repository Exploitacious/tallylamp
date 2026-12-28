/**
 * What must stay whole where there is little room for it: on a narrow phone, on a TV, and with the browser's text set to twice
 * its size. Words are measured on the page itself: one that is ended by an ellipsis or squeezed to a sliver is not there.
 */
import type { Browser, Locator, Page } from '@playwright/test';
import { expect, listen, test } from '../lib/test.ts';
import { channelKey, news, other } from '../lib/catalog.ts';
import type { App } from '../lib/app.ts';
import * as words from '../lib/words.ts';

// One answer is changed by the browser's routing, which a service worker would go round.
test.use({ serviceWorkers: 'block' });

interface Shape {
  width: number;
  height: number;
  /** The browser's own text size in px: 16 as it comes, 32 at 200%. */
  text?: number;
  touch?: boolean;
}

/** The same sign-in in a window of its own shape. */
async function shaped(browser: Browser, app: App, shape: Shape, mistakes: string[]): Promise<Page> {
  const context = await browser.newContext({
    viewport: { width: shape.width, height: shape.height },
    storageState: await app.page.context().storageState(),
    serviceWorkers: 'block',
    ...(shape.touch ? { hasTouch: true, isMobile: true } : {}),
  });
  const page = await context.newPage();
  listen(page, mistakes);
  if (shape.text) {
    const chrome = await context.newCDPSession(page);
    await chrome.send('Page.enable');
    await chrome.send('Page.setFontSizes', { fontSizes: { standard: shape.text, fixed: 13 } });
  }
  return page;
}

/** Those of which not every word is shown, or which have less than `least` px for them. */
const cut = (all: Locator, least = 0) =>
  all.evaluateAll(
    (els, least) =>
      els
        .filter(
          (el) =>
            el.clientWidth < Math.max(1, least) ||
            el.scrollWidth > el.clientWidth + 1 ||
            el.scrollHeight > el.clientHeight + 2,
        )
        .map((el) => `${el.clientWidth}px: ${el.textContent!.trim()}`),
    least,
  );

test('at twice the text size the top bar and the tabs keep every button on the screen', async ({
  app,
  browser,
  mistakes,
}) => {
  for (const shape of [
    { width: 320, height: 640, text: 32, touch: true },
    { width: 390, height: 844, text: 32, touch: true },
    { width: 1280, height: 720, text: 32 },
    { width: 1440, height: 900, text: 32 },
    // And as it comes, where a desktop's window is at its narrowest.
    { width: 1000, height: 700 },
  ]) {
    const page = await shaped(browser, app, shape, mistakes);
    const at = `at ${shape.width}, text ${shape.text ?? 16}`;
    await page.goto(`${app.url}/library`);
    const bar = page.getByRole('banner');
    const controls = [
      bar.getByRole('button', { name: /profiles, appearance and settings/ }),
      bar.getByRole('button', { name: 'Search', exact: true }),
      bar.getByRole('button', { name: /Open Activity$/ }),
      ...(await page.getByRole('navigation', { name: 'Main menu' }).getByRole('link').all()),
    ];
    // A hundredth for the rounding of a shared row.
    for (const c of controls) await expect(c, at).toBeInViewport({ ratio: 0.99 });
    // The name is drawn: squeezed, it is a smear.
    const name = (await bar.getByRole('img', { name: 'Tallylamp' }).boundingBox())!;
    expect(name.width, `the app's name ${at}`).toBeGreaterThan(90);
    const sticks = await page.evaluate(
      (w) =>
        [...document.querySelectorAll('body *')]
          .filter((el) => el.getBoundingClientRect().right > w + 1 && !el.closest('nav:not(.tabs)'))
          .slice(0, 6)
          .map((el) => `${el.tagName}.${el.className} ${Math.round(el.getBoundingClientRect().right)}`),
      shape.width,
    );
    expect(sticks, `past the edge ${at}`).toEqual([]);
    if (shape.touch) {
      // A tab's word either fits its tab or is not drawn: it never runs into the next one.
      const run = await page
        .locator('nav.tabs a')
        .evaluateAll((all) =>
          all
            .filter((a) => getComputedStyle(a).overflowX !== 'hidden' && a.scrollWidth > a.clientWidth)
            .map((a) => a.textContent!.trim()),
        );
      expect(run, `tabs ${at}`).toEqual([]);
    }
    await page.context().close();
  }
});

test("a program's name keeps its width on a narrow phone and at large text", async ({ app, browser, mistakes }) => {
  const channel = channelKey(other.name);
  await app.api('PUT', `favorites/${encodeURIComponent(channel)}`);
  for (const shape of [
    { width: 320, height: 640, touch: true },
    { width: 390, height: 844, text: 32, touch: true },
    { width: 1440, height: 900, text: 32 },
    { width: 1280, height: 720, text: 32 },
  ]) {
    const page = await shaped(browser, app, shape, mistakes);
    const at = `at ${shape.width}, text ${shape.text ?? 16}`;
    await page.goto(`${app.url}/channel/${channel}`);
    const rows = page.getByRole('region', { name: 'Schedule' }).locator('button[data-item]');
    await expect(rows.first()).toBeVisible();
    expect(await cut(rows.locator('.name > .cut')), `the schedule ${at}`).toEqual([]);
    const column = await rows.locator('.words').evaluateAll((all) => Math.min(...all.map((el) => el.clientWidth)));
    expect(column, `the names' column ${at}`).toBeGreaterThanOrEqual(130);
    expect(await cut(page.getByRole('main').getByRole('heading', { level: 1 })), `the channel ${at}`).toEqual([]);
    if (shape.width < 1000) {
      await page.goto(`${app.url}/guide`);
      const names = page.getByRole('main').locator('[data-item] .words');
      await expect(names.first()).toBeVisible();
      const narrow = await names.evaluateAll((all) => all.map((el) => el.clientWidth).filter((w) => w < 150));
      expect(narrow, `the guide's list ${at}`).toEqual([]);
      await page.goto(`${app.url}/library/favorites`);
      const favorite = page.getByRole('main').locator('a[data-item]').first();
      await expect(favorite).toBeVisible();
      expect(await cut(favorite.locator('.t-label')), `favorites ${at}`).toEqual([]);
      const room = await favorite.locator('.words').evaluate((el) => el.clientWidth);
      expect(room, `favorites ${at}`).toBeGreaterThanOrEqual(130);
    }
    await page.context().close();
  }
});

test('a followed team keeps its whole name on the lead card of a TV', async ({ app }) => {
  const { page } = app;
  const week = await app.api<{ events: { key: string; title: string; away?: { name: string } }[] }>(
    'GET',
    'events?when=week',
  );
  const game = week.events.find((e) => e.away && e.away.name.length > 18)!;
  const long = `${game.away!.name} and District`;
  const card = { ...game, kind: 'event', away: { ...game.away, name: long }, play: { key: game.key } };
  // Home's answer comes by itself, or along with the start one.
  await page.route(/\/api\/(home|boot)(\?|$)/, async (route) => {
    const answer = await route.fetch();
    const json = (await answer.json()) as { lead?: object; home?: { lead: object } };
    const home = route.request().url().includes('/home') && !route.request().url().includes('/boot') ? json : json.home;
    if (home) home.lead = { card, reason: 'Your team is playing', action: 'Watch' };
    await route.fulfill({ response: answer, json });
  });
  await page.addInitScript(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  for (const [width, height] of [
    [960, 540],
    [1280, 720],
    [1920, 1080],
  ] as const) {
    await page.setViewportSize({ width, height });
    await app.visit('');
    const card = page.getByRole('region').filter({ has: page.locator('#lead-title') });
    await expect(card.getByText(long)).toBeVisible();
    expect(await cut(card.locator('.side')), `at ${width}`).toEqual([]);
    // And the card still holds all of its words and buttons.
    for (const what of [card.getByText('Your team is playing'), card.getByRole('button', { name: /^More for/ })])
      await expect(what, `at ${width}`).toBeInViewport({ ratio: 1 });
  }
});

test.describe('with a service worker, which is what offers to notify', () => {
  test.use({ serviceWorkers: 'allow' });

  test('the reminder notice keeps its sentence readable and its close button on a small screen', async ({ app }) => {
    const { page } = app;
    const { schedule } = await app.api<{ schedule: { s: number; t: string }[] }>(
      'GET',
      `channels/${channelKey(news.name)}`,
    );
    const later = schedule.find((p) => p.s > Date.now() / 1000 + 3600)!;
    await page.setViewportSize({ width: 320, height: 640 });
    await app.visit(`channel/${channelKey(news.name)}`);
    await page.locator(`[data-fk="p:${later.s}"]`).click();
    await page
      .getByRole('dialog', { name: later.t })
      .getByRole('button', { name: words.notices.remindMe, exact: true })
      .click();
    const notice = page.getByRole('status').getByRole('group').filter({ hasText: 'while Tallylamp is open' });
    await expect(notice).toBeVisible();
    for (const [width, height] of [
      [320, 640],
      [390, 844],
      [960, 540],
    ] as const) {
      await page.setViewportSize({ width, height });
      await notice.hover();
      await expect(notice.getByRole('button', { name: 'Dismiss' }), `at ${width}`).toBeInViewport({ ratio: 1 });
      const said = (await notice.getByText('while Tallylamp is open').boundingBox())!;
      const offer = (await notice.getByRole('button', { name: 'Notify me when closed too' }).boundingBox())!;
      expect(said.width, `the sentence at ${width}`).toBeGreaterThan(180);
      expect(offer.y, `the button stands under the sentence at ${width}`).toBeGreaterThanOrEqual(
        said.y + said.height - 1,
      );
    }
  });
});

test("Home's lead card holds its words and buttons whole at twice the text size", async ({
  app,
  browser,
  mistakes,
}) => {
  for (const shape of [
    { width: 1280, height: 720, text: 32 },
    { width: 1440, height: 900, text: 32 },
    { width: 320, height: 640, text: 32, touch: true },
  ]) {
    const page = await shaped(browser, app, shape, mistakes);
    await page.goto(app.url);
    const card = page.getByRole('region').filter({ has: page.locator('#lead-title') });
    await expect(card.locator('#lead-title')).toBeVisible();
    // A word wider than its button, and anything that reaches out of the card, which clips it.
    const lost = await card.evaluate((lead) => {
      const box = lead.getBoundingClientRect();
      return [...lead.querySelectorAll<HTMLElement>('.words > *, .do > *, .do .words')]
        .filter((el) => el.checkVisibility())
        .filter((el) => {
          const it = el.getBoundingClientRect();
          return el.scrollWidth > el.clientWidth + 1 || it.top < box.top - 1 || it.bottom > box.bottom + 1;
        })
        .map((el) => `${el.className}: ${el.textContent!.trim().slice(0, 40)}`);
    });
    expect(lost, `at ${shape.width}`).toEqual([]);
    await page.context().close();
  }
});
