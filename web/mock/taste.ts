import type { Program } from '../src/lib/api/model';
import type { Card, Facet, Row, Taste } from '../src/lib/api/types';
import { allFilms, allShows, eventCard, findTitle, inScope, schedule, titleCard, type Built } from './catalog.ts';
import { now } from './clock.ts';
import { follows } from './languages.ts';
import { FILMS_BY_HAND, GENRES, SHOWS_BY_HAND } from './names.ts';
import { slug } from './rand.ts';
import { NO_CONTENT, notHere, Refuse, type Route } from './routes.ts';
import type { Room } from './state.ts';

/** What somebody likes: "more" and "not for me", what the picks go by, and the shelves of picks on Home. */

/** Films and shows that shelves and picks leave out: what they cannot follow, what they said no to, genres they left out. */
export function onShelves(r: Room, b: Built): boolean {
  const without = r.prefs.without ?? [];
  return (
    follows(b, r.prefs.follow, r.prefs.languages) &&
    r.taste.get(b.title.key) !== 'less' &&
    !b.title.genres?.some((g) => without.includes(slug(g)))
  );
}

/** Well known here: the ones written by hand, one of each genre in turn, and some from elsewhere. */
function offer(r: Room): Card[] {
  const named = (names: readonly string[], of: readonly Built[]) =>
    names.flatMap((n) => of.find((b) => b.title.name === n.split('|')[0]) ?? []);
  const films = named(FILMS_BY_HAND, allFilms);
  const shows = named(SHOWS_BY_HAND, allShows);
  const abroad = [...allFilms, ...allShows].filter((b) => b.title.orig && b.subs && b.planted);
  const mixed = films.flatMap((f, i) => [f, ...(shows[i] ? [shows[i]] : []), ...(abroad[i] ? [abroad[i]] : [])]);
  return mixed
    .filter((b) => !!b.title.posterId && follows(b, r.prefs.follow, r.prefs.languages))
    .slice(0, 30)
    .map((b) => r.mark(titleCard(b)));
}

function facets(titles: readonly Built[]): Facet[] {
  const n = new Map<string, number>();
  for (const b of titles) for (const g of b.title.genres ?? []) n.set(g, (n.get(g) ?? 0) + 1);
  return [...n].sort((a, b) => b[1] - a[1]).map(([name, count]) => ({ id: slug(name), name, count }));
}

/** The films and shows behind what they watched, saved or judged. */
function known(r: Room): Built[] {
  const keys = [...r.seen, ...r.watchlist, ...r.taste.keys()].map((k) => k.split('/')[0]!);
  return [...new Set(keys)].flatMap((k) => findTitle(k) ?? []);
}

export function tasteOf(r: Room): Taste {
  const said = (verdict: string) =>
    [...r.taste]
      .filter(([, v]) => v === verdict)
      .reverse()
      .flatMap(([k]) => r.card(k) ?? []);
  const few = r.settings.little || r.settings.fresh;
  const behind = few ? [...r.taste.keys()].flatMap((k) => findTitle(k) ?? []) : known(r);
  return {
    more: said('more'),
    less: said('less'),
    genres: facets(behind).slice(0, 8),
    from: few ? r.taste.size : behind.length,
    offer: offer(r),
    allGenres: facets(allFilms)
      .filter((f) => GENRES.includes(f.name))
      .sort((a, b) => a.name.localeCompare(b.name)),
  };
}

/** The rows the picks make: "Picked for Sam" with why each one is there, and two more because of something watched. */
export function pickRows(r: Room): Row[] {
  const fits = (b: Built) => !!b.title.posterId && onShelves(r, b) && !r.seen.has(b.title.key);
  const films = allFilms.filter(fits);
  const shows = allShows.filter(fits);
  const liked = [...r.taste].filter(([, v]) => v === 'more').flatMap(([k]) => findTitle(k)?.title.name ?? []);
  const why = [...liked, 'Cold Harbor', 'The Quiet Harbor', 'Ninth Floor', 'Glass Weather', 'Signal Hill'];
  const picked = films
    .slice(12, 24)
    .flatMap((f, i) => [f, ...(shows[i + 4] ? [shows[i + 4]!] : [])])
    .map((b, i) => ({ ...r.mark(titleCard(b)), why: `Like ${why[i % why.length]}` }));
  const like = (genre: string, from: readonly Built[]) =>
    from.filter((b) => b.title.genres?.includes(genre)).map((b) => r.mark(titleCard(b)));
  const abroad = [...allFilms, ...allShows].filter((b) => b.planted && b.title.orig && onShelves(r, b));
  const row = (id: string, title: string, cards: Card[]): Row => ({ id, title, shape: 'poster', cards });
  return [
    row('picked', `Picked for ${r.profile.name}`, picked),
    row('because', 'Because you watched Cold Harbor', [
      ...abroad.map((b) => r.mark(titleCard(b))),
      ...like('Crime', films.slice(30, 60)),
    ]),
    row('because-2', 'Because you watched The Quiet Harbor', like('Drama', films.slice(60, 120)).slice(0, 20)),
  ];
}

/** What is on for them now and in the next hours: a game, films and shows with why, one started over. */
export function onForYou(r: Room): Row {
  const t = now();
  const games = r.events().filter((e) => e.home && e.begins > t - 3600 && e.begins < t + 5 * 3600);
  const game = games.find((e) => e.follow) ?? games.find((e) => e.state === 'soon');
  const cards: Card[] = game
    ? [{ ...eventCard(game), why: game.follow ? 'Your team' : `You watch ${game.league}` }]
    : [];
  const why = ['You watch this', 'Like Cold Harbor', 'You like crime', 'On your watchlist', 'Like Ninth Floor'];
  const seen = new Set<string>();
  const films = (c: { model: { hue: string } }) => Number(c.model.hue === 'film');
  for (const c of inScope('mine', r.favorites, new Map()).sort((a, b) => films(b) - films(a))) {
    if (cards.length === 12) break;
    if (['news', 'sport', 'kids', 'music'].includes(c.model.hue)) continue;
    const missed = (x: Program) => x.h === 'film' && t - x.s > 20 * 60;
    const fits = (x: Program) =>
      (!missed(x) || c.model.catchup > 0) && x.e - t > 900 && !seen.has(x.t) && !/News|Paid/.test(x.t);
    const p = schedule(c, t, t + 4 * 3600).find((x) => fits(x) && (cards.length % 2 === 1 || x.s > t));
    if (!p) continue;
    seen.add(p.t);
    const late = missed(p);
    const key = c.model.key;
    cards.push({
      key,
      kind: 'program',
      title: p.t,
      sub: c.model.name,
      starts: p.s,
      ends: p.e,
      hue: p.h ?? c.model.hue,
      why: `${late ? 'From the start. ' : ''}${why[cards.length % why.length]}`,
      ...(p.s <= t
        ? { on: { title: p.t, start: p.s, stop: p.e }, play: late ? { key, start: p.s, stop: p.e } : { key } }
        : {}),
    });
  }
  const hour = new Date(t * 1000).getHours();
  return {
    id: 'on-for-you',
    title: hour >= 5 && hour < 16 ? 'On for you today' : 'On for you tonight',
    shape: 'event',
    cards,
  };
}

export const TASTE: Route[] = [
  ['GET', /^taste$/, (c) => tasteOf(c.room)],
  [
    'PUT',
    /^taste\/(.+)$/,
    (c, key) => {
      const verdict = c.body['verdict'];
      if (verdict !== 'more' && verdict !== 'less') throw new Refuse(400, 'bad_request', 'That is "more" or "less".');
      if (!findTitle(key)) throw notHere('That title');
      c.room.taste.delete(key); // the newest comes first
      c.room.taste.set(key, verdict);
      c.room.send('changed', { what: 'taste', key });
      return NO_CONTENT;
    },
  ],
  [
    'DELETE',
    /^taste\/(.+)$/,
    (c, key) => (c.room.taste.delete(key), c.room.send('changed', { what: 'taste', key }), NO_CONTENT),
  ],
  ['DELETE', /^taste$/, (c) => (c.room.taste.clear(), c.room.send('changed', { what: 'taste' }), NO_CONTENT)],
];
