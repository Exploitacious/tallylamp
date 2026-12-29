import { resource } from './cache.svelte';
import { api, ApiError, BASE, call, del, get, post, put, type CallOptions } from './client';
import { data } from './resources';
import './tabs'; // what is written from here, the other tabs hear
import { inTurn, queue } from './turns';
import type * as T from './types';

/**
 * The routes nothing on the first screen asks: the settings, the first run, what is done to one title or file. They live here,
 * not with the others in `api`, so that the first script does not carry them.
 *
 * What changes one thing keeps its turn behind the change before it (turns.ts), named here. Those that `marks.set` sends
 * (seen, follows, hidden, programs) wait there already, and must not wait here a second time.
 */

const id = (s: string | number) => encodeURIComponent(s);
/** Keys have slashes that are part of the path. */
const key = (s: string) => s.split('/').map(encodeURIComponent).join('/');
/** A DELETE of the thing as it was pressed on: the server keeps one that was changed since (409 `changed`). */
const pressed = (path: string, stamp: string | undefined) => (stamp ? `${path}?stamp=${id(stamp)}` : path);

/*
 * The answer to a write is the thing as it is now, its stamp with it. It takes its place at once in what was read, so that
 * a deletion pressed before the next read names what this screen itself made of the thing.
 */
const into = <X extends { id: unknown }>(all: X[], now: X) => all.map((x) => (x.id === now.id ? now : x));
export function held(now: T.Recording): T.Recording {
  // `missed` answers a stop before anything had come in: it is gone from the lists, not changed in them.
  if (!now || now.state === 'missed') return now;
  data.recordings().patch((all) => into(all, now));
  data.library().patch((all) => ({ ...all, recordings: into(all.recordings ?? [], now) }));
  laterData.series().patch((all) => all.map((s) => ({ ...s, coming: into(s.coming ?? [], now) })));
  return now;
}
function grouped(now: T.Group): T.Group {
  laterData.groups().patch((all) => ({ ...all, groups: into(all.groups, now) }));
  return now;
}

/** Lists that wait to be deleted, as they were pressed on (acts.ts): a write sent before the press moves them along. */
export const pressedOn = new Map<string, Pick<T.Scope, 'id' | 'stamp'>>();
/**
 * This screen has written the list that was `was`: wherever that version is held, it goes by the new stamp. A version that
 * lacks somebody else's change keeps its own, and a deletion of it is refused.
 */
function restamp(list: string, was: string | undefined, now: string | undefined, waited: object | undefined): void {
  if (!was || !now) return;
  const moved = (l: T.Scope) => (l.id === list && l.stamp === was ? { ...l, stamp: now } : l);
  const waits = pressedOn.get(list);
  if (waits && waits !== waited && waits.stamp === was) waits.stamp = now;
  data.library().patch((all) => ({ ...all, lists: all.lists.map(moved) }));
  data.lists().patch((all) => all.map(moved));
  data.scopes().patch((all) => all.map(moved));
}

export const later = {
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
  pair: (req: Omit<T.SignInRequest, 'password'>, o?: CallOptions) => post<T.PairStart>('pair', req, o),
  pairState: (secret: string, o?: CallOptions) => get<T.PairState>(`pair/${id(secret)}`, undefined, o),
  pairApprove: (code: string, first = false, o?: CallOptions) =>
    post<void>('pair/approve', { code, ...(first ? { first } : {}) }, o),
  addProfile: (p: T.ProfileRequest, o?: CallOptions) => post<T.Profile>('profiles', p, o),
  saveProfile: (pid: string, p: T.ProfileRequest, o?: CallOptions) =>
    inTurn(`profile/${pid}`, () => put<T.Profile>(`profiles/${id(pid)}`, p, o)),
  removeProfile: (pid: string, o?: CallOptions) => inTurn(`profile/${pid}`, () => del<void>(`profiles/${id(pid)}`, o)),
  record: (r: T.RecordRequest, o?: CallOptions) => post<T.Recording>('recordings', r, o),
  beside: (session: string, o?: CallOptions) => get<T.Beside>(`play/${id(session)}/beside`, undefined, o),
  private: (on: boolean, o?: CallOptions) => inTurn('private', () => put<void>('private', { on }, o)),
  guides: (o?: CallOptions) => get<T.Guides>('guides', undefined, o),
  /** What of the guides a channel could follow; with words, what they find. */
  guideOptions: (k: string, words: string, o?: CallOptions) =>
    get<T.GuideOption[]>(`channels/${key(k)}/guide`, words ? { q: words } : undefined, o),
  lineLog: (before?: number, o?: CallOptions) => get<T.LineLog>('line/log', before ? { before } : undefined, o),
  history: (before?: number, o?: CallOptions, playable?: 0 | 1) => get<T.History>('history', { before, playable }, o),
  // My list's programs, by channel@start, and a whole kind of the list at once.
  saveProgram: (k: string) => put<T.Undoable>(`watchlist/${key(k)}?undo=1`, undefined, { twice: false }),
  removeProgram: (k: string) => del<T.Undoable>(`watchlist/${key(k)}?undo=1`),
  emptyList: (kind: ListKind) => inTurn('listed', () => del<T.WatchlistEmptied>(`watchlist?kind=${kind}`)),
  restoreList: (kind: ListKind) => inTurn('listed', () => post<T.WatchlistEmptied>(`watchlist/restore?kind=${kind}`)),
  goAfter: (rid: number, days: number) =>
    inTurn(`recording/${rid}`, () => put<T.Recording>(`recordings/${rid}/goes`, { days }).then(held)),
  searchPage: (q: string, all: boolean, kind: string, offset: number) =>
    get<T.Results>('search', { q, all: all || undefined, kind, offset }),
  logs: (o?: CallOptions) => get<T.ScreenLog[]>('logs', undefined, o),
  removeLog: (lid: number, o?: CallOptions) => inTurn(`logs/${lid}`, () => del<void>(`logs/${lid}`, o)),
  series: (o?: CallOptions) => get<T.Series[]>('series', undefined, o),
  reminders: (o?: CallOptions) => get<T.Reminder[]>('reminders', undefined, o),
  push: (o?: CallOptions) => get<T.PushState>('push', undefined, o),
  savePush: (p: T.PushRequest, o?: CallOptions) => put<void>('push', p, o),
  dropPush: (o?: CallOptions) => del<void>('push', o),
  prefs: (o?: CallOptions) => get<T.Prefs>('prefs', undefined, o),
  /** Which variant is tried first; without a source the picture decides again. */
  setFirst: (k: string, source: string | undefined, o?: CallOptions) =>
    inTurn(`first/${k}`, () =>
      source ? put<void>(`channels/${key(k)}/first`, { source }, o) : del<void>(`channels/${key(k)}/first`, o),
    ),
  regroup: (what: 'titles' | 'channels', r: T.Regroup, o?: CallOptions) => post<void>(`${what}/regroup`, r, o),
  /** The copy this person wants of a film or show; without one the choice is ours again. */
  pickCopy: (k: string, source?: string) =>
    inTurn(`copy/${k}`, () =>
      source ? put<void>(`titles/${id(k)}/copy`, { source }) : del<void>(`titles/${id(k)}/copy`),
    ),
  /** Brings a film or an episode into the house. The slashes of an episode's key are not part of the path here. */
  fetchTitle: (k: string, source?: string, o?: CallOptions) =>
    inTurn(`fetch/${k}`, () => post<import('./model').FilmStatus>(`titles/${id(k)}/fetch`, { source }, o)),
  leaveTitle: (k: string, o?: CallOptions) => inTurn(`fetch/${k}`, () => del<void>(`titles/${id(k)}/fetch`, o)),
  forgetHistory: (entry?: number, o?: CallOptions) =>
    inTurn(entry === undefined ? 'history' : `history/${entry}`, () =>
      del<void>(entry === undefined ? 'history' : `history/${entry}`, o),
    ),
  orderFavorites: (keys: string[], o?: CallOptions) => inTurn('fav', () => put<void>('favorites', { keys }, o)),
  tokens: (o?: CallOptions) => get<T.AccessToken[]>('tokens', undefined, o),
  addToken: (name: string, scope: string, o?: CallOptions) => post<T.AccessToken>('tokens', { name, scope }, o),
  removeToken: (tid: string, o?: CallOptions) => del<void>(`tokens/${id(tid)}`, o),
  saveRecording: (rid: number, r: T.RecordRequest, o?: CallOptions) =>
    inTurn(`recording/${rid}`, () => put<T.Recording>(`recordings/${rid}`, r, o).then(held)),
  stopRecording: (rid: number, o?: CallOptions) =>
    inTurn(`recording/${rid}`, () => post<T.Recording>(`recordings/${rid}/stop`, undefined, o).then(held)),
  removeRecording: (rid: number, stamp?: string, o?: CallOptions) =>
    inTurn(`recording/${rid}`, () => del<void>(pressed(`recordings/${rid}`, stamp), o)),
  endSeries: (sid: number, stamp?: string, o?: CallOptions) =>
    inTurn(`series/${sid}`, () => del<void>(pressed(`series/${sid}`, stamp), o)),
  giveBack: (holder?: string, o?: CallOptions) => post<T.LineBack>('line/back', { holder: holder ?? '' }, o),
  nameDevice: (addr: string, name: string, o?: CallOptions) => post<void>('house/device', { addr, name }, o),
  changePassword: (c: T.PasswordChange, o?: CallOptions) => post<T.PasswordChanged>('house/password', c, o),
  saveScreen: (screen: string, edit: T.ScreenEdit, o?: CallOptions) =>
    inTurn(`screen/${screen}`, () => put<T.Screen[]>(`screens/${id(screen)}`, edit, o)),
  removeScreen: (screen: string, o?: CallOptions) =>
    inTurn(`screen/${screen}`, () => del<T.Screen[]>(`screens/${id(screen)}`, o)),
  command: (screen: string, c: T.Command, o?: CallOptions) =>
    inTurn(`command/${screen}`, () => post<void>(`screens/${id(screen)}/command`, c, o)),
  /** Send what changes; the rest stays as it is. */
  saveHouse: (h: Partial<T.House>, o?: CallOptions) => inTurn('house', () => put<T.House>('house', h, o)),
  refreshCatalog: (o?: CallOptions) => post<void>('house/refresh', undefined, o),
  addGuide: (g: T.GuideRequest, o?: CallOptions) => post<T.Guides>('guides', g, o),
  editGuide: (g: string, change: T.GuideRequest, o?: CallOptions) =>
    inTurn(`guides/${g}`, () => put<T.Guides>(`guides/${id(g)}`, change, o)),
  removeGuide: (g: string, o?: CallOptions) => inTurn(`guides/${g}`, () => del<T.Guides>(`guides/${id(g)}`, o)),
  checkGuide: (g: string, o?: CallOptions) =>
    inTurn(`guides/${g}`, () => post<T.Guides>(`guides/${id(g)}/check`, undefined, o)),
  /** What it follows from now on; null is none, undefined lets the server find one again. */
  chooseGuide: (k: string, c: T.GuideChoice | null | undefined, o?: CallOptions) =>
    inTurn(`guide/${k}`, () =>
      c === undefined
        ? del<void>(`channels/${key(k)}/guide`, o)
        : put<void>(`channels/${key(k)}/guide`, c ?? { guide: '', id: '' }, o),
    ),

  // What the house changes about its channels. The PIN that opens a lock is asked for by `call`.
  unlock: (u: T.Unlock) => post<T.Locks>('unlock', u),
  relock: () => del<T.Locks>('unlock'),
  setLocks: (screen: string, l: Partial<T.LockRules>) =>
    inTurn(`locks/${screen}`, () => put<T.LockRules>(`screens/${id(screen)}/locks`, l)),
  changeChannel: (k: string, c: T.ChannelChange) =>
    inTurn(`channel/${k}`, () => put<T.ChannelsChanged>(`channels/${key(k)}`, c, { deadline: 30_000 })),
  restoreChannel: (k: string) => inTurn(`channel/${k}`, () => del<T.ChannelsChanged>(`channels/${key(k)}`)),
  changeChannels: (c: T.ChannelsChange) =>
    inTurn('channel', () => post<T.ChannelsChanged>('channels/edit', c, { deadline: 60_000 })),
  channelEdits: () => get<T.ChannelEdits>('channels/edits'),
  groups: () => get<T.Groups>('groups'),
  setGroupRules: (r: T.GroupRules) => inTurn('groups', () => put<T.Groups>('groups', r)),
  previewGroups: (r: T.GroupRules) => post<T.GroupName[]>('groups/preview', r),
  addGroup: (g: T.GroupChange) => post<T.Group>('groups', g),
  changeGroup: (g: string, c: T.GroupChange) =>
    inTurn(`group/${g}`, () => put<T.Group>(`groups/${key(g)}`, c).then(grouped)),
  dropGroup: (g: string, stamp?: string, o?: CallOptions) =>
    inTurn(`group/${g}`, () => del<void>(pressed(`groups/${key(g)}`, stamp), o)),
  chooseScope: (s: string, c: T.ScopeChoice) => inTurn(`scope/${s}`, () => put<void>(`scopes/${key(s)}`, c)),
  hideMany: (keys: string[], hidden: boolean) =>
    inTurn(
      keys.map((k) => `hidden/${k}`),
      () => put<void>('hidden', { keys, hidden }),
    ),
  hidden: () => get<T.Hidden>('hidden'),
  matchBrought: (text: string) => post<T.BringMatch>('bring/match', { text }, { deadline: 60_000 }),
  bring: (b: T.Brought) => put<void>('bring', b),

  // Subtitles the house keeps, and the two online services.
  subtitles: (k: string, o?: CallOptions) => get<T.Subtitles>(`titles/${id(k)}/subtitles`, undefined, o),
  addSubtitle: (k: string, s: T.SubtitleUpload) =>
    post<T.Subtitle>(`titles/${id(k)}/subtitles`, s, { deadline: 40_000 }),
  findSubtitles: (k: string, lang: string, source?: string) =>
    get<T.SubtitleOffers>(`titles/${id(k)}/subtitles/find`, { lang, source }, { deadline: 30_000 }),
  fetchSubtitle: (k: string, offer: string) =>
    post<T.Subtitle>(`titles/${id(k)}/subtitles/find`, { id: offer }, { deadline: 30_000 }),
  editSubtitle: (sid: number, e: T.SubtitleEdit) =>
    inTurn(`subtitle/${sid}`, () => put<T.Subtitle>(`subtitles/${sid}`, e)),
  removeSubtitle: (sid: number) => inTurn(`subtitle/${sid}`, () => del<void>(`subtitles/${sid}`)),
  services: (o?: CallOptions) => get<T.Services>('services', undefined, o),
  saveOpenSubtitles: (e: T.SubtitleServiceEdit) =>
    inTurn('services/opensubtitles', () => put<T.Services>('services/opensubtitles', e, { deadline: 40_000 })),
  dropOpenSubtitles: () => inTurn('services/opensubtitles', () => del<T.Services>('services/opensubtitles')),
  saveTraktApp: (e: T.TraktHouseEdit) =>
    inTurn('services/trakt', () => put<T.Services>('services/trakt', e, { deadline: 40_000 })),
  dropTraktApp: () => inTurn('services/trakt', () => del<T.Services>('services/trakt', { deadline: 40_000 })),
  trakt: (o?: CallOptions) => get<T.Trakt>('trakt', undefined, o),
  saveTrakt: (e: T.TraktEdit) => inTurn('trakt', () => put<T.Trakt>('trakt', e)),
  dropTrakt: () => inTurn('trakt', () => del<T.TraktGone>('trakt', { deadline: 30_000 })),
  connectTrakt: () => inTurn('trakt', () => post<T.Trakt>('trakt/connect', undefined, { deadline: 30_000 })),
  cancelTrakt: () => inTurn('trakt', () => del<T.Trakt>('trakt/connect')),
  syncTrakt: () => post<void>('trakt/sync'),

  // What a person marks and changes, and who is here (acts.ts).
  signOut: (o?: CallOptions) => post<void>('signout', undefined, o),
  chooseProfile: (req: T.SelectProfile, o?: CallOptions) => post<T.Boot>('profile', req, o),
  /** Only what is given changes: the server keeps the rest as it was. */
  savePrefs: (p: Partial<T.Prefs>, o?: CallOptions) => put<T.Prefs>('prefs', p, o),
  // Marks answer with the name of the press for `api.undo`. Never sent twice: the second would take "watched" for what was there.
  setSeen: (k: string, on: boolean) =>
    on
      ? put<T.Undoable>(`seen/${key(k)}?undo=1`, undefined, { twice: false })
      : del<T.Undoable>(`seen/${key(k)}?undo=1`),
  setSeenAll: (keys: string[], seen: boolean) => put<T.Undoable>('seen?undo=1', { keys, seen }, { twice: false }),
  forgetProgress: (k: string, o?: CallOptions) => inTurn(`seen/${k}`, () => del<void>(`progress/${key(k)}`, o)),
  setFollow: (team: string, on: boolean, o?: CallOptions) =>
    on ? put<void>(`follows/${key(team)}`, undefined, o) : del<void>(`follows/${key(team)}`, o),
  unfollow: (team: string) => del<T.Undoable>(`follows/${key(team)}?undo=1`),
  hide: (k: string) => put<T.Undoable>(`hidden/${key(k)}?undo=1`, undefined, { twice: false }),
  removeList: (list: string, stamp?: string, o?: CallOptions) =>
    inTurn(`list/${list}`, () => del<void>(pressed(`lists/${id(list)}`, stamp), o)),
  addList: (name: string, keys: string[], o?: CallOptions) => post<T.Scope>('lists', { name, keys }, o),
  /**
   * Changes what the list is by now, not what a screen last saw of it: read and saved in one turn, so that another press's or
   * another device's channels and name stay. `speaks`: whose notices a press takes away; a new name or order takes none.
   */
  editList: (list: string, edit: ListEdit, speaks: string[] = []) => {
    const waited = pressedOn.get(list); // a deletion that was pressed already: this write is no part of what it was pressed on
    return queue(
      `list/${list}`,
      async () => {
        const now = (await api.lists()).find((l) => l.id === list);
        if (!now) throw new ApiError(404, 'not_found', 'That list no longer exists.');
        const made = await put<T.Scope>(`lists/${id(list)}`, { name: now.name, keys: now.keys ?? [], ...edit(now) });
        restamp(list, now.stamp, made.stamp, waited);
        return made;
      },
      { speaks },
    ).done;
  },
  /** Its name alone. The channels on it are asked for in the same turn: one that is just being added is among them. */
  renameList: (list: string, name: string) => later.editList(list, () => ({ name })),
  /** `holder` is who had it when the button was drawn: somebody else by now is not stopped. */
  stopLine: (holder?: string, o?: CallOptions) => post<void>('line/stop', { holder }, o),
  answer: (prompt: string, option: string, o?: CallOptions) => post<void>(`prompts/${id(prompt)}`, { option }, o),

  clearLog: (o?: CallOptions) => del<void>('line/log', o),
  health: (o?: CallOptions) => get<T.Health>('health', undefined, o),
  /** Replaces everybody and what they saved. `file` is what `exportUrl` gave. */
  importAll: (file: unknown, o?: CallOptions) => post<void>('import', file, { deadline: 120_000, ...o }),
};

export type ListKind = 'films' | 'shows' | 'programs' | 'all';
/** What an edit makes of a list: its new name, its new channels, or both. */
export type ListEdit = (now: T.Scope) => { name?: string; keys?: string[] };
/** A screen's log, as text to read or a file to keep. */
export const logUrl = (lid: number) => `${BASE}api/logs/${lid}`;

/** A link that downloads what the household saved. */
export const exportUrl = () => `${BASE}api/export`;

/** A route asks for a grown-up's PIN (`call`): whether somebody typed it, and it is worth asking the route again. */
export const asked = async (err: T.ErrorBody, method: string, body: unknown): Promise<boolean> =>
  (await import('../pin')).asked(err, method, body);

const SECOND = 1000;
/** Answers that only the settings and a channel's page ask for: like `data`, loaded with those. */
export const laterData = {
  reminders: () => resource('reminders', later.reminders, { keep: 'later', fresh: 60 * SECOND }),
  series: () => resource('series', later.series, { keep: 'later', fresh: 60 * SECOND }),
  /** With `playable` 1 what can't be played is left out. */
  history: (playable: 0 | 1 = 0) =>
    resource(`history/${playable}`, (o) => later.history(undefined, o, playable), {
      keep: 'later',
      fresh: 20 * SECOND,
    }),
  guides: () => resource('guides', later.guides, { keep: false, fresh: 5 * SECOND }),
  guideOptions: (key: string, words: string) =>
    resource(`guide-options/${key}/${words}`, (o) => later.guideOptions(key, words, o), {
      keep: false,
      fresh: 60 * SECOND,
    }),
  lineLog: () => resource('line/log', (o) => later.lineLog(undefined, o), { fresh: 20 * SECOND }),
  groups: () => resource('scopes/groups', later.groups, { keep: false, fresh: 5 * SECOND }),
  channelEdits: () => resource('scopes/edits', later.channelEdits, { keep: false, fresh: 5 * SECOND }),
  logs: () => resource('logs', later.logs, { keep: false, fresh: 5 * SECOND }),
  hidden: () => resource('scopes/hidden', later.hidden, { keep: false, fresh: 5 * SECOND }),
  trakt: () => resource('trakt', later.trakt, { keep: false, fresh: 5 * SECOND }),
};
