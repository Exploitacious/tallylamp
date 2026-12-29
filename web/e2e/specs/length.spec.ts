/**
 * A provider lists other movies under a movie's name (cmd/fakepanel: The Tin Meridian and Small Hours in Vell). The right one plays,
 * the page says what is odd about the other, and where the other is all there is, somebody is asked first.
 */
import { expect, test } from '../lib/test.ts';
import { waitForPicture } from '../lib/picture.ts';
import { api } from '../lib/house.ts';
import { news } from '../lib/catalog.ts';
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

test('what somebody else does with the connection changes nothing about the question', async ({ app, otherScreen }) => {
  await app.addPerson('Mila');
  const sofa = await otherScreen('Sofa', 'desktop', 'Mila');
  await sofa.watch(news.name);
  await app.open('Small Hours in Vell');
  await expect(app.page.getByRole('main').getByText(SAYS)).toBeVisible(); // else the first question is who has the connection
  let asked = 0;
  app.page.on('request', (r) => {
    if (r.method() === 'POST' && api('play').test(r.url())) asked++;
  });
  await playOnPage(app);
  const sheet = app.page.getByRole('dialog', { name: 'This may be another movie' });
  await expect(sheet).toBeVisible();
  await expect(sheet).not.toContainText(/Mila|Sofa|Meridian/);
  await sofa.close();
  await expect.poll(async () => (await app.api<{ state: string }>('GET', 'line')).state).toBe('free');
  await app.page.waitForTimeout(2_000); // longer than the page takes to hear of it
  await expect(sheet).toBeVisible();
  expect(asked).toBe(1);
});

test('a child who picks the other movie is told so, and nothing is picked', async ({ app, otherScreen, panel }) => {
  await app.addPerson('June', 'kid', 'family');
  const june = await otherScreen("June's tablet", 'tablet', 'June');
  const page = june.page;
  const no = 'This may be another movie. An adult can play it.';
  await june.open('The Tin Meridian');
  await page
    .getByRole('main')
    .getByRole('button', { name: /2 versions/i })
    .click();
  const sheet = page.getByRole('dialog', { name: 'Versions' });
  await sheet.getByRole('button').filter({ hasText: SAYS }).click();
  await expect(june.says(no)).toBeVisible();
  await expect(sheet.getByText('You selected this version.')).toHaveCount(0);
  await expect(sheet.getByRole('button', { name: 'Use automatic selection' })).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(sheet).toHaveCount(0);
  await june.settled();

  // Where it is all there is, asking again would bring the same answer: it is not offered.
  await june.open('Small Hours in Vell');
  await expect(page.getByRole('main').getByText(SAYS)).toBeVisible();
  await playOnPage(june);
  await expect(page.getByText(no).last()).toBeVisible();
  await expect(june.button('Try again')).toHaveCount(0);
  await june.button('Close').click();
  await expect(page.getByRole('main').getByRole('heading', { level: 1, name: 'Small Hours in Vell' })).toBeVisible();
  expect(await opened(panel)).toEqual([]);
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
