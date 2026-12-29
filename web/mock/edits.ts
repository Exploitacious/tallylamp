import type {
  BringMatch,
  ChannelChange,
  ChannelDetail,
  ChannelEdit,
  ChannelsChange,
  ChannelsChanged,
  Group,
  GroupChange,
  GroupRules,
  GuideWindow,
  Locks,
  Scope,
} from '../src/lib/api/types';
import { allChannels, channelCard, findChannel, scopes as provided } from './catalog.ts';
import { now } from './clock.ts';
import { NO_CONTENT, Refuse, type Call, type Route } from './routes.ts';
import type { Room } from './state.ts';

/** What a house changed about its channels, in a pretend one: enough to rename, group, lock and unlock. The PIN is 1234. */
interface Edits {
  channels: Map<string, ChannelEdit>;
  groups: Group[];
  rules: GroupRules;
  locks: Locks;
}
const kept = new WeakMap<Room, Edits>();
const editsOf = (r: Room): Edits => {
  let e = kept.get(r);
  if (!e)
    kept.set(
      r,
      (e = {
        channels: new Map(),
        groups: [],
        rules: { by: 'ours', clean: false },
        locks: { minutes: 0, start: false, settings: false, asks: true, pin: true, door: true },
      }),
    );
  return e;
};
export const locksOf = (r: Room): Locks => ({
  ...editsOf(r).locks,
  any: [...editsOf(r).channels.values()].some((x) => x.locked),
});
const shut = (r: Room, key: string) => !!editsOf(r).channels.get(key)?.locked && !editsOf(r).locks.open;

/** An answer about channels with what the house changed laid over it. */
export function laid(r: Room, g: GuideWindow): GuideWindow {
  const e = editsOf(r);
  if (!e.channels.size) return g;
  return {
    ...g,
    version: g.version + [...e.channels.values()].length,
    channels: g.channels.map((c) => {
      const x = e.channels.get(c.key);
      return x
        ? {
            ...c,
            name: x.name || c.name,
            number: x.number || c.number,
            ...(x.locked ? { lock: shut(r, c.key) ? 'shut' : 'open' } : {}),
          }
        : c;
    }),
    rows: g.rows.map((row, i) => (shut(r, g.channels[i]!.key) ? [] : row)),
  };
}
export function laidDetail(r: Room, d: ChannelDetail): ChannelDetail {
  const x = editsOf(r).channels.get(d.card.key);
  if (!x) return d;
  const { on, ...card } = d.card;
  const closed = shut(r, d.card.key);
  return {
    ...d,
    edit: x,
    was: { name: d.card.title, number: d.card.number ?? 0 },
    schedule: closed ? [] : d.schedule,
    card: {
      ...card,
      ...(on && !closed ? { on } : {}),
      title: x.name || card.title,
      number: x.number || card.number || 0,
      ...(x.locked ? { lock: closed ? 'shut' : 'open' } : {}),
    },
  };
}
export const houseScopes = (r: Room): Scope[] =>
  editsOf(r).groups.map((g) => ({ id: g.id, name: g.name, kind: 'house', count: g.count }));
export const refuseShut = (r: Room, key: string): void => {
  if (shut(r, key)) throw new Refuse(403, 'locked', "This is locked. A grown-up's PIN opens it.");
};

function change(c: Call, keys: string[], set: ChannelChange): ChannelsChanged {
  const e = editsOf(c.room);
  const out: ChannelsChanged = { count: keys.length };
  for (const key of keys) {
    const was = findChannel(key)?.model;
    const x: ChannelEdit = { ...e.channels.get(key) };
    if (set.name !== undefined) x.name = set.name;
    if (set.number) {
      const had = allChannels.find((v) => v.model.number === set.number && v.model.key !== key)?.model;
      if (had) out.say = `${had.name} had number ${had.number}. It has ${was?.number} now.`;
    }
    if (set.number !== undefined) x.number = set.number;
    if (set.logo !== undefined) x.logo = set.logo.startsWith('http') ? 'own' : set.logo;
    if (set.shift !== undefined) x.shift = set.shift;
    if (set.locked !== undefined) x.locked = set.locked;
    if (Object.values(x).some(Boolean)) e.channels.set(key, x);
    else e.channels.delete(key);
    if (set.hidden !== undefined) c.room.hidden[set.hidden ? 'add' : 'delete'](key);
  }
  c.room.send('changed', { what: 'channels' });
  return out;
}

/** As the server does: a change asked with ?undo=1 names itself, and that name gives everything back. */
function named(c: Call, run: () => ChannelsChanged): ChannelsChanged {
  const e = editsOf(c.room);
  const had = structuredClone({ channels: e.channels, groups: e.groups });
  const out = run();
  if (c.q.get('undo') !== '1') return out;
  const undo = `c${c.room.undos.size + 1}${Math.random().toString(36).slice(2, 6)}`;
  c.room.undos.set(undo, () => {
    Object.assign(e, had);
    c.room.send('changed', { what: 'channels' });
  });
  return { ...out, undo };
}

export const editRoutes: Route[] = [
  [
    'POST',
    /^unlock$/,
    (c) => {
      if (c.body.pin !== '1234') throw new Refuse(403, 'wrong_pin', "That PIN isn't right. Tries left: 4.");
      const l = editsOf(c.room).locks;
      l.open = true;
      if (l.minutes > 0) l.until = now() + l.minutes * 60;
      return locksOf(c.room);
    },
  ],
  ['DELETE', /^unlock$/, (c) => ((editsOf(c.room).locks.open = false), locksOf(c.room))],
  ['PUT', /^screens\/([^/]+)\/locks$/, (c) => Object.assign(editsOf(c.room).locks, c.body)],
  [
    'GET',
    /^channels\/edits$/,
    (c) => ({
      channels: [...editsOf(c.room).channels].map(([key, edit]) => {
        const ch = findChannel(key)!;
        const card = channelCard(ch);
        return { card: { ...card, title: edit.name || card.title }, edit, was: { name: card.title } };
      }),
    }),
  ],
  [
    'POST',
    /^channels\/edit$/,
    (c) =>
      named(c, () => {
        const q = c.body as unknown as ChannelsChange;
        const e = editsOf(c.room);
        const keys = q.keys ?? allChannels.slice(0, 40).map((x) => x.model.key);
        if (q.reset) keys.forEach((k) => e.channels.delete(k));
        for (const g of e.groups) {
          if (q.into?.includes(g.id)) g.keys = [...new Set([...(g.keys ?? []), ...keys])];
          if (q.outOf?.includes(g.id)) g.keys = (g.keys ?? []).filter((k) => !keys.includes(k));
          g.count = g.keys?.length ?? 0;
        }
        return change(c, keys, q.set);
      }),
  ],
  [
    'POST',
    /^channels\/undo\/(.+)$/,
    (c, press) => {
      const back = c.room.undos.get(press);
      if (!back) throw new Refuse(410, 'gone', "It's too late to undo this.");
      c.room.undos.delete(press);
      back();
      return { count: 1 };
    },
  ],
  ['PUT', /^channels\/([^/]+)$/, (c, key) => named(c, () => change(c, [key], c.body as ChannelChange))],
  [
    'DELETE',
    /^channels\/([^/]+)$/,
    (c, key) => named(c, () => (editsOf(c.room).channels.delete(key), change(c, [key], {}))),
  ],
  [
    'GET',
    /^groups$/,
    (c) => {
      const e = editsOf(c.room);
      const rest = provided(0, []).filter((s) => s.kind !== 'personal');
      return { groups: [...e.groups, ...rest.map((s) => ({ ...s, was: undefined }))], rules: e.rules };
    },
  ],
  ['PUT', /^groups$/, (c) => ({ groups: editsOf(c.room).groups, rules: Object.assign(editsOf(c.room).rules, c.body) })],
  [
    'POST',
    /^groups\/preview$/,
    () =>
      provided(0, [])
        .filter((s) => s.kind === 'group')
        .map((s) => ({ id: s.id, was: s.name, name: s.name.replace(/^[^|]*\|\s*/, '') })),
  ],
  [
    'POST',
    /^groups$/,
    (c) => {
      const q = c.body as GroupChange;
      const e = editsOf(c.room);
      const g: Group = {
        id: `house:${e.groups.length + 1}`,
        name: q.name ?? '',
        kind: 'house',
        count: q.keys?.length ?? 0,
        keys: q.keys ?? [],
      };
      e.groups.push(g);
      return g;
    },
  ],
  [
    'PUT',
    /^groups\/(.+)$/,
    (c, id) => {
      const g = editsOf(c.room).groups.find((x) => x.id === id);
      return Object.assign(g ?? { id, kind: 'group', count: 0 }, c.body);
    },
  ],
  [
    'DELETE',
    /^groups\/(.+)$/,
    (c, id) => {
      const e = editsOf(c.room);
      e.groups = e.groups.filter((g) => g.id !== id);
      return NO_CONTENT;
    },
  ],
  ['PUT', /^scopes\/(.+)$/, () => NO_CONTENT],
  ['PUT', /^hidden$/, () => NO_CONTENT],
  ['GET', /^hidden$/, () => ({ channels: [], groups: [] })],
  [
    'POST',
    /^bring\/match$/,
    (c): BringMatch => ({
      format: 'names',
      groups: [],
      lists: [
        {
          for: 'favorites',
          rows: String(c.body.text)
            .split('\n')
            .filter(Boolean)
            .map((said) => {
              const like = allChannels.filter((x) => x.model.name.toLowerCase().includes(said.trim().toLowerCase()));
              const cards = like.slice(0, 5).map((x) => channelCard(x));
              return like.length === 1
                ? { said, how: 'sure', key: like[0]!.model.key, cards }
                : { said, how: like.length ? 'unsure' : 'none', cards };
            }),
        },
      ],
    }),
  ],
  ['PUT', /^bring$/, () => NO_CONTENT],
];
