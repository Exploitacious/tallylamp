import { aborted, api, ApiError } from '../api/client';
import { keepsItself, reuse } from '../api/cache.svelte';
import { readNow, writeNow } from '../api/persist';
import type { GuideChannel, GuideWindow } from '../api/types';
import type { Program } from '../api/model';
import { clock } from '../clock.svelte';
import { cellsOf, extent, homeAt, HOUR, merge, runs, type Cell, type Extent } from './axis';

/**
 * The guide of one scope, in pieces of 30 channels by 4 hours. It holds what has arrived, asks for what can be seen, then for one
 * screen further in the direction people are going, and calls back questions nobody waits for anymore.
 *
 * Nothing that has arrived is taken away to ask again: old pieces stay on screen until their successors are here.
 */
export const ROWS = 30;
export const BLOCK = 4 * HOUR;
/** Hours in one question, so that the first screen is one. */
const MOST = 4;
const AT_ONCE = 3;
/** Row pieces kept, about 1,500 channels. */
const KEEP = 50;
const REST = 4000;

export interface Row {
  channel: GuideChannel;
  programs: Program[];
  have: Set<number>;
  /** Rises when anything about the row changed. */
  stamp: number;
}
export interface View {
  /** Rows and moments in sight; ends are one past the last. */
  row0: number;
  row1: number;
  t0: number;
  t1: number;
  /** Where people are going: -1, 0 or 1. */
  dx: number;
  dy: number;
  /** Faster than anybody reads: wait until it slows down. */
  rushing?: boolean;
}
interface Ask {
  rows: number;
  at: number;
  n: number;
  stop: AbortController;
}
const piece = (rows: number, time: number) => `${rows}/${time}`;

export class GuideSource {
  readonly scope: string;
  readonly q: string;
  total = $state(0);
  /** Rises with every arrival. */
  change = $state(0);
  /** The first answer is here. */
  ready = $state(false);
  /** The server has said what is here now, not what the last visit left or a change has made old: only then is nothing nothing. */
  confirmed = $state(false);
  problem = $state.raw<ApiError | undefined>(undefined);
  extent: Extent = $state.raw(extent(clock.now()));

  #rows = new Map<number, Row>();
  #have = new Set<string>();
  #old = new Set<string>();
  #asked = new Map<string, Ask>();
  #version: number | undefined;
  #view: View | undefined;
  #seen = '';
  #later: ReturnType<typeof setTimeout> | undefined;
  #failedAt = -Infinity;
  #cells = new WeakMap<Row, { stamp: number; list: Cell[] }>();

  constructor(scope: string, q = '') {
    this.scope = scope;
    this.q = q;
    if (q) return;
    // What the last visit began with: on screen at once, asked for again behind.
    const had = readNow<GuideWindow>('guide:first')?.value;
    if (had && had.scope === scope && had.to > clock.now()) {
      this.#take(had);
      this.expire();
    }
  }

  row = (i: number): Row | undefined => this.#rows.get(i);
  /** The channels that have arrived. */
  get channels(): GuideChannel[] {
    return [...this.#rows.values()].map((r) => r.channel);
  }

  /** The boxes of a row, as far as it is known. */
  cells(row: Row): Cell[] {
    const had = this.#cells.get(row);
    if (had?.stamp === row.stamp) return had.list;
    const { from, to } = this.extent;
    let list: Cell[];
    if (row.programs.length === 0) list = row.have.size ? [{ s: from, e: to, bare: true }] : [];
    else {
      list = [];
      for (const r of runs([...row.have], Infinity)) {
        const a = Math.max(from, r.at * BLOCK);
        const b = Math.min(to, (r.at + r.n) * BLOCK);
        if (b > a)
          list.push(
            ...cellsOf(
              row.programs.filter((p) => p.e > a && p.s < b && p.s >= (list[list.length - 1]?.e ?? -Infinity)),
              Math.max(a, list[list.length - 1]?.e ?? a),
              b,
            ),
          );
      }
    }
    this.#cells.set(row, { stamp: row.stamp, list });
    return list;
  }

  /** Where a channel is, among the rows that have arrived. */
  indexOf(key: string): number {
    for (const [i, r] of this.#rows) if (r.channel.key === key) return i;
    return -1;
  }

  // ---- asking ----

  /** Says what is on screen. Cheap to call on every frame. */
  look(v: View): void {
    this.#view = v;
    const seen = [
      Math.floor(v.row0 / ROWS),
      Math.floor((v.row1 - 1) / ROWS),
      Math.floor((v.row0 - (v.row1 - v.row0)) / ROWS),
      Math.floor((v.row1 + (v.row1 - v.row0)) / ROWS),
      Math.floor(v.t0 / BLOCK),
      Math.floor((v.t1 - 1) / BLOCK),
      Math.floor((v.t0 - (v.t1 - v.t0)) / BLOCK),
      Math.floor((v.t1 + (v.t1 - v.t0)) / BLOCK),
      v.dx,
      v.dy,
    ].join();
    if (seen === this.#seen) return;
    if (v.rushing) {
      clearTimeout(this.#later);
      this.#later = setTimeout(() => this.#plan(), 70);
      return;
    }
    this.#seen = seen;
    this.#plan();
  }

  /** The pieces wanted now, the most wanted first. */
  #wanted(v: View): Map<string, { rows: number; time: number; first: number }> {
    const out = new Map<string, { rows: number; time: number; first: number }>();
    const tall = v.row1 - v.row0;
    const wide = v.t1 - v.t0;
    // An empty list that is only remembered is asked about again, or it would stay empty for good.
    const top = !this.ready ? Infinity : this.confirmed ? this.total : Math.max(this.total, 1);
    const add = (r0: number, r1: number, t0: number, t1: number, first: number) => {
      const lastRow = Math.min(top, r1) - 1;
      for (let r = Math.floor(Math.max(0, r0) / ROWS); r <= Math.floor(lastRow / ROWS); r++)
        for (
          let t = Math.floor(Math.max(this.extent.from, t0) / BLOCK);
          t <= Math.floor((Math.min(this.extent.to, t1) - 1) / BLOCK);
          t++
        ) {
          const k = piece(r, t);
          if (!out.has(k)) out.set(k, { rows: r, time: t, first });
        }
    };
    add(v.row0, v.row1, v.t0, v.t1, 0);
    if (!this.ready) return out; // one question first: it says how many there are
    if (v.dy > 0) add(v.row1, v.row1 + tall, v.t0, v.t1, 1);
    if (v.dy < 0) add(v.row0 - tall, v.row0, v.t0, v.t1, 1);
    if (v.dx > 0) add(v.row0, v.row1, v.t1, v.t1 + wide, 1);
    if (v.dx < 0) add(v.row0, v.row1, v.t0 - wide, v.t0, 1);
    add(v.row0 - tall, v.row1 + tall, v.t0, v.t1, 2);
    add(v.row0, v.row1, v.t0 - wide / 2, v.t1 + wide, 2);
    return out;
  }

  #plan(): void {
    clearTimeout(this.#later);
    const v = this.#view;
    if (!v) return;
    const wanted = this.#wanted(v);
    for (const [id, a] of this.#asked) {
      let used = false;
      for (let t = a.at; t < a.at + a.n; t++) if (wanted.has(piece(a.rows, t))) used = true;
      if (!used) {
        a.stop.abort();
        this.#asked.delete(id);
      }
    }
    const rest = this.#failedAt + REST - performance.now();
    if (rest > 0) {
      this.#later = setTimeout(() => this.#plan(), rest + 20);
      return;
    }
    const coming = new Set<string>();
    for (const a of this.#asked.values()) for (let t = a.at; t < a.at + a.n; t++) coming.add(piece(a.rows, t));
    const need = new Map<string, { rows: number; first: number; times: number[] }>();
    for (const [k, w] of wanted) {
      if ((this.#have.has(k) && !this.#old.has(k)) || coming.has(k)) continue;
      const id = `${w.first}:${w.rows}`;
      const n = need.get(id);
      if (n) n.times.push(w.time);
      else need.set(id, { rows: w.rows, first: w.first, times: [w.time] });
    }
    const asks = [...need.values()]
      .sort((a, b) => a.first - b.first || a.rows - b.rows)
      .flatMap((n) => runs(n.times, MOST).map((r) => ({ rows: n.rows, ...r })));
    for (const a of asks.slice(0, Math.max(0, AT_ONCE - this.#asked.size))) void this.#ask(a);
  }

  async #ask(a: { rows: number; at: number; n: number }): Promise<void> {
    const id = `${a.rows}/${a.at}+${a.n}`;
    const stop = new AbortController();
    this.#asked.set(id, { ...a, stop });
    try {
      const w = await api.guide(
        {
          scope: this.scope,
          offset: a.rows * ROWS,
          limit: ROWS,
          from: a.at * BLOCK,
          hours: (a.n * BLOCK) / HOUR,
          q: this.q,
        },
        { signal: stop.signal },
      );
      if (stop.signal.aborted) return;
      this.problem = undefined;
      this.#take(w);
      this.confirmed = true;
      if (!this.q && a.rows === 0 && w.from <= clock.now() && w.to > clock.now()) writeNow('guide:first', w);
    } catch (err) {
      if (aborted(err)) return;
      if (!(err instanceof ApiError)) throw err;
      this.#failedAt = performance.now();
      this.problem = err;
    } finally {
      if (this.#asked.get(id)?.stop === stop) this.#asked.delete(id);
      if (!stop.signal.aborted) this.#plan();
    }
  }

  // ---- arriving ----

  #take(w: GuideWindow): void {
    if (this.#version !== undefined && w.version !== this.#version) for (const k of this.#have) this.#old.add(k);
    this.#version = w.version;
    if (w.first || w.last) {
      const e = extent(clock.now(), w.first, w.last);
      if (e.to !== this.extent.to || e.from !== this.extent.from) {
        // The start stays where it is: moving it would move everything on screen.
        this.extent = { from: this.ready ? this.extent.from : e.from, to: e.to };
      }
    }
    const times: number[] = [];
    for (let t = Math.floor(w.from / BLOCK); t * BLOCK < w.to; t++) times.push(t);
    let moved = false;
    w.channels.forEach((channel, i) => {
      const at = w.offset + i;
      let row = this.#rows.get(at);
      if (row && row.channel.key !== channel.key) {
        moved = true;
        row = undefined;
      }
      if (!row) this.#rows.set(at, (row = { channel, programs: [], have: new Set(), stamp: 0 }));
      // Most new answers say what was here already: such a row is not drawn again.
      const said = reuse(row.channel, channel);
      const programs = reuse(row.programs, merge(row.programs, w.rows[i] ?? [], w.from, w.to));
      if (said === row.channel && programs === row.programs && times.every((t) => row.have.has(t))) return;
      row.channel = said;
      row.programs = programs;
      for (const t of times) row.have.add(t);
      row.stamp++;
    });
    for (const t of times) {
      const k = piece(Math.floor(w.offset / ROWS), t);
      this.#have.add(k);
      this.#old.delete(k);
    }
    // The list itself changed, so what is still old may sit in the wrong place.
    if (moved) for (const r of this.#pieces()) if (r !== Math.floor(w.offset / ROWS) && this.#isOld(r)) this.#drop(r);
    if (w.total < this.total) for (const i of [...this.#rows.keys()]) if (i >= w.total) this.#rows.delete(i);
    this.#trim();
    this.total = w.total;
    this.ready = true;
    this.change++;
  }

  #pieces = () => new Set([...this.#have].map((k) => Number(k.split('/')[0])));
  #isOld = (r: number) => [...this.#have].some((k) => k.startsWith(`${r}/`) && this.#old.has(k));
  #drop(r: number): void {
    for (const k of [...this.#have]) {
      if (!k.startsWith(`${r}/`)) continue;
      this.#have.delete(k);
      this.#old.delete(k);
    }
    for (let i = r * ROWS; i < (r + 1) * ROWS; i++) this.#rows.delete(i);
  }
  #trim(): void {
    const all = [...this.#pieces()];
    if (all.length <= KEEP) return;
    const here = (this.#view?.row0 ?? 0) / ROWS;
    all.sort((a, b) => Math.abs(b - here) - Math.abs(a - here));
    for (const r of all.slice(0, all.length - KEEP)) this.#drop(r);
  }

  /** What is here is old. It stays, and what is in sight is asked for again. */
  expire(): void {
    this.confirmed = false;
    for (const k of this.#have) this.#old.add(k);
    for (const a of this.#asked.values()) a.stop.abort(); // asked before the change
    this.#asked.clear();
    this.#seen = '';
    if (this.watched) this.#plan();
  }
  /** Somebody looks at it. */
  watched = false;

  retry(): void {
    this.problem = undefined;
    this.#failedAt = -Infinity;
    this.#plan();
  }
  /** Nobody looks at it anymore. */
  rest(): void {
    this.watched = false;
    clearTimeout(this.#later);
    for (const a of this.#asked.values()) a.stop.abort();
    this.#asked.clear();
    this.#seen = '';
  }

  /** Asks for the first screen before anybody is here. */
  warm(): void {
    if (this.ready || this.#asked.size) return;
    const t0 = homeAt(clock.now());
    this.look({ row0: 0, row1: 20, t0, t1: t0 + 3 * HOUR, dx: 0, dy: 0 });
  }
}

const sources = new Map<string, GuideSource>();
keepsItself(
  'guide',
  () => sources.forEach((s) => s.expire()),
  (only) => {
    for (const [k, s] of sources) {
      if (only && !only({ key: 'guide', watched: s.watched, peek: () => s.channels })) continue;
      s.rest();
      sources.delete(k);
    }
  },
);

/** The one source for a scope and a filter. The last few are kept, so going back and forth is instant. */
export function guideOf(scope: string, q = ''): GuideSource {
  const key = `${scope}?${q}`;
  const s = sources.get(key) ?? new GuideSource(scope, q);
  sources.delete(key);
  sources.set(key, s);
  if (sources.size > 8) for (const [k, old] of sources) if (!old.watched && old !== s) return (sources.delete(k), s);
  return s;
}
