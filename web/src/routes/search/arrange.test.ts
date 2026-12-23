import { describe, expect, it } from 'vitest';
import type { Card, Results } from '../../lib/api/types';
import { arrange, firstOf } from './arrange';

const card = (kind: string, key: string, more: Partial<Card> = {}): Card => ({ kind, key, title: key, ...more });
const cnn = card('channel', 'c:us:cnn', { number: 19 });
const found: Results = {
  query: 'x',
  top: cnn,
  groups: [
    { id: 'channels', title: 'Channels', cards: [cnn, card('channel', 'c:us:cnn-2')], total: 9 },
    { id: 'upcoming', title: 'Coming up', cards: [card('program', 'c:us:cnn', { starts: 5 })], total: 1 },
    { id: 'films', title: 'Movies', cards: [card('film', 'm:a')], total: 1 },
    { id: 'shows', title: 'Shows', cards: [card('show', 's:a')], total: 1 },
  ],
  tookUs: 1,
};
const ids = (l: ReturnType<typeof arrange>) => l.columns.map((c) => c.map((s) => s.id));

describe('results', () => {
  it('say the best answer once, and count the rest', () => {
    const laid = arrange(found, [], 'x', 1);
    expect(laid.top).toBe(cnn);
    expect(laid.columns[0]?.[0]).toMatchObject({ id: 'channels', total: 8, cards: [{ key: 'c:us:cnn-2' }] });
    // The same channel as a program later tonight is another answer.
    expect(ids(laid)).toEqual([['channels', 'upcoming', 'films', 'shows']]);
  });
  it('keep a column for every kind when there is room', () => {
    expect(ids(arrange(found, [], 'x', 3))).toEqual([['channels', 'upcoming'], ['films'], ['shows']]);
    expect(ids(arrange(found, [], 'x', 2))).toEqual([
      ['channels', 'upcoming'],
      ['films', 'shows'],
    ]);
    const titles = { ...found, top: card('film', 'm:b'), groups: found.groups.slice(2) };
    expect(ids(arrange(titles, [], 'x', 2))).toEqual([['films'], ['shows']]);
  });
  it('a channel number leads, and longer numbers follow', () => {
    const film = card('film', 'm:19');
    const typed = { ...found, top: film, groups: [{ id: 'films', title: 'Movies', cards: [film], total: 1 }] };
    const laid = arrange(typed, [card('channel', 'c:us:x', { number: 190 }), cnn], '19', 1);
    expect(laid.top).toBe(cnn);
    expect(ids(laid)).toEqual([['films', 'numbers']]);
  });
  it('name every program once before repeating one', () => {
    const at = (title: string, starts: number) => card('program', `c:${starts}`, { title, starts });
    const cards = [at('Game', 1), at('Game', 2), at('Quiz', 3), at('Game', 4), at('Quiz', 5)];
    const laid = arrange({ ...found, groups: [{ id: 'upcoming', title: '', cards, total: 5 }] }, [], 'x', 1);
    expect(laid.columns[0]?.[0]?.cards.map((c) => c.starts)).toEqual([1, 3, 2, 5, 4]);
  });
  it('show the best group longer on a phone', () => {
    const s = arrange(found, [], 'x', 1).columns[0]![0]!;
    expect(firstOf(s, 1, true)).toBeGreaterThan(firstOf(s, 1, false));
  });
});
