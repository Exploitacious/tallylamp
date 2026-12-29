import type { Recording, Series } from '../api/types';
import { clockTime } from '../format/time';
import { calledOf } from '../format/words';

/** The recordings of one show, newest first, with the ones still to be watched before the rest. */
export interface Group {
  /** What the address calls it. */
  id: string;
  title: string;
  channel: string;
  /** The series that records it, unless it has ended. */
  series: Series | undefined;
  episodes: Recording[];
  unseen: number;
  bytes: number;
}

/** Something to watch: all of it, a part of it, or a part while the rest is still to be fetched. */
const kept = (r: Recording) => r.state === 'done' || r.state === 'partial' || (r.state === 'waiting' && !!r.card.play);
const plain = (title: string) =>
  title
    .toLowerCase()
    .replace(/^the /, '')
    .replace(/[^\p{L}\p{N}]+/gu, ' ')
    .trim();
/** `seen` is what this person marked a moment ago, before the server has said so. */
export type Seen = (r: Recording) => boolean;
const asSaid: Seen = (r) => !!r.card.seen;

/** A weekly one that nobody named goes by its channel: the hour it is set for tells it from another on that channel. */
export function seriesName(s: Series, h24: boolean): string {
  const [h, m] = (s.rule?.minutes && s.title === s.channelName && s.rule.at?.split(':')) || [];
  return m ? `${s.title} at ${clockTime(new Date(2026, 0, 1, Number(h), Number(m)).getTime() / 1000, h24)}` : s.title;
}

/** Puts what was recorded on shelves: every series, then any show recorded on two days or more. The others stand alone. */
export function shelve(all: readonly Recording[], series: readonly Series[], seen: Seen = asSaid, h24 = false) {
  const groups = new Map<string, Group>();
  for (const s of series)
    groups.set(`${s.id}`, {
      id: `${s.id}`,
      title: seriesName(s, h24),
      channel: s.channelName,
      series: s,
      episodes: [],
      unseen: 0,
      bytes: 0,
    });
  const rest = new Map<string, Recording[]>();
  for (const r of all) {
    if (!kept(r)) continue;
    const mine = r.series ? groups.get(`${r.series}`) : undefined;
    if (mine) mine.episodes.push(r);
    else {
      // One by hand that nobody named is one show only with those of its hour, as its name says with the hour.
      const key = `${plain(calledOf(r.card, h24))}@${r.channel}`;
      rest.set(key, [...(rest.get(key) ?? []), r]);
    }
  }
  const single: Recording[] = [];
  for (const [id, list] of rest) {
    // What a series left behind when it was ended, or somebody records by hand every week. Two parts of one evening are no show.
    const first = list[0]!;
    const starts = list.map((r) => r.start);
    if (Math.max(...starts) - Math.min(...starts) < 12 * 3600) single.push(...list);
    else
      groups.set(id, {
        id,
        title: calledOf(first.card, h24),
        channel: first.channelName ?? '',
        series: undefined,
        episodes: list,
        unseen: 0,
        bytes: 0,
      });
  }
  for (const g of groups.values()) {
    g.episodes.sort((a, b) => Number(seen(a)) - Number(seen(b)) || b.start - a.start);
    g.unseen = g.episodes.filter((r) => !seen(r)).length;
    g.bytes = g.episodes.reduce((n, r) => n + (r.bytes ?? 0), 0);
  }
  const newest = (g: Group) => Math.max(0, ...g.episodes.map((r) => r.start));
  return {
    groups: [...groups.values()].sort((a, b) => newest(b) - newest(a) || a.title.localeCompare(b.title)),
    single: single.sort((a, b) => b.start - a.start),
  };
}

/** What the button of a group plays: what somebody is in the middle of, else the newest they have not seen. */
export function upNext(g: Group, seen: Seen = asSaid): Recording | undefined {
  const begun = g.episodes
    .filter((r) => !seen(r) && (r.card.progress?.pos ?? 0) > 30)
    .sort((a, b) => b.card.progress!.updated - a.card.progress!.updated)[0];
  return begun ?? g.episodes[0];
}

// ---- the form ----

export const NIGHTS = [1, 2, 3, 4, 5, 6, 0] as const;
export const nightName = (d: number, length: 'short' | 'long' = 'short') =>
  new Intl.DateTimeFormat('en-US', { weekday: length, timeZone: 'UTC' }).format(new Date(Date.UTC(2023, 0, 1 + d)));

const SMALL = /^(?:a|an|and|at|by|for|from|in|of|on|or|the|to|vs|with)$/;
/** A name typed in a hurry, as it is written: "the porch light" is "The Porch Light". One with any capital stays as it is. */
export const proper = (name: string): string =>
  /\p{Lu}/u.test(name)
    ? name
    : name.replace(/[\p{L}\p{N}'’]+/gu, (w, at: number) =>
        at > 0 && SMALL.test(w) ? w : w.charAt(0).toUpperCase() + w.slice(1),
      );

/** "Jon Stewart, Desi Lydic" as the list it means. */
export const namesOf = (text: string): string[] =>
  text
    .split(/,|\bor\b/i)
    .map((n) => n.trim())
    .filter(Boolean);

/** How long episodes stay, as the few choices a person needs. */
export const KEEPS = [
  { value: '', label: 'Keep all' },
  { value: 'last:3', label: 'Latest 3' },
  { value: 'last:5', label: 'Latest 5' },
  { value: 'last:10', label: 'Latest 10' },
  { value: 'last:20', label: 'Latest 20' },
  { value: 'watched:0', label: 'Delete after watching' },
  { value: 'watched:3', label: '3 days after watching' },
  { value: 'watched:14', label: '2 weeks after watching' },
];
export function keepOf(value: string): { keep?: string; keepN?: number } {
  const [keep, n] = value.split(':');
  return keep ? { keep, keepN: Number(n) } : {};
}
export function keepValue(keep: string | undefined, n = 0): string {
  return keep ? `${keep}:${n}` : '';
}
/** The choices, with the one that is set when it is none of them. */
export function keepChoices(value: string) {
  if (KEEPS.some((k) => k.value === value)) return KEEPS;
  const [keep, n] = value.split(':');
  return [...KEEPS, { value, label: keep === 'last' ? `Latest ${n}` : `${n} days after watching` }];
}
