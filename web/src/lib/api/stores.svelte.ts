import { SvelteMap } from 'svelte/reactivity';
import { clock } from '../clock.svelte';
import { look } from '../look.svelte';
import { api, ApiError } from './client';
import { clearCache, invalidate, resync } from './cache.svelte';
import { events } from './events.svelte';
import { onTheWay } from './leftover';
import { forgetAll, forgetOthers, persistFor, readNow, writeNow } from './persist';
import { data } from './resources';
import type * as T from './types';

// ---- notices ----

export interface NoticeItem {
  id: number;
  say: string;
  kind: 'info' | 'good' | 'warn';
  action?: { label: string; run: () => void } | undefined;
  /** Milliseconds on screen; 0 stays until it is closed. */
  stay: number;
  /** What it is said of, by the names the writes go by (turns.ts): a newer press on one of them takes it away. */
  about?: string[] | undefined;
}

/** What a server action does when its button is pressed. Set by the app, which knows how to play and navigate. */
let runAction: (a: T.Action) => void = () => undefined;
export function onAction(fn: (a: T.Action) => void): void {
  runAction = fn;
}

class Notices {
  items = $state.raw<NoticeItem[]>([]);
  #next = 1;
  #timers = new Map<number, ReturnType<typeof setTimeout>>();

  /** One plain sentence at the bottom of the screen. Returns its id. */
  say(say: string, opts: Partial<Omit<NoticeItem, 'id' | 'say'>> = {}): number {
    this.withdraw(opts.about, say);
    const id = this.#next++;
    const stay = opts.stay ?? (opts.action ? 8000 : 4500);
    this.items = [...this.items.slice(-2), { kind: 'info', ...opts, id, say, stay }];
    if (stay)
      this.#timers.set(
        id,
        setTimeout(() => this.close(id), stay),
      );
    return id;
  }
  /**
   * A failure, in the words it came with. An arrow, so that it can be handed to a promise as it is: as a method it lost what
   * it belongs to there, and the failure was never said.
   */
  fail = (err: unknown, action?: NoticeItem['action']): number => {
    if (!(err instanceof ApiError)) console.error(err);
    return this.say(err instanceof ApiError ? err.message : "That didn't work. Try again in a moment.", {
      kind: 'warn',
      action,
    });
  };
  /**
   * Something was pressed again, so what was said of an earlier press on it goes: it would stand beside the opposite, with
   * an Undo for what is no longer so. So does the same sentence, which would stand there twice.
   */
  withdraw(about: string[] = [], say?: string): void {
    for (const n of this.items)
      if (n.say === say || n.about?.some((a) => about.some((b) => a === b || a.startsWith(`${b}/`)))) this.close(n.id);
  }
  close(id: number): void {
    clearTimeout(this.#timers.get(id));
    this.#timers.delete(id);
    this.items = this.items.filter((n) => n.id !== id);
  }
  /** The person is reading or reaching for the button: wait. */
  hold(id: number): void {
    clearTimeout(this.#timers.get(id));
  }
  release(id: number): void {
    const n = this.items.find((x) => x.id === id);
    if (n?.stay)
      this.#timers.set(
        id,
        setTimeout(() => this.close(id), 2500),
      );
  }
}
export const notices = new Notices();

// ---- who, where and what the line is doing ----

/** Never said to be free without having been told so. */
const UNKNOWN: T.Line = { state: 'unknown', say: '' };

class House {
  line = $state.raw<T.Line>(UNKNOWN);
  /** Questions for this screen, oldest first. */
  prompts = $state.raw<T.Prompt[]>([]);

  /** Every screen and what it plays. Asked for by what shows it, and again when one of them changes. */
  get screens(): T.Screen[] {
    return data.screens().data ?? [];
  }
  set screens(list: T.Screen[]) {
    data.screens().put(list);
  }
  ask(p: T.Prompt): void {
    this.prompts = [...this.prompts.filter((x) => x.id !== p.id), p];
  }
  withdraw(id: string): void {
    this.prompts = this.prompts.filter((p) => p.id !== id);
  }
}
export const house = new House();

// ---- boot: the person, the screen, the preferences ----

export const DEFAULT_PREFS: T.Prefs = {
  theme: 'dark',
  density: 'auto',
  languages: ['en'],
  follow: 'read',
  subtitles: 'auto',
  subtitlesWhen: 'always',
  picture: 'best',
  sound: 'surround',
  subtitleSize: 100,
  subtitleBack: 'box',
  autoNext: true,
  skipBack: 10,
  skipAhead: 30,
  resumeLive: false,
  stillHours: 4,
  spoilers: false,
  clock24: false,
};

/** How long who has the line is worth showing to somebody who comes right back. */
const LINE_KEEPS = 60_000;

class Session {
  boot = $state.raw<T.Boot | undefined>(undefined);
  /** Why the first answer has not come. */
  problem = $state.raw<ApiError | undefined>(undefined);
  prefs = $state.raw<T.Prefs>(DEFAULT_PREFS);
  /** Lays what was chosen here, and is not on the server yet, over what an answer says. Set by acts.ts, which saves it. */
  chosen: (profile: string | undefined, prefs: T.Prefs) => T.Prefs = (_, prefs) => prefs;
  /** First run is not finished on this screen: the house exists, but languages, city and favorites are still being chosen. */
  settling = $state(readNow<boolean>('screen:settling')?.value ?? false);
  /** A newer version of the app is on the server. */
  outdated = $state(false);
  #build: string | undefined;

  state = $derived(this.boot?.state ?? 'waiting');
  profile = $derived(this.boot?.profile);
  kid = $derived(this.boot?.profile?.kind === 'kid');
  features = $derived(this.boot?.features);
  screen = $derived(this.boot?.screen);

  /**
   * What was true last time, before anything is drawn: the first drawing is then the whole page. Who has the line is a different
   * matter. From a moment ago it stands for one second at most, from longer ago it is not shown at all.
   */
  open(): void {
    persistFor(undefined);
    const had = readNow<T.Boot>('screen:boot');
    if (had?.value.state !== 'ready' || had.value.locks?.start) return;
    this.#take(had.value, false);
    if (had.value.line && Date.now() - had.at < LINE_KEEPS) {
      const was = (house.line = had.value.line);
      setTimeout(() => {
        if (house.line === was) house.line = UNKNOWN;
      }, 1000);
    }
  }

  #again: ReturnType<typeof setTimeout> | undefined;
  #wait = 2000;

  /**
   * Asks who and where we are. While nobody answers it keeps asking, slower and slower. `home`: the first screen is Home, and its
   * answer comes along.
   */
  refresh(home = false): Promise<void> {
    const asked = this.#ask(home);
    if (home && this.boot) data.home().expect(asked);
    return asked;
  }
  async #ask(home: boolean): Promise<void> {
    clearTimeout(this.#again);
    try {
      this.apply(await api.boot(home, !this.#build));
      this.problem = undefined;
      this.#wait = 2000;
    } catch (err) {
      if (!(err instanceof ApiError)) throw err;
      this.problem = err;
      house.line = { ...UNKNOWN, say: err.message };
      this.#again = setTimeout(() => void this.refresh(home), this.#wait);
      this.#wait = Math.min(this.#wait * 1.6, 30_000);
    }
  }

  /** Takes an answer from boot, sign-in, setup or choosing a profile. */
  apply(boot: T.Boot): void {
    if (this.#build === undefined) this.#build = boot.build;
    else if (boot.build !== this.#build) this.outdated = true;
    clock.set(boot.now);
    this.#take(boot, true);
  }

  #take(boot: T.Boot, live: boolean): void {
    if (live && !boot.screen) {
      if (this.boot?.screen) return void this.leave(); // somebody signed this screen out from another one
      void forgetAll();
    }
    const before = this.boot?.profile?.id;
    if (before !== boot.profile?.id) {
      if (this.boot) {
        clearCache();
        marks.clear();
        // Said to the one before, whose Undo would act on this one's lists. With nobody on before, it is nobody else's.
        if (before) notices.items = [];
      }
      // A child finds nothing that was looked for or shown before them, with the browser's own tools either. Loaded again,
      // the page has none of it in memory to write back.
      if (live && boot.screen && boot.profile?.kind === 'kid')
        void forgetAll().then(() => before && location.assign(document.baseURI));
      else if (live && boot.screen) void forgetOthers(boot.profile?.id);
    }
    persistFor(boot.profile?.id);
    const { home, ...rest } = boot;
    this.boot = rest;
    if (boot.prefs) {
      // What the page before this one had on the way counts over the answer, and is saved again once there is a server.
      const left = onTheWay(boot.profile?.id ?? '');
      const server = boot.prefs;
      this.prefs = this.chosen(boot.profile?.id, { ...server, ...left });
      look.follow(this.prefs);
      if (left && live)
        void import('./acts').then(
          (acts) => acts.setPrefs(left, server),
          (err: unknown) => console.warn('a choice on its way could not be saved again', err),
        );
    }
    if (!live) return;
    if (home) data.home().put(home); // before the line: they belong together
    house.line = boot.line ?? UNKNOWN;
    persistFor(undefined);
    writeNow('screen:boot', rest);
    persistFor(boot.profile?.id);
    if (boot.state === 'ready') events.start();
    else events.stop();
  }

  settle(on: boolean): void {
    this.settling = on;
    persistFor(undefined);
    writeNow('screen:settling', on);
    persistFor(this.boot?.profile?.id);
  }

  /** Out of the house. The page is loaded again, so nothing stays in memory either. */
  async leave(): Promise<void> {
    events.stop();
    clearCache();
    await forgetAll();
    location.assign(document.baseURI);
  }
}
export const session = new Session();

// ---- what a person marked, shown before the server has agreed ----
// What only pages that load later do to these, and to who is here, is in acts.ts.

/** Being told also when the app is closed: worth offering right after somebody asked to be told. */
export const offerClosed = (say?: string) =>
  void import('../push.svelte').then((m) => m.push.offer(say)).catch(() => undefined); // it is only an offer

export type Mark = 'fav' | 'listed' | 'seen' | 'followed' | 'reminded' | 'hidden' | 'taste';

/** What was said here, before the server agreed. `favs` rises with every star, for what draws many at once and cannot follow each. */
export class Said extends SvelteMap<string, boolean | string> {
  favs = $state(0);
  #count(key: string): void {
    if (key.startsWith('fav/')) this.favs++;
  }
  override set(key: string, on: boolean | string): this {
    if (super.get(key) !== on) this.#count(key);
    return super.set(key, on);
  }
  override delete(key: string): boolean {
    this.#count(key);
    return super.delete(key);
  }
  override clear(): void {
    this.favs++;
    super.clear();
  }
}

/** While presses are on their way: what the server has of what is shown, and those presses, oldest first. */
export interface Under {
  had: Map<string, boolean | string>;
  on: ((marks: Map<string, boolean | string>) => void)[];
}

export class Marks {
  /** What was said here. Read and written by this class and turns.ts. */
  readonly over = new Said();
  under: Under | undefined;
  /** Things taken away, until the server's next answer leaves them out. */
  readonly taken = new SvelteMap<string, true>();

  #is(mark: Mark, key: string, given: boolean | undefined): boolean {
    return (this.over.get(`${mark}/${key}`) as boolean | undefined) ?? given ?? false;
  }
  fav = (c: { key: string; fav?: boolean }) => this.#is('fav', c.key, c.fav);
  /** Changes with every star that is given or taken here. */
  get stars(): number {
    return this.over.favs;
  }
  listed = (c: { key: string; listed?: boolean }) => this.#is('listed', c.key, c.listed);
  /** The narrowest thing said here wins: an episode, else its season, else its show, else what the server said. */
  seen = (c: { key: string; seen?: boolean }): boolean => {
    for (let k = c.key; ; k = k.slice(0, k.lastIndexOf('/'))) {
      const said = this.over.get(`seen/${k}`) as boolean | undefined;
      if (said !== undefined) return said;
      if (!k.includes('/')) return c.seen ?? false;
    }
  };
  followed = (team: string, given = false) => this.#is('followed', team, given);
  /** Said here that it is not followed: nothing said is something else. */
  unfollowed = (team: string) => this.over.get(`followed/${team}`) === false;
  reminded = (key: string, given = false) => this.#is('reminded', key, given);
  hidden = (key: string) => this.#is('hidden', key, false);
  /** "more", "less" or nothing, about a film or a show. An episode speaks for its show. */
  taste = (c: { key: string; taste?: string }): string => {
    const k = `taste/${c.key.split('/')[0]}`;
    return this.gone(k) ? 'less' : ((this.over.get(k) as string | undefined) ?? c.taste ?? '');
  };
  gone = (id: string) => this.taken.has(id);
  removed = (key: string) => this.gone(`progress/${key}`);

  /**
   * Shows a change at once, sends it in its turn (turns.ts), and takes it back with a sentence if it did not stick: false. True
   * when the server has it and it is still what was pressed last: only then is there something to say about it, and something to
   * offer to undo. Nothing when something else was pressed meanwhile. `got` hears the server's answer. A show's "watched"
   * replaces what is said about its episodes.
   */
  async set(
    mark: Mark,
    key: string | string[],
    on: boolean | string,
    send: () => Promise<unknown>,
    stale: string[],
    got?: (answer: unknown) => void,
  ): Promise<boolean | undefined> {
    const about = [key].flat().map((k) => `${mark}/${k}`);
    const change = (m: Map<string, boolean | string>) => {
      for (const k of about) {
        if (mark === 'seen') for (const u of [...m.keys()]) if (u.startsWith(`${k}/`)) m.delete(u);
        m.set(k, on);
      }
    };
    const state = (this.under ??= { had: new Map(this.over), on: [] });
    state.on.push(change);
    change(this.over);
    try {
      return await (await import('./turns')).press(state, change, send, about, on, stale, got);
    } catch (err) {
      notices.fail(err); // what sends it could not be loaded
      return false;
    }
  }

  #mark(mark: 'fav' | 'listed', key: string, on: boolean, say: string | undefined): void {
    const fav = mark === 'fav';
    let press = '';
    const send = async () => {
      const add = fav ? api.setFavorite : api.setWatchlist;
      return (await (on ? add : fav ? api.unfavorite : api.unlist)(key)).undo;
    };
    const stale = STALE[fav ? 'favorites' : 'watchlist']!;
    void this.set(mark, key, on, send, stale, (id) => (press = id as string)).then(
      (ok) => void (ok && say && import('./turns').then((t) => t.said(say, mark, key, !on, press, stale))),
    );
  }
  setFavorite(key: string, on: boolean, name?: string): void {
    this.#mark('fav', key, on, name && (on ? `Added ${name} to Favorites.` : `Removed ${name} from Favorites.`));
  }
  setListed(key: string, on: boolean, name?: string): void {
    this.#mark(
      'listed',
      key,
      on,
      name && (on ? `Added ${name} to your watchlist.` : `Removed ${name} from your watchlist.`),
    );
  }
  setReminder(key: string, r: Parameters<typeof api.remind>[1] | null, name?: string): void {
    let press = '';
    const send = async () => (r ? (await api.remind(key, r)).undo : api.forgetReminder(key));
    const stale = STALE['reminders']!;
    void this.set('reminded', key, r !== null, send, stale, (id) => (press = id as string)).then((ok) => {
      if (!ok || !r) return;
      if (name)
        void import('./turns').then((t) => t.said(`Reminder set for ${name}.`, 'reminded', key, false, press, stale));
      offerClosed();
    });
  }

  /** Taken away on screen, not yet on the server (`remove` in turns.ts): it still can be undone. `send` tells the server now. */
  readonly unsent = new Map<
    string,
    { timer: ReturnType<typeof setTimeout>; send: (leaving: boolean) => Promise<void> }
  >();
  /** It stays after all: what was waiting to be taken away is not sent. */
  keep(id: string): void {
    notices.withdraw([id]);
    clearTimeout(this.unsent.get(id)?.timer);
    this.unsent.delete(id);
    this.taken.delete(id);
  }
  /** It is being watched again: it belongs in Continue watching whatever was done before. */
  resumed(key: string): void {
    const id = `progress/${key}`;
    for (const k of [...this.taken.keys()]) {
      if (k !== id && !k.startsWith(`${id}/`)) continue; // a show stands for its episodes
      this.keep(k);
    }
  }
  /** The page or the person is going away: nothing may be left unsaid. Settles when the server has heard it all. */
  async flush(): Promise<void> {
    await Promise.all([...this.unsent.values()].map((u) => u.send(true)));
  }

  /**
   * Someone changed this on another screen: believe the server again. `all`: nobody can say what changed meanwhile. A
   * press that is still on its way stays on screen until it is answered.
   */
  forget(what: string, key?: string): void {
    const mark = (
      {
        favorites: 'fav',
        watchlist: 'listed',
        progress: 'seen',
        seen: 'seen',
        follows: 'followed',
        reminders: 'reminded',
        hidden: 'hidden',
        taste: 'taste',
      } as const
    )[what as 'seen'] as Mark | undefined;
    const gone = `${what}/${key}`;
    if ((what === 'progress' || what === 'taste') && key && !this.unsent.has(gone)) this.taken.delete(gone);
    const all = what === 'all';
    if (all) for (const k of this.taken.keys()) if (!this.unsent.has(k)) this.taken.delete(k);
    if (!mark && !all) return;
    // The thing, what is in it and what it is in: what was said of a show speaks of its episodes too.
    const of = all ? '' : key ? `${mark}/${key}/` : `${mark}/`;
    for (const m of [this.over, this.under?.had])
      for (const k of [...(m?.keys() ?? [])]) if (`${k}/`.startsWith(of) || of.startsWith(`${k}/`)) m!.delete(k);
    for (const change of this.under?.on ?? []) change(this.over);
  }

  clear(): void {
    this.under = undefined;
    this.over.clear();
    this.taken.clear();
  }
}
export const marks = new Marks();

// ---- wiring: events from the server into the stores ----

/**
 * What is old after a change of each kind. An empty one is about this screen or person, which the start answer tells; a word that is
 * not here is about nearly everything: channels, locks, people.
 */
export const STALE: Record<string, string[]> = {
  favorites: ['library', 'home', 'scopes', 'guide', 'history', 'search', 'channel', 'program'],
  progress: ['library', 'home', 'title', 'history', 'recordings', 'browse', 'shelves', 'search'],
  seen: ['library', 'home', 'title', 'history', 'recordings', 'browse', 'shelves', 'search'],
  watchlist: ['library', 'home', 'title', 'shelves', 'browse', 'search', 'history', 'program'],
  follows: ['library', 'home', 'events'],
  reminders: ['library', 'events', 'program', 'reminders'],
  hidden: ['library', 'home', 'guide', 'scopes'],
  recordings: ['recordings', 'series', 'library', 'home', 'program', 'events'],
  lists: ['lists', 'scopes', 'library'],
  history: ['history', 'library', 'home'],
  taste: ['taste', 'home', 'shelves', 'title', 'browse', 'library', 'search', 'history'],
  prefs: [],
  screens: ['screens'],
  guides: ['guides'],
  config: [],
};

export function wire(): () => void {
  const off = [
    events.on('hello', (h) => {
      clock.set(h.now);
    }),
    events.on('back', () => {
      marks.forget('all');
      void session.refresh();
      resync();
    }),
    events.on('refused', () => void session.refresh()), // signed out from another screen, or the server is starting
    events.on('line', (l) => (house.line = l)),
    events.on('screens', (s) => (house.screens = s)),
    events.on('prompt', (p) => house.ask(p)),
    events.on('unprompt', (g) => house.withdraw(g.id)),
    events.on('notice', (n) => {
      const a = n.action;
      notices.say(n.say, {
        kind: n.kind === 'good' || n.kind === 'warn' ? n.kind : 'info',
        action: a && { label: a.label, run: () => runAction(a) },
      });
    }),
    events.on('catalog', (c) => {
      const was = session.boot?.catalog.updated;
      if (session.boot) session.boot = { ...session.boot, catalog: c };
      if (c.state === 'ready' && c.updated !== was) resync(); // a new reading of the lists
    }),
    events.on('title', (t) => invalidate(`title/${t.key}`)),
    events.on('changed', (c) => {
      marks.forget(c.what, c.key);
      const old = STALE[c.what];
      if (!old?.length) void session.refresh();
      if (old) invalidate(...old);
      else resync();
    }),
  ];
  const leaving = () => marks.flush();
  addEventListener('pagehide', leaving);
  return () => {
    off.forEach((fn) => fn());
    removeEventListener('pagehide', leaving);
  };
}
