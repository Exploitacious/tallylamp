import { untrack } from 'svelte';
import { SvelteMap, SvelteSet } from 'svelte/reactivity';
import { aborted, api, ApiError, type BrowseQuery, type CallOptions, type Shelf } from './client';
import { data } from './resources';
import { keepBuilt, keepsItself, type Resource } from './cache.svelte';
import type { Browse, Card } from './types';

type Load<T> = (offset: number, limit: number, o: CallOptions) => Promise<{ total: number; items: T[] }>;

/**
 * A very long list that arrives in pages, for `VirtualGrid` and `VirtualRows`:
 *
 *   const pages = new Pages<Card>(async (offset, limit, o) => ...);
 *   <VirtualGrid total={pages.total} get={pages.get} onrange={pages.need} ... />
 *
 * Only pages that are asked for are fetched, pages scrolled past before they were sent are dropped, and a page that failed is
 * asked for again the next time it is in sight. No resource holds them, so whoever shows them has it `hear` when they are old.
 */
export class Pages<T> {
  total = $state(0);
  problem = $state.raw<ApiError | undefined>(undefined);
  #pages = new SvelteMap<number, T[]>();
  #asked = new Map<number, AbortController>();
  #want = new Set<number>();
  /** Here, but from before a change. */
  #old = new SvelteSet<number>();
  #load: Load<T>;
  readonly size: number;

  constructor(load: Load<T>, size = 60) {
    this.#load = load;
    this.size = size;
  }
  /** How many there are has been heard: until then a total of 0 says nothing. */
  get known(): boolean {
    return this.#pages.size > 0;
  }
  /** What was asked for last is from before a change, and not read again yet. */
  get behind(): boolean {
    return [...this.#want].some((p) => this.#old.has(p));
  }
  /** Puts a page in that came another way: the first one, from the cache. */
  put(offset: number, total: number, items: T[]): void {
    this.total = total;
    this.#pages.set(Math.floor(offset / this.size), items);
    this.#old.delete(Math.floor(offset / this.size));
  }

  get = (i: number): T | undefined => this.#pages.get(Math.floor(i / this.size))?.[i % this.size];

  need = (first: number, last: number): void => {
    this.#want.clear();
    for (let p = Math.floor(first / this.size); p <= Math.floor(Math.max(first, last - 1) / this.size); p++)
      this.#want.add(p);
    for (const [p, stop] of this.#asked) if (!this.#want.has(p)) stop.abort();
    this.#ask();
  };

  #ask(): void {
    for (const p of this.#want)
      if ((!this.#pages.has(p) || this.#old.has(p)) && !this.#asked.has(p)) void this.#fetch(p);
  }

  /** What is here is old: it stays in sight until the new answer is, so that nobody loses their place or the focus. */
  renew(): void {
    for (const s of this.#asked.values()) s.abort(); // asked before the change
    this.#asked.clear();
    for (const p of this.#pages.keys()) this.#old.add(p);
    this.#ask();
  }

  /** Renews when `name` is invalidated, or everything is. Returns how to stop. */
  hear(name: string): () => void {
    return keepsItself(
      name,
      () => this.renew(),
      (only) => only || this.stop(), // no channel is in a wall of titles
    );
  }

  async #fetch(p: number): Promise<void> {
    const stop = new AbortController();
    this.#asked.set(p, stop);
    try {
      const { total, items } = await this.#load(p * this.size, this.size, { signal: stop.signal });
      if (stop.signal.aborted) return;
      this.#pages.set(p, items);
      this.#old.delete(p);
      this.total = total;
      this.problem = undefined;
    } catch (err) {
      if (aborted(err)) return;
      if (!(err instanceof ApiError)) throw err;
      this.problem = err;
    } finally {
      // Not the one that was asked for in its place.
      if (this.#asked.get(p) === stop) this.#asked.delete(p);
    }
  }

  retry(): void {
    this.problem = undefined;
    this.#ask();
  }

  stop(): void {
    for (const s of this.#asked.values()) s.abort();
  }
}

/**
 * The wall of movies or shows for a filter. Call it while a component is being created. The first page comes from the
 * cache at once and is asked for again behind; `first` carries the genres, decades and languages to filter by.
 */
export function wall(shelf: Shelf, query: BrowseQuery): { pages: Pages<Card>; first: Resource<Browse> } {
  const pages = keepBuilt(
    `browse/${shelf}/wall${JSON.stringify(query)}`,
    () =>
      new Pages<Card>(async (offset, limit, o) => {
        const b = await api.browse(shelf, { ...query, offset, limit }, o);
        return { total: b.total, items: b.cards };
      }),
  );
  const first = data.browse(shelf, { ...query, limit: pages.size });
  const had = first.peek();
  if (had && !pages.total) pages.put(0, had.total, had.cards);
  $effect(() => {
    const b = first.data;
    if (b) untrack(() => pages.put(0, b.total, b.cards));
  });
  $effect(() => () => pages.stop());
  $effect(() => pages.hear(`browse/${shelf}/wall`));
  return { pages, first };
}
