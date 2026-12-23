import { describe, expect, it } from 'vitest';
import type { Program } from '../api/model';
import { cellAt, cellsOf, daysOf, daysOn, extent, homeAt, merge, midnight, primeTime, runs } from './axis';

const at = (s: string) => Math.floor(new Date(s).getTime() / 1000);
const p = (s: string, e: string, t = s): Program => ({ s: at(s), e: at(e), t });
const D = '2026-12-22T';

describe('the hours of the guide', () => {
  it('stands at the half hour that runs, and at the one before while it has only begun', () => {
    expect(homeAt(at(`${D}20:12:00`))).toBe(at(`${D}20:00:00`));
    expect(homeAt(at(`${D}20:04:00`))).toBe(at(`${D}19:30:00`));
    expect(homeAt(at(`${D}20:44:00`))).toBe(at(`${D}20:30:00`));
  });
  it('means tomorrow by "tonight" once the evening is here', () => {
    expect(primeTime(at(`${D}14:00:00`))).toEqual({ at: at(`${D}20:00:00`), tomorrow: false });
    expect(primeTime(at(`${D}19:50:00`))).toEqual({ at: at('2026-12-23T20:00:00'), tomorrow: true });
  });
  it('keeps the time on the wall when the clocks change', () => {
    // US clocks went forward on this night: 23 hours apart, still 8 PM.
    expect(daysOn(at('2027-03-13T20:00:00'), 1)).toBe(at('2027-03-14T20:00:00'));
    expect(daysOf({ from: at('2027-03-13T00:00:00'), to: at('2027-03-16T00:00:00') })).toHaveLength(3);
  });
  it('reaches as far as the guide does, and never too little or too much', () => {
    const now = at(`${D}20:12:00`);
    expect(extent(now, at(`${D}09:10:00`), at('2026-12-26T00:00:00'))).toEqual({
      from: at(`${D}09:00:00`),
      to: at('2026-12-26T00:00:00'),
    });
    const none = extent(now);
    expect(none.from).toBe(midnight(now) - 86_400);
    expect(extent(now, now - 60, now + 60).to).toBeGreaterThan(now + 11 * 3600);
    expect(extent(now, 1, at('2036-01-01T00:00:00')).to).toBeLessThan(now + 16 * 86_400);
  });
});

describe('the boxes of a row', () => {
  const from = at(`${D}18:00:00`);
  const to = at(`${D}22:00:00`);
  it('leaves no holes: what is not listed is a box of its own', () => {
    const cells = cellsOf([p(`${D}18:30:00`, `${D}19:00:00`, 'a'), p(`${D}20:00:00`, `${D}21:00:00`, 'b')], from, to);
    expect(cells.map((c) => c.p?.t ?? '-')).toEqual(['-', 'a', '-', 'b', '-']);
    for (let i = 1; i < cells.length; i++) expect(cells[i]!.s).toBe(cells[i - 1]!.e);
  });
  it('forgives a provider that rounds: a minute between programs is nothing, an overlap is cut', () => {
    const cells = cellsOf(
      [
        p(`${D}18:00:00`, `${D}18:59:00`, 'a'),
        p(`${D}19:00:00`, `${D}20:10:00`, 'b'),
        p(`${D}20:00:00`, `${D}22:00:00`, 'c'),
      ],
      from,
      to,
    );
    expect(cells.map((c) => c.p?.t)).toEqual(['a', 'b', 'c']);
    expect(cells[2]!.s).toBe(at(`${D}20:10:00`));
  });
  it('finds what is on at a moment', () => {
    const cells = cellsOf([p(`${D}18:00:00`, `${D}19:00:00`, 'a'), p(`${D}19:00:00`, `${D}22:00:00`, 'b')], from, to);
    expect(cellAt(cells, at(`${D}19:00:00`))?.p?.t).toBe('b');
    expect(cellAt(cells, at(`${D}18:59:59`))?.p?.t).toBe('a');
    expect(cellAt(cells, to)).toBeUndefined();
  });
});

describe('pieces that arrive', () => {
  it('replaces what was there for those hours and keeps the rest', () => {
    const old = [p(`${D}18:00:00`, `${D}20:00:00`, 'old'), p(`${D}20:00:00`, `${D}22:00:00`, 'stays')];
    const got = [p(`${D}18:00:00`, `${D}19:00:00`, 'new'), p(`${D}19:00:00`, `${D}20:00:00`, 'newer')];
    expect(merge(old, got, at(`${D}18:00:00`), at(`${D}20:00:00`)).map((x) => x.t)).toEqual(['new', 'newer', 'stays']);
  });
  it('counts a program that lies across two pieces once', () => {
    const long = p(`${D}19:00:00`, `${D}21:00:00`, 'long');
    const first = merge([], [long], at(`${D}16:00:00`), at(`${D}20:00:00`));
    expect(merge(first, [{ ...long }], at(`${D}20:00:00`), at('2026-12-23T00:00:00'))).toHaveLength(1);
  });
  it('asks for neighbors together', () => {
    expect(runs([3, 1, 2, 7], 4)).toEqual([
      { at: 1, n: 3 },
      { at: 7, n: 1 },
    ]);
    expect(runs([1, 2, 3, 4, 5], 4)).toEqual([
      { at: 1, n: 4 },
      { at: 5, n: 1 },
    ]);
  });
});
