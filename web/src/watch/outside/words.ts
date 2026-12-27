import type { Session } from '../../lib/api/types';

/**
 * How long the address lives that was made for a session, in words (docs/API.md, "Another app plays it"): a channel as it
 * is now holds the line, so it is let go of sooner than what can wait.
 */
export function unused(s: Pick<Session, 'kind' | 'live'>): string {
  const m = s.kind !== 'catchup' && s.live && !s.live.ends ? 2 : 10;
  return `Open it within ${m} minutes. The URL stops working ${m} minutes after the other app stops playing.`;
}
