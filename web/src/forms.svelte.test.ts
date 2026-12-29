// @vitest-environment happy-dom
/**
 * Every form that changes something, field by field: each one alone, all of them together and none. What is sent is what was
 * changed and no more, and it is what the form says when it is opened again.
 */
import { flushSync, mount, tick, unmount, type Component } from 'svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import ChangeSheet from './channel/ChangeSheet.svelte';
import RecordByTime from './channel/RecordByTime.svelte';
import Variants from './channel/Variants.svelte';
import ListSheet from './guide/ListSheet.svelte';
import { data, DEFAULT_PREFS, house, session, type Boot, type Scope, type SeriesRule } from './lib/api';
import { setPrefs } from './lib/api/acts';
import { clearCache } from './lib/api/cache.svelte';
import { scopeMenu } from './lib/channels/scopeMenu';
import { houseSettings } from './lib/house/settings.svelte';
import { menu, type MenuItem, type MenuItems } from './lib/ui';
import { recordingMenu } from './routes/library/recordings';
import Connection from './routes/settings/Connection.svelte';
import Groups from './routes/settings/channels/Groups.svelte';
import Lineup from './routes/settings/Lineup.svelte';
import Online from './routes/settings/Online.svelte';
import PersonEditor from './routes/settings/PersonEditor.svelte';
import Screens from './routes/settings/Screens.svelte';
import ThisScreen from './routes/settings/ThisScreen.svelte';
import CopySheet from './routes/titles/CopySheet.svelte';
import SeriesSheet from './series/SeriesSheet.svelte';
import SubtitleSheet from './subtitles/SubtitleSheet.svelte';

// ---- a server that keeps what it is sent ----

type Body = Record<string, unknown>;
type Server = Record<string, (body: Body) => unknown>;
let server: Server = {};
let sent: [string, unknown][] = [];

/** Waited for: the answers, and the little waits some forms put before they ask. */
async function settle(ms = 2) {
  for (let i = 0; i < 4; i++) {
    flushSync();
    await tick();
    await new Promise((done) => setTimeout(done, ms));
  }
  flushSync();
}

let close: () => void = () => undefined;
async function open<P extends Record<string, unknown>>(it: Component<P>, props = {} as P) {
  const up = mount(it, { target: document.querySelector('main')!, props });
  close = () => void unmount(up);
  await settle();
}
async function shut() {
  menu.close();
  close();
  close = () => undefined;
  // A sheet that closes steps back in the browser's history a moment later (router, LAYER_GRACE).
  await new Promise((done) => setTimeout(done, 100));
  clearCache();
  await settle();
  document.body.innerHTML = '<main></main>';
}

beforeEach(() => {
  document.body.innerHTML = '<main></main>';
  server = {};
  sent = [];
  vi.stubGlobal('fetch', async (url: string, o: RequestInit) => {
    const at = `${o.method} ${decodeURIComponent(url.replace(/^.*?api\//, '').replace(/\?.*$/, ''))}`;
    const body = typeof o.body === 'string' ? (JSON.parse(o.body) as Body) : {};
    // What only asks is no write.
    if (o.method !== 'GET' && !/\/(try|preview|test)$/.test(at)) sent.push([at, body]);
    const answer = server[at]?.(body);
    // Nothing to answer with: it stays on its way.
    return answer === undefined ? new Promise(() => undefined) : new Response(JSON.stringify(answer));
  });
});
afterEach(async () => {
  await shut();
  session.boot = undefined;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

// ---- what a person does ----

const named = (e: Element) => e.getAttribute('aria-label') ?? e.textContent!.replace(/\s+/g, ' ').trim();
const buttons = (name: string) => [...document.querySelectorAll('button')].filter((b) => named(b) === name);
async function press(name: string) {
  const b = buttons(name)[0];
  if (!b) throw new Error(`no button "${name}"`);
  b.click();
  await settle();
}
const field = (label: string) => {
  const l = [...document.querySelectorAll('label')].find((x) => x.textContent!.trim() === label);
  if (!l) throw new Error(`no field "${label}"`);
  return document.getElementById(l.htmlFor) as HTMLInputElement;
};
const value = (label: string) => () => field(label).value;
async function type(label: string, to: string) {
  const f = field(label);
  f.value = to;
  f.dispatchEvent(new Event('input', { bubbles: true }));
  await settle();
}
const select = (label: string) =>
  [...document.querySelectorAll<HTMLButtonElement>('button[aria-haspopup=menu]')].find((b) =>
    b
      .getAttribute('aria-labelledby')
      ?.split(' ')
      .some((id) => document.getElementById(id)?.textContent!.trim() === label),
  )!;
const chosen = (label: string) => () => named(select(label).querySelector('[id$="-v"]')!);
async function item(name: string) {
  menu.now!.items.find((i) => i?.label === name)!.run!();
  menu.close();
  await settle();
}
async function pick(label: string, option: string) {
  select(label).click();
  await item(option);
}
const toggle = (label: string) =>
  [...document.querySelectorAll<HTMLElement>('[role=switch]')].find((s) => s.textContent!.includes(label))!;
const isOn = (label: string) => () => toggle(label).getAttribute('aria-checked')!;
async function flip(label: string) {
  toggle(label).click();
  await settle();
}
const stepped = (label: string) => () =>
  document.querySelector(`[aria-label="More: ${label}"]`)!.parentElement!.querySelector('output')!.textContent!;
/** The chips of a group that are chosen. */
const picked = (label: string) => () =>
  [...document.querySelector(`[role=group][aria-label="${label}"]`)!.querySelectorAll('[aria-pressed=true]')]
    .map(named)
    .join(' ');

// ---- the forms ----

interface Field {
  change: () => Promise<unknown>;
  /** What the server is told of it. */
  sends: Body;
  shows: () => string | null;
  from: string;
  to: string;
}
interface Form {
  /** A server with what the form begins with; what is written to it stays. */
  server: () => Server;
  open: () => Promise<void>;
  save: (changed: string[]) => Promise<unknown>;
  fields: Record<string, Field>;
  /** What is written when these were changed. */
  writes: (changed: string[], all: Body) => [string, unknown][];
}

/** The rule of one series, by the clock or of a show. */
function series(rule: SeriesRule, fields: Record<string, Field>): Form {
  const has = () => ({
    id: 7,
    title: rule.title,
    channel: 'c:a',
    channelName: 'Lumen',
    card: { key: 'c:a', kind: 'channel', title: 'Lumen' },
    say: '',
    coming: [],
    leftOut: [],
    rule: structuredClone(rule),
  });
  let now = has();
  return {
    server: () => {
      now = has();
      return {
        'GET series': () => [now],
        'PUT series/7': (body) => (now = { ...now, rule: body as unknown as SeriesRule }),
        'POST series/try': (body) => ({ rule: body, say: 'Recorded.', coming: [], leftOut: [] }),
      };
    },
    open: async () => {
      await open(SeriesSheet, { seed: { series: structuredClone(now) as never }, onclose: () => undefined });
      if (buttons('More options').length) await press('More options');
    },
    save: () => press('Save'),
    fields,
    writes: (changed, all) => (changed.length ? [['PUT series/7', { ...rule, ...all }]] : []),
  };
}
const nights = (from: string) => () =>
  [...document.querySelectorAll('[aria-label=Days] [aria-pressed=true]')].map(named).join(' ') || from;
const ruled = (extra: Record<string, Field> = {}): Record<string, Field> => ({
  days: {
    change: () => press('Fri'),
    sends: { nights: [3, 5] },
    shows: nights(''),
    from: 'Wed',
    to: 'Wed Fri',
  },
  keep: {
    change: () => pick('Keep episodes', 'Latest 5'),
    sends: { keep: 'last', keepN: 5 },
    shows: chosen('Keep episodes'),
    from: 'Keep all',
    to: 'Latest 5',
  },
  early: {
    change: () => press('More: Start early'),
    sends: { padStart: 2 },
    shows: stepped('Start early'),
    from: '1 minute',
    to: '2 minutes',
  },
  late: {
    change: () => press('More: End late'),
    sends: { padStop: 10 },
    shows: stepped('End late'),
    from: '5 minutes',
    to: '10 minutes',
  },
  priority: {
    change: () => flip('Record even if someone is watching'),
    sends: { must: true },
    shows: isOn('Record even if someone is watching'),
    from: 'false',
    to: 'true',
  },
  ...extra,
});

const WEEKLY: SeriesRule = {
  channel: 'c:a',
  title: 'Mirror',
  nights: [3],
  at: '18:00',
  minutes: 30,
  padStart: 1,
  padStop: 5,
};
const SHOW: SeriesRule = {
  channel: 'c:a',
  title: 'Mirror',
  nights: [3],
  at: '18:00',
  every: true,
  names: ['Ada Park'],
  either: true,
  padStart: 1,
  padStop: 5,
};

function channel(): Form {
  let c: Body & { card: Body; edit: Body };
  let groups: { groups: { id: string; keys: string[] }[] };
  const write = (changed: string[]) => {
    const out: [string, unknown][] = [];
    if (changed.includes('name') || changed.includes('number'))
      out.push([
        'PUT channels/c:a',
        {
          ...(changed.includes('name') ? { name: 'Kitchen' } : {}),
          ...(changed.includes('number') ? { number: 12 } : {}),
        },
      ]);
    if (changed.includes('times')) out.push(['PUT channels/c:a', { shift: 15 }]);
    if (changed.includes('lock')) out.push(['PUT channels/c:a', { locked: true }]);
    if (changed.includes('join')) out.push(['POST channels/edit', { keys: ['c:a'], set: {}, into: ['g2'] }]);
    if (changed.includes('leave')) out.push(['POST channels/edit', { keys: ['c:a'], set: {}, outOf: ['g1'] }]);
    return out;
  };
  return {
    server: () => {
      c = { card: { key: 'c:a', kind: 'channel', title: 'Lumen', number: 4 }, edit: {}, channel: { variants: [] } };
      groups = {
        groups: [
          { id: 'g1', name: 'Evening', kind: 'house', count: 1, keys: ['c:a'] },
          { id: 'g2', name: 'Sport', kind: 'house', count: 0, keys: [] },
        ] as never,
      };
      return {
        'GET channels/c:a': () => c,
        'GET groups': () => groups,
        'PUT channels/c:a': ({ name, number, shift, locked }) => {
          if (name !== undefined) c.card.title = name;
          if (number !== undefined) c.card.number = number;
          if (shift !== undefined) c.edit.shift = shift;
          if (locked !== undefined) c.edit.locked = locked;
          return { count: 1 };
        },
        'POST channels/edit': ({ into = [], outOf = [] }) => {
          for (const g of groups.groups) {
            if ((into as string[]).includes(g.id)) g.keys = ['c:a'];
            if ((outOf as string[]).includes(g.id)) g.keys = [];
          }
          return { count: 1 };
        },
      };
    },
    open: () => open(ChangeSheet, { open: true, of: 'c:a' }),
    save: () => press('Done'),
    writes: write,
    fields: {
      name: {
        change: () => type('Name', 'Kitchen'),
        sends: {},
        shows: value('Name'),
        from: 'Lumen',
        to: 'Kitchen',
      },
      number: { change: () => type('Number', '12'), sends: {}, shows: value('Number'), from: '4', to: '12' },
      times: {
        change: () => press('More: Listing times'),
        sends: {},
        shows: stepped('Listing times'),
        from: 'Not moved',
        to: '15 minutes later',
      },
      lock: { change: () => flip('Locked'), sends: {}, shows: isOn('Locked'), from: 'false', to: 'true' },
      // A chip says one press: the group it names, and no other, is joined or left.
      join: { change: () => press('Sport'), sends: {}, shows: has('Sport'), from: 'false', to: 'true' },
      leave: { change: () => press('Evening'), sends: {}, shows: has('Evening'), from: 'true', to: 'false' },
    },
  };
}
const has = (group: string) => () => String(picked('Household groups')().split(' ').includes(group));

function person(): Form {
  const begin = { id: 'p1', name: 'Ada', kind: 'kid', color: 'news', hasPin: true, sees: 'kids' };
  let ada = { ...begin };
  return {
    server: () => {
      ada = { ...begin };
      vi.spyOn(session, 'refresh').mockResolvedValue(undefined as never);
      return {
        'PUT profiles/p1': ({ pin, ...rest }) =>
          (ada = { ...ada, ...rest, hasPin: pin === undefined ? ada.hasPin : pin !== '' }),
      };
    },
    open: async () => {
      session.boot = { profiles: [ada] } as unknown as Boot;
      await open(PersonEditor, { open: true, person: { ...ada } });
    },
    save: () => press('Save'),
    writes: (changed, all) => (changed.length ? [['PUT profiles/p1', all]] : []),
    fields: {
      name: {
        change: () => type('Name', 'Ada Lane'),
        sends: { name: 'Ada Lane' },
        shows: value('Name'),
        from: 'Ada',
        to: 'Ada Lane',
      },
      color: {
        change: () => press('Green'),
        sends: { color: 'sport' },
        shows: () => named(document.querySelector('[aria-label=Color] [aria-checked=true]')!),
        from: 'Blue',
        to: 'Green',
      },
      sees: {
        change: async () => {
          document.querySelectorAll<HTMLElement>('[aria-label="Allowed content"] button')[1]!.click();
          await settle();
        },
        sends: { sees: 'family' },
        shows: () => document.querySelector('[aria-label="Allowed content"] [aria-checked=true] .t-label')!.textContent,
        from: 'Children and family titles',
        to: 'All except adult content',
      },
      pin: {
        change: () => press('Remove PIN'),
        sends: { pin: '' },
        shows: () => String(buttons('Change PIN').length),
        from: '1',
        to: '0',
      },
    },
  };
}

function connection(): Form {
  const begin = { url: 'http://panel.test', username: 'us', tvUsername: 'tv', hasTv: true };
  let source: Body = begin;
  const secret = (label: string, key: string): Field => ({
    change: () => type(label, `new-${key}`),
    sends: { [key]: `new-${key}` },
    shows: value(label),
    from: '',
    to: '', // never sent back to the browser
  });
  const open_ = (label: string, key: string, from: string, to: string): Field => ({
    change: () => type(label, to),
    sends: { [key]: to },
    shows: value(label),
    from,
    to,
  });
  return {
    server: () => {
      source = begin;
      return {
        'GET house': () => ({ source }),
        'POST setup/test': () => ({ channels: 1, films: 0, shows: 0 }),
        'PUT house': (body) => {
          const { password: _p, tvPassword: _t, adminKey: _a, ...rest } = body.source as Body;
          source = { ...rest, hasTv: true };
          return { source };
        },
      };
    },
    open: () => open(Connection),
    save: async () => {
      const b = buttons('Test and save')[0]!;
      if (!b.disabled) b.click();
      await settle(20);
    },
    // The server takes the whole connection: what was changed is laid over what it is by then.
    writes: (changed, all) =>
      changed.length ? [['PUT house', { source: { url: begin.url, username: 'us', tvUsername: 'tv', ...all } }]] : [],
    fields: {
      url: open_('Provider URL', 'url', 'http://panel.test', 'http://other.test'),
      username: open_('Username', 'username', 'us', 'us2'),
      password: secret('Password', 'password'),
      tvUser: open_('TV app username', 'tvUsername', 'tv', 'tv2'),
      tvPassword: secret('TV app password', 'tvPassword'),
      key: secret('Dispatcharr API key', 'adminKey'),
    },
  };
}

function online(): Form {
  let subtitles: Body = {};
  let trakt: Body = {};
  const now = () => ({ subtitles, trakt });
  const both = (label: string, key: string, from: string, to: string): Field => ({
    change: () => type(label, to),
    sends: { [key]: to },
    shows: value(label),
    from,
    to,
  });
  const mine = ['key', 'username', 'password'];
  return {
    server: () => {
      subtitles = { on: true, hasKey: true, username: 'ada', hasPassword: true };
      trakt = { on: true, clientId: 'app-1', hasSecret: false, people: [] };
      return {
        'GET services': now,
        'PUT services/opensubtitles': ({ username }) => {
          if (username !== undefined) subtitles = { ...subtitles, username };
          return now();
        },
        'PUT services/trakt': ({ clientId }) => {
          if (clientId !== undefined) trakt = { ...trakt, clientId };
          return now();
        },
      };
    },
    open: () => open(Online),
    // Trakt first: what is typed for OpenSubtitles has to live through it.
    save: async (changed) => {
      if (!changed.length || changed.some((f) => !mine.includes(f))) await press('Save');
      if (!changed.length || changed.some((f) => mine.includes(f))) await press('Save and test');
    },
    writes: (changed) => {
      const to: Body = {
        key: { key: 'new-key' },
        username: { username: 'ada2' },
        password: { password: 'new-pass' },
        clientId: { clientId: 'app-2' },
        secret: { clientSecret: 'quiet' },
      };
      const body = (of: string[]) => Object.assign({}, ...of.map((f) => to[f])) as Body;
      const theirs = changed.filter((f) => !mine.includes(f));
      const ours = changed.filter((f) => mine.includes(f));
      return [
        ...(theirs.length ? [['PUT services/trakt', body(theirs)] as [string, unknown]] : []),
        ...(ours.length ? [['PUT services/opensubtitles', body(ours)] as [string, unknown]] : []),
      ];
    },
    fields: {
      key: { ...both('API key', 'key', '', 'new-key'), to: '' },
      username: both('Username', 'username', 'ada', 'ada2'),
      password: { ...both('Password', 'password', '', 'new-pass'), to: '' },
      clientId: both('Client ID', 'clientId', 'app-1', 'app-2'),
      secret: { ...both('Client secret', 'clientSecret', '', 'quiet'), to: '' },
    },
  };
}

function devices(): Form {
  let screens: Body[] = [];
  let names: Body[] = [];
  const tv = (addr: string, from: string, to: string): Field => ({
    change: () => type(addr, to),
    sends: {},
    shows: value(addr),
    from,
    to,
  });
  return {
    server: () => {
      screens = [{ id: 's1', name: 'Kitchen iPad', kind: 'tablet', this: true }];
      names = [
        { addr: '192.0.2.7', name: '' },
        { addr: '192.0.2.8', name: 'Den TV' },
      ];
      return {
        'GET screens': () => screens,
        'PUT screens/s1': (body) => (screens = [{ ...screens[0], ...body }]),
        'GET house': () => ({ names, source: {} }),
        'PUT house': (body) => ({ names: (names = body.names as Body[]), source: {} }),
        'GET logs': () => [],
      };
    },
    open: () => open(Screens),
    save: async (changed) => {
      if (!changed.length) {
        // The name is opened and saved as it is; with nothing typed the names have no button.
        await press('More for Kitchen iPad');
        await item('Rename');
        await press('Save');
      }
      if (changed.includes('device')) await press('Save');
      if (changed.some((f) => f.startsWith('tv'))) await press('Save device names');
    },
    writes: (changed) => [
      ...(changed.includes('device') ? [['PUT screens/s1', { name: 'Desk' }] as [string, unknown]] : []),
      ...(changed.some((f) => f.startsWith('tv'))
        ? [
            [
              'PUT house',
              {
                names: [
                  { addr: '192.0.2.7', name: changed.includes('tv') ? 'Office TV' : '' },
                  { addr: '192.0.2.8', name: changed.includes('tvTwo') ? 'Hall TV' : 'Den TV' },
                ],
              },
            ] as [string, unknown],
          ]
        : []),
    ],
    fields: {
      device: {
        change: async () => {
          await press('More for Kitchen iPad');
          await item('Rename');
          await type('Device name', 'Desk');
        },
        sends: {},
        shows: () => [...document.querySelectorAll('li .t-label')][0]!.textContent,
        from: 'Kitchen iPad',
        to: 'Desk',
      },
      tv: tv('192.0.2.7', '', 'Office TV'),
      tvTwo: tv('192.0.2.8', 'Den TV', 'Hall TV'),
    },
  };
}

function groups(): Form {
  let has: { groups: Body[]; rules: Body };
  const rules = (changed: string[]) => ({
    ...(changed.includes('clean') ? { clean: true } : {}),
    ...(changed.includes('strip') ? { strip: ['USA', 'UK'] } : {}),
  });
  const save = async () => {
    await settle(100); // the preview of the names waits a moment
    await press('Apply names');
  };
  return {
    server: () => {
      has = { groups: [{ id: 'g1', name: 'Evening', kind: 'house', count: 1 }], rules: { by: 'ours', strip: ['USA'] } };
      return {
        'GET groups': () => has,
        'POST groups/preview': () => [],
        'PUT groups': (body) => (has = { ...has, rules: { ...has.rules, ...body } }),
        'PUT groups/g1': (body) => (has.groups = [{ ...has.groups[0], ...body }])[0],
      };
    },
    open: () => open(Groups),
    save: async (changed) => {
      if (!changed.length) {
        await press('Edit Evening');
        await item('Rename');
        await press('Save');
        // On and off again is no change, and neither is a comma after the last word.
        await flip('Remove country codes and symbols');
        await flip('Remove country codes and symbols');
        await type('Other prefixes to remove', 'USA, ');
        expect(buttons('Apply names')).toEqual([]);
      }
      if (changed.includes('name')) await press('Save');
      if (changed.some((f) => f !== 'name')) await save();
    },
    writes: (changed) => [
      ...(changed.includes('name') ? [['PUT groups/g1', { name: 'Night' }] as [string, unknown]] : []),
      ...(changed.some((f) => f !== 'name') ? [['PUT groups', rules(changed)] as [string, unknown]] : []),
    ],
    fields: {
      name: {
        change: async () => {
          await press('Edit Evening');
          await item('Rename');
          await type('Name', 'Night');
        },
        sends: {},
        shows: () => document.querySelector('[data-setting=groups-own] li .t-label')!.textContent,
        from: 'Evening',
        to: 'Night',
      },
      clean: {
        change: () => flip('Remove country codes and symbols'),
        sends: {},
        shows: isOn('Remove country codes and symbols'),
        from: 'false',
        to: 'true',
      },
      strip: {
        change: () => type('Other prefixes to remove', 'USA, UK'),
        sends: {},
        shows: value('Other prefixes to remove'),
        from: 'USA',
        to: 'USA, UK',
      },
    },
  };
}

function listName(): Form {
  let list = { id: 'list:1', name: 'Kitchen', kind: 'personal', count: 0, keys: [] as string[] };
  return {
    server: () => {
      list = { ...list, name: 'Kitchen' };
      return {
        'GET lists': () => [list],
        'PUT lists/list:1': (body) => (list = { ...list, ...body }),
      };
    },
    open: () => open(ListSheet, { open: true, list: { ...list } as Scope }),
    save: () => press('Save'),
    writes: (changed) => (changed.length ? [['PUT lists/list:1', { name: 'Den', keys: [] }]] : []),
    fields: {
      name: {
        change: () => type('List name', 'Den'),
        sends: {},
        shows: value('List name'),
        from: 'Kitchen',
        to: 'Den',
      },
    },
  };
}

const FORMS: [string, () => Form][] = [
  [
    'a weekly recording',
    () =>
      series(WEEKLY, {
        ...ruled(),
        name: {
          change: () => type('Name', 'Late mirror'),
          sends: { title: 'Late mirror' },
          shows: value('Name'),
          from: 'Mirror',
          to: 'Late mirror',
        },
        start: {
          change: () => type('Start time', '19:00'),
          sends: { at: '19:00' },
          shows: value('Start time'),
          from: '18:00',
          to: '19:00',
        },
        duration: {
          change: () => pick('Duration', '1 hour'),
          sends: { minutes: 60 },
          shows: chosen('Duration'),
          from: '30 minutes',
          to: '1 hour',
        },
      }),
  ],
  [
    'a series',
    () =>
      series(SHOW, {
        ...ruled(),
        title: {
          change: () => type('Show title', 'The Mirror'),
          sends: { title: 'The Mirror' },
          shows: value('Show title'),
          from: 'Mirror',
          to: 'The Mirror',
        },
        time: {
          change: () => type('Approximate start time', '19:00'),
          sends: { at: '19:00' },
          shows: value('Approximate start time'),
          from: '18:00',
          to: '19:00',
        },
        keywords: {
          change: () => type('Keywords in the listing', 'Jo Lee'),
          sends: { names: ['Jo Lee'] },
          shows: value('Keywords in the listing'),
          from: 'Ada Park',
          to: 'Jo Lee',
        },
        both: {
          change: () => press('Day and keyword'),
          sends: { either: false },
          shows: () => named(document.querySelector('[aria-label="Match rules"] [aria-checked=true]')!),
          from: 'Day or keyword',
          to: 'Day and keyword',
        },
        fresh: {
          change: () => flip('New episodes only'),
          sends: { every: false },
          shows: isOn('New episodes only'),
          from: 'false',
          to: 'true',
        },
      }),
  ],
  ['a channel', channel],
  ['a profile', person],
  ['the provider connection', connection],
  ['the online services', online],
  ['the devices', devices],
  ['the channel groups', groups],
  ['the name of a channel list', listName],
];

/** A body says the same whatever order its fields are in; writes of one form can go in any order. */
const said = (writes: [string, unknown][]) =>
  writes.map(([at, body]) => [at, body] as const).sort((a, b) => JSON.stringify(a).localeCompare(JSON.stringify(b)));

describe.each(FORMS)('%s', (_name, make) => {
  const names = Object.keys(make().fields);
  const cases = [[], ...names.map((n) => [n]), ...(names.length > 1 ? [names] : [])];
  it.each(cases.map((c) => [c.join(', ') || 'nothing', c] as const))(
    'saves %s and shows it again',
    async (_what, changed) => {
      const form = make();
      server = form.server();
      await form.open();
      for (const n of names) expect(form.fields[n]!.shows(), n).toBe(form.fields[n]!.from);
      for (const n of changed) await form.fields[n]!.change();
      await form.save(changed);
      await settle();
      const all = Object.assign({}, ...changed.map((n) => form.fields[n]!.sends)) as Body;
      expect(said(sent)).toEqual(said(form.writes(changed, all)));
      await shut();
      await form.open();
      for (const n of names) {
        const f = form.fields[n]!;
        expect(f.shows(), n).toBe(changed.includes(n) ? f.to : f.from);
      }
    },
    20_000,
  );
});

describe('a recording by hand', () => {
  const two = (n: number) => String(n).padStart(2, '0');
  beforeEach(() => {
    server = { 'GET recordings': () => [], 'POST recordings': (body) => ({ id: 1, ...body, card: {} }) };
  });
  const record = async () => {
    await settle();
    await press('Record');
    return sent[0]![1] as { start: number; stop: number; title: string };
  };
  it('keeps the day, the two times and the name that were chosen', async () => {
    await open(RecordByTime, { open: true, on: { key: 'c:a', name: 'Lumen' } });
    await pick('Day', 'Tomorrow');
    await type('Start time', '09:15');
    await type('End time', '10:45');
    await type('Name', 'Morning');
    const got = await record();
    const at = new Date(got.start * 1000);
    const tomorrow = new Date(Date.now() + 86_400_000);
    expect([at.getDate(), `${two(at.getHours())}:${two(at.getMinutes())}`]).toEqual([tomorrow.getDate(), '09:15']);
    expect([got.stop - got.start, got.title]).toEqual([90 * 60, 'Morning']);
  });
  it('keeps the chosen day when midnight passes under the sheet', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(2026, 4, 4, 23, 40));
    await open(RecordByTime, { open: true, on: { key: 'c:a', name: 'Lumen' } });
    await type('Start time', '20:00');
    await type('End time', '21:00');
    await pick('Day', 'Tomorrow');
    vi.setSystemTime(new Date(2026, 4, 5, 0, 10));
    document.dispatchEvent(new Event('visibilitychange'));
    const got = await record();
    vi.useRealTimers();
    expect(new Date(got.start * 1000).getDate()).toBe(5);
  });
  it('still names the day once it is yesterday and its span runs on', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(2026, 4, 4, 23, 0));
    await open(RecordByTime, { open: true, on: { key: 'c:a', name: 'Lumen' } });
    await type('Start time', '23:30');
    await type('End time', '02:00');
    vi.setSystemTime(new Date(2026, 4, 5, 0, 10));
    document.dispatchEvent(new Event('visibilitychange'));
    await settle();
    expect(chosen('Day')()).toBe('Yesterday');
    const got = await record();
    vi.useRealTimers();
    expect([new Date(got.start * 1000).getDate(), got.title]).toEqual([4, 'Lumen']);
  });
});

describe('a weekly schedule without a name', () => {
  it('is called after its channel, without an hour', async () => {
    const rule = { channel: 'c:a', title: 'Old name', nights: [3], at: '18:00', minutes: 30 } as SeriesRule;
    server = {
      'GET series': () => [{ id: 7, rule, card: { key: 'c:a' } }],
      'POST series/try': (tried) => ({ rule: tried, say: '', coming: [], leftOut: [] }),
      'PUT series/7': (body) => ({ id: 7, rule: body, coming: [] }),
    };
    const seed = { series: { id: 7, rule, card: { key: 'c:a', kind: 'channel', title: 'Lumen' } } };
    await open(SeriesSheet, { seed: seed as never, onclose: () => undefined });
    await type('Name', '');
    expect(field('Name').placeholder).toBe('Lumen');
    await press('Save');
    expect(sent).toEqual([['PUT series/7', expect.objectContaining({ title: 'Lumen' })]]);
  });
});

describe('what was not changed is not written', () => {
  it('when the choice that stands is chosen again', async () => {
    server = { 'GET house': () => ({ languages: ['en'], countries: ['US'], market: '', numbers: '', markets: [] }) };
    await open(Lineup);
    await pick('Channel numbers', 'Tallylamp numbers');
    await houseSettings.set({ languages: ['en'] });
    await settle();
    expect(sent).toEqual([]);
  });
  it('when a channel has no number and only its name is changed, or its number is emptied', async () => {
    let title = 'Lumen';
    server = {
      'GET channels/c:a': () => ({ card: { key: 'c:a', kind: 'channel', title }, channel: { variants: [] } }),
      'PUT channels/c:a': ({ name }) => ((title = name as string), { count: 1 }),
    };
    await open(ChangeSheet, { open: true, of: 'c:a' });
    await type('Name', 'Kitchen');
    await type('Number', '7');
    await type('Number', '');
    await press('Done');
    expect(sent).toEqual([['PUT channels/c:a', { name: 'Kitchen' }]]);
  });
});

describe('a second press before the card has been read again', () => {
  const card = { card: { key: 'c:a', kind: 'channel', title: 'Lumen' }, channel: { variants: [] } };
  beforeEach(async () => {
    let reads = 0;
    server = {
      'GET channels/c:a': () => (reads++ ? undefined : card),
      'GET groups': () => (reads > 1 ? undefined : { groups: [{ id: 'g2', name: 'Sport', kind: 'house', keys: [] }] }),
      'PUT channels/c:a': () => ({ count: 1 }),
      'POST channels/edit': () => ({ count: 1 }),
    };
    await open(ChangeSheet, { open: true, of: 'c:a' });
  });
  it('moves the listings on from the first', async () => {
    await press('More: Listing times');
    await press('More: Listing times');
    expect(sent.map(([, body]) => body)).toEqual([{ shift: 15 }, { shift: 30 }]);
  });
  it('takes a channel out of the group it was just put in', async () => {
    await press('Sport');
    await press('Sport');
    expect(sent.map(([, body]) => body)).toEqual([
      { keys: ['c:a'], set: {}, into: ['g2'] },
      { keys: ['c:a'], set: {}, outOf: ['g2'] },
    ]);
  });
});

describe('typed back, or chosen again', () => {
  it('leaves the provider connection nothing to save', async () => {
    server = { 'GET house': () => ({ source: { url: 'http://panel.test', username: 'us' } }) };
    await open(Connection);
    await type('Username', 'other');
    await type('Username', 'us');
    expect(buttons('Test and save')[0]!.disabled).toBe(true);
  });
  it('leaves the names of the TV apps as they are, and who uses a device', async () => {
    server = {
      'GET screens': () => [{ id: 's1', name: 'Kitchen iPad', kind: 'tablet' }],
      'GET house': () => ({ names: [{ addr: '192.0.2.8', name: 'Den TV' }], source: {} }),
      'GET logs': () => [],
    };
    await open(Screens);
    await type('192.0.2.8', 'Den');
    await type('192.0.2.8', 'Den TV ');
    expect(buttons('Save device names')).toEqual([]);
    await press('More for Kitchen iPad');
    await item('Shared');
    expect(sent).toEqual([]);
  });
  it('follows another device again, in a field that says what it said', async () => {
    const card = (title: string, number: number) => ({
      card: { key: 'c:a', kind: 'channel', title, number },
      channel: { variants: [] },
    });
    server = { 'GET channels/c:a': () => card('Lumen', 4) };
    await open(ChangeSheet, { open: true, of: 'c:a' });
    await type('Name', 'Lumenx');
    await type('Name', 'Lumen');
    await type('Number', '45');
    await type('Number', '4');
    data.channel('c:a').put(card('Sheds', 9) as never);
    await settle();
    expect([value('Name')(), value('Number')()]).toEqual(['Sheds', '9']);
    await press('Done');
    await shut();

    const me = { id: 's1', name: 'Kitchen iPad', kind: 'tablet', this: true };
    server = { 'GET screens': () => [me] };
    await open(ThisScreen);
    await type('Device name', 'Kitchen iPadx');
    await type('Device name', 'Kitchen iPad');
    house.screens = [{ ...me, name: 'Den laptop' }] as never;
    await settle();
    expect([value('Device name')(), buttons('Save')]).toEqual(['Den laptop', []]);
    expect(sent).toEqual([]);
  });
  it('signs nobody out for a username that was typed and erased', async () => {
    const services = (username: string) => ({
      subtitles: { hasKey: true, username },
      trakt: { people: [], clientId: '' },
    });
    server = { 'GET services': () => services(''), 'PUT services/trakt': () => services('second-login') };
    await open(Online);
    await type('Username', 'x');
    await type('Username', '');
    await type('Client ID', 'abc');
    await press('Save'); // the answer brings the login that another device has added
    expect(value('Username')()).toBe('second-login');
    expect(buttons('Save and test')[0]!.disabled).toBe(true);
  });
  it('writes nothing for the choice that stands, of who uses a device and how long a PIN lasts', async () => {
    const me = { id: 's1', name: 'Kitchen iPad', kind: 'tablet', this: true, trust: 'shared' };
    session.boot = { screen: me, locks: { pin: true, minutes: 10, start: false, settings: false } } as never;
    server = { 'GET screens': () => [me] };
    await open(ThisScreen);
    await pick('Who uses this device?', 'Shared');
    await pick('Remember PIN for', '10 minutes');
    expect(sent).toEqual([]);
  });
  it('writes no logo that is there already', async () => {
    server = {
      'GET channels/c:a': () => ({ card: { key: 'c:a', kind: 'channel', title: 'Lumen' }, channel: { variants: [] } }),
    };
    await open(ChangeSheet, { open: true, of: 'c:a' });
    await press('Choose logo');
    await item('Original logo');
    expect(sent).toEqual([]);
  });
  it('writes no preference that stands', async () => {
    session.prefs = DEFAULT_PREFS;
    server = { 'PUT prefs': () => DEFAULT_PREFS };
    await setPrefs({ theme: DEFAULT_PREFS.theme, languages: [...DEFAULT_PREFS.languages] });
    expect(sent).toEqual([]);
  });
  it('writes no feed that is tried first already', async () => {
    const c = {
      card: { key: 'c:a', kind: 'channel', title: 'Lumen' },
      first: 1,
      channel: {
        variants: [1, 2].map((source) => ({
          source,
          rank: source,
          label: `Feed ${source}`,
          rawName: 'x',
          claimed: {},
        })),
      },
    };
    await open(Variants, { c: c as never, onplay: () => undefined });
    document.querySelectorAll<HTMLElement>('button[role=radio]')[1]!.click(); // after "Automatic"
    await settle();
    expect(sent).toEqual([]);
  });
  it('plays the version that is pressed, also where another device has picked since', async () => {
    server = { 'PUT titles/t:1/copy': () => ({}) };
    const played = vi.fn();
    const copy = { source: 1, label: 'HD', rawName: 'H', best: true, picked: true };
    const page = { title: { key: 't:1' }, card: { kind: 'film' }, copies: [copy] };
    await open(CopySheet, { open: true, page: page as never, onplay: played });
    document.querySelector<HTMLElement>('button.copy')!.click();
    await settle();
    expect(sent).toEqual([['PUT titles/t:1/copy', { source: 1 }]]);
    expect(played).toHaveBeenCalledOnce();
  });
  it('writes no order of a list and no age of a recording that stand', async () => {
    const list = { id: 'genre:news', kind: 'genre', name: 'News', count: 1, sort: 'name' } as Scope;
    const run = (items: MenuItems, is: (i: MenuItem) => boolean) =>
      (items.filter(Boolean) as MenuItem[]).find(is)!.run!();
    run(scopeMenu(list), (i) => i.label === 'By name');
    const r = { id: 1, state: 'done', goAfter: 7, card: { key: 'r:1', title: 'Heron' } };
    run(recordingMenu(r as never), (i) => i.label === 'Auto-delete');
    await settle();
    menu.now!.items.find((i) => i?.checked)!.run!();
    await settle();
    expect(sent).toEqual([]);
  });
});

describe('chosen where the tick is of before', () => {
  it('writes the order of a list, who uses a device and a logo', async () => {
    const list = { id: 'genre:news', kind: 'genre', name: 'News', count: 1, sort: 'name' } as Scope;
    const lines = scopeMenu(list).filter(Boolean) as MenuItem[];
    data.scopes().put([{ ...list, sort: '' }]); // another device has put it back since
    server = { 'PUT scopes/genre:news': () => ({}) };
    lines.find((i) => i.label === 'By name')!.run!();
    await settle();

    const tv = { id: 's1', name: 'Den TV', kind: 'tv', trust: 'shared' };
    server = {
      'GET screens': () => [tv],
      'PUT screens/s1': () => [tv],
      'GET house': () => ({ names: [], source: {} }),
      'GET logs': () => [],
    };
    await open(Screens);
    await press('More for Den TV');
    house.screens = [{ ...tv, trust: 'personal' }] as never;
    await item('Shared');
    await shut();

    const card = { card: { key: 'c:a', kind: 'channel', title: 'Lumen' }, channel: { variants: [] } };
    server = { 'GET channels/c:a': () => card, 'PUT channels/c:a': () => ({ count: 1 }) };
    await open(ChangeSheet, { open: true, of: 'c:a' });
    await press('Choose logo');
    data.channel('c:a').put({ ...card, edit: { logo: 'own' } } as never);
    await item('Original logo');

    expect(sent).toEqual([
      ['PUT scopes/genre:news', { sort: 'name' }],
      ['PUT screens/s1', { trust: 'shared' }],
      ['PUT channels/c:a', { logo: '' }],
    ]);
  });
});

describe('the subtitles of a title', () => {
  it('say that a new file goes by its own name until a language is chosen', async () => {
    server = { 'GET titles/t:1/subtitles': () => ({ items: [], change: true, languages: ['en'] }) };
    await open(SubtitleSheet, { open: true, key: 't:1', title: 'Heron' });
    expect(chosen('Subtitle language')()).toBe('Automatic');
    await pick('Subtitle language', 'English');
    expect(chosen('Subtitle language')()).toBe('English');
  });
});

describe('days added to a series of a keyword', () => {
  it('are one more way in, as the hint says', async () => {
    const rule = { channel: 'c:a', title: 'Mirror', names: ['Ada Park'], every: true, padStart: 1, padStop: 5 };
    const form = series(rule, {});
    server = form.server();
    await form.open();
    await press('Fri');
    await press('Save');
    expect(sent).toEqual([['PUT series/7', { ...rule, nights: [5], either: true }]]);
  });
});

describe('the preview of a series', () => {
  it('goes at once with another choice, until that one is answered', async () => {
    const rule = { channel: 'c:a', title: 'Mirror', nights: [3], at: '18:00', minutes: 30 } as SeriesRule;
    let asked = 0;
    server = {
      'GET series': () => [],
      'POST series/try': (tried) =>
        asked++ ? undefined : { rule: tried, say: 'Until 6:30 PM.', coming: [], leftOut: [] },
    };
    const seed = { series: { id: 7, rule, card: { key: 'c:a', kind: 'channel', title: 'Lumen' } } };
    await open(SeriesSheet, { seed: seed as never, onclose: () => undefined });
    await settle(100);
    expect(document.body.textContent).toContain('Until 6:30 PM.');
    await pick('Duration', '1 hour');
    expect(document.body.textContent).not.toContain('Until 6:30 PM.');
  });
});

describe('a name that is being typed', () => {
  it('stays when another setting of this device is saved', async () => {
    let me = { id: 's1', name: 'Kitchen iPad', kind: 'tablet', this: true, trust: 'shared' };
    server = { 'GET screens': () => [me], 'PUT screens/s1': (body) => [(me = { ...me, ...body })] };
    vi.spyOn(session, 'refresh').mockResolvedValue(undefined as never);
    await open(ThisScreen);
    await type('Device name', 'Desk');
    await pick('Who uses this device?', 'Personal');
    expect(field('Device name').value).toBe('Desk');
    await press('Save');
    expect(sent).toEqual([
      ['PUT screens/s1', { trust: 'personal' }],
      ['PUT screens/s1', { name: 'Desk' }],
    ]);
  });
});

describe('the provider connection', () => {
  it('saves what was tested, also when a field changes during the test', async () => {
    const source = { url: 'http://panel.test', username: 'us' };
    const tested: unknown[] = [];
    let answer: () => void = () => undefined;
    server = { 'GET house': () => ({ source }), 'PUT house': (body) => ({ source: body.source }) };
    const rest = globalThis.fetch;
    vi.stubGlobal('fetch', (url: string, o: RequestInit) => {
      if (!url.endsWith('setup/test')) return rest(url, o);
      tested.push(JSON.parse(o.body as string));
      return new Promise((done) => (answer = () => done(new Response('{"channels":1,"films":0,"shows":0}'))));
    });
    await open(Connection);
    await type('Username', 'first');
    await press('Test and save');
    await type('Username', 'second');
    answer();
    await settle();
    expect(sent).toEqual([]); // "first" passed, but the form says "second" by now
    answer();
    await settle();
    expect(tested).toEqual([
      { ...source, username: 'first' },
      { ...source, username: 'second' },
    ]);
    expect(sent).toEqual([['PUT house', { source: { ...source, username: 'second' } }]]);
  });
});
