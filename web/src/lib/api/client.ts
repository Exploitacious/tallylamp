import { able } from './able';
import type * as T from './types';

/**
 * Every route in docs/API.md, typed. Nothing else in the app calls fetch.
 *
 * Every request can be aborted and has a deadline. A failure is an `ApiError` whose `message` is a sentence a person
 * can act on: the server's own when it sent one, ours when it could not be reached.
 */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = 'ApiError';
  }
  /** Nobody answered: worth trying again, and the last known answer is still good. */
  get offline(): boolean {
    return this.status === 0;
  }
}

/** 409 from play: not an error but a question, with its words and choices written by the server. */
export class ConflictError extends ApiError {
  constructor(readonly conflict: T.Conflict) {
    super(409, 'conflict', conflict.title);
    this.name = 'ConflictError';
  }
}

export interface CallOptions {
  signal?: AbortSignal | undefined;
  /** Milliseconds until we stop waiting. */
  deadline?: number;
  /** Finish even when the page is going away. */
  keepalive?: boolean;
  /** Doing it twice is the same as doing it once: asked again when the network failed. Without a word here: GET and PUT. */
  twice?: boolean;
}

type Values = Record<string, string | number | boolean | undefined | null>;

export const BASE = new URL('.', document.baseURI).pathname;
const DEADLINE = 15_000;

function url(path: string, query?: Values): string {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(query ?? {}))
    if (v !== undefined && v !== null && v !== '' && v !== false) q.set(k, String(v === true ? 1 : v));
  const s = q.toString();
  return `${BASE}api/${path}${s ? `?${s}` : ''}`;
}

const id = (s: string | number) => encodeURIComponent(s);
/** Keys have slashes ("show/2/4") that are part of the path. */
const key = (s: string) => s.split('/').map(encodeURIComponent).join('/');

const isAbort = (err: unknown) => err instanceof DOMException && err.name === 'AbortError';
export const aborted = (err: unknown): boolean => isAbort(err);

async function call<R>(
  method: string,
  path: string,
  query: Values | undefined,
  body: unknown,
  opts: CallOptions,
  headers: Record<string, string> = {},
): Promise<R> {
  const stop = new AbortController();
  const forward = () => stop.abort(opts.signal?.reason);
  if (opts.signal?.aborted) throw new DOMException('aborted', 'AbortError');
  opts.signal?.addEventListener('abort', forward, { once: true });
  let late = false;
  const timer = setTimeout(() => {
    late = true;
    stop.abort();
  }, opts.deadline ?? DEADLINE);
  try {
    const init: RequestInit = {
      method,
      signal: stop.signal,
      credentials: 'same-origin',
      keepalive: opts.keepalive ?? false,
      headers: { Accept: 'application/json', ...headers },
    };
    if (body !== undefined) {
      init.body = JSON.stringify(body);
      (init.headers as Record<string, string>)['Content-Type'] = 'application/json';
    } else if (method !== 'GET') {
      // Changing requests carry JSON even when empty: a form on another site cannot send that.
      init.body = '{}';
      (init.headers as Record<string, string>)['Content-Type'] = 'application/json';
    }
    let res: Response;
    try {
      res = await fetch(url(path, query), init);
    } catch (err) {
      // A laptop that just changed networks fails once and then works.
      if (!(opts.twice ?? (method === 'GET' || method === 'PUT')) || isAbort(err) || stop.signal.aborted) throw err;
      await new Promise((done) => setTimeout(done, 300));
      res = await fetch(url(path, query), init);
    }
    if (res.status === 204 || res.status === 202) return undefined as R;
    const text = await res.text();
    let data: unknown;
    try {
      data = text ? JSON.parse(text) : undefined;
    } catch {
      throw new ApiError(
        res.status,
        'not_json',
        "Something between here and Tallylamp answered instead of it. Check the address you're using.",
      );
    }
    if (res.ok) return data as R;
    if (res.status === 409 && /^play(?:\/[^/]+\/seek)?$/.test(path)) throw new ConflictError(data as T.Conflict);
    const err = (data as T.Error | undefined)?.error;
    throw new ApiError(
      res.status,
      err?.code ?? `http_${res.status}`,
      err?.message ?? 'Tallylamp could not do that. Try again in a moment.',
    );
  } catch (err) {
    if (err instanceof ApiError) throw err;
    if (late) throw new ApiError(0, 'deadline', 'Tallylamp is taking too long to answer. Trying again may help.');
    if (isAbort(err)) throw err;
    throw new ApiError(
      0,
      'unreachable',
      "Can't reach Tallylamp. Check that it's running and that you're on the house network.",
    );
  } finally {
    clearTimeout(timer);
    opts.signal?.removeEventListener('abort', forward);
  }
}

export const get = <R>(path: string, query?: Values, o: CallOptions = {}) => call<R>('GET', path, query, undefined, o);
export const post = <R>(path: string, body?: unknown, o: CallOptions = {}) => call<R>('POST', path, undefined, body, o);
export const put = <R>(path: string, body?: unknown, o: CallOptions = {}) => call<R>('PUT', path, undefined, body, o);
export const del = <R>(path: string, o: CallOptions = {}) => call<R>('DELETE', path, undefined, undefined, o);

export interface GuideQuery {
  scope: string;
  offset?: number;
  limit?: number;
  from?: number;
  hours?: number;
  q?: string;
}
export interface BrowseQuery {
  /** What is in the file, in a copy the person understands. */
  hdr?: boolean;
  surround?: boolean;
  subs?: boolean;
  sort?: 'new' | 'rating' | 'year' | 'title';
  genre?: string;
  decade?: string;
  rating?: number;
  /** A code, or `any`. Left out: the languages the person understands. */
  lang?: string;
  uhd?: boolean;
  unseen?: boolean;
  house?: boolean;
  collection?: string;
  q?: string;
  offset?: number;
  limit?: number;
}
export interface EventsQuery {
  when?: 'now' | 'today' | 'week' | 'undated';
  sport?: string;
  q?: string;
}
export type Shelf = 'films' | 'shows';
export interface Reminder {
  channel: string;
  start: number;
  title: string;
  /** Minutes before the start. */
  before: number;
}

export const api = {
  /** `home`: with the answer the first screen shows, so that opening is one question. */
  boot: (home = false, o?: CallOptions) => get<T.Boot>('boot', home ? { with: 'home' } : undefined, o),
  setupTest: (source: T.SourceSettings, token?: string, o: CallOptions = {}) =>
    call<T.Catalog>(
      'POST',
      'setup/test',
      undefined,
      source,
      { deadline: 40_000, ...o },
      token ? { 'X-Setup-Token': token } : {},
    ),
  setup: (req: T.SetupRequest, o?: CallOptions) => post<T.Boot>('setup', req, { deadline: 40_000, ...o }),
  signIn: (req: T.SignInRequest, o?: CallOptions) => post<T.Boot>('signin', req, o),
  signOut: (o?: CallOptions) => post<void>('signout', undefined, o),
  pair: (req: Omit<T.SignInRequest, 'password'>, o?: CallOptions) => post<T.PairStart>('pair', req, o),
  pairState: (secret: string, o?: CallOptions) => get<T.PairState>(`pair/${id(secret)}`, undefined, o),
  pairApprove: (code: string, o?: CallOptions) => post<void>('pair/approve', { code }, o),
  chooseProfile: (req: T.SelectProfile, o?: CallOptions) => post<T.Boot>('profile', req, o),
  addProfile: (p: T.ProfileRequest, o?: CallOptions) => post<T.Profile>('profiles', p, o),
  saveProfile: (pid: string, p: T.ProfileRequest, o?: CallOptions) => put<T.Profile>(`profiles/${id(pid)}`, p, o),
  removeProfile: (pid: string, o?: CallOptions) => del<void>(`profiles/${id(pid)}`, o),
  prefs: (o?: CallOptions) => get<T.Prefs>('prefs', undefined, o),
  savePrefs: (p: T.Prefs, o?: CallOptions) => put<T.Prefs>('prefs', p, o),

  home: (o?: CallOptions) => get<T.Home>('home', undefined, o),
  scopes: (o?: CallOptions) => get<T.Scope[]>('scopes', undefined, o),
  guide: (q: GuideQuery, o?: CallOptions) => get<T.GuideWindow>('guide', { ...q }, o),
  channel: (k: string, o?: CallOptions) => get<T.ChannelDetail>(`channels/${key(k)}`, undefined, o),
  program: (k: string, start: number, o?: CallOptions) =>
    get<T.ProgramDetail>(`channels/${key(k)}/program`, { start }, o),
  /** Which variant is tried first; without a source the picture decides again. */
  setFirst: (k: string, source: string | undefined, o?: CallOptions) =>
    source ? put<void>(`channels/${key(k)}/first`, { source }, o) : del<void>(`channels/${key(k)}/first`, o),
  regroup: (what: 'titles' | 'channels', r: T.Regroup, o?: CallOptions) => post<void>(`${what}/regroup`, r, o),
  tune: (digits: string, o?: CallOptions) => get<T.Card[]>('tune', { n: digits }, o),
  events: (q: EventsQuery = {}, o?: CallOptions) => get<T.Events>('events', { ...q }, o),
  browse: (shelf: Shelf, q: BrowseQuery = {}, o?: CallOptions) => get<T.Browse>(`browse/${shelf}`, { ...q }, o),
  shelves: (shelf: Shelf, o?: CallOptions) => get<T.Row[]>(`shelves/${shelf}`, undefined, o),
  title: async (k: string, o?: CallOptions) =>
    get<T.TitlePage>(`titles/${key(k)}`, { on: await (await able()).capsWords() }, o),
  /** The copy this person wants of a film or show; without one the choice is ours again. */
  pickCopy: (k: string, source?: string) =>
    source ? put<void>(`titles/${id(k)}/copy`, { source }) : del<void>(`titles/${id(k)}/copy`),
  /** Brings a film or an episode into the house. The slashes of an episode's key are not part of the path here. */
  fetchTitle: (k: string, source?: string, o?: CallOptions) =>
    post<import('./model').FilmStatus>(`titles/${id(k)}/fetch`, { source }, o),
  leaveTitle: (k: string, o?: CallOptions) => del<void>(`titles/${id(k)}/fetch`, o),
  search: (q: string, all = false, o?: CallOptions) => get<T.Results>('search', { q, all }, o),
  library: (o?: CallOptions) => get<T.Library>('library', undefined, o),
  history: (before?: number, o?: CallOptions) => get<T.History>('history', { before }, o),
  forgetHistory: (entry?: number, o?: CallOptions) =>
    del<void>(entry === undefined ? 'history' : `history/${entry}`, o),

  setFavorite: (k: string, on: boolean, o?: CallOptions) =>
    on ? put<void>(`favorites/${key(k)}`, undefined, o) : del<void>(`favorites/${key(k)}`, o),
  orderFavorites: (keys: string[], o?: CallOptions) => put<void>('favorites', { keys }, o),
  setWatchlist: (k: string, on: boolean, o?: CallOptions) =>
    on ? put<void>(`watchlist/${key(k)}`, undefined, o) : del<void>(`watchlist/${key(k)}`, o),
  setSeen: (k: string, on: boolean, o?: CallOptions) =>
    on ? put<void>(`seen/${key(k)}`, undefined, o) : del<void>(`seen/${key(k)}`, o),
  setSeenAll: (keys: string[], seen: boolean, o?: CallOptions) => put<void>('seen', { keys, seen }, o),
  forgetProgress: (k: string, o?: CallOptions) => del<void>(`progress/${key(k)}`, o),
  setFollow: (team: string, on: boolean, o?: CallOptions) =>
    on ? put<void>(`follows/${key(team)}`, undefined, o) : del<void>(`follows/${key(team)}`, o),
  remind: (k: string, r: Reminder, o?: CallOptions) => put<void>(`reminders/${key(k)}`, r, o),
  push: (o?: CallOptions) => get<T.PushState>('push', undefined, o),
  savePush: (p: T.PushRequest, o?: CallOptions) => put<void>('push', p, o),
  dropPush: (o?: CallOptions) => del<void>('push', o),
  tokens: (o?: CallOptions) => get<T.AccessToken[]>('tokens', undefined, o),
  addToken: (name: string, scope: string, o?: CallOptions) => post<T.AccessToken>('tokens', { name, scope }, o),
  removeToken: (tid: string, o?: CallOptions) => del<void>(`tokens/${id(tid)}`, o),
  reminders: (o?: CallOptions) => get<T.Reminder[]>('reminders', undefined, o),
  forgetReminder: (k: string, o?: CallOptions) => del<void>(`reminders/${key(k)}`, o),
  setHidden: (k: string, on: boolean, o?: CallOptions) =>
    on ? put<void>(`hidden/${key(k)}`, undefined, o) : del<void>(`hidden/${key(k)}`, o),
  lists: (o?: CallOptions) => get<T.Scope[]>('lists', undefined, o),
  addList: (name: string, keys: string[], o?: CallOptions) => post<T.Scope>('lists', { name, keys }, o),
  saveList: (list: string, name: string, keys: string[], o?: CallOptions) =>
    put<T.Scope>(`lists/${id(list)}`, { name, keys }, o),
  removeList: (list: string, o?: CallOptions) => del<void>(`lists/${id(list)}`, o),

  recordings: (o?: CallOptions) => get<T.Recording[]>('recordings', undefined, o),
  record: (r: T.RecordRequest, o?: CallOptions) => post<T.Recording>('recordings', r, o),
  saveRecording: (rid: number, r: T.RecordRequest, o?: CallOptions) => put<T.Recording>(`recordings/${rid}`, r, o),
  stopRecording: (rid: number, o?: CallOptions) => post<T.Recording>(`recordings/${rid}/stop`, undefined, o),
  removeRecording: (rid: number, o?: CallOptions) => del<void>(`recordings/${rid}`, o),
  series: (o?: CallOptions) => get<T.Series[]>('series', undefined, o),
  endSeries: (sid: number, o?: CallOptions) => del<void>(`series/${sid}`, o),

  /**
   * Throws `ConflictError` when someone else has the line. The grant itself may take a few seconds. A screen has one session, so
   * asking twice opens one thing.
   */
  play: (r: T.PlayRequest, o?: CallOptions) => post<T.Session>('play', r, { deadline: 20_000, twice: true, ...o }),
  beat: (session: string, b: T.Beat, o?: CallOptions) =>
    post<T.BeatReply>(`play/${id(session)}/beat`, b, { deadline: 8_000, ...o }),
  seekLive: (session: string, start: number, last: T.Beat, o?: CallOptions) =>
    post<T.Session>(`play/${id(session)}/seek`, { start, last }, { deadline: 20_000, twice: true, ...o }),
  stop: (session: string, o?: CallOptions) => del<void>(`play/${id(session)}`, o),

  line: (o?: CallOptions) => get<T.Line>('line', undefined, o),
  /** `holder` is who had it when the button was drawn: somebody else by now is not stopped. */
  stopLine: (holder?: string, o?: CallOptions) => post<void>('line/stop', { holder }, o),
  giveBack: (holder?: string, o?: CallOptions) => post<T.LineBack>('line/back', { holder: holder ?? '' }, o),
  nameDevice: (addr: string, name: string, o?: CallOptions) => post<void>('house/device', { addr, name }, o),
  changePassword: (c: T.PasswordChange, o?: CallOptions) => post<T.PasswordChanged>('house/password', c, o),
  answer: (prompt: string, option: string, o?: CallOptions) => post<void>(`prompts/${id(prompt)}`, { option }, o),
  screens: (o?: CallOptions) => get<T.Screen[]>('screens', undefined, o),
  saveScreen: (screen: string, edit: T.ScreenEdit, o?: CallOptions) =>
    put<T.Screen[]>(`screens/${id(screen)}`, edit, o),
  removeScreen: (screen: string, o?: CallOptions) => del<T.Screen[]>(`screens/${id(screen)}`, o),
  command: (screen: string, c: T.Command, o?: CallOptions) => post<void>(`screens/${id(screen)}/command`, c, o),
  house: (o?: CallOptions) => get<T.House>('house', undefined, o),
  /** Send what changes; the rest stays as it is. */
  saveHouse: (h: Partial<T.House>, o?: CallOptions) => put<T.House>('house', h, o),
  refreshCatalog: (o?: CallOptions) => post<void>('house/refresh', undefined, o),
  guides: (o?: CallOptions) => get<T.Guides>('guides', undefined, o),
  addGuide: (g: T.GuideRequest, o?: CallOptions) => post<T.Guides>('guides', g, o),
  editGuide: (g: string, change: T.GuideRequest, o?: CallOptions) => put<T.Guides>(`guides/${id(g)}`, change, o),
  removeGuide: (g: string, o?: CallOptions) => del<T.Guides>(`guides/${id(g)}`, o),
  checkGuide: (g: string, o?: CallOptions) => post<T.Guides>(`guides/${id(g)}/check`, undefined, o),
  /** What of the guides a channel could follow; with words, what they find. */
  guideOptions: (k: string, words: string, o?: CallOptions) =>
    get<T.GuideOption[]>(`channels/${key(k)}/guide`, words ? { q: words } : undefined, o),
  /** What it follows from now on; null is none, undefined lets the server find one again. */
  chooseGuide: (k: string, c: T.GuideChoice | null | undefined, o?: CallOptions) =>
    c === undefined
      ? del<void>(`channels/${key(k)}/guide`, o)
      : put<void>(`channels/${key(k)}/guide`, c ?? { guide: '', id: '' }, o),
  lineLog: (before?: number, o?: CallOptions) => get<T.LineLog>('line/log', before ? { before } : undefined, o),
  clearLog: (o?: CallOptions) => del<void>('line/log', o),
  health: (o?: CallOptions) => get<T.Health>('health', undefined, o),
  /** Replaces everybody and what they saved. `file` is what `exportUrl` gave. */
  importAll: (file: unknown, o?: CallOptions) => post<void>('import', file, { deadline: 120_000, ...o }),
};
/** A link that downloads what the household saved. */
export const exportUrl = () => url('export');

/** The last word of a page that is going away: saves the place, and with `end` gives the line back. */
export function beacon(session: string, beat: T.Beat, end: boolean): boolean {
  const path = end ? `play/${id(session)}` : `play/${id(session)}/beat`;
  const body = new Blob([JSON.stringify(beat)], { type: 'application/json' });
  return navigator.sendBeacon(url(path, end ? { end: 1 } : undefined), body);
}

/** Address of an image at the width it is shown. */
export const WIDTHS = [96, 160, 240, 360, 500, 780, 1280] as const;
export function image(imageId: string, width: number): string {
  return `${BASE}img/${encodeURIComponent(imageId)}/${width}`;
}
/** The size to ask for when something is shown `css` pixels wide here. One address, not a `srcset`: we know the screen. */
export function imageFor(imageId: string, css: number): string {
  const need = css * Math.min(devicePixelRatio || 1, 2.2) * 0.92;
  return image(imageId, WIDTHS.find((w) => w >= need) ?? 1280);
}

export const streamUrl = () => url('stream');
