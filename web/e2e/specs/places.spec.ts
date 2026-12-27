/** T2, across screens: the last thing somebody did on purpose decides where a title goes on. */
import { expect, test } from '../lib/test.ts';
import { beacon, picture, waitForPicture } from '../lib/picture.ts';
import { film } from '../lib/catalog.ts';
import type { App } from '../lib/app.ts';

const at = async (app: App) => (await beacon(app.page)).value;
const paused = (app: App) => expect.poll(async () => (await picture(app.page))?.paused).toBe(true);

async function go(app: App, key: 'j' | 'l', times: number) {
  const from = await at(app);
  for (let i = 0; i < times; i++) await app.key(key);
  const by = key === 'l' ? 30 * times : -10 * times;
  await expect.poll(() => at(app), { timeout: 45_000 }).toBeGreaterThan(Math.max(0, from + by) - 4);
  if (by < 0) await expect.poll(() => at(app)).toBeLessThan(from + by + 15);
}
const mainButton = (app: App, name: RegExp) => app.page.getByRole('main').getByRole('button', { name }).first();

async function resume(app: App, title: string): Promise<number> {
  await app.open(title);
  await mainButton(app, /^resume/i).click();
  await waitForPicture(app.page);
  return at(app);
}

test('an old screen that comes back does not undo a rewind made on another one', async ({
  app,
  otherScreen,
  panel,
}) => {
  test.setTimeout(180_000);
  const title = await film(panel);
  const sofa = await otherScreen('Sofa');
  await app.enter(title);
  await waitForPicture(app.page);
  await go(app, 'l', 2);
  await waitForPicture(app.page);
  await app.page.waitForTimeout(6_000); // one beat
  await app.key('k');
  await paused(app);
  const left = await at(app);
  await sofa.open(title);
  await expect(mainButton(sofa, /^resume/i)).toBeVisible();

  // The first screen drops off the network, paused.
  await app.page.context().setOffline(true);
  await mainButton(sofa, /^resume/i).click();
  await waitForPicture(sofa.page);
  expect(Math.abs((await at(sofa)) - left)).toBeLessThanOrEqual(4);
  await go(sofa, 'j', 3);
  await sofa.key('k');
  await paused(sofa);
  const rewound = await at(sofa);
  await sofa.close();
  await sofa.open(title);
  await expect.poll(async () => Math.abs(((await sofa.placeHere()) ?? 0) - rewound)).toBeLessThanOrEqual(2);

  // It comes back, still paused, tells the house where it is, and is closed.
  await app.page.context().setOffline(false);
  await app.page.waitForTimeout(7_000); // more than one beat
  await app.close();
  await sofa.page.waitForTimeout(1_000);
  await sofa.open(title);
  expect(Math.abs(((await sofa.placeHere()) ?? 0) - rewound), 'the place moved').toBeLessThanOrEqual(2);
  expect(Math.abs((await resume(sofa, title)) - rewound)).toBeLessThanOrEqual(4);
});

test('a rewind into the first half minute is where it goes on', async ({ app, panel }) => {
  const title = await film(panel);
  await app.enter(title);
  await waitForPicture(app.page);
  await go(app, 'l', 2);
  await waitForPicture(app.page);
  await app.page.waitForTimeout(6_000);
  await app.close();

  await resume(app, title);
  await go(app, 'j', 5);
  await waitForPicture(app.page);
  await app.key('k');
  await paused(app);
  const rewound = await at(app);
  expect(rewound).toBeLessThan(30);
  await app.close();
  const back = await resume(app, title);
  expect(Math.abs(back - rewound), `rewound to ${rewound}, back at ${back}`).toBeLessThanOrEqual(3);
});

test('starting over is meant, and the old place is one press away', async ({ app, panel }) => {
  const title = await film(panel);
  await app.enter(title);
  await waitForPicture(app.page);
  await go(app, 'l', 2);
  for (let i = 0; i < 3; i++) await app.key('ArrowRight');
  await expect.poll(() => at(app)).toBeGreaterThan(74);
  await waitForPicture(app.page);
  await app.page.waitForTimeout(6_000);
  await app.key('k');
  await paused(app);
  const left = await at(app);
  await app.close();

  await app.open(title);
  await mainButton(app, /start over|from (the )?beginning/i).click();
  await waitForPicture(app.page);
  await expect.poll(() => at(app), { timeout: 30_000 }).toBeGreaterThan(8);
  await app.key('k');
  await paused(app);
  const early = await at(app);
  await app.close();
  await app.open(title);
  await expect.poll(async () => Math.abs(((await app.placeHere()) ?? 99) - early)).toBeLessThanOrEqual(2);

  await mainButton(app, /^back to 1:/i).click();
  await waitForPicture(app.page);
  expect(Math.abs((await at(app)) - left)).toBeLessThanOrEqual(4);
});
