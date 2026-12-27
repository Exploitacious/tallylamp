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
  load: () => Promise<{ default: Component }>;
}
export const SECTIONS: Section[] = [
  {
    id: 'you',
    name: 'Look and playing',
    about: 'Theme, languages, subtitles, skipping',
    icon: 'person',
    group: 'you',
    load: () => import('./You.svelte'),
  },
  {
    id: 'likes',
    name: 'What you like',
    about: 'Picks, genres to leave out, what you said',
    icon: 'thumb',
    group: 'you',
    load: () => import('./Likes.svelte'),
  },
  {
    id: 'screen',
    name: 'This screen',
    about: 'Its name, TV mode, how much it draws',
    icon: 'desktop',
    group: 'you',
    load: () => import('./ThisScreen.svelte'),
  },
  {
    id: 'trakt',
    name: 'Trakt',
    about: 'What you watched, kept in your Trakt account',
    icon: 'check',
    group: 'you',
    adult: true,
    load: () => import('./Online.svelte'),
  },
  {
    id: 'people',
    name: 'People',
    about: 'Who watches here, PINs, what kids may see',
    icon: 'people',
    group: 'house',
    adult: true,
    load: () => import('./People.svelte'),
  },
  {
    id: 'screens',
    name: 'Screens',
    about: 'Every screen that is signed in, the house password, and the TV apps',
    icon: 'tv',
    group: 'house',
    adult: true,
    load: () => import('./Screens.svelte'),
  },
  {
    id: 'channels',
    name: 'Channels',
    about: 'Names, numbers, groups, locks, many at once',
    icon: 'channels',
    group: 'house',
    adult: true,
    load: () => import('./Channels.svelte'),
  },
  {
    id: 'lineup',
    name: 'Countries and languages',
    about: 'Languages, countries, your city',
    icon: 'globe',
    group: 'house',
    adult: true,
    load: () => import('./Lineup.svelte'),
  },
  {
    id: 'guides',
    name: 'Program guides',
    about: 'Listings for days ahead, free ones and your own',
    icon: 'guide',
    group: 'house',
    adult: true,
    load: () => import('./Guides.svelte'),
  },
  {
    id: 'connection',
    name: 'Connection',
    about: 'The server your channels come from',
    icon: 'channels',
    group: 'house',
    adult: true,
    load: () => import('./Connection.svelte'),
  },
  {
    id: 'storage',
    name: 'Storage and recording',
    about: 'Room for live, movies and recordings',
    icon: 'inHouse',
    group: 'house',
    adult: true,
    load: () => import('./Storage.svelte'),
  },
  {
    id: 'online',
    name: 'Online services',
    about: 'OpenSubtitles and Trakt, off until you turn them on',
    icon: 'globe',
    group: 'house',
    adult: true,
    load: () => import('./Online.svelte'),
  },
  {
    id: 'programs',
    name: 'Other programs',
    about: 'Keys for Home Assistant and scripts',
    icon: 'outside',
    group: 'house',
    adult: true,
    load: () => import('./Programs.svelte'),
  },
  {
    id: 'log',
    name: 'House log',
    about: 'Who watched what, and when',
    icon: 'clock',
    group: 'house',
    adult: true,
    load: () => import('./Log.svelte'),
  },
  {
    id: 'data',
    name: 'Your data',
    about: 'Export, import, clear your history',
    icon: 'fetch',
    group: 'more',
    load: () => import('./Data.svelte'),
  },
  {
    id: 'about',
    name: 'About',
    about: 'Version, counts, shortcuts, licenses',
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

/** Every word typed must start a word of the setting. */
export function find(q: string, adult: boolean, keyboard = true): Entry[] {
  const asked = wordsOf(q);
  if (!asked.length) return [];
  const may = new Set(SECTIONS.filter((s) => adult || !s.adult).map((s) => s.id));
  return ENTRIES.filter((e) => may.has(e.section) && (adult || !e.adult) && (keyboard || !e.keyboard))
    .map((e) => {
      const name = wordsOf(e.name);
      const all = [
        ...name,
        ...wordsOf(e.words ?? ''),
        ...wordsOf(SECTIONS.find((s) => s.id === e.section)?.name ?? ''),
      ];
      const hit = asked.every((w) => all.some((x) => x.startsWith(w)));
      return { e, hit, inName: asked.filter((w) => name.some((x) => x.startsWith(w))).length };
    })
    .filter((x) => x.hit)
    .sort((a, b) => b.inName - a.inName)
    .map((x) => x.e);
}
