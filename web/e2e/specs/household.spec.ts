/** What the grown-ups of a house settle among themselves: names, the password, and who watched what. */
import { expect, test } from '../lib/test.ts';
import { news, other } from '../lib/catalog.ts';

test('a TV app nobody has named is asked about once', async ({ app, otherScreen, panel }) => {
  const [id] = await panel.channelIds(news.rows);
  await panel.hold(`live:${id}`, 'TiviMate');
  await expect(app.says('What is this TV?')).toBeVisible({ timeout: 20_000 });
  await app.button('Living room TV').click();
  await expect(app.says("It's called Living room TV from now on.")).toBeVisible();
  await expect(app.says('What is this TV?')).toHaveCount(0);
  await expect(app.page.getByRole('banner')).toContainText(/^.*Living room TV: /, { timeout: 15_000 });
  const sofa = await otherScreen('Sofa');
  await sofa.page.waitForTimeout(1_500);
  await expect(sofa.says('What is this TV?')).toHaveCount(0);
});

test('a password that the server is started with is not offered to be changed here', async ({ app }) => {
  // The house of these tests is set up from the environment, which wins at every start.
  await app.page.goto(`${app.url}/settings/screens?at=password`);
  await expect(app.says(/set where the server is started \(TALLYLAMP_PASSWORD\)/)).toBeVisible();
  await expect(app.page.getByRole('button', { name: 'Change the house password' })).toHaveCount(0);
});

test('the house log says who switched, keeps children out of it, and can be cleared', async ({ app, otherScreen }) => {
  await app.addPerson('Theo', 'kid', 'kids');
  const theo = await otherScreen("Theo's tablet", 'tablet', 'Theo');
  const guide = await theo.api<{ channels: { name: string }[] }>('GET', 'guide?scope=mine&limit=5');
  await theo.watch(guide.channels[0]!.name);
  await app.enter(other.name);
  await app.choose(/^switch now/i);
  await expect(theo.says(/^Sam switched to/)).toBeVisible({ timeout: 20_000 });
  await app.page.goto(`${app.url}/settings/log`);
  const log = app.page.getByRole('main');
  await expect(log).toContainText(new RegExp(`Kids, for .*\\. Sam switched to ${other.name}`));
  await expect(log).not.toContainText('Theo');
  await app.button('Clear the log').click();
  await app.button('Yes, clear it').click();
  await expect(log).not.toContainText('Kids, for');
  const res = await theo.page.context().request.get(`${theo.url}/api/line/log`);
  expect(res.status()).toBe(403);
});

test('nothing somebody saw stays in the browser when they or the screen are gone', async ({ app, otherScreen }) => {
  await app.addPerson('Robin');
  const { profile } = await app.api<{ profile: { id: string } }>('GET', 'boot');
  const sofa = await otherScreen('Sofa');
  /** What the storage inspector shows. */
  const kept = () =>
    sofa.page.evaluate(async () => {
      const db = await new Promise<IDBDatabase>((resolve, reject) => {
        const req = indexedDB.open('tallylamp');
        req.onsuccess = () => resolve(req.result);
        req.onerror = () => reject(req.error!);
      });
      const answers = await new Promise<string[]>((resolve, reject) => {
        const req = db.transaction('answers').objectStore('answers').getAllKeys();
        req.onsuccess = () => resolve(req.result.map(String));
        req.onerror = () => reject(req.error!);
      });
      db.close();
      const pictures = (await caches.has('images')) ? (await (await caches.open('images')).keys()).length : 0;
      const names = [...Object.keys(localStorage), ...Object.keys(sessionStorage)];
      return { names: [...names, ...answers], pictures };
    });
  const ofSam = async () => (await kept()).names.filter((k) => k.startsWith(`tl:${profile.id}:`)).length;
  await sofa.page.evaluate(() => navigator.serviceWorker.ready);
  await sofa.page.reload();
  await sofa.nav('Movies').click();
  await sofa.nav('Library').click();
  await expect.poll(ofSam).toBeGreaterThan(1);
  await expect.poll(async () => (await kept()).pictures).toBeGreaterThan(0);

  await sofa.page.getByRole('button', { name: /^Sam: people/ }).click();
  await sofa.sheet.getByRole('button', { name: /Robin/ }).click();
  await expect(sofa.page.getByRole('button', { name: /^Robin: people/ })).toBeVisible();
  await expect.poll(ofSam).toBe(0);

  // Sam takes the screen out of the house from another one. It hears of it by itself.
  const list = await app.api<{ id: string; name: string }[]>('GET', 'screens');
  await app.api('DELETE', `screens/${list.find((s) => s.name === 'Sofa')!.id}`);
  await expect(sofa.page.getByLabel('Household password')).toBeVisible({ timeout: 20_000 });
  await expect.poll(async () => (await kept()).pictures).toBe(0);
  expect((await kept()).names.filter((k) => /^tl(:[^:]|-(shapes|tracks|left)$)/.test(k))).toEqual([]);
});
