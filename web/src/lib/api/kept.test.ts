import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { removeList, setFollow, setHidden, setSeen, setSeenAll } from './acts';
import { api, ApiError } from './client';
import { later } from './later';
import { marks, notices } from './stores.svelte';
import type { Library, Scope } from './types';

/** Nothing is said to be done, and no Undo offered, before the server has taken it. */

/** Every write waits here until the test lets the server answer. */
let going: { what: string; yes: (v?: unknown) => void; no: () => void }[] = [];
const held =
  (what: string, answer: unknown = undefined) =>
  () =>
    new Promise<never>((resolve, reject) => {
      going.push({
        what,
        yes: (v = answer) => resolve(v as never),
        no: () => reject(new ApiError(409, 'no', `Not ${what}.`)),
      });
    });
const settle = () => vi.advanceTimersByTimeAsync(0);
const said = () => notices.items.map((n) => n.say);
const offered = () => notices.items.filter((n) => n.action).map((n) => n.say);
const press = () => notices.items.at(-1)!.action!.run();

beforeEach(() => {
  vi.useFakeTimers();
  going = [];
  vi.spyOn(api, 'setFavorite').mockImplementation(held('favorite', { undo: 'f0' }));
  vi.spyOn(api, 'unfavorite').mockImplementation(held('unfavorite', { undo: 'f1' }));
  vi.spyOn(api, 'setWatchlist').mockImplementation(held('listed', { undo: 'w0' }));
  vi.spyOn(api, 'unlist').mockImplementation(held('unlisted', { undo: 'w1' }));
  vi.spyOn(api, 'remind').mockImplementation(held('reminded', { undo: 'r0' }));
  vi.spyOn(api, 'undo').mockImplementation(held('undo'));
  vi.spyOn(later, 'setSeen').mockImplementation(held('seen', { undo: 's1' }));
  vi.spyOn(later, 'setSeenAll').mockImplementation(held('seenall', { undo: 'a1' }));
  vi.spyOn(later, 'setFollow').mockImplementation(held('follow'));
  vi.spyOn(later, 'unfollow').mockImplementation(held('unfollow', { undo: 't1' }));
  vi.spyOn(later, 'hide').mockImplementation(held('hidden', { undo: 'h0' }));
  marks.clear();
  notices.items = [];
});
afterEach(async () => {
  for (const g of going) g.yes();
  await vi.advanceTimersByTimeAsync(10_000);
  vi.useRealTimers();
  vi.restoreAllMocks();
});

const writes: [string, () => void, () => boolean][] = [
  ['a favorite', () => marks.setFavorite('c:a', true, 'Lumen'), () => marks.fav({ key: 'c:a' })],
  ['the watchlist', () => marks.setListed('m:a', true, 'Harbor'), () => marks.listed({ key: 'm:a' })],
  [
    'a reminder',
    () => marks.setReminder('c:a@1', { channel: 'c:a', start: 1, title: 'Mirror', before: 5 }, 'Mirror'),
    () => marks.reminded('c:a@1'),
  ],
  ['a watched mark', () => setSeen('s:a', true, 'Orchard'), () => marks.seen({ key: 's:a' })],
  ['many marks', () => void setSeenAll(['s:a/1/1', 's:a/1/2'], true, 'Marked.'), () => marks.seen({ key: 's:a/1/1' })],
  ['a followed team', () => setFollow('t:a', true, 'Ravens'), () => marks.followed('t:a')],
  ['a hidden channel', () => setHidden('c:a', 'Lumen'), () => marks.hidden('c:a')],
];

describe('a change that is written', () => {
  for (const [what, make, mark] of writes) {
    it(`shows ${what} at once, and says so only after the server's yes`, async () => {
      make();
      expect(mark(), 'the mark').toBe(true);
      await settle();
      expect(said(), 'said before the answer').toEqual([]);
      going[0]!.yes();
      await settle();
      expect(said().length, 'said after the answer').toBe(1);
    });
    it(`takes ${what} back when refused, and says only why`, async () => {
      make();
      await settle();
      going[0]!.no();
      await settle();
      expect(mark()).toBe(false);
      expect(said()).toHaveLength(1);
      expect(said()[0]).toMatch(/^Not /);
      expect(offered()).toEqual([]);
    });
  }

  it('goes back to what the server has when two presses are both refused', async () => {
    marks.setFavorite('c:a', true, 'Lumen');
    marks.setFavorite('c:a', false, 'Lumen');
    await settle();
    going[0]!.no();
    await settle();
    going[1]!.no();
    await settle();
    expect(marks.fav({ key: 'c:a' })).toBe(false);
  });

  it('says nothing about a press that another one has overtaken', async () => {
    marks.setFavorite('c:a', true, 'Lumen');
    marks.setFavorite('c:a', false, 'Lumen');
    await settle();
    going[0]!.yes();
    await settle();
    expect(said(), 'the older press').toEqual([]);
    going[1]!.yes();
    await settle();
    expect(said()).toEqual(['Removed Lumen from Favorites.']);
  });

  it('puts back what was said about episodes when the mark on their show is refused', async () => {
    marks.over.set('seen/s:a/1/1', true);
    setSeen('s:a', true, 'Orchard');
    await settle();
    going[0]!.no();
    await settle();
    expect(marks.seen({ key: 's:a/1/1' })).toBe(true);
  });
});

describe('Undo asks the server to give back what the press wrote over', () => {
  it('for a mark on a show, not a mark the other way', async () => {
    setSeen('s:a', true, 'Orchard');
    await settle();
    going[0]!.yes();
    await settle();
    press();
    await settle();
    expect(api.undo).toHaveBeenCalledExactlyOnceWith('s1');
    expect(later.setSeen).toHaveBeenCalledTimes(1);
    going[1]!.yes();
    await settle();
    expect(marks.over.has('seen/s:a'), 'what was said here gives way to the answer').toBe(false);
  });
  it('for many marks, a favorite taken off and a team unfollowed', async () => {
    for (const [make, id] of [
      [() => void setSeenAll(['s:a/1/1'], true, 'Marked.'), 'a1'],
      [() => marks.setFavorite('c:a', false, 'Lumen'), 'f1'],
      [() => marks.setListed('m:a', false, 'Harbor'), 'w1'],
      [() => setFollow('t:a', false, 'Ravens'), 't1'],
    ] as const) {
      vi.mocked(api.undo).mockClear();
      notices.items = [];
      make();
      await settle();
      going.at(-1)!.yes();
      await settle();
      press();
      await settle();
      expect(api.undo, id).toHaveBeenCalledExactlyOnceWith(id);
    }
  });
});

describe('something taken away, told when Undo has passed', () => {
  const list = { id: 'list:1', name: 'Night' } as Scope;
  it('says what is about to happen, and its Undo is gone when the server is told', async () => {
    const sent = vi.spyOn(later, 'removeList').mockImplementation(held('removed'));
    vi.spyOn(api, 'library').mockResolvedValue({ lists: [list] } as Library); // looked at once more before it is sent
    removeList(list);
    expect(said()).toEqual(['Deleting the list Night.']);
    // Somebody reading it holds it on screen; the server is told all the same.
    notices.hold(notices.items[0]!.id);
    await vi.advanceTimersByTimeAsync(6200);
    expect(sent).toHaveBeenCalledOnce();
    expect(offered(), 'an Undo that could take nothing back').toEqual([]);
    going[0]!.no();
    await settle();
    expect(said()).toEqual(['Not removed.']);
    expect(marks.gone('list/list:1')).toBe(false);
  });
});
