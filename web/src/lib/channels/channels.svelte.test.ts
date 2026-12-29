import { describe, expect, it } from 'vitest';
import type { BringMatch } from '../api/types';
import { keyOf, question } from '../pin';
import { amount, open, result, rowId } from './bring';
import { Choice } from './choice.svelte';
import { changes, moved, openFor } from './words';

describe('words for what the house changed', () => {
  it('says how far listings are moved', () => {
    expect([0, 30, -60, 95].map(moved)).toEqual([
      'Not moved',
      '30 minutes later',
      '1 hour earlier',
      '1 hour 35 minutes later',
    ]);
  });
  it('names each part, and the old name', () => {
    expect(changes({ name: 'News One', number: 4, logo: 'none', locked: true }, { name: 'CNN' })).toEqual([
      'was CNN',
      'number 4',
      'no logo',
      'locked',
    ]);
    expect(changes(undefined, undefined)).toEqual([]);
  });
  it('says what a PIN holds open and for how long, channels and settings apart', () => {
    const l = { minutes: 0, start: false, settings: true, asks: true, pin: true };
    expect(openFor({ ...l, door: true, doorUntil: 700 }, 100)).toEqual([
      'Household settings lock again in 10 minutes.',
    ]);
    expect(openFor({ ...l, open: true, until: 3700, door: true }, 100)).toEqual([
      'Locked channels lock again in 1 hour.',
      'Household settings are open until the app restarts.',
    ]);
    expect(openFor(l, 100)).toEqual([]);
  });
});

describe('choosing many channels', () => {
  it('sends keys for some, and the list for all of it', () => {
    const c = new Choice(
      () => ({ scope: 'news', q: 'hd' }),
      () => 4000,
    );
    c.toggle('a');
    c.toggle('b');
    c.toggle('a');
    expect([c.count, c.said]).toEqual([1, { keys: ['b'] }]);
    c.all();
    expect([c.count, c.has('never seen'), c.said]).toEqual([4000, true, { where: { scope: 'news', q: 'hd' } }]);
    c.toggle('b'); // all but this one
    c.toggle('c');
    c.toggle('c');
    expect([c.count, c.has('b'), c.has('a'), c.said]).toEqual([
      3999,
      false,
      true,
      { where: { scope: 'news', q: 'hd' }, except: ['b'] },
    ]);
    c.all(); // and all of them again
    expect([c.count, c.said]).toEqual([4000, { where: { scope: 'news', q: 'hd' } }]);
    c.toggle('b');
    c.leave(); // another list: neither all of this one nor all but these
    expect([c.count, c.said]).toEqual([0, { keys: [] }]);
    c.toggle('a');
    c.leave(); // looking for the next one keeps this one
    expect(c.count).toBe(1);
  });
  it('is nothing once every one of all was taken out, also when another joins the list then', () => {
    let total = 2;
    const c = new Choice(
      () => ({ scope: 'news' }),
      () => total,
    );
    c.all();
    c.toggle('a');
    c.toggle('b');
    total = 3;
    expect([c.count, c.whole, c.has('new')]).toEqual([0, false, false]);
  });
});

describe('bringing favorites along', () => {
  const m: BringMatch = {
    format: 'json',
    lists: [
      {
        for: 'favorites',
        rows: [
          { said: 'CNN', how: 'sure', key: 'c:cnn' },
          { said: 'News', how: 'unsure', cards: [{ key: 'c:a', kind: 'channel', title: 'A' }] },
          { said: 'Zzz', how: 'none' },
        ],
      },
      { for: 'list', name: 'Kids', rows: [{ said: 'Toons', how: 'sure', key: 'c:toons' }] },
    ],
    groups: [{ said: 'XXX', how: 'unsure', cards: [{ key: 'group:XXX', kind: 'group', title: 'XXX' }] }],
  };
  it('takes nothing for something that nobody chose', () => {
    expect(open(m, {})).toBe(2);
    expect(result(m, {})).toEqual({
      favorites: ['c:cnn'],
      hidden: [],
      lists: [{ name: 'Kids', keys: ['c:toons'] }],
    });
  });
  it('adds what was chosen, for whom it was', () => {
    const chosen = { [rowId(0, 1)]: 'c:a', [rowId(-1, 0)]: '' };
    expect(open(m, chosen)).toBe(0);
    const b = result(m, chosen, 'mila');
    expect([b.profile, b.favorites, b.hidden, amount(b)]).toEqual(['mila', ['c:cnn', 'c:a'], [], 3]);
  });
});

describe('when the PIN is asked for', () => {
  it('asks for what somebody pressed, not for what a page reads', () => {
    expect(question('locked', 'POST')).toContain('locked');
    expect(question('locked', 'GET')).toBeUndefined();
    expect(question('settings_locked', 'GET')).toBeTruthy();
    expect(question('pin_locked', 'POST')).toBeUndefined();
  });
  it('knows which channel it is for', () => {
    expect(keyOf({ target: { key: 'c:cnn' } })).toBe('c:cnn');
    expect(keyOf({ channel: 'c:cnn', start: 1 })).toBe('c:cnn');
    expect(keyOf(undefined)).toBeUndefined();
  });
});
