import { api, type BrowseQuery, type EventsQuery, type GuideQuery, type Shelf } from './client';
import { resource } from './cache.svelte';
import { queryString } from '../router/paths';

/**
 * The answers screens read, one line each. The key doubles as what `invalidate` names.
 *
 *   const home = data.home();            // in a component
 *   {#each home.data?.rows ?? [] as row}
 */
const SECOND = 1000;
const q = (o: object) => queryString(o as Record<string, string | number | boolean | undefined>);

export const data = {
  home: () => resource('home', api.home, { keep: 'now', fresh: 20 * SECOND }),
  scopes: () => resource('scopes', api.scopes, { keep: 'now', fresh: 5 * 60 * SECOND }),
  library: () => resource('library', api.library, { keep: 'later', fresh: 20 * SECOND }),
  events: (query: EventsQuery = {}) =>
    resource(`events${q(query)}`, (o) => api.events(query, o), { keep: 'later', fresh: 30 * SECOND }),
  guide: (query: GuideQuery) =>
    resource(`guide${q(query)}`, (o) => api.guide(query, o), { keep: 'later', fresh: 60 * SECOND }),
  channel: (key: string) => resource(`channel/${key}`, (o) => api.channel(key, o), { fresh: 60 * SECOND }),
  program: (key: string, start: number) =>
    resource(`program/${key}/${start}`, (o) => api.program(key, start, o), { fresh: 60 * SECOND }),
  shelves: (shelf: Shelf) =>
    resource(`shelves/${shelf}`, (o) => api.shelves(shelf, o), { keep: 'later', fresh: 5 * 60 * SECOND }),
  browse: (shelf: Shelf, query: BrowseQuery = {}) =>
    resource(`browse/${shelf}${q(query)}`, (o) => api.browse(shelf, query, o), {
      keep: query.offset ? false : 'later',
      fresh: 5 * 60 * SECOND,
    }),
  title: (key: string) => resource(`title/${key}`, (o) => api.title(key, o), { keep: 'later', fresh: 60 * SECOND }),
  search: (query: string, all = false) =>
    resource(`search${q({ q: query, all })}`, (o) => api.search(query, all, o), { fresh: 60 * SECOND }),
  recordings: () => resource('recordings', api.recordings, { keep: 'later', fresh: 20 * SECOND }),
  series: () => resource('series', api.series, { keep: 'later', fresh: 60 * SECOND }),
  history: () => resource('history', (o) => api.history(undefined, o), { keep: 'later', fresh: 20 * SECOND }),
  reminders: () => resource('reminders', api.reminders, { keep: 'later', fresh: 60 * SECOND }),
  lists: () => resource('lists', api.lists, { fresh: 60 * SECOND }),
  screens: () => resource('screens', api.screens, { fresh: 10 * SECOND }),
  house: () => resource('house', api.house, { fresh: 20 * SECOND }),
  guides: () => resource('guides', api.guides, { keep: false, fresh: 5 * SECOND }),
  guideOptions: (key: string, words: string) =>
    resource(`guide-options/${key}/${words}`, (o) => api.guideOptions(key, words, o), {
      keep: false,
      fresh: 60 * SECOND,
    }),
  lineLog: () => resource('line/log', (o) => api.lineLog(undefined, o), { fresh: 20 * SECOND }),
};
