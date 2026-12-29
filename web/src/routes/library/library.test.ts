import { describe, expect, it } from 'vitest';
import type { HistoryItem } from '../../lib/api/types';
import { byDay, lastWeek, weekIsShort } from './days';
import { around, between, moveTo, putBack, toTop } from './order';

describe('putting back what one press took off', () => {
  const had = ['lumen', 'meridian', 'rally'];

  it('puts each where it stood, in whichever order the presses are taken back', () => {
    // Lumen was taken off, then Meridian: each press knows the list as it found it.
    const first = putBack(['rally'], ['lumen'], had);
    expect(putBack(first, ['meridian'], ['meridian', 'rally'])).toEqual(had);
    const other = putBack(['rally'], ['meridian'], ['meridian', 'rally']);
    expect(putBack(other, ['lumen'], had)).toEqual(had);
  });

  it('keeps what was added since, and adds nothing twice', () => {
    expect(putBack(['meridian', 'new'], ['lumen'], had)).toEqual(['lumen', 'meridian', 'new']);
    expect(putBack(['new', 'lumen'], ['lumen'], had)).toEqual(['new', 'lumen']);
    expect(putBack(['new'], ['meridian', 'rally'], had)).toEqual(['new', 'meridian', 'rally']);
  });
});

describe('order', () => {
  const l = ['a', 'b', 'c', 'd'];
  it('moves one thing, and stops at the ends', () => {
    expect(moveTo(l, 0, 2)).toEqual(['b', 'c', 'a', 'd']);
    expect(moveTo(l, 3, 0)).toEqual(['d', 'a', 'b', 'c']);
    expect(moveTo(l, 1, 99)).toEqual(['a', 'c', 'd', 'b']);
    expect(moveTo(l, 1, -1)).toEqual(['b', 'a', 'c', 'd']);
    expect(l).toEqual(['a', 'b', 'c', 'd']);
  });
  it('takes several to the top without mixing them', () => {
    expect(toTop(l, new Set(['d', 'b']))).toEqual(['b', 'd', 'a', 'c']);
  });
  it('never loses a channel that is not on screen', () => {
    expect(around(['a', 'gone', 'b', 'c'], ['c', 'a', 'b'])).toEqual(['c', 'gone', 'a', 'b']);
    expect(around(['a', 'gone'], ['new', 'a'])).toEqual(['new', 'gone', 'a']);
    expect(around(['gone'], [])).toEqual(['gone']);
  });
  it('chooses a stretch in either direction', () => {
    expect(between(l, 'd', 'b')).toEqual(['b', 'c', 'd']);
    expect(between(l, 'x', 'b')).toEqual(['b']);
  });
});

describe('days', () => {
  const at = (d: number, h: number, m = 0) => Math.floor(new Date(2026, 11, d, h, m).getTime() / 1000);
  const now = at(22, 0, 20); // twenty past midnight: "yesterday" was half an hour ago
  const seen = (t: number, secs = 600): HistoryItem => ({
    id: t,
    at: t,
    secs,
    card: { key: 'm:x', kind: 'film', title: '' },
  });
  const items = [
    seen(at(22, 0, 5)),
    seen(at(21, 23, 50)),
    seen(at(21, 9)),
    seen(at(16, 1), 3600),
    seen(at(15, 23), 7200),
  ];
  it('follow the calendar, not twenty-four hours', () => {
    expect(byDay(items, now).map((d) => [d.name, d.items.length, d.secs])).toEqual([
      ['Today', 1, 600],
      ['Yesterday', 2, 1200],
      ['Wed Dec 16', 1, 3600],
      ['Tue Dec 15', 1, 7200],
    ]);
  });
  it('make a week of seven, today last', () => {
    const w = lastWeek(items, now);
    expect(w.days.map((d) => d.secs)).toEqual([3600, 0, 0, 0, 0, 1200, 600]);
    expect(w.days[6]?.name).toBe('Tue');
    expect(w.secs).toBe(5400);
  });
  it('know when more has to be read first', () => {
    expect(weekIsShort(items.slice(0, 3), true, now)).toBe(true);
    expect(weekIsShort(items.slice(0, 3), false, now)).toBe(false);
    expect(weekIsShort(items, true, now)).toBe(false);
    expect(weekIsShort([], true, now)).toBe(false);
  });
});
