import { SvelteMap } from 'svelte/reactivity';
import { api, ApiError } from '../api/client';
import type { Program } from '../api/model';
import type { Card, GuideChannel } from '../api/types';
import { clock } from '../clock.svelte';

/** A channel in the list over the picture, with what it shows in the next hours. */
export interface Listed {
  channel: GuideChannel;
  programs: readonly Program[];
}
const PAGE = 100;
const HOURS = 3;
/** Nobody surfs further than this without the filter. */
const REACH = 10;

/** What a channel shows at a moment, and what comes after it. */
export function onAt(l: Listed, t: number): { on: Program | undefined; next: Program | undefined } {
  const i = l.programs.findIndex((p) => p.e > t);
  const p = l.programs[i];
  return p && p.s <= t ? { on: p, next: l.programs[i + 1] } : { on: undefined, next: p };
}

export function cardOf(l: Listed, t: number): Card {
  const { on, next } = onAt(l, t);
  const c = l.channel;
  return {
    key: c.key,
    kind: 'channel',
    title: c.name,
    number: c.number,
    hue: c.hue,
    ...(c.logo ? { logo: c.logo } : {}),
    ...(c.plate ? { plate: c.plate } : {}),
    ...(c.fav ? { fav: true } : {}),
    ...(on ? { on: { title: on.t, start: on.s, stop: on.e, ...(next ? { next: next.t } : {}) } } : {}),
    play: { key: c.key },
  };
}

/**
 * The channels up and down move through, and the list that slides over the picture: one scope of the guide, fetched in pages as it
 * is needed. The two share it, so surfing goes on in the list somebody chose from.
 */
export class Lineup {
  scope = $state('');
  q = $state('');
  /** -1 until the first page is here. */
  total = $state(-1);
  problem = $state.raw<ApiError | undefined>(undefined);
  #pages = new SvelteMap<number, Listed[]>();
  #asked = new Map<number, Promise<void>>();
  #run = 0;
  #stop = new AbortController();
  #since = 0;

  /** Shows another scope, or the same one with a filter. Nothing happens when it is already that and still fresh. */
  open(scope: string, q = ''): void {
    const fresh = Date.now() - this.#since < 45 * 60_000;
    if (scope === this.scope && q === this.q && fresh && !this.problem) return;
    this.#stop.abort();
    this.#stop = new AbortController();
    this.#run++;
    this.#since = Date.now();
    this.scope = scope;
    this.q = q;
    this.total = -1;
    this.problem = undefined;
    this.#pages.clear();
    this.#asked.clear();
    void this.#load(0);
  }
  /** Something about the channels changed: favorites, a new guide. */
  refresh(): void {
    this.#since = 0;
    if (this.scope) this.open(this.scope, this.q);
  }

  get = (i: number): Listed | undefined => this.#pages.get(Math.floor(i / PAGE))?.[i % PAGE];
  need = (first: number, last: number): void => {
    for (let p = Math.floor(first / PAGE); p <= Math.floor(Math.max(first, last - 1) / PAGE); p++) void this.#load(p);
  };

  #load(p: number): Promise<void> {
    if (this.#pages.has(p)) return Promise.resolve();
    const had = this.#asked.get(p);
    if (had) return had;
    const run = this.#run;
    const asked = (async () => {
      try {
        const from = Math.floor(clock.now() / 1800) * 1800;
        const w = await api.guide(
          { scope: this.scope, offset: p * PAGE, limit: PAGE, from, hours: HOURS, ...(this.q ? { q: this.q } : {}) },
          { signal: this.#stop.signal },
        );
        if (run !== this.#run) return;
        this.#pages.set(
          p,
          w.channels.map((channel, i) => ({ channel, programs: w.rows[i] ?? [] })),
        );
        this.total = w.total;
        this.problem = undefined;
      } catch (err) {
        if (run !== this.#run) return;
        this.#asked.delete(p); // asked for again when it is next in sight
        if (!(err instanceof ApiError)) throw err;
        this.problem = err;
      }
    })();
    this.#asked.set(p, asked);
    return asked;
  }

  /** Where a channel is; -1 when it is not in here, or too far down to look for. */
  async find(key: string): Promise<number> {
    const run = this.#run;
    for (let p = 0; p < REACH; p++) {
      const at = this.#at(key);
      if (at >= 0) return at;
      if (p > 0 && p * PAGE >= this.total) break;
      await this.#load(p);
      if (run !== this.#run || this.problem) return -1;
    }
    return this.#at(key);
  }
  #at(key: string): number {
    for (const [p, rows] of this.#pages) {
      const i = rows.findIndex((r) => r.channel.key === key);
      if (i >= 0) return p * PAGE + i;
    }
    return -1;
  }

  /** The channel so many steps away, around the ends. Undefined when it is not here yet. */
  near(key: string, by: number): Card | undefined {
    const at = this.#at(key);
    if (at < 0 || this.total < 2) return undefined;
    const to = (((at + by) % this.total) + this.total) % this.total;
    const l = this.get(to);
    this.need(Math.max(0, to - 5), Math.min(this.total, to + 6));
    return l && cardOf(l, clock.now());
  }
}
