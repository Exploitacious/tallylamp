/** T2: a place is never lost. */
import { expect, test, timed } from '../lib/test.ts';
import { beacon, picture, waitForPicture } from '../lib/picture.ts';
import { film, literal } from '../lib/catalog.ts';
import type { App } from '../lib/app.ts';

/** Play a film to some way in, pause, and return where it is (from the frame). */
async function watchAndPause(app: App, title: string): Promise<number> {
  await app.enter(title);
  await waitForPicture(app.page);
  await app.key('l'); // ahead 30 s, so the place is well past the start
  await expect.poll(async () => (await beacon(app.page)).value).toBeGreaterThan(25);
  await waitForPicture(app.page);
  await app.page.waitForTimeout(5_000); // long enough to count as watching it
  await app.key('k'); // pause
  await expect.poll(async () => (await picture(app.page))?.paused).toBe(true);
  return (await beacon(app.page)).value;
}

async function resume(app: App, title: string) {
  await app.open(title);
  await app.page
    .getByRole('main')
    .getByRole('button', { name: /^resume/i })
    .click();
  await waitForPicture(app.page);
  return beacon(app.page);
}

test('pause a film, leave, come back and resume within 3 s of the place', async ({ app, panel }, info) => {
  const title = await film(panel);
  const left = await watchAndPause(app, title);
  await app.close();
  await app.nav('Home').click();
  // It leads the page, or is in the row of what is half watched.
  const home = app.page.getByRole('main');
  await expect(home.getByText(literal(title)).first()).toBeVisible();
  await expect(
    home
      .getByRole('button', { name: /^resume/i })
      .or(home.getByRole('region', { name: 'Continue watching' }))
      .first(),
  ).toBeVisible();

  const back = await timed(info, 'open its page, Resume, picture', () => resume(app, title));
  expect(Math.abs(back.value - left), `left at ${left}, resumed at ${back.value}`).toBeLessThanOrEqual(3);
});

test('resume from a second browser in the same place', async ({ app, otherScreen, panel }) => {
  const title = await film(panel);
  const left = await watchAndPause(app, title);
  await app.close();

  const tablet = await otherScreen('Kitchen iPad', 'tablet');
  const back = await resume(tablet, title);
  expect(Math.abs(back.value - left), `left at ${left}, resumed at ${back.value}`).toBeLessThanOrEqual(3);
});

test('a tab that is closed without a word keeps the place', async ({ app, otherScreen, panel }) => {
  const title = await film(panel);
  const phone = await otherScreen('Phone', 'phone');
  await phone.api('POST', 'signout'); // only its size is wanted here
  await app.enter(title);
  await waitForPicture(app.page);
  await app.key('l');
  await expect.poll(async () => (await beacon(app.page)).value).toBeGreaterThan(25);
  await waitForPicture(app.page);
  await app.page.waitForTimeout(6_000); // one beat
  const left = (await beacon(app.page)).value;
  await app.page.close();

  const desk = await otherScreen('Desk');
  const back = await resume(desk, title);
  expect(Math.abs(back.value - left), `left at ${left}, resumed at ${back.value}`).toBeLessThanOrEqual(3);
});

test('reload in the middle of a film goes on from there', async ({ app, panel }) => {
  const title = await film(panel);
  await app.enter(title);
  await waitForPicture(app.page);
  await app.key('l');
  await expect.poll(async () => (await beacon(app.page)).value).toBeGreaterThan(25);
  await waitForPicture(app.page);
  const left = (await beacon(app.page)).value;
  await app.page.reload();
  await waitForPicture(app.page);
  expect(Math.abs((await beacon(app.page)).value - left)).toBeLessThanOrEqual(4);
});
