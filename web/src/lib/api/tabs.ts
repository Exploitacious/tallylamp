import { resync } from './cache.svelte';
import { BASE, page } from './client';
import { events } from './events.svelte';
import { session } from './stores.svelte';

/**
 * The tabs of one browser are one device to the server, and it tells a device nothing of what the device did itself. So a tab
 * says to the others what it wrote, and they take it as news from the server. Loaded with whatever writes, and with the player,
 * which every tab gets.
 */

/** By the first part of the path: what a write changes. `who`: who is here, or what is locked. */
const CHANGES: Record<string, string> = {
  favorites: 'favorites',
  watchlist: 'watchlist',
  seen: 'seen',
  progress: 'progress',
  follows: 'follows',
  reminders: 'reminders',
  hidden: 'hidden',
  taste: 'taste',
  recordings: 'recordings',
  series: 'recordings',
  lists: 'lists',
  history: 'history',
  prefs: 'prefs',
  scopes: 'channels',
  undo: 'all',
  bring: 'all',
  profile: 'who',
  unlock: 'who',
  private: 'who',
};

/** Nothing for what only this tab is about, and for what the server tells every screen by itself. */
export function changeOf(path: string): string | undefined {
  const [first = '', , third] = path.split(/[/?]/);
  if (first === 'screens') return third === 'locks' ? 'who' : undefined;
  return CHANGES[first];
}

/** The star, the entry of the watchlist or the team it is about: a page that shows it need not have pressed it itself. */
export function keyOfWrite(path: string): string | undefined {
  const [, first, key] = /^(favorites|watchlist|follows)\/([^/?]+)/.exec(path) ?? [];
  const named = first && key && decodeURIComponent(key);
  return named && named.includes(':') ? named : undefined; // else it is all of them: watchlist/restore
}

/** What another tab wrote. */
export function heard(what: string, key?: string): void {
  if (what !== 'who') return events.tell('changed', { what, ...(key ? { key } : {}) });
  // First who is here: read again before that, the new person's answers would be kept as the old one's.
  const was = session.profile?.id;
  void session.refresh().then(() => session.profile?.id === was && resync()); // another person reads everything anyway
}

// Not every TV's browser has it, and one of those has one tab.
if (typeof BroadcastChannel === 'function') {
  const others = new BroadcastChannel(`tallylamp:${BASE}`);
  others.onmessage = (e: MessageEvent<string>) => {
    const [what = '', key] = e.data.split(' ');
    heard(what, key);
  };
  page.wrote = (path) => {
    const what = changeOf(path);
    if (what) others.postMessage([what, keyOfWrite(path)].filter(Boolean).join(' '));
  };
}
