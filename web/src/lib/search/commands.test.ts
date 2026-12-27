import { describe, expect, it, vi } from 'vitest';

vi.mock('../player', () => ({ player: { on: false, sleep: { choice: 'off' } } }));
vi.mock('../../router', () => ({
  router: { href: (n: string, _p: object, q: object) => `${n}?${JSON.stringify(q)}` },
}));
import { look } from '../look.svelte';
import { commands, minutesOf, momentOf } from './commands';
import { withRecent } from './recent.svelte';

const local = (d: number, h: number, m = 0) => Math.floor(new Date(2026, 11, d, h, m).getTime() / 1000);
/** Tuesday, ten past three in the afternoon. */
const now = local(22, 15, 10);

describe('a time after >', () => {
  it.each([
    ['8pm', local(22, 20)],
    ['8 pm', local(22, 20)],
    ['8:30p', local(22, 20, 30)],
    ['8', local(22, 20)], // this evening, not tomorrow morning
    ['at 8:30', local(22, 20, 30)],
    ['20:30', local(22, 20, 30)],
    ['2030', local(22, 20, 30)],
    ['tonight', local(22, 20)],
    ['tonight 9', local(22, 21)],
    ['tomorrow', local(23, 20)],
    ['tomorrow 8', local(23, 20)],
    ['tomorrow 7am', local(23, 7)],
    ['9am', local(23, 9)], // this morning is over
    ['12am', local(23, 0)],
    ['12pm', local(23, 12)],
  ])('%s', (text, want) => expect(momentOf(text, now)).toBe(want));
  it.each(['', '25', '13pm', '8:75', 'eight', '0pm'])('is not in %j', (text) =>
    expect(momentOf(text, now)).toBeUndefined(),
  );
  it('is tomorrow when both halves of today are over', () => {
    expect(momentOf('8', local(22, 21))).toBe(local(23, 8));
  });
});

it('minutes are read the way people write them', () => {
  expect(['45', '45 min', '1h', '1.5 hours', '90m'].map(minutesOf)).toEqual([45, 45, 60, 90, 90]);
  expect(['', '0', 'soon', '20h'].map(minutesOf)).toEqual([undefined, undefined, undefined, undefined]);
});

describe('commands', () => {
  const ids = (t: string) => commands(t).map((c) => c.id);
  it('offer the list of keys only where there are keys', () => {
    expect(ids('>shortcuts')).toEqual(['keys']);
    look.touch = true;
    expect(ids('>shortcuts')).toEqual([]);
    look.touch = false;
  });
  it('are found by any of their words', () => {
    expect(ids('>dark')).toEqual(['theme-dark', 'theme-black']);
    expect(ids('> sett')).toEqual(['go-Settings']);
    expect(ids('>zzz')).toEqual([]);
  });
  it('put a time first, and offer nothing to stop when nothing plays', () => {
    expect(ids('>guide 9pm')[0]).toBe('guide-at');
    expect(ids('>8pm')).toEqual(['guide-at']);
    expect(ids('>')).not.toContain('stop');
    expect(ids('>sleep 20')).toEqual([]);
  });
});

it('recent searches keep the finished word, newest first, eight at most', () => {
  expect(withRecent(['har', 'Dune', 'harbor'], 'Harbor')).toEqual(['Harbor', 'Dune']);
  expect(withRecent(['a1', 'b', 'c', 'd', 'e', 'f', 'g', 'h'], 'new')).toHaveLength(8);
});
