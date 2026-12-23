import type { Program } from '../api/model';

/**
 * The arithmetic of the guide: what is where in time. Pure, in unix seconds, and in the clock on the wall where a person would
 * notice (days, "tonight").
 */
export const HALF = 1800;
export const HOUR = 3600;

/** The first and the last moment the grid can show. */
export interface Extent {
  from: number;
  to: number;
}

export function midnight(t: number): number {
  const d = new Date(t * 1000);
  d.setHours(0, 0, 0, 0);
  return Math.floor(d.getTime() / 1000);
}
/** The same time on the wall, some days away. Not 24 hours: twice a year that is another time. */
export function daysOn(t: number, days: number): number {
  const d = new Date(t * 1000);
  d.setDate(d.getDate() + days);
  return Math.floor(d.getTime() / 1000);
}
export function timeOn(day: number, hour: number, minute = 0): number {
  const d = new Date(day * 1000);
  d.setHours(hour, minute, 0, 0);
  return Math.floor(d.getTime() / 1000);
}

export const floorTo = (t: number, step: number) => Math.floor(t / step) * step;
/** Half hours by the wall: some zones are 45 minutes off. */
export function floorHalf(t: number): number {
  const off = new Date(t * 1000).getTimezoneOffset() * 60;
  return floorTo(t - off, HALF) + off;
}

/**
 * How far the grid reaches. The server says what the guide holds; without it, from yesterday to four days ahead. Never less than what
 * is on now needs, never more than two weeks.
 */
export function extent(now: number, first?: number, last?: number): Extent {
  const today = midnight(now);
  const from = Math.max(first || daysOn(today, -1), daysOn(today, -8));
  const to = Math.min(last || daysOn(today, 4), daysOn(today, 15));
  return { from: floorHalf(Math.min(from, now - 2 * HOUR)), to: floorHalf(Math.max(to, now + 12 * HOUR) + HALF - 1) };
}

/** Where the grid stands when it shows now: the half hour that is running, or the one before while it has only begun. */
export const homeAt = (now: number) => floorHalf(now - 10 * 60);

/** 8 PM of this evening, or of tomorrow once this evening's is here. */
export function primeTime(now: number): { at: number; tomorrow: boolean } {
  const tonight = timeOn(now, 20);
  return now < tonight - 15 * 60 ? { at: tonight, tomorrow: false } : { at: daysOn(tonight, 1), tomorrow: true };
}

/** The days the grid has, each by its midnight. */
export function daysOf({ from, to }: Extent): number[] {
  const out: number[] = [];
  for (let d = midnight(from); d < to; d = daysOn(d, 1)) out.push(d);
  return out;
}

/**
 * One box in a row of the grid. Without `p` nothing is listed there: `bare` when the channel has no listings at all.
 */
export interface Cell {
  s: number;
  e: number;
  p?: Program;
  bare?: boolean;
}
/** Shorter holes than this are the provider rounding times. */
const HOLE = 4 * 60;

/** Programs in order with nothing between them, holes drawn as cells of their own. */
export function cellsOf(programs: readonly Program[], from: number, to: number): Cell[] {
  const out: Cell[] = [];
  let at = from;
  for (const p of programs) {
    if (p.e <= at && out.length) continue; // inside the one before
    if (p.s - at >= HOLE) out.push({ s: at, e: p.s });
    out.push({ s: Math.max(p.s, out.length ? at : p.s), e: p.e, p });
    at = p.e;
  }
  if (to - at >= HOLE) out.push({ s: at, e: to });
  return out;
}

/** The first cell still running after `t`; cells are in order. */
export function firstAfter(cells: readonly Cell[], t: number): number {
  let a = 0;
  let b = cells.length;
  while (a < b) {
    const m = (a + b) >> 1;
    if (cells[m]!.e > t) b = m;
    else a = m + 1;
  }
  return a;
}
export function cellAt(cells: readonly Cell[], t: number): Cell | undefined {
  const c = cells[firstAfter(cells, t)];
  return c && c.s <= t ? c : undefined;
}

/** Puts programs that arrived for [from, to) into a row, in place of what was there. */
export function merge(old: readonly Program[], got: readonly Program[], from: number, to: number): Program[] {
  const before = old.filter((p) => p.e <= from);
  const after = old.filter((p) => p.s >= to);
  const all = [...before, ...got, ...after];
  for (let i = 1; i < all.length; i++)
    if (all[i]!.s < all[i - 1]!.s) return all.sort((a, b) => a.s - b.s).filter((p, k, l) => p.s !== l[k - 1]?.s);
  return all.filter((p, i) => p.s !== all[i - 1]?.s);
}

/** The gaps between what has been asked for, joined where they touch: one request instead of three. */
export function runs(blocks: readonly number[], most: number): { at: number; n: number }[] {
  const out: { at: number; n: number }[] = [];
  for (const b of [...blocks].sort((x, y) => x - y)) {
    const last = out[out.length - 1];
    if (last && last.at + last.n === b && last.n < most) last.n++;
    else out.push({ at: b, n: 1 });
  }
  return out;
}
