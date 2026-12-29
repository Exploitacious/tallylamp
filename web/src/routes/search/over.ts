import type { Card } from '../../lib/api';
import { midway, span, when } from '../../lib/format/time';

/**
 * When a program that is over was: "Ended 1 hour 5 minutes ago", later the time it began. Nothing for one that is not over, so
 * that it is not said to have started. Here and not beside the other words for times, which are in the first script.
 */
export function over(c: Card, now: number, h24 = false): string | undefined {
  if (c.kind !== 'program' || !c.ends || !c.starts || c.ends > now) return undefined;
  return now - c.ends < 3 * 3600 ? `Ended ${span(now - c.ends)} ago` : when(c.starts, now, h24);
}

/** The second line of its row; undefined where the row says it the usual way. */
export function overLine(c: Card, now: number, h24 = false): string | undefined {
  const at = over(c, now, h24);
  return at && (c.sub ? `${c.sub}, ${midway(at).replace(/^Ended/, 'ended')}` : at);
}
