import { expect, test } from '../lib/test.ts';
import { beacon, behindLive, waitForPicture } from '../lib/picture.ts';
import { news } from '../lib/catalog.ts';
import type { App } from '../lib/app.ts';

const behind = async (app: App) => behindLive(await beacon(app.page));

/** Seconds of the channel that are on the reel. */
async function recorded(app: App): Promise<number> {
  const found = await app.api<{ groups: { cards: { key: string; title: string }[] }[]; top?: { key: string } }>(
    'GET',
    `search?q=${encodeURIComponent(news.name)}`,
  );
  const { reel } = await app.api<{ reel?: { from: string; to: string }[] }>('GET', `channels/${found.top!.key}`);
  return (reel ?? []).reduce((n, s) => n + (Date.parse(s.to) - Date.parse(s.from)) / 1000, 0);
}

/** Tune, and stay until there is more than a minute to go back to, however long that takes this machine. */
async function tuneWithReel(app: App) {
  await app.watch(news.name);
  await expect.poll(() => recorded(app), { timeout: 150_000, intervals: [2_000] }).toBeGreaterThan(75);
}

test('rewind live by 60 s and return to live', async ({ app, panel }) => {
  test.setTimeout(260_000);
  await tuneWithReel(app);
  const live = app.page.getByRole('button', { name: /^(?:live|jump to live)/i });
  await app.wake();
  const start = await behind(app);
  for (let i = 0; i < 6; i++) await app.key('j'); // back 10 s each
  await expect.poll(() => behind(app)).toBeGreaterThan(start + 50);
  await waitForPicture(app.page);
  expect(await behind(app)).toBeLessThan(start + 75);

  await app.wake();
  await expect(live).toHaveText(/behind/);
  await live.click();
  await expect.poll(() => behind(app)).toBeLessThan(start + 8);
  await expect(live).toHaveText(/^\s*Live\s*$/);
  expect(await panel.ours()).toHaveLength(1);
});

test('a rewind over a break in the channel stays on the reel', async ({ app, panel }) => {
  test.setTimeout(300_000);
  await app.watch(news.name);
  // The channel is on the bar from its first moment, and how far that is back.
  await app.wake();
  await expect(app.says(/^Buffer starts \d+:\d\d/)).toBeVisible();
  await expect.poll(() => recorded(app), { timeout: 150_000, intervals: [1_000] }).toBeGreaterThan(45);
  // Half a minute of it never reaches the house.
  await panel.config({ burstMs: 500 });
  await panel.fail('*', 'stall', { times: '2' });
  const before = await recorded(app);
  await panel.cut();
  await expect.poll(() => recorded(app), { timeout: 120_000, intervals: [1_000] }).toBeGreaterThan(before + 8);
  await waitForPicture(app.page, 30_000);
  const shown = async () => {
    const b = await beacon(app.page);
    expect(b.kind).toBe('live');
    return Date.now() / 1000 - behindLive(b);
  };
  const went: number[] = [];
  let playedOver = 0;
  let last = Infinity;
  for (let i = 0; i < 9; i++) {
    const from = await shown();
    // The step before may have ended a moment before the break, and the picture has played on over it meanwhile.
    if (from - last > 12) playedOver++;
    await app.key('ArrowLeft'); // 5 s at a time, so that one of them falls into the break
    await expect.poll(shown).toBeLessThan(from - 2);
    last = await shown();
    went.push(Math.round(from - last));
    await waitForPicture(app.page, 30_000);
  }
  // One of them goes over the break, to the piece before it, and one more each time it was played over again. The others are
  // what they say, and none asks the archive.
  const steps = `steps of ${went.join(', ')} s, and played over the break ${playedOver} times`;
  expect(went.filter((s) => s > 12).length, steps).toBe(1 + playedOver);
  expect(playedOver, steps).toBeLessThan(3);
  expect((await panel.state()).log.filter((e) => e.source?.startsWith('timeshift')).length).toBe(0);
  // As far back as it goes, and that is said. A channel that keeps the past goes on into the archive instead.
  if ((await panel.live()).some((r) => news.rows.test(r.name) && r.tv_archive)) return;
  for (let i = 0; i < 12; i++) await app.key('j');
  await expect(app.says(/^This goes back to \d+:\d\d/)).toBeVisible();
  await waitForPicture(app.page, 30_000);
});

// The button that offers to record is "Recording options": that is not yet a recording.
const recording = (app: App) => app.button(/^(Recording(?! options)|Waiting to record) /);

test('a recording can be stopped before anything of it is here, and after', async ({ app, panel }) => {
  await app.watch(news.name);
  await app.key('r');
  await app.page.getByRole('menuitem', { name: /^record (?!series)/i }).click();
  // Something of it is here: before that there is nothing to stop, and the menu, once open, stays as it was drawn.
  await expect(app.button(/^Recording(?! options) /)).toBeVisible();
  await app.key('r');
  await app.page.getByRole('menuitem', { name: /^stop recording/i }).click();
  await expect(app.says(/^Saved .* of|^Nothing was recorded yet/)).toBeVisible();
  await app.page.waitForTimeout(3_000);

  // A provider that takes its time: the next channel is asked for and nothing has come yet.
  await panel.config({ firstByteMs: 4_000 });
  const was = app.page.url();
  await app.key('ArrowUp');
  await expect(app.page).not.toHaveURL(was);
  const record = app.page.getByRole('menuitem', { name: /^record (?!series)/i });
  await expect(async () => {
    await app.key('r');
    await expect(record).toBeVisible({ timeout: 500 });
  }).toPass({ timeout: 20_000 });
  await record.click();
  await expect(recording(app)).toBeVisible();
  await app.key('r');
  // Nothing of it is here, so there is nothing to stop and keep; it may have come in just now.
  await app.page.getByRole('menuitem', { name: /^(cancel|stop) recording/i }).click();
  await expect(app.says(/^Nothing was recorded yet|^Saved .* of/)).toBeVisible();
  await waitForPicture(app.page, 30_000); // and the channel itself goes on
});

test('record what is on, stop, keep a part of the reel, and play it back', async ({ app, panel }) => {
  await app.watch(news.name);
  await app.key('r');
  await app.page.getByRole('menuitem', { name: /^record (?!series)/i }).click();
  await expect(app.says(/is being recorded until \d/)).toBeVisible();
  await app.page.waitForTimeout(5_000);
  await app.key('r');
  await app.page.getByRole('menuitem', { name: /^stop recording/i }).click();
  await expect(app.says(/^Saved .* of/)).toBeVisible();

  await app.key('r');
  await app.page.getByRole('menuitem', { name: /save a clip/i }).click();
  const keep = app.page.getByRole('region', { name: 'Save a clip' });
  await expect(keep).toBeVisible();
  await keep
    .getByRole('button', { name: /^save clip/i })
    .last()
    .click();
  await expect(keep).toBeHidden();

  await app.close();
  await app.nav('Library').click();
  await app.page
    .getByRole('navigation', { name: 'Library' })
    .getByRole('link', { name: /^Recordings/ })
    .click();
  const recorded = app.page.getByRole('region', { name: 'Recorded' });
  await expect(recorded.getByRole('link').filter({ hasText: news.name })).toHaveCount(2);
  // The provider is not needed for this.
  await expect.poll(async () => (await panel.ours()).length, { timeout: 20_000 }).toBe(0);
  await panel.fail('*', 'refuse');
  await recorded.getByRole('link').first().click();
  await waitForPicture(app.page);
  const kept = await beacon(app.page);
  expect(kept.kind).toBe('live');
  expect(behindLive(kept), 'a recording replays what was on then').toBeGreaterThan(10);
  expect(await panel.ours()).toHaveLength(0);
});
