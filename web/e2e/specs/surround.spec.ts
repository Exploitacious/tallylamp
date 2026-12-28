import type { Page } from '@playwright/test';
import { expect, test } from '../lib/test.ts';
import type { App } from '../lib/app.ts';
import { beacon, behindLive, waitForPicture } from '../lib/picture.ts';
import { studio } from '../lib/catalog.ts';

/** What came out of the player for a while: how loud each channel was, and the longest silence. */
interface Heard {
  /** Per quarter of a second: how loud the channel's own tone is in each of the six. */
  loud: number[][];
  /** Milliseconds. */
  silence: number;
  /** Seconds the clock of the picture moved on, of the seconds that went by. */
  moved: number;
  took: number;
  errors: string[];
}

const TONES = [300, 500, 700, 60, 1100, 1300];

/** Listens to the player itself, before the machine's loudspeakers are taken into account. */
async function listen(page: Page, seconds: number): Promise<Heard> {
  return page.evaluate(
    async ({ seconds, tones }) => {
      const video = [...document.querySelectorAll('video')].find((v) => v.videoWidth > 0)!;
      type Tapped = Window & { tapped?: { context: AudioContext; from: MediaElementAudioSourceNode } };
      const w = window as Tapped;
      if (!w.tapped) {
        const context = new AudioContext();
        await context.resume();
        w.tapped = { context, from: context.createMediaElementSource(video) };
      }
      const { context, from } = w.tapped;
      const size = 1024;
      const ear = context.createScriptProcessor(size, 6, 1);
      ear.channelInterpretation = 'discrete';
      ear.channelCountMode = 'explicit';
      const errors: string[] = [];
      video.addEventListener('error', () => errors.push(video.error?.message ?? 'error'));
      video.addEventListener('waiting', () => errors.push(`waiting at ${video.currentTime.toFixed(2)}`));
      const loud: number[][] = [];
      // Each buffer is measured by itself, faded at both ends, and a quarter second is the mean of twelve. A busy page
      // is not handed every buffer, and one sum across such a gap cancels itself: a tone that is there read as absent.
      const fade = Float32Array.from({ length: size }, (_, i) => 1 - Math.cos((2 * Math.PI * i) / size));
      let kept: number[][] = [];
      let quiet = 0;
      let silence = 0;
      ear.onaudioprocess = (e) => {
        const now = tones.map((_, c) => e.inputBuffer.getChannelData(c).slice());
        for (let i = 0; i < size; i++) {
          if (Math.abs(now[0]![i]!) + Math.abs(now[1]![i]!) > 0.002) quiet = 0;
          else silence = Math.max(silence, ++quiet);
        }
        kept.push(
          tones.map((hz, c) => {
            let re = 0;
            let im = 0;
            now[c]!.forEach((x, i) => {
              const at = (2 * Math.PI * hz * i) / context.sampleRate;
              re += x * fade[i]! * Math.cos(at);
              im += x * fade[i]! * Math.sin(at);
            });
            return (2 * Math.hypot(re, im)) / size;
          }),
        );
        if (kept.length < 12) return;
        loud.push(tones.map((_, c) => Math.round((100 * kept.reduce((n, k) => n + k[c]!, 0)) / kept.length) / 100));
        kept = [];
      };
      from.connect(ear);
      ear.connect(context.destination);
      const at = video.currentTime;
      const since = performance.now();
      await new Promise((done) => setTimeout(done, seconds * 1000));
      const took = (performance.now() - since) / 1000;
      ear.disconnect();
      from.disconnect(ear);
      return {
        loud: loud.slice(1), // it begins in the middle of something
        silence: Math.round((silence / context.sampleRate) * 1000),
        moved: video.currentTime - at,
        took,
        errors,
      };
    },
    { seconds, tones: TONES },
  );
}

/** Where the panel's sound is in its turn at a moment of its own clock: 5.1 for the first 12 of 24 s, then stereo. */
const turn = (unix: number) => (unix % (2 ** 33 / 90_000)) % 24;

/**
 * Waits for a program in 5.1 to have just begun. On a machine with two loudspeakers Chrome settles for good on as many
 * channels as it meets first, so whatever comes after commercials would be measured in stereo. `later` puts the moment
 * off by that many seconds.
 */
async function programBegins(page: Page, later = 0) {
  const burst = 6; // the panel sends this much of the past at once
  await expect
    .poll(() => turn(Date.now() / 1000 - burst - later), { timeout: 30_000, intervals: [200] })
    .toBeLessThan(2);
  await page.bringToFront();
}

/**
 * Puts a screen on a channel that another screen has already, so that the first sound it meets is 5.1. The first viewer
 * begins where the ingest began, and so does a later one while the channel has been on only for some seconds: no waiting
 * moves that, which is why the channel has to begin in a program. After that a later one begins some seconds behind the
 * edge, and how many depends on the stream and the machine. So where it began is read off the picture, and when that was
 * not in a program it is loaded anew at a moment chosen by what was read.
 */
async function joinsInSurround(screen: App, name: string) {
  let later = 0;
  for (let attempt = 1; ; attempt++) {
    await programBegins(screen.page, later);
    await screen.watch(name);
    const began = turn(Date.now() / 1000 - behindLive(await beacon(screen.page)));
    if (began > 1 && began < 10) return;
    expect(attempt, `it began at ${began.toFixed(1)} s of 24, in or next to the commercials`).toBeLessThan(4);
    later = (later + 4 - began + 24) % 24;
    await screen.close();
    await screen.page.reload();
  }
}

/** Seconds of 5.1 and of stereo among what was heard. */
const all = (h: Heard) => h.loud.filter((l) => l.every((x) => x > 0.1)).length / 4;
const front = (h: Heard) =>
  h.loud.filter((l) => l[0]! > 0.1 && l[1]! > 0.1 && l.slice(2).every((x) => x < 0.03)).length / 4;

for (const [codec, name] of [
  ['Dolby', studio.dolby],
  ['AAC', studio.aac],
] as const) {
  test(`5.1 in ${codec} goes on through commercials in stereo`, async ({ app, panel }) => {
    const prefs = await app.api<{ prefs: object }>('GET', 'boot');
    await app.api('PUT', 'prefs', { ...prefs.prefs, sound: 'always' }); // this machine has two loudspeakers
    await app.page.reload();
    await programBegins(app.page);
    await app.watch(name);
    const heard = await listen(app.page, 30); // 12 s of each in turn
    expect(all(heard), `5.1, every channel in its place: ${JSON.stringify(heard.loud)}`).toBeGreaterThan(5);
    expect(front(heard), 'stereo').toBeGreaterThan(5);
    expect(heard.errors).toEqual([]);
    expect(heard.silence, 'a gap in the sound').toBeLessThan(120);
    expect(heard.moved / heard.took, 'the picture runs').toBeGreaterThan(0.97);
    expect(await panel.ours()).toHaveLength(1);
  });
}

test('two screens get the sound they need from one connection', async ({ app, otherScreen, panel }) => {
  test.setTimeout(180_000); // the second screen may have to wait for its moment more than once
  await programBegins(app.page, 2); // what is kept of the channel begins here, two seconds into a program or more
  await app.watch(studio.dolby);
  const second = await otherScreen('Theater');
  const { prefs } = await second.api<{ prefs: object }>('GET', 'boot');
  await second.api('PUT', 'prefs', { ...prefs, sound: 'always' });
  await second.page.reload();
  await joinsInSurround(second, studio.dolby);
  const both = await Promise.all([listen(app.page, 14), listen(second.page, 14)]);
  expect(all(both[1]), 'the theater has 5.1').toBeGreaterThan(1);
  expect(all(both[0]), 'the desk has two channels').toBe(0);
  for (const h of both) {
    expect(h.silence).toBeLessThan(120);
    expect(h.moved / h.took).toBeGreaterThan(0.95);
  }
  expect(await panel.ours()).toHaveLength(1);

  await app.key('q');
  await expect(app.sheet).toContainText(
    /720p, (5\.1\. Stereo, made from 5\.1|stereo\. Audio converted for this device)\./,
  );
  await second.key('q');
  await expect(second.sheet).toContainText(
    /720p, (5\.1\. 5\.1, converted for this device|stereo\. Audio converted for this device)\./,
  );
});

// This Chrome has no HEVC, so what it shows has been made for it.
test('an HDR channel on a screen without HDR', async ({ app }) => {
  await app.enter(studio.hdr);
  const p = await waitForPicture(app.page, 40_000);
  expect(p.height).toBe(720);
  await app.key('q');
  await expect(app.sheet).toContainText('720p HDR, 5.1');
  await expect(app.sheet).toContainText('Converted to 720p without HDR');
});
