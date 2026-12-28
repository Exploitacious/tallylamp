import type { EventCard } from '../api/types';
import { dayName, hourTime, span } from '../format/time';
import { midnight } from './axis';

/**
 * A night of games as somebody who looks for one reads it: what is on, then hour by hour, and in each hour league by league. The
 * same shape serves the other tabs: what is on now by sport, the week by day.
 */
export type When = 'now' | 'today' | 'week' | 'undated';
export interface Bunch {
  id: string;
  /** A league, or the time in a column of a whole day. */
  label: string;
  games: Game[];
}
/** What stands on the board as one: a game, or a tournament with a slot for every mat. */
export interface Game {
  e: EventCard;
  /** The others of the same name at the same moment, `e` included. */
  parts?: EventCard[];
}
export interface Column {
  id: string;
  title: string;
  /** "in 42 min", under a time. */
  note?: string | undefined;
  /** Everything in it is on. */
  live?: boolean;
  count: number;
  bunches: Bunch[];
  /** What the column already says, so its tiles do not: the moment they start. */
  at?: number | undefined;
}

/** The hour or half hour a game belongs to on the board: 7:05 and 7:10 are the seven o'clock games. */
export const slotOf = (t: number): number => {
  const d = new Date(t * 1000);
  const m = d.getMinutes();
  d.setMinutes(0, 0, 0);
  if (m >= 55) d.setHours(d.getHours() + 1); // 7:58 is eight
  return Math.floor(d.getTime() / 1000);
};
export const isLive = (e: EventCard, now: number): boolean =>
  e.begins > 0 && e.begins <= now && (!e.ends || e.ends > now);
export const isOver = (e: EventCard, now: number): boolean => e.ends > 0 && e.ends <= now;

/**
 * Leagues most people mean when they say "the game", in the order they fill an evening. Anything else comes after them, professional
 * leagues (they have letters for a name) before the rest.
 */
const BIG =
  'NFL,NBA,NHL,MLB,College football,MLS,Premier League,Champions League,La Liga,Serie A,Bundesliga,Ligue 1,UFC,WNBA,NASCAR,Formula 1,PGA Tour,PWHL,AHL'.split(
    ',',
  );
function weight(league: string): number {
  const i = BIG.indexOf(league);
  return i >= 0 ? i : /^[A-Z]{2,5}\b/.test(league) ? 50 : /college|junior|youth|high school/i.test(league) ? 70 : 60;
}

const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
export const leagueOf = (e: EventCard): string => e.league || capital(e.sport || '') || 'Other';

/** Followed ones first, then by the clock; a tournament is one tile, however many mats it has. */
function bunch(
  events: readonly EventCard[],
  of: (e: EventCard) => string,
  follows: (e: EventCard) => boolean,
): { b: Bunch; first: number; follow: boolean }[] {
  const out = new Map<string, EventCard[]>();
  for (const e of events) {
    const label = of(e);
    const list = out.get(label);
    if (list) list.push(e);
    else out.set(label, [e]);
  }
  return [...out].map(([label, list]) => {
    list.sort((a, z) => Number(follows(z)) - Number(follows(a)) || a.begins - z.begins);
    const games = new Map<string, Game>();
    for (const e of list) {
      const id = e.home && e.away ? e.key : `${e.title}/${e.begins}`;
      const g = games.get(id);
      if (g) (g.parts ??= [g.e]).push(e);
      else games.set(id, { e });
    }
    for (const g of games.values())
      g.parts?.sort((a, z) => (a.note ?? '').localeCompare(z.note ?? '', 'en', { numeric: true }));
    return { b: { id: label, label, games: [...games.values()] }, first: list[0]!.begins, follow: list.some(follows) };
  });
}

export function columnsOf(
  events: readonly EventCard[],
  when: When,
  now: number,
  o: { h24: boolean; follows: (e: EventCard) => boolean; sportName: (id: string) => string },
): Column[] {
  const hour = (t: number) => hourTime(t, o.h24);
  const byLeague = (list: readonly EventCard[]) =>
    bunch(list, leagueOf, o.follows)
      .sort((a, z) => Number(z.follow) - Number(a.follow) || weight(a.b.label) - weight(z.b.label))
      .map((x) => x.b);
  const make = (
    id: string,
    title: string,
    list: EventCard[],
    bunches: Bunch[],
    more: Partial<Column> = {},
  ): Column => ({
    id,
    title,
    count: list.length,
    bunches,
    ...more,
  });

  const groups = new Map<string, EventCard[]>();
  const put = (id: string, e: EventCard) => {
    const g = groups.get(id);
    if (g) g.push(e);
    else groups.set(id, [e]);
  };
  if (when === 'now' || when === 'undated') {
    for (const e of events) put(e.sport || 'other', e);
    // Games of no league are called after their sport. Under that sport they do not say it once more: alone they need no
    // heading, and beside leagues they are the others.
    const under = (title: string, all: Bunch[]) =>
      all.map((b) =>
        b.label.toLowerCase() === title.toLowerCase() ? { ...b, label: all.length === 1 ? '' : 'Other' } : b,
      );
    return [...groups]
      .map(([id, list]) => {
        const title = o.sportName(id);
        return make(id, title, list, under(title, byLeague(list)), { live: when === 'now' });
      })
      .sort((a, b) => b.count - a.count);
  }
  const live = events.filter((e) => isLive(e, now));
  const ahead = events.filter((e) => e.begins > now);
  const out: Column[] = live.length ? [make('live', 'On now', live, byLeague(live), { live: true })] : [];
  if (when === 'today') {
    for (const e of ahead) put(String(slotOf(e.begins)), e);
    for (const [id, list] of [...groups].sort((a, b) => Number(a[0]) - Number(b[0]))) {
      const t = Number(id);
      const first = Math.min(...list.map((e) => e.begins));
      const wait = first - now;
      out.push(
        // The hour that has begun is not "8 PM, in 10 min".
        make(id, t <= now ? 'Soon' : hour(t), list, byLeague(list), {
          at: t,
          note: wait < 3 * 3600 ? `in ${span(wait)}` : undefined,
        }),
      );
    }
    return out;
  }
  for (const e of ahead) put(String(midnight(e.begins)), e);
  for (const [id, list] of [...groups].sort((a, b) => Number(a[0]) - Number(b[0])))
    out.push(
      make(
        id,
        Number(id) === midnight(now) ? 'Later today' : dayName(Number(id), now),
        list,
        bunch(list, (e) => hour(e.begins), o.follows)
          .sort((a, z) => a.first - z.first)
          .map((x) => x.b),
      ),
    );
  return out;
}

/** As many columns as fit; what is left shares the last one, still under its own headings. */
export function fit(columns: Column[], most: number, rest: string): Column[] {
  if (columns.length <= most || most < 2) return columns;
  const keep = columns.slice(0, most - 1);
  const over = columns.slice(most - 1);
  return [
    ...keep,
    {
      id: 'rest',
      title: rest,
      count: over.reduce((n, c) => n + c.count, 0),
      live: over.every((c) => c.live),
      bunches: over.flatMap((c) =>
        c.bunches.map((b) => ({
          id: `${c.id}/${b.id}`,
          label: b.label ? `${c.title}, ${b.label}` : c.title,
          games: b.games,
        })),
      ),
    },
  ];
}
