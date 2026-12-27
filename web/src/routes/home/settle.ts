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
  if (going) return { card: going, reason: 'Continue watching', action: 'Resume' };
  const channel = home.rows.flatMap((r) => r.cards).find((c) => c.kind === 'channel' && !gone(c.key));
  return channel && { card: channel, reason: 'On now', action: `Watch ${channel.title}` };
}

/** The row of what is on TV for a person: its cards are each a thing at an hour, and every answer deals them anew. */
const TV = 'on-for-you';

/** What the person has taken off the page. */
type Away = (c: Card) => boolean;

/**
 * A card of that row which a new deal leaves out is not gone: it stays until it is over, unless it was hidden or refused
 * (`away`). Not one that was offered from the start, which holds only as long as the server says so.
 */
function holds(c: Card, now: number, away?: Away): Card | undefined {
  if (!(c.ends! > now) || c.play?.start || away?.(c)) return;
  // Begun since it was dealt: the card says so itself, or Home would go on asking for it.
  return c.starts! <= now ? { ...c, on: { title: c.title, start: c.starts!, stop: c.ends! }, play: { key: c.key } } : c;
}

function sameOrder(shown: readonly Card[], fresh: readonly Card[], now: number, away?: Away): Card[] {
  const next = new Map(fresh.map((c) => [cardId(c), c]));
  const held = new Set<string>(); // by title: another showing of what is held and still to come is not added beside it
  const kept = shown.flatMap((c) => {
    const is = next.get(cardId(c));
    if (is) return is;
    const old = now ? holds(c, now, away) : undefined;
    // Once it has begun the next showing may be the one they can still see whole.
    if (old && c.starts! > now) held.add(c.title);
    return old ?? [];
  });
  for (const c of kept) next.delete(cardId(c));
  return [...kept, ...[...next.values()].filter((c) => !held.has(c.title))];
}

/** Rows and their cards stay where they are. */
export function steadyRows(shown: readonly Row[], fresh: readonly Row[], now = 0, away?: Away): Row[] {
  const next = new Map(fresh.map((r) => [r.id, r]));
  const kept = shown.flatMap((r) => {
    // The row of TV stays for what it holds, also when the new answer has no such row.
    const is = next.get(r.id) ?? (r.id === TV ? { ...r, cards: [] } : undefined);
    return is ? [{ ...is, cards: sameOrder(r.cards, is.cards, r.id === TV ? now : 0, away) }] : [];
  });
  for (const r of kept) next.delete(r.id);
  const all = [...kept, ...next.values()];
  // A game that is held there is not among the others as well.
  const there = new Set(all.find((r) => r.id === TV)?.cards.map((c) => c.key));
  return all.map((r) => (r.id === 'tonight' ? { ...r, cards: r.cards.filter((c) => !there.has(c.key)) } : r));
}

/** Without the programs of the row of TV that are over: the server may say the same as before, and then no new answer comes. */
export function current(home: Home, now: number): Home {
  const ended = (c: Card) => c.kind === 'program' && !!c.ends && c.ends <= now;
  if (!home.rows.some((r) => r.id === TV && r.cards.some(ended))) return home;
  return { ...home, rows: home.rows.map((r) => (r.id === TV ? { ...r, cards: r.cards.filter((c) => !ended(c)) } : r)) };
}

/** `over`: what the shown lead was about is no longer so, such as something to join that has stopped. */
export function steady(shown: Home, fresh: Home, over: boolean, now = 0, away?: Away): Home {
  const lead = over || !shown.lead || shown.lead.card.key === fresh.lead?.card.key ? fresh.lead : shown.lead;
  return { ...(lead ? { lead } : {}), rows: steadyRows(shown.rows, fresh.rows, now, away) };
}
