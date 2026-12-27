import type { Prefs } from './types';

/**
 * Preferences that had not been confirmed by the server when a page was left, for the page that opens next in this tab. A
 * reload asks who is here before the save that was on its way has landed, so the answer is older than what was on screen.
 */
const KEY = 'tl.prefs-on-the-way';
/** Older than this is no reload, and the server's answer is the one that counts. */
const KEEPS = 60_000;

interface Left {
  profile: string;
  at: number;
  changes: Partial<Prefs>;
}

export function leave(profile: string, changes: Partial<Prefs>): void {
  try {
    if (Object.keys(changes).length)
      sessionStorage.setItem(KEY, JSON.stringify({ profile, at: Date.now(), changes } satisfies Left));
  } catch (err) {
    console.warn('a choice on its way could not be kept for the next page', err);
  }
}

/** The server has it, or has refused it. */
export function arrived(): void {
  try {
    sessionStorage.removeItem(KEY);
  } catch (err) {
    console.warn('what was kept for the next page could not be dropped', err);
  }
}

/** What this person had on the way, if it is from a moment ago. */
export function onTheWay(profile: string): Partial<Prefs> | undefined {
  try {
    const left = JSON.parse(sessionStorage.getItem(KEY) ?? 'null') as Left | null;
    return left && left.profile === profile && Date.now() - left.at < KEEPS ? left.changes : undefined;
  } catch (err) {
    console.warn('what was kept for this page could not be read', err);
    return undefined;
  }
}
