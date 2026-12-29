/** A running recording says when it ends wherever it is named, also where there is little room for words. */
import { expect, test } from '../lib/test.ts';
import { channelKey, news } from '../lib/catalog.ts';

const channel = channelKey(news.name);
const title = 'The closing quarter hour of a very long evening, kept for another day';

test('the lamp, Home and Activity name it by its booking and say its end whole', async ({ app }) => {
  const { page } = app;
  const start = Math.floor(Date.now() / 60_000) * 60;
  await app.api('POST', 'recordings', { channel, title, start, stop: start + 600, fromReel: true });
  const line = () => app.api<{ recording?: { until: number } }>('GET', 'line');
  await expect.poll(async () => (await line()).recording?.until).toBeTruthy();
  const until = await page.evaluate(
    (at: number) => {
      const d = new Date(at * 1000);
      return `${d.getHours() % 12 || 12}:${String(d.getMinutes()).padStart(2, '0')} ${d.getHours() < 12 ? 'AM' : 'PM'}`;
    },
    (await line()).recording!.until,
  );

  // In TV mode the words are large and the name is long: the name gives way, the end does not.
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.addInitScript(() => localStorage.setItem('tl-look', '{"theme":"dark","density":"auto","tv":true}'));
  await page.goto(app.url);
  const lamp = page.locator('button.lamp');
  const end = lamp.getByText(`until ${until}`);
  await expect(end).toBeInViewport({ ratio: 1 });
  const fits = async () => {
    const [outer, inner] = [(await lamp.boundingBox())!, (await end.boundingBox())!];
    return inner.x + inner.width <= outer.x + outer.width && inner.y + inner.height <= outer.y + outer.height;
  };
  expect(await fits()).toBe(true);
  // And the end does not take the name's room: it stands under it, and the name has most of the button.
  const [called, under] = [(await lamp.getByText(title).boundingBox())!, (await end.boundingBox())!];
  expect(under.y).toBeGreaterThan(called.y + called.height / 2);
  expect(called.width).toBeGreaterThan(400);
  await expect(page.getByRole('heading', { name: title })).toBeVisible();
  await expect(page.getByText(`Until ${until}`, { exact: true })).toBeVisible();

  // Activity across the room: where the line takes two, the time is not parted from its "PM".
  await page.keyboard.press('h');
  const lines = () =>
    page
      .getByRole('dialog')
      .getByText(`until ${until}`)
      .evaluate((el, time) => {
        const words = el.firstChild!.nodeType === 3 ? el.firstChild! : el;
        const range = document.createRange();
        const at = words.textContent!.indexOf(time);
        range.setStart(words, at);
        range.setEnd(words, at + time.length);
        return range.getClientRects().length;
      }, until);
  await expect.poll(lines).toBe(1);
  await page.keyboard.press('Escape');

  // Activity, on a small phone with text twice the size: the line that says the end is not cut short.
  await page.setViewportSize({ width: 320, height: 640 });
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Page.enable');
  await cdp.send('Page.setFontSizes', { fontSizes: { standard: 32, fixed: 26 } });
  await page.goto(app.url);
  await page.keyboard.press('h');
  const said = page.getByRole('dialog').getByText(`until ${until}`);
  await expect(said).toBeVisible();
  expect(await said.evaluate((el) => el.scrollHeight <= el.clientHeight + 1)).toBe(true);
});
