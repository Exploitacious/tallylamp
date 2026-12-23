import type { Progress } from '../api/types';
import { when, place } from './time';

/** "Back to 1:21:04, where Living room was at 9:40 PM": the way back to a place that was left far behind. */
export function beforeWords(
  p: Progress,
  here: string | undefined,
  now: number,
  h24 = false,
): { label: string; note: string } {
  const at = when(p.updated, now, h24);
  const who = p.where && p.where !== here ? `${p.where} was` : 'you were';
  return {
    label: `Back to ${place(p.pos)}`,
    note: `where ${who} ${/^\d/.test(at) ? `at ${at}` : at.replace(/^Y/, 'y')}`,
  };
}
