import type { HistoryItem } from '../../lib/api/types';
import { daysBetween, dayName, weekday } from '../../lib/format/time';

export interface Day {
  /** "Today", "Yesterday", "Fri Dec 18". */
  name: string;
  items: HistoryItem[];
  /** Seconds watched. */
  secs: number;
}

/** What was watched, day by day on the calendar of this screen, newest first. */
export function byDay(items: readonly HistoryItem[], now: number): Day[] {
  const days: Day[] = [];
  let at: number | undefined;
  for (const it of items) {
    const d = daysBetween(it.at, now);
    if (d !== at) days.push({ name: dayName(it.at, now), items: [], secs: 0 });
    at = d;
    const day = days[days.length - 1]!;
    day.items.push(it);
    day.secs += it.secs;
  }
  return days;
}

export interface Week {
  /** Seven days, the oldest first and today last. */
  days: { name: string; secs: number }[];
  secs: number;
}

/** The last seven days, today included. */
export function lastWeek(items: readonly HistoryItem[], now: number): Week {
  const days = Array.from({ length: 7 }, (_, i) => {
    const d = new Date(now * 1000);
    d.setDate(d.getDate() - (6 - i));
    return { name: weekday(d.getTime() / 1000).slice(0, 3), secs: 0 };
  });
  for (const it of items) {
    const day = days[6 - daysBetween(it.at, now)];
    if (day && it.at <= now + 60) day.secs += it.secs;
  }
  return { days, secs: days.reduce((n, d) => n + d.secs, 0) };
}
/** More pages are needed before the week is whole. */
export const weekIsShort = (items: readonly HistoryItem[], more: boolean, now: number): boolean =>
  more && items.length > 0 && daysBetween(items[items.length - 1]!.at, now) < 7;
