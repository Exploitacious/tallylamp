/**
 * Who is in the house: added, changed and removed, and the PIN that keeps a grown-up's place from a child, typed with a
 * pointer. What counts is what the server says afterwards, and who the PIN then lets in.
 */
import type { Browser } from '@playwright/test';
import { expect, test } from '../lib/test.ts';
import { api, breaks, FAILED } from '../lib/house.ts';
import { accounts } from '../lib/stack.ts';
import { channelKey, news } from '../lib/catalog.ts';
import * as words from '../lib/words.ts';
import type { App } from '../lib/app.ts';

// The failures here are made by the browser's routing, which a service worker would go round.
test.use({ serviceWorkers: 'block' });

interface Person {
  id: string;
  name: string;
  kind: string;
  color: string;
  hasPin: boolean;
  sees?: string;
}
const people = async (app: App) => (await app.api<{ profiles: Person[] }>('GET', 'boot')).profiles;
const names = async (app: App) => (await people(app)).map((p) => p.name).sort();
const person = async (app: App, name: string) => (await people(app)).find((p) => p.name === name)!;

/** What a PIN says about a person on a screen that is not theirs: whether it puts them on it. */
async function lets(browser: Browser, url: string, id: string, pin?: string): Promise<number> {
  const context = await browser.newContext();
  const headers = { Origin: url };
  const data = { password: accounts.password, screen: 'Door', kind: 'desktop' };
  await context.request.post(`${url}/api/signin`, { headers, data });
  const res = await context.request.post(`${url}/api/profile`, { headers, data: pin ? { id, pin } : { id } });
  await context.close();
  return res.status();
}

const open = async (app: App) => {
  await app.page.goto(`${app.url}/settings/people`);
};
const add = (app: App) => app.page.locator('[data-setting="add"]').getByRole('button');
const face = (app: App, name: string) =>
  app.page.locator('[data-setting="people"]').getByRole('button', { name: new RegExp(`^${name}`) });
const form = (app: App, title: string) => app.page.getByRole('dialog', { name: title, exact: true });
/** The form's last two buttons: leave it, and save it. */
const leave = (app: App, title: string) => form(app, title).locator('footer').getByRole('button').first();
const save = (app: App, title: string) => form(app, title).locator('footer').getByRole('button').last();
/** The choices of the form, by their order: color, grown-up or kid, and for a kid what they may see. */
const choice = (app: App, title: string, group: number, nth: number) =>
  form(app, title).getByRole('radiogroup').nth(group).getByRole('radio').nth(nth);
/** The pad's keys: the digits by name, then by place: erase and OK. */
const pad = (app: App) => {
  // The pad is the named group; a notice in the sheet is a group too.
  const group = app.page.locator('dialog[open] [role="group"][aria-label]').last();
  return {
    digits: async (s: string) => {
      for (const d of s) await group.getByRole('button', { name: d, exact: true }).click();
    },
    erase: group.getByRole('button').nth(9),
    ok: group.getByRole('button').last(),
    dots: group.getByRole('status'),
    group,
  };
};
const typed = (n: number) => new RegExp(`^${n}\\b`);
/** The two buttons about the PIN: set or change it, and remove it. */
const pinButtons = (app: App, title: string) => form(app, title).locator('h3 + p + div').getByRole('button');

test('somebody is added, changed and removed; leaving the form, keeping them and a failing server change nothing', async ({
  app,
}) => {
  await open(app);
  // Leaving the form adds nobody.
  await add(app).click();
  await form(app, words.people.newOne).getByLabel(words.people.name, { exact: true }).fill('Robin');
  await leave(app, words.people.newOne).click();
  await expect(app.page.locator('dialog[open]')).toHaveCount(0);
  expect(await names(app)).toEqual(['Sam']);

  // A server that fails: said in the form, which stays, and nobody is added.
  await add(app).click();
  await expect(save(app, words.people.newOne)).toBeDisabled(); // nobody without a name
  await form(app, words.people.newOne).getByLabel(words.people.name, { exact: true }).fill('Robin');
  await choice(app, words.people.newOne, 0, 2).click();
  const broken = await breaks(app.page, 'POST', api('profiles'));
  await save(app, words.people.newOne).click();
  await expect(form(app, words.people.newOne).getByRole('alert')).toContainText(FAILED);
  expect(await names(app)).toEqual(['Sam']);
  await broken.mend();
  await save(app, words.people.newOne).click();
  await expect.poll(() => names(app)).toEqual(['Robin', 'Sam']);
  expect(await person(app, 'Robin')).toMatchObject({ kind: 'adult', color: 'film', hasPin: false });

  // Another name: left, then refused, then saved.
  await face(app, 'Robin').click();
  await form(app, 'Robin').getByLabel(words.people.name, { exact: true }).fill('Ada');
  await leave(app, 'Robin').click();
  expect(await names(app)).toEqual(['Robin', 'Sam']);
  await face(app, 'Robin').click();
  await expect(form(app, 'Robin').getByLabel(words.people.name, { exact: true })).toHaveValue('Robin');
  await form(app, 'Robin').getByLabel(words.people.name, { exact: true }).fill('Ada');
  const broke = await breaks(app.page, 'PUT', api('profiles/\\w+'));
  await save(app, 'Robin').click();
  await expect(form(app, 'Robin').getByRole('alert')).toContainText(FAILED);
  expect(await names(app)).toEqual(['Robin', 'Sam']);
  await broke.mend();
  await save(app, 'Robin').click();
  await expect.poll(() => names(app)).toEqual(['Ada', 'Sam']);
  await app.settled();
  await app.page.reload();
  await expect(face(app, 'Ada')).toBeVisible();

  // Removing asks first. Keeping them keeps them; a failing server keeps them; then they are gone.
  await face(app, 'Ada').click();
  const sheet = form(app, 'Ada');
  const remove = sheet.getByRole('button', { name: words.people.remove, exact: true });
  // In a window too low for the whole form the question opens below what is shown.
  await app.page.setViewportSize({ width: 1440, height: 600 });
  await remove.click();
  // The question and both answers are in sight together, above the buttons of the form.
  const keep = sheet.getByRole('button', { name: words.people.keep, exact: true });
  await expect(sheet.getByText(/can't be undone/)).toBeInViewport({ ratio: 1 });
  await expect(keep).toBeInViewport({ ratio: 1 });
  await keep.click();
  await expect(remove).toBeVisible();
  expect(await names(app)).toEqual(['Ada', 'Sam']);
  await remove.click();
  const still = await breaks(app.page, 'DELETE', api('profiles/\\w+'));
  await sheet.getByRole('button', { name: words.people.confirmRemove, exact: true }).click();
  await expect(sheet.getByRole('alert')).toContainText(FAILED);
  expect(await names(app)).toEqual(['Ada', 'Sam']);
  await still.mend();
  await sheet.getByRole('button', { name: words.people.confirmRemove, exact: true }).click();
  await expect.poll(() => names(app)).toEqual(['Sam']);
  await expect(face(app, 'Ada')).toHaveCount(0);
});

test('a PIN is set, changed and removed, and lets in whoever has the one of that moment', async ({ app, browser }) => {
  const sam = await person(app, 'Sam');
  await open(app);
  await face(app, 'Sam').click();

  await pinButtons(app, 'Sam').click(); // set one
  const keys = pad(app);
  await keys.digits('1234');
  await keys.ok.click();
  await save(app, 'Sam').click();
  await expect.poll(async () => (await person(app, 'Sam')).hasPin).toBe(true);
  expect(await lets(browser, app.url, sam.id)).toBe(403);
  expect(await lets(browser, app.url, sam.id, '4321')).toBe(403);
  expect(await lets(browser, app.url, sam.id, '1234')).toBe(200);

  await face(app, 'Sam').click();
  await pinButtons(app, 'Sam').first().click(); // change it
  await pad(app).digits('5678');
  await pad(app).ok.click();
  await save(app, 'Sam').click();
  await expect.poll(async () => lets(browser, app.url, sam.id, '5678')).toBe(200);
  expect(await lets(browser, app.url, sam.id, '1234')).toBe(403);

  // Removing it counts once it is saved, not before.
  await face(app, 'Sam').click();
  await pinButtons(app, 'Sam').nth(1).click();
  await leave(app, 'Sam').click();
  expect((await person(app, 'Sam')).hasPin).toBe(true);
  await face(app, 'Sam').click();
  await pinButtons(app, 'Sam').nth(1).click();
  await save(app, 'Sam').click();
  await expect.poll(async () => (await person(app, 'Sam')).hasPin).toBe(false);
  expect(await lets(browser, app.url, sam.id)).toBe(200);
});

test('the pad takes four to eight digits, erases one, and can be closed without a PIN', async ({ app, browser }) => {
  const sam = await person(app, 'Sam');
  await open(app);
  await face(app, 'Sam').click();
  await pinButtons(app, 'Sam').click();
  const keys = pad(app);

  await expect(keys.erase).toBeDisabled();
  await keys.digits('123');
  await expect(keys.dots).toHaveAttribute('aria-label', typed(3));
  await expect(keys.ok).toHaveAttribute('aria-disabled', 'true');
  await keys.ok.click({ force: true }); // three are not enough: it stays on the pad with what was typed
  await expect(keys.dots).toHaveAttribute('aria-label', typed(3));
  await keys.erase.click();
  await expect(keys.dots).toHaveAttribute('aria-label', typed(2));
  await keys.digits('3456789');
  await expect(keys.dots).toHaveAttribute('aria-label', typed(8)); // the ninth is not taken
  await expect(keys.ok).toHaveAttribute('aria-disabled', 'false');

  // Closed without OK: the pad goes, the form stays, and saving it sets nothing.
  await keys.group.locator('xpath=following-sibling::button').click();
  await expect(keys.group).toHaveCount(0);
  await save(app, 'Sam').click();
  await expect(app.page.locator('dialog[open]')).toHaveCount(0);
  expect((await person(app, 'Sam')).hasPin).toBe(false);

  // Eight by pointer are one PIN, and it is exactly those.
  await face(app, 'Sam').click();
  await pinButtons(app, 'Sam').click();
  await pad(app).digits('12345678');
  await pad(app).ok.click();
  await save(app, 'Sam').click();
  await expect.poll(async () => (await person(app, 'Sam')).hasPin).toBe(true);
  expect(await lets(browser, app.url, sam.id, '1234567')).toBe(403);
  expect(await lets(browser, app.url, sam.id, '12345678')).toBe(200);
});

test('a child is added only once every grown-up has a PIN, and then sees what was chosen', async ({ app, browser }) => {
  const sam = await person(app, 'Sam');
  await open(app);
  await add(app).click();
  const title = words.people.newOne;
  await form(app, title).getByLabel(words.people.name, { exact: true }).fill('Theo');
  await choice(app, title, 1, 1).click(); // a kid
  await expect(save(app, title)).toBeDisabled();
  await form(app, title)
    .getByRole('button', { name: words.people.setPinFor('Sam'), exact: true })
    .click();
  await pad(app).digits('2468');
  await pad(app).ok.click();
  await expect.poll(async () => (await person(app, 'Sam')).hasPin).toBe(true); // at once, not with the form
  await choice(app, title, 2, 1).click(); // everything for the family
  await save(app, title).click();
  await expect.poll(() => names(app)).toEqual(['Sam', 'Theo']);
  expect(await person(app, 'Theo')).toMatchObject({ kind: 'kid', sees: 'family' });
  expect(await lets(browser, app.url, sam.id)).toBe(403);
});

test('lock again now shuts what a PIN opened', async ({ app }) => {
  const key = channelKey(news.name);
  await app.api('PUT', `profiles/${(await person(app, 'Sam')).id}`, {
    name: 'Sam',
    kind: 'adult',
    color: 'news',
    pin: '2468',
  });
  // A screen that asks every time has nothing open to lock again: this one is open for a while after a PIN.
  const { screen } = await app.api<{ screen: { id: string } }>('GET', 'boot');
  await app.api('PUT', `screens/${screen.id}/locks`, { minutes: 10 });
  await app.api('POST', 'channels/edit', { keys: [key], set: { locked: true } });
  const lock = async () => {
    const g = await app.api<{ channels: { key: string; lock?: string }[] }>('GET', 'guide?scope=mine&limit=100');
    return g.channels.find((c) => c.key === key)!.lock;
  };
  expect(await lock()).toBe('shut');

  // Opened by pressing it and typing the PIN.
  await app.page.goto(`${app.url}/watch/${encodeURIComponent(key)}`);
  await expect(pad(app).group).toBeVisible();
  await app.page.keyboard.type('2468');
  await app.page.keyboard.press('Enter');
  await expect.poll(lock).toBe('open');
  await app.close();

  await app.page.goto(`${app.url}/settings/screen`);
  const again = app.page.getByRole('button', { name: words.pin.lockAgain, exact: true });
  const broken = await breaks(app.page, 'DELETE', api('unlock'));
  await again.click();
  await expect(app.says(FAILED)).toBeVisible();
  expect(await lock()).toBe('open');
  await broken.mend();
  await again.click();
  await expect.poll(lock).toBe('shut');
  await expect(again).toHaveCount(0); // nothing is open to lock

  // The settings of the house too, when this screen is told to ask for them. Changing where it asks is such a setting.
  await app.page.getByRole('switch', { name: words.pin.askSettings }).click();
  await expect(pad(app).group).toBeVisible();
  await app.page.keyboard.type('2468');
  await app.page.keyboard.press('Enter');
  await expect(app.page.getByRole('switch', { name: words.pin.askSettings })).toBeChecked();
  await expect(again).toBeVisible(); // whoever turned it on is in
  await again.click();
  // The server refuses a change to the house from this screen until somebody types the PIN again.
  const change = () =>
    app.page.context().request.put(`${app.url}/api/house`, { headers: { Origin: app.url }, data: { padStart: 7 } });
  await expect.poll(async () => (await change()).status()).toBe(403);
  await expect(again).toHaveCount(0);
});
