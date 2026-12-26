import type { BringMatch, Brought, BroughtRow, Card } from '../api/types';

/** What somebody chose for the rows that could be several things: the key of a channel, or '' for none of them. */
export type Chosen = Record<string, string>;
export const rowId = (list: number, row: number): string => `${list}/${row}`;

const keyOf = (r: BroughtRow, chosen: string | undefined): string | undefined =>
  r.how === 'sure' ? r.key : chosen || undefined;

/** Its number here and its city or country: several channels have one name, also where only one of them was taken for it. */
export const about = (c: Card): string => [c.number, c.sub].filter(Boolean).join(', ');
export const which = (c: Card): string => [c.title, about(c)].filter(Boolean).join(', ');

/** How many rows still wait for a choice. */
export function open(m: BringMatch, chosen: Chosen): number {
  let n = 0;
  m.lists.forEach((l, i) =>
    l.rows.forEach((r, k) => (n += r.how === 'unsure' && chosen[rowId(i, k)] === undefined ? 1 : 0)),
  );
  m.groups.forEach((r, k) => (n += r.how === 'unsure' && chosen[rowId(-1, k)] === undefined ? 1 : 0));
  return n;
}

/** What is added: what is sure, and what was chosen. Nothing that is still open is taken for something. */
export function result(m: BringMatch, chosen: Chosen, profile?: string): Brought {
  const out = { favorites: [] as string[], hidden: [] as string[], lists: [] as { name: string; keys: string[] }[] };
  m.lists.forEach((l, i) => {
    const keys = l.rows.map((r, k) => keyOf(r, chosen[rowId(i, k)])).filter((k): k is string => !!k);
    const own = [...new Set(keys)];
    if (!own.length) return;
    if (l.for === 'favorites') out.favorites.push(...own.filter((k) => !out.favorites.includes(k)));
    else if (l.for === 'hidden') out.hidden.push(...own);
    else out.lists.push({ name: l.name || 'From another app', keys: own });
  });
  m.groups.forEach((r, k) => {
    const key = keyOf(r, chosen[rowId(-1, k)]);
    if (key) out.hidden.push(key);
  });
  return { ...out, ...(profile ? { profile } : {}) };
}
export const amount = (b: Brought): number =>
  (b.favorites?.length ?? 0) + (b.hidden?.length ?? 0) + (b.lists ?? []).reduce((n, l) => n + (l.keys?.length ?? 0), 0);
