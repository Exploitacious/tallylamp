import type { Library } from '../../lib/api/types';
import { episodeCode } from '../../lib/format/words';
import type { IconName } from '../../lib/ui/icons';

/** The parts of the library, in the order people reach for them. */
export interface Place {
  id: string;
  name: string;
  icon: IconName;
  count?: (l: Library) => number;
}
export const PLACES = [
  { id: 'continue', name: 'Continue watching', icon: 'play', count: (l) => l.continue.length },
  { id: 'favorites', name: 'Favorites', icon: 'star', count: (l) => l.favorites.length },
  { id: 'watchlist', name: 'Watchlist', icon: 'plus', count: (l) => l.watchlist.length + l.programs.length },
  { id: 'shows', name: 'Shows in progress', icon: 'shows', count: (l) => l.shows.length },
  { id: 'recordings', name: 'Recordings', icon: 'record', count: (l) => l.recordings.length },
  { id: 'in-house', name: 'Saved on server', icon: 'inHouse', count: (l) => l.inHouse.length },
  { id: 'teams', name: 'Teams', icon: 'events', count: (l) => l.teams.length },
  { id: 'history', name: 'History', icon: 'clock' },
] as const satisfies Place[] as readonly Place[];

/**
 * A wall of posters draws four episodes of one show alike: the line under each says which it is. A pick's line already says why it
 * is there, and keeps saying that.
 */
export function toldApart<C extends { kind: string; key: string; sub?: string; why?: string }>(card: C): C {
  if (card.kind !== 'episode' || card.why) return card;
  const why = [episodeCode(card.key), card.sub].filter(Boolean).join(', ');
  return why ? { ...card, why } : card;
}
