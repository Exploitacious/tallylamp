/**
 * Who can get in, from which screen: signing a screen out, the house password, letting a new screen in with its code, and
 * what a screen is called. A screen counts as out when the server refuses it, not when a list leaves it off.
 */
import type { Browser, Page } from '@playwright/test';
import { expect, test } from '../lib/test.ts';
import { api, bare, breaks, FAILED } from '../lib/house.ts';
import { accounts } from '../lib/stack.ts';
import * as words from '../lib/words.ts';
import type { App } from '../lib/app.ts';

// The failures here are made by the browser's routing, which a service worker would go round.
test.use({ serviceWorkers: 'block' });

interface Screen {
  id: string;
  name: string;
  first?: boolean;
  this?: boolean;
}
const screens = async (app: App) => (await app.api<Screen[]>('GET', 'screens')).map((s) => s.name).sort();
/** What the server thinks of a browser: in the house, or not. */
const state = async (app: App) => (await app.api<{ state: string }>('GET', 'boot')).state;
const row = (app: App, name: string) => app.page.locator('[data-setting="screens"] li').filter({ hasText: name });
const more = async (app: App, name: string, item: string) => {
  await app.page.getByRole('button', { name: words.screens.moreFor(name), exact: true }).click();
  await app.page.getByRole('menuitem', { name: item, exact: true }).click();
};
const signInForm = (page: Page) => page.getByLabel(words.screens.housePassword, { exact: true });

/** A browser that is not in the house, on the sign-in page. */
async function stranger(browser: Browser, url: string): Promise<Page> {
  const context = await browser.newContext();
  const page = await context.newPage();
  await page.goto(url);
  await expect(signInForm(page)).toBeVisible();
  return page;
}

test('a screen is renamed and signed out; Keep it and a failing server leave it in', async ({ app, otherScreen }) => {
  const sofa = await otherScreen('Sofa');
  await app.page.goto(`${app.url}/settings/screens`);

  // Its name: left, refused, saved.
  await more(app, 'Sofa', words.screens.rename);
  const name = app.page.locator('[data-setting="screens"]').getByLabel(words.screens.name, { exact: true });
  const form = app.page.locator('[data-setting="screens"] form');
  await name.fill('Den');
  await form.getByRole('button').nth(1).click();
  await expect(name).toHaveCount(0);
  expect(await screens(app)).toEqual(['Desk', 'Sofa']);
  await more(app, 'Sofa', words.screens.rename);
  await name.fill('Den');
  const broken = await breaks(app.page, 'PUT', api('screens/\\w+'));
  await form.getByRole('button').first().click();
  await expect(app.says(FAILED)).toBeVisible();
  expect(await screens(app)).toEqual(['Desk', 'Sofa']);
  await expect(name, 'the form stays, with what was typed').toHaveValue('Den');
  await broken.mend();
  await form.getByRole('button').first().click();
  await expect.poll(() => screens(app)).toEqual(['Den', 'Desk']);
  await app.page.reload();
  await expect(row(app, 'Den')).toBeVisible();

  // Signing it out asks, and the second answer keeps it in.
  await more(app, 'Den', words.screens.signItOut);
  await row(app, 'Den').getByRole('button').nth(1).click();
  expect(await state(sofa)).toBe('ready');
  await more(app, 'Den', words.screens.signItOut);
  const still = await breaks(app.page, 'DELETE', api('screens/\\w+'));
  await row(app, 'Den').getByRole('button').first().click();
  await expect(app.says(FAILED)).toBeVisible();
  expect(await state(sofa)).toBe('ready');
  await still.mend();
  await more(app, 'Den', words.screens.signItOut);
  await row(app, 'Den').getByRole('button').first().click();
  // It hears of it by itself, and the server takes nothing more from it.
  await expect(signInForm(sofa.page)).toBeVisible({ timeout: 20_000 });
  expect(await state(sofa)).toBe('signed-out');
  expect(await screens(app)).toEqual(['Desk']);
  await expect(row(app, 'Den')).toHaveCount(0);

  // And this one, from its own row.
  await more(app, 'Desk', words.screens.signThisOut);
  await row(app, 'Desk').getByRole('button').first().click();
  await expect(signInForm(app.page)).toBeVisible();
  await app.page.reload();
  await expect(signInForm(app.page)).toBeVisible();
  expect(await state(app)).toBe('signed-out');
});

test('a new screen shows a code that somebody inside lets in; a wrong code and "not the same" let in nobody', async ({
  app,
  browser,
}) => {
  const tv = await stranger(browser, app.url);
  await tv.getByRole('button', { name: words.screens.usePhone, exact: true }).click();
  const shown = tv.getByLabel(words.screens.codeShown);
  await expect(shown).toBeVisible();
  const code = (await shown.getAttribute('aria-label'))!.split(' ').slice(1).join('');
  const inHouse = async () => (await tv.request.get(`${app.url}/api/screens`)).status();

  // The page a scanned code leads to: the second answer says these are not the letters, and nobody gets in.
  await app.page.goto(app.url);
  await app.page.goto(`${app.url}/pair?code=${code}`);
  const buttons = app.page.locator('main form button[type="button"], main form button[type="submit"]');
  await expect(app.page.getByRole('switch', { name: words.screens.alwaysFirst })).toBeVisible();
  await buttons.last().click();
  await expect(app.page).not.toHaveURL(/\/pair/);
  expect(await inHouse()).toBe(401);

  // Typed by hand: a wrong one is refused, then the right one, in small letters with digits among them.
  await app.page.goto(`${app.url}/pair`);
  const field = app.page.getByLabel(words.screens.codeField, { exact: true });
  const letIn = app.page.locator('main form button[type="submit"]');
  await field.fill(code.slice(0, 5));
  await expect(letIn).toBeDisabled();
  const wrong = code.startsWith('Z') ? `A${code.slice(1)}` : `Z${code.slice(1)}`;
  await field.fill(wrong);
  await letIn.click();
  await expect(field).toHaveAttribute('aria-invalid', 'true');
  expect(await inHouse()).toBe(401);
  const lower = `${code.slice(0, 3)}7 ${code.slice(3)}`.toLowerCase();
  await field.fill('');
  await field.pressSequentially(lower);
  await expect(field).toHaveValue(code);
  const broken = await breaks(app.page, 'POST', api('pair/approve'));
  await letIn.click();
  await expect(app.says(FAILED)).toBeVisible();
  expect(await inHouse()).toBe(401);
  await broken.mend();
  await app.page.getByRole('switch', { name: words.screens.alwaysFirst }).click();
  await letIn.click();
  // The new screen comes in by itself and asks who is watching, or is somebody already.
  await expect.poll(inHouse, { timeout: 20_000 }).not.toBe(401);
  await expect(signInForm(tv)).toHaveCount(0);
  await expect(tv.getByLabel(words.screens.codeShown)).toHaveCount(0, { timeout: 20_000 });
  const added = (await app.api<Screen[]>('GET', 'screens')).filter((s) => !s.this);
  expect(added).toHaveLength(1);
  expect(added[0]!.first).toBe(true);
  // A code works once.
  await app.page.goto(`${app.url}/pair`);
  await field.fill(code);
  await letIn.click();
  await expect(field).toHaveAttribute('aria-invalid', 'true');
  await tv.context().close();
});

// How long a code is good for is the server's (internal/auth holds that to the clock); here the browser is told that its
// time has run out, which is what the server says then.
test('a code that runs out is replaced twice, then waits to be asked for again', async ({ app, browser }) => {
  const tv = await stranger(browser, app.url);
  let asked = 0;
  const codes: { code: string; secret: string }[] = [];
  tv.on('request', (r) => r.method() === 'POST' && r.url().endsWith('/api/pair') && asked++);
  tv.on(
    'response',
    async (r) => r.request().method() === 'POST' && r.url().endsWith('/api/pair') && codes.push(await r.json()),
  );
  const gone = /\/api\/pair\/[a-z0-9]{20,}$/;
  await tv.route(gone, (route) => route.fulfill({ json: { state: 'expired' } }));
  await tv.getByRole('button', { name: words.screens.usePhone, exact: true }).click();
  const again = tv.getByRole('button', { name: words.screens.newCode, exact: true });
  await expect(again).toBeVisible({ timeout: 20_000 });
  expect(asked).toBe(3); // the first and two more by itself
  await expect(tv.getByLabel(words.screens.codeShown)).toHaveCount(0);
  await tv.waitForTimeout(5_000);
  expect(asked, 'a TV left on all night asks for nothing').toBe(3);

  await tv.unroute(gone);
  // The server has not let those three run out: they are used up here, or it would refuse a fourth from one address.
  expect(codes).toHaveLength(3);
  for (const { code, secret } of codes) {
    await app.api('POST', 'pair/approve', { code });
    const elsewhere = await browser.newContext();
    expect((await elsewhere.request.get(`${app.url}/api/pair/${secret}`)).ok()).toBe(true);
    await elsewhere.close();
  }
  await again.click();
  const shown = tv.getByLabel(words.screens.codeShown);
  await expect(shown).toBeVisible();
  expect(asked).toBe(4);
  const code = (await shown.getAttribute('aria-label'))!.split(' ').slice(1).join('');
  await app.api('POST', 'pair/approve', { code });
  await expect(tv.getByLabel(words.screens.codeShown)).toHaveCount(0, { timeout: 20_000 });
  await expect(signInForm(tv)).toHaveCount(0);
  await tv.context().close();
});

bare(
  'the house password is changed, with the others left in or signed out',
  async ({ house: app, otherScreen, browser }) => {
    const sofa = await otherScreen('Sofa');
    await app.page.goto(`${app.url}/settings/screens?at=password`);
    const item = app.page.locator('[data-setting="password"]');
    const open = item.getByRole('button', { name: words.screens.changePassword, exact: true });
    const old = item.getByLabel(words.screens.oldPassword, { exact: true });
    const next = item.getByLabel(words.screens.newPassword, { exact: true });
    const change = item.locator('button[type="submit"]');
    /** Whether a password opens the house, asked as a browser that is not in it. */
    const opens = async (password: string) => {
      const context = await browser.newContext();
      const res = await context.request.post(`${app.url}/api/signin`, {
        headers: { Origin: app.url },
        data: { password, screen: 'Door', kind: 'desktop' },
      });
      if (res.ok()) await context.request.post(`${app.url}/api/signout`, { headers: { Origin: app.url }, data: {} });
      await context.close();
      return res.ok();
    };

    await open.click();
    await old.fill(accounts.password);
    await next.fill('a long new password');
    await item.getByRole('button').last().click(); // leave it
    await expect(old).toHaveCount(0);
    expect(await opens(accounts.password)).toBe(true);

    await open.click();
    await old.fill('not the password');
    await next.fill('a long new password');
    await change.click();
    await expect(item.getByRole('alert')).toBeVisible();
    await old.fill(accounts.password);
    await next.fill('seven77');
    await change.click();
    await expect(item.getByRole('alert')).toBeVisible();
    await next.fill('a long new password');
    const broken = await breaks(app.page, 'POST', api('house/password'));
    await change.click();
    await expect(item.getByRole('alert')).toContainText(FAILED);
    expect(await opens(accounts.password)).toBe(true);
    expect(await opens('a long new password')).toBe(false);
    await broken.mend();

    // Changed, and everybody stays in.
    await change.click();
    await expect(old).toHaveCount(0);
    expect(await opens(accounts.password)).toBe(false);
    expect(await opens('a long new password')).toBe(true);
    expect(await state(sofa)).toBe('ready');

    // Changed again, for when somebody has it who should not: the others are out, this screen is not.
    await open.click();
    await old.fill('a long new password');
    await next.fill('another long password');
    await item.getByRole('switch', { name: words.screens.signOthersOut }).click();
    await change.click();
    await expect(signInForm(sofa.page)).toBeVisible({ timeout: 20_000 });
    expect(await state(sofa)).toBe('signed-out');
    expect(await state(app)).toBe('ready');
    await app.page.reload();
    await expect(open).toBeVisible();
    expect(await screens(app)).toHaveLength(1);
  },
);
