import type { Card, OnAir } from '../api/types';

/** What is on, as far as a card can tell. `stop` is 0 for a program that is known by name only. */
export interface NowOn {
  title: string;
  start: number;
  stop: number;
  next?: string | undefined;
}

/** How long the name of what comes next may stand in for what is on, before the server has said more. */
const ROLL = 30 * 60;

/**
 * What a channel shows at a moment. A card is as old as the answer it came with: when its program is over, the next one it named
 * is on, and saying so beats an empty tile until the new answer is here.
 */
export function onNow(on: OnAir | undefined, now: number): NowOn | undefined {
  if (!on) return undefined;
  if (on.stop > now) return on;
  return on.next && now - on.stop < ROLL ? { title: on.next, start: on.stop, stop: 0 } : undefined;
}

/** Something on screen has ended, or has begun: time to ask again. */
export const outrun = (cards: readonly Card[], now: number): boolean =>
  cards.some(
    (c) =>
      c.kind !== 'recording' && (c.on ? c.on.stop <= now && now - c.on.stop < 6 * 3600 : !!c.starts && c.starts <= now),
  );

/** What a card is, on a shelf: its key, and for a program, which goes by the key of its channel, the hour too. Reminders say it so. */
export const cardId = (c: Card): string => (c.kind === 'program' ? `${c.key}@${c.starts}` : c.key);
