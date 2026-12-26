import type { Page } from '@playwright/test';
import { expect, test } from '../lib/test.ts';
import { beacon, behindLive, waitForPicture } from '../lib/picture.ts';
import { studio } from '../lib/catalog.ts';

// The reel holds these channels as they came. No browser shows them like that, so each segment of the picture is
// made for the one that asks.

/** Watches the player for a while: how far it moved on, how many pictures a second it showed, and what went wrong. */
async function run(page: Page, seconds: number) {
  return page.evaluate(async (seconds) => {
    const video = [...document.querySelectorAll('video')].find((v) => v.videoWidth > 0)!;
    const wrong: string[] = [];
    video.addEventListener('error', () => wrong.push(video.error?.message ?? 'error'));
    video.addEventListener('waiting', () => wrong.push(`waiting at ${video.currentTime.toFixed(2)}`));
    const shown = () => video.getVideoPlaybackQuality().totalVideoFrames;
    const at = video.currentTime;
    const had = shown();
    const since = performance.now();
    await new Promise((done) => setTimeout(done, seconds * 1000));
    const took = (performance.now() - since) / 1000;
    const moved = video.currentTime - at;
    return { ran: moved / took, rate: (shown() - had) / moved, wrong };
  }, seconds);
}

test('old broadcast formats play in a browser at the rate they were filmed', async ({ app, panel }) => {
  test.setTimeout(150_000);
  await app.enter(studio.old);
  const p = await waitForPicture(app.page, 40_000);
  expect(p.height).toBe(576);
  const seen = await run(app.page, 15);
  expect(seen.wrong).toEqual([]);
  expect(seen.ran, 'the picture runs').toBeGreaterThan(0.97);
  expect(seen.rate, '25 pictures of two fields each').toBeGreaterThan(47);
  expect(seen.rate).toBeLessThan(53);

  // Back to where nobody has been, and forward again.
  const start = behindLive(await beacon(app.page));
  await app.key('j');
  await expect.poll(async () => behindLive(await beacon(app.page))).toBeGreaterThan(start + 7);
  await waitForPicture(app.page);
  await app.key('l');
  await expect.poll(async () => behindLive(await beacon(app.page))).toBeLessThan(start + 5);
  await waitForPicture(app.page);

  await app.key('q');
  await expect(app.sheet).toContainText('The picture is converted for this screen');
  expect(await panel.ours()).toHaveLength(1);
});

test('a channel in 1080i with several languages', async ({ app, otherScreen, panel }) => {
  test.setTimeout(150_000);
  await app.enter(studio.fields);
  expect((await waitForPicture(app.page, 60_000)).height).toBe(1080);
  const second = await otherScreen('Kitchen');
  await second.enter(studio.fields);
  expect((await waitForPicture(second.page, 60_000)).height).toBe(1080);
  expect(await panel.ours()).toHaveLength(1);
});
