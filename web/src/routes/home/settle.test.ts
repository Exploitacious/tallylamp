import { describe, expect, it } from 'vitest';
import type { Card, Home, Row } from '../../lib/api/types';
import { current, leadOf, steady, steadyRows } from './settle';
import { outrun } from '../../lib/format/onair';

const card = (key: string, kind = 'film', more: Partial<Card> = {}): Card => ({ key, kind, title: key, ...more });
const row = (id: string, ...keys: string[]): Row => ({ id, title: id, shape: 'wide', cards: keys.map((k) => card(k)) });
const ids = (rows: Row[]) => rows.map((r) => `${r.id}:${r.cards.map((c) => c.key).join('')}`);
const none = () => false;

describe('rows somebody is looking at', () => {
  it('keep their order, and new things wait at the end', () => {
    const shown = [row('a', '1', '2', '3'), row('b', '4')];
    const fresh = [row('new', '9'), row('b', '4'), row('a', '7', '3', '1')];
    expect(ids(steadyRows(shown, fresh))).toEqual(['a:137', 'b:4', 'new:9']);
  });
  it('take the new words of a card', () => {
    const old = [row('a', '1')];
    const fresh = [{ ...row('a'), cards: [card('1', 'film', { progress: { pos: 9, dur: 10, updated: 1 } })] }];
    expect(steadyRows(old, fresh)[0]?.cards[0]?.progress?.pos).toBe(9);
  });
  it('keep two programs of one channel apart, and never swap one for the next', () => {
    const at = (starts: number, why: string) => card('c:us:beacon', 'program', { starts, why });
    const tv = (...cards: Card[]) => [{ ...row('on-for-you'), cards }];
    const [r] = steadyRows(tv(at(8, 'a'), at(9, 'b')), tv(at(10, 'c'), at(9, 'b2')));
    expect(r?.cards.map((c) => c.why)).toEqual(['b2', 'c']);
  });
});

describe('what is on TV for somebody, while they look', () => {
  const now = 1000;
  const tv = (key: string, starts: number, ends: number, more: Partial<Card> = {}) =>
    card(key, 'program', { title: key, starts, ends, ...more });
  const tonight = (...cards: Card[]): Row => ({ ...row('on-for-you'), cards });
  const shown = [tonight(tv('a', 2000, 3000), tv('b', 900, 2000), tv('c', 2000, 3000))];
  const after = (fresh: Row[], at = now, was: Row[] = shown) =>
    steadyRows(was, fresh, at).find((r) => r.id === 'on-for-you')?.cards ?? [];
  const keys = (cards: Card[]) => cards.map((c) => c.key).join('');

  it('a card that is still to come survives a new deal, where it was', () => {
    expect(keys(after([tonight(tv('c', 2000, 3000), tv('d', 2000, 3000))]))).toBe('abcd');
  });
  it('goes when it is over', () => {
    const fresh = [tonight(tv('d', 4000, 5000))];
    expect(keys(after(fresh, 2000))).toBe('acd');
    expect(keys(after(fresh, 3000))).toBe('d');
  });
  it('stays also when the new answer has no row', () => {
    expect(keys(after([row('tonight')]))).toBe('abc');
  });
  it('is on once its hour has come, so that it is played and not asked for again', () => {
    const [, b] = after([tonight()]);
    expect(b).toMatchObject({ on: { title: 'b', start: 900, stop: 2000 }, play: { key: 'b' } });
    expect(outrun([b!], now)).toBe(false);
  });
  it('is not kept on a promise to start it over, which only the server can give', () => {
    const was = [tonight(tv('a', 900, 3000, { play: { key: 'a', start: 900, stop: 3000 } }), tv('b', 2000, 3000))];
    expect(keys(after([tonight()], now, was))).toBe('b');
  });
  it('goes when it is hidden or refused, and another showing of it may come', () => {
    const elsewhere = tv('z', 2500, 3500, { title: 'a' });
    const rows = steadyRows(shown, [tonight(elsewhere)], now, (c) => c.key === 'a');
    expect(keys(rows[0]?.cards ?? [])).toBe('bcz');
  });
  it('is not joined by another showing of the same', () => {
    const later = tv('z', 2500, 3500, { title: 'a' });
    expect(keys(after([tonight(later, tv('d', 2000, 3000, { title: 'd' }))]))).toBe('abcd');
  });
  it('is joined by the next showing once it has begun', () => {
    const next = tv('z', 2500, 3500, { title: 'b' });
    expect(keys(after([tonight(next)]))).toBe('abcz');
  });
  it('goes by itself when it is over, also without a new answer', () => {
    const home: Home = { rows: [...shown, { ...row('tonight'), cards: [tv('x', 1, 2)] }] };
    expect(current(home, 1999)).toBe(home);
    expect(ids(current(home, 2000).rows)).toEqual(['on-for-you:ac', 'tonight:x']);
  });
  it('takes its game out of the other row of games', () => {
    const game = card('e:1', 'event', { starts: 2000, ends: 3000 });
    const fresh = [tonight(), { ...row('tonight'), cards: [game, card('e:2', 'event')] }];
    const rows = steadyRows([tonight(game), row('tonight', 'e:2')], fresh, now);
    expect(ids(rows)).toEqual(['on-for-you:e:1', 'tonight:e:2']);
  });
});

describe('the lead', () => {
  const lead = (key: string) => ({ card: card(key), reason: '', action: 'Resume' });
  it('stays while it is true', () => {
    const shown: Home = { lead: lead('1'), rows: [] };
    const fresh: Home = { lead: lead('2'), rows: [] };
    expect(steady(shown, fresh, false).lead?.card.key).toBe('1');
    expect(steady(shown, fresh, true).lead?.card.key).toBe('2');
    expect(steady(shown, { rows: [] }, true).lead).toBeUndefined();
  });
  it('gives way to the next thing when it is taken away', () => {
    const home: Home = {
      lead: lead('1'),
      rows: [{ ...row('favorites'), cards: [card('c', 'channel')] }, row('continue', '1', '2')],
    };
    expect(leadOf(home, none)?.card.key).toBe('1');
    expect(leadOf(home, (k) => k === '1')?.card.key).toBe('2');
    expect(leadOf(home, (k) => k !== 'c')?.action).toBe('Watch c');
    expect(leadOf({ rows: [] }, none)).toBeUndefined();
  });
});
