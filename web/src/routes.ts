import type { Component } from 'svelte';
import type { RouteDef } from './lib/router/router.svelte';
import { data } from './lib/api/resources';
import type { BrowseQuery } from './lib/api/client';

/**
 * Every page. A path is a promise: the server sends some of them (`Row.more`), and people bookmark them.
 * `prefetch` asks for what the page shows, never for media.
 */
const browse = (q: URLSearchParams): BrowseQuery => {
  const out: BrowseQuery = { limit: 60 };
  for (const [k, v] of q)
    Object.assign(out, { [k]: k === 'rating' ? Number(v) : k === 'uhd' || k === 'unseen' ? v === '1' : v });
  return out;
};

/** Home comes in one file with the frame, because the app opens there and draws it whole at once. main.ts hands it over. */
let Home: Component | undefined;
export const bring = (home: Component): void => void (Home = home);

export const routes = {
  home: {
    path: '/',
    title: 'Home',
    tab: 'home',
    load: async () => ({ default: Home! }),
    prefetch: () => void data.home().warm(),
  },
  guide: {
    path: '/guide/:scope?',
    title: 'Guide',
    tab: 'guide',
    load: () => import('./routes/Guide.svelte'),
    prefetch: (p) => {
      void data.scopes().warm();
      // The first hours of the first channels, so the grid opens full. A failure is told by the page.
      void import('./lib/guide/source.svelte').then((m) => m.guideOf(p.scope ?? 'mine').warm()).catch(() => undefined);
    },
  },
  events: {
    path: '/events/:when?',
    title: 'Events',
    tab: 'events',
    load: () => import('./routes/Events.svelte'),
    prefetch: (p) => void data.events({ when: (p.when as 'now') ?? 'today' }).warm(),
  },
  movies: {
    path: '/movies',
    title: 'Movies',
    tab: 'movies',
    load: () => import('./routes/Movies.svelte'),
    prefetch: () => void data.shelves('films').warm(),
  },
  moviesAll: {
    path: '/movies/all',
    title: 'All movies',
    tab: 'movies',
    load: () => import('./routes/MoviesAll.svelte'),
    prefetch: (_p, q) => void data.browse('films', browse(q)).warm(),
  },
  shows: {
    path: '/shows',
    title: 'Shows',
    tab: 'shows',
    load: () => import('./routes/Shows.svelte'),
    prefetch: () => void data.shelves('shows').warm(),
  },
  showsAll: {
    path: '/shows/all',
    title: 'All shows',
    tab: 'shows',
    load: () => import('./routes/ShowsAll.svelte'),
    prefetch: (_p, q) => void data.browse('shows', browse(q)).warm(),
  },
  title: {
    path: '/title/:key*',
    title: 'Title',
    load: () => import('./routes/Title.svelte'),
    prefetch: (p) => p.key && void data.title(p.key).warm(),
  },
  channel: {
    path: '/channel/:key',
    title: 'Channel',
    tab: 'guide',
    load: () => import('./routes/Channel.svelte'),
    prefetch: (p) => p.key && void data.channel(p.key).warm(),
  },
  search: { path: '/search', title: 'Search', tab: 'search', load: () => import('./routes/Search.svelte') },
  library: {
    path: '/library/:tab?',
    title: 'Library',
    tab: 'library',
    load: () => import('./routes/Library.svelte'),
    prefetch: () => void data.library().warm(),
  },
  settings: { path: '/settings/:section?', title: 'Settings', load: () => import('./routes/Settings.svelte') },
  pair: { path: '/pair', title: 'Pair a new device', load: () => import('./routes/Pair.svelte') },
  watch: { path: '/watch/:key*', title: 'Playing', load: () => import('./routes/Watch.svelte'), bare: true },
  ...(import.meta.env.DEV
    ? { kit: { path: '/kit/:part?', title: 'Kit', load: () => import('./kit/Kit.svelte') } }
    : {}),
} as const satisfies Record<string, RouteDef>;

export type RouteName = Exclude<keyof typeof routes, 'kit'>;
