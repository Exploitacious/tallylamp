/** The house and what is outside its own app: what a TV app shows, other programs with a key, and notifications. */
import { expect, test } from '../lib/test.ts';
import { waitForPicture } from '../lib/picture.ts';
import { literal, news } from '../lib/catalog.ts';

interface Shows {
  cards: { key: string; title: string }[];
}
interface Page {
  pending?: boolean;
  seasons?: { episodes: { key: string; copies: { source: string }[] }[] }[];
}

test("a kids' show on the TV has its name, and is let go of when it is over", async ({ app, panel }) => {
  await app.api('PUT', 'house', { names: [{ addr: '192.0.2.20', name: 'Living room TV' }] });
  const { cards } = await app.api<Shows>('GET', 'browse/shows?genre=kids&lang=any&limit=1');
  const show = cards[0]!;
  let page: Page = {};
  await expect
    .poll(async () => {
      page = await app.api<Page>('GET', `titles/${encodeURIComponent(show.key)}`);
      return !page.pending && !!page.seasons?.length;
    })
    .toBe(true);
  const source = page.seasons![0]!.episodes[0]!.copies[0]!.source;

  // It fetched all of it a minute ago and shows it from its own memory.
  await panel.hold(source, 'TiviMate/5.3.3', false, { still: '60' });
  await expect(
    app.page.getByRole('button', { name: new RegExp(`Living room TV: ${literal(show.title).source} S1 E1`) }),
  ).toBeVisible({
    timeout: 30_000,
  });
  await app.enter(news.name);
  await expect(app.sheet).toContainText(`${show.title} S1 E1 is on the living room TV`);
  await expect(app.sheet).toContainText('A child may be watching.');
  await expect(app.sheet).toContainText("Stops the children's show on the living room TV");
  await app.page.keyboard.press('Escape');

  // Over: the stats still list it, and nobody is asked.
  await panel.release();
  await panel.hold(source, 'TiviMate/5.3.3', false, { still: '60', over: '1' });
  await expect(app.page.getByRole('button', { name: /^Nothing is streaming/ })).toBeVisible({ timeout: 30_000 });
  await app.enter(news.name);
  await waitForPicture(app.page);
});

test('another program looks and acts with a key', async ({ app }) => {
  await app.page.goto(`${app.url}/settings/programs`);
  await app.page.getByLabel('Integration name').fill('Home Assistant');
  await app.page.getByRole('button', { name: 'Create API key' }).waitFor();
  const { secret } = await app.api<{ secret: string }>('POST', 'tokens', { name: 'Home Assistant', scope: 'control' });
  const call = (path: string, body?: unknown) =>
    fetch(`${app.url}/api/${path}`, {
      method: body ? 'POST' : 'GET',
      headers: { Authorization: `Bearer ${secret}`, ...(body ? { 'Content-Type': 'application/json' } : {}) },
      ...(body ? { body: JSON.stringify(body) } : {}),
    });
  await app.page.goto(app.url);
  await app.wake();
  const before = (await (await call('state')).json()) as {
    line: string;
    on: unknown;
    screens: { name: string; online: boolean }[];
  };
  expect(before.on).toBeNull();
  const screen = before.screens.find((s) => s.online)!.name;
  // A page that has only just opened may not listen yet, so a program asks again.
  await expect
    .poll(
      async () => {
        const status = (await call('do', { do: 'play', screen, find: news.name })).status;
        await app.page.waitForTimeout(3000);
        return status === 204 && ((await (await call('state')).json()) as { on: unknown }).on !== null;
      },
      { timeout: 40_000 },
    )
    .toBe(true);
  await waitForPicture(app.page, 40_000);
  const now = (await (await call('state')).json()) as { line: string; on: { title: string } };
  expect(now.line).toBe('busy');
  expect(now.on.title).toContain(news.name);
  expect((await call('do', { do: 'stop', screen })).status).toBe(204);
  await expect.poll(async () => ((await (await call('state')).json()) as { on: unknown }).on).toBeNull();
  expect((await fetch(`${app.url}/api/state`)).status).toBe(401);
});

test('a notification for a closed app shows what the house said', async ({ app }) => {
  const { page, url } = app;
  await page.context().grantPermissions(['notifications'], { origin: new URL(url).origin });
  await page.goto(url);
  const cdp = await page.context().newCDPSession(page);
  let id = '';
  cdp.on('ServiceWorker.workerRegistrationUpdated', (e) => (id = e.registrations[0]?.registrationId ?? id));
  await cdp.send('ServiceWorker.enable');
  await page.evaluate(() => navigator.serviceWorker.ready);
  await expect.poll(() => id).not.toBe('');
  const data = JSON.stringify({ title: 'Devils at Rangers', body: 'Starts in 5 min', path: 'watch/x', tag: 'r' });
  await cdp.send('ServiceWorker.deliverPushMessage', { origin: new URL(url).origin, registrationId: id, data });
  const shown = () =>
    page.evaluate(async () =>
      (await (await navigator.serviceWorker.ready).getNotifications()).map((n) => `${n.title}: ${n.body}`),
    );
  await expect.poll(shown).toEqual(['Devils at Rangers: Starts in 5 min']);
});
