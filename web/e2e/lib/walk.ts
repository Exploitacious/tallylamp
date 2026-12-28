/**
 * What the walking robot sees and does (specs/walk.spec.ts): a house with something in every corner, a screen of one size for one
 * person, the things that must never be true of a page, and a way to press around at random that can be done again. Nothing here
 * goes by the words on screen: controls are found by their role and their place, sentences are the server's own.
 */
import { type Browser, type BrowserContext, type CDPSession, expect, type Page } from '@playwright/test';
import { appendFile, readFile } from 'node:fs/promises';
import { App } from './app.ts';
import { film, news, nightly, other, show } from './catalog.ts';
import { Panel } from './panel.ts';
import { accounts, type Proc, startPanel, startServer } from './stack.ts';

/** Every grown-up of a walked house has this one, because a house with a child in it needs one on each. */
const PIN = '2468';
export const KID = 'Theo';

// ---- the house ----

export interface House {
  server: Proc;
  panel: Panel;
  /** Keys to build addresses from. */
  channel: string;
  film: string;
  show: string;
  /** A word that finds something. */
  word: string;
  stop(): Promise<void>;
}

interface Boot {
  state: string;
  profile?: { id: string; name: string };
  profiles?: { id: string; name: string }[];
}

/** This browser is a screen of the house with this person on it. */
export async function enter(app: App, screen: string, kind: string, who: string): Promise<void> {
  let boot = await app.api<Boot>('POST', 'signin', { password: accounts.password, screen, kind });
  if (boot.profile?.name !== who) {
    const id = boot.profiles?.find((p) => p.name === who)?.id;
    expect(id, `nobody is called ${who}`).toBeTruthy();
    boot = await app.api<Boot>('POST', 'profile', { id, pin: PIN });
  }
  expect(boot.state).toBe('ready');
}

/** The whole film is watched for a while, as far as the house can tell: its place, and a line in the history. */
async function watched(app: App, key: string): Promise<void> {
  const s = await app.api<{ id: string }>('POST', 'play', {
    target: { key },
    caps: { mse: true, maxHeight: 1080 },
    quality: 'auto',
  });
  // A beat counts for five seconds at most when it follows the last one at once.
  for (let seq = 1; seq <= 8; seq++)
    await app.api('POST', `play/${s.id}/beat`, { seq, pos: seq * 5, state: 'playing', played: 5, ahead: 30, drops: 0 });
  await app.api('DELETE', `play/${s.id}`);
}

/** Favorites, a list, a watchlist, a history, a reminder, recordings, something said and something hidden, for this person. */
async function fill(app: App, house: Pick<House, 'film' | 'show' | 'channel'>, adult: boolean): Promise<void> {
  const g = await app.api<{ channels: { key: string }[]; rows: { s: number; t: string }[][] }>(
    'GET',
    'guide?scope=mine&limit=6&hours=12',
  );
  for (const c of g.channels.slice(0, 3)) await app.api('PUT', `favorites/${encodeURIComponent(c.key)}`);
  const films = (await app.api<{ cards: { key: string }[] }>('GET', 'browse/films?limit=3')).cards;
  const shows = (await app.api<{ cards: { key: string }[] }>('GET', 'browse/shows?limit=2')).cards;
  for (const c of [films[0], shows[0]]) if (c) await app.api('PUT', `watchlist/${c.key}`);
  const later = g.rows[0]?.find((p) => p.s > Date.now() / 1000 + 900);
  const first = g.channels[0]!.key;
  if (later) {
    await app.api('PUT', `watchlist/${first}@${later.s}`);
    await app.api('PUT', `reminders/${first}@${later.s}`, {
      channel: first,
      start: later.s,
      title: later.t,
      before: 5,
    });
  }
  await app.api('POST', 'lists', { name: 'Evenings', keys: g.channels.slice(0, 2).map((c) => c.key) });
  if (films[1]) await watched(app, films[1].key);
  if (films[2]) await app.api('PUT', `taste/${films[2].key}`, { verdict: 'more' });
  if (!adult) return;
  const now = Math.floor(Date.now() / 1000);
  await app.api('POST', 'recordings', {
    channel: house.channel,
    start: now + 3 * 3600,
    stop: now + 4 * 3600,
    title: 'Harbor Night',
    fromReel: false,
  });
}

/** A recording that is over, a few seconds long, so that the library has one to show. */
async function recorded(app: App, channel: string): Promise<void> {
  const rec = await app.api<{ id: number }>('POST', 'recordings', {
    channel,
    start: 0,
    stop: 0,
    title: 'Porch Hour',
  });
  await expect
    .poll(
      async () =>
        (await app.api<{ id: number; since?: number }[]>('GET', 'recordings')).find((r) => r.id === rec.id)?.since ?? 0,
      { timeout: 90_000 },
    )
    .toBeGreaterThan(0);
  await new Promise((done) => setTimeout(done, 4_000));
  await app.api('POST', `recordings/${rec.id}/stop`);
}

export async function openHouse(browser: Browser): Promise<House> {
  const fake = await startPanel();
  const panel = new Panel(fake.url);
  const server = await startServer(fake.url);
  const stop = async () => {
    await server.stop();
    await fake.stop();
  };
  const context = await browser.newContext();
  try {
    const app = new App(await context.newPage(), server.url);
    await app.api('POST', 'signin', { password: accounts.password, screen: 'Desk', kind: 'desktop' });
    await app.ready();
    await enter(app, 'Desk', 'desktop', accounts.profile);
    const key = async (name: string) =>
      (await app.api<{ top: { key: string } }>('GET', `search?q=${encodeURIComponent(name)}`)).top.key;
    const house = {
      server,
      panel,
      channel: await key(news.name),
      film: await key(await film(panel)),
      show: await key(await show(panel)),
      word: other.name.slice(0, 3),
      stop,
    };
    // A second grown-up and a child; with a child, every grown-up has a PIN.
    const { profile } = await app.api<Boot>('GET', 'boot');
    const sam = { name: profile!.name, kind: 'adult', color: 'news', pin: PIN };
    await app.api('PUT', `profiles/${profile!.id}`, sam);
    await app.api('POST', 'profiles', { name: 'Robin', kind: 'adult', color: 'sport', pin: PIN });
    await app.api('POST', 'profiles', { name: KID, kind: 'kid', color: 'kids', sees: 'family' });
    await recorded(app, await key(nightly.name));
    await fill(app, house, true);
    await enter(app, 'Desk', 'desktop', KID);
    await fill(app, house, false);
    return house;
  } catch (e) {
    await stop();
    throw e;
  } finally {
    await context.close();
  }
}

// ---- a screen ----

export const SIZES = {
  desk: { viewport: { width: 1440, height: 900 }, kind: 'desktop' },
  phone: { viewport: { width: 390, height: 844 }, kind: 'phone', hasTouch: true, isMobile: true },
  // Held upright it has the phone's frame at twice the width.
  tablet: { viewport: { width: 768, height: 1024 }, kind: 'tablet', hasTouch: true, isMobile: true },
  tv: { viewport: { width: 1920, height: 1080 }, kind: 'tv' },
} as const;
export type Size = keyof typeof SIZES;

export interface Screen {
  app: App;
  page: Page;
  size: Size;
  watch: Watch;
  close(): Promise<void>;
}

export async function openScreen(
  browser: Browser,
  house: House,
  size: Size,
  who: string,
  theme: 'dark' | 'light',
  /** TV mode switched on in a window of another width. */
  tvAt?: number,
): Promise<Screen> {
  const { viewport: usual, kind, ...touch } = SIZES[size];
  const viewport = tvAt ? { width: tvAt, height: usual.height } : usual;
  const context: BrowserContext = await browser.newContext({ viewport, ...touch });
  await context.addInitScript(remember);
  // TV mode belongs to the screen, not to a person: what a TV's browser would be taken for.
  if (size === 'tv' || tvAt)
    await context.addInitScript(() => {
      const had = JSON.parse(localStorage.getItem('tl-look') ?? '{"theme":"dark","density":"auto"}') as object;
      localStorage.setItem('tl-look', JSON.stringify({ ...had, tv: true }));
    });
  const page = await context.newPage();
  page.on('dialog', (d) => void d.dismiss());
  context.on('page', (p) => {
    if (p !== page) void p.close(); // a link that leads out of the house
  });
  const app = new App(page, house.server.url);
  await enter(app, `The ${size}`, kind, who);
  const prefs = await app.api<object>('GET', 'prefs');
  await app.api('PUT', 'prefs', { ...prefs, theme });
  const watch = new Watch(page, viewport.width);
  return { app, page, size, watch, close: () => context.close() };
}

/** In the page: everything that was ever said in a notice, an alert or a sheet, which may be gone when somebody looks. */
function remember() {
  const said: string[] = [];
  Object.assign(window, { __said: said });
  new MutationObserver(() => {
    for (const el of document.querySelectorAll('[role=alert],[role=status],dialog[open]')) {
      const t = el.textContent?.trim();
      if (t && !said.includes(t)) said.push(t);
    }
  }).observe(document, { subtree: true, childList: true, characterData: true });
}

// ---- what must never be true ----

interface Failed {
  what: string;
  path: string;
  status: number;
  code: string;
  message: string;
}

/**
 * Refusals the page answers in its own way instead of repeating the server's sentence, each with why that is an answer. Anything
 * else that fails must show the sentence that came with it.
 */
const ANSWERED: { why: string; is: (f: Failed) => boolean }[] = [
  {
    why: 'artwork that is not there, or never came, is drawn as a sleeve',
    is: (f) => f.path.includes('/img/') && (f.status === 404 || f.status === 0),
  },
  {
    why: 'the pieces of a picture are asked for again and again; a player in trouble says so itself, in its own time',
    is: (f) => f.path.includes('/m/'),
  },
  {
    why: 'the screen itself asked for something else meanwhile (a digit after a tap on the line): what it asked last shows',
    is: (f) => f.status === 410 && f.code === 'superseded',
  },
  { why: 'the pad for the PIN comes up', is: (f) => f.code === 'pin_needed' || f.code === 'app_locked' },
  { why: 'the screen has just been signed out, and the page goes to the door', is: (f) => f.status === 401 },
  {
    why: 'a beat that finds its session over opens it anew',
    is: (f) => /\/api\/play\/[^/]+(\/beat)?$/.test(f.path) && (f.status === 404 || f.status === 410),
  },
];

export class Watch {
  readonly problems = new Set<string>();
  #page: Page;
  #width: number;
  #errors: string[] = [];
  #failed: Promise<Failed>[] = [];
  #pending = new Set<unknown>();
  #cdp: CDPSession | undefined;

  constructor(page: Page, width: number) {
    this.#page = page;
    this.#width = width;
    page.on('pageerror', (e) => this.#errors.push(`uncaught: ${e.name}: ${e.message}`));
    page.on('crash', () => this.#errors.push('the page crashed'));
    page.on('console', (m) => {
      // A refused request is judged below, by whether the page said so.
      if (m.type() === 'error' && !/Failed to load resource|ERR_NETWORK_CHANGED/.test(m.text()))
        this.#errors.push(`console: ${m.text()}`);
    });
    // The stream of what happens in the house never ends, and a picture is asked for as long as it runs.
    const counted = (url: string) => !/\/api\/stream|\/m\//.test(url);
    page.on('request', (r) => counted(r.url()) && this.#pending.add(r));
    page.on('requestfinished', (r) => this.#pending.delete(r));
    page.on('requestfailed', (r) => {
      this.#pending.delete(r);
      const why = r.failure()?.errorText ?? '';
      // Given up by the page itself, as when somebody goes on before the answer is there.
      if (why === 'net::ERR_ABORTED') return;
      const path = new URL(r.url()).pathname;
      this.#failed.push(
        Promise.resolve({ what: `${r.method()} ${path}: ${why}`, path, status: 0, code: '', message: '' }),
      );
    });
    page.on('response', (res) => {
      if (res.status() < 400) return;
      const path = new URL(res.url()).pathname;
      const what = `${res.request().method()} ${path}: ${res.status()}`;
      const told = (b: { error?: { code?: string; message?: string }; title?: string }) => ({
        what,
        path,
        status: res.status(),
        code: b.error?.code ?? '',
        // A question about the line has its words as a title.
        message: b.error?.message ?? b.title ?? '',
      });
      this.#failed.push(
        res.json().then(
          (b) => told(b as Parameters<typeof told>[0]),
          () => told({}), // not JSON, or the page was left: there is no sentence to look for
        ),
      );
    });
  }

  note(kind: string, what: string): void {
    this.problems.add(`${kind}: ${what}  [${this.#page.url().replace(/^https?:\/\/[^/]+/, '')}]`);
  }

  /** The page answers, and what it asked for has arrived. */
  async settle(most = 8_000): Promise<void> {
    let late: ReturnType<typeof setTimeout> | undefined;
    const answered = await Promise.race([
      this.#page
        .evaluate(() => new Promise<boolean>((done) => requestAnimationFrame(() => setTimeout(() => done(true)))))
        // Gone to another address while being asked: that is an answer.
        .catch(() => true),
      new Promise<boolean>((done) => (late = setTimeout(() => done(false), 5_000))),
    ]);
    clearTimeout(late);
    if (!answered) return this.note('hung', 'the page did not answer within 5 s');
    const end = Date.now() + most;
    let calm = Date.now();
    while (Date.now() < end) {
      if (this.#pending.size) calm = Date.now();
      else if (Date.now() - calm > 250) break;
      await this.#page.waitForTimeout(50);
    }
    // Sheets slide and cards fade: what is measured while they move is nowhere anybody sees it.
    await this.#page
      .waitForFunction(
        () =>
          document
            .getAnimations()
            .every((a) => a.playState !== 'running' || a.effect?.getTiming().iterations === Infinity),
        undefined,
        { timeout: 1_500 },
      )
      .catch(() => undefined); // something that never ends is measured as it is
  }

  /** Errors and refusals since the last look. */
  async errors(): Promise<void> {
    for (const e of this.#errors.splice(0)) this.note('error', e);
    for (const f of await Promise.all(this.#failed.splice(0))) {
      if (ANSWERED.some((a) => a.is(f))) continue;
      if (await this.#announced(f.message)) continue;
      this.note('unsaid', `${f.what} ${f.code} "${f.message}"`);
    }
  }

  async #announced(message: string): Promise<boolean> {
    // The pad for a PIN is an answer of its own.
    const look = (m: string) => {
      const said = (window as unknown as { __said?: string[] }).__said ?? [];
      const plain = (s: string) => s.replace(/\s+/g, ' ').replace(/\.$/, '');
      const all = plain([document.body.textContent ?? '', ...said].join(' '));
      return m ? all.includes(plain(m)) : document.querySelectorAll('[role=alert]:not(:empty)').length > 0;
    };
    const end = Date.now() + 3_000;
    do {
      // A page that was left takes its sentence with it, and what it failed to get with it.
      if (await this.#page.evaluate(look, message).catch(() => true)) return true;
      await this.#page.waitForTimeout(150);
    } while (Date.now() < end);
    return false;
  }

  /** How the page is laid out, as it stands. */
  async layout(): Promise<void> {
    const found = await this.#page.evaluate(measure, this.#width).catch(() => []); // gone to another page meanwhile
    for (const [kind, what] of found) this.note(kind, what);
  }

  /** Every control has a name, as Chrome itself would tell a screen reader. */
  async names(): Promise<void> {
    this.#cdp ??= await this.#page.context().newCDPSession(this.#page);
    const { nodes } = await this.#cdp.send('Accessibility.getFullAXTree');
    const controls =
      /^(button|link|textbox|searchbox|combobox|checkbox|radio|switch|slider|tab|spinbutton|option|menuitem.*)$/;
    for (const n of nodes) {
      if (n.ignored || !controls.test(String(n.role?.value)) || String(n.name?.value ?? '').trim()) continue;
      const about = await this.#cdp
        .send('DOM.describeNode', { backendNodeId: n.backendDOMNodeId! })
        .then((d) => ({ tag: d.node.localName, attributes: d.node.attributes ?? [] }))
        .catch(() => undefined); // drawn anew while the tree was read
      // Hidden from everybody but a pointer, and in Chrome's tree only while it holds the focus that pointer gave it.
      if (!about || about.attributes.join(' ').includes('aria-hidden true')) continue;
      this.note('unnamed', `${String(n.role?.value)}: ${about.tag} ${about.attributes.join(' ').slice(0, 120)}`);
    }
  }

  async all(): Promise<void> {
    await this.settle();
    await this.errors();
    await this.layout();
    await this.names();
  }
}

/**
 * In the page: wider than the window, words cut off by their own box without an ellipsis or a title, words under 12 px, and two
 * controls lying over each other.
 */
function measure(width: number): [string, string][] {
  const out: [string, string][] = [];
  const root = document.documentElement;
  const wide = Math.max(root.scrollWidth, root.clientWidth);
  if (root.scrollWidth > root.clientWidth + 1 || root.clientWidth > width + 1)
    out.push(['wide', `the page is ${wide} px wide in a window of ${width}`]);

  const called = (el: Element) => {
    const classes = (typeof el.className === 'string' ? el.className : '')
      .split(/\s+/)
      .filter((c) => c && !c.startsWith('svelte-'));
    const text = (el.getAttribute('aria-label') || el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40);
    return `${[el.tagName.toLowerCase(), ...classes].join('.')} "${text}"`;
  };
  const shown = (el: Element) => {
    if (!el.checkVisibility({ opacityProperty: true, visibilityProperty: true })) return false;
    const r = el.getBoundingClientRect();
    return r.width > 1 && r.height > 1;
  };

  // What an action says is all there is to know about it: none of its words may be cut off, not even with an ellipsis to own
  // up to it, none may stick out of it, and none may be broken in two. Sheets and menus too. The lamp in the bar is no action
  // but a report: a long program name may end early there, its tooltip and its spoken name have the whole of it.
  const ACTION =
    'button.button,a.button,.chip,[role=tab],.tabs a,[role^=menuitem],dialog footer button,button.t-label:not(.lamp),a.t-label';
  for (const action of document.querySelectorAll(ACTION)) {
    if (!shown(action)) continue;
    const box = action.getBoundingClientRect();
    const inside = document.createTreeWalker(action, NodeFilter.SHOW_TEXT);
    const word = document.createRange();
    let why = '';
    for (let n = inside.nextNode(); n && !why; n = inside.nextNode()) {
      const parent = n.parentElement!;
      if (!n.textContent?.trim() || parent.closest('svg') || !shown(parent)) continue;
      // Words that are there for a screen reader alone, beside a drawing that says it, are not cut: they are not shown.
      let unseen = false;
      for (let p: Element | null = parent; p && p !== action && !unseen; p = p.parentElement)
        unseen = getComputedStyle(p).clipPath === 'inset(50%)';
      if (unseen) continue;
      for (let p: Element | null = parent; p && action.contains(p) && !why; p = p.parentElement) {
        const s = getComputedStyle(p);
        if (s.textOverflow === 'ellipsis' && p.scrollWidth > p.clientWidth + 1) why = 'ends in an ellipsis';
        else if (s.webkitLineClamp !== 'none' && p.scrollHeight > p.clientHeight + 2) why = 'lost its last lines';
      }
      for (const m of n.textContent.matchAll(/[^\s-]+/g)) {
        if (why) break;
        word.setStart(n, m.index);
        word.setEnd(n, m.index + m[0].length);
        const at = [...word.getClientRects()].filter((r) => r.width);
        if (new Set(at.map((r) => Math.round(r.top))).size > 1) why = `breaks "${m[0]}" in two`;
        else if (at.some((r) => r.left < box.left - 1.5 || r.right > box.right + 1.5)) why = 'sticks out of it';
      }
    }
    if (why) out.push(['action', `${called(action)} ${why}`]);
  }

  const texts = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  const range = document.createRange();
  for (let n = texts.nextNode(); n; n = texts.nextNode()) {
    const parent = n.parentElement;
    if (!n.textContent?.trim() || !parent || parent.closest('svg,script,style,option,textarea') || !shown(parent))
      continue;
    const size = parseFloat(getComputedStyle(parent).fontSize);
    // Letters drawn to fit their box, a channel's name on its plate and a person's initial in their avatar, are no words to read.
    if (size < 11.95 && !parent.closest('.plate,.face')) out.push(['small', `${size} px: ${called(parent)}`]);
    let box: Element = parent;
    while (box.parentElement && /^(inline|contents)$/.test(getComputedStyle(box).display)) box = box.parentElement;
    const s = getComputedStyle(box);
    const cuts = (v: string) => v === 'hidden' || v === 'clip';
    if ((!cuts(s.overflowX) && !cuts(s.overflowY)) || box.closest('[title]') || s.webkitLineClamp !== 'none') continue;
    const b = box.getBoundingClientRect();
    if (b.width < 4 || b.height < 4) continue; // folded away
    range.selectNodeContents(n);
    for (const t of range.getClientRects()) {
      if (!t.width) continue;
      const sideways =
        cuts(s.overflowX) && s.textOverflow !== 'ellipsis' && (t.right > b.right + 1.5 || t.left < b.left - 1.5);
      const down = cuts(s.overflowY) && (t.bottom > b.bottom + 3 || t.top < b.top - 3);
      if (sideways || down) {
        out.push(['cut', `${called(box)} ${sideways ? 'at the side' : 'below'}`]);
        break;
      }
    }
  }

  const CONTROL =
    'a[href],button,input:not([type=hidden]):not([type=file]),select,textarea,[role=button],[role=switch],[role=radio],' +
    '[role=checkbox],[role=tab],[role^=menuitem],[role=slider],[tabindex]:not([tabindex="-1"])';
  const layers = document.querySelectorAll('dialog[open],[data-layer]');
  const scope: ParentNode = layers[layers.length - 1] ?? document;
  interface Box {
    el: Element;
    l: number;
    t: number;
    r: number;
    b: number;
    floats: boolean;
  }
  const boxes: Box[] = [];
  for (const el of scope.querySelectorAll(CONTROL)) {
    if (!shown(el) || getComputedStyle(el).pointerEvents === 'none' || el.closest('[inert]')) continue;
    const r = el.getBoundingClientRect();
    const box = { el, l: r.left, t: r.top, r: r.right, b: r.bottom, floats: false };
    // Only what can be seen of it: a shelf hides the rest of a card, and the bars stand over what scrolls under them.
    for (let p: Element | null = el; p; p = p.parentElement) {
      const s = getComputedStyle(p);
      if (s.position === 'fixed' || s.position === 'sticky' || p.hasAttribute('popover')) box.floats = true;
      if (p === el || (s.overflowX === 'visible' && s.overflowY === 'visible')) continue;
      const q = p.getBoundingClientRect();
      box.l = Math.max(box.l, q.left);
      box.t = Math.max(box.t, q.top);
      box.r = Math.min(box.r, q.right);
      box.b = Math.min(box.b, q.bottom);
    }
    box.l = Math.max(box.l, 0);
    box.t = Math.max(box.t, 0);
    box.r = Math.min(box.r, innerWidth);
    box.b = Math.min(box.b, innerHeight);
    if (box.r - box.l > 2 && box.b - box.t > 2) boxes.push(box);
  }
  const reaches = (a: Box, x: number, y: number) => {
    const at = document.elementFromPoint(x, y);
    return (
      !!at && (a.el === at || a.el.contains(at) || (at.closest('label') as HTMLLabelElement | null)?.control === a.el)
    );
  };
  const inside = (a: Box, b: Box) => a.l >= b.l - 2 && a.t >= b.t - 2 && a.r <= b.r + 2 && a.b <= b.b + 2;
  for (let i = 0; i < boxes.length; i++)
    for (let j = i + 1; j < boxes.length; j++) {
      const a = boxes[i]!;
      const b = boxes[j]!;
      const l = Math.max(a.l, b.l);
      const t = Math.max(a.t, b.t);
      const r = Math.min(a.r, b.r);
      const bottom = Math.min(a.b, b.b);
      if (r - l <= 2 || bottom - t <= 2 || a.el.contains(b.el) || b.el.contains(a.el)) continue;
      // A notice lies over what is under it for a moment, can be dismissed, and goes by itself.
      if (!a.el.closest('[popover]') !== !b.el.closest('[popover]')) continue;
      // Content that scrolls under a bar is not lying over it, nor is what stands still on the page under the top bar.
      if (a.floats !== b.floats || !a.el.closest('header[data-fixed]') !== !b.el.closest('header[data-fixed]'))
        continue;
      const area = (c: Box) => (c.r - c.l) * (c.b - c.t);
      const [small, big] = area(a) <= area(b) ? [a, b] : [b, a];
      const taken = (c: Box, other: Box) => {
        const x = (c.l + c.r) / 2;
        const y = (c.t + c.b) / 2;
        return !reaches(c, x, y) && reaches(other, x, y);
      };
      // A way in for a pointer alone, hidden from everybody else, repeats what stands on it: only covering would be wrong.
      const spare = [a, b].find((c) => c.el.closest('[aria-hidden=true]'));
      // A small action pinned on a card is meant, also where it reaches a little past the card.
      const pinned = inside(small, big) || (area(small) * 4 < area(big) && (r - l) * (bottom - t) > area(small) * 0.75);
      if (spare) {
        const other = spare === a ? b : a;
        if (taken(other, spare)) out.push(['over', `${called(other.el)} is covered by ${called(spare.el)}`]);
      } else if (pinned) {
        if (taken(small, big)) out.push(['over', `${called(small.el)} is covered by ${called(big.el)}`]);
      }
      // What can be pressed is often drawn larger than what is seen: neighbors may share a few pixels of their edges.
      else if (r - l > 8 && bottom - t > 8) {
        const x = (l + r) / 2;
        const y = (t + bottom) / 2;
        if (reaches(a, x, y) || reaches(b, x, y)) out.push(['over', `${called(a.el)} and ${called(b.el)}`]);
      }
    }
  return out;
}

// ---- a TV: arrows ----

/**
 * From where the focus is, arrows alone: every control of the page as it was opened must be come to, and the focus is never
 * lost. The presses are made in the page, as events the app's own key handler takes, because a long page needs hundreds of
 * them; the first one is the browser's, so that a key that never arrives is noticed.
 */
export async function reach(screen: Screen): Promise<void> {
  await screen.page.keyboard.press('ArrowDown');
  for (const [kind, what] of await screen.page.evaluate(arrows)) screen.watch.note(kind, what);
}

/** In the page: a search, outward from the focus, over what each arrow leads to. */
async function arrows(): Promise<[string, string][]> {
  const out: [string, string][] = [];
  const CONTROL = 'a[href],button:not(:disabled),input:not(:disabled):not([type=hidden]):not([type=file]),[tabindex]';
  const what = (el: Element) => el.outerHTML.replace(/ class="[^"]*"/g, '').slice(0, 160);
  const rendered = (el: Element) => el.getClientRects().length > 0 && el.checkVisibility({ visibilityProperty: true });
  // With something lying over the page, only that can be come to.
  const layer = [...document.querySelectorAll('dialog[open],[data-layer]')].pop();
  const targets = [...(layer ?? document).querySelectorAll<HTMLElement>(CONTROL)].filter(
    (el) =>
      (el.tabIndex >= 0 || el.hasAttribute('data-item')) &&
      !el.closest('[inert],[aria-hidden=true],[popover]') &&
      // The link past the bar is for the Tab key, which a remote does not have.
      !el.matches('a[href="#main"]') &&
      rendered(el),
  );
  if (!targets.length) return out;
  const here = () => {
    const a = document.activeElement as HTMLElement | null;
    return !a || a === document.body || a === document.documentElement || a.tagName === 'MAIN' ? null : a;
  };
  const press = async (key: string) => {
    const on = document.activeElement ?? document.body;
    on.dispatchEvent(new KeyboardEvent('keydown', { key, code: key, bubbles: true, cancelable: true }));
    on.dispatchEvent(new KeyboardEvent('keyup', { key, code: key, bubbles: true, cancelable: true }));
    await new Promise((done) => setTimeout(done)); // a long list draws what has come into sight
  };
  const layers = () => document.querySelectorAll('dialog[open],[data-layer]').length;
  const open = layers();
  /** What opened over the page goes, and is waited for: a second Escape while it slides away would leave the page. */
  const shut = async () => {
    if (layers() <= open) return;
    await press('Escape');
    for (let i = 0; i < 40 && layers() > open; i++) await new Promise((done) => setTimeout(done, 25));
  };
  const start = here();
  if (!start) return [['lost', 'the first arrow finds nothing to stand on']];
  const seen = new Set<HTMLElement>([start]);
  const queue = [start];
  // Up is the way to the bar from anywhere on a page (docs/DESIGN.md), and what hangs on the bar is found from there.
  let up: HTMLElement | null = start;
  for (let i = 0; i < 60 && up && !up.closest('header[data-fixed]') && layers() === open; i++) {
    await press('ArrowUp');
    up = here();
  }
  await shut();
  if (up && !seen.has(up)) {
    seen.add(up);
    queue.unshift(up);
  }
  // A slow machine needs its time; a walk that was cut short says so, and not that the rest is out of reach.
  const end = Date.now() + 120_000;
  for (let n = 0; n < queue.length && Date.now() < end && targets.some((t) => t.isConnected && !seen.has(t)); n++) {
    const at = queue[n]!;
    for (const key of ['ArrowDown', 'ArrowRight', 'ArrowLeft', 'ArrowUp']) {
      at.focus();
      if (document.activeElement !== at) break; // drawn anew since: what stands there now is found from its neighbors
      // As an arrow would have left it, wholly in sight: a row that goes sideways keeps a half-hidden one half hidden.
      at.scrollIntoView({ block: 'nearest', inline: 'nearest' });
      await press(key);
      // A grid that keeps the focus itself moves within itself: the same key again, until it lets go.
      for (let i = 0; i < 60 && here() === at && !at.matches('a,button,input,select,textarea'); i++) await press(key);
      const now = here();
      if (!now) {
        out.push(['lost', `${key} loses the focus, from ${what(at)}`]);
        continue;
      }
      // Something opened over the page: shut it and go on.
      if (layers() > open) await shut();
      else if (!seen.has(now)) {
        seen.add(now);
        queue.push(now);
      }
    }
  }
  const left = targets.filter((t) => !seen.has(t) && t.isConnected && rendered(t));
  if (left.length && Date.now() >= end)
    out.push(['unreached', `not finished in two minutes: ${seen.size} controls visited, ${left.length} to go`]);
  else for (const t of left.slice(0, 5)) out.push(['unreached', `the arrows do not come to ${what(t)}`]);
  return out;
}

// ---- pressing at random ----

/** The same numbers for the same seed (mulberry32). */
export function random(seed: number): (below: number) => number {
  let a = seed >>> 0;
  return (below) => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return Math.floor((((t ^ (t >>> 14)) >>> 0) / 4294967296) * below);
  };
}

export interface Step {
  do: 'press' | 'menu' | 'key' | 'type' | 'back' | 'forward' | 'open' | 'scroll' | 'wait';
  /** Which of the controls in sight, counted in the order they stand. */
  nth?: number;
  /** What was there, for whoever reads the steps; a step that is done again goes by `nth`. */
  what?: string;
  key?: string;
  text?: string;
  to?: string;
  by?: number;
}

const KEYS = [
  ...['Escape', 'Escape', 'Escape', 'Enter', 'Enter', 'Tab', 'Shift+Tab', 'Space', 'Backspace', 'PageUp', 'PageDown'],
  ...['ArrowUp', 'ArrowDown', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'ArrowRight'],
  ...['/', '?', '.', '1', '2', 'k', 'j', 'l', 'm', 'g', 'b', 'r', 'n', 'z', 'i', 'c', 'a', 'q', 's', 'e', 'h'],
];
const TYPED = ['news', 'me', 'a', 'studio', 'zzz', '12', ' ', '>', '>sleep 1', 'http://nowhere.example', PIN, '0000'];

/** Marks the controls in sight, those of what lies on top when something does, and says what they are. */
async function inSight(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const CONTROL =
      'a[href],button:not(:disabled):not([aria-disabled=true]),input:not(:disabled):not([type=hidden]):not([type=file]),' +
      'textarea,[role=slider],[role=option],[data-item]';
    const layers = document.querySelectorAll('dialog[open],[data-layer]');
    // A notice stands over everything, and its Undo is pressed like any button.
    const where: ParentNode[] = [layers[layers.length - 1] ?? document, ...document.querySelectorAll('[popover]')];
    for (const el of document.querySelectorAll('[data-walk]')) el.removeAttribute('data-walk');
    const out: string[] = [];
    for (const el of new Set(where.flatMap((w) => [...w.querySelectorAll<HTMLElement>(CONTROL)]))) {
      if (!el.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue;
      const r = el.getBoundingClientRect();
      if (r.width < 4 || r.height < 4 || r.bottom < 0 || r.top > innerHeight || r.right < 0 || r.left > innerWidth)
        continue;
      el.setAttribute('data-walk', String(out.length));
      const name = (el.getAttribute('aria-label') || el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 60);
      const input = el instanceof HTMLInputElement ? `[${el.type}]` : '';
      out.push(`${el.tagName.toLowerCase()}${input} ${name}`);
    }
    return out;
  });
}

async function choose(page: Page, next: (below: number) => number, paths: string[]): Promise<Step> {
  const roll = next(100);
  const list = await inSight(page);
  const typing = await page.evaluate(() => {
    const a = document.activeElement;
    return a instanceof HTMLTextAreaElement || (a instanceof HTMLInputElement && !/checkbox|radio|button/.test(a.type));
  });
  if (typing && roll < 35) return { do: 'type', text: TYPED[next(TYPED.length)]! };
  if (roll < 58 && list.length) {
    const nth = next(list.length);
    return { do: 'press', nth, what: list[nth]! };
  }
  if (roll < 63 && list.length) {
    const nth = next(list.length);
    return { do: 'menu', nth, what: list[nth]! };
  }
  if (roll < 83) return { do: 'key', key: KEYS[next(KEYS.length)]! };
  if (roll < 89) return { do: 'back' };
  if (roll < 91) return { do: 'forward' };
  if (roll < 95) return { do: 'open', to: paths[next(paths.length)]! };
  if (roll < 98) return { do: 'scroll', by: (next(2) ? 1 : -1) * (200 + next(900)) };
  return { do: 'wait', by: 200 + next(1_500) };
}

async function take(screen: Screen, step: Step): Promise<void> {
  const { page, size, app } = screen;
  const at = () => page.locator(`[data-walk="${step.nth}"]`);
  // A control that moves or is covered just now is let be: what lies over what is measured, not found by pressing.
  const letBe = (e: Error) => {
    if (
      !/Timeout|not attached|not visible|outside of the viewport|Target.*closed|context was destroyed/i.test(e.message)
    )
      throw e;
  };
  switch (step.do) {
    case 'press':
      await ('hasTouch' in SIZES[size] ? at().tap({ timeout: 1_500 }) : at().click({ timeout: 1_500 })).catch(letBe);
      break;
    case 'menu':
      await at().click({ button: 'right', timeout: 1_500 }).catch(letBe);
      break;
    case 'key':
      await page.keyboard.press(step.key!);
      break;
    case 'type':
      await page.keyboard.press('Control+a');
      await page.keyboard.type(step.text!);
      break;
    case 'back':
      await page.goBack({ timeout: 5_000 }).catch(letBe);
      break;
    case 'forward':
      await page.goForward({ timeout: 5_000 }).catch(letBe);
      break;
    case 'open':
      await page.goto(`${app.url}${step.to}`);
      break;
    case 'scroll':
      await page.mouse.wheel(0, step.by!);
      break;
    case 'wait':
      await page.waitForTimeout(step.by!);
      break;
  }
}

/** Back to where there is something to press: a robot signs itself out, picks another person, and leaves the app. */
async function recover(screen: Screen, house: House, who: string, log: (line: object) => Promise<void>) {
  const { page, app, size } = screen;
  const away = !page.url().startsWith(house.server.url);
  const boot = await app.api<Boot>('GET', 'boot');
  if (!away && boot.state === 'ready') return;
  await log({ back: away ? page.url() : boot.state });
  await enter(app, `The ${size}`, SIZES[size].kind, who);
  await page.goto(app.url);
}

export interface Walk {
  seed: number;
  seconds: number;
  who: string;
  paths: string[];
  /** The file every step is written to as it is taken. */
  steps: string;
  /** A file of steps to take again instead of choosing. */
  again?: string | undefined;
}

/** Presses around until the time is over, looking at the page after every press. Returns how many steps were taken. */
export async function wander(screen: Screen, house: House, walk: Walk): Promise<number> {
  const { page, watch } = screen;
  const next = random(walk.seed);
  const log = (line: object) => appendFile(walk.steps, `${JSON.stringify(line)}\n`);
  const again = walk.again
    ? (await readFile(walk.again, 'utf8'))
        .split('\n')
        .filter(Boolean)
        .map((l) => JSON.parse(l) as Step)
        .filter((s) => s.do)
    : undefined;
  await page.goto(screen.app.url);
  await watch.settle();
  const end = Date.now() + walk.seconds * 1_000;
  let n = 0;
  while (again ? n < again.length : Date.now() < end) {
    const step = again ? again[n]! : await choose(page, next, walk.paths);
    if (again) await inSight(page);
    n++;
    await log({ n, ...step, url: page.url().replace(house.server.url, '') });
    const before = watch.problems.size;
    await take(screen, step);
    await watch.settle(2_500);
    await watch.errors();
    await recover(screen, house, walk.who, log);
    await watch.layout();
    if (n % 5 === 0) await watch.names();
    if (watch.problems.size > before) await log({ found: [...watch.problems].slice(before) });
    if (watch.problems.size >= 25) break; // enough to work on
  }
  return n;
}
