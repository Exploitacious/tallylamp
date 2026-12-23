import { expect, test, timed } from '../lib/test.ts';
import { beacon, picture, waitForPicture } from '../lib/picture.ts';
import { film, literal, show, showRow } from '../lib/catalog.ts';
import type { App } from '../lib/app.ts';

async function playFirstEpisode(app: App, title: string) {
  await app.open(title);
  await app.page
    .getByRole('main')
    .getByRole('button', { name: /^play s1 e1/i })
    .click();
  await waitForPicture(app.page);
  return beacon(app.page);
}

/** To a few seconds before the next one is offered: the last 40 seconds, less for something this short. */
async function nearEnd(app: App): Promise<void> {
  const length = (await picture(app.page))!.duration;
  await app.page.evaluate(
    (t) => {
      document.querySelector('video')!.currentTime = t;
    },
    length - Math.min(40, length / 8) - 4,
  );
}

test('next episode by button', async ({ app, panel }, info) => {
  const first = await playFirstEpisode(app, await show(panel));
  await timed(info, 'next episode to picture', async () => {
    await app.key('n');
    // Neighboring episodes play different files.
    await expect.poll(async () => (await beacon(app.page)).id).not.toBe(first.id);
  });
  await waitForPicture(app.page);
  expect((await beacon(app.page)).value).toBeLessThan(20);
});

const mainButton = (app: App, name: RegExp) => app.page.getByRole('main').getByRole('button', { name }).first();
const nextUp = (app: App) => app.page.getByRole('region', { name: 'Next episode' });

test('next episode by countdown, and every place is kept', async ({ app, panel }) => {
  const title = await show(panel);
  const first = await playFirstEpisode(app, title);
  await app.key('l');
  await expect.poll(async () => (await beacon(app.page)).value).toBeGreaterThan(25);
  await app.page.waitForTimeout(6_000);
  const place = (await beacon(app.page)).value;
  await app.close();

  // Back in the first one, where it was left.
  await app.open(title);
  await app.page
    .getByRole('main')
    .getByRole('button', { name: /^resume s1 e1/i })
    .click();
  await waitForPicture(app.page);
  const back = await beacon(app.page);
  expect(back.id).toBe(first.id);
  expect(Math.abs(back.value - place), `left at ${place}, back at ${back.value}`).toBeLessThanOrEqual(4);

  // The second one starts by itself.
  await nearEnd(app);
  await expect(nextUp(app)).toBeVisible({ timeout: 20_000 });
  await expect.poll(async () => (await beacon(app.page)).id, { timeout: 30_000 }).not.toBe(first.id);
  await waitForPicture(app.page);
  await app.close();

  // The one that is over counts as watched, and the show goes on with the second.
  await app.open(title);
  await expect(
    app.page
      .getByRole('region', { name: 'Episodes' })
      .getByRole('link', { name: /^1\. .*watched/ })
      .first(),
  ).toBeVisible();
  await expect(app.page.getByRole('main').getByRole('button', { name: /^(play|resume) s1 e2/i })).toBeVisible();
});

test('a short episode that led to the next one counts as watched', async ({ app, panel }) => {
  const title = await show(panel);
  const first = await playFirstEpisode(app, title);
  const length = (await picture(app.page))!.duration;
  await app.page.evaluate(() => {
    document.querySelector('video')!.currentTime = 81;
  });
  await expect(nextUp(app)).toBeVisible({ timeout: 60_000 });
  expect((await beacon(app.page)).value, 'not offered over the story').toBeGreaterThan(length * 0.8);
  await expect.poll(async () => (await beacon(app.page)).id, { timeout: 60_000 }).not.toBe(first.id);
  await waitForPicture(app.page);
  await app.page.waitForTimeout(2_000);
  await app.close();

  await app.open(title);
  await expect(mainButton(app, /^(play|resume) s1 e2/i)).toBeVisible();
  await expect(
    app.page
      .getByRole('region', { name: 'Episodes' })
      .getByRole('link', { name: /^1\. .*watched/ })
      .first(),
  ).toBeVisible();
  // Home says the same.
  await app.nav('Home').click();
  await expect(app.page.getByRole('main').getByText(/s1 e2/i).first()).toBeVisible();
  await expect(app.page.getByRole('main').getByText(/s1 e1\b/i)).toHaveCount(0);
});

test('an episode the library does not have is named, not skipped', async ({ app, panel }) => {
  const { title, id } = await showRow(panel);
  await panel.lose(id, 1, 2);
  const first = await playFirstEpisode(app, title);
  await nearEnd(app);
  await expect(nextUp(app)).toBeVisible({ timeout: 20_000 });
  await expect(nextUp(app)).toContainText('Episode 2 is not in the library. Episode 3 is next.');
  // It waits to be told, also when the picture has ended.
  await expect.poll(async () => (await picture(app.page))?.paused, { timeout: 60_000 }).toBe(true);
  await app.page.waitForTimeout(3_000);
  expect((await beacon(app.page)).id).toBe(first.id);
  await nextUp(app).getByRole('button', { name: 'Play now' }).click();
  await waitForPicture(app.page);
  await expect(app.page).toHaveURL(/%2F1%2F3$|\/1\/3$/);
});

test('the end leaves something to do', async ({ app, panel }) => {
  const title = await film(panel);
  await app.enter(title);
  await waitForPicture(app.page);
  const length = (await picture(app.page))!.duration;
  const toTheEnd = () =>
    app.page.evaluate((t) => {
      document.querySelector('video')!.currentTime = t;
    }, length - 4);
  await toTheEnd();
  const end = app.page.getByRole('region', { name: 'The end' });
  await expect(end).toBeVisible({ timeout: 60_000 });
  await app.page.waitForTimeout(4_000); // longer than controls stay by themselves
  await expect(end.getByRole('button', { name: 'More like this' })).toBeVisible();
  await expect(end.getByRole('button', { name: 'Back' })).toBeVisible();
  await expect(end.getByRole('button', { name: 'Replay' })).toBeFocused();
  await app.key('Enter');
  await waitForPicture(app.page);
  expect((await beacon(app.page)).value).toBeLessThan(20);

  await toTheEnd();
  await end.getByRole('button', { name: 'More like this' }).click();
  await expect(app.page.getByRole('main').getByRole('heading', { level: 1, name: literal(title) })).toBeVisible();
  await expect(app.small).toHaveCount(0);
});

/** The provider goes on counting a stream for a while after it is over, and turns away whoever comes next (docs/LINE.md). */
test('three episodes in a row by countdown, with a provider that lets go slowly', async ({ app, panel }) => {
  test.slow();
  await panel.config({ releaseMs: 2500 });
  let on = (await playFirstEpisode(app, await show(panel))).id;
  for (const nth of ['second', 'third']) {
    await nearEnd(app);
    await expect(nextUp(app)).toBeVisible({ timeout: 20_000 });
    await expect.poll(async () => (await beacon(app.page)).id, { timeout: 40_000, message: nth }).not.toBe(on);
    await waitForPicture(app.page);
    on = (await beacon(app.page)).id;
    await expect(app.sheet).toHaveCount(0);
  }
  const { refusals, log } = await panel.state();
  expect(refusals, 'it was never in the way, so this proves nothing').toBeGreaterThan(0);
  expect(log.filter((e) => e.event === 'violation')).toEqual([]);
});

test('no thanks to the next episode is meant', async ({ app, panel }) => {
  const first = await playFirstEpisode(app, await show(panel));
  await nearEnd(app);
  await expect(nextUp(app)).toBeVisible({ timeout: 20_000 });
  await app.key('Escape');
  await expect(nextUp(app)).toBeHidden();
  await app.page.waitForTimeout(12_000); // longer than the countdown
  const still = await beacon(app.page);
  expect(still.id).toBe(first.id);
  await expect(app.small).toHaveCount(0); // and Escape did not leave the player
});

test('history lists what was watched, goes on from it, and can be cleared', async ({ app, panel }) => {
  const title = await show(panel);
  await playFirstEpisode(app, title);
  await app.key('l');
  await app.page.waitForTimeout(32_000); // less than half a minute is no visit worth a line
  await app.close();

  await app.nav('Library').click();
  await app.page
    .getByRole('navigation', { name: 'Library' })
    .getByRole('link', { name: /^History/ })
    .click();
  const main = app.page.getByRole('main');
  const line = main.getByRole('link', { name: literal(title) }).first();
  await expect(line).toBeVisible();
  await line.click();
  await waitForPicture(app.page);
  expect((await beacon(app.page)).value).toBeGreaterThan(20);
  await app.close();

  await main.getByRole('button', { name: /^clear/i }).click();
  await app.sheet.getByRole('button', { name: /^clear/i }).click();
  await expect(main.getByText(literal(title))).toHaveCount(0);
  await app.page.waitForTimeout(500); // the sheet's step in the browser's history is on its way out
  await app.page.reload();
  await expect(main.getByText(literal(title))).toHaveCount(0);
});
