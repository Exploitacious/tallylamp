import type { Progress } from '../api/types';
import { midway, place, when } from './time';

/** A day and time in the middle of a sentence: "at 8:00 PM", "tomorrow at 8:00 PM". "in 42 minutes" stays as it is. */
export const atClock = (words: string): string => midway(words).replace(/\d+:\d\d( [AP]M)?$/, 'at $&');

/** "Back to 1:21:04, where Living room was at 9:40 PM": the way back to a place that was left far behind. */
export function beforeWords(
  p: Progress,
  here: string | undefined,
  now: number,
  h24 = false,
): { label: string; note: string } {
  const who = p.where && p.where !== here ? `${p.where} was` : 'you were';
  return {
    label: `Back to ${place(p.pos)}`,
    note: `where ${who} ${atClock(when(p.updated, now, h24))}`,
  };
}
