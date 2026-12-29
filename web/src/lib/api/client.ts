import { able } from './able';
import type * as T from './types';
import { saving } from './saving.svelte';

/**
 * The routes in docs/API.md, typed. Nothing else in the app calls fetch. Those that nothing on the first screen asks are in
 * later.ts, so that they load with what asks them.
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
/**
 * `leaving` is set while the page is being left (turns.ts): what is sent then, the browser finishes without it. `wrote` hears
 * of every write the server took (tabs.ts).
 */
export const page: { leaving: boolean; wrote?: (path: string) => void } = { leaving: false };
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

export async function call<R>(
  method: string,
  path: string,
  query: Values | undefined,
  body: unknown,
  opts: CallOptions,
  headers: Record<string, string> = {},
): Promise<R> {
  // What changes something is said to be on its way (saving.svelte.ts). A picture that is on is no setting.
  if ((method !== 'PUT' && method !== 'DELETE') || path.startsWith('play'))
    return send<R>(method, path, query, body, opts, headers);
  const settled = saving.start();
  try {
    const answer = await send<R>(method, path, query, body, opts, headers);
    settled(true);
    return answer;
  } catch (err) {
    settled(false);
    throw err;
  }
}

async function send<R>(
  method: string,
  path: string,
  query: Values | undefined,
  body: unknown,
  opts: CallOptions,
  headers: Record<string, string>,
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
      keepalive: opts.keepalive ?? page.leaving,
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
    if (res.ok && method !== 'GET') page.wrote?.(path);
    if (res.status === 204 || res.status === 202) return undefined as R;
    const text = await res.text();
    let data: unknown;
    try {
      data = text ? JSON.parse(text) : undefined;
    } catch {
      throw new ApiError(
        res.status,
        'not_json',
        "Another server answered instead of Tallylamp. Check the address you're using.",
      );
    }
    if (res.ok) return data as R;
    if (res.status === 409 && /^play(?:\/[^/]+\/seek)?$/.test(path)) throw new ConflictError(data as T.Conflict);
    const err = (data as T.Error | undefined)?.error;
    // A grown-up's PIN is all it takes: asked for here, so that whoever asked just gets the answer.
    if (err?.code.includes('lock') && (await (await import('./later')).asked(err, method, body)))
      return await call<R>(method, path, query, body, opts, headers);
    throw new ApiError(
      res.status,
      err?.code ?? `http_${res.status}`,
      err?.message ?? 'The request failed. Try again in a moment.',
    );
  } catch (err) {
    if (err instanceof ApiError) throw err;
    if (late) throw new ApiError(0, 'deadline', 'The server took too long to respond. Try again.');
    if (isAbort(err)) throw err;
    throw new ApiError(
      0,
      'unreachable',
      "Can't reach Tallylamp. Check your network connection and that the server is running.",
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

/**
 * Asks for a picture under a name of its own. When the answer is no longer waited for, or never came, that name ends
 * what the server opened: it would hold the connection, and nobody here knows its id.
 */
async function opens(path: string, body: object, o?: CallOptions): Promise<T.Session> {
  const ask = Math.random().toString(36).slice(2);
  try {
    return await post<T.Session>(path, { ...body, ask }, { deadline: 20_000, twice: true, ...o });
  } catch (err) {
    if (!(err instanceof ConflictError || (err instanceof ApiError && err.status)))
      void del(`play/${ask}`).catch(() => undefined);
    throw err;
  }
}

export interface GuideQuery {
  /** Only channels without listings. */
  bare?: boolean;
  scope: string;
  offset?: number;
  limit?: number;
  from?: number;
  hours?: number;
  q?: string;
  /** `q` is for names, numbers and cities, and not for what is on. */
  names?: boolean;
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
  boot: (home = false, start?: boolean) => get<T.Boot>('boot', { with: home && 'home', start }),
  home: (o?: CallOptions) => get<T.Home>('home', undefined, o),
  scopes: (o?: CallOptions) => get<T.Scope[]>('scopes', undefined, o),
  guide: (q: GuideQuery, o?: CallOptions) => get<T.GuideWindow>('guide', { ...q }, o),
  channel: (k: string, o?: CallOptions) => get<T.ChannelDetail>(`channels/${key(k)}`, undefined, o),
  program: (k: string, start: number, o?: CallOptions) =>
    get<T.ProgramDetail>(`channels/${key(k)}/program`, { start }, o),
  tune: (digits: string, o?: CallOptions) => get<T.Card[]>('tune', { n: digits }, o),
  events: (q: EventsQuery = {}, o?: CallOptions) => get<T.Events>('events', { ...q }, o),
  browse: (shelf: Shelf, q: BrowseQuery = {}, o?: CallOptions) => get<T.Browse>(`browse/${shelf}`, { ...q }, o),
  shelves: (shelf: Shelf, o?: CallOptions) => get<T.Row[]>(`shelves/${shelf}`, undefined, o),
  title: async (k: string, o?: CallOptions) =>
    get<T.TitlePage>(`titles/${key(k)}`, { on: await (await able()).capsWords() }, o),
  search: (q: string, all = false, o?: CallOptions) => get<T.Results>('search', { q, all }, o),
  library: (o?: CallOptions) => get<T.Library>('library', undefined, o),

  // With a way back: the answer names what `undo` takes back, so that it returns to how it was. Empty when the press
  // changed nothing. What puts something there is never sent twice: the second would take its own doing for what was there.
  setFavorite: (k: string) => put<T.Undoable>(`favorites/${key(k)}?undo=1`, undefined, { twice: false }),
  setWatchlist: (k: string) => put<T.Undoable>(`watchlist/${key(k)}?undo=1`, undefined, { twice: false }),
  unfavorite: (k: string) => del<T.Undoable>(`favorites/${key(k)}?undo=1`),
  unlist: (k: string) => del<T.Undoable>(`watchlist/${key(k)}?undo=1`),
  undo: (press: string) => post<void>(`undo/${id(press)}`),
  remind: (k: string, r: Reminder) => put<T.Undoable>(`reminders/${key(k)}?undo=1`, r, { twice: false }),
  forgetReminder: (k: string, o?: CallOptions) => del<void>(`reminders/${key(k)}`, o),
  lists: (o?: CallOptions) => get<T.Scope[]>('lists', undefined, o),
  recordings: (o?: CallOptions) => get<T.Recording[]>('recordings', undefined, o),

  /**
   * Throws `ConflictError` when someone else has the line. The grant itself may take a few seconds. A screen has one session, so
   * asking twice opens one thing.
   */
  play: (r: T.PlayRequest, o?: CallOptions) => opens('play', r, o),
  beat: (session: string, b: T.Beat, o?: CallOptions) =>
    post<T.BeatReply>(`play/${id(session)}/beat`, b, { deadline: 8_000, ...o }),
  seekLive: (session: string, start: number, last: T.Beat, o?: CallOptions) =>
    opens(`play/${id(session)}/seek`, { start, last }, o),
  stop: (session: string, o?: CallOptions) => del<void>(`play/${id(session)}`, o),

  line: (o?: CallOptions) => get<T.Line>('line', undefined, o),
  screens: (o?: CallOptions) => get<T.Screen[]>('screens', undefined, o),
  house: (o?: CallOptions) => get<T.House>('house', undefined, o),
};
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
