/**
 * Home, the guide, search and the player with the browser's text set large and TV mode off: nothing is left past an edge
 * that no finger can scroll to, nothing lies over something else, and no name is ended after a few letters. The other
 * pages are in large-pages.spec.ts.
 */
import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../lib/test.ts';
import { channelKey, film, literal, news, other, unkept } from '../lib/catalog.ts';
import type { App } from '../lib/app.ts';
import type { Panel } from '../lib/panel.ts';
import { cut, type Shape, shaped } from '../lib/shape.ts';
import { waitForPicture } from '../lib/picture.ts';
import * as words from '../lib/words.ts';

test.use({ serviceWorkers: 'block' });

const small: Shape = { width: 320, height: 640, text: 32, touch: true };
const phone: Shape = { width: 390, height: 844, text: 32, touch: true };
const tablet: Shape = { width: 768, height: 1024, text: 32 };
const laptop: Shape = { width: 1280, height: 720, text: 32 };
const desktop: Shape = { width: 1440, height: 900, text: 32 };

const said = (shape: Shape) => `at ${shape.width} x ${shape.height}, text ${shape.text}`;

/**
 * How many px of it nobody can bring into sight: past a side of the window, past a box that hides what is outside it, or
 * below a page that does not scroll.
 */
const lost = (what: Locator) =>
  what.evaluate((el) => {
    const it = el.getBoundingClientRect();
    let x = Math.max(0, -it.left, it.right - document.documentElement.clientWidth);
    let y = 0;
    let scrolls = false;
    for (let a = el.parentElement; a && a !== document.body; a = a.parentElement) {
      const s = getComputedStyle(a);
      const box = a.getBoundingClientRect();
      if (/auto|scroll/.test(s.overflowY) && a.scrollHeight > a.clientHeight + 1) scrolls = true;
      if (!scrolls && /hidden|clip/.test(s.overflowY)) y = Math.max(y, box.top - it.top, it.bottom - box.bottom);
      if (/hidden|clip/.test(s.overflowX)) x = Math.max(x, box.left - it.left, it.right - box.right);
    }
    if (!scrolls && document.scrollingElement!.scrollHeight <= innerHeight + 1)
      y = Math.max(y, -it.top, it.bottom - innerHeight);
    return Math.round(Math.max(x, y));
  });

async function whole(all: Locator, at: string) {
  await expect(all.first(), at).toBeVisible();
  for (const one of await all.all()) {
    if (!(await one.isVisible())) continue;
    const name = (await one.getAttribute('aria-label')) ?? (await one.textContent())!.trim();
    // A panel that slides in is measured where it comes to rest.
    await expect.poll(() => lost(one), `${name} ${at}`).toBeLessThanOrEqual(1);
  }
}

/** What is seen of it: what every box around it that hides or scrolls its own leaves. */
const seen = (what: Locator) =>
  what.evaluate((el) => {
    let { left, right, top, bottom } = el.getBoundingClientRect();
    for (let a = el.parentElement; a && a !== document.body; a = a.parentElement) {
      const s = getComputedStyle(a);
      if (s.overflowX === 'visible' && s.overflowY === 'visible') continue;
      const box = a.getBoundingClientRect();
      [left, right] = [Math.max(left, box.left), Math.min(right, box.right)];
      [top, bottom] = [Math.max(top, box.top), Math.min(bottom, box.bottom)];
    }
    return { left, right, top, bottom };
  });

/** Whether two of them share any of the screen. */
async function over(a: Locator, b: Locator) {
  const [p, q] = [await seen(a), await seen(b)];
  return p.left < q.right - 1 && q.left < p.right - 1 && p.top < q.bottom - 1 && q.top < p.bottom - 1;
}

/** No word of it is taken apart over two lines. */
const broken = (what: Locator) =>
  what.evaluate((el) => {
    const out: string[] = [];
    const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    for (let n = walk.nextNode() as Text | null; n; n = walk.nextNode() as Text | null)
      for (const m of n.data.matchAll(/[^\s-]+/g)) {
        const range = document.createRange();
        range.setStart(n, m.index);
        range.setEnd(n, m.index + m[0].length);
        if (new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size > 1) out.push(m[0]);
      }
    return out;
  });

/** How many px of it a finger can move sideways that was not meant to go that way. */
const sideways = (what: Locator) => what.evaluate((el) => el.scrollWidth - el.clientWidth);

/** The key of what the search finds first under these words. */
const keyOf = async (app: App, title: string) =>
  (await app.api<{ top: { key: string } }>('GET', `search?q=${encodeURIComponent(title)}`)).top.key;

/** The first episode of an English show that has a second season, so that its list has seasons to choose from. */
async function firstOfLongShow(app: App, panel: Panel): Promise<string> {
  for (const row of await panel.series()) {
    const title = /^EN - ([^[\]:(]+)$/.exec(row.name)?.[1]?.trim();
    if (!title) continue;
    const key = await keyOf(app, title);
    if (!key.startsWith('s:')) continue;
    const titled = () =>
      app.api<{ seasons?: { episodes: { key: string }[] }[] }>('GET', `titles/${encodeURIComponent(key)}`);
    await expect.poll(async () => (await titled()).seasons?.length ?? 0).toBeGreaterThan(0);
    const { seasons } = await titled();
    if (seasons!.length > 1) return seasons![0]!.episodes[0]!.key;
  }
  throw new Error('the demo catalog has no English show of two seasons');
}

/** A page in a shape of its own, closed when what is asked of it is done. */
async function inShape(open: Promise<Page>, look: (page: Page) => Promise<void>) {
  const page = await open;
  await look(page);
  await page.context().close();
}

test("the guide's tools and reader keep every button at large text", async ({ app, browser, mistakes }) => {
  for (const shape of [laptop, desktop, tablet, { ...desktop, text: 24 }]) {
    await inShape(shaped(browser, app, shape, mistakes), async (page) => {
      const at = said(shape);
      await page.goto(`${app.url}/guide`);
      const reader = page.getByRole('region', { name: 'About the program' });
      await whole(reader.getByRole('button'), at);
      await whole(page.getByRole('main').getByRole('textbox', { name: 'Filter channels' }), at);
      await whole(page.getByRole('button', { name: /^Day:/ }), at);
      // The words beside the buttons still have a line's worth of room.
      const title = reader.locator('.what');
      expect((await title.boundingBox())!.width, `the program's name ${at}`).toBeGreaterThan(250);
      // A program to come has the most buttons.
      for (let i = 0; i < 3; i++) await page.keyboard.press('ArrowRight');
      await expect(reader.getByRole('button', { name: 'Remind me' }), at).toBeAttached();
      await whole(reader.getByRole('button'), `${at}, a later program`);
      expect((await title.boundingBox())!.width, `the later program's name ${at}`).toBeGreaterThan(250);
      // Nothing found: what to do about it is on the screen or a scroll away.
      await page.goto(`${app.url}/guide?q=zzzzqq`);
      await whole(page.getByRole('main').getByRole('button', { name: 'Clear filter' }), `${at}, nothing found`);
    });
  }
});

test('the guide keeps rows in sight and its buttons with a picture playing', async ({ app, browser, mistakes }) => {
  await inShape(shaped(browser, app, laptop, mistakes), async (page) => {
    await page.goto(`${app.url}/guide`);
    const grid = page.getByRole('grid', { name: 'Guide' });
    await expect(grid).toBeVisible();
    // Two rows and the ruler: a short window leaves the description out to keep them.
    expect((await grid.boundingBox())!.height).toBeGreaterThan(230);
  });
  // The picture stands in the reader only where the window holds it beside the buttons.
  await inShape(shaped(browser, app, { ...desktop, text: 24 }, mistakes), async (page) => {
    await page.goto(`${app.url}/watch/${channelKey(other.name)}`);
    await waitForPicture(page);
    await page.keyboard.press('Escape');
    await page.getByRole('navigation', { name: 'Main menu' }).getByRole('link', { name: 'Guide' }).click();
    await whole(page.getByRole('region', { name: 'About the program' }).getByRole('button'), 'beside the picture');
  });
});

test("the guide's list leaves its names the width at large text", async ({ app, browser, mistakes }) => {
  await inShape(shaped(browser, app, { ...phone, text: 24 }, mistakes), async (page) => {
    await page.goto(`${app.url}/guide`);
    const names = page.getByRole('main').locator('[data-item] .words');
    await expect(names.first()).toBeVisible();
    const narrow = await names.evaluateAll((all) => all.map((el) => el.clientWidth).filter((w) => w < 230));
    expect(narrow).toEqual([]);
  });
});

test("search's best answer keeps its name and its buttons at large text", async ({ app, browser, panel, mistakes }) => {
  const movie = await film(panel);
  for (const shape of [small, phone, { ...phone, text: 24 }, laptop, desktop, { ...desktop, text: 24 }]) {
    await inShape(shaped(browser, app, shape, mistakes), async (page) => {
      for (const name of [other.name, movie]) {
        const at = `${name} ${said(shape)}`;
        await page.goto(`${app.url}/search?q=${encodeURIComponent(name)}`);
        const top = page.getByRole('main').getByRole('region', { name: words.frame.bestAnswer });
        const title = top.getByRole('heading', { level: 2 });
        await expect(title).toHaveText(literal(name));
        expect(await cut(title), at).toEqual([]);
        expect(await broken(title), at).toEqual([]);
        expect(await cut(top.locator('.facts > span')), at).toEqual([]);
        const buttons = top.getByRole('button');
        await whole(buttons, at);
        // The rows under it too.
        if (shape.text === 24 && shape.width < 700) {
          const rows = page.getByRole('main').locator('a[data-item] .words');
          const narrow = await rows.evaluateAll((all) => all.map((el) => el.clientWidth).filter((w) => w < 180));
          expect(narrow, `the rows, ${at}`).toEqual([]);
        }
        for (const b of await buttons.all())
          if (await b.isVisible()) expect(await over(b, title), `a button over the name, ${at}`).toBe(false);
      }
    });
  }
});

test("Home's lead card says all of its words where another app has the channel", async ({
  app,
  browser,
  panel,
  mistakes,
}) => {
  const [id] = await panel.channelIds(news.rows);
  await panel.hold(`live:${id}`, 'Living room TV');
  await expect.poll(async () => (await app.api<{ state: string }>('GET', 'line')).state).toBe('busy');
  for (const shape of [small, phone, tablet, laptop, desktop]) {
    await inShape(shaped(browser, app, shape, mistakes), async (page) => {
      const at = said(shape);
      await page.goto(app.url);
      const card = page.getByRole('region').filter({ has: page.locator('#lead-title') });
      const left = card.getByText(/ left$/);
      await expect(left, at).toBeVisible();
      expect(await lost(left), `the time left ${at}`).toBeLessThanOrEqual(1);
      expect(await cut(card.locator('.facts > span, .reason > span:last-child')), at).toEqual([]);
      // The title's lines are all there: a few px of the link's own padding are all that may be outside.
      expect(await lost(card.locator('#lead-title a')), `the title ${at}`).toBeLessThanOrEqual(8);
      const buttons = card.getByRole('button');
      await whole(buttons, at);
      const shown = [];
      for (const b of await buttons.all()) if (await b.isVisible()) shown.push(b);
      for (const [i, b] of shown.entries()) {
        for (const c of shown.slice(i + 1)) expect(await over(b, c), `two buttons ${at}`).toBe(false);
        expect(await b.evaluate((el) => el.scrollWidth - el.clientWidth), `a button's words ${at}`).toBeLessThanOrEqual(
          1,
        );
      }
      // The bar says what has the connection in full, or with the lamp alone.
      const name = page
        .getByRole('banner')
        .getByRole('button', { name: /Open Activity$/ })
        .locator('span.cut');
      if (await name.isVisible()) expect(await cut(name), `the bar ${at}`).toEqual([]);
    });
  }
});

test("the player's controls stay in reach at large text", async ({ app, browser, mistakes }) => {
  const watch = `${app.url}/watch/${channelKey(other.name)}`;
  for (const shape of [laptop, desktop, small, phone, tablet]) {
    await inShape(shaped(browser, app, shape, mistakes), async (page) => {
      const at = said(shape);
      await page.goto(watch);
      await waitForPicture(page);
      const upright = shape.width < shape.height;
      // Beside a picture the controls go after a while: a busy machine takes that long over a few of them.
      const stir = async () => {
        if (upright) return;
        await page.mouse.move(300, 300);
        await page.mouse.move(340, 330, { steps: 4 });
      };
      if (upright) {
        const titles = page.getByRole('link', { name: `${other.name}, view details` });
        expect(await cut(titles.locator('.words > span')), at).toEqual([]);
      } else {
        await stir();
        await whole(page.locator('footer button'), at);
      }
      for (const name of ['Subtitles and audio', 'Quality and feeds', 'Recording options', 'More']) {
        await stir();
        await whole(page.getByRole('button', { name, exact: true }), at);
      }
      if (upright) {
        await whole(page.getByRole('button', { name: /^(Channel up|Channel down|Pause|Play|Full screen)$/ }), at);
        // The list under the buttons has room for a channel.
        const list = page.getByRole('region', { name: 'Channels', exact: true });
        expect((await list.boundingBox())!.height, `the channel list ${at}`).toBeGreaterThanOrEqual(8 * shape.text!);
        if (shape === tablet) {
          const row = list.getByRole('listitem').first().locator('.words');
          expect((await row.boundingBox())!.width, `a row of the list ${at}`).toBeGreaterThan(300);
        }
      }
    });
  }
});

test('the mini player keeps the name and both buttons on a narrow phone', async ({ app, browser, mistakes }) => {
  for (const shape of [small, phone]) {
    await inShape(shaped(browser, app, shape, mistakes), async (page) => {
      const at = said(shape);
      await page.goto(`${app.url}/watch/${channelKey(other.name)}`);
      await waitForPicture(page);
      await page.getByRole('button', { name: 'Minimize player' }).click();
      const mini = page.getByRole('region', { name: words.frame.smallPlayer });
      await expect(mini.getByText(other.name, { exact: true }), at).toBeVisible();
      expect(await cut(mini.getByText(other.name, { exact: true })), at).toEqual([]);
      for (const name of ['Pause', words.frame.stop]) await whole(mini.getByRole('button', { name, exact: true }), at);
      await mini.getByRole('button', { name: words.frame.stop, exact: true }).click();
    });
  }
});

test('the small picture on a computer does not grow with the text over the page', async ({
  app,
  browser,
  mistakes,
}) => {
  for (const shape of [
    { width: 1440, height: 900 },
    { width: 1440, height: 900, text: 32 },
    { width: 1280, height: 720, text: 32 },
  ]) {
    await inShape(shaped(browser, app, shape, mistakes), async (page) => {
      const at = said(shape);
      await page.goto(`${app.url}/watch/${channelKey(other.name)}`);
      await waitForPicture(page);
      await page.mouse.move(400, 300); // the controls come
      await page
        .getByRole('main')
        .getByRole('button', { name: /^(Back|Minimize player)$/ })
        .click();
      const mini = page.getByRole('region', { name: words.frame.smallPlayer });
      const box = async () => (await mini.boundingBox())!;
      if (!shape.text) expect((await box()).width, at).toBe(360);
      else expect((await box()).width, at).toBeLessThan(shape.width * 0.34);
      expect(await cut(mini.getByText(other.name, { exact: true })), at).toEqual([]);
      // Pulled larger, its corner stays under the pointer.
      const was = await box();
      await page.mouse.move(was.x + 4, was.y + 4);
      await page.mouse.down();
      await page.mouse.move(was.x - 156, was.y + 4, { steps: 4 });
      await page.mouse.up();
      expect(Math.abs((await box()).width - was.width - 160), at).toBeLessThan(12);
      await page.evaluate(() => localStorage.removeItem('tl-corner'));
      // What stands last on a page can be scrolled clear of it.
      if (shape.text) {
        await page.getByRole('navigation', { name: 'Main menu' }).getByRole('link', { name: 'Events' }).click();
        const tiles = page.getByRole('main').locator('button[data-item]');
        await expect(tiles.first()).toBeVisible();
        await expect
          .poll(async () => {
            await page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight));
            return tiles.evaluateAll(
              (all) =>
                all.filter((el) => {
                  const r = el.getBoundingClientRect();
                  if (r.bottom < 0 || r.top > innerHeight) return false;
                  const hit = document.elementFromPoint(r.right - 4, r.bottom - 4);
                  return !!hit?.closest('[data-dock]');
                }).length,
            );
          }, at)
          .toBe(0);
      }
      await mini.hover();
      await mini.getByRole('button', { name: words.frame.stop, exact: true }).click();
    });
  }
});

test('both times of a recording by hand can be read in full on a phone', async ({ app, browser, mistakes }) => {
  for (const shape of [small, phone, { width: 320, height: 640, touch: true }]) {
    await inShape(shaped(browser, app, shape, mistakes), async (page) => {
      await page.goto(`${app.url}/channel/${encodeURIComponent(channelKey(other.name))}`);
      await page.getByRole('main').getByRole('button', { name: /^More/ }).first().click();
      await page.getByRole('menuitem', { name: words.record.byTime }).click();
      const times = page.locator('#by-time input[type=time]');
      await expect(times).toHaveCount(2);
      // "12:30 PM" and the button beside it, in letters of their own size.
      const room = await times.evaluateAll((all) =>
        all.map((el) => el.clientWidth / parseFloat(getComputedStyle(el).fontSize)),
      );
      expect(Math.min(...room), said(shape)).toBeGreaterThan(6);
    });
  }
});

test("search's start and its commands keep their words at large text", async ({ app, browser, mistakes }) => {
  const asked = 'the lighthouse keepers of the bay';
  const { profile } = await app.api<{ profile: { id: string } }>('GET', 'boot');
  await app.page.evaluate(
    ([who, q]) => localStorage.setItem(`tl:recent:${who}`, JSON.stringify([q])),
    [profile.id, asked],
  );
  for (const shape of [small, phone, tablet]) {
    await inShape(shaped(browser, app, shape, mistakes), async (page) => {
      const at = said(shape);
      await page.goto(`${app.url}/search`);
      const main = page.getByRole('main');
      const recent = main.getByRole('button', { name: asked, exact: true });
      await expect(recent, at).toBeVisible();
      expect(await cut(recent.locator('span')), at).toEqual([]);
      expect(await broken(main.getByRole('heading', { name: 'Recent searches' })), at).toEqual([]);
      await page.goto(`${app.url}/search?q=%3E`);
      const commands = main.getByRole('button', { name: /Playback statistics|Recordings|Dark theme/ });
      await expect(commands.first(), at).toBeVisible();
      expect(await cut(main.locator('[data-nav="list"] button .t-label')), at).toEqual([]);
    });
  }
});

test("Home's note and card for choosing titles keep their words at large text", async ({ app, browser, mistakes }) => {
  for (const shape of [small, tablet]) {
    await inShape(shaped(browser, app, shape, mistakes), async (page) => {
      const at = said(shape);
      await page.goto(app.url);
      const note = page.getByRole('main').getByText(/to add it to Favorites$/);
      await expect(note, at).toBeVisible();
      expect(await cut(note), `the note ${at}`).toEqual([]);
      const ask = page.getByRole('button', { name: /Choose titles you like/ });
      await expect(ask, at).toBeVisible();
      for (const line of await ask.locator('.words > span').all())
        expect(await sideways(line), `the card ${at}`).toBeLessThanOrEqual(1);
    });
  }
});

test("Home's shelves and the channel page keep their names at large text", async ({ app, browser, mistakes }) => {
  await app.api('PUT', `favorites/${encodeURIComponent(channelKey(news.name))}`);
  for (const shape of [small, phone, tablet]) {
    await inShape(shaped(browser, app, shape, mistakes), async (page) => {
      const at = said(shape);
      await page.goto(app.url);
      const tile = page.getByRole('main').getByRole('link', { name: new RegExp(`^${news.name},`) });
      await expect(tile.first(), at).toBeVisible();
      expect(await cut(tile.first().getByText(news.name, { exact: true })), at).toEqual([]);
      await page.goto(`${app.url}/channel/${channelKey(news.name)}`);
      const main = page.getByRole('main');
      const on = main.getByRole('region', { name: 'On now' });
      await expect(on, at).toBeVisible();
      expect(await broken(on.getByRole('heading')), at).toEqual([]);
      if (shape === tablet) {
        const rows = main.getByRole('region', { name: 'Schedule' }).locator('button[data-item]');
        await expect(rows.first()).toBeVisible();
        expect(await cut(rows.locator('.name > .cut')), `the schedule ${at}`).toEqual([]);
      }
    });
  }
});

test('the list of devices and a tooltip stay whole on a narrow phone', async ({
  app,
  browser,
  otherScreen,
  mistakes,
}) => {
  const long = 'The upstairs bedroom tablet';
  await otherScreen(long, 'tablet');
  await inShape(shaped(browser, app, small, mistakes), async (page) => {
    await page.goto(app.url);
    await page
      .getByRole('banner')
      .getByRole('button', { name: /Open Activity$/ })
      .click();
    const name = page.getByRole('dialog').getByText(long, { exact: true });
    await expect(name).toBeVisible();
    expect(await cut(name)).toEqual([]);
  });
  await inShape(shaped(browser, app, { width: 360, height: 640, text: 32 }, mistakes), async (page) => {
    await page.goto(app.url);
    await page
      .getByRole('banner')
      .getByRole('button', { name: /Open Activity$/ })
      .hover();
    const tip = page.getByRole('tooltip');
    await expect(tip).toBeVisible();
    expect(await lost(tip)).toBeLessThanOrEqual(1);
  });
});

test('the clip panel fits a phone of 320 px', async ({ app, browser, mistakes }) => {
  await inShape(shaped(browser, app, { width: 320, height: 640, touch: true }, mistakes), async (page) => {
    await page.goto(`${app.url}/watch/${channelKey(other.name)}`);
    await waitForPicture(page);
    await page.getByRole('button', { name: 'Recording options', exact: true }).click();
    await page.getByRole('menuitem', { name: /^Save a clip/ }).click();
    const keep = page.getByRole('region', { name: 'Save a clip' });
    await whole(keep.getByRole('button'), 'in the clip panel');
  });
});

test("a desktop's clip panel and statistics keep their places at large text", async ({ app, browser, mistakes }) => {
  await inShape(shaped(browser, app, { ...laptop, text: 24 }, mistakes), async (page) => {
    await page.goto(`${app.url}/watch/${channelKey(other.name)}`);
    await waitForPicture(page);
    const controls = async () => {
      await page.mouse.move(300, 300);
      await page.mouse.move(340, 330, { steps: 4 });
    };
    await controls();
    await page.getByRole('button', { name: 'Recording options', exact: true }).click();
    await page.getByRole('menuitem', { name: /^Save a clip/ }).click();
    const keep = page.getByRole('region', { name: 'Save a clip' });
    const title = keep.getByRole('textbox', { name: 'Clip title' });
    expect((await title.boundingBox())!.width, "the clip's title").toBeGreaterThan(300);
    await keep.getByRole('button', { name: 'Close without saving' }).click();
    await controls();
    await page.getByRole('button', { name: 'Playback statistics', exact: true }).click();
    const facts = page.getByRole('complementary', { name: 'Playback statistics' });
    await expect(facts.locator('dd').first()).toBeVisible();
    await controls();
    await expect.poll(() => over(facts, page.getByRole('slider', { name: words.frame.place }))).toBe(false);
  });
});

test("the player's menus, lists and panels keep to a narrow phone", async ({ app, browser, mistakes }) => {
  await inShape(shaped(browser, app, small, mistakes), async (page) => {
    await page.goto(`${app.url}/watch/${channelKey(other.name)}`);
    await waitForPicture(page);
    // The channel list's names have their line.
    const rows = page.getByRole('region', { name: 'Channels', exact: true }).getByRole('listitem');
    await expect(rows.first()).toBeVisible();
    expect((await rows.first().locator('.words').boundingBox())!.width, 'a row of the list').toBeGreaterThan(200);

    await page.getByRole('button', { name: 'Recording options', exact: true }).click();
    const menu = page.getByRole('dialog', { name: 'Recording options' });
    expect(await sideways(menu), 'the menu').toBeLessThanOrEqual(1);
    expect((await menu.boundingBox())!.width, "the menu's width").toBeLessThanOrEqual(small.width);
    await menu.getByRole('menuitem', { name: /^Save a clip/ }).click();
    const keep = page.getByRole('region', { name: 'Save a clip' });
    await whole(keep.getByRole('button'), 'in the clip panel');
    await whole(keep.getByRole('heading'), 'in the clip panel');
    expect(await sideways(keep), 'the clip panel').toBeLessThanOrEqual(1);
    await keep.getByRole('button', { name: 'Close without saving' }).click();

    await page.getByRole('button', { name: 'More', exact: true }).click();
    await page.getByRole('menuitem', { name: /^Playback statistics/ }).click();
    const values = page.getByRole('complementary', { name: 'Playback statistics' }).locator('dd');
    await expect(values.first()).toBeVisible();
    for (const value of await values.all())
      expect((await value.boundingBox())!.width, await value.innerText()).toBeGreaterThan(200);
  });
});

test('who has the connection is asked in whole words on a narrow phone', async ({ app, browser, panel, mistakes }) => {
  // A name for the other app, as somebody would give it in Settings.
  await app.api('PUT', 'house', { names: [{ addr: '192.0.2.20', name: 'Living room TV' }] });
  const [id] = await panel.channelIds(news.rows);
  await panel.hold(`live:${id}`, 'Living room TV');
  await expect.poll(async () => (await app.api<{ state: string }>('GET', 'line')).state).toBe('busy');
  for (const shape of [small, phone]) {
    await inShape(shaped(browser, app, shape, mistakes), async (page) => {
      await page.goto(`${app.url}/watch/${channelKey(other.name)}`);
      const sheet = page.getByRole('dialog').filter({ hasText: /is watching/ });
      await expect(sheet, said(shape)).toBeVisible();
      const body = sheet.getByText(/one stream/);
      await expect(body).toBeVisible();
      expect((await body.boundingBox())!.width, said(shape)).toBeGreaterThan(200);
      expect(await lost(body), said(shape)).toBeLessThanOrEqual(1);
      // The sheet's content scrolls down, and no other way.
      expect(await sideways(sheet.locator('.content')), said(shape)).toBeLessThanOrEqual(1);
    });
  }
});

test('what the player says over a small picture stays on it', async ({ app, browser, panel, mistakes }) => {
  await panel.fail('*', '404');
  await inShape(shaped(browser, app, small, mistakes), async (page) => {
    await page.goto(`${app.url}/watch/${channelKey(other.name)}`);
    const out = page.getByRole('alert').filter({ has: page.getByRole('button', { name: 'Try again' }) });
    await expect(out).toBeVisible({ timeout: 30_000 });
    await whole(out.getByRole('button'), 'on a picture that failed');
    await whole(out.locator('p'), 'on a picture that failed');
  });
});

test('the next episode and the end leave the buttons of a narrow phone alone', async ({
  app,
  browser,
  panel,
  mistakes,
}) => {
  const first = await firstOfLongShow(app, panel);
  const movie = await keyOf(app, await film(panel));
  // Beside the picture the list is a sheet, and its row of seasons stays inside it.
  await inShape(shaped(browser, app, { ...laptop, text: 24 }, mistakes), async (page) => {
    await page.goto(`${app.url}/watch/${encodeURIComponent(first)}`);
    await waitForPicture(page);
    await page.mouse.move(300, 300);
    await page.mouse.move(340, 330, { steps: 4 });
    await page.getByRole('button', { name: 'All episodes', exact: true }).click();
    const sheet = page.getByRole('dialog');
    await expect(sheet.getByRole('radio', { name: /^Season 2/ })).toBeVisible();
    expect(await sideways(sheet.locator('.content'))).toBeLessThanOrEqual(1);
  });
  await inShape(shaped(browser, app, small, mistakes), async (page) => {
    const near = (left: number) =>
      page.evaluate((left) => {
        const video = document.querySelector('video')!;
        video.currentTime = video.duration - left;
      }, left);
    await page.goto(`${app.url}/watch/${encodeURIComponent(first)}`);
    await waitForPicture(page);
    // The episode's name in the list under the buttons has its line.
    const episode = page.getByRole('button', { name: /^1\. / }).locator('.words');
    expect((await episode.boundingBox())!.width, "the episode's name").toBeGreaterThan(200);
    // The list is scrolled to it, and the title above the list stays where it was.
    await expect(page.getByRole('link', { name: /view details$/ })).toBeInViewport();
    await near(12);
    const play = page.getByRole('button', { name: 'Play now' });
    await expect(play).toBeVisible();
    for (const name of ['Minimize player', 'Subtitles and audio', 'More']) {
      const button = page.getByRole('button', { name, exact: true });
      await expect.poll(() => over(play, button), name).toBe(false);
    }

    await page.goto(`${app.url}/watch/${encodeURIComponent(movie)}`);
    await waitForPicture(page);
    await near(1);
    const replay = page.getByRole('button', { name: 'Replay' });
    await expect(replay).toBeVisible({ timeout: 30_000 });
    const top = page.getByRole('button', { name: 'Minimize player' });
    await expect.poll(() => over(replay, top), 'the top bar').toBe(false);
    await whole(replay, 'at the end');
  });
});

test('a notice and the list of gestures stay in the window on a narrow phone', async ({ app, browser, mistakes }) => {
  const asked = 'the lighthouse keepers of the bay';
  const { profile } = await app.api<{ profile: { id: string } }>('GET', 'boot');
  await app.page.evaluate(
    ([who, q]) => localStorage.setItem(`tl:recent:${who}`, JSON.stringify([q])),
    [profile.id, asked],
  );
  await inShape(shaped(browser, app, small, mistakes), async (page) => {
    await page.goto(`${app.url}/search`);
    await page.getByRole('button', { name: `Remove ${asked} from recent searches` }).click();
    const notice = page.getByRole('status').getByRole('group');
    await whole(notice.getByRole('button'), 'in the notice');
    expect(await broken(notice.locator('p'))).toEqual([]);

    await page.goto(`${app.url}/watch/${channelKey(other.name)}`);
    await waitForPicture(page);
    await page.getByRole('button', { name: 'More', exact: true }).click();
    await page.getByRole('menuitem', { name: /^Gestures and shortcuts/ }).click();
    const sheet = page.getByRole('dialog', { name: 'Gestures and shortcuts' });
    await expect(sheet).toBeVisible();
    expect(await sideways(sheet.locator('.content'))).toBeLessThanOrEqual(1);
  });
});

test('a question about a recording and the way back stay whole at large text', async ({ app, browser, mistakes }) => {
  await inShape(shaped(browser, app, laptop, mistakes), async (page) => {
    await page.goto(`${app.url}/watch/${channelKey(other.name)}`);
    await waitForPicture(page);
    await page.keyboard.press('ArrowUp');
    // Above the banner, which says what is being surfed to across the lower half.
    const back = page.getByRole('button', { name: `Back to ${other.name}` });
    await expect.poll(async () => (await back.boundingBox())?.y).toBeLessThan(laptop.height / 2);
  });
  await inShape(shaped(browser, app, small, mistakes), async (page) => {
    await page.goto(`${app.url}/watch/${channelKey(other.name)}`);
    await waitForPicture(page);
    await page.getByRole('button', { name: 'Channel up' }).click();
    const back = page.getByRole('button', { name: `Back to ${other.name}` });
    await expect(back).toBeVisible();
    expect(await sideways(back), 'the way back').toBeLessThanOrEqual(1);
    // Nothing of what was is kept by this one, so the recording asks what to do.
    const start = Math.floor(Date.now() / 1000) + 40;
    const channel = channelKey(unkept.name);
    await app.api('POST', 'recordings', { channel, start, stop: start + 600, title: 'Porch Hour', padStart: 0 });
    const question = page.getByRole('alertdialog');
    await expect(question).toBeVisible({ timeout: 40_000 });
    expect(await lost(question), 'the question').toBeLessThanOrEqual(1);
  });
});
