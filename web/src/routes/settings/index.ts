import type { Component } from 'svelte';
import type { IconName } from '../../lib/ui';
import { ENTRIES, type Entry } from './entries';

export { ENTRIES, type Entry };

/** Every place in Settings and every single setting, so that one field can find them. What is not here cannot be found. */
export interface Section {
  id: string;
  name: string;
  /** What is in it, for the list on a phone. */
  about: string;
  icon: IconName;
  group: 'you' | 'house' | 'more';
  adult?: boolean;
  /** Whose the settings on it are, said once at the top. Left out where a page says it group by group. */
  scope?: 'profile' | 'device' | 'household';
  /** What it was called before, so that who knows it by that name still finds it. */
  words?: string;
  load: () => Promise<{ default: Component }>;
}
export const SECTIONS: Section[] = [
  {
    id: 'you',
    name: 'Appearance and playback',
    about: 'Theme, languages, subtitles and playback',
    icon: 'person',
    group: 'you',
    scope: 'profile',
    words: 'Look and playing',
    load: () => import('./You.svelte'),
  },
  {
    id: 'likes',
    name: 'Recommendations',
    about: 'Titles you like, your feedback and hidden genres',
    icon: 'thumb',
    group: 'you',
    scope: 'profile',
    words: 'What you like',
    load: () => import('./Likes.svelte'),
  },
  {
    id: 'screen',
    name: 'This device',
    about: 'Name, privacy, PINs, TV mode and performance',
    icon: 'desktop',
    group: 'you',
    scope: 'device',
    words: 'This screen',
    load: () => import('./ThisScreen.svelte'),
  },
  {
    id: 'trakt',
    name: 'Trakt',
    about: 'Sync your watch history and watchlist',
    icon: 'check',
    group: 'you',
    adult: true,
    scope: 'profile',
    load: () => import('./Online.svelte'),
  },
  {
    id: 'people',
    name: 'Profiles',
    about: 'Names, PINs and what children may watch',
    icon: 'people',
    group: 'house',
    adult: true,
    scope: 'household',
    words: 'People kids',
    load: () => import('./People.svelte'),
  },
  {
    id: 'screens',
    name: 'Devices',
    about: 'Signed-in devices, password and pairing',
    icon: 'tv',
    group: 'house',
    adult: true,
    scope: 'household',
    words: 'Screens',
    load: () => import('./Screens.svelte'),
  },
  {
    id: 'channels',
    name: 'Channels',
    about: 'Names, numbers, groups and locks',
    icon: 'channels',
    group: 'house',
    adult: true,
    scope: 'household',
    load: () => import('./Channels.svelte'),
  },
  {
    id: 'lineup',
    name: 'Languages and regions',
    about: 'Default languages, countries and local stations',
    icon: 'globe',
    group: 'house',
    adult: true,
    scope: 'household',
    words: 'Countries and languages',
    load: () => import('./Lineup.svelte'),
  },
  {
    id: 'guides',
    name: 'Program guides',
    about: 'TV listings and guide sources',
    icon: 'guide',
    group: 'house',
    adult: true,
    scope: 'household',
    load: () => import('./Guides.svelte'),
  },
  {
    id: 'connection',
    name: 'Provider connection',
    about: 'Server address, sign-in and test',
    icon: 'channels',
    group: 'house',
    adult: true,
    scope: 'household',
    words: 'Connection line',
    load: () => import('./Connection.svelte'),
  },
  {
    id: 'storage',
    name: 'Storage and recording',
    about: 'Storage limits, downloads and recording defaults',
    icon: 'inHouse',
    group: 'house',
    adult: true,
    scope: 'household',
    load: () => import('./Storage.svelte'),
  },
  {
    id: 'online',
    name: 'Online services',
    about: 'OpenSubtitles and Trakt, off until you set them up',
    icon: 'globe',
    group: 'house',
    adult: true,
    scope: 'household',
    load: () => import('./Online.svelte'),
  },
  {
    id: 'programs',
    name: 'Integrations',
    about: 'API keys for Home Assistant and scripts',
    icon: 'outside',
    group: 'house',
    adult: true,
    scope: 'household',
    words: 'Other programs',
    load: () => import('./Programs.svelte'),
  },
  {
    id: 'log',
    name: 'Activity log',
    about: 'Who watched what, and when',
    icon: 'clock',
    group: 'house',
    adult: true,
    scope: 'household',
    words: 'House log',
    load: () => import('./Log.svelte'),
  },
  {
    id: 'data',
    name: 'Data and history',
    about: 'Backups, viewing history and local cache',
    icon: 'fetch',
    group: 'more',
    words: 'Your data',
    load: () => import('./Data.svelte'),
  },
  {
    id: 'about',
    name: 'About',
    about: 'Version, catalog, shortcuts and licenses',
    icon: 'info',
    group: 'more',
    load: () => import('./About.svelte'),
  },
];

/**
 * The words of a name or of what was typed, taken apart the same way, so that a setting is found by the name it shows:
 * "24-hour", "screen's" and "watching?" too.
 */
const wordsOf = (s: string): string[] =>
  s
    .toLowerCase()
    .replace(/['’]/g, '')
    .split(/[^a-z0-9.]+/)
    .map((w) => w.replace(/^\.+|\.+$/g, ''))
    .filter(Boolean);

/** Every word typed must start a word of the setting. `hidden`: what its page does not show just now, which is not found. */
export function find(q: string, adult: boolean, keyboard = true, hidden: ReadonlySet<string> = new Set()): Entry[] {
  const asked = wordsOf(q);
  if (!asked.length) return [];
  const may = new Set(SECTIONS.filter((s) => adult || !s.adult).map((s) => s.id));
  return ENTRIES.filter(
    (e) => may.has(e.section) && !hidden.has(e.id) && (adult || !e.adult) && (keyboard || !e.keyboard),
  )
    .map((e) => {
      const name = wordsOf(e.name);
      const section = SECTIONS.find((s) => s.id === e.section);
      const all = [...name, ...wordsOf(e.words ?? ''), ...wordsOf(`${section?.name ?? ''} ${section?.words ?? ''}`)];
      const hit = asked.every((w) => all.some((x) => x.startsWith(w)));
      return { e, hit, inName: asked.filter((w) => name.some((x) => x.startsWith(w))).length };
    })
    .filter((x) => x.hit)
    .sort((a, b) => b.inName - a.inName)
    .map((x) => x.e);
}
