import type { ChannelEdit, ChannelWas, Locks } from '../api/types';

/** How far listings are moved, the way people say it. */
export function moved(minutes: number): string {
  if (!minutes) return 'As the guide has them';
  const n = Math.abs(minutes);
  const h = Math.floor(n / 60);
  const m = n % 60;
  return `${[h && `${h} h`, m && `${m} min`].filter(Boolean).join(' ')} ${minutes > 0 ? 'later' : 'earlier'}`;
}

/** What the house changed about a channel, in a few words beside its name. */
export function changes(e: ChannelEdit | undefined, was: ChannelWas | undefined): string[] {
  const out: string[] = [];
  if (e?.name && was) out.push(`was ${was.name}`);
  if (e?.number) out.push(`number ${e.number}`);
  if (e?.logo) out.push(e.logo === 'none' ? 'no logo' : 'another logo');
  if (e?.shift) out.push(`listings ${moved(e.shift)}`);
  if (e?.locked) out.push('locked');
  return out;
}

/** How long a PIN is good for on a screen. */
export const LOCK_TIMES = [
  { value: '0', label: 'Ask every time' },
  { value: '10', label: '10 minutes' },
  { value: '30', label: '30 minutes' },
  { value: '60', label: '1 hour' },
  { value: '120', label: '2 hours' },
  { value: '-1', label: 'Until the app starts again' },
];

/** When what a PIN has opened closes: a moment to look again, or nothing to wait for. */
export function closesIn(l: Locks | undefined, now: number): number | undefined {
  return l?.open && l.until ? Math.max(0, l.until - now) * 1000 : undefined;
}
