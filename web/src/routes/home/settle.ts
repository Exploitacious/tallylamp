import type { Card, Home, Lead, Row } from '../../lib/api/types';
import { cardId } from '../../lib/format/onair';

/**
 * What Home shows when a new answer arrives. The first one after opening is taken as it is; after that somebody is looking, and a
 * page that moves under a finger or a focus ring plays the wrong thing. So: words and progress change, things that are gone go, and
 * whatever is new waits at the end of its row until the next visit.
 */

/** The lead: the server's, unless the person has just taken it away. */
export function leadOf(home: Home, gone: (key: string) => boolean): Lead | undefined {
  if (home.lead && !gone(home.lead.card.key)) return home.lead;
  const going = home.rows.find((r) => r.id === 'continue')?.cards.find((c) => !gone(c.key));
  if (going) return { card: going, reason: 'Continue', action: 'Resume' };
  const channel = home.rows.flatMap((r) => r.cards).find((c) => c.kind === 'channel' && !gone(c.key));
  return channel && { card: channel, reason: 'On now', action: `Watch ${channel.title}` };
}

function sameOrder(shown: readonly Card[], fresh: readonly Card[]): Card[] {
  const next = new Map(fresh.map((c) => [cardId(c), c]));
  const kept = shown.flatMap((c) => next.get(cardId(c)) ?? []);
  for (const c of kept) next.delete(cardId(c));
  return [...kept, ...next.values()];
}

/** Rows and their cards stay where they are. */
export function steadyRows(shown: readonly Row[], fresh: readonly Row[]): Row[] {
  const next = new Map(fresh.map((r) => [r.id, r]));
  const kept = shown.flatMap((r) => {
    const now = next.get(r.id);
    return now ? [{ ...now, cards: sameOrder(r.cards, now.cards) }] : [];
  });
  for (const r of kept) next.delete(r.id);
  return [...kept, ...next.values()];
}

/** `over`: what the shown lead was about is no longer so, such as something to join that has stopped. */
export function steady(shown: Home, fresh: Home, over: boolean): Home {
  const lead = over || !shown.lead || shown.lead.card.key === fresh.lead?.card.key ? fresh.lead : shown.lead;
  return { ...(lead ? { lead } : {}), rows: steadyRows(shown.rows, fresh.rows) };
}
