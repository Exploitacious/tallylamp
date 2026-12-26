import type {
  Card,
  EventCard,
  GuideChannel,
  Scope,
  TitlePage,
  EpisodeLine,
  CopyLine,
  Season,
} from '../src/lib/api/types';
import type { Channel, Event, Program, Title } from '../src/lib/api/model';
import { midnight, now } from './clock.ts';
import { LANG } from './languages.ts';
import { tone, type Logo } from './art.ts';
import { hash, Rand, slug } from './rand.ts';
import {
  ADJ,
  COUNTRIES,
  FILMS_BY_HAND,
  FIRST,
  GENRES,
  LAST,
  MARKETS,
  NETWORKS,
  NOUN,
  PLACE,
  PROGRAMS,
  SHOWS_BY_HAND,
  SINGLES,
  TEAMS,
  type Network,
} from './names.ts';

/** The catalog: a few hundred channels, 2,000 movies, 300 shows and the games around now. Built once, from seeds. */
export interface Chan {
  guide: GuideChannel;
  model: Channel;
  logo?: Logo;
}

const DAY = 86_400;
const dark = new Set<string>(); // logos drawn in dark ink sit on light glass

const channels: Chan[] = [];
const byKey = new Map<string, Chan>();
let number = 2;

function channel(
  name: string,
  net: Pick<Network, 'hue' | 'logo' | 'catchup'>,
  more: Partial<Channel> = {},
  country = 'US',
): Chan {
  const key = `c:${country.toLowerCase()}:${slug(name)}`;
  const r = new Rand(key);
  const kinds = r.chance(0.5) ? ['UHD', 'FHD', 'HD'] : r.chance(0.6) ? ['FHD', 'HD'] : ['HD'];
  const n = number++;
  const logoId = net.logo ? `l-${slug(name)}` : undefined;
  if (net.logo?.kind === 'dark' && logoId) dark.add(logoId);
  const model: Channel = {
    key,
    name,
    number: n,
    type: 'linear',
    country,
    hue: net.hue,
    logoId,
    catchup: net.catchup ?? 0,
    groups: [`${country} | ${net.hue.toUpperCase()}`],
    variants: kinds.map((label, i) => ({
      source: `live:${1000 + n * 4 + i}`,
      rawName: `${country}: ${name.toUpperCase()} ${label}${i === 0 && label === 'UHD' ? '+' : ''}`,
      label,
      claimed: { height: label === 'UHD' ? 2160 : label === 'FHD' ? 1080 : 720, measured: false },
      catchup: net.catchup ?? 0,
      rank: i,
    })),
    ...more,
  };
  const c: Chan = {
    model,
    ...(net.logo ? { logo: net.logo } : {}),
    guide: {
      key,
      name,
      number: n,
      hue: net.hue,
      ...(logoId ? { logo: logoId, plate: dark.has(logoId) ? 'light' : 'dark' } : {}),
      ...(net.catchup ? { catchup: net.catchup } : {}),
      variants: kinds.length,
      ...(r.chance(0.3) ? { spec: r.pick(['1080p60', '1080p30', '720p60']) } : {}),
    },
  };
  channels.push(c);
  byKey.set(key, c);
  return c;
}

const AFFILIATES = NETWORKS.slice(0, 5);
const localKeys: string[] = [];
MARKETS.forEach((market, m) => {
  AFFILIATES.forEach((net, i) => {
    const r = new Rand(`${market}${net.name}`);
    const call = `${m % 2 ? 'W' : 'K'}${'BCDFGHJKLMNPQRSTVWXZ'[r.int(0, 19)]}${'QXZJV'[i]}${'ABCDEFGHJKLMNP'[r.int(0, 13)]}`;
    const c = channel(`${net.name} ${call}`, net, { type: 'local', network: net.name, call, market });
    if (m === 0) localKeys.push(c.model.key);
  });
});
const mineKeys = new Set(localKeys);
for (const net of NETWORKS) {
  mineKeys.add(channel(net.name, net).model.key);
  if (net.west) channel(`${net.name} West`, net);
}
for (const c of COUNTRIES)
  for (const name of c.nets)
    channel(
      name,
      { hue: new Rand(name).pick(['general', 'general', 'film', 'sport', 'news', 'docs'] as const) },
      {},
      c.id.toUpperCase(),
    );
for (const s of SHOWS_BY_HAND.slice(0, 22)) channel(`24/7 ${s.split('|')[0]}`, { hue: 'general' }, { type: 'loop' });
for (let i = 1; i <= 30; i++)
  channel(`Fieldhouse+ ${i}`, { hue: 'sport' }, { type: 'slot', slotLabel: `Fieldhouse+ ${i}` });
// Channels in other languages, for the guide's "Other languages".
for (const [name, lang, country] of [
  ['Canal Sol', 'es', 'MX'],
  ['Noticias Norte', 'es', 'MX'],
  ['Cine Azul', 'es', 'MX'],
  ['Télé Rivage', 'fr', 'FR'],
  ['Vingt Heures', 'fr', 'FR'],
] as const)
  channel(name, { hue: lang === 'fr' ? 'general' : 'film' }, { lang }, country);
// The provider's numbering is chaos; ours is dense, the everyday lineup first.
[...channels]
  .sort((a, b) => Number(mineKeys.has(b.model.key)) - Number(mineKeys.has(a.model.key)))
  .forEach((c, i) => {
    c.model.number = i + 2;
    c.guide.number = i + 2;
  });

export const allChannels = channels;
export const findChannel = (key: string) => byKey.get(key) ?? everything().byKey.get(key);
export const logoOf = (id: string): Logo | undefined => channels.find((c) => c.model.logoId === id)?.logo;

/**
 * What a provider really sends: nine thousand rows in groups nobody would think of. Only the provider groups show them, so the everyday
 * screens stay small. Built when a group is opened.
 */
const BULK = ['AM', 'EU', 'AS', 'VIP'].flatMap((a) =>
  ['US', 'UK', 'DE', 'NL', 'SE', 'PL', 'IT', 'ES', 'PT', 'GR', 'TR', 'RO'].flatMap((b) =>
    ['NEWS', 'SPORT', 'CINEMA', 'KIDS'].slice(0, 2 + (hash(a + b) % 3)).map((k) => `${a} | ${b} | ${k}`),
  ),
);
const BULK_SIZE = 9000;
let bulk: { list: Chan[]; byKey: Map<string, Chan> } | undefined;
function everything(): { list: Chan[]; byKey: Map<string, Chan> } {
  if (bulk) return bulk;
  const list: Chan[] = [];
  const keys = new Map<string, Chan>();
  const words = ['One', 'Two', 'Plus', 'Max', 'Extra', 'Prime', 'World', 'City', 'Gold', 'Nord'];
  for (let i = 0; i < BULK_SIZE; i++) {
    const group = BULK[Math.floor((i / BULK_SIZE) * BULK.length)]!;
    const [, land, kind] = group.split(' | ') as [string, string, string];
    const r = new Rand(`bulk${i}`);
    const name = `${r.pick(PLACE)} ${r.pick(words)} ${i + 1}`;
    const hue = ({ NEWS: 'news', SPORT: 'sport', CINEMA: 'film', KIDS: 'kids' } as const)[kind as 'NEWS'];
    const key = `c:${land.toLowerCase()}:${slug(name)}`;
    const like = channels[i % 5 === 0 ? 0 : r.int(0, 40)]!;
    const c: Chan = {
      model: {
        ...like.model,
        key,
        name,
        number: i + 1,
        country: land,
        hue,
        type: 'linear',
        groups: [group],
        catchup: r.chance(0.04) ? 3 : 0,
      },
      guide: {
        key,
        name,
        number: i + 1,
        hue,
        variants: 1,
        ...(r.chance(0.7) && like.guide.logo ? { logo: like.guide.logo, plate: like.guide.plate } : {}),
        ...(r.chance(0.04) ? { catchup: 3 } : {}),
      },
    };
    list.push(c);
    keys.set(key, c);
  }
  return (bulk = { list, byKey: keys });
}

// ---- titles ----

const HUES: Record<string, Card['hue']> = {
  Documentary: 'docs',
  Family: 'kids',
  Animation: 'kids',
  Kids: 'kids',
  Music: 'music',
  Sport: 'sport',
};
const hueOf = (genres: readonly string[] | undefined) => HUES[genres?.[0] ?? ''] ?? 'film';
export const person = (r: Rand) => `${r.pick(FIRST)} ${r.pick(LAST)}`;

const PLOTS: ((r: Rand) => string)[] = [
  (r) =>
    `${person(r)} comes home to ${r.pick(PLACE)} for a funeral and finds the house already lived in, by someone who knows every story in it.`,
  (r) =>
    `When the last train out of ${r.pick(PLACE)} is cancelled, a conductor, a runaway and a retired judge have one night to decide what they saw.`,
  (r) =>
    `A ${r.pick(['surveyor', 'piano tuner', 'night nurse', 'locksmith', 'court artist', 'pilot'])} is hired for a week's work and stays for eleven years.`,
  (r) =>
    `Two ${r.pick(['sisters', 'brothers', 'rivals', 'old friends'])} inherit a failing ${r.pick(['theater', 'boatyard', 'orchard', 'radio station', 'hotel'])} and one very large secret.`,
  (r) =>
    `The ${r.pick(NOUN).toLowerCase()} has been silent for forty years. Then ${person(r)} hears it, and nobody else does.`,
  (r) => `Everyone in ${r.pick(PLACE)} remembers the storm differently. ${person(r)} was the only one filming.`,
];
export const plot = (r: Rand) => r.pick(PLOTS)(r);

export interface Built {
  title: Title;
  episodes: number[]; // per season
  /** Made in another language and subtitled in English. */
  subs?: boolean;
  /** Written by hand for a purpose, at the end of every list. */
  planted?: boolean;
}
const films: Built[] = [];
const shows: Built[] = [];
const titles = new Map<string, Built>();

function build(kind: 'film' | 'show', name: string, genre: string, i: number, by: Rand): Built | undefined {
  const r = new Rand(`${kind}:${name}`);
  const year = i < 70 || by.chance(0.62) ? by.int(2014, 2026) : by.int(1958, 2013); // the ones on the first screens are recent
  const key = `${kind === 'film' ? 'm' : 's'}:${slug(name)}-${year}`;
  if (titles.has(key)) return undefined;
  const genres = [
    genre,
    ...r.some(
      GENRES.filter((g) => g !== genre && g !== 'Documentary'),
      r.int(0, 2),
    ),
  ];
  const uhd = r.chance(0.22);
  const langs = r.chance(0.14) ? ['fr'] : r.chance(0.08) ? ['es'] : ['en'];
  const n = kind === 'film' ? r.int(1, 4) : 1;
  const ago = i < 40 ? i * 0.7 : i * 0.9;
  const title: Title = {
    key,
    kind,
    name,
    year,
    ...(r.chance(0.93)
      ? { rating: Math.round(Math.min(9.3, r.float(4.6, 8.4) + (r.chance(0.12) ? 1 : 0)) * 10) / 10 }
      : {}),
    genres,
    langs,
    ...(r.chance(0.2)
      ? { collections: [r.pick(['Festival winners', 'Late night', 'One long evening', 'Based on a true story'])] }
      : {}),
    added: new Date((now() - ago * DAY) * 1000).toISOString(),
    ...(i < 6 || r.chance(0.94) ? { posterId: `p-${key}` } : {}),
    ...(i < 40 || r.chance(0.8) ? { backdropId: `w-${key}` } : {}),
    plot: plot(r),
    cast: Array.from({ length: 6 }, () => person(r)),
    director: person(r),
    runtimeMin: kind === 'film' ? r.int(82, 164) : r.pick([24, 28, 44, 52]),
    uhd,
    copies: Array.from({ length: n }, (_, k) => ({
      source: `${kind === 'film' ? 'movie' : 'series'}:${(hash(key) % 90000) + 1000 + k}`,
      rawName: `${k === 0 ? 'EN' : r.pick(['EN', 'FR', 'MULTI', 'ES'])} - ${name} (${year})${uhd && k === 0 ? ' [4K]' : ''}${k === 2 ? ' [MULTI-SUB]' : ''}`,
      lang: k === 0 ? langs[0]! : r.pick(['en', 'fr', 'es']),
      tags: [...(uhd && k === 0 ? ['4K'] : []), ...(k === 2 ? ['Multi-sub'] : [])],
      ext: r.chance(0.6) ? 'mkv' : 'mp4',
      rank: k,
    })),
  };
  const built = {
    title,
    episodes: kind === 'show' ? Array.from({ length: r.int(1, 7) }, () => r.pick([6, 8, 8, 10, 10, 13, 22])) : [],
  };
  titles.set(key, built);
  (kind === 'film' ? films : shows).push(built);
  return built;
}

const SHAPES: ((r: Rand) => string)[] = [
  (r) => `The ${r.pick(ADJ)} ${r.pick(NOUN)}`,
  (r) => `${r.pick(ADJ)} ${r.pick(NOUN)}`,
  (r) => `The ${r.pick(NOUN)} of ${r.pick(PLACE)}`,
  (r) => `${r.pick(NOUN)} and ${r.pick(NOUN)}`,
  (r) => `${r.pick(FIRST)}'s ${r.pick(NOUN)}`,
  (r) => `Return to ${r.pick(PLACE)}`,
  (r) => `After the ${r.pick(NOUN)}`,
  (r) => `${r.pick(FIRST)} ${r.pick(LAST)}`,
  (r) => `The ${r.pick(NOUN)}'s ${r.pick(NOUN)}`,
  (r) => `${r.pick(['Nine', 'Two', 'Seven', 'Forty', 'A Hundred', 'Three'])} ${r.pick(NOUN)}s`,
  (r) => `${r.pick(PLACE)}`,
  (r) => `A ${r.pick(NOUN)} in ${r.pick(PLACE)}`,
];
{
  const r = new Rand('titles');
  FILMS_BY_HAND.forEach((s, i) => build('film', s.split('|')[0]!, s.split('|')[1]!, i, r));
  while (films.length < 2000) build('film', r.pick(SHAPES)(r), r.pick(GENRES), films.length, r);
  SHOWS_BY_HAND.forEach((s, i) => build('show', s.split('|')[0]!, s.split('|')[1]!, i, r));
  while (shows.length < 300) build('show', r.pick(SHAPES)(r), r.pick(GENRES), shows.length, r);
}
/** Titles that are hard to draw, for looking at a page at its worst. They sit at the end of every list. */
function plant(kind: 'film' | 'show', name: string, genre: string, change: Partial<Title>, episodes?: number[]) {
  const b = build(kind, name, genre, 9999, new Rand(`plant:${name}`))!;
  b.planted = true;
  Object.assign(b.title, change);
  for (const k of Object.keys(change) as (keyof Title)[]) if (change[k] === undefined) delete b.title[k];
  if (episodes) b.episodes = episodes;
  return b;
}
export const LONG =
  "The Unreasonably Long and Entirely True Account of the Harbormaster's Second Umbrella, His Brother, and the Winter Nobody Will Discuss";
plant('film', LONG, 'Comedy', { backdropId: undefined, langs: ['en'], year: 2019 });
plant('film', 'Plain Paper', 'Drama', {
  posterId: undefined,
  backdropId: undefined,
  rating: undefined,
  langs: ['en'],
  year: 2022,
});
plant('film', 'Sleeve Notes', 'Music', { posterId: undefined, backdropId: undefined, langs: ['en'], year: 1974 });
plant(
  'show',
  'Harbor Lights Tonight',
  'Drama',
  { langs: ['en'], runtimeMin: 28, year: 2004 },
  [22, 22, 24, 22, 18, 22, 22, 22, 24, 22, 13, 10],
);
plant('show', 'Three Quiet Rooms', 'Documentary', { posterId: undefined, backdropId: undefined, langs: ['en'] }, [4]);
// Some of what is not in English was made elsewhere and has English subtitles; the rest has none.
for (const b of [...films, ...shows]) {
  const lang = b.title.langs?.[0];
  if (!lang || lang === 'en') continue;
  b.title.orig = lang;
  b.subs = hash(b.title.key) % 3 === 0;
}
/** From elsewhere, with names that belong to nobody: subtitled, dubbed, and one with neither. */
function abroad(kind: 'film' | 'show', name: string, genre: string, orig: string, spoken: string, subs: boolean) {
  const b = plant(kind, name, genre, { orig, langs: [spoken], year: 2021 }, kind === 'show' ? [8, 8] : undefined);
  b.title.posterId = `p-${b.title.key}`;
  for (const c of b.title.copies) Object.assign(c, { lang: spoken, rawName: `${spoken.toUpperCase()} - ${name}` });
  b.subs = subs;
}
abroad('film', 'The Salt Orchard', 'Drama', 'ko', 'ko', true);
abroad('show', 'Paper Lantern District', 'Crime', 'ko', 'ko', true);
abroad('film', 'Ferry Street Nine', 'Thriller', 'ko', 'en', false);
abroad('film', 'The Lighthouse Clerk', 'Mystery', 'ja', 'ja', true);
abroad('show', 'The Glass Harbor', 'Drama', 'fr', 'fr', true);
abroad('film', 'Winter in the Valley', 'Drama', 'tr', 'tr', false);
export const allFilms: readonly Built[] = films;
export const allShows: readonly Built[] = shows;

let crowd: Built[] | undefined;
/** As many movies as a real provider has in one language: for scrolling, not for reading. Built when first asked for. */
export function crowdOf(n: number): readonly Built[] {
  if (crowd) return crowd;
  const r = new Rand('crowd');
  crowd = [...films];
  while (crowd.length < n) {
    const like = films[r.int(0, 1999)]!;
    const name = `${r.pick(SHAPES)(r)}`;
    const year = r.int(1931, 2026);
    const key = `m:${slug(name)}-${year}-${crowd.length}`;
    const b: Built = { title: { ...like.title, key, name, year, langs: ['en'] }, episodes: [] };
    titles.set(key, b);
    crowd.push(b);
  }
  return crowd;
}
export const findTitle = (key: string) => titles.get(key);

export function titleCard(b: Built): Card {
  const t = b.title;
  return {
    key: t.key,
    kind: t.kind,
    title: t.name,
    year: t.year,
    rating: t.rating,
    ...(t.posterId ? { poster: t.posterId, tone: tone(t.key) } : {}),
    ...(t.backdropId ? { wide: t.backdropId } : {}),
    hue: hueOf(t.genres),
    ...(t.uhd ? { badges: ['4K'] } : {}),
    ...(t.kind === 'film' ? { play: { key: t.key } } : {}),
  };
}

export function episode(show: Built, season: number, n: number): EpisodeLine {
  const r = new Rand(`${show.title.key}/${season}/${n}`);
  const key = `${show.title.key}/${season}/${n}`;
  return {
    key,
    season,
    number: n,
    name: r.chance(0.9) ? r.pick(SHAPES)(r) : undefined,
    plot: plot(r),
    aired: `${(show.title.year ?? 2020) + season - 1}-0${r.int(1, 9)}-${r.int(10, 28)}`,
    runtimeMin: (show.title.runtimeMin ?? 44) + r.int(-3, 4),
    ...(r.chance(0.9) ? { stillId: `e-${key}` } : {}),
    copies: [
      {
        source: `episode:${hash(key) % 100000}`,
        rawName: `EN - ${show.title.name} S${season} E${n}`,
        lang: 'en',
        ext: 'mkv',
        rank: 0,
      },
    ],
    added: show.title.added,
    seen: false,
  };
}
export function episodeCard(show: Built, season: number, n: number): Card {
  const e = episode(show, season, n);
  return {
    key: e.key,
    kind: 'episode',
    title: show.title.name,
    ...(e.name ? { sub: e.name } : {}),
    ...(e.stillId ? { wide: e.stillId, tone: tone(e.key) } : {}),
    ...(show.title.posterId ? { poster: show.title.posterId } : {}),
    hue: hueOf(show.title.genres),
    play: { key: e.key },
  };
}

export function titlePage(b: Built): TitlePage {
  const t = b.title;
  const copies: CopyLine[] = t.copies.map((c, i) => ({
    source: c.source,
    label: [LANG[c.lang ?? 'en'], ...(c.tags ?? []).filter((x) => x !== '4K')].join(', '),
    spec: c.tags?.includes('4K') ? '2160p' : i === 1 ? '720p' : '1080p',
    rawName: c.rawName,
    best: i === 0,
  }));
  const r = new Rand(`more:${t.key}`);
  const pool = (t.kind === 'film' ? films : shows).filter((x) => x !== b && x.title.genres?.[0] === t.genres?.[0]);
  const seasons: Season[] | undefined =
    t.kind === 'show'
      ? b.episodes.map((n, s) => ({
          number: s + 1,
          name: `Season ${s + 1}`,
          episodes: Array.from({ length: n }, (_, e) => episode(b, s + 1, e + 1)),
        }))
      : undefined;
  return {
    card: titleCard(b),
    title: t,
    copies,
    ...(seasons ? { seasons } : {}),
    more: [
      {
        id: 'similar',
        title: 'More like this',
        shape: 'poster',
        cards: r.some(pool, 14).map(titleCard),
      },
      ...(t.cast
        ? [
            {
              id: 'cast',
              title: `With ${t.cast[0]}`,
              shape: 'poster',
              cards: r.some(t.kind === 'film' ? films : shows, 6).map(titleCard),
            },
          ]
        : []),
    ],
  };
}

// ---- guide ----

const programs = new Map<string, Program[]>();

/** One day of a channel, midnight to midnight, from its own seed. */
function day(c: Chan, at: number): Program[] {
  const from = midnight(at);
  const id = `${c.model.key}@${from}`;
  let list = programs.get(id);
  if (list) return list;
  const r = new Rand(id);
  list = [];
  const own = c.model.type === 'loop' ? [{ t: c.model.name.replace('24/7 ', ''), m: [30] }] : PROGRAMS[c.model.hue]!;
  let t = from - (r.chance(0.5) ? 1800 : 0);
  while (t < from + DAY) {
    if (c.model.hue === 'film' && c.model.type !== 'loop') {
      const f = r.pick(films).title;
      const m = Math.ceil((f.runtimeMin ?? 100) / 15) * 15;
      list.push({ s: t, e: t + m * 60, t: f.name, sub: String(f.year), h: 'film', f: 8 | (r.chance(0.08) ? 16 : 0) });
      t += m * 60;
      continue;
    }
    const p = r.pick(own);
    const m = r.pick(p.m);
    const news = c.model.hue === 'general' && /News/.test(p.t);
    const live = c.model.hue === 'sport' && / at |Golf|Motor/.test(p.t);
    list.push({
      s: t,
      e: t + m * 60,
      t: p.t,
      ...('subs' in p && p.subs ? { sub: r.pick(p.subs as string[]), n: `S${r.int(1, 9)} E${r.int(1, 24)}` } : {}),
      h: news ? 'news' : c.model.hue,
      f: (live ? 2 : 0) | (r.chance(0.18) && !live ? 1 : r.chance(0.25) ? 4 : 0),
    });
    t += m * 60;
  }
  if (programs.size > 4000) programs.clear();
  programs.set(id, list);
  return list;
}
const HORIZON = 4 * DAY;

export function schedule(c: Chan, from: number, to: number): Program[] {
  if (c.model.type === 'slot' || hash(c.model.key) % 17 === 3) return []; // some channels have no listings, like in life
  const out: Program[] = [];
  const end = Math.min(to, midnight(now()) + HORIZON);
  const start = Math.max(from, midnight(now()) - Math.max(1, c.model.catchup) * DAY);
  for (let d = midnight(start); d < end; d = midnight(d + DAY + 7200))
    for (const p of day(c, d)) {
      const at = Math.max(p.s, out[out.length - 1]?.e ?? 0); // the one that runs past midnight cuts into the next day
      if (p.e > start && p.s < end && p.e - at >= 600) out.push(at === p.s ? p : { ...p, s: at });
    }
  return out;
}

export function channelCard(c: Chan, at = now()): Card {
  const list = schedule(c, at - 4 * 3600, at + 6 * 3600);
  const i = list.findIndex((p) => p.s <= at && at < p.e);
  const p = list[i];
  const g = c.guide;
  return {
    key: g.key,
    kind: 'channel',
    title: g.name,
    number: g.number,
    hue: g.hue,
    ...(g.logo ? { logo: g.logo, plate: g.plate } : {}),
    ...(p ? { on: { title: p.t, start: p.s, stop: p.e, ...(list[i + 1] ? { next: list[i + 1]!.t } : {}) } } : {}),
    play: { key: g.key },
  };
}

const foreign = (c: Chan, mine: readonly string[]) => !!c.model.lang && !mine.includes(c.model.lang);

export function scopes(favorites: number, lists: Scope[], mine: readonly string[] = ['en']): Scope[] {
  const n = (f: (c: Chan) => boolean) => channels.filter(f).length;
  const others = n((c) => foreign(c, mine));
  const linear = (c: Chan) => c.model.type === 'linear' && c.model.country === 'US';
  return [
    { id: 'fav', name: 'Favorites', kind: 'personal', count: favorites },
    { id: 'mine', name: 'My channels', kind: 'lineup', count: mineKeys.size },
    { id: 'local', name: 'Local', kind: 'lineup', count: n((c) => c.model.type === 'local') },
    ...(others ? [{ id: 'other-languages', name: 'Other languages', kind: 'personal', count: others }] : []),
    ...lists,
    ...(
      [
        ['news', 'News'],
        ['sport', 'Sports'],
        ['film', 'Movies'],
        ['kids', 'Kids'],
        ['docs', 'Documentaries'],
        ['music', 'Music'],
        ['general', 'Entertainment'],
      ] as const
    ).map(([id, name]) => ({ id, name, kind: 'genre', hue: id, count: n((c) => linear(c) && c.model.hue === id) })),
    { id: 'loop', name: '24/7', kind: 'genre', count: n((c) => c.model.type === 'loop') },
    ...COUNTRIES.map((c) => ({
      id: `country:${c.id}`,
      name: c.name,
      kind: 'country',
      count: n((x) => x.model.country === c.id.toUpperCase()),
    })),
    { id: 'group:US | SPORT', name: 'US | SPORT', kind: 'group', count: n((c) => c.model.hue === 'sport') },
    { id: 'group:US | NEWS', name: 'US | NEWS', kind: 'group', count: n((c) => c.model.hue === 'news') },
    ...BULK.map((g) => ({ id: `group:${g}`, name: g, kind: 'group', count: Math.round(BULK_SIZE / BULK.length) })),
    { id: 'group:*', name: 'Everything', kind: 'group', count: BULK_SIZE },
  ];
}
export function inScope(
  scope: string,
  favorites: readonly string[],
  lists: ReadonlyMap<string, readonly string[]>,
  mine: readonly string[] = ['en'],
): Chan[] {
  if (scope === 'other-languages') return channels.filter((c) => foreign(c, mine));
  const pick = (keys: readonly string[]) => keys.map((k) => byKey.get(k)).filter((c): c is Chan => !!c);
  if (scope === 'fav') return pick(favorites);
  if (scope === 'mine')
    return channels.filter((c) => mineKeys.has(c.model.key)).sort((a, b) => a.model.number - b.model.number);
  if (scope === 'local') return channels.filter((c) => c.model.type === 'local');
  if (scope === 'loop') return channels.filter((c) => c.model.type === 'loop');
  if (scope.startsWith('list:')) return pick(lists.get(scope) ?? []);
  if (scope.startsWith('country:')) return channels.filter((c) => c.model.country?.toLowerCase() === scope.slice(8));
  if (scope === 'group:*') return everything().list;
  if (scope.startsWith('group:')) {
    const own = channels.filter((c) => c.model.groups?.includes(scope.slice(6)));
    return own.length ? own : everything().list.filter((c) => c.model.groups?.includes(scope.slice(6)));
  }
  return channels.filter((c) => c.model.type === 'linear' && c.model.country === 'US' && c.model.hue === scope);
}

// ---- events ----

const iso = (t: number) => new Date(t * 1000).toISOString();

/** Games around now: a few on, more tonight, the rest of the week, and the ones whose names gave no time. */
function buildEvents(busy = false): EventCard[] {
  const r = new Rand('events');
  const slots = channels.filter((c) => c.model.type === 'slot');
  const base = Math.floor(now() / 1800) * 1800;
  const starts = [
    -5400,
    -3600,
    -3600,
    -1800,
    -1800,
    1800,
    3600,
    3600,
    5400,
    7200,
    9000,
    20 * 3600,
    22 * 3600,
    22.5 * 3600,
    23 * 3600,
    24 * 3600,
    44 * 3600,
    46 * 3600,
    47 * 3600,
    70 * 3600,
    71 * 3600,
    95 * 3600,
    120 * 3600,
    0,
    0,
    0,
  ];
  const out: EventCard[] = [];
  const kinds = Object.keys(TEAMS);
  starts.forEach((off, i) => {
    const undated = i >= starts.length - 3;
    const t = TEAMS[kinds[i % kinds.length]!]!;
    const single = i % 9 === 7 ? SINGLES[Math.floor(i / 9) % SINGLES.length]! : undefined;
    const [away, home] = r.some(t.names, 2) as [string, string];
    const begins = undated ? 0 : base + off;
    const minutes = single?.minutes ?? t.minutes;
    const league = single?.league ?? t.league;
    const sport = single?.sport ?? t.sport;
    const title =
      single?.title ?? (sport === 'Soccer' || sport === 'Boxing' ? `${home} vs ${away}` : `${away} at ${home}`);
    const ends = undated ? 0 : begins + minutes * 60;
    const feeds = r.some(slots, i % 4 === 1 ? 3 : i % 5 === 0 ? 2 : 1).map((c, k) => ({
      channel: c.model.key,
      source: c.model.variants[0]!.source,
      label: k === 0 ? c.model.slotLabel! : k === 1 && !single ? `${home} call` : c.model.slotLabel!,
    }));
    const team = (n: string) => ({ name: n, key: `t:${slug(league)}:${slug(n)}` });
    const e: Event = {
      key: `e:${undated ? 'undated' : new Date(begins * 1000).toISOString().slice(0, 10).replace(/-/g, '')}:${slug(title)}`,
      title,
      ...(single ? {} : { home: team(home), away: team(away) }),
      league,
      sport,
      start: undated ? '0001-01-01T00:00:00Z' : iso(begins),
      stop: undated ? '0001-01-01T00:00:00Z' : iso(ends),
      feeds,
      hue: single?.sport === 'Shows' ? 'music' : 'sport',
    };
    out.push({ ...e, begins, ends, state: 'later' });
  });
  return busy ? [...out, ...saturday(slots)] : out;
}

/** `busy:1`: a Saturday in winter, with everything the provider has slots for and a tournament on nineteen mats. */
function saturday(slots: Chan[]): EventCard[] {
  const r = new Rand('saturday');
  const base = Math.floor(now() / 1800) * 1800;
  const out: EventCard[] = [];
  const add = (
    league: string,
    sport: string,
    title: string,
    off: number,
    minutes: number,
    more: Partial<Event> = {},
  ) => {
    const dated = off > -9e8;
    const begins = dated ? base + off * 60 : 0;
    const ends = dated ? begins + minutes * 60 : 0;
    const feeds = r.some(slots, r.pick([1, 1, 1, 2, 3])).map((c) => ({
      channel: c.model.key,
      source: c.model.variants[0]!.source,
      label: c.model.slotLabel!,
    }));
    out.push({
      key: `e:busy${out.length}:${slug(title)}`,
      title,
      league,
      sport,
      start: iso(begins),
      stop: iso(ends),
      feeds,
      hue: 'sport',
      ...more,
      begins,
      ends,
      state: 'later',
    });
  };
  const versus = (
    league: string,
    sport: string,
    names: readonly string[],
    offs: number[],
    minutes: number,
    how = 'at',
  ) => {
    const left = r.some(names, names.length);
    for (const off of offs) {
      const [away, home] = [left.pop() ?? r.pick(names), left.pop() ?? r.pick(names)];
      const side = (n: string) => ({ name: n, key: `t:${slug(league)}:${slug(n)}` });
      add(league, sport, how === 'at' ? `${away} at ${home}` : `${home} vs ${away}`, off, minutes, {
        home: side(home),
        away: side(away),
      });
    }
  };
  const towns = r.some(PLACE, 40);
  const team = (list: readonly string[]) => towns.map((t, i) => `${t} ${list[i % list.length]}`);
  versus(
    'NIHL',
    'Hockey',
    team(['Ravens', 'Comets', 'Foxes', 'Seals']),
    [-70, -70, -65, -10, 50, 50, 55, 110, 115, 170],
    160,
  );
  versus(
    'ABL',
    'Basketball',
    team(['Pilots', 'Monarchs', 'Owls', 'Mariners']),
    [-60, -30, -30, 20, 50, 80, 80, 140, 140],
    150,
  );
  versus(
    'College basketball',
    'Basketball',
    team(['State', 'Tech', 'A&M']),
    [-90, -90, -60, -60, -60, 0, 0, 30, 60, 60, 60, 90, 120, 120, 150, 180],
    125,
  );
  versus(
    'Premier Division',
    'Soccer',
    team(['United', 'City', 'Rovers', 'Town']),
    [900, 900, 900, 930, 1050],
    115,
    'vs',
  );
  versus('Junior hockey', 'Hockey', team(['Kings', 'Storm']), [-20, 10, 40, 100], 150);
  versus('College volleyball', 'Volleyball', team(['State', 'College']), [-40, 20, 80, 80], 130);
  for (let i = 1; i <= 19; i++)
    add('College wrestling', 'Wrestling', 'Queen of the South Duals', -100, 400, { note: `Mat ${i}` });
  add('Motorsport', 'Racing', 'Verona Grand Prix, qualifying', 40, 90);
  add('Darts', 'Darts', 'World Championship, evening session', -45, 240, { note: 'Day 9' });
  add('Boxing', 'Boxing', 'Okafor vs Thackeray, undercard and main event', 110, 240);
  for (const t of ['Tamsin Relays', 'Regional Finals, session 2', 'Harbor Classic', 'Winter Invitational'])
    add('College swimming', 'Swimming', t, -1e9, 0);
  for (let i = 0; i < 14; i++)
    add('College football', 'Football', `${towns[i % towns.length]} at ${towns[(i * 3 + 7) % towns.length]}`, -1e9, 0, {
      stale: true,
    });
  return out;
}
const events = buildEvents();
let busyDay: EventCard[] | undefined;
export function allEvents(busy = false): EventCard[] {
  const t = now();
  return (busy ? (busyDay ??= buildEvents(true)) : events).map((e) => ({
    ...e,
    state: !e.begins
      ? 'undated'
      : e.begins <= t
        ? e.ends > t
          ? 'live'
          : 'over'
        : e.begins - t < 5400
          ? 'soon'
          : 'later',
  }));
}
export function eventCard(e: EventCard): Card {
  return {
    key: e.key,
    kind: 'event',
    title: e.title,
    sub: e.league,
    hue: e.hue,
    ...(e.begins ? { starts: e.begins, ends: e.ends } : {}),
    ...(e.state === 'live' ? { on: { title: e.title, start: e.begins, stop: e.ends } } : {}),
    play: { key: e.key },
  };
}

// ---- what the lists turned out to hold: for first run and settings ----

const found = (list: [string, string, number][]) => list.map(([id, name, count]) => ({ id, name, count }));
export const MARKETS_FOUND = [...MARKETS]
  .sort((a, b) => a.localeCompare(b))
  .map((name) => ({ id: name, name, count: new Rand(`found:${name}`).int(3, 9) }));
export const COUNTRIES_FOUND = found([
  ['US', 'United States', 1904],
  ['UK', 'United Kingdom', 612],
  ['CA', 'Canada', 388],
  ['FR', 'France', 341],
  ['DE', 'Germany', 297],
  ['ES', 'Spain', 233],
  ['IT', 'Italy', 219],
  ['MX', 'Mexico', 148],
  ['AU', 'Australia', 96],
  ['BR', 'Brazil', 90],
  ['PT', 'Portugal', 71],
  ['NL', 'Netherlands', 66],
  ['IE', 'Ireland', 31],
]);
export const LANGUAGES_FOUND = found([
  ['en', 'English', 41_202],
  ['fr', 'French', 18_944],
  ['es', 'Spanish', 14_120],
  ['ar', 'Arabic', 11_873],
  ['de', 'German', 9_604],
  ['it', 'Italian', 7_310],
  ['pt', 'Portuguese', 6_212],
  ['tr', 'Turkish', 5_480],
  ['hi', 'Hindi', 4_913],
  ['pl', 'Polish', 3_760],
  ['nl', 'Dutch', 2_944],
  ['el', 'Greek', 1_608],
  ['sq', 'Albanian', 1_322],
  ['ro', 'Romanian', 1_190],
  ['sv', 'Swedish', 1_020],
  ['ja', 'Japanese', 744],
  ['ko', 'Korean', 690],
]);
