import { flushSync } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { games } from '../guide/games.svelte';
import { actsOf, programs } from '../guide/programs.svelte';
import { renameList, setInList } from '../guide/scopes.svelte';
import { houseSettings } from '../house/settings.svelte';
import { toldRecording } from '../record';
import { setTaste } from '../taste/say';
import { editList, removeProgress, setFollow, setHidden, setPrefs, setSeen } from './acts';
import { clearCache, invalidate, resource } from './cache.svelte';
import { api, ApiError } from './client';
import { later } from './later';
import { data } from './resources';
import { DEFAULT_PREFS, marks, notices, session, wire } from './stores.svelte';
import { remove } from './turns';
import type * as T from './types';

/**
 * What is pressed here is laid over what the server says only until the server has answered and been read again. Then
 * the server counts again, also when another device has changed the same thing since. And what was said of a press goes
 * with the next press on the same thing.
 */

/** The stream of events, as the server would send them. */
class Stream {
  static OPEN = 1;
  static CLOSED = 2;
  static last: Stream;
  readyState = 1;
  onerror: (() => void) | null = null;
  #on = new Map<string, (e: MessageEvent) => void>();
  constructor() {
    Stream.last = this;
  }
  addEventListener(name: string, fn: (e: MessageEvent) => void): void {
    this.#on.set(name, fn);
  }
  send(name: string, data: unknown): void {
    this.#on.get(name)?.({ data: JSON.stringify(data) } as MessageEvent);
  }
  close(): void {}
}

const settle = () => vi.advanceTimersByTimeAsync(0);
/** Lets what is on its way arrive and be read again. */
async function arrive(): Promise<void> {
  for (let i = 0; i < 5; i++) await settle();
  flushSync();
}
/** Another device changed something, and this one is told. */
async function changed(what: string, key?: string): Promise<void> {
  Stream.last.send('changed', { what, key });
  await arrive();
}
/** The connection drops, and what happens meanwhile is never told. */
async function reconnect(): Promise<void> {
  Stream.last.send('hello', { now: 1_800_000_000 });
  Stream.last.onerror!();
  await vi.advanceTimersByTimeAsync(2000);
  Stream.last.send('hello', { now: 1_800_000_000 });
  await arrive();
}

const said = () => notices.items.map((n) => n.say);
const offered = () => notices.items.filter((n) => n.action).map((n) => n.say);
let stop: (() => void)[] = [];
/** As a page that shows it does: what is watched is read again when it is old. */
function watch(read: () => unknown): void {
  stop.push(
    $effect.root(() => {
      $effect(() => void read());
    }),
  );
  flushSync();
}

/** What the server has of recordings, and of the games' marks of them. */
let booked: T.Recording[];
let nextId: number;
const game = { key: 'e:derby', title: 'Harbor Derby', begins: 2_000_000_000, ends: 2_000_007_200, feeds: [] };
const asked = () => ({ ...game, record: booked.some((r) => r.card.title === game.title) }) as unknown as T.EventCard;
const booking = (title: string, start: number, channel = 'c:a'): T.Recording =>
  ({
    id: ++nextId,
    channel,
    start,
    // A game is booked to its end.
    stop: title === game.title ? game.ends : start + 3600,
    state: 'scheduled',
    card: { key: `r:${nextId}`, title },
  }) as unknown as T.Recording;

/** What an addition is answered with, and the preferences the server has. */
let answers: { add: string; boot: T.Prefs };

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal('EventSource', Stream);
  booked = [];
  nextId = 0;
  answers = { add: 'press', boot: { ...DEFAULT_PREFS } };
  const put = async () => ({ undo: answers.add });
  vi.spyOn(api, 'setFavorite').mockImplementation(put);
  vi.spyOn(api, 'setWatchlist').mockImplementation(put);
  vi.spyOn(api, 'remind').mockImplementation(put);
  vi.spyOn(api, 'forgetReminder').mockResolvedValue(undefined);
  vi.spyOn(api, 'unfavorite').mockResolvedValue({ undo: 'off' });
  vi.spyOn(api, 'unlist').mockResolvedValue({ undo: 'off' });
  vi.spyOn(api, 'undo').mockResolvedValue(undefined);
  vi.spyOn(later, 'hide').mockImplementation(put);
  vi.spyOn(later, 'saveProgram').mockImplementation(put);
  vi.spyOn(later, 'removeProgram').mockResolvedValue({ undo: 'off' });
  vi.spyOn(later, 'setSeen').mockResolvedValue({ undo: 'seen' });
  vi.spyOn(later, 'setFollow').mockResolvedValue(undefined);
  vi.spyOn(later, 'unfollow').mockResolvedValue({ undo: 'follow' });
  vi.spyOn(later, 'forgetProgress').mockResolvedValue(undefined);
  vi.spyOn(later, 'removeRecording').mockImplementation(async (id) => {
    booked = booked.filter((r) => r.id !== id);
  });
  vi.spyOn(later, 'record').mockImplementation(async (r) => {
    const made = booking(r.title, r.start, r.channel);
    booked = [...booked, made];
    return made;
  });
  vi.spyOn(api, 'recordings').mockImplementation(async () => structuredClone(booked));
  vi.spyOn(api, 'events').mockImplementation(async () => ({ events: [asked()], sports: [] }) as unknown as T.Events);
  vi.spyOn(api, 'library').mockResolvedValue({
    programs: [],
    lists: [],
    teams: [],
    favorites: [],
    watchlist: [],
  } as unknown as T.Library);
  vi.spyOn(api, 'boot').mockImplementation(
    async () =>
      ({
        state: 'ready',
        build: 'test',
        now: 1_800_000_000,
        screen: { id: 's1', name: 'Desk' },
        catalog: {},
        prefs: answers.boot,
      }) as unknown as T.Boot,
  );
  marks.clear();
  notices.items = [];
  stop = [wire()];
});
afterEach(async () => {
  await vi.advanceTimersByTimeAsync(20_000);
  stop.forEach((off) => off());
  const { events } = await import('./events.svelte');
  events.stop();
  clearCache();
  session.boot = undefined;
  session.prefs = DEFAULT_PREFS;
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

/** Listens to the server from here on. */
async function listen(): Promise<void> {
  const { events } = await import('./events.svelte');
  events.start();
}

describe('what was pressed here gives way to what another device did since', () => {
  it('for a game that was recorded and canceled, then booked elsewhere', async () => {
    await listen();
    watch(() => data.recordings().data);
    watch(() => data.events().data);
    await arrive();
    const shown = () => data.events().data!.events[0]!;
    void games.record(shown(), true);
    await arrive();
    void games.record(shown(), false);
    await arrive();
    expect(games.records(shown())).toBe(false);

    booked = [booking(game.title, game.begins)]; // the phone
    await changed('recordings');
    expect(games.records(shown()), 'the phone booked it').toBe(true);
    expect(games.recordState(shown())).toBe('scheduled');
  });

  it('for a game, only once the server has been read again', async () => {
    await listen();
    watch(() => data.recordings().data);
    watch(() => data.events().data);
    await arrive();
    booked = [booking(game.title, game.begins)];
    await changed('recordings');
    const shown = () => data.events().data!.events[0]!;
    vi.mocked(api.events).mockRejectedValueOnce(new ApiError(0, 'unreachable', 'No answer.'));
    void games.record(shown(), false);
    await arrive();
    expect(games.records(shown()), 'the old answer is not believed over the press').toBe(false);
    void invalidate('events');
    await arrive();
    booked = [booking(game.title, game.begins)];
    await changed('recordings');
    expect(games.records(shown())).toBe(true);
  });

  it('for a program recorded here and canceled elsewhere', async () => {
    await listen();
    watch(() => data.recordings().data);
    const on = { key: 'c:a', name: 'Lumen' };
    const p = { s: 2_000_000_000, e: 2_000_003_600, t: 'Mirror' };
    void programs().record(on, p);
    await arrive();
    expect(programs().records(on.key, p)).toBe(true);
    booked = [];
    await changed('recordings');
    expect(programs().records(on.key, p)).toBe(false);
  });

  it('for a program taken off the watchlist on its own sheet, which still says it is on it', async () => {
    const on = { key: 'c:a', name: 'Lumen' };
    const p = { s: 2_000_000_000, e: 2_000_003_600, t: 'Mirror' };
    void programs().save(on, p, false);
    await arrive();
    const act = actsOf(on, p, 1_800_000_000, undefined, { saved: true, savable: true }).find((a) => a.id === 'save');
    expect(act?.label).toBe('Add to watchlist');
  });

  const kinds: [string, () => unknown, () => boolean, string, string][] = [
    ['a favorite', () => marks.setFavorite('c:a', true), () => marks.fav({ key: 'c:a' }), 'favorites', 'c:a'],
    ['the watchlist', () => marks.setListed('m:a', true), () => marks.listed({ key: 'm:a' }), 'watchlist', 'm:a'],
    [
      'a reminder',
      () => marks.setReminder('c:a@1', { channel: 'c:a', start: 1, title: 'Mirror', before: 5 }),
      () => marks.reminded('c:a@1'),
      'reminders',
      'c:a@1',
    ],
    ['a followed team', () => setFollow('t:a', true), () => marks.followed('t:a'), 'follows', 't:a'],
    ['a hidden channel', () => setHidden('c:a'), () => marks.hidden('c:a'), 'hidden', 'c:a'],
    ['a watched mark', () => setSeen('m:a', true), () => marks.seen({ key: 'm:a' }), 'seen', 'm:a'],
    [
      'a rating',
      () => {
        vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response('{"undo":"t"}'));
        return setTaste({ key: 'm:a', title: 'Harbor' }, 'more');
      },
      () => marks.taste({ key: 'm:a' }) === 'more',
      'taste',
      'm:a',
    ],
  ];
  for (const [what, press, mine, event, key] of kinds) {
    it(`for ${what}, when it is told`, async () => {
      await listen();
      void press();
      await arrive();
      expect(mine()).toBe(true);
      await changed(event, key);
      expect(mine(), 'the answer on screen says it is not so').toBe(false);
    });
    it(`for ${what}, when the telling was lost with the connection`, async () => {
      await listen();
      void press();
      await arrive();
      await reconnect();
      expect(mine()).toBe(false);
    });
  }

  it('for an episode marked here, when the whole show was marked elsewhere', async () => {
    await listen();
    setSeen('s:a/1/2', true);
    await arrive();
    await changed('seen', 's:a');
    expect(marks.seen({ key: 's:a/1/2', seen: false })).toBe(false);
  });

  it('for a show marked here, when one of its episodes was marked elsewhere', async () => {
    await listen();
    setSeen('s:a', true);
    await arrive();
    await changed('seen', 's:a/1/2');
    expect(marks.seen({ key: 's:a/1/2', seen: false })).toBe(false);
  });

  it('but not while the press is still on its way', async () => {
    await listen();
    let answer!: (a: T.Undoable) => void;
    vi.mocked(api.setFavorite).mockReturnValue(new Promise((done) => (answer = done)));
    marks.setFavorite('c:a', true);
    await settle();
    await changed('favorites');
    expect(marks.fav({ key: 'c:a' })).toBe(true);
    answer({ undo: 'press' });
    await arrive();
  });

  it('for something taken out of Continue watching and watched again elsewhere', async () => {
    await listen();
    removeProgress('m:a', 'Harbor');
    await vi.advanceTimersByTimeAsync(7000);
    expect(marks.removed('m:a')).toBe(true);
    await reconnect();
    expect(marks.removed('m:a'), 'the server lists it again').toBe(false);
  });

  it('for a list of channels', async () => {
    await listen();
    let server: T.Scope[] = [{ id: 'list:1', name: 'Kitchen', kind: 'personal', count: 0, keys: [] }];
    vi.spyOn(api, 'lists').mockImplementation(async () => structuredClone(server));
    vi.spyOn(later, 'editList').mockImplementation(async (_, edit) => {
      const keys = edit(server[0]!).keys!;
      server = [{ ...server[0]!, count: keys.length, keys }];
      return server[0]!;
    });
    watch(() => data.lists().data);
    await arrive();
    void setInList(data.lists().data![0]!, 'c:a', true);
    await arrive();
    server = [{ ...server[0]!, count: 1, keys: ['c:b'] }];
    await changed('lists');
    expect(data.lists().data![0]!.keys).toEqual(['c:b']);
  });

  it('for a preference', async () => {
    await listen();
    vi.spyOn(later, 'savePrefs').mockImplementation(async (p) => ({ ...DEFAULT_PREFS, ...p }));
    void setPrefs({ autoNext: false });
    await arrive();
    expect(session.prefs.autoNext).toBe(false);
    answers.boot = { ...DEFAULT_PREFS, autoNext: true };
    await changed('prefs');
    expect(session.prefs.autoNext).toBe(true);
  });

  it('for a setting of the household', async () => {
    let server = { recordDays: 1 } as T.House;
    vi.spyOn(api, 'house').mockImplementation(async () => structuredClone(server));
    vi.spyOn(later, 'saveHouse').mockImplementation(async (h) => (server = { ...server, ...h }));
    watch(() => data.house().data);
    await arrive();
    void houseSettings.set({ recordDays: 2 });
    await arrive();
    server = { recordDays: 3 } as T.House;
    void invalidate('house');
    await arrive();
    expect(houseSettings.now?.recordDays).toBe(3);
  });
});

/**
 * The player's card and a row of the list over the picture are not read again: what was pressed here may not fall back to
 * what they said before the press.
 */
describe('a card held since before the press', () => {
  /** What the server has: favorites, the watchlist and the teams followed. */
  let has: Set<string>;
  beforeEach(() => {
    has = new Set();
    const list = (start: string) => [...has].filter((k) => k.startsWith(start)).map((key) => ({ key }));
    vi.mocked(api.library).mockImplementation(
      async () =>
        ({
          favorites: list('c:'),
          watchlist: list('m:'),
          programs: [],
          teams: list('t:'),
          lists: [],
        }) as unknown as T.Library,
    );
    const add = async (key: string) => (has.add(key), { undo: 'press' });
    vi.mocked(api.setFavorite).mockImplementation(add);
    vi.mocked(api.setWatchlist).mockImplementation(add);
    vi.mocked(later.setFollow).mockImplementation(async (key) => void has.add(key));
  });

  const held: [string, () => unknown, () => boolean, string, string][] = (() => {
    // As they were read, before anything was pressed.
    const channel = { key: 'c:a', fav: false };
    const film = { key: 'm:a', listed: false };
    return [
      ['a favorite', () => marks.setFavorite('c:a', true), () => marks.fav(channel), 'favorites', 'c:a'],
      ['the watchlist', () => marks.setListed('m:a', true), () => marks.listed(film), 'watchlist', 'm:a'],
      ['a followed team', () => setFollow('t:a', true), () => marks.followed('t:a', false), 'follows', 't:a'],
    ];
  })();
  for (const [what, press, shown, event, key] of held) {
    it(`keeps ${what} until the server says it is gone`, async () => {
      await listen();
      void press();
      await arrive();
      await reconnect();
      expect(shown(), 'after a lost connection').toBe(true);
      await changed('all');
      expect(shown(), 'after a gap in what the server told').toBe(true);
      await changed(event); // as another tab of this browser says it: of no thing in particular
      expect(shown(), 'after another tab wrote').toBe(true);
      has.delete(key); // another device
      await changed(event, key);
      expect(shown()).toBe(false);
    });
  }

  it('does not silence a press that is still on its way', async () => {
    await listen();
    let answer!: (a: T.Undoable) => void;
    vi.mocked(api.setFavorite).mockImplementation((key) => {
      has.add(key);
      return new Promise((done) => (answer = done));
    });
    marks.setFavorite('c:a', true, 'Lumen');
    await arrive();
    await changed('favorites');
    answer({ undo: 'press' });
    await arrive();
    expect(offered()).toEqual(['Added Lumen to Favorites.']);
  });
});

describe('a newer press on a thing', () => {
  it('takes away what was said of the earlier one, and leaves what was said of others', async () => {
    marks.setListed('m:b', true, 'Orchard');
    marks.setListed('m:a', true, 'Harbor');
    await arrive();
    marks.setListed('m:a', false, 'Harbor');
    await arrive();
    expect(said()).toEqual(['Added Orchard to your watchlist.', 'Removed Harbor from your watchlist.']);
  });

  it('does so at once, also when it has nothing to say itself', async () => {
    marks.setReminder('c:a@1', { channel: 'c:a', start: 1, title: 'Mirror', before: 5 }, 'Mirror');
    await arrive();
    expect(said()).toContain('Reminder set for Mirror.');
    marks.setReminder('c:a@1', null);
    await arrive();
    expect(said()).not.toContain('Reminder set for Mirror.');
  });

  it('takes away that a game will be recorded', async () => {
    watch(() => data.recordings().data);
    await arrive();
    void games.record(asked(), true);
    await arrive();
    expect(offered()).toEqual(['Added to your recordings.']);
    void games.record(asked(), false);
    await arrive();
    expect(said()).toEqual([]);
  });

  it('takes it away also when the recording is deleted from the list of them', async () => {
    const made = booking('Mirror', 2_000_000_000);
    toldRecording(made, () => undefined);
    remove({ id: `recording/${made.id}`, say: 'Deleting Mirror.', send: async () => undefined, stale: [] });
    expect(said()).toEqual(['Deleting Mirror.']);
  });

  it('leaves what was said of a channel taken off a list, when the list is written for something else', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => new Response('{}'));
    const list: T.Scope = { id: 'list:1', name: 'Kitchen', kind: 'personal', count: 1, keys: ['c:b'] };
    vi.spyOn(api, 'lists').mockResolvedValue([list]);
    const removed = 'Removed Alpha from Kitchen.';
    notices.say(removed, { about: ['list/list:1/c:a'], action: { label: 'Undo', run: () => undefined } });

    const to = (keys: string[], speaks?: string[]) => void editList(list, () => ({ keys }), speaks);
    to(['c:b', 'c:c'], ['list/list:1/c:c']); // another channel is added
    await arrive();
    expect(said(), 'another channel added').toContain(removed);
    to(['c:c', 'c:b']);
    await arrive();
    expect(said(), 'a new order').toContain(removed);
    void renameList(list.id, 'Den');
    await arrive();
    expect(said(), 'a new name').toContain(removed);

    void setInList(list, 'c:a', true); // the channel itself again
    await arrive();
    expect(said()).not.toContain(removed);
  });

  it('takes away that something is being removed, once it is played again', () => {
    removeProgress('m:a', 'Harbor');
    marks.resumed('m:a');
    expect(said()).toEqual([]);
  });
});

describe('a press that put nothing there', () => {
  const adds: [string, () => unknown, string][] = [
    ['a favorite', () => marks.setFavorite('c:a', true, 'Lumen'), 'Added Lumen to Favorites.'],
    ['the watchlist', () => marks.setListed('m:a', true, 'Harbor'), 'Added Harbor to your watchlist.'],
    ['a hidden channel', () => setHidden('c:a', 'Lumen'), 'Lumen is hidden. Search still finds it.'],
    [
      'a reminder',
      () => marks.setReminder('c:a@1', { channel: 'c:a', start: 1, title: 'Mirror', before: 5 }, 'Mirror'),
      'Reminder set for Mirror.',
    ],
    [
      'a saved program',
      () => programs().save({ key: 'c:a', name: 'Lumen' }, { s: 1, e: 2, t: 'Mirror' }, true),
      'Added Mirror to your watchlist.',
    ],
  ];
  for (const [what, press, words] of adds) {
    it(`offers no Undo of ${what}`, async () => {
      answers.add = '';
      void press();
      await arrive();
      expect(said()).toContain(words);
      expect(offered()).not.toContain(words);
    });
    it(`takes back with Undo only what this press did: ${what}`, async () => {
      void press();
      await arrive();
      notices.items.find((n) => n.say === words)!.action!.run();
      await arrive();
      expect(api.undo).toHaveBeenCalledWith('press');
      expect(api.unfavorite).not.toHaveBeenCalled();
      expect(api.unlist).not.toHaveBeenCalled();
      expect(later.removeProgram).not.toHaveBeenCalled();
      expect(api.forgetReminder).not.toHaveBeenCalled();
    });
  }
});

describe('an answer marked as old', () => {
  it('is said to be read again only once a read has landed', async () => {
    let answer: 'fails' | 'lands' = 'lands';
    const r = resource('probe', async () => {
      if (answer === 'fails') throw new ApiError(0, 'unreachable', 'No answer.');
      return 1;
    });
    watch(() => r.data);
    await arrive();
    let read = false;
    answer = 'fails';
    void invalidate('probe').then(() => (read = true));
    await arrive();
    expect(read).toBe(false);
    answer = 'lands';
    await r.refresh();
    await arrive();
    expect(read).toBe(true);
  });
});
