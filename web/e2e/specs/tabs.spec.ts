/**
 * Two tabs of one browser. The server takes them for one device and tells a device nothing of its own writes, so the tabs
 * have to keep each other right: what was marked, who is here, what plays.
 */
import type { Page } from '@playwright/test';
import { expect, test } from '../lib/test.ts';
import { channelKey, news, other } from '../lib/catalog.ts';
import { waitForPicture } from '../lib/picture.ts';

test('a star and a switch of profile in one tab reach the other', async ({ app }) => {
  const { page } = app;
  await app.addPerson('Ada');
  const channel = `${app.url}/channel/${encodeURIComponent(channelKey(other.name))}`;
  await page.goto(channel);
  const second = await page.context().newPage();
  await second.goto(channel);
  // What the other tab listens with comes once it has settled.
  await second.waitForLoadState('networkidle').catch(() => undefined);

  await second.getByRole('button', { name: 'Add to favorites' }).click();
  await expect(page.getByRole('button', { name: 'Remove from favorites' })).toBeVisible();
  await page.getByRole('button', { name: 'Remove from favorites' }).click();
  await expect(second.getByRole('button', { name: 'Add to favorites' })).toBeVisible();

  await second.getByRole('button', { name: 'Add to favorites' }).click();
  await expect(second.getByRole('button', { name: 'Undo' })).toBeVisible();
  await page.getByRole('button', { name: /^Sam: profiles/ }).click();
  await app.sheet.getByRole('button', { name: /Ada/ }).click();
  await expect(page.getByRole('button', { name: /^Ada: profiles/ })).toBeVisible();
  await expect(second.getByRole('button', { name: /^Ada: profiles/ })).toBeVisible();
  await expect(second.getByRole('button', { name: 'Undo' })).toHaveCount(0);
  await expect(second.getByRole('button', { name: 'Add to favorites' })).toBeVisible();
});

test('playing in a second tab tells the first where it went, and offers it back', async ({ app }) => {
  const { page } = app;
  await page.goto(`${app.url}/watch/${encodeURIComponent(channelKey(other.name))}`);
  await waitForPicture(page, 30_000);
  const second = await page.context().newPage();
  await second.goto(`${app.url}/watch/${encodeURIComponent(channelKey(news.name))}`);
  await waitForPicture(second, 30_000);

  await expect(page.getByText(`This device switched to ${news.name} in another tab.`)).toBeVisible();
  await page.getByRole('button', { name: 'Resume' }).click();
  await waitForPicture(page, 30_000);
  await expect(second.getByText(`This device switched to ${other.name} in another tab.`)).toBeVisible();
});

test('household settings unlocked in one tab ask for nothing in the other', async ({ app }) => {
  const { page } = app;
  const boot = await app.api<{ profile: { id: string; name: string }; screen: { id: string } }>('GET', 'boot');
  await app.api('PUT', `profiles/${boot.profile.id}`, {
    name: boot.profile.name,
    kind: 'adult',
    color: 'news',
    pin: '2468',
  });
  await app.api('PUT', `screens/${boot.screen.id}/locks`, { minutes: 10, settings: true });
  await app.api('DELETE', 'unlock');
  const pad = (of: Page) => of.getByRole('dialog', { name: 'Adult PIN' });
  await page.goto(`${app.url}/settings/people`);
  await expect(pad(page)).toBeVisible();
  const second = await page.context().newPage();
  await second.goto(`${app.url}/settings/screens`);
  await expect(pad(second)).toBeVisible();
  await second.waitForLoadState('networkidle').catch(() => undefined);

  for (const d of '2468') await pad(page).getByRole('button', { name: d, exact: true }).click();
  await pad(page)
    .getByRole('button', { name: /^(OK|Unlock)$/ })
    .click();
  await expect(page.getByRole('button', { name: 'Add profile' })).toBeVisible();
  await expect(pad(second)).toHaveCount(0);
  await expect(second.getByRole('heading', { name: 'Signed-in devices' })).toBeVisible();
});
