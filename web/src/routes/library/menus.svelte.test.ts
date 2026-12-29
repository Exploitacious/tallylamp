// @vitest-environment happy-dom
/**
 * A menu that stays open while things change elsewhere: what its lines do is what their words said when it opened, to
 * those things and in that version, or it closes and says why.
 */
import { flushSync, mount, tick, unmount, type Component } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { router } from '../../router';
import { clearCache, invalidate } from '../../lib/api/cache.svelte';
import { api } from '../../lib/api/client';
import { later, laterData } from '../../lib/api/later';
import { data } from '../../lib/api/resources';
import { house, marks, notices, STALE } from '../../lib/api/stores.svelte';
import type * as T from '../../lib/api/types';
import { menu } from '../../lib/ui';
import { bindMenus } from '../../lib/ui/menu.svelte';
import MenuHost from '../../lib/ui/MenuHost.svelte';
import type { Group } from '../../lib/series/shelf';
import Rail from '../../guide/Rail.svelte';
import Groups from '../settings/channels/Groups.svelte';
import Screens from '../settings/Screens.svelte';
import Favorites from './Favorites.svelte';
import OneSeries from './OneSeries.svelte';
import { recordingMenu } from './recordings';
import Watchlist from './Watchlist.svelte';

async function settle() {
  for (let i = 0; i < 4; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, 0));
  }
  flushSync();
}
const made: object[] = [];
beforeEach(() => {
  document.body.innerHTML = '<main></main>';
  vi.stubGlobal('fetch', () => new Promise(() => undefined));
  // A press that leads to another page would get there under a later test, and close its menu.
  vi.spyOn(router, 'go').mockImplementation(() => undefined);
  made.push(mount(MenuHost, { target: document.body }));
});
afterEach(async () => {
  menu.close();
  await Promise.all(made.splice(0).map((m) => unmount(m)));
  // A closed menu steps back in the browser's history a moment later (router): not under the next test's menu.
  await new Promise((done) => setTimeout(done, 100));
  await settle();
  notices.items = [];
  marks.unsent.forEach((u) => clearTimeout(u.timer));
  marks.unsent.clear();
  marks.clear();
  clearCache();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});
const show = <P extends Record<string, unknown>>(page: Component<P>, props: P) => {
  made.push(mount(page, { target: document.querySelector('main')!, props }));
  flushSync();
};
const press = async (label: string) => {
  document.querySelector<HTMLButtonElement>(`[aria-label="${label}"]`)!.click();
  await settle();
};
const lines = () => menu.now?.items.flatMap((i) => (i ? [i.label] : []));
const choose = async (label: string) => {
  menu.choose(menu.now!.items.find((i) => i?.label === label)!);
  await settle();
  await marks.flush();
  await settle();
};
const said = () => notices.items.map((n) => n.say);

describe('the rule of a recording by time', () => {
  it('has one name in every menu', () => {
    const r = { id: 1, state: 'scheduled', card: { key: 'r:1', kind: 'recording', title: 'Lumen' } } as T.Recording;
    const named = (minutes: number) =>
      recordingMenu(r, { id: 2, title: 'Lumen', rule: { minutes } } as T.Series).flatMap((i) => (i ? [i.label] : []));
    expect(named(30)).toContain('Stop recording this time slot');
    expect(named(0)).toContain('Stop recording this series');
  });
});

describe('a word about a change that the server answers late', () => {
  const r = {
    id: 9,
    state: 'scheduled',
    card: { key: 'r:9', kind: 'recording', title: 'Night train' },
  } as T.Recording;
  async function change(then: () => void | Promise<void>) {
    let answer!: (now: T.Recording) => void;
    vi.spyOn(later, 'saveRecording').mockReturnValue(new Promise<T.Recording>((done) => (answer = done)));
    vi.spyOn(later, 'removeRecording').mockResolvedValue(undefined);
    const lines = recordingMenu(r).flatMap((i) => (i ? [i] : []));
    lines.find((i) => i.label === 'Record even if someone is watching')!.run!();
    await then();
    await settle();
    answer({ ...r, warn: true, say: 'It takes priority over what was streaming here.' });
    await settle();
  }

  it('is said when nothing else was pressed', async () => {
    await change(() => undefined);
    expect(said().join()).toContain('It takes priority');
  });

  it('does not follow a cancellation', async () => {
    await change(async () => {
      recordingMenu(r)
        .flatMap((i) => (i ? [i] : []))
        .find((i) => i.label === 'Cancel recording')!.run!();
      await settle();
    });
    expect(said().join()).not.toContain('It takes priority');
    expect(said().join()).toContain("won't be recorded");
  });
});

describe('the menu of a recorded show', () => {
  const episode = (id: number, seen: boolean, stamp = `made-${id}`): T.Recording => ({
    id,
    channel: 'c:a',
    start: 2_000_000_000 + id,
    stop: 2_000_001_000 + id,
    state: 'done',
    stamp,
    card: { key: `r:${id}`, kind: 'recording', title: 'Night train', seen },
  });
  const rule = (stamp: string) =>
    ({
      id: 7,
      title: 'Night train',
      card: {},
      rule: {},
      coming: [],
      leftOut: [],
      say: '',
      stamp,
    }) as unknown as T.Series;
  const group = (episodes: T.Recording[], stamp = 'rule-1'): Group => ({
    id: 's7',
    title: 'Night train',
    series: rule(stamp),
    channel: 'Lumen',
    episodes,
    unseen: 1,
    bytes: 0,
  });
  let sent: [number, string | undefined][];
  let props: { group: Group; seen: (r: T.Recording) => boolean };
  async function open(episodes: T.Recording[]) {
    sent = [];
    vi.spyOn(later, 'removeRecording').mockImplementation(async (id, stamp) => void sent.push([id, stamp]));
    const it = $state({ group: group(episodes), seen: (r: T.Recording) => !!r.card.seen });
    props = it;
    show(OneSeries, it);
    await press('More for Night train');
  }

  it('deletes the episode it counted, and not one that was watched since', async () => {
    await open([episode(1, true), episode(2, false)]);
    props.group = group([episode(1, true), episode(2, true)]);
    await settle();
    expect(lines()).toContain('Delete 1 watched episode');
    await choose('Delete 1 watched episode');
    expect(sent).toEqual([[1, 'made-1']]);
  });

  it('deletes in the version it was opened on, so that one changed since is refused', async () => {
    await open([episode(1, true)]);
    props.group = group([episode(1, true, 'protected')], 'rule-2');
    await settle();
    await choose('Delete 1 watched episode');
    expect(sent).toEqual([[1, 'made-1']]);
    const ended = vi.spyOn(later, 'endSeries').mockResolvedValue(undefined);
    await press('More for Night train');
    props.group = group([episode(1, true, 'protected')], 'rule-3');
    await settle();
    await choose('Stop recording this series');
    expect(ended.mock.calls[0]!.slice(0, 2)).toEqual([7, 'rule-2']);
  });

  it('closes and says so once the rule it would end is gone', async () => {
    laterData.series().put([rule('rule-1')]);
    await open([episode(1, false)]);
    laterData.series().put([]);
    await settle();
    expect(menu.now).toBeNull();
    expect(said()).toEqual(['The rule of Night train was ended meanwhile.']);
  });

  it('closes and says so once one that it counted is unwatched', async () => {
    await open([episode(1, true)]);
    props.group = group([episode(1, false)]);
    await settle();
    expect(menu.now).toBeNull();
    expect(said()).toEqual(['The watched episodes of Night train were changed meanwhile.']);
  });
});

describe('a channel list on its page', () => {
  const channel = (key: string) => ({ key, name: key.slice(2).toUpperCase(), number: 1, hue: 'news' });
  let there: T.Scope;
  let library: T.Library;
  async function open(keys: string[]) {
    there = { id: 'list:1', name: 'Evenings', kind: 'personal', count: keys.length, keys, stamp: 'one' };
    const read = () =>
      ({
        favorites: [],
        watchlist: [],
        programs: [],
        teams: [],
        recordings: [],
        lists: [structuredClone(there)],
      }) as unknown as T.Library;
    vi.spyOn(api, 'library').mockImplementation(async () => read());
    vi.spyOn(api, 'guide').mockImplementation(async () => {
      const channels = (there.keys ?? []).map(channel);
      return { total: channels.length, channels, rows: [] } as unknown as T.GuideWindow;
    });
    library = read();
    data.library().put(read());
    router.match = {
      name: 'library',
      params: { tab: 'favorites' },
      query: new URLSearchParams('list=list:1'),
    } as unknown as typeof router.match;
    const props = $state({ library });
    show(Favorites, props);
    await settle();
    return props;
  }
  /** Another device saved the list: the server says that lists have changed. */
  async function theirs(props: { library: T.Library }, more: Partial<T.Scope>) {
    there = { ...there, ...more, count: (more.keys ?? there.keys!).length };
    await invalidate(...STALE['lists']!);
    props.library = { ...props.library, lists: [structuredClone(there)] };
    await settle();
  }
  const rows = () => [...document.querySelectorAll('li[data-key]')].map((li) => li.getAttribute('data-key'));
  const number = () => document.querySelector('a[aria-current] .n')!.textContent;

  it('shows a channel put on it elsewhere, in its rows as in its number', async () => {
    const props = await open(['c:a']);
    expect([rows(), number()]).toEqual([['c:a'], '1']);
    await theirs(props, { keys: ['c:a', 'c:b'], stamp: 'two' });
    expect([rows(), number()]).toEqual([['c:a', 'c:b'], '2']);
  });

  it('is deleted in the version its menu was opened on', async () => {
    const props = await open(['c:a']);
    const sent = vi.spyOn(later, 'removeList').mockResolvedValue(undefined);
    await press('More for the list Evenings');
    await theirs(props, { name: 'Keep this', stamp: 'renamed' });
    await choose('Delete list');
    expect(sent).not.toHaveBeenCalled();
    expect(said()).toEqual(['Evenings was changed meanwhile, so it was not deleted.']);
  });

  it('closes the menu of a channel that was taken off it elsewhere', async () => {
    const props = await open(['c:a', 'c:b']);
    await press('More for B');
    expect(lines()).toContain('Remove from Evenings');
    await theirs(props, { keys: ['c:a'], stamp: 'two' });
    expect(menu.now).toBeNull();
    expect(said()).toEqual(['B is not on Evenings anymore.']);
  });

  it('counts and removes only those chosen that are still on it, and lets go of them with the list', async () => {
    const props = await open(['c:a', 'c:b']);
    const edit = vi.spyOn(later, 'editList').mockImplementation(async () => there);
    const button = (words: string) =>
      [...document.querySelectorAll('button')].find((b) => b.textContent!.trim() === words)!;
    button('Select multiple').click();
    await settle();
    button('Select all').click();
    await settle();
    await theirs(props, { keys: ['c:a'], stamp: 'two' });
    expect(document.querySelector('[role=toolbar]')!.textContent).toContain('1 channel selected');
    button('Remove').click();
    await settle();
    expect(said().join()).toBe('Removed A from Evenings.');
    expect(edit.mock.calls[0]![1]({ keys: ['c:a', 'c:b'] } as T.Scope).keys).toEqual(['c:b']);
    // The list itself goes elsewhere while channels are chosen: the page shows Favorites, and none are.
    await theirs(props, { keys: ['c:a', 'c:b'], stamp: 'three' });
    button('Select multiple').click();
    await settle();
    button('Select all').click();
    there = { ...there, id: 'list:2' };
    props.library = { ...props.library, lists: [] };
    await settle();
    expect(document.querySelector('[role=toolbar]')).toBeNull();
  });
});

describe('the menu that empties the watchlist', () => {
  const card = (key: string): T.Card => ({ key, kind: 'film', title: key, listed: true });
  it('closes once the watchlist is not what it counted', async () => {
    const empty = vi.spyOn(later, 'takeOff');
    const props = $state({ cards: [card('m:a')], programs: [] });
    show(Watchlist, props);
    [...document.querySelectorAll('button')].find((b) => b.textContent!.includes('Clear watchlist'))!.click();
    await settle();
    expect(lines()).toEqual(['1 movie', 'All items']);
    props.cards = [card('m:a'), card('m:b')];
    await settle();
    expect(menu.now).toBeNull();
    expect(said()).toEqual(['Your watchlist was changed meanwhile.']);
    expect(empty).not.toHaveBeenCalled();
  });

  it('sends the things it counted, and its Undo names that removal', async () => {
    const empty = vi.spyOn(later, 'takeOff').mockResolvedValue({ titles: 1, programs: 1, reminders: 0, undo: 'once' });
    const back = vi.spyOn(api, 'undo').mockResolvedValue(undefined);
    const saved = { key: 'c:a@9', channel: 'c:a', start: 9, stop: 10, state: 'coming', card: card('Gazette') };
    show(Watchlist, { cards: [card('m:a'), { ...card('s:b'), kind: 'show' }], programs: [saved] });
    const open = async () => {
      [...document.querySelectorAll('button')].find((b) => b.textContent!.includes('Clear watchlist'))!.click();
      await settle();
    };
    await open();
    await choose('1 movie');
    expect(empty.mock.lastCall![0]).toEqual({ titles: ['m:a'], programs: [] });
    expect(said()).toEqual(['Removed the movies from your watchlist.']);
    notices.items[0]!.action!.run();
    await settle();
    expect(back).toHaveBeenCalledWith('once');
    await open();
    await choose('All items');
    expect(empty.mock.lastCall![0]).toEqual({ titles: ['m:a', 's:b'], programs: ['c:a@9'] });
  });
});

describe("a recording's menu", () => {
  it('marks it as its line said, whatever was marked since', async () => {
    const send = vi.spyOn(later, 'setSeen').mockReturnValue(new Promise(() => undefined));
    const done = { id: 1, state: 'done', card: { key: 'r:1', kind: 'recording', title: 'Night train' } } as T.Recording;
    const line = recordingMenu(done).find((i) => i && i.label === 'Mark as watched')!;
    marks.over.set('seen/r:1', true);
    (line as { run: () => void }).run();
    await vi.waitFor(() => expect(send).toHaveBeenCalledWith('r:1', true));
  });
});

describe('a menu whose thing is deleted on another device', () => {
  const booked = {
    id: 1,
    state: 'scheduled',
    start: 2_000_000_000,
    stop: 2_000_001_000,
    card: { key: 'r:1', kind: 'recording', title: 'Night train' },
  } as T.Recording;
  const library = (recordings: T.Recording[]) => data.library().put({ recordings, lists: [] } as unknown as T.Library);
  const night = { id: 7, title: 'Night train', card: {}, rule: {}, coming: [], leftOut: [] } as unknown as T.Series;
  const scope = { id: 'list:1', name: 'Evenings', kind: 'personal', count: 0, keys: [] } as T.Scope;
  const kitchen = { id: 'g2', name: 'Kitchen', kind: 'house', count: 0 } as T.Group;
  const context = async (words: string) => {
    const on = [...document.querySelectorAll('button')].find((b) => b.textContent!.includes(words))!;
    on.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, clientX: 1, clientY: 1 }));
    await settle();
  };

  const cases: [string, () => unknown, () => unknown, string][] = [
    [
      "a recording's",
      () => (library([booked]), menu.open(recordingMenu(booked), { at: document.body })),
      () => library([]),
      'Night train was removed meanwhile.',
    ],
    [
      'the one of a recording that has begun since',
      () => (library([booked]), menu.open(recordingMenu(booked), { at: document.body })),
      () => library([{ ...booked, state: 'recording', since: 2_000_000_000 }]),
      'Night train was changed meanwhile.',
    ],
    [
      "the line of a recording's that ends its series",
      () => {
        library([booked]);
        laterData.series().put([night]);
        menu.open(recordingMenu(booked, night), { at: document.body });
      },
      () => laterData.series().put([]),
      'The rule of Night train was ended meanwhile.',
    ],
    [
      "a list's in the guide",
      async () => {
        data.scopes().put([scope]);
        unbind = bindMenus();
        show(Rail, { value: 'mine', onpick: () => undefined, onlist: () => undefined, ondrop: () => undefined });
        await context('Evenings');
      },
      () => data.scopes().put([]),
      'Evenings was deleted meanwhile.',
    ],
    [
      "a household group's",
      async () => {
        laterData.groups().put({ groups: [kitchen], rules: {} });
        show(Groups, {});
        await settle();
        await press('Edit Kitchen');
      },
      () => laterData.groups().put({ groups: [], rules: {} }),
      'Kitchen was deleted meanwhile.',
    ],
    [
      "a device's",
      async () => {
        house.screens = [{ id: 's2', name: 'Den TV', kind: 'tv' }] as T.Screen[];
        show(Screens, {});
        await press('More for Den TV');
      },
      () => (house.screens = []),
      'Den TV was signed out meanwhile.',
    ],
  ];
  let unbind: () => void = () => undefined;
  afterEach(() => {
    unbind();
    house.screens = [];
  });

  it.each(cases)('%s closes and says so', async (_name, open, gone, why) => {
    await open();
    await settle();
    expect(menu.now).not.toBeNull();
    gone();
    await settle();
    expect(menu.now).toBeNull();
    expect(said()).toEqual([why]);
  });

  it('closes the menu of a list on its page', async () => {
    router.match = {
      name: 'library',
      params: { tab: 'favorites' },
      query: new URLSearchParams('list=list:1'),
    } as unknown as typeof router.match;
    const props = $state({ library: { favorites: [], lists: [scope] } as unknown as T.Library });
    show(Favorites, props);
    await press('More for the list Evenings');
    expect(lines()).toEqual(['Rename', 'Delete list']);
    props.library = { favorites: [], lists: [] } as unknown as T.Library;
    await settle();
    expect(menu.now).toBeNull();
    expect(said()).toEqual(['Evenings was deleted meanwhile.']);
  });

  it('writes the age chosen, also where the tick is of before', async () => {
    const age = vi.spyOn(later, 'goAfter').mockReturnValue(new Promise(() => undefined));
    const done = { ...booked, state: 'done' } as T.Recording;
    library([done]);
    menu.open(recordingMenu(done), { at: document.body });
    await settle();
    await choose('Auto-delete');
    await settle();
    library([{ ...done, goAfter: 7 }]);
    await choose(menu.now!.items.find((i) => i?.checked)!.label);
    expect(age.mock.calls).toEqual([[1, 0]]);
  });
});
