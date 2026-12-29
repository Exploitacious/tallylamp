import { describe, expect, it } from 'vitest';
import type { Recording, Series } from '../api/types';
import { keepChoices, keepOf, keepValue, namesOf, nightName, NIGHTS, proper, shelve, upNext } from './shelf';

const rec = (
  id: number,
  start: number,
  more: Partial<Recording> = {},
  card: Partial<Recording['card']> = {},
): Recording => ({
  id,
  card: { key: `r:${id}`, kind: 'recording', title: 'The Late Lamp', ...card },
  channel: 'c:a',
  channelName: 'A',
  start,
  stop: start + 1,
  state: 'done',
  ...more,
});
const series = (id: number, title: string) => ({ id, title, channel: 'c:a', channelName: 'A' }) as Series;
const ids = (list: Recording[] | undefined) => list?.map((r) => r.id);

describe('shelve', () => {
  it('puts a series together, the unwatched before the watched and the newest first', () => {
    const { groups, single } = shelve(
      [
        rec(1, 10, { series: 7, bytes: 5 }),
        rec(2, 20, { series: 7, bytes: 5 }, { seen: true }),
        rec(3, 30, { series: 7 }),
        rec(4, 40, { series: 7, state: 'scheduled' }),
        rec(5, 50, {}, { title: 'Quiz' }),
      ],
      [series(7, 'The Late Lamp')],
    );
    expect(ids(groups[0]?.episodes)).toEqual([3, 1, 2]);
    expect(groups[0]).toMatchObject({ id: '7', unseen: 2, bytes: 10 });
    expect(ids(single)).toEqual([5]);
  });
  it('shows a series that has recorded nothing yet, and keeps together what an ended one left', () => {
    const { groups, single } = shelve(
      [
        rec(1, 10, { series: 3 }),
        rec(2, 86_410, { series: 3 }, { title: 'Late Lamp' }),
        rec(3, 30, { channel: 'c:b' }),
        rec(4, 40, { channel: 'c:b' }), // a part of the same evening
      ],
      [series(7, 'Quiz')],
    );
    expect(groups.map((g) => [g.title, g.episodes.length, !!g.series])).toEqual([
      ['The Late Lamp', 2, false],
      ['Quiz', 0, true],
    ]);
    expect(ids(single)).toEqual([4, 3]);
  });
});

it('tells apart what was recorded by hand and goes by its channel by the hour, as their old names did', () => {
  const at = (day: number, hour: number) => new Date(2026, 0, day, hour).getTime() / 1000;
  const byHand = (id: number, day: number, hour: number) =>
    rec(id, at(day, hour), {}, { title: 'A', sub: 'A', starts: at(day, hour) });
  // Six and nine are two, however many days they are apart; six o'clock on two days is one show.
  const { groups, single } = shelve([byHand(1, 1, 18), byHand(2, 8, 18), byHand(3, 2, 21)], []);
  expect(groups.map((g) => [g.title, ids(g.episodes)])).toEqual([['A at 6:00 PM', [2, 1]]]);
  expect(ids(single)).toEqual([3]);
  // Two weekly schedules of one channel both go by it.
  const weekly = (id: number, set: string) => ({ ...series(id, 'A'), rule: { minutes: 30, at: set } }) as Series;
  const both = shelve([], [weekly(8, '23:00'), weekly(9, '07:30'), series(10, 'A')], undefined, true);
  expect(both.groups.map((g) => g.title).sort()).toEqual(['A', 'A at 07:30', 'A at 23:00']);
});

it('plays what was begun, then the newest that is new', () => {
  const at = (pos: number, updated: number) => ({ progress: { pos, dur: 100, updated } });
  const list = [rec(1, 10, { series: 7 }, at(50, 5)), rec(2, 20, { series: 7 }, at(50, 9)), rec(3, 30, { series: 7 })];
  const g = (l: Recording[]) => shelve(l, [series(7, 'x')]).groups[0]!;
  expect(upNext(g(list))?.id).toBe(2);
  expect(upNext(g(list.map((r) => ({ ...r, card: { ...r.card, progress: undefined! } }))))?.id).toBe(3);
  expect(upNext(g([]))).toBeUndefined();
});

it('reads and writes the form', () => {
  expect(namesOf('Jon Stewart, Desi Lydic or  Ada Park,')).toEqual(['Jon Stewart', 'Desi Lydic', 'Ada Park']);
  expect(proper('the late show of the 90s')).toBe('The Late Show of the 90s');
  expect(proper('iCarly')).toBe('iCarly');
  expect(NIGHTS.map((n) => nightName(n))).toEqual(['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']);
  expect(keepOf('last:10')).toEqual({ keep: 'last', keepN: 10 });
  expect(keepOf('')).toEqual({});
  expect(keepValue('watched')).toBe('watched:0');
  expect(keepChoices('last:12').at(-1)).toEqual({ value: 'last:12', label: 'Latest 12' });
});
