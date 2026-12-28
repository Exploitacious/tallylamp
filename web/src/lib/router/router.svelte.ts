import { onDestroy, tick, type Component } from 'svelte';
import { again } from '../again';
import { afterFrame } from '../quiet';
import { leaveFor, leaving } from './leave';
import { compile, queryString, type Compiled, type Params, type Query } from './paths';

/**
 * A small typed router on the history API.
 *
 * - Every history entry remembers its scroll position, its focused element and whatever its page asked to keep
 *   (`remember`), so Back lands where the person left.
 * - Sheets and menus are entries too (`pushLayer`), so a phone's back gesture and a TV's Back key close the top
 *   one instead of leaving the page.
 * - Links are plain `<a href>`; one listener on the document takes the ones that are ours and preloads on intent.
 */
export interface RouteDef {
  path: string;
  /** The word in the browser tab. Pages may set `router.title` to something better. */
  title: string;
  load: () => Promise<{ default: Component }>;
  /** Which place in the frame is lit. */
  tab?: string;
  /** Start fetching the data this page shows. Called on hover, focus and press, before the navigation. */
  prefetch?: (params: Record<string, string>, query: URLSearchParams) => void;
  /** The page wants the whole window: no bars. */
  bare?: boolean;
}

interface Entry {
  id: string;
  scroll: number;
  focus?: string | undefined;
  kept: Record<string, unknown>;
  /** The query this page settled on, when it was changed after the entry was made. */
  search?: string;
}

interface HistoryState {
  id: string;
  at: number;
  layer: number;
}

export interface Match {
  name: string;
  def: RouteDef;
  params: Record<string, string>;
  query: URLSearchParams;
}

const MAX_ENTRIES = 60;
const LAYER_GRACE = 80;
/** How long the frame waits for the code of the first page before it is drawn without it. Home comes along with the document. */
const TOGETHER = 120;
/**
 * The browser answers a step back in a few milliseconds, but a weak or busy screen can take a second. An answer that came after we
 * stopped waiting would look like somebody pressing Back, and take away what was just opened.
 */
const POP_DEADLINE = 3000;

const newId = () => Math.random().toString(36).slice(2, 10);

export function baseOf(baseUri: string): string {
  return new URL('.', baseUri).pathname;
}

export class Router<R extends Record<string, RouteDef>> {
  /** The page on screen. */
  match = $state.raw<Match | null>(null);
  page = $state.raw<Component | null>(null);
  /** The place being opened, lit in the frame before its code has arrived. */
  going = $state.raw<string | null>(null);
  /** The name and query of what is on screen. */
  title = $state('');
  entryId = $state('');
  problem = $state.raw<unknown>(null);
  /**
   * The first page's code has come (or failed, or takes its time): worth drawing the frame, because now it is drawn once, with
   * the page in it.
   */
  ready = $state(false);

  readonly base: string;
  #routes: { name: string; def: RouteDef; compiled: Compiled }[];
  #entries = new Map<string, Entry>();
  #savers = new Map<string, () => unknown>();
  #layers: { close: (back?: boolean) => void }[] = [];
  #dead = 0; // layers closed on screen whose history entry is still there
  #timer: ReturnType<typeof setTimeout> | undefined;
  #popping = false; // we asked the browser to drop such entries and wait for it
  #after: (() => void)[] = [];
  #at = 0;
  #run = 0;
  /** How far down the page was when it was last left. */
  #top = 0;
  #loaded = new Map<string, Component>();
  #leaving: ((to: Match) => void)[] = [];

  constructor(routes: R, baseUri: string) {
    this.base = baseOf(baseUri);
    this.#routes = Object.entries(routes).map(([name, def]) => ({ name, def, compiled: compile(def.path) }));
  }

  /** A path inside the app, ready for `href`. */
  href<N extends keyof R & string>(name: N, params?: Params<R[N]['path']>, query?: Query): string {
    const route = this.#routes.find((r) => r.name === name);
    if (!route) throw new Error(`no route ${name}`);
    return this.base + route.compiled.build((params ?? {}) as Record<string, string | undefined>) + queryString(query);
  }

  /** Turns a server-given app path ("/movies?genre=noir") into an href under our base. */
  path(appPath: string): string {
    return this.base + appPath.replace(/^\/+/, '');
  }

  resolve(url: URL): Match | null {
    if (url.origin !== location.origin || !`${url.pathname}/`.startsWith(this.base)) return null;
    const path = url.pathname.slice(this.base.length);
    for (const r of this.#routes) {
      const params = r.compiled.match(path);
      if (params) return { name: r.name, def: r.def, params, query: url.searchParams };
    }
    return null;
  }

  /** Shows the page of this address and follows the links. Returns what stops that. */
  start(): () => void {
    history.scrollRestoration = 'manual';
    const late = setTimeout(() => (this.ready = true), TOGETHER);
    const state = history.state as HistoryState | null;
    if (state) this.#restoreEntries(); // only an entry that has been here before has a place to come back to
    this.#at = state?.at ?? 0;
    const id = state?.id ?? newId();
    history.replaceState({ id, at: this.#at, layer: 0 } satisfies HistoryState, '');
    void this.#show(id, true);

    const popped = (e: PopStateEvent) => this.#moved(e.state as HistoryState | null);
    const clicked = (e: MouseEvent) => this.#clicked(e);
    const leaving = () => {
      this.#capture();
      this.#storeEntries();
    };
    let intent: ReturnType<typeof setTimeout> | undefined;
    const hovered = (e: Event) => {
      clearTimeout(intent);
      const a = (e.target as Element | null)?.closest?.('a[href]') as HTMLAnchorElement | null;
      if (a) intent = setTimeout(() => this.preload(a.href), e.type === 'pointerdown' ? 0 : 120);
    };
    addEventListener('popstate', popped);
    document.addEventListener('click', clicked);
    addEventListener('pagehide', leaving);
    document.addEventListener('pointerover', hovered, { passive: true });
    document.addEventListener('pointerdown', hovered, { passive: true });
    document.addEventListener('focusin', hovered, { passive: true });
    return () => {
      clearTimeout(late);
      removeEventListener('popstate', popped);
      document.removeEventListener('click', clicked);
      removeEventListener('pagehide', leaving);
      document.removeEventListener('pointerover', hovered);
      document.removeEventListener('pointerdown', hovered);
      document.removeEventListener('focusin', hovered);
    };
  }

  preload(href: string): void {
    const m = this.resolve(new URL(href, document.baseURI));
    if (!m) return;
    void this.#load(m).catch(() => undefined); // the real navigation reports it
    m.def.prefetch?.(m.params, m.query);
  }

  /** Called before the page on screen is replaced. */
  onLeave(fn: (to: Match) => void): () => void {
    this.#leaving.push(fn);
    return () => {
      this.#leaving = this.#leaving.filter((f) => f !== fn);
    };
  }

  /**
   * `behind` puts another page into the history first, unseen: Back from the new one lands there, on the element named by
   * `focus`. For results opened out of a search that was only lying over a page.
   */
  go(
    href: string,
    opts: { replace?: boolean; behind?: { href: string; focus?: string | undefined } } = {},
    under = [...this.#layers],
  ): void {
    const url = new URL(href, document.baseURI);
    if (!this.resolve(url)) {
      leaveFor(url.href);
      return;
    }
    if (this.#popping) {
      // Only what was open at the press belongs to the old page; what opens while we wait lies over the new one.
      this.#after.push(() => this.go(href, opts, under));
      return;
    }
    if (opts.replace === true && this.#layers.length + this.#dead > 0) {
      // The page is replaced, not what lies over it: those entries go first, or Back would find the old page under the new one.
      const n = this.#layers.length + this.#dead;
      this.#dead = 0;
      clearTimeout(this.#timer);
      for (const l of this.#layers.splice(0).reverse()) l.close();
      this.#popping = true;
      this.#after.push(() => this.go(href, opts));
      history.go(-n);
      setTimeout(() => this.#popped(), POP_DEADLINE);
      return;
    }
    this.#capture();
    // A sheet that is open or closing gives its history entry to the page it opened.
    const old = this.#layers.filter((l) => under.includes(l));
    this.#layers = this.#layers.filter((l) => !under.includes(l));
    const over = old.length + this.#dead > 0;
    this.#dead = 0;
    clearTimeout(this.#timer);
    for (const l of old.reverse()) l.close();
    let replace = opts.replace === true || over;
    if (opts.behind) {
      const id = newId();
      this.#entry(id).focus = opts.behind.focus;
      if (!replace) this.#at++;
      history[replace ? 'replaceState' : 'pushState'](
        { id, at: this.#at, layer: 0 } satisfies HistoryState,
        '',
        new URL(opts.behind.href, document.baseURI),
      );
      replace = false;
    }
    const same = opts.replace === true && this.match?.name === this.resolve(url)?.name;
    const id = same ? this.entryId : newId();
    if (!replace) this.#at++;
    history[replace ? 'replaceState' : 'pushState']({ id, at: this.#at, layer: 0 } satisfies HistoryState, '', url);
    void this.#show(id, false, same);
  }

  /** Whether this address is that page. */
  at(name: keyof R & string): boolean {
    return this.resolve(new URL(location.href))?.name === name;
  }

  /** Changes the query of the page on screen without a new entry: filters, search as you type. */
  query(next: Query): void {
    if (!this.match) return;
    const url = new URL(location.href);
    url.search = queryString({ ...Object.fromEntries(url.searchParams), ...next });
    history.replaceState(history.state, '', url);
    this.#entry(this.entryId).search = url.search;
    const m = this.resolve(url);
    if (m) this.match = m;
  }

  /** Back, or somewhere sensible when there is nothing to go back to. */
  back(fallback?: string): void {
    if (this.#popping) {
      this.#after.push(() => this.back(fallback)); // entries of closed sheets are on their way out
      return;
    }
    // A sheet that closed a moment ago still has its entry: that is not a step back.
    const closed = this.#dead;
    this.#dead = 0;
    clearTimeout(this.#timer);
    if (this.#at - closed > 0) history.go(-1 - closed);
    else this.go(fallback ?? this.base, { replace: true });
  }

  get canGoBack(): boolean {
    return this.#at > 0;
  }

  /**
   * Opens something above the page that Back should close. Returns the function that closes it from our side.
   * `close` is called once, whoever closes it. `back`: a Back press on this page did, which what has a reason to stay can
   * answer with a new layer; otherwise the page under it is going away.
   */
  pushLayer(close: (back?: boolean) => void): () => void {
    const layer = { close };
    this.#layers.push(layer);
    const depth = this.#layers.length;
    const enter = () => {
      if (!this.#layers.includes(layer)) return; // closed again while we waited
      this.#at++;
      history.pushState({ id: this.entryId, at: this.#at, layer: depth } satisfies HistoryState, '');
    };
    if (this.#popping) this.#after.push(enter);
    else if (this.#dead > 0) {
      this.#dead--; // reuse the entry of the layer that just closed
      if (this.#dead === 0) clearTimeout(this.#timer);
    } else enter();
    return () => {
      const i = this.#layers.indexOf(layer);
      if (i < 0) return;
      this.#layers.splice(i, 1);
      this.#dead++;
      clearTimeout(this.#timer);
      this.#timer = setTimeout(() => {
        // Nothing took the entries over: drop them.
        const n = this.#dead;
        this.#dead = 0;
        if (n === 0 || leaving()) return;
        this.#popping = true;
        history.go(-n);
        setTimeout(() => this.#popped(), POP_DEADLINE);
      }, LAYER_GRACE);
    };
  }

  get layers(): number {
    return this.#layers.length;
  }

  /**
   * Keeps a value with this history entry. Returns what was kept the last time this entry was on screen.
   * Call it while a component is being created.
   */
  remember<T>(name: string, snapshot: () => T): T | undefined {
    const was = this.#entries.get(this.entryId)?.kept[name] as T | undefined;
    this.#savers.set(name, snapshot);
    onDestroy(() => {
      if (this.#savers.get(name) === snapshot) this.#savers.delete(name);
    });
    return was;
  }

  /**
   * A filter chosen from a menu is written while the menu's own history entry is on top, so the page's entry below still has
   * the old address. It is put right whenever we land on it.
   */
  #address(id: string): void {
    const search = this.#entries.get(id)?.search;
    if (search !== undefined && search !== location.search)
      history.replaceState(history.state, '', location.pathname + search);
  }

  /** The entries we asked the browser to drop are gone (or it never answered). */
  #popped(): void {
    if (!this.#popping) return;
    this.#popping = false;
    for (const fn of this.#after.splice(0)) fn();
  }

  #moved(state: HistoryState | null): void {
    const at = state?.at ?? 0;
    const layer = state?.layer ?? 0;
    const back = at < this.#at;
    this.#at = at;
    if (this.#popping) {
      this.#address(this.entryId);
      this.#popped();
      return;
    }
    if (state && state.id === this.entryId) {
      // Back out of a sheet, or forward into one that is long gone. Or back before the next page had come: then it is not wanted.
      if (this.going !== null) {
        this.#run++;
        this.going = null;
      }
      for (const l of this.#layers.splice(layer).reverse()) l.close(true);
      this.#address(this.entryId);
      return;
    }
    if (state && layer > 0) {
      history.go(back ? -1 : 1); // the entry of a sheet on another page: nothing to show
      return;
    }
    this.#capture();
    for (const l of this.#layers.splice(0).reverse()) l.close();
    const id = state?.id ?? newId();
    if (!state) history.replaceState({ id, at, layer: 0 } satisfies HistoryState, '');
    this.#address(id);
    void this.#show(id, true);
  }

  #clicked(e: MouseEvent): void {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    const a = (e.target as Element | null)?.closest?.('a[href]') as HTMLAnchorElement | null;
    if (!a || a.target || a.hasAttribute('download')) return;
    const url = new URL(a.href);
    if (!this.resolve(url)) return;
    e.preventDefault();
    if (url.href === location.href && this.#layers.length === 0) {
      scrollTo({ top: 0, behavior: 'smooth' }); // pressing the place you are in goes to its top
      return;
    }
    this.go(url.href);
  }

  async #load(m: Match): Promise<Component> {
    const have = this.#loaded.get(m.name);
    if (have) return have;
    const mod = await again(m.def.load);
    this.#loaded.set(m.name, mod.default);
    return mod.default;
  }

  async #show(id: string, returning: boolean, same = false): Promise<void> {
    const run = ++this.#run;
    const m = this.resolve(new URL(location.href));
    if (!m) {
      this.go(this.base, { replace: true });
      return;
    }
    this.going = m.name;
    m.def.prefetch?.(m.params, m.query);
    let page: Component;
    try {
      page = this.#loaded.get(m.name) ?? (await this.#load(m));
    } catch (err) {
      if (run !== this.#run) return;
      this.problem = err; // a new version replaced the file, or the network went away
      this.going = null;
      this.ready = true;
      return;
    }
    if (run !== this.#run) return;
    const first = this.match === null;
    const before = document.activeElement;
    if (this.match) for (const fn of this.#leaving) fn(m);
    this.problem = null;
    this.#entry(id);
    this.entryId = id;
    this.match = m;
    this.page = page;
    this.title = m.def.title;
    this.going = null;
    this.ready = true;
    if (same) return;
    await tick();
    if (run !== this.#run) return;
    const { scroll, focus } = this.#entry(id);
    if (this.#top === 0 && (scroll === 0 || !returning)) {
      // It is at its top already. Moving the focus asks for the layout, which would hold up the first drawing of the page.
      const back = returning && !first;
      const key = back ? focus : undefined;
      afterFrame(() => {
        // The page may have taken the focus itself by now, or somebody pressed a key.
        const moved = document.activeElement !== before && document.activeElement?.closest('main');
        if (run === this.#run && (key !== undefined || !moved)) this.focusBack?.(key, back);
      });
      return;
    }
    this.#settle(id, returning);
  }

  #entry(id: string): Entry {
    let e = this.#entries.get(id);
    if (!e) {
      e = { id, scroll: 0, kept: {} };
      this.#entries.set(id, e);
      if (this.#entries.size > MAX_ENTRIES) {
        const oldest = this.#entries.keys().next().value;
        if (oldest !== undefined) this.#entries.delete(oldest);
      }
    }
    return e;
  }

  #capture(): void {
    if (!this.entryId || !this.match) return;
    const e = this.#entry(this.entryId);
    e.scroll = this.#top = scrollY;
    e.focus = this.focusKey?.() ?? e.focus;
    for (const [name, fn] of this.#savers) e.kept[name] = fn();
  }

  /** Set by the focus engine: how to name the focused element, and how to find it again. */
  focusKey: (() => string | undefined) | null = null;
  focusBack: ((key: string | undefined, returning: boolean) => void) | null = null;

  /** Puts the scroll and the focus back, waiting a moment for a page that is still filling. */
  #settle(id: string, returning: boolean): void {
    const e = this.#entry(id);
    const target = returning ? e.scroll : 0;
    scrollTo(0, target);
    this.focusBack?.(returning ? e.focus : undefined, returning);
    if (target === 0 || Math.abs(scrollY - target) < 2) return;
    const run = this.#run;
    let touched = false;
    const stop = () => (touched = true);
    addEventListener('wheel', stop, { once: true, passive: true });
    addEventListener('touchstart', stop, { once: true, passive: true });
    addEventListener('keydown', stop, { once: true });
    const watch = new ResizeObserver(() => {
      if (touched || run !== this.#run) return done();
      scrollTo(0, target);
      if (Math.abs(scrollY - target) < 2) {
        this.focusBack?.(e.focus, true);
        done();
      }
    });
    const late = setTimeout(() => done(), 1500);
    const done = () => {
      watch.disconnect();
      clearTimeout(late);
      removeEventListener('wheel', stop);
      removeEventListener('touchstart', stop);
      removeEventListener('keydown', stop);
    };
    watch.observe(document.body);
  }

  #storeEntries(): void {
    try {
      sessionStorage.setItem('tl:entries', JSON.stringify([...this.#entries.values()].slice(-20)));
    } catch (err) {
      console.warn('history places were not kept over a reload', err); // full or blocked storage
    }
  }

  #restoreEntries(): void {
    try {
      const raw = sessionStorage.getItem('tl:entries');
      for (const e of raw ? (JSON.parse(raw) as Entry[]) : []) this.#entries.set(e.id, e);
    } catch (err) {
      console.warn('history places could not be read back', err);
    }
  }
}
