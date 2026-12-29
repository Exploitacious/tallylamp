import { describe, expect, it } from 'vitest';
import type { EventCard } from '../api/types';
import { columnsOf, fit, slotOf } from './board';
import { pictureWords } from './picture';

const at = (s: string) => Math.floor(new Date(`2026-12-22T${s}:00`).getTime() / 1000);
const now = at('20:12');
let n = 0;
const game = (league: string, begins: number, more: Partial<EventCard> = {}): EventCard =>
  ({
    key: `e:${n++}`,
    title: `Game ${n}`,
    league,
    sport: 'hockey',
    begins,
    ends: begins + 9000,
    feeds: [],
    hue: 'sport',
    home: { name: `H${n}` },
    away: { name: `A${n}` },
    ...more,
  }) as unknown as EventCard;
const o = { h24: false, follows: (e: EventCard) => !!e.follow, sportName: (s: string) => s };

describe('the board of games', () => {
  it('puts ten past seven with seven, and two before eight with eight', () => {
    expect(slotOf(at('19:10'))).toBe(at('19:00'));
    expect(slotOf(at('19:58'))).toBe(at('20:00'));
  });
  it('reads what is on first, then hour by hour, leagues people mean first and followed teams above all', () => {
    const cols = columnsOf(
      [
        game('Junior hockey', at('19:00')),
        game('NHL', at('19:30')),
        game('Darts', at('21:00')),
        game('NHL', at('21:10')),
        game('Junior hockey', at('21:30'), { follow: true }),
        game('NHL', at('20:40')),
        game('NHL', at('10:00')),
      ],
      'today',
      now,
      o,
    );
    expect(cols.map((c) => c.title)).toEqual(['On now', 'Soon', '9 PM']);
    expect(cols[0]!.bunches.map((b) => b.label)).toEqual(['NHL', 'Junior hockey']);
    expect(cols[2]!.bunches.map((b) => b.label)).toEqual(['Junior hockey', 'NHL', 'Darts']);
    expect(cols[2]!.note).toBe('in 48 minutes');
  });
  it('shows a tournament once, its mats in counting order', () => {
    const mat = (i: number) =>
      game('Wrestling', at('19:00'), { title: 'Duals', note: `Mat ${i}`, home: undefined, away: undefined });
    const [col] = columnsOf([mat(10), mat(2), mat(1)], 'now', now, o);
    expect(col!.count).toBe(3);
    expect(col!.bunches[0]!.games).toHaveLength(1);
    expect(col!.bunches[0]!.games[0]!.parts?.map((e) => e.note)).toEqual(['Mat 1', 'Mat 2', 'Mat 10']);
  });
  it('does not say a sport twice', () => {
    const labels = (...games: EventCard[]) => columnsOf(games, 'now', now, o)[0]!.bunches.map((b) => b.label);
    const free = game('', at('19:00'));
    expect(labels(free)).toEqual(['']);
    expect(labels(free, game('NHL', at('19:00')))).toEqual(['NHL', 'Other']);
    const under = (when: 'today' | 'now') => columnsOf([free, game('NHL', at('19:00'), { sport: 'x' })], when, now, o);
    expect(under('today')[0]!.bunches.map((b) => b.label)).toEqual(['NHL', 'Hockey']);
    const three = [free, game('', at('19:00'), { sport: 'darts' }), game('NHL', at('19:00'), { sport: 'x' })];
    expect(fit(columnsOf(three, 'now', now, o), 2, 'More')[1]!.bunches.map((b) => b.label)).toEqual([
      'darts',
      'x, NHL',
    ]);
  });
  it('gives what does not fit the last column, with the hour in front', () => {
    const cols = columnsOf(
      [game('NHL', at('21:00')), game('NHL', at('22:00')), game('NHL', at('23:00'))],
      'today',
      now,
      o,
    );
    const two = fit(cols, 2, 'Later');
    expect(two.map((c) => [c.title, c.count])).toEqual([
      ['9 PM', 1],
      ['Later', 2],
    ]);
    expect(two[1]!.bunches.map((b) => b.label)).toEqual(['10 PM, NHL', '11 PM, NHL']);
  });
});

describe('what a label promises and what it is', () => {
  const v = (label: string, height: number) => ({ label, claimed: { height, measured: false } });
  it('puts both side by side only when they differ', () => {
    expect(pictureWords(v('UHD', 2160), '720p50')).toBe('Labeled 4K, actually 720p50');
    expect(pictureWords(v('FHD', 1080), '1080p60')).toBe('1080p60');
    expect(pictureWords(v('FHD', 1080), '1072p25')).toBe('1072p25');
    expect(pictureWords(v('HD', 720), undefined)).toBe('Labeled HD, not checked yet');
    expect(pictureWords({ label: 'Backup', claimed: { measured: false } }, '576i25')).toBe('576i25');
  });
});
