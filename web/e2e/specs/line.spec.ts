/** Two screens and one line: every case and its words are in docs/LINE.md. */
import { expect, test } from '../lib/test.ts';
import { beacon, waitForPicture } from '../lib/picture.ts';
import { api } from '../lib/house.ts';
import { channelKey, film, literal, news, other, unkept } from '../lib/catalog.ts';
import type { App } from '../lib/app.ts';
import type { Panel } from '../lib/panel.ts';

const onScreen = async (app: App) => (await beacon(app.page)).id;
const shows = async (app: App, panel: Panel, rows: RegExp) =>
  expect
    .poll(async () => (await panel.channelIds(rows)).map((i) => i % 4096).includes(await onScreen(app)), {
      timeout: 20_000,
    })
    .toBe(true);

type Another = (name: string, kind?: string, profile?: string) => Promise<App>;

// The house asks about a recording of something it cannot fetch later. Whoever agrees to switch is sent to that channel,
// and may hear that their own picture was taken before the new one is granted.
test.describe('giving way to a recording', () => {
  test.use({ serviceWorkers: 'block' }); // the request for the new picture is held back by the browser's routing

  test('the screen that agrees goes over to its channel, also when the old picture ends first', async ({
    app,
    panel,
  }) => {
    await app.watch(news.name);
    let held = 0;
    // Longer than the house takes to look at its sessions (a second), so that the end of the old one comes first.
    await app.page.route(api('play'), async (route) => {
      held++;
      await new Promise((done) => setTimeout(done, 4_000));
      await route.continue();
    });
    const channel = channelKey(unkept.name);
    const start = Math.floor(Date.now() / 1000) + 20;
    await app.api('POST', 'recordings', { channel, start, stop: start + 600, title: 'Porch Hour', padStart: 0 });
    await app.question.getByRole('button').first().click(); // the first answer is to switch, when it starts
    await expect(app.page).toHaveURL(new RegExp(`/watch/${channel}$`), { timeout: 40_000 });
    await shows(app, panel, unkept.rows);
    await waitForPicture(app.page);
    expect(held).toBe(1);
    expect(await panel.ours()).toHaveLength(1);
  });
});

test('join from a second screen without a second connection', async ({ app, otherScreen, panel }) => {
  await app.watch(news.name);
  const tablet = await otherScreen('Kitchen iPad', 'tablet');
  await tablet.watch(news.name);
  await expect(tablet.says(/^Joined Desk on /)).toBeVisible();
  expect(await onScreen(tablet)).toBe(await onScreen(app));
  const state = await panel.state();
  expect(await panel.ours()).toHaveLength(1);
  expect(state.overlaps).toBe(0);
  // When the first one goes, the second one's picture goes on.
  await app.close();
  await tablet.page.waitForTimeout(2_000);
  await waitForPicture(tablet.page);
  expect((await panel.state()).opens).toBe(state.opens);
});

test('your own other screen: nobody is asked, and your place is kept', async ({ app, otherScreen, panel }) => {
  await app.watch(news.name);
  const tablet = await otherScreen('Kitchen iPad', 'tablet');
  await tablet.enter(other.name);
  await expect(tablet.sheet).toContainText(/You're watching .+ on Desk/);
  await expect(tablet.sheet.getByRole('button', { name: /ask/i })).toHaveCount(0);
  await expect(tablet.sheet).toContainText('Stops Desk; your place is kept');
  await tablet.choose(/^switch now/i);
  await shows(tablet, panel, other.rows);
  await expect(
    app.page
      .getByRole('button', { name: 'Resume' })
      .or(app.says(/switched to/))
      .first(),
  ).toBeVisible();
});

test.describe('somebody else has the line', () => {
  /** Mila watches the news on Desk; Sam wants something else on the tablet. */
  async function wants(app: App, otherScreen: Another) {
    await app.addPerson('Mila');
    const desk = await otherScreen('Sofa', 'desktop', 'Mila');
    await desk.watch(news.name);
    await app.enter(other.name);
    await expect(app.sheet).toContainText(/Mila is watching .+ on Sofa/);
    return desk;
  }

  test('join the stream', async ({ app, otherScreen, panel }) => {
    const mila = await wants(app, otherScreen);
    await app.choose(/join stream/i);
    await waitForPicture(app.page);
    expect(await onScreen(app)).toBe(await onScreen(mila));
    expect(await panel.ours()).toHaveLength(1);
  });

  test('ask to switch, and they let you', async ({ app, otherScreen, panel }) => {
    const mila = await wants(app, otherScreen);
    await app.choose(/ask to switch/i);
    await expect(app.sheet).toContainText(/asking mila/i);
    await expect(mila.question).toContainText(/Sam wants to watch .+/);
    await mila.question.getByRole('button', { name: /allow switch/i }).click();
    await shows(app, panel, other.rows);
    await waitForPicture(app.page);
  });

  test('ask to switch, and they keep watching', async ({ app, otherScreen }) => {
    const mila = await wants(app, otherScreen);
    await app.choose(/ask to switch/i);
    await mila.question.getByRole('button', { name: /keep watching/i }).click();
    await expect(app.sheet).toContainText('Mila is still watching.');
    await waitForPicture(mila.page);
  });

  test('ask to switch, and nobody answers', async ({ app, otherScreen }) => {
    const mila = await wants(app, otherScreen);
    await app.choose(/ask to switch/i);
    await expect(mila.question).toBeVisible();
    await expect(app.sheet).toContainText('Mila is still watching.', { timeout: 30_000 });
    await expect(mila.question).toHaveCount(0);
    await waitForPicture(mila.page);
  });

  test('switch now stops them, says who did it, and keeps their place', async ({ app, otherScreen, panel }) => {
    const mila = await wants(app, otherScreen);
    await expect(app.sheet).toContainText('Stops Sofa; their place is kept');
    await app.choose(/^switch now/i);
    await shows(app, panel, other.rows);
    await expect(mila.says(/Sam switched to .+\. Your place is saved\./)).toBeVisible();
    // Going on is a question again: Sam has the line now.
    await mila.button('Switch back').click();
    await expect(mila.sheet).toContainText('Sam is watching');
  });

  test('a movie needs the line while they watch live', async ({ app, otherScreen, panel }) => {
    const title = await film(panel);
    await app.addPerson('Mila');
    const mila = await otherScreen('Sofa', 'desktop', 'Mila');
    await mila.watch(news.name);
    await app.enter(title);
    await expect(app.sheet).toContainText(/needs (about|a few) .*to save to the server/i);
    await expect(app.sheet).toContainText(/pauses .* for mila/i);
    await app.choose(/save to server later/i);
    await expect(app.says(/will save to the server when nothing is streaming/)).toBeVisible();
    await waitForPicture(mila.page);
    // It comes when Mila is done, by itself, and then plays without the line.
    await mila.close();
    await expect(app.says(literal(`${title} is saved on the server`))).toBeVisible({ timeout: 45_000 });
    await panel.fail('*', 'refuse');
    await app.enter(title);
    await waitForPicture(app.page);
  });

  test('their movie is still coming in', async ({ app, otherScreen, panel }) => {
    const title = await film(panel);
    await panel.config({ movieRate: 350_000 }); // slowly: it takes most of its own length
    await app.addPerson('Mila');
    const mila = await otherScreen('Sofa', 'desktop', 'Mila');
    await mila.enter(title);
    await waitForPicture(mila.page, 40_000);
    await app.enter(news.name);
    await expect(app.sheet).toContainText(literal(`${title} is still saving to the server for Mila`));
    await expect(app.sheet).toContainText("Mila's movie may pause");
    await app.choose(/start now/i);
    await shows(app, panel, news.rows);
    await waitForPicture(app.page);
    expect((await panel.state()).violations).toBe(0);
  });
});

test.describe('another app has the line', () => {
  async function outside(app: App, panel: Panel) {
    // A name for it, as somebody would give it in Settings. Until then it is "The TV".
    await app.api('PUT', 'house', { names: [{ addr: '192.0.2.20', name: 'Living room TV' }] });
    const [id] = await panel.channelIds(news.rows);
    await panel.hold(`live:${id}`, 'Living room TV');
    await app.enter(other.name);
    await expect(app.sheet).toContainText(/Living room TV is watching .+/);
    await expect(app.sheet).toContainText('Tallylamp plays one stream from your provider at a time.');
  }

  test('join the stream', async ({ app, panel }) => {
    await outside(app, panel);
    await app.choose(/^watch .* too/i);
    await waitForPicture(app.page);
    expect(await panel.ours()).toHaveLength(1);
    expect((await panel.state()).active.some((c) => c.external)).toBe(true);
  });

  test('switch stops the other app, and says so first', async ({ app, panel }) => {
    await outside(app, panel);
    await expect(app.sheet).toContainText('Stops the living room TV');
    await app.choose(/^switch to/i);
    // Nobody in front of that TV can be asked: one tap is not enough, and it can be left on.
    await expect(app.sheet.getByRole('button', { name: 'Stop the living room TV now' })).toBeVisible();
    await app.choose('Cancel');
    expect((await panel.state()).active.some((c) => c.external)).toBe(true);
    await app.choose(/^switch to/i);
    await app.choose('Stop the living room TV now');
    await shows(app, panel, other.rows);
    await waitForPicture(app.page);
    expect((await panel.state()).active.some((c) => c.external)).toBe(false);
  });

  test('tell me when it is free', async ({ app, panel }) => {
    await outside(app, panel);
    await app.choose(/notify me when/i);
    await expect(app.says(/we'll notify you/i)).toBeVisible();
    await panel.release();
    await expect(app.says(/can start now/i)).toBeVisible({ timeout: 25_000 });
  });

  test('the TV waits for a line that was taken from it, and is given it back', async ({ app, otherScreen, panel }) => {
    await app.api('PUT', 'house', { names: [{ addr: '127.0.0.1', name: 'Living room TV' }] });
    const [id] = await panel.channelIds(news.rows);
    const tv = panel.tv(id!);
    await expect.poll(() => tv.got, { timeout: 15_000 }).toBe(1);
    await app.enter(other.name);
    await app.choose(/^switch to/i);
    await app.choose('Stop the living room TV now');
    await shows(app, panel, other.rows);
    await waitForPicture(app.page);

    // It goes on asking, and the house says so: on the screen that has the line, and on every other.
    await expect(async () => {
      await app.wake(); // the controls it stands in go away by themselves
      await expect(app.says('Living room TV is waiting')).toBeVisible({ timeout: 1_000 });
    }).toPass({ timeout: 25_000 });
    const phone = await otherScreen('Kitchen iPad', 'tablet');
    await expect(phone.says(literal(`It keeps trying to play ${news.name}`))).toBeVisible({ timeout: 15_000 });
    expect(tv.got).toBe(1);

    await phone.button('Return connection').click();
    await expect(app.says('You returned the connection to the living room TV. Your place is saved.')).toBeVisible();
    await expect.poll(() => tv.got, { timeout: 15_000 }).toBe(2);
    await expect(phone.says('Living room TV is waiting')).toHaveCount(0);
    // Nothing of ours is in its way any more: the browser can watch along, without a second connection.
    await app.button(literal(`Join ${news.name}`)).click();
    await shows(app, panel, news.rows);
    expect((await panel.state()).violations).toBe(0);
    await tv.off();
  });

  test('the TV takes the line: it gets it, and the browser can join or take it back', async ({ app, panel }) => {
    await app.watch(other.name);
    const [id] = await panel.channelIds(news.rows);
    // As a TV app does: it asks, and goes on asking.
    const tv = new AbortController();
    const watching = (async () => {
      while (!tv.signal.aborted) {
        const res = await fetch(`${panel.url}/live/tv/tv/${id}.ts`, { signal: tv.signal }).catch(() => undefined);
        if (res?.ok) {
          const reader = res.body!.getReader();
          while (!(await reader.read().catch(() => ({ done: true }))).done);
        }
        await new Promise((r) => setTimeout(r, 1_000));
      }
    })();
    await expect(app.says(/switched to .*your place is saved/i)).toBeVisible({ timeout: 20_000 });
    await app.button(/^Watch .+ too/).click();
    await shows(app, panel, news.rows);
    await waitForPicture(app.page);
    tv.abort();
    await watching;
  });
});

test.describe('a recording has the line', () => {
  /** Mila's screen shows nothing; the news is being recorded. */
  async function recording(app: App, otherScreen: Another) {
    await app.watch(news.name);
    await app.key('r');
    await app.page.getByRole('menuitem', { name: /^record (?!series)/i }).click();
    await expect(app.says(/is being recorded until \d/)).toBeVisible();
    await app.page.waitForTimeout(2_000);
    await app.close();
    const tablet = await otherScreen('Kitchen iPad', 'tablet');
    await tablet.enter(other.name);
    await expect(tablet.sheet).toContainText(/Recording .+ until \d/);
    return tablet;
  }

  for (const [option, kind] of [
    [/watch from beginning/i, 'reel'],
    [/watch live/i, 'live'],
  ] as const)
    test(`${kind === 'live' ? 'watch live' : 'watch from beginning'}`, async ({ app, otherScreen, panel }) => {
      const tablet = await recording(app, otherScreen);
      const opens = (await panel.state()).opens;
      await tablet.choose(option);
      await waitForPicture(tablet.page);
      await shows(tablet, panel, news.rows);
      expect((await panel.state()).opens, 'it plays from the house').toBe(opens);
    });

  test('stop the recording', async ({ app, otherScreen, panel }) => {
    const tablet = await recording(app, otherScreen);
    await tablet.choose(/stop recording/i);
    await shows(tablet, panel, other.rows);
    await waitForPicture(tablet.page);
    const kept = await tablet.api<{ state: string }[]>('GET', 'recordings');
    expect(kept.map((r) => r.state)).toEqual([expect.stringMatching(/done|partial/)]);
  });

  test('notify me when it ends', async ({ app, otherScreen }) => {
    const tablet = await recording(app, otherScreen);
    await tablet.choose(/notify me when/i);
    await expect(tablet.says(/we'll notify you when/i)).toBeVisible();
  });
});

test('the question goes when whoever it is about stops, and what was asked for plays', async ({
  app,
  otherScreen,
  panel,
}) => {
  await app.watch(other.name);
  const phone = await otherScreen('Kitchen phone', 'phone');
  await phone.page.goto(`${phone.url}/watch/${encodeURIComponent(channelKey(news.name))}`);
  await expect(phone.sheet.getByRole('button', { name: 'Join stream' })).toBeVisible();

  await app.api('POST', 'line/stop', {});
  await expect(phone.sheet).toBeHidden();
  await waitForPicture(phone.page, 30_000);
  await shows(phone, panel, news.rows);
});
