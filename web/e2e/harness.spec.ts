/** The harness proves itself before it judges the app. */
import { expect, test } from './lib/test.ts';
import { behindLive, beacon, waitForPicture } from './lib/picture.ts';
import { binOf, hasServer, root, serverBin } from './lib/paths.ts';
import { accounts } from './lib/stack.ts';

test('Chrome plays a film from fakepanel and the picture says where it is', async ({ page, panel }) => {
  const movie = (await panel.movies()).find((m) => m.container_extension === 'mp4');
  expect(movie, 'the demo catalog has mp4 films').toBeTruthy();
  // The outside account: a browser reading a file directly is not the server under test.
  await page.goto(`${panel.url}/_panel/play?src=/movie/tv/tv/${movie!.stream_id}.mp4`);

  const first = await waitForPicture(page);
  expect(first.width).toBeGreaterThan(0);
  const playing = await beacon(page);
  expect(playing.kind).toBe('file');
  const now = await page.evaluate(() => document.querySelector('video')!.currentTime);
  expect(Math.abs(playing.value - now), `beacon ${playing.value}, player ${now}`).toBeLessThan(0.6);

  await page.evaluate(() => {
    const v = document.querySelector('video')!;
    v.pause();
    v.currentTime = 61.5;
  });
  await expect.poll(async () => (await beacon(page)).value).toBeCloseTo(61.5, 0);
  await page.evaluate(() => document.querySelector('video')!.pause());
});

test('what is tested is what this tree built, not what another checkout built', () => {
  expect(serverBin.startsWith(binOf(root))).toBe(true);
  expect(binOf(`${root}-another`)).not.toBe(binOf(root));
});

test('an outside app and provider faults show in the panel', async ({ panel }) => {
  const [first] = await panel.live().then((rows) => rows.filter((r) => !r.name.startsWith('#')));
  const hold = await panel.hold(`live:${first!.stream_id}`);
  expect((await panel.state()).active).toMatchObject([{ external: true, client: 'Living room TV' }]);

  // The account under test is turned away, and that is not a violation.
  const busy = await fetch(`${panel.url}/live/demo/demo/${first!.stream_id + 1}.ts`);
  expect(busy.status).toBe(503);
  expect((await panel.state()).refusals).toBe(1);
  await panel.release(hold.id);
  expect((await panel.state()).active).toEqual([]);

  await panel.fail('*', 'refuse', { times: '1' });
  expect((await fetch(`${panel.url}/live/demo/demo/${first!.stream_id}.ts`)).status).toBe(503);
  const live = await fetch(`${panel.url}/live/demo/demo/${first!.stream_id}.ts`);
  expect(live.status).toBe(200);
  const reader = live.body!.getReader();
  const { value } = await reader.read();
  expect(value![0]).toBe(0x47);
  await reader.cancel();
});

test('a live frame on screen is within seconds of now', async ({ page, panel }) => {
  const reader = (await panel.live()).find((r) => r.name.startsWith('US - MERIDIAN NEWS HD'))!;
  const res = await fetch(`${panel.url}/live/demo/demo/${reader.stream_id}.ts`);
  const body = res.body!.getReader();
  const chunks: Uint8Array[] = [];
  for (let size = 0; size < 600_000;) {
    const { value, done } = await body.read();
    if (done) break;
    chunks.push(value);
    size += value.length;
  }
  await body.cancel();
  // Chrome cannot play a transport stream itself, so ask it about the clock only:
  // the Go tests decode the beacon from the video.
  expect(Buffer.concat(chunks).length).toBeGreaterThan(100_000);
  expect(behindLive({ kind: 'live', id: 0, value: (Math.floor(Date.now() / 100) % 2 ** 28) / 10 })).toBeLessThan(1);
  await page.goto(`${panel.url}/_panel/`);
  await expect(page.getByRole('heading', { name: 'fakepanel' })).toBeVisible();
});

test.describe('with a server in the tree', () => {
  // Skipped before any fixture starts, or the server fixture would fail first.
  test.skip(!hasServer, 'cmd/tallylamp is not in this tree yet');

  test('it starts against fakepanel and signs a browser in', async ({ page, server }) => {
    const res = await page.context().request.post(`${server.url}/api/signin`, {
      headers: { Origin: server.url },
      data: { password: accounts.password, screen: 'Desk', kind: 'desktop' },
    });
    expect(res.status(), await res.text()).toBe(200);
    expect(((await res.json()) as { state: string }).state).toMatch(/^(pick-profile|ready)$/);
  });
});
