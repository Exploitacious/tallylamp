/**
 * Large text: the library, titles, events, settings and the way in, with the browser's text set to one and a half and twice its
 * size. On every page, sheet and menu here nothing is past the edge of the window or cut by a box, no name is left a few
 * letters, no short word is broken in two, and nothing lies over something else. Each check is soft: a run names every place.
 */
import type { Browser, Locator, Page } from '@playwright/test';
import { expect, listen, test } from '../lib/test.ts';
import type { App } from '../lib/app.ts';
import { bare } from '../lib/house.ts';
import { channelKey, news, nightly, other } from '../lib/catalog.ts';
import { accounts } from '../lib/stack.ts';
import { cut, type Shape, shaped } from '../lib/shape.ts';

// Answers are changed by the browser's routing, which a service worker would go round.
test.use({ serviceWorkers: 'block' });

/** The narrowest phone and a usual one at twice the size, the first at one and a half, and a computer's window. */
const PHONE: Shape = { width: 320, height: 640, text: 32, touch: true };
const PHONES: Shape[] = [
  PHONE,
  { width: 390, height: 844, text: 32, touch: true },
  { width: 320, height: 640, text: 24, touch: true },
];
const TABLET: Shape = { width: 768, height: 1024, text: 32 };
const DESK: Shape = { width: 1280, height: 720, text: 32 };

/** A second device of the house, with a name that takes two lines of a phone. */
const BEDROOM = 'The television in the back bedroom';

/** A list's name longer than any sheet is wide. */
const LIST = 'Saturday morning cartoons for the grandchildren';

interface Screen {
  name: string;
  path: string;
  /** Presses until what is to be looked at is open. */
  open?: (page: Page) => Promise<unknown>;
  /** What this screen alone is asked. */
  more?: (page: Page, at: string) => Promise<unknown>;
  at?: Shape[];
}

const main = (page: Page) => page.getByRole('main');
const sheet = (page: Page) => page.locator('dialog[open]').last();
const button = (page: Page, name: string | RegExp) => main(page).getByRole('button', { name }).first();

/**
 * In the page, of what can be seen: [kind, where]. The bar at the top, the tabs at the foot and the small picture are the
 * frame's and are looked at elsewhere (fits.spec.ts).
 */
function measure(width: number): string[] {
  const out = new Set<string>();
  // A list that draws its rows when they come into sight draws them all, to be measured.
  for (const el of document.querySelectorAll<HTMLElement>('li'))
    if (getComputedStyle(el).contentVisibility === 'auto') el.style.contentVisibility = 'visible';
  const top = [...document.querySelectorAll('dialog[open]')].pop();
  const elsewhere = (el: Element) =>
    !!el.closest('header[data-fixed], nav.tabs.bottom, a.skip, [data-mini], nav[aria-label="Main menu"]') ||
    (!!top && !top.contains(el) && !el.closest('[popover]'));
  const unseen = (el: Element) => {
    for (let p: Element | null = el; p; p = p.parentElement)
      if (getComputedStyle(p).clipPath === 'inset(50%)') return true;
    return false;
  };
  const shown = (el: Element) => el.checkVisibility({ opacityProperty: true, visibilityProperty: true });
  const called = (el: Element) =>
    `${el.tagName.toLowerCase()} "${(el.getAttribute('aria-label') || el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40)}"`;
  const layer = (el: Element) => {
    for (let p: Element | null = el; p && p !== document.body; p = p.parentElement) {
      const s = getComputedStyle(p);
      if (s.position === 'fixed' || s.position === 'sticky' || p.hasAttribute('popover') || p.tagName === 'DIALOG')
        return p;
    }
    return document.body;
  };

  interface Box {
    el: Element;
    l: number;
    t: number;
    r: number;
    b: number;
  }
  /** What can be seen of a box, and whether it is cut where nothing can be scrolled to it. */
  const seen = (el: Element, r: DOMRect, from: Element | null) => {
    const box = { el, l: r.left, t: r.top, r: r.right, b: r.bottom };
    let cutBy = '';
    let across = true;
    let down = true;
    for (let p = from; p && p !== document.documentElement; p = p.parentElement) {
      const s = getComputedStyle(p);
      if (s.display === 'contents' || s.display === 'inline') continue;
      const q = p.getBoundingClientRect();
      const hides = (v: string) => v === 'hidden' || v === 'clip';
      const rolls = (v: string) => v === 'auto' || v === 'scroll';
      if (s.overflowX !== 'visible') {
        const past = r.left < q.left - 1.5 || r.right > q.right + 1.5;
        if (across && hides(s.overflowX) && past && s.textOverflow !== 'ellipsis') cutBy ||= called(p);
        if (rolls(s.overflowX)) across = false;
        box.l = Math.max(box.l, q.left);
        box.r = Math.min(box.r, q.right);
      }
      if (s.overflowY !== 'visible') {
        const past = r.top < q.top - 3 || r.bottom > q.bottom + 3;
        if (down && hides(s.overflowY) && past && s.webkitLineClamp === 'none') cutBy ||= called(p);
        if (rolls(s.overflowY)) down = false;
        box.t = Math.max(box.t, q.top);
        box.b = Math.min(box.b, q.bottom);
      }
      if (s.position === 'fixed') break;
    }
    if (across && (r.right > width + 1.5 || r.left < -1.5)) cutBy ||= 'the window';
    return { box, cutBy };
  };

  if (document.documentElement.scrollWidth > width + 1)
    out.add(`wide: ${document.documentElement.scrollWidth} px in ${width}`);
  // A card of a row that is wider than the window is never seen whole, however far the row is turned.
  for (const el of document.querySelectorAll('[data-nav="row"] [role=listitem]'))
    if (el.getBoundingClientRect().width > width) out.add(`wide: a card of a row, ${called(el)}`);
  // A sheet that scrolls sideways has something wider than itself in it.
  for (const el of top?.querySelectorAll('.content') ?? [])
    if (el.scrollWidth > el.clientWidth + 2) out.add(`wide: the sheet, ${el.scrollWidth} px in ${el.clientWidth}`);

  const texts: (Box & { node: Node })[] = [];
  const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  const range = document.createRange();
  for (let node = walk.nextNode(); node; node = walk.nextNode()) {
    const words = node.textContent!;
    const el = node.parentElement!;
    if (!words.trim() || el.closest('svg,script,style,option,textarea') || !shown(el) || unseen(el) || elsewhere(el))
      continue;
    // Behind an ellipsis or a clamp: how many letters of it are read.
    let held: HTMLElement | null = el;
    let how = '';
    for (; held && held !== document.body; held = held.parentElement) {
      const s = getComputedStyle(held);
      if (s.textOverflow === 'ellipsis' && held.scrollWidth > held.clientWidth + 1) how = 'ellipsis';
      else if (s.webkitLineClamp !== 'none' && held.scrollHeight > held.clientHeight + 2) how = 'clamp';
      if (how) break;
    }
    if (how && held) {
      const q = held.getBoundingClientRect();
      const em = parseFloat(getComputedStyle(held).fontSize);
      let read = 0;
      const inside = document.createTreeWalker(held, NodeFilter.SHOW_TEXT);
      for (let n = inside.nextNode(); n; n = inside.nextNode())
        for (let i = 0; i < n.textContent!.length; i++) {
          range.setStart(n, i);
          range.setEnd(n, i + 1);
          const c = range.getClientRects()[0];
          if (c?.width && (how === 'ellipsis' ? c.right <= q.right - em * 0.9 : c.bottom <= q.bottom + 2)) read++;
        }
      // About a dozen letters, with what a face's widths move that by.
      if (read < 10 && read < held.textContent!.trim().length) out.add(`lost: ${called(held)}, ${read} letters`);
    }
    // A page's name and a long word of its own are broken where they must be (styles/base.css), as is an address or a
    // file's name; a short word never is.
    if (!el.closest('h1,h2.t-title,.t-display,b,code'))
      for (const m of words.matchAll(/[^\s\-–]+/g)) {
        const word = m[0].replace(/[.,;:!?]+$/, '');
        if (word.length < 2 || word.length > 10 || /[./@_:()]/.test(word)) continue;
        range.setStart(node, m.index);
        range.setEnd(node, m.index + word.length);
        const at = [...range.getClientRects()].filter((r) => r.width);
        if (at.length > 1 && at.at(-1)!.top - at[0]!.top > 6) out.add(`broken: "${word}" in ${called(el)}`);
      }
    range.selectNodeContents(node);
    for (const r of range.getClientRects()) {
      if (r.width < 0.5) continue;
      const { box, cutBy } = seen(el, r, el);
      if (cutBy && !how) out.add(`cut: ${called(el)} by ${cutBy}`);
      if (box.r - box.l > 1 && box.b - box.t > 1) texts.push({ ...box, node });
    }
  }

  const controls: Box[] = [];
  for (const el of document.querySelectorAll('a[href],button,input,select,[role=switch],[role=checkbox]')) {
    if (!shown(el) || unseen(el) || elsewhere(el) || el.closest('[aria-hidden=true],[inert]')) continue;
    const r = el.getBoundingClientRect();
    if (r.width <= 1 || r.height <= 1 || getComputedStyle(el).pointerEvents === 'none') continue;
    const { box, cutBy } = seen(el, r, el.parentElement);
    if (cutBy) out.add(`cut: ${called(el)} by ${cutBy}`);
    if (el instanceof HTMLInputElement && !/checkbox|radio|range|file|hidden/.test(el.type)) {
      const s = getComputedStyle(el);
      const room = el.clientWidth - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight);
      // Room for about eight letters of what is typed.
      if (room < parseFloat(s.fontSize) * 4) out.add(`narrow: ${called(el.closest('.field') ?? el)}, ${room} px`);
    }
    controls.push(box);
  }

  const meet = (a: Box, b: Box) => [Math.min(a.r, b.r) - Math.max(a.l, b.l), Math.min(a.b, b.b) - Math.max(a.t, b.t)];
  for (let i = 0; i < texts.length; i++)
    for (let j = i + 1; j < texts.length; j++) {
      const a = texts[i]!;
      const b = texts[j]!;
      if (a.node === b.node || layer(a.el) !== layer(b.el)) continue;
      const [x, y] = meet(a, b);
      if (x! > 2 && y! > Math.min(a.b - a.t, b.b - b.t) * 0.3) out.add(`over: ${called(a.el)} and ${called(b.el)}`);
    }
  // A small button pinned on a card is meant, and lies wholly on it: two controls that share only a part are not.
  const within = (a: Box, b: Box) => a.l >= b.l - 6 && a.t >= b.t - 6 && a.r <= b.r + 6 && a.b <= b.b + 6;
  for (let i = 0; i < controls.length; i++)
    for (let j = i + 1; j < controls.length; j++) {
      const a = controls[i]!;
      const b = controls[j]!;
      if (a.el.contains(b.el) || b.el.contains(a.el) || within(a, b) || within(b, a) || layer(a.el) !== layer(b.el))
        continue;
      const [x, y] = meet(a, b);
      if (x! > 6 && y! > 6) out.add(`over: ${called(a.el)} and ${called(b.el)}`);
    }
  return [...out];
}

/** The words of these that stand on two lines: for the headings, which the page's own measure leaves to break. */
const halved = (all: Locator) =>
  all.evaluateAll((els) =>
    els.flatMap((el) => {
      const range = document.createRange();
      const out: string[] = [];
      for (const node of el.childNodes)
        for (const m of (node.textContent ?? '').matchAll(/\S+/g)) {
          if (node.nodeType !== Node.TEXT_NODE) continue;
          range.setStart(node, m.index);
          range.setEnd(node, m.index + m[0].length);
          const at = [...range.getClientRects()].filter((r) => r.width);
          if (at.length > 1 && at.at(-1)!.top - at[0]!.top > 6) out.push(m[0]);
        }
      return out;
    }),
  );

/** Every screen at every one of its shapes, and every fault of each. */
async function look(browser: Browser, app: App, mistakes: string[], screens: Screen[], shapes: Shape[]) {
  const all = [...new Set(screens.flatMap((s) => s.at ?? shapes))];
  for (const shape of all) {
    const page = await shaped(browser, app, shape, mistakes);
    page.setDefaultTimeout(10_000);
    for (const screen of screens) {
      if (!(screen.at ?? shapes).includes(shape)) continue;
      const at = `${screen.name} at ${shape.width}, text ${shape.text}`;
      await page.goto(`${app.url}/${screen.path}`);
      await expect(main(page), at).toBeVisible();
      await screen.open?.(page);
      // The page has what it asked for, its face has arrived, and nothing is sliding.
      await page.waitForLoadState('networkidle', { timeout: 3_000 }).catch(() => undefined);
      await page.evaluate(() => document.fonts.ready);
      await page.waitForTimeout(400);
      expect.soft(await page.evaluate(measure, shape.width), at).toEqual([]);
      await screen.more?.(page, at);
    }
    await page.context().close();
  }
}

interface Card {
  key: string;
  title: string;
}
const longest = (cards: Card[]) => [...cards].sort((a, b) => b.title.length - a.title.length)[0]!;

/** A person with something in every part of the library: long names where the house has them. */
async function keep(app: App) {
  const guide = await app.api<{ channels: { key: string; name: string }[] }>(
    'GET',
    'guide?scope=mine&limit=40&hours=6',
  );
  const long = [...guide.channels].sort((a, b) => b.name.length - a.name.length).slice(0, 2);
  const keys = [news, other, nightly].map((c) => channelKey(c.name)).concat(long.map((c) => c.key));
  for (const key of keys) await app.api('PUT', `favorites/${encodeURIComponent(key)}`);
  await app.api('POST', 'lists', { name: LIST, keys: keys.slice(0, 2) });
  const films = (await app.api<{ cards: Card[] }>('GET', 'browse/films?limit=24')).cards;
  const shows = (await app.api<{ cards: Card[] }>('GET', 'browse/shows?limit=12')).cards;
  const film = longest(films);
  const show = longest(shows);
  // Enough titles that they can be put in another order, which the head of the page offers.
  for (const c of [film, show, films[0]!, films[1]!, films[2]!]) await app.api('PUT', `watchlist/${c.key}`);
  // A show's episodes arrive from the provider when they are first asked for.
  let episode = '';
  await expect
    .poll(async () => {
      const page = await app.api<{ seasons?: { episodes: { key: string }[] }[] }>('GET', `titles/${show.key}`);
      episode = page.seasons?.[0]?.episodes[0]?.key ?? '';
      return episode;
    })
    .not.toBe('');
  const watched = async (key: string, from: number, beats: number) => {
    const s = await app.api<{ id: string }>('POST', 'play', {
      target: { key },
      caps: { mse: true, maxHeight: 1080 },
      quality: 'auto',
    });
    for (let seq = 1; seq <= beats; seq++)
      await app.api('POST', `play/${s.id}/beat`, {
        seq,
        pos: from + seq,
        state: 'playing',
        played: 5,
        ahead: 30,
        drops: 0,
      });
    await app.api('DELETE', `play/${s.id}`);
  };
  // Minutes of two, so that the week has a long word to say and the history is not empty once one row is taken off it.
  await watched(film.key, 30, 40);
  await watched(episode, 30, 40);
  await watched(channelKey(news.name), 0, 4);
  const week = await app.api<{ events: { away?: { key?: string; name: string } }[] }>('GET', 'events?when=week');
  const teams = week.events.flatMap((e) => (e.away?.key ? [e.away] : []));
  const team = [...teams].sort((a, b) => b.name.length - a.name.length)[0]!;
  await app.api('PUT', `follows/${encodeURIComponent(team.key!)}`);
  const now = Math.floor(Date.now() / 1000);
  await app.api('POST', 'recordings', {
    channel: long[0]!.key,
    start: now + 3 * 3600,
    stop: now + 4 * 3600,
    title: 'The Extraordinarily Long Evening of the Harbor Night Society',
    fromReel: false,
  });
  await app.api('POST', 'series', { channel: long[1]!.key, title: 'Morning Table', at: '07:00', minutes: 60 });
  // And one that runs now, which has its own card at the head of the recordings.
  await app.api('POST', 'recordings', { channel: long[0]!.key, start: 0, stop: 0, title: 'Late Kitchen' });
  const series = await app.api<{ id: number }[]>('GET', 'series');
  return { film, show, series: series[0]!.id, long: long[0]! };
}

test('the library keeps its names, days and buttons whole at large text', async ({ app, browser, mistakes }) => {
  test.setTimeout(400_000);
  const kept = await keep(app);
  const tabs = ['', 'continue', 'favorites', 'shows', 'recordings', 'watchlist', 'history', 'teams'];
  await look(
    browser,
    app,
    mistakes,
    [
      ...tabs.map((t) => ({ name: `library ${t}`, path: `library/${t}` })),
      // Where a computer's columns are what large text makes narrow.
      {
        // Its rows are drawn when they come near.
        name: "the library's row of favorites",
        path: 'library',
        open: (page) => main(page).getByRole('heading', { name: 'Favorites' }).scrollIntoViewIfNeeded(),
        at: [PHONES[1]!],
      },
      { name: 'favorites on a tablet', path: 'library/favorites', at: [TABLET, DESK] },
      { name: 'history on a tablet', path: 'library/history', at: [TABLET, DESK] },
      { name: 'one series', path: `library/recordings?show=${kept.series}`, at: [PHONE] },
      {
        name: 'chosen favorites',
        path: 'library/favorites',
        open: async (page) => {
          await button(page, 'Select multiple').click();
          await main(page).getByRole('checkbox').first().click();
        },
        at: [PHONE],
      },
      {
        name: 'add to a list',
        path: 'library/favorites',
        open: async (page) => {
          await main(page).locator('a[data-item]').first().click({ button: 'right' });
          await page.getByRole('menuitem', { name: /^Add to list/ }).click();
          await expect(sheet(page).getByRole('checkbox').first()).toBeVisible();
        },
        at: [PHONE],
      },
      {
        name: "a channel's lists",
        path: `channel/${channelKey(news.name)}`,
        open: async (page) => {
          await button(page, /^More/).click();
          await page.getByRole('menuitem', { name: /^Add to list/ }).click();
          await expect(sheet(page).getByRole('switch').first()).toBeVisible();
        },
        at: [PHONE],
      },
      {
        name: 'record a series',
        path: 'library/recordings',
        open: async (page) => {
          await button(page, 'Record a series').click();
          await sheet(page).getByLabel('Show title', { exact: true }).fill('Morning Table');
          await sheet(page).getByPlaceholder('Search channels').fill(kept.long.name);
          await sheet(page).getByRole('button', { name: kept.long.name }).first().click();
          await expect(sheet(page).getByRole('button', { name: 'Change channel' })).toBeVisible();
        },
        at: [PHONE],
      },
      {
        name: 'a notice with its way back',
        path: 'library/history',
        open: async (page) => {
          // The press alone is looked at: the server is not asked to forget anything.
          await page.route(/\/api\/history\/\d+/, (route) => route.fulfill({ json: {} }));
          await page
            .getByRole('button', { name: /^Remove .* from history/ })
            .first()
            .click();
          await expect(page.getByRole('button', { name: 'Undo' })).toBeVisible();
        },
        at: [PHONE],
      },
    ],
    PHONES,
  );
});

test('titles, their walls and the events keep their names whole at large text', async ({ app, browser, mistakes }) => {
  test.setTimeout(400_000);
  const kept = await keep(app);
  const week = await app.api<{ events: { begins: number; away?: { name: string } }[] }>('GET', 'events?when=week');
  const later = week.events.find((e) => e.away && e.begins > Date.now() / 1000 + 3600)!;
  await look(
    browser,
    app,
    mistakes,
    [
      { name: 'movies', path: 'movies' },
      { name: 'all movies', path: 'movies/all' },
      { name: 'a movie', path: `title/${kept.film.key}` },
      { name: 'a show', path: `title/${kept.show.key}`, at: [...PHONES, TABLET] },
      {
        name: 'versions',
        path: `title/${kept.film.key}`,
        open: async (page) => {
          await main(page).locator('button[aria-haspopup=dialog]').first().click();
          await expect(sheet(page)).toBeVisible();
        },
        at: [PHONE],
      },
      {
        name: 'filters',
        path: 'movies/all',
        open: async (page) => {
          await button(page, /^Filters/).click();
          await expect(sheet(page)).toBeVisible();
        },
        at: [PHONE],
      },
      { name: 'events', path: 'events', at: [...PHONES, DESK] },
      {
        name: 'the week',
        path: 'events/week',
        more: async (page, at) =>
          expect.soft(await halved(main(page).locator('.board h2')), `the headings of ${at}`).toEqual([]),
      },
      {
        name: 'a search for a team',
        path: `events/week?q=${encodeURIComponent(later.away!.name)}`,
        at: [PHONE],
      },
      {
        name: 'a game',
        path: 'events/week',
        open: async (page) => {
          await main(page).locator('.board button[data-item]').filter({ hasText: later.away!.name }).first().click();
          await expect(sheet(page)).toBeVisible();
        },
        at: [PHONE],
      },
    ],
    PHONES,
  );
});

test('every page and form of the settings keeps its words whole at large text', async ({
  app,
  browser,
  mistakes,
  otherScreen,
}) => {
  test.setTimeout(400_000);
  // Another device of the house, with a long name, which Activity and the list of devices show.
  await otherScreen(BEDROOM);
  // Somebody whose face asks for a PIN.
  await app.api('POST', 'profiles', { name: 'Robin', kind: 'adult', color: 'sport', pin: '2468' });
  const films = (await app.api<{ cards: Card[] }>('GET', 'browse/films?limit=24')).cards;
  await app.api('PUT', `taste/${longest(films).key}`, { verdict: 'more' });
  const watching = await app.api<{ id: string }>('POST', 'play', {
    target: { key: channelKey(news.name) },
    caps: { mse: true, maxHeight: 1080 },
    quality: 'auto',
  });
  await app.api('DELETE', `play/${watching.id}`);
  await app.api('POST', 'recordings', {
    channel: channelKey(news.name),
    start: Math.floor(Date.now() / 1000) + 3600,
    stop: Math.floor(Date.now() / 1000) + 7200,
    title: 'The Extraordinarily Long Evening of the Harbor Night Society',
    fromReel: false,
  });
  const pages = [
    ...['', 'you', 'likes', 'screen', 'people', 'screens', 'channels', 'lineup', 'guides', 'connection'],
    ...['storage', 'online', 'programs', 'log', 'data', 'about', 'channels?at=groups', 'channels?at=bring'],
  ];
  await look(
    browser,
    app,
    mistakes,
    [
      ...pages.map((s) => ({ name: `settings ${s}`, path: `settings/${s}` })),
      { name: 'pairing', path: 'pair' },
      {
        name: 'a search of the settings',
        path: 'settings',
        open: (page) => page.getByLabel('Find a setting').first().fill('re'),
        at: [PHONE],
      },
      {
        name: 'a channel to edit',
        path: 'settings/channels',
        open: async (page) => {
          await button(page, /^Edit /).click();
          await expect(sheet(page).getByLabel('Name', { exact: true })).toBeVisible();
        },
        at: [PHONE],
      },
      {
        name: 'a profile',
        path: 'settings/people',
        open: async (page) => {
          await button(page, new RegExp(accounts.profile)).click();
          await expect(sheet(page).getByLabel('Name', { exact: true })).toBeVisible();
        },
        at: [PHONE],
      },
      {
        name: 'a PIN pad',
        path: '',
        open: async (page) => {
          await page
            .getByRole('banner')
            .getByRole('button', { name: /profiles, appearance and settings/ })
            .click();
          await sheet(page).getByRole('button', { name: 'Robin' }).click();
          await expect(sheet(page).getByRole('button', { name: 'OK' })).toBeVisible();
        },
        at: [PHONE],
      },
      {
        name: 'activity',
        path: 'guide',
        open: async (page) => {
          await page
            .getByRole('banner')
            .getByRole('button', { name: /Open Activity$/ })
            .click();
          await expect(sheet(page)).toBeVisible();
        },
        // A device's name is read whole, also where a dozen letters of it would fit on its line.
        more: async (page, at) => expect.soft(await cut(sheet(page).getByText(BEDROOM)), at).toEqual([]),
        at: [PHONE],
      },
    ],
    PHONES,
  );
});

test('the way in keeps its words whole at large text', async ({ app, browser, mistakes }) => {
  test.setTimeout(300_000);
  await app.api('POST', 'profiles', { name: 'Robin', kind: 'adult', color: 'sport' });
  for (const shape of [...PHONES, TABLET, DESK]) {
    const context = await browser.newContext({
      viewport: { width: shape.width, height: shape.height },
      serviceWorkers: 'block',
      ...(shape.touch ? { hasTouch: true, isMobile: true } : {}),
    });
    const page = await context.newPage();
    listen(page, mistakes);
    const chrome = await context.newCDPSession(page);
    await chrome.send('Page.enable');
    await chrome.send('Page.setFontSizes', { fontSizes: { standard: shape.text!, fixed: 13 } });
    const whole = async (what: string) => {
      await page.evaluate(() => document.fonts.ready);
      await page.waitForTimeout(300);
      expect
        .soft(await page.evaluate(measure, shape.width), `${what} at ${shape.width}, text ${shape.text}`)
        .toEqual([]);
    };
    await page.goto(app.url);
    await whole('sign-in');
    // The server hands out only so many codes at a time: a phone and a wider screen ask for one.
    if (shape === PHONE || shape === TABLET) {
      await page.getByRole('button', { name: 'Sign in with a phone' }).click();
      await expect(page.getByRole('img', { name: /QR code/ })).toBeVisible();
      await whole('the code to pair with');
      await page.getByRole('button', { name: 'Sign in with the password' }).click();
    }
    await page.getByLabel('Household password').fill(accounts.password);
    await page.getByRole('button', { name: 'Sign in', exact: true }).click();
    await expect(page.getByRole('heading', { name: "Who's watching?" })).toBeVisible();
    await whole('who is watching');
    const question = page.getByRole('heading', { level: 1 });
    expect.soft(await halved(question), `the question at ${shape.width}, text ${shape.text}`).toEqual([]);
    // The mark at the foot is under the names, not across them.
    const names = await page.getByRole('button', { name: 'Robin' }).boundingBox();
    const mark = await page.locator('footer').boundingBox();
    expect
      .soft(mark!.y, `the mark at ${shape.width}, text ${shape.text}`)
      .toBeGreaterThanOrEqual(names!.y + names!.height);
    await context.close();
  }
});

bare('the first run keeps its words whole at large text', async ({ browser, server, mistakes }) => {
  for (const shape of [PHONE, DESK]) {
    const context = await browser.newContext({
      viewport: { width: shape.width, height: shape.height },
      serviceWorkers: 'block',
      ...(shape.touch ? { hasTouch: true, isMobile: true } : {}),
    });
    const tab = await context.newPage();
    listen(tab, mistakes);
    const chrome = await context.newCDPSession(tab);
    await chrome.send('Page.enable');
    await chrome.send('Page.setFontSizes', { fontSizes: { standard: shape.text!, fixed: 13 } });
    await tab.goto(server.url);
    await expect(tab.getByLabel('Setup token')).toBeVisible();
    await tab.evaluate(() => document.fonts.ready);
    expect.soft(await tab.evaluate(measure, shape.width), `setup at ${shape.width}`).toEqual([]);
    expect.soft(await halved(tab.getByRole('heading', { level: 1 })), `the app's name at ${shape.width}`).toEqual([]);
    // The steps have the window's width, not a strip beside the app's name.
    const field = await tab.getByLabel('Setup token').boundingBox();
    expect.soft(field!.width, `the token's field at ${shape.width}`).toBeGreaterThan(shape.width > 1000 ? 400 : 200);
    await context.close();
  }
});
