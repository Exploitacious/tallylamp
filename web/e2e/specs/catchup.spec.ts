import { expect, test } from '../lib/test.ts';
import { beacon, behindLive, waitForPicture } from '../lib/picture.ts';

interface Program {
  t: string;
  s: number;
  e: number;
}
interface Window {
  channels: { key: string; name: string; catchup?: number }[];
  rows: Program[][];
}

test('replay a program that was on earlier today', async ({ app, panel }) => {
  // A channel that keeps the past, and something it showed two or three hours ago.
  const now = Math.floor(Date.now() / 1000);
  const from = Math.floor((now - 4 * 3600) / 1800) * 1800;
  const w = await app.api<Window>('GET', `guide?scope=mine&limit=100&hours=3&from=${from}`);
  const i = w.channels.findIndex(
    (c, n) => (c.catchup ?? 0) > 0 && w.rows[n]!.some((p) => p.e < now - 3600 && p.s >= from),
  );
  expect(i, 'a channel with catch-up and listings').toBeGreaterThanOrEqual(0);
  const program = w.rows[i]!.find((p) => p.e < now - 3600 && p.s >= from)!;

  await app.page.goto(`${app.url}/channel/${encodeURIComponent(w.channels[i]!.key)}?at=${program.s}`);
  const row = app.page.getByRole('region', { name: 'Schedule' }).locator(`[data-s="${program.s}"]`);
  await expect(row).toContainText(program.t);
  await row.getByRole('button').first().click();
  await waitForPicture(app.page, 30_000);
  const at = await beacon(app.page);
  expect(at.kind).toBe('archive');
  const shown = Date.now() / 1000 - behindLive(at);
  // The archive begins on a whole minute; what comes before the moment is not shown.
  expect(shown).toBeGreaterThan(program.s - 3);
  expect(shown).toBeLessThan(program.s + 60);
  expect(await panel.ours()).toHaveLength(1);

  // Skipping inside it stays in the archive, and does not cost a second connection.
  await app.key('l');
  await expect
    .poll(async () => behindLive(await beacon(app.page)), { timeout: 40_000 })
    .toBeLessThan(behindLive(at) - 5);
  await waitForPicture(app.page);
  expect(await panel.ours()).toHaveLength(1);

  // Back to what is on now with one press.
  await app.wake();
  await app.page.getByRole('button', { name: 'Watch live' }).click();
  await expect.poll(async () => (await beacon(app.page)).kind, { timeout: 20_000 }).toBe('live');
});
