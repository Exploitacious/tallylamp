import { describe, expect, it } from 'vitest';
import type { Card, Home, Row } from '../../lib/api/types';
import { leadOf, steady, steadyRows } from './settle';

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
