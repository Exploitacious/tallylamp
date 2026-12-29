/**
 * No control of ours lies over a caption: at any subtitle size, on a phone held upright and on its side, a tablet and a desk,
 * with the controls up, after a channel, with the next episode on its card, with the playback statistics open and in the
 * small player. Measured, line by line. The way back to the last channel is offered from one channel to the next only, so
 * it never stands over a movie's caption.
 */
import type { Page } from '@playwright/test';
import { expect, test } from '../lib/test.ts';
import type { App } from '../lib/app.ts';
import { film, other, show } from '../lib/catalog.ts';
import { waitForPicture } from '../lib/picture.ts';

const SIZES = [50, 100, 150, 200, 250];
const SCREENS = {
  'phone upright': { width: 390, height: 844 },
  'phone sideways': { width: 844, height: 390 },
  'tablet upright': { width: 768, height: 1024 },
  'tablet sideways': { width: 1024, height: 768 },
  desk: { width: 1440, height: 900 },
};
const WORDS = 'We will leave the light on for her tonight, however late the last boat is.';
const CUE = `1\n00:00:00,000 --> 09:00:00,000\n${WORDS}\n`;

test.describe.configure({ timeout: 400_000 });

async function caption(app: App, key: string) {
  await app.api('POST', `titles/${encodeURIComponent(key)}/subtitles`, {
    name: 'Night.en.srt',
    lang: 'en',
    data: Buffer.from(CUE).toString('base64'),
  });
}

const size = async (app: App, subtitleSize: number) =>
  app.api('PUT', 'prefs', {
    ...(await app.api<object>('GET', 'prefs')),
    subtitles: 'en',
    subtitlesWhen: 'always',
    subtitleSize,
  });

const keyOf = async (app: App, title: string) =>
  (await app.api<{ top: { key: string } }>('GET', `search?q=${encodeURIComponent(title)}`)).top.key;

/** The controls in sight that a line of the caption touches, each as "name of the control: line of the caption". */
const touching = (page: Page, within: string) =>
  page.evaluate(
    ([words, within]) => {
      const line = [...document.querySelectorAll('span')].find((s) => s.textContent === words);
      if (!line) return ['the caption is not there'];
      const lines = [...line.getClientRects()];
      const picture = line.closest('[aria-hidden=true]')!.getBoundingClientRect();
      const out: string[] = [];
      for (const r of lines)
        if (
          r.top < picture.top - 1 ||
          r.bottom > picture.bottom + 1 ||
          r.left < picture.left - 1 ||
          r.right > picture.right + 1
        )
          out.push(`a line leaves the picture at ${Math.round(r.left)},${Math.round(r.top)}`);
      if (parseFloat(getComputedStyle(line).fontSize) < 12.9) out.push('too small to read');
      const all = document.querySelectorAll<HTMLElement>(
        `${within} :is(button,a[href],input,[role=slider],[role=switch])`,
      );
      for (const el of all) {
        if (!el.checkVisibility({ opacityProperty: true, visibilityProperty: true }) || el.closest('[inert]')) continue;
        const c = el.getBoundingClientRect();
        // A press anywhere on the picture is a layer over all of it, with nothing to see.
        if (c.width * c.height > picture.width * picture.height * 0.6) continue;
        for (const r of lines)
          if (c.left < r.right - 1 && c.right > r.left + 1 && c.top < r.bottom - 1 && c.bottom > r.top + 1) {
            out.push(`${el.getAttribute('aria-label') ?? el.textContent?.trim()}: ${Math.round(r.top)}`);
            break;
          }
      }
      return out;
    },
    [WORDS, within] as const,
  );

/**
 * Within a moment: the captions look again many times a second, and follow what moves. `within`: where the controls over the
 * picture are, which for the small player is the player itself: what is on the page lies under it.
 */
const clear = (page: Page, where: string, within = 'body') =>
  expect.poll(() => touching(page, within), { message: where, timeout: 4_000 }).toEqual([]);

/** Controls that fade are put up again before they are measured. */
async function wake(page: Page) {
  await page.mouse.move(200, 100);
  await page.mouse.move(230, 120, { steps: 3 });
  await page.waitForTimeout(300);
}

test('with the controls up, and with the playback statistics open, at every size on every screen', async ({
  app,
  panel,
}) => {
  const key = await keyOf(app, await film(panel));
  await caption(app, key);
  const { page } = app;
  for (const n of SIZES) {
    await size(app, n);
    await page.setViewportSize(SCREENS.desk);
    await page.goto(`${app.url}/watch/${encodeURIComponent(key)}`);
    await waitForPicture(page);
    await expect(page.getByText(WORDS, { exact: true })).toBeVisible();
    for (const [screen, viewport] of Object.entries(SCREENS)) {
      await page.setViewportSize(viewport);
      await wake(page);
      await clear(page, `${n}% on a ${screen}, controls up`);
      await page.keyboard.press('i');
      await wake(page);
      await clear(page, `${n}% on a ${screen}, statistics open`);
      await page.keyboard.press('i');
    }
  }
});

test('after a channel no way back stands over the movie, at the largest size on every screen', async ({
  app,
  panel,
}) => {
  const title = await film(panel);
  const key = await keyOf(app, title);
  await caption(app, key);
  await size(app, 250);
  const { page } = app;
  for (const [screen, viewport] of Object.entries(SCREENS)) {
    await page.setViewportSize(viewport);
    await page.goto(app.url);
    await app.watch(other.name);
    await page.keyboard.press('Escape');
    await app.enter(title);
    await waitForPicture(page);
    await expect(page.getByText(WORDS, { exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: /^Back to / })).toHaveCount(0);
    await clear(page, `on a ${screen}, after a channel`);
    await wake(page);
    await expect(page.getByRole('button', { name: /^Back to / })).toHaveCount(0);
    await clear(page, `on a ${screen}, after a channel and with the controls`);
  }
});

test('with the next episode on its card and in the small player, at the largest size', async ({ app, panel }) => {
  const series = await keyOf(app, await show(panel));
  const titled = () =>
    app.api<{ seasons?: { episodes: { key: string }[] }[] }>('GET', `titles/${encodeURIComponent(series)}`);
  await expect.poll(async () => (await titled()).seasons?.length ?? 0).toBeGreaterThan(0);
  const first = (await titled()).seasons![0]!.episodes[0]!.key;
  await caption(app, first);
  await size(app, 250);
  const { page } = app;
  for (const [screen, viewport] of Object.entries(SCREENS)) {
    await page.setViewportSize(viewport);
    await page.goto(`${app.url}/watch/${encodeURIComponent(first)}`);
    await waitForPicture(page);
    await page.evaluate(() => {
      const video = document.querySelector('video')!;
      video.currentTime = video.duration - 12;
    });
    await expect(page.getByRole('button', { name: 'Play now' })).toBeVisible();
    await clear(page, `on a ${screen}, the next episode`);
    await wake(page);
    await clear(page, `on a ${screen}, the next episode and the controls`);
  }
  // The small player, paused: its buttons stay over the picture.
  await page.setViewportSize(SCREENS.desk);
  await page.goto(`${app.url}/watch/${encodeURIComponent(first)}`);
  await waitForPicture(page);
  // Back to the start, so that no card for the next episode takes the Escape.
  await page.evaluate(() => (document.querySelector('video')!.currentTime = 5));
  await expect(page.getByRole('button', { name: 'Play now' })).toHaveCount(0);
  await page.keyboard.press('k');
  await page.keyboard.press('Escape');
  await expect(app.small.getByRole('button', { name: 'Play', exact: true })).toBeVisible();
  await clear(page, 'in the small player, paused', '[aria-label="Mini player"]');
});
