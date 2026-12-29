// @vitest-environment happy-dom
/**
 * Everything that needs something from the server, part by part: it shows that it loads, then why it did not come with "Try
 * again", and after that the thing.
 */
import { flushSync, mount, tick, unmount, type Component } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import ChangeSheet from './channel/ChangeSheet.svelte';
import GuideLine from './channel/GuideLine.svelte';
import PickChannel from './channel/PickChannel.svelte';
import SameAs from './channel/SameAs.svelte';
import GameSheet from './events/GameSheet.svelte';
import HouseSheet from './frame/HouseSheet.svelte';
import FrameLists from './frame/ListSheet.svelte';
import ListSheet from './guide/ListSheet.svelte';
import ProgramSheet from './guide/ProgramSheet.svelte';
import Rail from './guide/Rail.svelte';
import ScopeChips from './guide/ScopeChips.svelte';
import TvTop from './guide/TvTop.svelte';
import Reader from './guide/Reader.svelte';
import { data, notices, session, type Boot } from './lib/api';
import { clearCache } from './lib/api/cache.svelte';
import CityPicker from './lib/house/CityPicker.svelte';
import { lists } from './lib/lists.svelte';
import { part as load } from './lib/part';
import { push } from './lib/push.svelte';
import { player } from './lib/player';
import { router } from './router';
import Channel from './routes/Channel.svelte';
import Recordings from './routes/library/Recordings.svelte';
import About from './routes/settings/About.svelte';
import Changed from './routes/settings/channels/Changed.svelte';
import Many from './routes/settings/channels/Many.svelte';
import GuideLists from './routes/settings/GuideLists.svelte';
import Screens from './routes/settings/Screens.svelte';
import Favorites from './routes/setup/Favorites.svelte';
import Title from './routes/Title.svelte';
import CopySheet from './routes/titles/CopySheet.svelte';
import Landing from './routes/titles/Landing.svelte';
import SeriesSheet from './series/SeriesSheet.svelte';
import SubtitleSheet from './subtitles/SubtitleSheet.svelte';
import EpisodeList from './watch/EpisodeList.svelte';
import StripRow from './watch/StripRow.svelte';
import ThisScreen from './routes/settings/ThisScreen.svelte';
import Second from './watch/second/Picker.svelte';
import { stage } from './watch/stage.svelte';

async function settle(ms = 2) {
  for (let i = 0; i < 4; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, ms));
  }
  flushSync();
}

let close: () => void = () => undefined;
type Props = Record<string, unknown>;

interface Part {
  /** The question whose answer the part waits for. */
  ask: string;
  answer: unknown;
  /** What else it reads. */
  also?: Record<string, unknown>;
  open: () => unknown;
  /** What a person does before it asks. */
  does?: () => unknown;
  /** How it says that it loads, where that is in words. */
  loads?: string;
  /** How it names what did not come, where the words matter. */
  failed?: string;
  /** What is there once it was answered. */
  there: string | RegExp;
}

const up = <P extends Props>(it: Component<P>, props = {} as P) => {
  const made = mount(it, { target: document.querySelector('main')!, props });
  close = () => void unmount(made);
};
const nothing = () => undefined;
const click = (name: string) =>
  [...document.querySelectorAll('button')]
    .find((b) => (b.getAttribute('aria-label') ?? b.textContent!.trim()) === name)!
    .click();
async function type(label: string, to: string) {
  const l = [...document.querySelectorAll('label')].find((x) => x.textContent!.trim() === label)!;
  const f = document.getElementById(l.htmlFor) as HTMLInputElement;
  f.value = to;
  f.dispatchEvent(new Event('input', { bubbles: true }));
  await settle(60); // a search waits for the typing to stop
}

const channel = { card: { key: 'c:a', kind: 'channel', title: 'Lumen' }, channel: { variants: [] } };
const lumen = { key: 'c:a', kind: 'channel', title: 'Lumen' };
const found = { groups: [{ id: 'channels', cards: [{ key: 'c:b', kind: 'channel', title: 'Beacon Two' }] }] };
const scopes = [{ id: 'mine', name: 'My channels', kind: 'personal', count: 3 }];
const rule = { channel: 'c:a', title: 'Mirror', nights: [1], padStart: 1, padStop: 5 };
const seed = { series: { id: 7, title: 'Mirror', card: lumen, rule } };
const houseList = { groups: [{ id: 'g2', name: 'Sport', kind: 'house', count: 0, keys: [] }] };
const program = { s: 100, e: 200, t: 'Heron' };
const onNow = { s: 100, e: Math.floor(Date.now() / 1000) + 3600, t: 'Heron' };
/** A page as the router opens it. */
const at = (page: Component, params: Record<string, string>) => {
  router.match = { name: 'page', def: {} as never, params, query: new URLSearchParams() };
  return page;
};
const pointed = {
  index: 0,
  head: false,
  channel: { key: 'c:a', name: 'Lumen', number: 1, hue: 'news' },
  cell: { p: program, s: 100, e: 200 },
};

const PARTS: [string, Part][] = [
  [
    'the channel being edited',
    {
      ask: 'GET channels/c:a',
      answer: channel,
      also: { 'GET groups': houseList },
      open: () => up(ChangeSheet, { open: true, of: 'c:a' }),
      there: 'Listing times',
    },
  ],
  [
    'its household groups',
    {
      ask: 'GET groups',
      answer: houseList,
      also: { 'GET channels/c:a': channel },
      open: () => up(ChangeSheet, { open: true, of: 'c:a' }),
      there: 'Sport',
    },
  ],
  [
    'the search for a channel to copy from',
    {
      ask: 'GET search',
      answer: found,
      open: () => up(PickChannel, { label: 'Channel', onpick: nothing }),
      does: () => type('Channel', 'bea'),
      there: 'Beacon Two',
    },
  ],
  [
    'the search for a channel to merge with',
    {
      ask: 'GET search',
      answer: found,
      open: () => up(SameAs, { open: true, c: channel as never }),
      does: () => type('Channel', 'bea'),
      there: 'Beacon Two',
    },
  ],
  [
    'the search of the program guides',
    {
      ask: 'GET channels/c:a/guide',
      answer: [{ guide: 'g', id: 'x', channel: 'Lumen East', from: 'Free' }],
      open: () => up(GuideLine, { c: channel as never }),
      does: () => click('Change listings'),
      there: 'Lumen East',
    },
  ],
  [
    'what a series would record',
    {
      ask: 'POST series/try',
      answer: { rule, say: 'Recorded on Mondays.', coming: [], leftOut: [] },
      open: () => up(SeriesSheet, { seed: seed as never, onclose: nothing }),
      there: 'Recorded on Mondays.',
    },
  ],
  [
    'the search of the listings for a series',
    {
      ask: 'GET series/find',
      answer: { title: 'Mirror', shows: [{ title: 'Mirror Mirror', channel: lumen }] },
      open: () => up(SeriesSheet, { seed: { title: 'Mirror' }, onclose: nothing }),
      there: 'Mirror Mirror',
    },
  ],
  [
    'the search for its channel',
    {
      ask: 'GET search',
      answer: found,
      open: () => up(SeriesSheet, { seed: { clock: true }, onclose: nothing }),
      does: () => type('Channel', 'bea'),
      there: 'Beacon Two',
    },
  ],
  [
    'the subtitles of a movie',
    {
      ask: 'GET titles/t:1/subtitles',
      answer: { items: [], change: false, languages: [] },
      open: () => up(SubtitleSheet, { open: true, key: 't:1', title: 'Heron' }),
      there: 'No subtitles added.',
    },
  ],
  [
    'the other TV apps and the household password',
    {
      ask: 'GET house',
      answer: { names: [], source: {} },
      also: { 'GET screens': [], 'GET logs': [] },
      open: () => up(Screens),
      there: /No other TV apps yet[\s\S]*|Change household password[\s\S]*No other TV apps yet/,
    },
  ],
  [
    'the edited channels',
    { ask: 'GET channels/edits', answer: { channels: [] }, open: () => up(Changed), there: 'No edited channels' },
  ],
  [
    'the lists to pick channels from',
    {
      ask: 'GET scopes',
      answer: [{ id: 'all', name: 'All channels', kind: 'lineup', count: 3 }],
      also: { 'GET groups': houseList },
      open: () => up(Many),
      there: 'All channels',
    },
  ],
  [
    'the hidden groups',
    {
      ask: 'GET hidden',
      answer: { groups: [{ key: 'g', name: 'Radio', count: 2 }] },
      open: () => up(GuideLists),
      there: 'Radio',
    },
  ],
  [
    'the version',
    {
      ask: 'GET health',
      answer: { version: '1.2.3' },
      also: { 'GET boot': {} },
      open: () => up(About),
      loads: 'Loading the version',
      there: 'Version 1.2.3',
    },
  ],
  [
    'the channels of the first run',
    {
      ask: 'GET guide',
      answer: { channels: [{ key: 'c:a', name: 'Lumen' }], rows: [[]], total: 1 },
      open: () => {
        session.boot = { catalog: { channels: 3 } } as unknown as Boot;
        up(Favorites, { ondone: nothing });
      },
      there: 'Lumen',
    },
  ],
  [
    'the cities',
    {
      ask: 'GET house',
      answer: { markets: [], market: '' },
      open: () => up(CityPicker, { value: '', onchange: nothing }),
      there: /local stations|Channels are still loading/,
    },
  ],
  [
    'the channel lists of one channel',
    {
      ask: 'GET lists',
      answer: [{ id: 'list:1', name: 'Kitchen', kind: 'personal', count: 0, keys: [] }],
      open: () => up(ListSheet, { open: true, channel: { key: 'c:a', name: 'Lumen' } }),
      there: 'Kitchen',
    },
  ],
  [
    'the lists a channel can be added to',
    {
      ask: 'GET library',
      answer: { lists: [{ id: 'list:1', name: 'Kitchen', kind: 'personal', count: 0, keys: [] }] },
      open: () => {
        lists.adding = { keys: ['c:a'], what: 'Lumen' };
        up(FrameLists);
      },
      there: 'Kitchen',
    },
  ],
  [
    'the teams of a game',
    {
      ask: 'GET library',
      answer: { teams: [] },
      also: { 'GET recordings': [], 'GET reminders': [] },
      open: () => {
        const e = {
          key: 'e:1',
          title: 'Otters at Herons',
          begins: 0,
          ends: 0,
          feeds: [],
          home: { name: 'O', key: 'o' },
        };
        up(GameSheet, { open: true, game: { e } as never, among: [] });
      },
      there: 'Follow a team',
    },
  ],
  [
    'the lists of the guide',
    {
      ask: 'GET scopes',
      answer: scopes,
      open: () => up(Rail, { value: 'mine', onpick: nothing, onlist: nothing, ondrop: nothing }),
      there: 'My channels',
    },
  ],
  [
    'the lists over the guide',
    {
      ask: 'GET scopes',
      answer: scopes,
      open: () => up(ScopeChips, { value: 'mine', onpick: nothing }),
      there: 'My channels',
    },
  ],
  [
    'the episodes in the player',
    {
      ask: 'GET titles/t:1',
      answer: { seasons: [{ number: 1, episodes: [{ key: 't:1/1/1', number: 1, name: 'Pilot' }] }] },
      open: () => {
        player.card = { key: 't:1/1/1', kind: 'episode', title: 'Heron' };
        up(EpisodeList);
      },
      there: 'Pilot',
    },
  ],
  [
    'what can stand beside what plays',
    {
      ask: 'GET play/s1/beside',
      answer: { rows: [] },
      open: () => {
        player.session = { id: 's1' } as never;
        stage.panel = 'second';
        up(Second);
      },
      failed: "Couldn't load the videos you can add",
      there: 'Nothing else is available right now.',
    },
  ],
  [
    'the other devices in Activity',
    {
      ask: 'GET screens',
      answer: [{ id: 's2', name: 'Kitchen iPad', kind: 'tablet' }],
      open: () => up(HouseSheet, { open: true }),
      there: 'Kitchen iPad',
    },
  ],
  [
    'the ways to browse movies',
    {
      ask: 'GET browse/films',
      answer: { total: 3, cards: [], genres: [{ id: 'drama', name: 'Drama' }] },
      also: { 'GET shelves/films': [{ id: 'new', title: 'New', cards: [] }] },
      open: () => up(Landing, { shelf: 'films' as const }),
      there: 'Drama',
    },
  ],
  [
    'the series on the recordings page',
    {
      ask: 'GET series',
      answer: [],
      also: { 'GET house': { disk: {} } },
      open: () => up(Recordings, { recordings: [] }),
      there: 'No recordings',
    },
  ],
  [
    'the description of a program',
    {
      ask: 'GET channels/c:a/program',
      answer: { program: { s: 100 }, desc: 'A heron waits.', actions: [], channel: lumen },
      also: { 'GET recordings': [], 'GET reminders': [] },
      open: () => up(ProgramSheet, { open: true, of: { on: { key: 'c:a', name: 'Lumen' }, p: program } }),
      there: 'A heron waits.',
    },
  ],
  [
    'the description beside the guide',
    {
      ask: 'GET channels/c:a/program',
      answer: { program: { s: 100 }, desc: 'A heron waits.', actions: [], channel: lumen },
      also: { 'GET recordings': [], 'GET reminders': [] },
      open: () => up(Reader, { p: pointed, items: () => [], onopen: nothing }),
      there: 'A heron waits.',
    },
  ],
  [
    'the description on a channel',
    {
      ask: 'GET channels/c:a/program',
      answer: { program: { s: 100 }, desc: 'A heron waits.', actions: [], channel: lumen },
      also: { 'GET channels/c:a': { card: lumen, channel: { variants: [] }, schedule: [onNow] } },
      open: () => up(at(Channel, { key: 'c:a' })),
      there: 'A heron waits.',
    },
  ],
  [
    'the free space for recordings',
    {
      ask: 'GET house',
      answer: { disk: { freeBytes: 5e9 } },
      also: { 'GET series': [] },
      open: () => up(Recordings, { recordings: [] }),
      there: 'GB free',
    },
  ],
  [
    'the search for a title to merge with',
    {
      ask: 'GET search',
      answer: { groups: [{ id: 'films', cards: [{ key: 't:2', kind: 'film', title: 'Heron Two' }] }] },
      open: () =>
        up(CopySheet, {
          open: true,
          page: { title: { key: 't:1' }, card: { kind: 'film' }, copies: [{ source: 1, label: 'HD', rawName: 'H' }] },
          onplay: nothing,
        } as never),
      does: async () => {
        click('Merge with another movie');
        await settle();
        await type('Name', 'heron');
      },
      there: 'Heron Two',
    },
  ],
];

/** Answers the question that is waited for. Until then it is on its way. */
let answer: (r: Response) => void;
let asked = 0;

beforeEach(() => {
  document.body.innerHTML = '<main></main>';
  localStorage.clear(); // an answer kept from the part before would be shown at once
  asked = 0;
});
afterEach(async () => {
  close();
  stage.panel = '';
  lists.adding = undefined;
  player.card = undefined;
  player.session = undefined;
  session.boot = undefined;
  await new Promise((done) => setTimeout(done, 100));
  clearCache();
  router.match = null;
  vi.unstubAllGlobals();
});

const said = () => document.body.textContent!.replace(/\s+/g, ' ');
const skeleton = () => document.querySelector('span[aria-hidden=true]:is(.text, .cell, .tube)');
const again = () => [...document.querySelectorAll('button')].filter((b) => b.textContent!.trim() === 'Try again');

describe.each(PARTS)('%s', (_name, part) => {
  it('loads, says why it did not come, and is there after another try', async () => {
    vi.stubGlobal('fetch', async (url: string, o: RequestInit) => {
      const at = `${o.method} ${decodeURIComponent(url.replace(/^.*?api\//, '').replace(/\?.*$/, ''))}`;
      if (at === part.ask) {
        if (asked++) return new Response(JSON.stringify(part.answer));
        return new Promise<Response>((done) => (answer = done));
      }
      const also = part.also?.[at];
      return also ? new Response(JSON.stringify(also)) : new Promise(() => undefined);
    });
    await part.open();
    await settle();
    await part.does?.();
    await settle(60);
    if (part.loads) expect(said()).toContain(part.loads);
    else expect(skeleton(), 'it shows that it loads').not.toBeNull();
    answer(new Response('{"error":{"code":"starting","message":"The server is starting."}}', { status: 503 }));
    await settle();
    expect(said()).toContain('The server is starting.');
    if (part.failed) expect(said()).toContain(part.failed);
    expect(again().length, 'the way to ask again').toBeGreaterThan(0);
    again()[0]!.click();
    await settle(60);
    expect(said()).toMatch(part.there);
    expect(said()).not.toContain('The server is starting.');
  }, 20_000);
});

describe('what has no read of its own', () => {
  const server = (answers: Record<string, () => unknown>) =>
    vi.stubGlobal('fetch', async (url: string) => {
      const answer = answers[decodeURIComponent(url.replace(/^.*?api\//, '').replace(/\?.*$/, ''))]?.();
      return answer === undefined ? new Promise(() => undefined) : new Response(JSON.stringify(answer));
    });

  it('says why the guide on a TV has no description', async () => {
    vi.stubGlobal('fetch', async (url: string) =>
      url.includes('/program')
        ? new Response('{"error":{"code":"starting","message":"The server is starting."}}', { status: 503 })
        : new Promise(() => undefined),
    );
    up(TvTop, { p: pointed as never });
    await settle(60);
    expect(said()).toContain("Couldn't load the description. The server is starting.");
  });
  it('offers to ask again for a title that shows what was kept of it', async () => {
    let down = false;
    server({ 'titles/t:1': () => (down ? undefined : page) });
    const page = {
      title: { key: 't:1' },
      card: { key: 't:1', kind: 'film', title: 'Heron' },
      copies: [],
    };
    data.title('t:1').put(page as never);
    vi.stubGlobal(
      'fetch',
      async () => new Response('{"error":{"code":"x","message":"The server is starting."}}', { status: 503 }),
    );
    await data.title('t:1').refresh();
    down = false;
    up(at(Title, { key: 't:1' }));
    await settle();
    expect(said()).toContain('Showing the last saved details.');
    server({ 'titles/t:1': () => page });
    again()[0]!.click();
    await settle(60);
    expect(said()).not.toContain('Showing the last saved details.');
  });
  it("shows no other title's subtitles while this one's do not come", async () => {
    const item = { id: 1, name: 'Herons only', lang: 'en' };
    server({ 'titles/t:1/subtitles': () => ({ items: [item], change: false, languages: [] }) });
    const props = $state({ open: true, key: 't:1', title: 'Heron' });
    up(SubtitleSheet, props);
    await settle();
    expect(said()).toContain('Herons only');
    server({});
    props.key = 't:2';
    await settle();
    expect(said()).not.toContain('Herons only');
  });
  it("lets go of the last title's subtitles and search when they come late", async () => {
    const late: (() => void)[] = [];
    const item = { id: 1, name: 'Herons only', lang: 'en' };
    const offer = { id: 'o', name: 'Herons found', lang: 'en' };
    vi.stubGlobal('fetch', (url: string) => {
      if (!url.includes('t%3A1')) return new Promise(() => undefined);
      const answer = url.includes('/find')
        ? { items: [offer] }
        : { items: [item], change: true, find: true, languages: [] };
      return new Promise<Response>((done) => late.push(() => done(new Response(JSON.stringify(answer)))));
    });
    const props = $state({ open: true, key: 't:1', title: 'Heron' });
    up(SubtitleSheet, props);
    await settle();
    late.shift()!(); // the sheet of the first is there
    await settle();
    click('Search');
    props.open = false; // closed and opened again: one more reading is on its way, and the search
    await settle();
    props.open = true;
    await settle();
    expect(late).toHaveLength(2);
    props.key = 't:2';
    await settle();
    late.splice(0).forEach((answer) => answer());
    await settle();
    expect(said()).not.toContain('Herons only');
    expect(said()).not.toContain('Herons found');
  });
  it('asks again for a row of the channel list that did not come', async () => {
    const asked = vi.fn();
    up(StripRow, { of: undefined, current: false, tabindex: 0, onpress: nothing, failed: 'No answer.', again: asked });
    await settle();
    again();
    document.querySelector('button')!.click();
    expect(said()).toContain('No answer.');
    expect(asked).toHaveBeenCalledOnce();
  });
  it('asks on for episodes that are still on their way', async () => {
    let pending = true;
    server({
      'titles/t:1': () =>
        pending
          ? { pending, seasons: [] }
          : { seasons: [{ number: 1, episodes: [{ key: 't:1/1/1', number: 1, name: 'Pilot' }] }] },
    });
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'Date'] });
    player.card = { key: 't:1/1/1', kind: 'episode', title: 'Heron' };
    up(EpisodeList);
    await settle();
    expect(skeleton()).not.toBeNull();
    pending = false;
    vi.advanceTimersByTime(4000);
    await settle();
    vi.useRealTimers();
    expect(said()).toContain('Pilot');
  });
  it('says why notifications could not be checked, and checks again', async () => {
    const look = vi.spyOn(push, 'look').mockImplementation(async () => {
      await tick(); // the browser and the server are asked first
      push.lost = new Error('The server is starting.');
      return Promise.reject(push.lost);
    });
    server({});
    up(ThisScreen);
    await settle();
    expect(said()).toContain('The server is starting.');
    look.mockImplementation(async () => {
      push.lost = undefined;
      return (push.state = 'off');
    });
    again()[0]!.click();
    await settle();
    expect(said()).toContain('Allow background notifications');
    push.state = undefined;
    look.mockRestore();
  });
  it('says that a part of the app did not come, and lets go of what waited for it', async () => {
    vi.spyOn(console, 'warn').mockImplementation(() => undefined);
    const gone = vi.fn();
    const came = vi.fn();
    void load(() => Promise.reject(new Error('gone')), gone).then(came);
    await settle(200); // asked for once more after a moment
    expect(gone).toHaveBeenCalledOnce();
    expect(came).not.toHaveBeenCalled();
    expect(notices.items.map((n) => n.action?.label)).toEqual(['Load it again']);
    notices.items = [];
    vi.restoreAllMocks();
  });
});
