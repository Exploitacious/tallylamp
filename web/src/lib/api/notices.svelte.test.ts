// @vitest-environment happy-dom
/**
 * A sentence with its Undo takes back only what its press made, and goes when that is gone, or was changed in another tab,
 * on another device or by another person. The echo of one's own press leaves it.
 */
import { flushSync, tick } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { change } from '../channels/edit';
import { games } from '../guide/games.svelte';
import { programs } from '../guide/programs.svelte';
import { read, standsWhile } from '../holds.svelte';
import { recent } from '../search/recent.svelte';
import { endSeries, recordingMenu, remove, removeAll } from '../../routes/library/recordings';
import { ask } from '../series/ask';
import { editList, removeList } from './acts';
import { clearCache } from './cache.svelte';
import { api, ApiError } from './client';
import { events } from './events.svelte';
import { later, laterData } from './later';
import { data } from './resources';
import { marks, notices, session, wire } from './stores.svelte';
import { tell } from './turns';
import type * as T from './types';

/** The clock as it is, also where a test has put its own in its place. */
const real = setTimeout;
async function settle() {
  for (let i = 0; i < 4; i++) {
    flushSync();
    await tick();
    await new Promise((done) => real(done, 0));
  }
  flushSync();
}
/** Another device changed something, and this one is told. */
async function elsewhere(what: string, key?: string) {
  events.tell('changed', { what, key });
  await settle();
}
const said = () => notices.items.map((n) => n.say);
const undo = () => notices.items.find((n) => n.action)?.action!.run();

const at = 2_000_000_000;
const on = { key: 'c:a', name: 'Lumen', catchup: 3 };
const p = { s: at, e: at + 3600, t: 'Porch Hour' };
const game = {
  key: 'e:comets-vipers',
  title: 'Comets at Vipers',
  feeds: [{ channel: 'c:a', source: 'live:1', label: 'Lumen' }],
  begins: at,
  ends: at + 7200,
} as T.EventCard;

/** What the server has. */
let booked: T.Recording[];
let next: number;
let removed: number[];
let stamps: (string | undefined)[];
let off: () => void;
const booking = (r: Partial<T.RecordRequest>, more: Partial<T.Recording> = {}) => {
  const id = ++next;
  return {
    id,
    channel: r.channel,
    start: r.start,
    stop: r.stop,
    state: 'scheduled',
    ...(r.event ? { event: r.event } : {}),
    stamp: `made-${id}`,
    card: { key: `r:${id}`, kind: 'recording', title: r.title },
    ...more,
  } as T.Recording;
};

beforeEach(() => {
  booked = [];
  next = 0;
  removed = [];
  vi.spyOn(api, 'recordings').mockImplementation(async () => structuredClone(booked));
  vi.spyOn(api, 'library').mockResolvedValue({
    programs: [],
    watchlist: [],
    favorites: [],
    teams: [],
    lists: [],
  } as unknown as T.Library);
  vi.spyOn(api, 'events').mockResolvedValue({ events: [], sports: [] } as unknown as T.Events);
  vi.spyOn(later, 'record').mockImplementation(async (r) => {
    const made = booking(r);
    booked = [...booked, made];
    return made;
  });
  // As the server does it: compared and deleted in one step.
  stamps = [];
  vi.spyOn(later, 'removeRecording').mockImplementation(async (id, stamp) => {
    stamps.push(stamp);
    const now = booked.find((r) => r.id === id);
    if (now && typeof stamp === 'string' && now.stamp !== stamp)
      throw new ApiError(409, 'changed', `${now.card.title} was changed meanwhile.`);
    removed.push(id);
    booked = booked.filter((r) => r.id !== id);
  });
  off = wire();
});
afterEach(async () => {
  off();
  notices.items = [];
  marks.unsent.forEach((u) => clearTimeout(u.timer));
  marks.unsent.clear();
  marks.clear();
  clearCache();
  session.boot = undefined;
  await settle();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

const presses: [string, () => Promise<unknown>][] = [
  ['a game', () => games.record(game, true)],
  ['a program', () => programs().record(on, p)],
];

describe('the sentence about a recording', () => {
  for (const [what, press] of presses) {
    it(`of ${what} stays while the server says what the press made`, async () => {
      await press();
      await settle();
      await elsewhere('recordings'); // the echo of the press
      // What the recorder does by itself is no change.
      booked = [{ ...booked[0]!, state: 'recording', since: at }];
      await elsewhere('recordings');
      expect(notices.items.filter((n) => n.action)).toHaveLength(1);
    });
    it(`of ${what} goes once another device has canceled it, and booked it anew`, async () => {
      await press();
      await settle();
      expect(said()).toHaveLength(1);
      booked = [];
      await elsewhere('recordings');
      expect(said(), 'canceled').toEqual([]);
      booked = [booking({ channel: 'c:a', start: at, stop: at + 7200, title: 'Comets at Vipers' })];
      await elsewhere('recordings');
      expect(said()).toEqual([]);
    });
    it(`of ${what} takes back its own booking, not the one that stands in its place`, async () => {
      await press();
      await settle();
      const mine = booked[0]!.id;
      const { start, stop, channel, event, card } = booked[0]!;
      const theirs = booking({ start, stop, channel, title: card.title, ...(event ? { event } : {}) });
      booked = [theirs];
      data.recordings().put([theirs]); // read, and the sentence not yet gone: Undo is pressed in that moment
      undo();
      await settle();
      expect(removed).toEqual([mine]);
      expect(booked).toEqual([theirs]);
      expect(stamps, 'the Undo names what its press made').toEqual([`made-${mine}`]);
    });
    it(`of ${what} takes nothing back once somebody has changed it, also before that is heard of`, async () => {
      await press();
      await settle();
      booked = [{ ...booked[0]!, state: 'done', stamp: 'stopped and kept' }];
      undo();
      await settle();
      expect(removed).toEqual([]);
      expect(said().join()).toContain('was changed meanwhile.');
    });
  }
  for (const [what, to] of [
    ['somebody gave it priority', { must: true }],
    ['somebody moved its end', { stop: at + 60 }],
    ['it lost its time', { clash: 'Overlaps Late Watch' }],
    ['it was stopped and kept', { state: 'done' }],
    ['somebody made it part of a series', { series: 3, stamp: 'of a series' }],
  ] as const)
    it(`goes when ${what}`, async () => {
      await programs().record(on, p);
      await settle();
      booked = [{ ...booked[0]!, ...to }];
      await elsewhere('recordings');
      expect(said()).toEqual([]);
    });
});

describe('a removal that waits', () => {
  const press = async () => {
    booked = [booking({ channel: 'c:a', start: at, stop: at + 60, title: 'Mirror' })];
    data.recordings().put(structuredClone(booked));
    await remove(booked[0]!);
    await settle();
  };
  /** Somebody else changes what a person can change: the server gives it another stamp. */
  const change = (i = 0, more: Partial<T.Recording> = { keep: true }) =>
    (booked = booked.map((r, n) => (n === i ? { ...r, ...more, stamp: `${r.stamp} and on` } : r)));
  it('is sent with the stamp it was pressed on, when that is as it was', async () => {
    await press();
    booked = [{ ...booked[0]!, state: 'recording', since: at }]; // what time does
    await elsewhere('recordings');
    await marks.flush();
    expect(removed).toEqual([1]);
    expect(stamps).toEqual(['made-1']);
  });
  it('is never sent, and its sentence goes, once another device has deleted it', async () => {
    await press();
    booked = [];
    await elsewhere('recordings');
    expect(said()).toEqual([]);
    await marks.flush();
    expect(removed).toEqual([]);
  });
  it('goes as soon as a change by somebody is heard of', async () => {
    await press();
    change();
    await elsewhere('recordings');
    expect(said()).toEqual(['Mirror was changed meanwhile, so it was not deleted.']);
    expect(marks.gone('recording/1')).toBe(false);
    await marks.flush();
    expect(stamps, 'nothing was sent').toEqual([]);
  });
  for (const [when, read] of [
    ['is slow to answer', () => new Promise<T.Recording[]>(() => undefined)],
    ['cannot be read', () => Promise.reject(new ApiError(503, 'http_503', 'Try again.'))],
  ] as const)
    it(`is refused by the server where the list ${when}, and it comes back with its sentence`, async () => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      await press();
      vi.mocked(api.recordings).mockImplementation(read);
      change(); // and nobody has said so
      await vi.advanceTimersByTimeAsync(10_000);
      await settle();
      expect(removed).toEqual([]);
      expect(marks.gone('recording/1')).toBe(false);
      expect(said()).toEqual(['Mirror was changed meanwhile.']);
    });
  it('carries the stamp also where it is sent as the page is left', async () => {
    await press();
    change();
    dispatchEvent(new Event('pagehide'));
    await settle();
    dispatchEvent(new Event('pageshow'));
    expect(stamps).toEqual(['made-1']);
    expect(removed).toEqual([]);
  });
  it('is sent in its time when nothing was changed', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    await press();
    await vi.advanceTimersByTimeAsync(7000);
    await settle();
    expect(removed).toEqual([1]);
  });
  const episodes = async () => {
    booked = [1, 2, 3].map((n) => booking({ channel: 'c:a', start: at + n * 60, stop: at + n * 120, title: 'Mirror' }));
    data.recordings().put(structuredClone(booked));
    await removeAll(structuredClone(booked), 'Mirror');
    await settle();
  };
  it('of episodes keeps those that were changed, and says how many', async () => {
    await episodes();
    change(1);
    await elsewhere('recordings');
    expect(said(), 'the Undo still speaks of the others').toEqual(['Deleting 3 episodes of Mirror.']);
    await marks.flush();
    await settle();
    expect(removed.sort()).toEqual([1, 3]);
    expect(booked.map((r) => r.id)).toEqual([2]);
    expect(said()).toEqual(['1 episode of Mirror was changed meanwhile, so it was not deleted.']);
    expect([1, 2, 3].map((n) => marks.gone(`recording/${n}`))).toEqual([true, false, true]);
    expect(marks.gone('recording/1 recording/2 recording/3')).toBe(false);
  });
  it('of episodes goes once none of them is as it was, and says how many there were', async () => {
    await episodes();
    [0, 1, 2].forEach((i) => change(i));
    await elsewhere('recordings');
    expect(said()).toEqual(['3 episodes of Mirror were changed meanwhile, so they were not deleted.']);
    await marks.flush();
    expect(stamps).toEqual([]);
  });
  it('of one episode that was changed speaks of one', async () => {
    booked = [booking({ channel: 'c:a', start: at, stop: at + 60, title: 'Mirror' })];
    data.recordings().put(structuredClone(booked));
    await removeAll(structuredClone(booked), 'Mirror');
    await settle();
    change();
    await elsewhere('recordings');
    expect(said()).toEqual(['1 episode of Mirror was changed meanwhile, so it was not deleted.']);
  });
  it('of a series goes once its rule was changed, and is sent with its stamp', async () => {
    const series = { id: 7, title: 'Mirror', card: {}, rule: {}, stamp: 'rule-1' } as T.Series;
    let all = [series];
    vi.spyOn(later, 'series').mockImplementation(async () => structuredClone(all));
    const sent = vi.spyOn(later, 'endSeries').mockResolvedValue(undefined);
    laterData.series().put(structuredClone(all));
    await endSeries(series);
    await settle();
    all = [{ ...series, stamp: 'rule-2' }];
    await elsewhere('recordings'); // what the server says when a rule changes
    await laterData.series().refresh();
    await settle();
    expect(said()).toEqual(['The rule of Mirror was changed meanwhile, so it was not ended.']);
    await marks.flush();
    expect(sent).not.toHaveBeenCalled();
    await endSeries(all[0]!);
    await marks.flush();
    expect(sent).toHaveBeenCalledWith(7, 'rule-2', { keepalive: true });
  });
  it('of a list goes the same way, an empty one of the guide too', async () => {
    // The guide's rail names no channels: the stamp is all there is to go by.
    const list = { id: 'list:1', name: 'Sunday', count: 0, stamp: 'empty' } as T.Scope;
    let lists = [list];
    vi.mocked(api.library).mockImplementation(async () => structuredClone({ lists }) as unknown as T.Library);
    const sent = vi.spyOn(later, 'removeList').mockResolvedValue(undefined);
    data.library().put(structuredClone({ lists }) as unknown as T.Library);
    removeList(list);
    await settle();
    lists = [{ ...list, count: 1, stamp: 'one' }];
    await elsewhere('lists', 'list:1');
    expect(said()).toEqual(['Sunday was changed meanwhile, so it was not deleted.']);
    await marks.flush();
    expect(sent).not.toHaveBeenCalled();
    removeList(lists[0]!);
    await marks.flush();
    expect(sent).toHaveBeenCalledWith('list:1', 'one', { keepalive: true });
  });
});

/** What this screen changed itself is not somebody else's change, however long it takes to read it again. */
describe('a deletion pressed just after a change made here', () => {
  const never = () => new Promise<never>(() => undefined);
  /** The server answers the write when told to, and nothing that is read after it arrives. */
  const writes = (answer: () => unknown) => {
    let go!: () => void;
    const held = new Promise<void>((done) => (go = done));
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => {
      await held;
      return new Response(JSON.stringify(answer()));
    });
    return go;
  };

  let there: T.Scope;
  const shown = () => data.library().data!.lists[0]!;
  const list = () => {
    there = { id: 'list:1', name: 'Evenings', kind: 'personal', count: 2, keys: ['c:a', 'c:b'], stamp: 'two' };
    data.library().put({ lists: [structuredClone(there)] } as unknown as T.Library);
    vi.mocked(api.library).mockImplementation(never);
    vi.spyOn(api, 'lists').mockImplementation(async () => structuredClone([there]));
    const sent = vi.spyOn(later, 'removeList').mockResolvedValue(undefined);
    const release = writes(() => (there = { ...there, keys: ['c:a'], count: 1, stamp: 'one' }));
    const takeOff = () => void editList(shown(), ({ keys = [] }) => ({ keys: keys.filter((k) => k !== 'c:b') }));
    return { sent, release, takeOff };
  };
  const goes = async () => {
    await marks.flush();
    await settle();
  };

  it('of a list carries the stamp the write was answered with', async () => {
    const { sent, release, takeOff } = list();
    takeOff();
    release();
    await settle();
    removeList(shown());
    await goes();
    expect(sent.mock.calls[0]!.slice(0, 2)).toEqual(['list:1', 'one']);
  });
  it('of a list carries it also where the write is answered only after the press', async () => {
    const { sent, release, takeOff } = list();
    takeOff();
    await settle();
    removeList(shown());
    release();
    await settle();
    expect(said(), 'the Undo stays').toEqual(['Deleting the list Evenings.']);
    await goes();
    expect(sent.mock.calls[0]!.slice(0, 2)).toEqual(['list:1', 'one']);
  });
  it('of a list that somebody else changed before that write keeps the stamp it was pressed on', async () => {
    const { sent, release, takeOff } = list();
    there = { ...there, keys: ['c:a', 'c:b', 'c:x'], count: 3, stamp: 'theirs' }; // nobody has said so here
    takeOff();
    await settle();
    removeList(shown());
    release();
    await settle();
    await goes();
    expect(sent.mock.calls[0]!.slice(0, 2), 'which the server refuses').toEqual(['list:1', 'two']);
  });
  it('of a list is not moved along by a write made after the press, which keeps the list', async () => {
    const { sent, release, takeOff } = list();
    removeList(shown());
    takeOff();
    release();
    await settle();
    await goes();
    expect(said()).toEqual(['Evenings was changed meanwhile, so it was not deleted.']);
    expect(sent).not.toHaveBeenCalled();
  });

  const recording = () => {
    const made = booking({ channel: 'c:a', start: at, stop: at + 60, title: 'Mirror' }, { state: 'done' });
    booked = [made];
    data.recordings().put(structuredClone(booked));
    vi.mocked(api.recordings).mockImplementation(never);
    writes(() => (booked = [{ ...made, stamp: 'changed here' }])[0])();
  };
  for (const [what, write] of [
    ['protected it', () => ask.keep(1, true)],
    ['gave it a time to go', () => later.goAfter(1, 7)],
    ['gave it priority', () => later.saveRecording(1, {} as T.RecordRequest)],
    ['stopped and kept it', () => later.stopRecording(1)],
  ] as const)
    it(`of a recording goes through, once this screen has ${what}`, async () => {
      recording();
      await write();
      await remove(data.recordings().data![0]!);
      await goes();
      expect(removed).toEqual([1]);
      expect(stamps).toEqual(['changed here']);
    });

  it('of a recording goes through from a row of the library, and from a showing of its series', async () => {
    const made = booking({ channel: 'c:a', start: at, stop: at + 60, title: 'Mirror' });
    data.library().put({ recordings: [made], lists: [] } as unknown as T.Library);
    laterData.series().put([{ id: 7, coming: [made] } as unknown as T.Series]);
    vi.mocked(api.library).mockImplementation(never);
    writes(() => ({ ...made, stamp: 'changed here' }))();
    await ask.keep(made.id, true);
    expect(data.library().data!.recordings[0]!.stamp).toBe('changed here');
    expect(laterData.series().data![0]!.coming[0]!.stamp).toBe('changed here');
  });

  it('of a series carries the stamp of the rule as it was saved here, and of its showings', async () => {
    const made = booking({ channel: 'c:a', start: at, stop: at + 60, title: 'Mirror' });
    data.recordings().put([made]);
    const series = {
      id: 7,
      title: 'Mirror',
      card: {},
      rule: {},
      coming: [made],
      stamp: 'rule-1',
    } as unknown as T.Series;
    laterData.series().put([series]);
    writes(() => ({ ...series, stamp: 'rule-2', coming: [{ ...made, stamp: 'moved along' }] }))();
    await ask.add(series.rule);
    expect(laterData.series().data![0]!.stamp).toBe('rule-2');
    expect(data.recordings().data![0]!.stamp).toBe('moved along');
  });

  it('of a group carries the stamp of the name it was given here', async () => {
    const group = { id: 'house:1', name: 'Den', kind: 'house', count: 1, stamp: 'den' } as T.Group;
    laterData.groups().put({ groups: [group], rules: { by: 'ours' } });
    writes(() => ({ ...group, name: 'Kitchen', stamp: 'kitchen' }))();
    await later.changeGroup(group.id, { name: 'Kitchen' });
    expect(laterData.groups().data!.groups[0]!.stamp).toBe('kitchen');
  });
});

describe('the priority switch of a planned recording', () => {
  it('sends no hours of its own back: those may have been changed elsewhere', async () => {
    const made = booking({ channel: 'c:a', start: at, stop: at + 60, title: 'Mirror' });
    const sent = vi.spyOn(later, 'saveRecording').mockResolvedValue(made);
    const item = recordingMenu(made).find((i) => i && i.label === 'Record even if someone is watching');
    (item as { run: () => void }).run();
    await settle();
    expect(sent.mock.calls[0]![1]).toMatchObject({ start: 0, stop: 0, must: true });
  });
});

describe('what another screen changes of the same kind', () => {
  it('takes the sentence about a star once the server says otherwise, and not before', async () => {
    vi.spyOn(api, 'setFavorite').mockResolvedValue({ undo: 'x' });
    let favorites = [{ key: 'c:a' }];
    vi.mocked(api.library).mockImplementation(
      async () => ({ favorites, watchlist: [], programs: [], teams: [] }) as never,
    );
    marks.setFavorite('c:a', true, 'Lumen');
    await settle();
    await elsewhere('favorites', 'c:a');
    expect(said()).toEqual(['Added Lumen to Favorites.']);
    favorites = [];
    await elsewhere('favorites', 'c:a');
    expect(said()).toEqual([]);
  });
  it('takes the sentence about a reminder', async () => {
    vi.spyOn(api, 'remind').mockResolvedValue({ undo: 'x' });
    marks.setReminder('c:a@1', { channel: 'c:a', start: 1, title: 'Mirror', before: 5 }, 'Mirror');
    await settle();
    await elsewhere('reminders', 'c:b@2');
    expect(said()).toEqual(['Reminder set for Mirror.']);
    await elsewhere('reminders', 'c:a@1');
    expect(said()).toEqual([]);
  });
  it('takes the Undo of a channel list and of an emptied watchlist', async () => {
    tell('Removed Lumen from Sunday.', () => undefined, ['list/list:1/c:a']);
    tell('Removed all items from your watchlist.', () => undefined, ['emptied']);
    await elsewhere('lists', 'list:2');
    expect(said()).toHaveLength(2);
    await elsewhere('lists', 'list:1');
    await elsewhere('watchlist');
    expect(said()).toEqual([]);
  });
  it('takes the Undo of a channel edit once the channel is edited again', async () => {
    let edited: { card: { key: string } }[] = [];
    vi.spyOn(later, 'channelEdits').mockImplementation(async () => ({ channels: edited }) as never);
    const note = tell('Restored the defaults of Lumen.', () => undefined, ['channel/c:a']);
    standsWhile(note, () => read(laterData.channelEdits(), (now) => !now.channels.some((c) => c.card.key === 'c:a')));
    await settle();
    expect(said()).toHaveLength(1);
    edited = [{ card: { key: 'c:a' } }];
    vi.spyOn(later, 'changeChannel').mockResolvedValue({} as T.ChannelsChanged);
    await change('c:a', {}); // any press on channels makes the answers old, as news of one does
    await settle();
    expect(said()).not.toContain('Restored the defaults of Lumen.');
  });
});

describe('a recent search put back', () => {
  it('comes back alone, where it was', () => {
    recent.clear();
    for (const w of ['river', 'comets', 'harbor']) recent.add(w);
    recent.remove('comets');
    recent.remove('river');
    recent.add('lumen');
    recent.restore('comets', 1);
    expect(recent.list).toEqual(['lumen', 'comets', 'harbor']);
  });
});
