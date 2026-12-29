/**
 * A provider lists other movies under a movie's name (cmd/fakepanel: The Tin Meridian and Small Hours in Vell). The right one plays,
 * the page says what is odd about the other, and where the other is all there is, somebody is asked first.
 */
import { expect, test } from '../lib/test.ts';
import { waitForPicture } from '../lib/picture.ts';
import type { App } from '../lib/app.ts';
import type { Panel } from '../lib/panel.ts';

const SAYS = /runs 8 minutes instead of 2 minutes: probably another movie/i;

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
  await expect(page.getByRole('main').getByText('2 minutes', { exact: true })).toBeVisible();
  const compare = page.getByRole('main').getByRole('button', { name: /2 versions/i });
  await compare.click();
  const sheet = page.getByRole('dialog', { name: 'Versions' });
  await expect(sheet.getByText(SAYS)).toBeVisible();
  await expect(sheet.getByText(/selected by default\. another version runs far longer/i)).toBeVisible();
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
    sheet.getByText('The only version of Small Hours in Vell runs 8 minutes, but the movie is 2 minutes long.'),
  ).toBeVisible();
  expect(await opened(panel)).toEqual([]);

  await sheet.getByRole('button', { name: 'Play it anyway' }).click();
  await waitForPicture(page);
  expect(await runs(app)).toBeGreaterThan(400);
});

test('that question, closed without an answer, leaves the paused movie paused in its corner', async ({ app }) => {
  const page = app.page;
  const picture = () =>
    page.evaluate(() => [document.querySelector('video')!.paused, document.querySelector('video')!.currentTime]);
  await app.open('The Tin Meridian');
  await playOnPage(app);
  await waitForPicture(page);
  await page.keyboard.press(' ');
  await expect.poll(async () => (await picture())[0]).toBe(true);
  const [, at] = await picture();
  await page.keyboard.press('Escape'); // to the page it was started from, the picture in its corner

  await app.open('Small Hours in Vell');
  const from = page.url();
  await playOnPage(app);
  const sheet = page.getByRole('dialog', { name: 'This may be another movie' });
  await expect(sheet).toBeVisible();
  // Behind the question is the movie it asks about, and nothing of the other one.
  await expect(page.locator('video')).toBeHidden();
  await expect(page.getByText(/SD, stereo/)).toHaveCount(0);
  await expect(app.bar).toBeHidden();

  await page.keyboard.press('Escape');
  await expect(sheet).toBeHidden();
  await expect(page).toHaveURL(from);
  await expect(page.getByRole('region', { name: 'Mini player' })).toContainText('The Tin Meridian');
  await page.waitForTimeout(1500);
  expect(await picture()).toEqual([true, at]);
});

// Right after a reload the player page is not loaded yet when the answer comes: they stay on the page all the same.
test('a child who presses Play on a movie for an adult stays on its page, and what played goes on', async ({ app }) => {
  const page = app.page;
  await app.addPerson('Mila', 'kid', 'family');
  await page.goto('about:blank'); // the page that is up would load itself anew for another person
  const { profiles } = await app.api<{ profiles: { id: string; name: string }[] }>('GET', 'boot');
  await app.api('POST', 'profile', { id: profiles.find((p) => p.name === 'Mila')!.id });
  const heading = (name: string) => expect(page.getByRole('heading', { level: 1, name })).toBeVisible();
  await page.goto(app.url); // for another person the app starts at Home
  await heading('Home');
  await app.open('The Tin Meridian');
  await playOnPage(app);
  await waitForPicture(page);
  await page.goBack();
  const corner = page.getByRole('region', { name: 'Mini player' });
  await expect(corner).toBeVisible();

  await page.goto(`${app.url}/title/m%3Asmall-hours-in-vell-2019`);
  await heading('Small Hours in Vell');
  await expect(corner).toBeVisible();
  await playOnPage(app);
  await expect(page.getByRole('status').getByText('This may be another movie. An adult can play it.')).toBeVisible();
  await expect(page).toHaveURL(/\/title\/m%3Asmall-hours-in-vell-2019$/);
  await expect(corner).toContainText('The Tin Meridian');
});
