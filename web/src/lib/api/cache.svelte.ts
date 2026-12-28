import { untrack } from 'svelte';
import { createSubscriber } from 'svelte/reactivity';
import { aborted, ApiError, type CallOptions } from './client';
import { readLater, readNow, writeLater, writeNow } from './persist';

/**
 * Answers that show at once and refresh behind.
 *
 * `resource(key, load)` returns the one object for that key. Reading `.data` in a component shows the last answer, kept
 * in memory or on this screen, and asks the server when that answer is older than `fresh`. An answer that is on screen is
 * asked for again when something says it changed (`invalidate`); one that is not waits until it is looked at.
 */
export interface ResourceOptions {
  /** `now` survives a restart and shows before the first paint; `later` survives and shows a moment after. */
  keep?: 'now' | 'later' | false;
  /** Milliseconds an answer counts as current. */
  fresh?: number;
}

const FRESH = 30_000;
/** A failure is not asked about again for this long, unless someone presses Try again. */
const REST = 4000;
const LIMIT = 300;

export class Resource<T> {
  readonly key: string;
  #data = $state.raw<T | undefined>(undefined);
  #error = $state.raw<ApiError | undefined>(undefined);
  #busy = $state(false);
  #load: (o: CallOptions) => Promise<T>;
  #opts: ResourceOptions;
  /** When the server last said it; 0 when it has not, or something has changed since. */
  #at = $state.raw(0);
  #failedAt = 0;
  #run: { stop: AbortController; done: Promise<T | undefined> } | undefined;
  #hydrated = false;
  #watched = false;
  #subscribe: () => void;
  /** Who waits for the next answer that lands. */
  #next: (() => void)[] = [];

  constructor(key: string, load: (o: CallOptions) => Promise<T>, opts: ResourceOptions) {
    this.key = key;
    this.#load = load;
    this.#opts = opts;
    if (opts.keep === 'now') {
      const had = readNow<T>(key);
      if (had) this.#data = had.value;
      this.#hydrated = true;
    }
    this.#subscribe = createSubscriber(() => {
      this.#watched = true;
      queueMicrotask(() => void this.warm());
      return () => {
        this.#watched = false;
      };
    });
  }

  /** The last answer, or undefined when there has never been one. */
  get data(): T | undefined {
    this.#subscribe();
    return this.#data;
  }
  /** Why the last try failed. An answer from before may still be in `data`. */
  get error(): ApiError | undefined {
    this.#subscribe();
    return this.#error;
  }
  get busy(): boolean {
    return this.#busy;
  }
  /**
   * `data` is what the server says now, not what this device kept from before or what a change has made old. Only such an
   * answer may say that there is nothing: see `nothing`.
   */
  get confirmed(): boolean {
    this.#subscribe();
    return this.#at > 0;
  }
  /** Nothing to show yet: draw a skeleton. */
  get waiting(): boolean {
    this.#subscribe();
    return this.#data === undefined && this.#error === undefined;
  }
  get watched(): boolean {
    return this.#watched;
  }

  /** The answer without subscribing, for code outside components. */
  peek(): T | undefined {
    return this.#data;
  }

  /** Makes sure there is a current answer. Cheap to call again and again. */
  async warm(): Promise<T | undefined> {
    // Asked from an effect, the age is not something to run it again for.
    const at = untrack(() => this.#at);
    if (Date.now() - at < (this.#opts.fresh ?? FRESH) || Date.now() - this.#failedAt < REST) return this.#data;
    return this.refresh();
  }

  /** Asks again now. Callers during a request share it. */
  refresh(): Promise<T | undefined> {
    if (this.#run) return this.#run.done;
    const stop = new AbortController();
    const run = { stop, done: this.#ask(stop) };
    this.#run = run;
    void run.done.finally(() => {
      if (this.#run === run) this.#run = undefined;
    });
    return run.done;
  }

  /** The answer came along with another one. */
  put(value: T): void {
    this.#at = Date.now();
    this.#data = reuse(this.#data, value);
    this.#error = undefined;
    if (this.#opts.keep === 'now') writeNow(this.key, value);
    else if (this.#opts.keep === 'later') void writeLater(this.key, value);
    for (const landed of this.#next.splice(0)) landed();
  }

  /** `other` is about to bring this answer and will `put` it here: nobody asks twice. When it did not, somebody who looks still gets one. */
  expect(other: Promise<unknown>): void {
    if (this.#run) return;
    const stop = new AbortController();
    const from = untrack(() => this.#at);
    const then = () => (stop.signal.aborted || this.#at !== from || !this.#watched ? this.#data : this.#ask(stop));
    const run = { stop, done: other.then(then, then) };
    this.#run = run;
    void run.done.finally(() => {
      if (this.#run === run) this.#run = undefined;
    });
  }

  async #ask(stop: AbortController): Promise<T | undefined> {
    this.#busy = true;
    if (!this.#hydrated) {
      this.#hydrated = true;
      if (this.#opts.keep === 'later') {
        void readLater<T>(this.key).then((had) => {
          if (had && this.#data === undefined) this.#data = had.value;
        });
      }
    }
    try {
      const value = await this.#load({ signal: stop.signal });
      if (stop.signal.aborted) return this.#data;
      this.put(value);
      return value;
    } catch (err) {
      if (aborted(err)) return this.#data;
      this.#failedAt = Date.now();
      this.#error = err instanceof ApiError ? err : new ApiError(0, 'unexpected', "This couldn't be loaded.");
      if (!(err instanceof ApiError)) console.error(err);
      return this.#data;
    } finally {
      this.#busy = false;
    }
  }

  /** Changes the answer in place, before the server has agreed. */
  patch(fn: (value: T) => T): void {
    if (this.#data !== undefined) this.#data = fn(this.#data);
  }

  /**
   * Marks the answer as old; asks again at once when it is on screen. That one is answered once it has been read
   * again, however many tries that takes.
   */
  expire(): Promise<void> | void {
    this.#at = 0;
    if (this.#run) {
      // What is on its way was asked before the change, also when nobody looks at it yet: it would pass for new when they do.
      this.#run.stop.abort();
      this.#run = undefined;
    }
    if (!this.#watched) return;
    const read = new Promise<void>((landed) => this.#next.push(landed));
    void this.refresh();
    return read;
  }

  drop(): void {
    this.#run?.stop.abort();
    this.#run = undefined;
    this.#at = 0;
    this.#data = undefined;
    this.#error = undefined;
  }
}

/**
 * What a page with nothing on it may say. `none`: the server has answered and there is nothing. `failed`: it cannot be
 * asked. Until either, `waiting`, drawn as a page on its way: an answer kept from before is no proof that there is still
 * nothing.
 */
export function nothing(r: { confirmed: boolean; error: ApiError | undefined }): 'none' | 'failed' | 'waiting' {
  return r.confirmed ? 'none' : r.error ? 'failed' : 'waiting';
}

/**
 * A new answer made of the parts of the last one wherever they say the same. Most new answers change a card or two: with the rest being
 * the very same objects, only those are drawn again.
 */
export function reuse<T>(old: unknown, next: T): T {
  if (old === next || typeof old !== 'object' || typeof next !== 'object' || !old || !next) return next;
  if (Array.isArray(next)) {
    if (!Array.isArray(old)) return next;
    let same = old.length === next.length;
    let byKey: Map<string, unknown> | undefined;
    const out = next.map((item: unknown, i) => {
      let had: unknown = old[i];
      const key = nameOf(item);
      if (key !== undefined && key !== nameOf(had)) {
        // Something was put in or taken out before it.
        byKey ??= new Map(old.map((o: unknown) => [nameOf(o) ?? '', o]));
        had = byKey.get(key);
      }
      const it = reuse(had, item);
      if (it !== old[i]) same = false;
      return it;
    });
    return (same ? old : out) as T;
  }
  if (Array.isArray(old)) return next;
  const a = old as Record<string, unknown>;
  const b = next as Record<string, unknown>;
  const keys = Object.keys(b);
  let same = keys.length === Object.keys(a).length;
  for (const k of keys) {
    b[k] = reuse(a[k], b[k]);
    if (b[k] !== a[k] || !(k in a)) same = false;
  }
  return (same ? old : next) as T;
}
/** What an item of a list is called, when it has a name of its own. */
function nameOf(item: unknown): string | undefined {
  const it = item as { key?: unknown; id?: unknown } | null | undefined;
  const name = typeof it === 'object' ? (it?.key ?? it?.id) : undefined;
  return typeof name === 'string' ? name : undefined;
}

const all = new Map<string, Resource<unknown>>();

export function resource<T>(
  key: string,
  load: (o: CallOptions) => Promise<T>,
  opts: ResourceOptions = {},
): Resource<T> {
  let r = all.get(key) as Resource<T>;
  if (r) {
    all.delete(key); // back to the young end
  } else {
    // In a root of its own: Svelte does not follow state in the same effect or derived that created it, so an answer first
    // asked for right where it is read would never arrive there.
    $effect.root(() => {
      r = new Resource(key, load, opts);
    })();
    if (all.size >= LIMIT) {
      for (const [k, old] of all) {
        if (old.watched) continue;
        old.drop();
        all.delete(k);
        break;
      }
    }
  }
  all.set(key, r as Resource<unknown>);
  return r;
}

/**
 * Things built from answers that should outlive the page that made them, such as the pages of a long wall: coming back finds
 * them as they were. Kept for a few keys and a few minutes, and gone when `invalidate` names the key.
 */
const built = new Map<string, { value: unknown; at: number }>();
export function keepBuilt<V>(key: string, make: () => V, minutes = 10): V {
  const had = built.get(key);
  built.delete(key);
  const value = had && Date.now() - had.at < minutes * 60_000 ? (had.value as V) : make();
  built.set(key, { value, at: had?.value === value ? had.at : Date.now() });
  if (built.size > 8) built.delete(built.keys().next().value!);
  return value;
}

/**
 * Answers too long for one resource, such as the guide, keep themselves. They hear here that they are old (`old`), and that
 * nothing may stay because another person took the screen (`gone`).
 */
interface Keeper {
  name: string;
  old: () => void;
  gone: (only?: Which) => void;
}
/** Which answers go: those it says yes to. `watched`: somebody has it on screen. */
export type Which = (answer: { key: string; watched: boolean; peek(): unknown }) => boolean;
const keepers = new Set<Keeper>();
export function keepsItself(name: string, old: () => void, gone: Keeper['gone']): () => void {
  const k = { name, old, gone };
  keepers.add(k);
  return () => keepers.delete(k);
}

const named = (key: string, prefixes: string[]) =>
  prefixes.some((p) => key === p || key.startsWith(`${p}/`) || key.startsWith(`${p}?`));

/**
 * Everything whose key starts with one of these is old now. Answers once what is on screen of them has been read again:
 * what was laid over it here gives way then.
 */
export function invalidate(...prefixes: string[]): Promise<unknown> {
  for (const k of [...built.keys()]) if (named(k, prefixes)) built.delete(k);
  const read: (Promise<void> | void)[] = [];
  for (const [k, r] of all) if (named(k, prefixes)) read.push(r.expire());
  for (const k of keepers) if (named(k.name, prefixes)) k.old();
  return Promise.all(read);
}

/** Every answer is old: after a lost connection, or a change that is in nearly all of them. */
export function resync(): void {
  built.clear();
  for (const r of all.values()) r.expire();
  for (const k of keepers) k.old();
}

/**
 * Another person, or nobody: nothing carries over. What is on screen asks again, as whoever is here now. `only`: less than
 * everything goes, when a lock shuts.
 */
export function clearCache(only?: Which): void {
  built.clear();
  for (const k of keepers) k.gone(only);
  for (const [k, r] of all) {
    if (only && !only(r)) continue;
    r.drop();
    if (r.watched) void r.warm();
    else all.delete(k);
  }
}
