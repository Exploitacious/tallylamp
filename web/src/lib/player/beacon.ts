import { BASE } from '../api/client';
import type { Beat } from '../api/types';

/** The last word of a page that is going away: saves the place, and with `end` gives the line back. */
export function beacon(session: string, beat: Beat, end: boolean): boolean {
  const id = encodeURIComponent(session);
  const path = end ? `play/${id}?end=1` : `play/${id}/beat`;
  const body = new Blob([JSON.stringify(beat)], { type: 'application/json' });
  return navigator.sendBeacon(`${BASE}api/${path}`, body);
}
