import type { ChannelGuide, GuideOption, Guides, GuideSource } from '../src/lib/api/types';
import type { Program } from '../src/lib/api/model';
import { allChannels } from './catalog';
import { now } from './clock';
import type { Route } from './routes';
import type { Room } from './state';

/** Program guides beside the provider's: one that works, one in trouble, and some on offer. */
const HOST = 'guides.example';
const OFFERS = [
  { id: 'us', name: 'United States', note: 'Cable and national channels', country: 'US', mb: 7, ours: true },
  {
    id: 'us-local',
    name: 'United States, local stations',
    note: 'Every station by its call sign',
    country: 'US',
    mb: 55,
    ours: true,
  },
  { id: 'us-teams', name: 'United States, team channels', note: 'Games by team', country: 'US', mb: 1, ours: true },
  { id: 'uk', name: 'United Kingdom', note: 'Freeview, Sky and more', country: 'UK', mb: 3 },
  { id: 'ca', name: 'Canada', note: 'English and French channels', country: 'CA', mb: 7 },
  { id: 'de', name: 'Germany', note: 'National channels', country: 'DE', mb: 4 },
].map((o) => ({ ...o, host: HOST }));

const rooms = new WeakMap<Room, { sources: GuideSource[]; chosen: Map<string, { guide: string; id: string }> }>();
function guidesOf(room: Room) {
  let g = rooms.get(room);
  if (!g) {
    const t = now();
    const base = { on: true, host: HOST, fetched: t - 5 * 3600, next: t + 19 * 3600 };
    g = {
      sources: [
        { ...base, id: 'us', name: 'United States', country: 'US', channels: 212, until: t + 3 * 86_400 },
        {
          ...base,
          id: 'mine',
          name: 'The one on the shelf',
          host: 'nas.home',
          channels: 0,
          problem: "Its server isn't answering.",
        },
      ],
      chosen: new Map(),
    };
    rooms.set(room, g);
  }
  return g;
}
function answer(room: Room): Guides {
  const { sources } = guidesOf(room);
  return {
    sources,
    offers: OFFERS.filter((o) => !sources.some((s) => s.id === o.id)),
    own: now() + 6 * 3600,
    ownChannels: 180,
  };
}
/** What a channel follows. Every seventh follows nothing, as in life. */
export function guideOf(room: Room, key: string, name: string, i: number): ChannelGuide | undefined {
  const chosen = guidesOf(room).chosen.get(key);
  if (chosen && !chosen.id) return undefined;
  if (!chosen && i % 7 === 6) return undefined;
  return {
    guide: 'us',
    id: chosen?.id ?? key,
    channel: chosen?.id ?? `${name} HD`,
    why: chosen ? 'chosen' : 'name',
    compared: 8,
    agree: 100,
    until: now() + 3 * 86_400,
  };
}
/** What a better guide says about a program, made from its name so that it stays the same. */
export function factsOf(p: Program): { rating?: string; year?: number; aired?: string; art?: string } {
  const n = [...p.t].reduce((a, c) => a + c.charCodeAt(0), 0);
  const art = `w-${p.t}`;
  if (p.h === 'film') return { rating: ['PG', 'PG-13', 'R'][n % 3]!, year: 1960 + (n % 60), art };
  if (p.h === 'news' || p.h === 'sport') return {};
  return { rating: ['TV-G', 'TV-PG', 'TV-14'][n % 3]!, aired: `20${10 + (n % 15)}-0${1 + (n % 9)}-1${n % 10}`, art };
}

export const GUIDES: Route[] = [
  ['GET', /^guides$/, (c) => answer(c.room)],
  [
    'POST',
    /^guides$/,
    (c) => {
      const g = guidesOf(c.room);
      const b = c.body as { offer?: string; address?: string; name?: string };
      const o = OFFERS.find((x) => x.id === b.offer);
      const host = o?.host ?? new URL(b.address ?? 'http://nowhere').host;
      const s: GuideSource = {
        id: o?.id ?? `g${g.sources.length}`,
        name: b.name ?? o?.name ?? host,
        host,
        on: true,
        busy: true,
        channels: 0,
      };
      g.sources = [...g.sources, s];
      setTimeout(() => {
        g.sources = g.sources.map((x) =>
          x.id === s.id
            ? { ...s, busy: false, fetched: now(), next: now() + 86_400, channels: 96, until: now() + 3 * 86_400 }
            : x,
        );
        c.room.send('changed', { what: 'guides' });
      }, 1500);
      return answer(c.room);
    },
  ],
  ['POST', /^guides\/([^/]+)\/check$/, (c) => answer(c.room)],
  [
    'PUT',
    /^guides\/([^/]+)$/,
    (c, id) => {
      const g = guidesOf(c.room);
      g.sources = g.sources.map((x) => (x.id === id ? { ...x, ...c.body } : x));
      return answer(c.room);
    },
  ],
  [
    'DELETE',
    /^guides\/([^/]+)$/,
    (c, id) => {
      const g = guidesOf(c.room);
      g.sources = g.sources.filter((x) => x.id !== id);
      return answer(c.room);
    },
  ],
  [
    'GET',
    /^channels\/([^/]+)\/guide$/,
    (c, key): GuideOption[] => {
      const q = (c.q.get('q') ?? '').toLowerCase();
      const named = allChannels
        .map((x) => x.model)
        .filter((m) => (q ? m.name.toLowerCase().includes(q) : m.key === key));
      return named
        .slice(0, 30)
        .map((m) => ({ guide: 'us', from: 'United States', id: m.key, channel: `${m.name} HD`, likely: !q }));
    },
  ],
  [
    'PUT',
    /^channels\/([^/]+)\/guide$/,
    (c, key) => void guidesOf(c.room).chosen.set(key, c.body as { guide: string; id: string }),
  ],
  ['DELETE', /^channels\/([^/]+)\/guide$/, (c, key) => void guidesOf(c.room).chosen.delete(key)],
];
