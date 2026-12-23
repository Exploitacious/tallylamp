/** What the copies of a film hold, which one plays, and changing one's mind (cmd/fakepanel: The Glass Harbor). */
import { expect, test } from '../lib/test.ts';
import { beacon, waitForPicture } from '../lib/picture.ts';
import type { App } from '../lib/app.ts';

const FILM = 'The Glass Harbor';

/** Opens Settings and picks something from one of its lists. */
async function prefer(app: App, what: RegExp, value: RegExp) {
  await app.page.getByRole('main').getByRole('button', { name: what }).first().click();
  await app.page
    .getByRole('menuitemradio', { name: value })
    .or(app.page.getByRole('option', { name: value }))
    .first()
    .click();
}

test.describe.configure({ timeout: 150_000 });

test('a person sees what the copies are, gets the right one with subtitles, and can take another', async ({
  app,
  panel,
}) => {
  const page = app.page;
  await page.goto(new URL('settings/you', page.url()).href);
  await prefer(app, /^subtitles/i, /^english/i);
  await prefer(app, /^picture/i, /best there is/i);
  await page.waitForTimeout(1_000); // it is sent a moment after the last change
  await page.reload();
  await expect(
    page
      .getByRole('main')
      .getByRole('button', { name: /^subtitles.*english/i })
      .first(),
  ).toBeVisible();

  // The facts come in while the page is open. This Chrome has no HEVC: the Full HD copy plays as it is.
  await app.open(FILM);
  const compare = page.getByRole('main').getByRole('button', { name: /compare 5 copies/i });
  await expect(compare).toContainText('1080p, 5.1', { timeout: 45_000 });
  await expect(page.getByText(/there is a 4K HDR copy too/i)).toBeVisible();
  await compare.click();
  const sheet = page.getByRole('dialog', { name: 'Copies' });
  const english = sheet.getByRole('region', { name: 'English' });
  await expect(english.getByText(/plays now\. it has surround sound/i)).toBeVisible();
  await expect(english.getByText('This screen gets 1080p without HDR')).toBeVisible();
  await expect(sheet.getByRole('region', { name: 'German' }).getByText(/labelled 4K, really 1080p/i)).toBeVisible({
    timeout: 45_000,
  });
  await page.keyboard.press('Escape');

  await page
    .getByRole('main')
    .getByRole('button', { name: /^play$/i })
    .click();
  await waitForPicture(page);
  const first = await beacon(page);
  await expect(page.getByText(/English line at/).first()).toBeVisible({ timeout: 15_000 });

  await app.key('l');
  await expect.poll(async () => (await beacon(page)).value).toBeGreaterThan(25);
  const was = await beacon(page);
  await app.key('q');
  await page
    .getByRole('radiogroup', { name: 'Copies' })
    .getByRole('radio', { name: /german/i })
    .click();
  await expect.poll(async () => (await beacon(page).catch(() => first)).id, { timeout: 25_000 }).not.toBe(first.id);
  await waitForPicture(page);
  const now = await beacon(page);
  expect(Math.abs(now.value - was.value)).toBeLessThan(12);

  // Asking about them has not cost the house any of them (docs/DISPATCHARR.md, "Copies of a film").
  expect((await panel.state()).log.filter((e) => e.event === 'joined')).toEqual([]);
});

test('a copy that was chosen stays chosen', async ({ app }) => {
  const page = app.page;
  await app.open(FILM);
  await page
    .getByRole('main')
    .getByRole('button', { name: /compare 5 copies/i })
    .click();
  const german = page
    .getByRole('dialog', { name: 'Copies' })
    .getByRole('region', { name: 'German' })
    .getByRole('button')
    .first();
  await german.click();
  await waitForPicture(page);
  await app.close();
  await page.reload();
  await app.open(FILM);
  await page
    .getByRole('main')
    .getByRole('button', { name: /compare 5 copies/i })
    .click();
  await expect(page.getByRole('dialog', { name: 'Copies' }).getByText(/you picked this one/i)).toBeVisible();
  await page.getByRole('button', { name: /choose for me again/i }).click();
  await expect(page.getByRole('dialog', { name: 'Copies' }).getByText(/you picked this one/i)).toBeHidden();
});

test('when no copy in their language comes through, the others are offered and none plays by itself', async ({
  app,
  panel,
}) => {
  const page = app.page;
  await app.open(FILM);
  await expect(page).toHaveURL(/title\//);
  const key = decodeURIComponent(new URL(page.url()).pathname.split('/title/')[1]!);
  const { copies } = await app.api<{ copies: { source: string; lang?: string }[] }>(
    'GET',
    `titles/${encodeURIComponent(key)}`,
  );
  for (const c of copies.filter((c) => c.lang === 'en')) await panel.fail(c.source, '404');
  await page
    .getByRole('main')
    .getByRole('button', { name: /^play$/i })
    .click();
  const sheet = page.getByRole('dialog', { name: `${FILM} isn't coming through in English right now.` });
  await expect(sheet).toBeVisible({ timeout: 30_000 });
  await expect(sheet.getByText('Two more copies, in French and German.')).toBeVisible();
  await sheet.getByRole('button', { name: 'Play it in French' }).click();
  await waitForPicture(page);
  const tried = (await panel.state()).log.filter((e) => e.event === 'open').map((e) => e.source);
  expect(new Set(tried)).toEqual(new Set([copies.find((c) => c.lang === 'fr')!.source]));
});
