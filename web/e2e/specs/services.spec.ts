/**
 * Subtitles the house keeps and the two online services, against the stand-ins fakepanel serves: a film gets a file and
 * a download, the player shows them, and a person connects a Trakt account with a code.
 */
import { expect, test } from '../lib/test.ts';
import { waitForPicture } from '../lib/picture.ts';

const FILM = 'The Glass Harbor';
const srt = '1\n00:00:00,500 --> 00:09:00,000\nHello from a file.\n';

test.describe.configure({ timeout: 150_000 });

test('a film gets subtitles from a file and from OpenSubtitles, and the player shows them', async ({ app }) => {
  const page = app.page;
  // Off until a grown-up enters a key: the sheet says where.
  await app.open(FILM);
  await page.getByRole('main').getByRole('button', { name: 'Subtitles', exact: true }).click();
  await expect(app.says(/a grown-up adds the house's OpenSubtitles key/)).toBeVisible();
  await page.keyboard.press('Escape');

  await page.goto(`${app.url}/settings/online`);
  await page.getByLabel('API key').fill('stand-in-key');
  await page.getByLabel('Username').fill('stand-in-user');
  await page.getByLabel('Password').fill('stand-in-password');
  await page.getByRole('button', { name: 'Save and test' }).click();
  await expect(app.says('On. 20 of 20 downloads left today.')).toBeVisible();

  await app.open(FILM);
  await page.getByRole('main').getByRole('button', { name: 'Subtitles', exact: true }).click();
  await app.sheet.locator('input[type=file]').setInputFiles({
    name: 'Harbor.night.en.srt',
    mimeType: 'application/x-subrip',
    buffer: Buffer.from(srt),
  });
  await expect(app.sheet.getByText('Harbor.night.en', { exact: true })).toBeVisible();
  await app.sheet.getByRole('button', { name: 'Search' }).click();
  await expect(app.sheet.getByText('Stand.In.1080p.WEB')).toBeVisible();
  await app.sheet.getByRole('button', { name: 'Get' }).first().click();
  await expect(app.sheet.getByText('In the house')).toBeVisible();
  await expect(app.sheet.getByText('19 of 20 downloads left today')).toBeVisible();
  await page.keyboard.press('Escape');

  await page
    .getByRole('main')
    .getByRole('button', { name: /^(Play|Resume|Watch)/ })
    .first()
    .click();
  await waitForPicture(page);
  await app.wake();
  await page.getByRole('button', { name: /subtitles and audio/i }).click();
  await app.sheet.getByRole('radio', { name: /Harbor\.night/ }).click();
  await page.keyboard.press('Escape');
  await expect(app.says('Hello from a file.')).toBeVisible();

  // One added while it plays is switched on.
  await app.wake();
  await page.getByRole('button', { name: /subtitles and audio/i }).click();
  await app.sheet.getByRole('button', { name: 'Add or find subtitles' }).click();
  await app.sheet.locator('input[type=file]').setInputFiles({
    name: 'Second.srt',
    mimeType: 'application/x-subrip',
    buffer: Buffer.from(srt.replace('Hello from a file.', 'Words that came while it played.')),
  });
  await expect(app.sheet.getByText('Second', { exact: true })).toBeVisible();
  await page.keyboard.press('Escape');
  await page.keyboard.press('Escape');
  await expect(app.says('Words that came while it played.')).toBeVisible();
});

test('a person connects Trakt with a code and disconnects again', async ({ app, panel }) => {
  const page = app.page;
  await page.goto(`${app.url}/settings/trakt`);
  await expect(app.says(/Trakt isn't set up for this house/)).toBeVisible();

  await page.goto(`${app.url}/settings/online`);
  await page.getByLabel('Client ID').fill('stand-in-app');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(app.says('On. No profile is connected yet.')).toBeVisible();

  await page.goto(`${app.url}/settings/trakt`);
  await page.getByRole('button', { name: 'Connect Trakt' }).click();
  const code = page.getByRole('status').filter({ hasText: /^CODE\d+$/ });
  await expect(code).toBeVisible();
  const res = await fetch(`${panel.url}/_fake/trakt/_approve?code=${(await code.innerText()).trim()}`);
  expect(res.ok).toBe(true);
  await expect(app.says(/Connected as stand-in-viewer/)).toBeVisible();
  await page.getByRole('switch', { name: /Share current playback/ }).click();
  await page.getByRole('switch', { name: /Import my Trakt watchlist/ }).click();

  await page.getByRole('button', { name: 'Disconnect', exact: true }).click();
  await page.getByRole('button', { name: 'Confirm disconnect' }).click();
  await expect(page.getByRole('button', { name: 'Connect Trakt' })).toBeVisible();
});
