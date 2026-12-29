import type {
  Boot,
  Catalog,
  House,
  LineEntry,
  Profile,
  ProfileRequest,
  ScreenEdit,
  Screen,
  SetupRequest,
  SourceSettings,
} from '../src/lib/api/types';
import { COUNTRIES_FOUND, LANGUAGES_FOUND, MARKETS_FOUND } from './catalog.ts';
import { now, nowMs } from './clock.ts';
import { locksOf } from './edits.ts';
import { ACCEPTED, NO_CONTENT, notHere, Refuse, type Call, type Route } from './routes.ts';
import { id, type Room } from './state.ts';

/** First run, signing in, pairing, people, screens, the house's settings, its log and its export. */
interface Extra {
  profiles: Profile[];
  pins: Map<string, string>;
  tries: number;
  screens: Screen[] | undefined;
  pair: { secret: string; code: string; at: number; approved: boolean } | undefined;
  /** When the lists started loading, on a house that was just set up. */
  loading: number | undefined;
}
const extras = new WeakMap<Room, Extra>();
function extra(r: Room): Extra {
  let x = extras.get(r);
  if (!x) {
    x = {
      profiles: r.profiles().map((p) => ({ ...p, ...(p.kind === 'kid' ? { sees: 'kids' } : {}) })),
      pins: new Map([['p4', '1234']]),
      tries: 5,
      screens: undefined,
      pair: undefined,
      loading: undefined,
    };
    extras.set(r, x);
  }
  return x;
}

// ---- first run ----

const FULL = { channels: 2424, events: 965, films: 88_519, shows: 28_411 };
const WORK = {
  liveRows: 9306,
  filmRows: 157_405,
  showRows: 51_387,
  dividers: 399,
  emptySlots: 2577,
  loops: 1207,
};
const DETAILS = { state: 'waiting', known: 3214, of: 9120, today: 420, most: 1500 };
const TOKEN = 'LAMP-LAMP-LAMP';

/** The lists arrive in the order the server asks for them. */
function catalog(r: Room): Catalog {
  const x = extra(r);
  const base = r.boot().catalog;
  if (x.loading === undefined) return { ...base, work: WORK, details: DETAILS };
  const part = (nowMs() - x.loading) / Math.max(1, r.settings.load);
  if (part >= 1) {
    x.loading = undefined;
    return { ...base, work: WORK, details: DETAILS };
  }
  const some = (n: number, from: number, to: number) =>
    Math.round(n * Math.min(1, Math.max(0, (part - from) / (to - from))));
  return {
    state: 'loading',
    stage: part < 0.3 ? 'Channels' : part < 0.55 ? 'Guide' : part < 0.8 ? 'Movies' : 'Shows',
    updated: 0,
    guide: part > 0.55 ? now() : 0,
    channels: some(FULL.channels, 0.05, 0.3),
    events: some(FULL.events, 0.05, 0.3),
    films: some(FULL.films, 0.55, 0.8),
    shows: some(FULL.shows, 0.8, 1),
    rawRows: some(9306, 0, 0.3),
  };
}
const ready = (r: Room, part: number) => {
  const l = extra(r).loading;
  return l === undefined || (nowMs() - l) / Math.max(1, r.settings.load) > part;
};

function boot(r: Room): Boot {
  const b = r.boot();
  const x = extra(r);
  return {
    ...b,
    catalog: b.state === 'setup' || b.state === 'signed-out' ? { ...b.catalog, state: 'empty' } : catalog(r),
    ...(b.profiles ? { profiles: x.profiles } : {}),
    ...(b.profile ? { profile: x.profiles.find((p) => p.id === r.profile.id) ?? x.profiles[0]! } : {}),
    features: { ...b.features, ...(r.profile.kind === 'adult' ? { engineAdmin: 'http://panel.example:9191' } : {}) },
    demo: false,
    locks: locksOf(r),
  };
}

function test(c: Call): unknown {
  const s = c.body as unknown as SourceSettings;
  if (c.room.settings.boot === 'setup' && c.req.headers['x-setup-token'] !== TOKEN)
    throw new Refuse(401, 'bad_token', "That isn't the setup token. The server prints a new one each time it starts.");
  if (!/^https?:\/\/[^/\s]+/.test(s.url ?? ''))
    throw new Refuse(400, 'bad_request', 'The engine address must start with http:// or https://.');
  if (/away|nowhere/.test(s.url))
    throw new Refuse(502, 'engine_unreachable', "The engine didn't answer. Check the address and that it is running.");
  if (s.password === 'wrong') throw new Refuse(502, 'engine_denied', 'The engine refused that username or password.');
  return { state: 'ready', updated: now(), guide: now(), ...FULL, rawRows: 9306 } satisfies Catalog;
}
function setup(c: Call): unknown {
  const s = c.body as unknown as SetupRequest;
  if (s.token !== TOKEN) throw new Refuse(401, 'bad_token', "That isn't the setup token.");
  if ((s.password ?? '').length < 8)
    throw new Refuse(400, 'weak_password', 'The house password needs at least 8 characters.');
  const x = extra(c.room);
  x.profiles = [{ id: 'p1', name: s.profile || 'Me', kind: 'adult', color: 'news', hasPin: false }];
  c.room.profile = x.profiles[0]!;
  c.room.favorites = [];
  c.room.house.source = { url: s.source.url, username: s.source.username, hasTv: !!s.source.tvUsername, files: 'one' };
  x.loading = nowMs();
  c.room.settings.boot = 'ready';
  const tell = setInterval(() => {
    const now = catalog(c.room);
    c.room.send('catalog', now);
    if (now.state !== 'loading') clearInterval(tell);
  }, 700);
  return boot(c.room);
}

// ---- pairing ----

function pairing(c: Call): unknown {
  const letters = 'ABCDEFGHJKMNPQRSTUVWXYZ';
  const code = Array.from({ length: 6 }, (_, i) => letters[(nowMs() * (i + 3) + i * 7) % letters.length]).join('');
  extra(c.room).pair = { secret: id('pair-'), code, at: nowMs(), approved: false };
  return { code, secret: extra(c.room).pair!.secret, expires: now() + 300 };
}

// ---- people ----

function pick(c: Call): unknown {
  const x = extra(c.room);
  const p = x.profiles.find((q) => q.id === c.body.id);
  if (!p) throw new Refuse(404, 'no_such_profile', "That profile isn't here anymore.");
  const want = x.pins.get(p.id);
  if (want !== undefined && c.room.profile.id !== p.id) {
    if (!c.body.pin) throw new Refuse(403, 'pin_needed', 'Enter the PIN.');
    if (c.body.pin !== want) {
      if (--x.tries > 0) throw new Refuse(403, 'wrong_pin', `That PIN isn't right. Tries left: ${x.tries}.`);
      x.tries = 5;
      throw new Refuse(
        429,
        'pin_locked',
        'Too many wrong tries on this screen. Try again in 15 min. Other screens still work.',
      );
    }
    x.tries = 5;
  }
  c.room.profile = p;
  c.room.settings.boot = 'ready';
  return boot(c.room);
}
function check(x: Extra, list: Profile[]): void {
  if (!list.some((p) => p.kind === 'adult')) throw new Refuse(409, 'last_adult', 'Keep at least one adult profile.');
  if (list.some((p) => p.kind === 'kid') && !x.profiles.some((p) => p.kind === 'kid'))
    if (list.some((p) => p.kind === 'adult' && !x.pins.has(p.id)))
      throw new Refuse(
        409,
        'adults_need_pins',
        "While there is a child's profile or screen, every adult profile needs a PIN, so a child can't switch to one.",
      );
}
function person(c: Call, pid: string): unknown {
  const x = extra(c.room);
  const was = x.profiles.find((p) => p.id === pid);
  // As on the server, a name or kind left out stays.
  const e = { name: was?.name, kind: was?.kind, ...c.body } as ProfileRequest & { name: string; kind: string };
  if (!e.name?.trim()) throw new Refuse(400, 'name_needed', 'Give the profile a name.');
  if (e.pin && !/^\d{4,8}$/.test(e.pin)) throw new Refuse(400, 'bad_pin', 'A PIN is 4 to 8 digits.');
  if (pid && !was) throw new Refuse(404, 'no_such_profile', "That profile isn't here anymore.");
  const p: Profile = {
    id: was?.id ?? id('p'),
    name: e.name.trim(),
    kind: e.kind,
    color: e.color || was?.color || 'docs',
    hasPin: e.pin === undefined ? (was?.hasPin ?? false) : e.pin !== '',
    ...(e.kind === 'kid' ? { sees: e.sees || was?.sees || 'kids' } : {}),
  };
  const list = was ? x.profiles.map((q) => (q === was ? p : q)) : [...x.profiles, p];
  check(x, list);
  if (e.pin) x.pins.set(p.id, e.pin);
  else if (e.pin === '') x.pins.delete(p.id);
  x.profiles = list;
  if (c.room.profile.id === p.id) c.room.profile = p;
  c.room.send('changed', { what: 'profiles' });
  return p;
}

// ---- screens and the house ----

function screens(r: Room): Screen[] {
  const x = extra(r);
  const live = r.screens();
  x.screens ??= live.map((s, i) => ({ ...s, trust: ['personal', 'shared', 'personal', 'shared'][i] ?? 'shared' }));
  return x.screens.map((s) => {
    const l = live.find((y) => y.id === s.id);
    return { ...s, ...(l?.playing ? { playing: l.playing } : {}), ...(s.this ? { online: true } : {}) };
  });
}

const minutes = (n: number) => now() - n * 60;
let cleared = false;
const log = (): LineEntry[] => (cleared ? [] : LOG().map((e, i) => ({ id: 100 - i, ...e })));
const LOG: () => Omit<LineEntry, 'id'>[] = () => [
  { at: minutes(41), who: '', where: 'Living room TV', what: 'Fieldhouse', why: 'Living room TV asked for the line' },
  {
    at: minutes(96),
    until: minutes(41),
    who: 'Mila',
    where: 'Kitchen iPad',
    what: 'Bakers Dozen on Crest',
    why: 'Sam let her',
  },
  { at: minutes(128), until: minutes(96), who: 'Sam', where: 'This computer', what: 'Meridian News' },
  { at: minutes(170), until: minutes(140), who: '', where: '', what: 'Quiz Night on Beacon', why: 'Recording' },
  {
    at: minutes(300),
    until: minutes(296),
    who: 'Mila',
    where: 'Kitchen iPad',
    what: 'Orbit of Nobody',
    why: 'A movie came in',
  },
  {
    at: minutes(1500),
    until: minutes(1380),
    who: '',
    where: 'Living room TV',
    what: 'Hockey Night',
    why: 'Living room TV asked for the line',
  },
  { at: minutes(1620), until: minutes(1500), who: 'Theo', where: "Theo's tablet", what: 'Pocket' },
  {
    at: minutes(3100),
    until: minutes(3000),
    who: 'Sam',
    where: "Sam's phone",
    what: 'The Last Ferry',
    why: 'A movie came in',
  },
];

function house(r: Room): House {
  const lists = ready(r, 0.3);
  return {
    ...r.house,
    ...(lists ? { markets: MARKETS_FOUND, countriesFound: COUNTRIES_FOUND, languagesFound: LANGUAGES_FOUND } : {}),
    fetchWhen: r.house.fetchWhen ?? 'free',
    fetchFrom: r.house.fetchFrom ?? 1,
    fetchTo: r.house.fetchTo ?? 6,
    padStart: r.house.padStart ?? 2,
    padStop: r.house.padStop ?? 5,
  };
}

export const PEOPLE: Route[] = [
  ['GET', /^boot$/, (c) => boot(c.room)],
  ['POST', /^setup\/test$/, test],
  ['POST', /^setup$/, setup],
  [
    'POST',
    /^signin$/,
    (c) => {
      if (c.body.password === 'wrong') throw new Refuse(401, 'wrong_password', "That isn't the house password.");
      c.room.settings.boot = 'pick-profile';
      c.room.screen = { ...c.room.screen, name: String(c.body.screen ?? c.room.screen.name) };
      return boot(c.room);
    },
  ],
  ['POST', /^signout$/, (c) => ((c.room.settings.boot = 'signed-out'), NO_CONTENT)],
  ['POST', /^pair$/, pairing],
  [
    'GET',
    /^pair\/(.+)$/,
    (c, secret) => {
      const p = extra(c.room).pair;
      if (p?.secret !== secret || nowMs() - p.at > 300_000) return { state: 'expired' };
      const { pair } = c.room.settings;
      if (!p.approved && !(pair && nowMs() - p.at > pair)) return { state: 'waiting' };
      extra(c.room).pair = undefined;
      c.room.settings.boot = 'pick-profile';
      return { state: 'approved' };
    },
  ],
  [
    'POST',
    /^pair\/approve$/,
    (c) => {
      const code = String(c.body.code ?? '')
        .toUpperCase()
        .replace(/[\s-]/g, '');
      const p = extra(c.room).pair;
      if (code !== 'KTRXWB' && p?.code !== code)
        throw new Refuse(404, 'no_such_code', "That code isn't waiting. Check the screen and try again.");
      if (p) p.approved = true;
      return NO_CONTENT;
    },
  ],
  ['POST', /^profile$/, pick],
  ['POST', /^profiles$/, (c) => person(c, '')],
  ['PUT', /^profiles\/(.+)$/, person],
  [
    'DELETE',
    /^profiles\/(.+)$/,
    (c, pid) => {
      const x = extra(c.room);
      const list = x.profiles.filter((p) => p.id !== pid);
      check(x, list);
      x.profiles = list;
      return NO_CONTENT;
    },
  ],
  ['GET', /^screens$/, (c) => screens(c.room)],
  [
    'PUT',
    /^screens\/([^/]+)$/,
    (c, sid) => {
      const e = c.body as unknown as ScreenEdit;
      const list = screens(c.room);
      if (!list.some((s) => s.id === sid)) throw notHere('That screen');
      extra(c.room).screens = list.map((s) =>
        s.id === sid
          ? {
              ...s,
              ...(e.name ? { name: e.name } : {}),
              ...(e.trust ? { trust: e.trust } : {}),
              first: (e.trust ?? s.trust) !== 'kid' && (e.first ?? !!s.first),
            }
          : s,
      );
      const mine = extra(c.room).screens!.find((s) => s.id === 'here');
      if (mine) c.room.screen = { ...c.room.screen, name: mine.name, trust: mine.trust };
      c.room.send('changed', { what: 'screens' });
      return screens(c.room);
    },
  ],
  [
    'DELETE',
    /^screens\/([^/]+)$/,
    (c, sid) => {
      extra(c.room).screens = screens(c.room).filter((s) => s.id !== sid);
      return screens(c.room);
    },
  ],
  ['GET', /^house$/, (c) => house(c.room)],
  [
    'PUT',
    /^house$/,
    (c) => {
      const { source, disk: _disk, markets: _m, ...rest } = c.body as unknown as House;
      Object.assign(c.room.house, rest);
      if (source)
        c.room.house.source = {
          url: source.url,
          username: source.username,
          ...(source.adminUrl ? { adminUrl: source.adminUrl } : {}),
          hasAdmin: !!source.adminKey || !!source.hasAdmin,
          ...(source.tvUsername ? { tvUsername: source.tvUsername } : {}),
          hasTv: !!source.tvPassword || !!source.hasTv,
          files: 'one',
          ...(source.tvPassword || source.hasTv
            ? {}
            : { tvProblem: "The TV app's own user name and password are not set." }),
        };
      return house(c.room);
    },
  ],
  [
    'POST',
    /^house\/refresh$/,
    (c) => {
      const x = extra(c.room);
      x.loading = nowMs();
      const tell = setInterval(() => {
        const at = catalog(c.room);
        c.room.send('catalog', at);
        if (at.state !== 'loading') clearInterval(tell);
      }, 700);
      return ACCEPTED;
    },
  ],
  ['GET', /^line\/log$/, () => ({ entries: log() })],
  ['DELETE', /^line\/log$/, () => void (cleared = true)],
  ['POST', /^line\/back$/, () => ({ say: 'Living room TV can have the line again.' })],
  ['POST', /^house\/device$/, () => undefined],
  [
    'POST',
    /^house\/password$/,
    (c) => {
      if (c.body.old === 'wrong') throw new Refuse(401, 'bad_password', "That password isn't right.");
      const keys = c.room.tokens.length;
      if (c.body.signOut) c.room.tokens = [];
      return { signedOut: c.body.signOut ? 3 : 0, keys: c.body.signOut ? keys : 0 };
    },
  ],
  [
    'GET',
    /^export$/,
    (c) => ({ format: 1, at: now(), tables: { profiles: extra(c.room).profiles, favorites: c.room.favorites } }),
  ],
  [
    'POST',
    /^import$/,
    (c) => {
      const profiles = (c.body.tables as { profiles?: Profile[] } | undefined)?.profiles;
      if (c.body.format !== 1 || !profiles?.some((p) => p.kind === 'adult'))
        throw new Refuse(
          422,
          'not_an_export',
          "That isn't an export this Tallylamp can read, or there is no adult in it. Nothing was changed.",
        );
      extra(c.room).profiles = profiles;
      c.room.settings.boot = 'pick-profile';
      return NO_CONTENT;
    },
  ],
];
