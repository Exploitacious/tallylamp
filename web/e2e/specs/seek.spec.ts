/** Going somewhere in a film that is still on its way into the house. */
import { expect, test } from '../lib/test.ts';
import { beacon, picture, waitForPicture } from '../lib/picture.ts';
import { film } from '../lib/catalog.ts';

const SLOW = 300_000; // bytes a second

for (const ext of ['mkv', 'mp4'] as const) {
  test(`three presses right after the start of a slow ${ext} go all the way`, async ({ app, panel }) => {
    test.setTimeout(150_000);
    await panel.config({ movieRate: SLOW });
    await app.enter(await film(panel, ext));
    await waitForPicture(app.page, 45_000);
    await app.wake();
    const whole = Number(await app.bar.getAttribute('aria-valuemax'));
    expect(whole, 'the running time is known from the start').toBeGreaterThan(110);
    for (let i = 0; i < 3; i++) await app.key('l');

    // Said at once, and kept while the picture is on its way.
    const wanted = Number(await app.bar.getAttribute('aria-valuenow'));
    expect(wanted).toBeGreaterThanOrEqual(90);
    expect(Number(await app.bar.getAttribute('aria-valuemax'))).toBe(whole);
    await expect
      .poll(
        async () => {
          expect(Number(await app.bar.getAttribute('aria-valuenow'))).toBeGreaterThanOrEqual(wanted - 1);
          return (await beacon(app.page)).value;
        },
        { timeout: 60_000 },
      )
      .toBeGreaterThanOrEqual(wanted - 3);
    await waitForPicture(app.page, 30_000);
    expect((await picture(app.page))!.paused).toBe(false);
  });
}
