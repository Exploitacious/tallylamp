/**
 * Times in words, the way docs/DESIGN.md writes them. All input is unix seconds or seconds; all output is US English
 * in the screen's own time zone.
 *
 * Written out by hand: the browser's own formatters load the rules of every calendar the first time one is made, which takes longer
 * than drawing Home (20 ms on a desktop, over 100 on a television).
 */
const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const date = (t: number) => new Date(t * 1000);
const two = (n: number) => String(n).padStart(2, '0');

/** "Friday". */
export const weekday = (t: number): string => DAYS[date(t).getDay()]!;
/** "Tue Dec 23". */
export function shortDate(t: number): string {
  const d = date(t);
  return `${DAYS[d.getDay()]!.slice(0, 3)} ${MONTHS[d.getMonth()]} ${d.getDate()}`;
}

/** "Jan 9, 2027": the day a moment falls on here. */
export function fullDate(t: number): string {
  const d = date(t);
  return `${MONTHS[d.getMonth()]} ${d.getDate()}, ${d.getFullYear()}`;
}

/** A calendar day as the guide writes it, "2019-12-04": "Dec 4, 2019". It is a day, not a moment, so no time zone moves it. */
export function dateOf(day: string): string {
  const [, y, m, d] = /^(\d{4})-(\d\d)-(\d\d)/.exec(day) ?? [];
  const month = MONTHS[Number(m) - 1];
  return month ? `${month} ${Number(d)}, ${y}` : day;
}

/** "8:30 PM", or "20:30". */
export function clockTime(t: number, h24 = false): string {
  const d = date(t);
  const h = d.getHours();
  const m = two(d.getMinutes());
  return h24 ? `${two(h)}:${m}` : `${h % 12 || 12}:${m} ${h < 12 ? 'AM' : 'PM'}`;
}

/** "8:00 to 9:30 PM": the half of the day is said once when it is the same. */
export function clockRange(from: number, to: number, h24 = false): string {
  const a = clockTime(from, h24);
  const b = clockTime(to, h24);
  return !h24 && a.slice(-2) === b.slice(-2) ? `${a.slice(0, -3)} to ${b}` : `${a} to ${b}`;
}

/** Whole days between two moments by the calendar on the wall, not by 24 hours. */
export function daysBetween(from: number, to: number): number {
  const a = date(from);
  const b = date(to);
  return Math.round(
    (Date.UTC(b.getFullYear(), b.getMonth(), b.getDate()) - Date.UTC(a.getFullYear(), a.getMonth(), a.getDate())) /
      86_400_000,
  );
}

/** "Today", "Tomorrow", "Yesterday", "Friday", or "Tue Dec 23". */
export function dayName(t: number, now: number): string {
  const d = daysBetween(now, t);
  if (d === 0) return 'Today';
  if (d === 1) return 'Tomorrow';
  if (d === -1) return 'Yesterday';
  if (d > 1 && d < 7) return weekday(t);
  return Math.abs(d) < 300 ? shortDate(t) : `${shortDate(t)} ${date(t).getFullYear()}`;
}

/** "7:30 PM", "Tomorrow 7:30 PM", "Friday 7:30 PM". */
export function when(t: number, now: number, h24 = false): string {
  const day = dayName(t, now);
  return day === 'Today' ? clockTime(t, h24) : `${day} ${clockTime(t, h24)}`;
}

const minutes = (secs: number) => Math.max(1, Math.round(secs / 60));

/** "42 min", "1 h 5 min", "3 h". */
export function span(secs: number): string {
  const m = minutes(secs);
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  return m % 60 ? `${h} h ${m % 60} min` : `${h} h`;
}

/** A length someone chose, in full words: "30 minutes", "1 hour", "1 hour 30 minutes". Readouts that tick use `span`. */
export function duration(minutes: number): string {
  const say = (n: number, one: string) => (n ? `${n} ${one}${n === 1 ? '' : 's'}` : '');
  return [say(Math.floor(minutes / 60), 'hour'), say(minutes % 60, 'minute')].filter(Boolean).join(' ') || '0 minutes';
}

/** "18 min left". */
export const left = (secs: number) => `${span(secs)} left`;

/** Around now: "in 42 min", "Just started", "Started 25 min ago", else the time. */
export function around(t: number, now: number, h24 = false): string {
  const d = t - now;
  if (d > 0) return d < 45 ? 'Starting now' : d < 90 * 60 ? `in ${span(d)}` : when(t, now, h24);
  if (d > -90) return 'Just started';
  if (d > -3 * 3600) return `Started ${span(-d)} ago`;
  return when(t, now, h24);
}

/** The same words in the middle of a sentence: "Beacon, started 5 min ago", "Records tomorrow 8:00 PM". */
export const midway = (s: string) =>
  s.replace(/^(?:Started|Starting|Just|Tomorrow|Yesterday|Today)/, (w) => w.toLowerCase());

/** Long ago in few words: "5 min ago", "2 h ago", "Yesterday", "Tue Dec 1". */
export function ago(t: number, now: number): string {
  const d = now - t;
  if (d < 60) return 'Just now';
  if (d < 3600) return `${Math.round(d / 60)} min ago`;
  if (daysBetween(t, now) === 0) return `${Math.round(d / 3600)} h ago`;
  return dayName(t, now);
}

/** "1:14:22", "4:18": a place in something that plays. */
export function place(secs: number): string {
  const s = Math.max(0, Math.floor(secs));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  return h ? `${h}:${two(m)}:${two(s % 60)}` : `${m}:${two(s % 60)}`;
}

/** "1 hour 14 minutes": the same, for a screen reader. */
export function placeSpoken(secs: number): string {
  const s = Math.max(0, Math.floor(secs));
  const say = (n: number, one: string) => (n ? `${n} ${one}${n === 1 ? '' : 's'} ` : '');
  const h = Math.floor(s / 3600);
  return (
    (say(h, 'hour') + say(Math.floor((s % 3600) / 60), 'minute') + (h ? '' : say(s % 60, 'second'))).trim() ||
    '0 seconds'
  );
}

/** How far through something that has a start and an end, 0 to 1. */
export function through(start: number, stop: number, now: number): number {
  return stop > start ? Math.min(1, Math.max(0, (now - start) / (stop - start))) : 0;
}

/** A day or time in the middle of a sentence: "until tomorrow", "until Saturday", "ends today at 5:06 PM". */
export const within = (words: string): string =>
  words.replace(/^(Today|Tomorrow|Yesterday|Tonight|In|Just)\b/, (w) => w.toLowerCase());
