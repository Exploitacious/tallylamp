import type { Card, ResultGroup, Results } from '../../lib/api/types';

/**
 * Where things stand on the page of results. The groups come best first; on a narrow screen that is their order. On a wide one every
 * kind has its own column and keeps it while a person types, so the eye does not have to look for the movies again after each letter.
 */
export interface Section {
  id: string;
  title: string;
  cards: Card[];
  /** All there are, shown or not. */
  total: number;
  side: 'air' | 'films' | 'shows';
}
export interface Laid {
  top?: Card;
  columns: Section[][];
}

const SIDE: Record<string, Section['side']> = {
  numbers: 'air',
  channels: 'air',
  'on-now': 'air',
  events: 'air',
  upcoming: 'air',
  past: 'air',
  films: 'films',
};
/** One card is one thing, but a program is on at a time. */
export const nameOf = (c: Card) => `${c.kind}:${c.key}${c.kind === 'program' ? `@${c.starts ?? ''}` : ''}`;

export function arrange(found: Results, numbers: readonly Card[], digits: string, columns: number): Laid {
  const exact = numbers.find((c) => String(c.number) === digits);
  const top = exact ?? found.top;
  const groups: ResultGroup[] = [...found.groups];
  const others = numbers.filter((c) => c !== exact);
  // Behind the best group: somebody who types 19 may want channel 190, or "1917".
  if (others.length)
    groups.splice(1, 0, { id: 'numbers', title: 'Channels by number', cards: others, total: others.length });

  const said = new Set(top ? [nameOf(top)] : []);
  const list = groups.flatMap((g): Section[] => {
    const left = g.cards.filter((c) => !said.has(nameOf(c)));
    const cards = g.id === 'upcoming' ? eachOnce(left) : left;
    if (g.id === 'channels' || g.id === 'numbers') for (const c of cards) said.add(nameOf(c));
    if (!cards.length) return [];
    const total = Math.max(cards.length, g.total - (g.cards.length - cards.length));
    return [{ id: g.id, title: g.title, cards, total, side: SIDE[g.id] ?? 'shows' }];
  });
  return { ...(top ? { top } : {}), columns: columnsOf(list, columns) };
}

/** Every program once before any of them again: a game that repeats all night does not hide the others. */
function eachOnce(cards: Card[]): Card[] {
  const times = new Map<string, number>();
  return cards
    .map((c) => {
      const n = times.get(c.title) ?? 0;
      times.set(c.title, n + 1);
      return { c, n };
    })
    .sort((a, b) => a.n - b.n)
    .map((x) => x.c);
}

function columnsOf(list: Section[], most: number): Section[][] {
  if (most <= 1) return list.length ? [list] : [];
  const of = (...sides: Section['side'][]) => list.filter((s) => sides.includes(s.side));
  const each = [of('air'), of('films'), of('shows')].filter((c) => c.length);
  return each.length <= most ? each : [of('air'), of('films', 'shows')];
}

/** How many of a group are shown before somebody asks for the rest. */
export function firstOf(s: Section, columns: number, best: boolean): number {
  if (columns <= 1) return best ? 5 : 3;
  return s.side === 'air' ? 4 : s.side === 'films' ? 7 : 5;
}
