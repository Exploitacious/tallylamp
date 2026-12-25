import type {
  Browse,
  Card,
  CopyLine,
  EpisodeLine,
  Facet,
  Jump,
  Row,
  Season,
  SeenRequest,
  TitlePage,
} from '../src/lib/api/types';
import type { FilmStatus } from '../src/lib/api/model';
import {
  allFilms,
  allShows,
  crowdOf,
  episode,
  episodeCard,
  findTitle,
  inScope,
  schedule,
  titleCard,
  titlePage,
  type Built,
} from './catalog.ts';
import { now } from './clock.ts';
import { follows, LANG, speechLine } from './languages.ts';
import { onShelves } from './taste.ts';
import { hash, slug } from './rand.ts';
import { NO_CONTENT, notHere, type Call, type Route } from './routes.ts';
import { formerPlace, type Room } from './state.ts';

/** Movies and shows: the shelves, the wall, a title's page, bringing one into the house, and what an adult corrects. */

// ---- the wall ----

const sortName = (s: string) => s.replace(/^(?:The|An?) /i, '');
const letter = (s: string) => {
  const c = sortName(s).slice(0, 1).toUpperCase();
  return c >= 'A' && c <= 'Z' ? c : '#';
};
const byName = new Intl.Collator('en');

type Test = (b: Built) => boolean;

function tests(c: Call): Map<string, Test> {
  const g = (k: string) => c.q.get(k) ?? '';
  const out = new Map<string, Test>();
  const words = g('q').toLowerCase();
  if (g('genre')) out.set('genre', (b) => !!b.title.genres?.some((x) => slug(x) === slug(g('genre'))));
  if (g('decade')) out.set('decade', (b) => Math.floor((b.title.year ?? 0) / 10) * 10 === Number(g('decade')));
  if (g('rating')) out.set('rating', (b) => (b.title.rating ?? 0) >= Number(g('rating')));
  const { follow, languages } = c.room.prefs;
  // A chosen language is that language; without one it is what this person can follow.
  if (!g('lang')) out.set('lang', (b) => follows(b, follow, languages));
  else if (g('lang') !== 'any') out.set('lang', (b) => !!b.title.langs?.includes(g('lang')));
  if (g('uhd')) out.set('uhd', (b) => !!b.title.uhd);
  if (g('unseen')) out.set('unseen', (b) => !c.room.seen.has(b.title.key));
  if (g('house')) out.set('house', (b) => c.room.inHouse.has(b.title.key));
  if (g('collection')) out.set('collection', (b) => !!b.title.collections?.some((x) => slug(x) === g('collection')));
  if (words) out.set('q', (b) => b.title.name.toLowerCase().includes(words));
  return out;
}

/** Sorting a crowd takes a moment; a page of it should not. */
const kept = new Map<string, readonly Built[]>();
function sorted(kind: string, sort: string, big: boolean): readonly Built[] {
  const all = kind === 'shows' ? allShows : big ? crowdOf(100_000) : allFilms;
  if (sort === 'new') return all;
  const id = `${kind}/${sort}/${big}`;
  let list = kept.get(id);
  if (!list) {
    const names = new Map(all.map((b) => [b, sortName(b.title.name)]));
    list = [...all].sort((a, b) =>
      sort === 'rating'
        ? (b.title.rating ?? 0) - (a.title.rating ?? 0)
        : sort === 'year'
          ? (b.title.year ?? 0) - (a.title.year ?? 0)
          : Number(letter(b.title.name) === '#') - Number(letter(a.title.name) === '#') ||
            byName.compare(names.get(a)!, names.get(b)!),
    );
    kept.set(id, list);
  }
  return list;
}

function browse(c: Call, kind: string): Browse {
  const sort = c.q.get('sort') || 'new';
  const all = sorted(kind, sort, c.room.settings.big);
  const want = tests(c);
  const pass = (b: Built, but = '') => [...want].every(([k, t]) => k === but || t(b));
  const list = want.size ? all.filter((b) => pass(b)) : all;
  const offset = Number(c.q.get('offset') ?? 0) || 0;
  const limit = Math.min(200, Number(c.q.get('limit') ?? 60) || 60);
  // A filter's counts leave that filter out: they say what choosing it would give.
  const facet = (own: string, of: (b: Built) => string[], name: (v: string) => string): Facet[] => {
    const n = new Map<string, number>();
    for (const b of all) if (pass(b, own)) for (const v of of(b)) n.set(v, (n.get(v) ?? 0) + 1);
    return [...n].sort((a, b) => b[1] - a[1]).map(([v, count]) => ({ id: slug(v), name: name(v), count }));
  };
  const jumps: Jump[] = [];
  if (offset === 0 && (sort === 'title' || sort === 'year'))
    list.forEach((b, at) => {
      const name = sort === 'title' ? letter(b.title.name) : String(b.title.year ?? 'No year');
      if (jumps[jumps.length - 1]?.name !== name) jumps.push({ name, at });
    });
  const held = offset === 0 && !c.q.get('lang') ? all.filter((b) => pass(b, 'lang')).length - list.length : 0;
  return {
    total: list.length,
    offset,
    ...(held ? { held } : {}),
    cards: list.slice(offset, offset + limit).map((b) => c.room.mark(titleCard(b))),
    ...(offset === 0
      ? {
          genres: facet(
            'genre',
            (b) => b.title.genres ?? [],
            (v) => v,
          ),
          decades: facet(
            'decade',
            (b) => (b.title.year ? [String(Math.floor(b.title.year / 10) * 10)] : []),
            (v) => `${v}s`,
          ).sort((a, b) => Number(b.id) - Number(a.id)),
          langs: facet(
            'lang',
            (b) => b.title.langs ?? [],
            (v) => LANG[v] ?? v,
          ),
          ...(jumps.length ? { jumps } : {}),
        }
      : {}),
  };
}

function shelves(c: Call, kind: string): Row[] {
  const all = (kind === 'films' ? allFilms : allShows).filter((b) => onShelves(c.room, b));
  const path = kind === 'films' ? '/movies/all' : '/shows/all';
  const row = (id: string, title: string, list: readonly Built[], more: string): Row => ({
    id,
    title,
    shape: 'poster',
    cards: list.slice(0, 24).map((b) => c.room.mark(titleCard(b))),
    more: `${path}?${more}`,
  });
  const has = (g: string) => all.filter((b) => b.title.genres?.[0] === g);
  const collections = [...new Set(all.flatMap((b) => b.title.collections ?? []))];
  return [
    row('new', 'New in English', all, 'sort=new'),
    row(
      'top',
      'Top rated',
      [...all].sort((a, b) => (b.title.rating ?? 0) - (a.title.rating ?? 0)),
      'sort=rating',
    ),
    row(
      'uhd',
      '4K',
      all.filter((b) => b.title.uhd),
      'uhd=1',
    ),
    ...['Crime', 'Comedy', 'Science fiction'].map((g) => row(slug(g), g, has(g), `genre=${slug(g)}`)),
    ...collections.map((n) =>
      row(
        `c-${slug(n)}`,
        n,
        all.filter((b) => b.title.collections?.includes(n)),
        `collection=${slug(n)}`,
      ),
    ),
    ...['Drama', 'Horror', 'Documentary', 'Family', 'Western', 'Music'].map((g) =>
      row(slug(g), g, has(g), `genre=${slug(g)}`),
    ),
  ].filter((x) => x.cards.length);
}

// ---- one title ----

/** What a room has asked for and changed, beside what the room itself keeps. */
interface Extra {
  coming: Map<string, { since: number; secs: number; timer: ReturnType<typeof setInterval> }>;
  asked: Set<string>;
  known: Set<string>;
  apart: Set<string>;
}
const extras = new WeakMap<Room, Extra>();
const extra = (r: Room): Extra => {
  let x = extras.get(r);
  if (!x) extras.set(r, (x = { coming: new Map(), asked: new Set(), known: new Set(), apart: new Set() }));
  return x;
};

const TOTAL = 6.4e9;
function status(r: Room, key: string, source: string): FilmStatus | undefined {
  const done: FilmStatus = {
    source,
    have: TOTAL,
    total: TOTAL,
    complete: true,
    fetching: false,
    bytesSec: 0,
    eta: new Date(now() * 1000).toISOString(),
  };
  if (r.inHouse.has(key)) return done;
  const c = extra(r).coming.get(key);
  if (!c) return undefined;
  const part = Math.min(1, (Date.now() - c.since) / 1000 / c.secs);
  return {
    ...done,
    have: Math.round(TOTAL * part),
    complete: false,
    fetching: true,
    bytesSec: TOTAL / c.secs,
    eta: new Date((now() + c.secs * (1 - part)) * 1000).toISOString(),
  };
}
const sourceOf = (key: string): string => {
  const [show, s, n] = key.split('/');
  const b = findTitle(show!);
  if (!b) throw notHere('That title');
  return s && n ? episode(b, Number(s), Number(n)).copies[0]!.source : b.title.copies[0]!.source;
};

function bring(c: Call, key: string): unknown {
  const r = c.room;
  const x = extra(r);
  const source = (c.body.source as string | undefined) ?? sourceOf(key);
  const have = status(r, key, source);
  if (have) return have;
  const secs = Math.max(4, r.settings.fetch / 1000);
  const card = r.card(key)!;
  const tell = () => {
    const s = status(r, key, source);
    if (!s) return;
    const part = s.have / s.total;
    if (part >= 1) {
      clearInterval(timer);
      x.coming.delete(key);
      r.inHouse.add(key);
      r.send('line', { ...r.line() });
      r.send('title', { key: key.split('/')[0] });
      return;
    }
    r.send('line', { ...r.line(), fetch: { card, part, eta: Math.round(Date.parse(s.eta) / 1000) } });
  };
  const timer = setInterval(tell, 1000);
  x.coming.set(key, { since: Date.now(), secs, timer });
  setTimeout(tell, 60);
  return status(r, key, source);
}
function leave(c: Call, key: string): unknown {
  const x = extra(c.room);
  clearInterval(x.coming.get(key)?.timer);
  x.coming.delete(key);
  c.room.send('line', c.room.line());
  return NO_CONTENT;
}

/** What is in a copy, in the server's words: the first ones are known, some only by their label. */
const SEEN = [
  [
    '4K HDR, 5.1, English subtitles',
    '4K HDR10, 3840 by 1600, HEVC',
    '5.1 Dolby Digital in English',
    'English, German, Spanish',
  ],
  ['1080p, 5.1, English subtitles', '1080p, 1920 by 800, H.264', '5.1 AAC in English', 'English, French'],
  ['1080p, stereo', 'Labelled 4K, really 1080p, 1920 by 816, H.264', 'Stereo AAC', 'Known once the file was opened'],
] as const;
export function described(list: CopyLine[], picked: string | undefined, nothing: boolean): CopyLine[] {
  const out = list.map((c, i): CopyLine => {
    const { spec: _spec, best: _best, ...rest } = c;
    const lang = { English: 'en', French: 'fr', German: 'de', Spanish: 'es' }[c.label.split(',')[0]!];
    const base = { ...rest, ...(lang ? { lang } : {}), ...(c.source === picked ? { picked: true } : {}) };
    const s = SEEN[i];
    if (!s || nothing)
      return {
        ...base,
        line: /4K/.test(c.label) ? 'Labelled 4K' : '',
        picture: /4K/.test(c.label) ? 'Labelled 4K, not looked at yet' : 'Not looked at yet',
        sound: 'Not looked at yet',
        words: /Multi-sub/.test(c.label) ? 'Several subtitles, as labelled' : 'Known once the file was opened',
        way: 'as-is',
      };
    // The third one is not what its name says: its sound is French.
    const wrong = i === 2 && lang === 'en';
    return {
      ...base,
      ...(wrong ? { lang: 'fr', labelled: 'Labelled English', label: 'French, labelled English' } : {}),
      spec: s[0].split(',')[0]!,
      line: s[0],
      picture: s[1],
      sound: wrong ? 'Stereo AAC in French' : s[2],
      words: s[3],
      size: ['5.8 GB, 1 h 46 min, 6.6 Mbps', '2.4 GB, 1 h 46 min, 3.0 Mbps', '1.5 GB, 1 h 46 min, 1.9 Mbps'][i]!,
      way: i ? 'as-is' : 'changed',
      here: i ? 'Plays as it is here' : 'This screen gets 1080p without HDR',
    };
  });
  // Without HDR the second one plays as it is, so it comes first.
  if (out.length > 1 && !nothing) out.unshift(out.splice(1, 1)[0]!);
  const at = out.findIndex((c) => c.picked);
  if (at > 0) out.unshift(out.splice(at, 1)[0]!);
  if (out[0])
    out[0] = { ...out[0], best: true, why: picked ? 'You picked this one.' : 'It plays on this screen as it is.' };
  return out;
}
const wordy = (copies: CopyLine[]): Pick<TitlePage, 'copies' | 'line' | 'note'> => {
  const better = copies.find((c) => c.way === 'changed' && !c.best);
  return {
    copies,
    ...(copies[0]?.line ? { line: copies[0].line } : {}),
    ...(better
      ? {
          note: {
            say: "There is a 4K HDR copy too. This screen can't show it as it is, so it would be converted.",
            source: better.source,
          },
        }
      : {}),
  };
};
const chosen = new WeakMap<object, Map<string, string>>();
const choices = (room: object) => chosen.get(room) ?? chosen.set(room, new Map()).get(room)!;

function page(c: Call, key: string): TitlePage {
  const b = findTitle(key.split('/')[0]!);
  if (!b) throw notHere('That title');
  const r = c.room;
  const x = extra(r);
  const built = titlePage(b);
  const t = b.title;
  const said = speechLine(b, r.prefs.languages);
  const spoken = said ? { speech: said } : {};
  const shelf = (row: Row): Row => ({
    ...row,
    cards: row.cards.filter((y) => r.taste.get(y.key) !== 'less').map((y) => r.mark(y)),
  });
  const wait = r.settings.details;
  if (wait && !x.known.has(t.key)) {
    if (!x.asked.has(t.key)) {
      x.asked.add(t.key);
      setTimeout(() => {
        x.known.add(t.key);
        r.send('title', { key: t.key });
      }, wait);
    }
    const { plot: _p, cast: _c, director: _d, runtimeMin: _r, backdropId: _b, ...thin } = t;
    return {
      card: r.mark({ ...built.card, wide: undefined }),
      title: thin,
      copies: described(built.copies, choices(r).get(t.key), true),
      looking: true,
      ...spoken,
      more: built.more?.slice(0, 1).map(shelf),
      pending: true,
    };
  }
  const seasons = built.seasons ?? [];
  if (t.name === 'Harbor Lights Tonight')
    seasons.unshift({ number: 0, name: 'Specials', episodes: [1, 2, 3].map((n) => episode(b, 0, n)) });
  const line = (e: EpisodeLine): EpisodeLine => ({
    ...e,
    seen: r.seen.has(e.key) || r.seen.has(e.key.replace(/\/\d+$/, '')) || r.seen.has(t.key),
    ...(r.progress.has(e.key) ? { progress: r.progress.get(e.key)! } : {}),
    ...(r.inHouse.has(e.key) ? { inHouse: true } : {}),
  });
  const lines: Season[] = seasons.map((s) => ({ ...s, episodes: s.episodes.map(line) }));
  const order = [...lines.filter((s) => s.number > 0), ...lines.filter((s) => s.number === 0)].flatMap(
    (s) => s.episodes,
  );
  const last = order.map((e) => e.seen).lastIndexOf(true);
  const next =
    order.filter((e) => e.progress).sort((a, z) => z.progress!.updated - a.progress!.updated)[0] ?? order[last + 1];
  const fetch = status(r, t.key, t.copies[0]!.source);
  const mine = lines.length ? (next ?? order[0]) : undefined;
  return {
    ...built,
    card: r.mark(built.card),
    title: { ...t, copies: t.copies.filter((k) => !x.apart.has(k.source)) },
    ...wordy(
      described(
        built.copies
          .filter((k) => !x.apart.has(k.source))
          .map((k, i) => (i === 0 && r.inHouse.has(t.key) ? { ...k, inHouse: true } : k)),
        choices(r).get(t.key),
        false,
      ),
    ),
    ...(hash(t.key) % 3 ? { trailer: 'https://www.youtube.com/watch?v=dQw4w9WgXcQ' } : {}),
    ...spoken,
    more: built.more?.map(shelf),
    ...(lines.length ? { seasons: lines } : {}),
    resume: mine ? r.mark(episodeCard(b, mine.season, mine.number)) : r.mark(built.card),
    ...(r.settings.moved ? { before: formerPlace((t.runtimeMin ?? 60) * 60) } : {}),
    onTv: airings(t.name),
    ...(fetch ? { fetch } : {}),
  };
}

function airings(name: string): Card[] {
  return inScope('mine', [], new Map())
    .flatMap((x) =>
      schedule(x, now(), now() + 3 * 86_400)
        .filter((p) => p.t === name)
        .slice(0, 1)
        .map((p) => ({
          key: x.model.key,
          kind: 'program',
          title: p.t,
          sub: x.model.name,
          starts: p.s,
          hue: p.h ?? x.model.hue,
          ...(p.s <= now() ? { on: { title: p.t, start: p.s, stop: p.e }, play: { key: x.model.key } } : {}),
          ...(x.guide.logo ? { logo: x.guide.logo, plate: x.guide.plate } : {}),
        })),
    )
    .sort((a, b) => a.starts - b.starts)
    .slice(0, 5);
}

const mark = (r: Room, key: string, on: boolean) => {
  for (const k of [...r.seen]) if (k.startsWith(`${key}/`)) r.seen.delete(k);
  if (on) {
    r.seen.add(key);
    for (const k of [...r.progress.keys()]) if (k === key || k.startsWith(`${key}/`)) r.progress.delete(k);
    return;
  }
  // One episode out of a season that is marked as a whole: the rest of it stays.
  const [show, s] = key.split('/');
  const b = findTitle(show!);
  for (const wide of [show!, `${show}/${s}`]) {
    if (!b || wide === key || !r.seen.delete(wide)) continue;
    b.episodes.forEach((n, i) => {
      if (wide === show || String(i + 1) === s)
        for (let e = 1; e <= n; e++) if (`${show}/${i + 1}/${e}` !== key) r.seen.add(`${show}/${i + 1}/${e}`);
    });
  }
  r.seen.delete(key);
};

export const TITLES: Route[] = [
  ['GET', /^browse\/(films|shows)$/, browse],
  ['GET', /^shelves\/(films|shows)$/, shelves],
  ['PUT', /^titles\/([^/]+)\/copy$/, (c, key) => (choices(c.room).set(key, c.body.source as string), NO_CONTENT)],
  ['DELETE', /^titles\/([^/]+)\/copy$/, (c, key) => (choices(c.room).delete(key), NO_CONTENT)],
  ['POST', /^titles\/([^/]+)\/fetch$/, bring],
  ['DELETE', /^titles\/([^/]+)\/fetch$/, leave],
  [
    'POST',
    /^(titles|channels)\/regroup$/,
    (c) => {
      const source = String(c.body.source);
      if (c.body.verb === 'apart') extra(c.room).apart.add(source);
      else extra(c.room).apart.delete(source);
      return NO_CONTENT;
    },
  ],
  ['GET', /^titles\/(.+)$/, page],
  [
    'PUT',
    /^seen$/,
    (c) => {
      const { keys, seen } = c.body as unknown as SeenRequest;
      for (const k of keys) mark(c.room, k, seen);
      return NO_CONTENT;
    },
  ],
  ['*', /^seen\/(.+)$/, (c, key) => (mark(c.room, key, c.method === 'PUT'), NO_CONTENT)],
];
