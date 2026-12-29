/**
 * A provider lists other movies under a movie's name (cmd/fakepanel: The Tin Meridian and Small Hours in Vell). The right one plays,
 * the page says what is odd about the other, and where the other is all there is, somebody is asked first.
 */
import { expect, test } from '../lib/test.ts';
import { waitForPicture } from '../lib/picture.ts';
import type { App } from '../lib/app.ts';
import type { Panel } from '../lib/panel.ts';

const SAYS = /runs 8 min instead of 2 min: probably another movie/i;

// The invented films run 2 minutes; the table of film lengths knows only real ones.
test.use({ told: { TALLYLAMP_LENGTHS: 'The Tin Meridian=2;Small Hours in Vell=2' } });

/** The films the provider was asked for, each once: a file is read in more than one piece. */
const opened = async (panel: Panel) => [
  ...new Set((await panel.state()).log.filter((e) => e.event === 'open').map((e) => e.source)),
];

const playOnPage = (app: App) =>
  app.page
    .getByRole('main')
    .getByRole('button', { name: /^play$/i })
    .click();

const runs = (app: App) => app.page.evaluate(() => document.querySelector('video')!.duration);

test('the right one plays, and the page says what is odd about the other', async ({ app, panel }) => {
  const page = app.page;
  await app.open('The Tin Meridian');
  await expect(page.getByRole('main').getByText('2 min', { exact: true })).toBeVisible();
  const compare = page.getByRole('main').getByRole('button', { name: /compare 2 copies/i });
  await compare.click();
  const sheet = page.getByRole('dialog', { name: 'Copies' });
  await expect(sheet.getByText(SAYS)).toBeVisible();
  await expect(sheet.getByText(/plays now\. another version runs far longer/i)).toBeVisible();
  await page.keyboard.press('Escape');

  await playOnPage(app);
  await waitForPicture(page);
  expect(await runs(app)).toBeLessThan(150);
  expect(await opened(panel)).toHaveLength(1);
});

test('where another movie is all there is, it asks, and plays after "Play it anyway"', async ({ app, panel }) => {
  const page = app.page;
  await app.open('Small Hours in Vell');
  await expect(page.getByRole('main').getByText(SAYS)).toBeVisible();
  await playOnPage(app);
  const sheet = page.getByRole('dialog', { name: 'This may be another movie' });
  await expect(sheet).toBeVisible();
  await expect(
    sheet.getByText('The only version of Small Hours in Vell runs 8 min, but the movie is 2 min long.'),
  ).toBeVisible();
  expect(await opened(panel)).toEqual([]);

  await sheet.getByRole('button', { name: 'Play it anyway' }).click();
  await waitForPicture(page);
  expect(await runs(app)).toBeGreaterThan(400);
});
