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
import { endSeries, remove, removeAll } from '../../routes/library/recordings';
import { removeList } from './acts';
import { clearCache } from './cache.svelte';
import { api } from './client';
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
  vi.spyOn(later, 'removeRecording').mockImplementation(async (id) => {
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
    });
  }
  for (const [what, to] of [
    ['somebody gave it priority', { must: true }],
    ['somebody moved its end', { stop: at + 60 }],
    ['it lost its time', { clash: 'Overlaps Late Watch' }],
    ['it was stopped and kept', { state: 'done' }],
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
  it('is sent when what it was pressed on is as it was', async () => {
    await press();
    await elsewhere('recordings');
    await marks.flush();
    expect(removed).toEqual([1]);
  });
  it('is never sent, and its sentence goes, once another device has deleted it', async () => {
    await press();
    booked = [];
    await elsewhere('recordings');
    expect(said()).toEqual([]);
    await marks.flush();
    expect(removed).toEqual([]);
  });
  it('leaves alone what somebody changed meanwhile, and says so', async () => {
    await press();
    booked = [{ ...booked[0]!, keep: true }];
    await elsewhere('recordings');
    expect(said()).toEqual(['Mirror was changed meanwhile, so it was not deleted.']);
    expect(marks.gone('recording/1')).toBe(false);
    await marks.flush();
    expect(removed).toEqual([]);
  });
  it('leaves it alone also where only the library had been read: its page brings the rows along', async () => {
    booked = [booking({ channel: 'c:a', start: at, stop: at + 60, title: 'Mirror' })];
    data.recordings().drop(); // opened by its address
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    await remove(structuredClone(booked[0]!));
    await settle();
    booked = [{ ...booked[0]!, must: true }];
    await elsewhere('recordings');
    expect(said()).toEqual(['Mirror was changed meanwhile, so it was not deleted.']);
    await vi.advanceTimersByTimeAsync(7000);
    expect(removed).toEqual([]);
  });
  it('looks once more before it is sent: the news of a change may be on its way', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    await press();
    booked = [{ ...booked[0]!, stop: at + 120 }]; // and nobody has said so
    await vi.advanceTimersByTimeAsync(7000);
    expect(removed).toEqual([]);
    expect(said()).toEqual(['Mirror was changed meanwhile, so it was not deleted.']);
  });
  it('is sent in its time when nothing was changed', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    await press();
    await vi.advanceTimersByTimeAsync(7000);
    await settle();
    expect(removed).toEqual([1]);
  });
  it('of episodes leaves them all once one of them was changed', async () => {
    booked = [1, 2].map((n) => booking({ channel: 'c:a', start: at + n * 60, stop: at + n * 120, title: 'Mirror' }));
    data.recordings().put(structuredClone(booked));
    await removeAll(structuredClone(booked), 'Mirror');
    await settle();
    booked = [booked[0]!, { ...booked[1]!, keep: true }];
    await elsewhere('recordings');
    expect(said()).toEqual(['An episode of Mirror was changed meanwhile, so none of them was deleted.']);
    await marks.flush();
    expect(removed).toEqual([]);
  });
  it('of a series is not sent once its rule was changed', async () => {
    const series = { id: 7, title: 'Mirror', card: {}, rule: { channel: 'c:a', title: 'Mirror' } } as T.Series;
    let all = [series];
    vi.spyOn(later, 'series').mockImplementation(async () => structuredClone(all));
    const sent = vi.spyOn(later, 'endSeries').mockResolvedValue(undefined);
    laterData.series().put(structuredClone(all));
    await endSeries(series);
    await settle();
    all = [{ ...series, rule: { ...series.rule, keep: 'last' } }];
    await elsewhere('series');
    await laterData.series().refresh();
    await settle();
    expect(said()).toEqual(['The rule of Mirror was changed meanwhile, so it was not ended.']);
    await marks.flush();
    expect(sent).not.toHaveBeenCalled();
  });
  it('of a list goes the same way', async () => {
    const list = { id: 'list:1', name: 'Sunday', keys: ['c:a'] } as T.Scope;
    let lists = [list];
    vi.mocked(api.library).mockImplementation(async () => ({ lists }) as unknown as T.Library);
    const sent = vi.spyOn(later, 'removeList').mockResolvedValue(undefined);
    data.library().put({ lists } as unknown as T.Library);
    removeList(list);
    await settle();
    lists = [{ ...list, keys: ['c:a', 'c:b'] }];
    await elsewhere('lists', 'list:1');
    expect(said()).toEqual(['Sunday was changed meanwhile, so it was not deleted.']);
    await marks.flush();
    expect(sent).not.toHaveBeenCalled();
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
