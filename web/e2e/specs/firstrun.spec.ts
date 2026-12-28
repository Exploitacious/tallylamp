/**
 * The way in: the first run of a server that has nothing set, signing in with the house password, saying who is watching,
 * and an app that asks for a PIN before it opens. A mistake here locks a household out of its own house.
 */
import type { Browser, Page } from '@playwright/test';
import { expect, test } from '../lib/test.ts';
import { api, bare, breaks, FAILED, setupToken } from '../lib/house.ts';
import { accounts } from '../lib/stack.ts';
import * as words from '../lib/words.ts';
import { App } from '../lib/app.ts';

// The failures here are made by the browser's routing, which a service worker would go round.
test.use({ serviceWorkers: 'block' });

/** The step that is open. */
const step = (page: Page) => page.locator('section[aria-current="step"]');
const submit = (page: Page) => step(page).locator('button[type="submit"]');
const state = async (app: App) => (await app.api<{ state: string }>('GET', 'boot')).state;

/** Step 1, filled in and sent: the server's address and login, then the first person and the password. */
async function firstStep(page: Page, token: string, panel: string, password: string) {
  await step(page).getByLabel(words.setup.token, { exact: true }).fill(token);
  await step(page).getByLabel(words.setup.address).fill(panel.replace('http://', '')); // as people type it
  await step(page).getByLabel(words.setup.username, { exact: true }).fill('demo');
  await step(page).getByLabel(words.setup.password, { exact: true }).fill('demo');
  await submit(page).click();
  await step(page).getByLabel(words.setup.yourName, { exact: true }).fill(accounts.profile);
  await step(page).getByLabel(words.setup.newPassword, { exact: true }).fill(password);
}

bare('the first run, every step, on a server with nothing set', async ({ page, server, panel }) => {
  const app = new App(page, server.url);
  await page.goto(server.url);
  await expect(step(page)).toBeVisible();
  expect(await state(app)).toBe('setup');
  const token = setupToken(server.log());
  const field = (name: string | RegExp) => step(page).getByLabel(name, { exact: typeof name === 'string' });

  // A wrong token, a wrong login and a server that fails: each said, and no house is made.
  await field(words.setup.token).fill('WRONGTOKEN');
  await field(words.setup.address).fill(panel.url);
  await field(words.setup.username).fill('demo');
  await field(words.setup.password).fill('demo');
  await submit(page).click();
  await expect(field(words.setup.token)).toHaveAttribute('aria-invalid', 'true');
  await field(words.setup.token).fill(token);
  await field(words.setup.password).fill('wrong');
  await submit(page).click();
  await expect(field(words.setup.password)).toHaveAttribute('aria-invalid', 'true');
  await field(words.setup.password).fill('demo');
  const testing = await breaks(page, 'POST', api('setup/test'));
  await submit(page).click();
  await expect(step(page).getByRole('alert')).toContainText(FAILED);
  await testing.mend();
  await submit(page).click();
  await expect(field(words.setup.yourName)).toBeVisible();

  // Seven characters are not a password; a change to the login means testing again.
  await field(words.setup.yourName).fill(accounts.profile);
  await field(words.setup.newPassword).fill('seven77');
  await expect(submit(page)).toBeDisabled();
  await field(words.setup.username).fill('demo ');
  await field(words.setup.username).fill('demo2');
  await expect(field(words.setup.yourName)).toHaveCount(0);
  await field(words.setup.username).fill('demo');
  await expect(field(words.setup.newPassword)).toHaveValue('seven77');
  await field(words.setup.newPassword).fill(accounts.password);
  const making = await breaks(page, 'POST', api('setup'));
  await submit(page).click();
  await expect(step(page).getByRole('alert')).toContainText(FAILED);
  expect(await state(app)).toBe('setup');
  await making.mend();
  await submit(page).click();
  await expect.poll(() => state(app)).toBe('ready');
  await expect(step(page).getByRole('switch')).toBeVisible(); // the second step

  // Loaded again, it goes on where it was, signed in.
  await page.reload();
  await expect(step(page).getByRole('switch')).toBeVisible();
  await app.ready();

  // Languages and regions: what is pressed is what the house has.
  interface House {
    languages: string[];
    countries: string[];
    market: string;
  }
  const house = () => app.api<House>('GET', 'house');
  const before = await house();
  const [languages, countries] = [step(page).getByRole('group').nth(0), step(page).getByRole('group').nth(1)];
  await languages.getByRole('button', { pressed: false }).first().click();
  await countries.getByRole('button', { pressed: false }).first().click();
  const next = step(page).getByRole('button').last();
  const saving = await breaks(page, 'PUT', api('house'));
  await next.click();
  await expect(page.getByText(FAILED)).toBeVisible();
  await expect(step(page).getByRole('switch')).toBeVisible(); // still here
  expect((await house()).languages).toEqual(before.languages);
  await saving.mend();
  await next.click();
  await expect(step(page).getByRole('radio').first()).toBeVisible();
  const after = await house();
  expect(after.languages.length).toBeGreaterThan(1);
  expect(after.countries.length).toBeGreaterThan(before.countries.length);

  // The city: nothing to press on to until one is chosen, or somebody says there are none.
  const onward = step(page).getByRole('button').nth(-2);
  await expect(onward).toBeDisabled();
  await step(page).getByRole('radio').first().click();
  await onward.click();
  await expect.poll(async () => (await house()).market).not.toBe('');

  // Channels watched: starred ones are the person's favorites.
  // By the attribute: to a role, every button without one is not pressed, and the first of those is the way past this step.
  const wall = step(page).locator('button[aria-pressed="false"]');
  await expect(wall.first()).toBeVisible();
  await wall.first().click();
  await wall.first().click(); // the next one not yet starred
  await expect(step(page).getByRole('button', { pressed: true })).toHaveCount(2);
  await step(page).getByRole('button').last().click();
  await expect(page.getByRole('main').getByRole('heading', { level: 1 })).toBeAttached();
  await expect(step(page)).toHaveCount(0);
  const library = () => app.api<{ favorites: unknown[] }>('GET', 'library');
  await expect.poll(async () => (await library()).favorites.length).toBe(2);
  await page.reload();
  await expect(step(page)).toHaveCount(0);
  // The password that was chosen is the one that lets a screen in.
  const refused = await page.context().request.post(`${server.url}/api/signin`, {
    headers: { Origin: server.url },
    data: { password: 'not it at all', screen: 'Door', kind: 'desktop' },
  });
  expect(refused.status()).toBe(401);
});

bare('the rest of the first run can be skipped', async ({ page, server, panel }) => {
  const app = new App(page, server.url);
  await page.goto(server.url);
  await firstStep(page, setupToken(server.log()), panel.url, accounts.password);
  await submit(page).click();
  await expect(step(page).getByRole('switch')).toBeVisible();
  await page.getByRole('button', { name: words.setup.skip, exact: true }).click();
  await expect(step(page)).toHaveCount(0);
  await expect(page.getByRole('main')).toBeVisible();
  await page.reload();
  await expect(page.getByRole('main')).toBeVisible();
  await expect(step(page)).toHaveCount(0);
  expect(await state(app)).toBe('ready');
});

/** A browser that is not in the house. */
async function outside(browser: Browser, url: string) {
  const context = await browser.newContext();
  const page = await context.newPage();
  await page.goto(url);
  return { context, page, app: new App(page, url) };
}

test('the sign-in form, then who is watching, with a PIN in the way', async ({ app, browser }) => {
  await app.addPerson('Robin');
  const { profiles } = await app.api<{ profiles: { id: string; name: string }[] }>('GET', 'boot');
  const robin = profiles.find((p) => p.name === 'Robin')!;
  await app.api('PUT', `profiles/${robin.id}`, { name: 'Robin', kind: 'adult', color: 'film', pin: '2468' });

  const door = await outside(browser, app.url);
  const password = door.page.getByLabel(words.screens.housePassword, { exact: true });
  const come = door.page.locator('main form button[type="submit"]');
  await expect(come).toBeDisabled();
  await password.fill('not the password');
  await come.click();
  await expect(password).toHaveAttribute('aria-invalid', 'true');
  expect(await state(door.app)).toBe('signed-out');
  await password.fill(accounts.password);
  await door.page.getByLabel(words.screens.screenName, { exact: true }).fill('Hall');
  const broken = await breaks(door.page, 'POST', api('signin'));
  await come.click();
  await expect(door.page.getByText(FAILED)).toBeVisible();
  expect(await state(door.app)).toBe('signed-out');
  await broken.mend();
  await come.click();

  // Who is watching: two faces, one of them behind a PIN.
  const face = (name: string) => door.page.getByRole('main').getByRole('button', { name: new RegExp(`^${name}`) });
  await expect(face('Sam')).toBeVisible();
  expect((await app.api<{ name: string }[]>('GET', 'screens')).map((s) => s.name)).toContain('Hall');
  await face('Robin').click();
  const pad = door.page.getByRole('main').getByRole('group');
  await expect(pad).toBeVisible();
  // The button under the pad goes back to the faces.
  await door.page.getByRole('main').locator('[role="group"] + button').click();
  await expect(face('Robin')).toBeVisible();
  await face('Robin').click();
  for (const d of '1111') await pad.getByRole('button', { name: d, exact: true }).click();
  await pad.getByRole('button').last().click();
  await expect(pad.getByRole('alert')).not.toBeEmpty();
  expect(await state(door.app)).toBe('pick-profile');
  for (const d of '2468') await pad.getByRole('button', { name: d, exact: true }).click();
  await pad.getByRole('button').last().click();
  await expect.poll(() => state(door.app)).toBe('ready');
  const { profile } = await door.app.api<{ profile: { name: string } }>('GET', 'boot');
  expect(profile.name).toBe('Robin');
  await door.context.close();
});

test('an app that asks for a PIN before it opens: nothing until it is right', async ({ app }) => {
  const { profile } = await app.api<{ profile: { id: string } }>('GET', 'boot');
  await app.api('PUT', `profiles/${profile.id}`, { name: 'Sam', kind: 'adult', color: 'news', pin: '2468' });
  await app.page.goto(`${app.url}/settings/screen`);
  await app.page.getByRole('switch', { name: words.pin.askStart }).click();
  await expect(app.page.getByRole('switch', { name: words.pin.askStart })).toBeChecked();

  await app.page.reload();
  const pad = app.page.getByRole('main').getByRole('group');
  await expect(pad).toBeVisible();
  expect(await state(app)).toBe('closed');
  expect((await app.page.context().request.get(`${app.url}/api/library`)).status()).toBeGreaterThanOrEqual(400);
  const type = async (digits: string) => {
    await app.page.keyboard.type(digits);
    await app.page.keyboard.press('Enter');
  };
  await type('0000');
  await expect(pad.getByRole('alert')).not.toBeEmpty();
  expect(await state(app)).toBe('closed');
  const broken = await breaks(app.page, 'POST', api('unlock'));
  await type('2468');
  await expect(pad.getByRole('alert')).toContainText(FAILED);
  await broken.mend();
  await type('2468');
  await expect.poll(() => state(app)).toBe('ready');
  await expect(app.page.getByRole('navigation').first()).toBeVisible();
});
