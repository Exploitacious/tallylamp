import { BASE, call, del, get, post, put, type CallOptions } from './client';
import type * as T from './types';

/**
 * The routes nothing on the first screen asks: the settings, the first run, what is done to one title or file. They live here,
 * not with the others in `api`, so that the first script does not carry them.
 */

const id = (s: string | number) => encodeURIComponent(s);
/** Keys have slashes that are part of the path. */
const key = (s: string) => s.split('/').map(encodeURIComponent).join('/');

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
  saveProfile: (pid: string, p: T.ProfileRequest, o?: CallOptions) => put<T.Profile>(`profiles/${id(pid)}`, p, o),
  removeProfile: (pid: string, o?: CallOptions) => del<void>(`profiles/${id(pid)}`, o),
  prefs: (o?: CallOptions) => get<T.Prefs>('prefs', undefined, o),
  /** Which variant is tried first; without a source the picture decides again. */
  setFirst: (k: string, source: string | undefined, o?: CallOptions) =>
    source ? put<void>(`channels/${key(k)}/first`, { source }, o) : del<void>(`channels/${key(k)}/first`, o),
  regroup: (what: 'titles' | 'channels', r: T.Regroup, o?: CallOptions) => post<void>(`${what}/regroup`, r, o),
  /** The copy this person wants of a film or show; without one the choice is ours again. */
  pickCopy: (k: string, source?: string) =>
    source ? put<void>(`titles/${id(k)}/copy`, { source }) : del<void>(`titles/${id(k)}/copy`),
  /** Brings a film or an episode into the house. The slashes of an episode's key are not part of the path here. */
  fetchTitle: (k: string, source?: string, o?: CallOptions) =>
    post<import('./model').FilmStatus>(`titles/${id(k)}/fetch`, { source }, o),
  leaveTitle: (k: string, o?: CallOptions) => del<void>(`titles/${id(k)}/fetch`, o),
  forgetHistory: (entry?: number, o?: CallOptions) =>
    del<void>(entry === undefined ? 'history' : `history/${entry}`, o),
  orderFavorites: (keys: string[], o?: CallOptions) => put<void>('favorites', { keys }, o),
  tokens: (o?: CallOptions) => get<T.AccessToken[]>('tokens', undefined, o),
  addToken: (name: string, scope: string, o?: CallOptions) => post<T.AccessToken>('tokens', { name, scope }, o),
  removeToken: (tid: string, o?: CallOptions) => del<void>(`tokens/${id(tid)}`, o),
  saveRecording: (rid: number, r: T.RecordRequest, o?: CallOptions) => put<T.Recording>(`recordings/${rid}`, r, o),
  stopRecording: (rid: number, o?: CallOptions) => post<T.Recording>(`recordings/${rid}/stop`, undefined, o),
  removeRecording: (rid: number, o?: CallOptions) => del<void>(`recordings/${rid}`, o),
  endSeries: (sid: number, o?: CallOptions) => del<void>(`series/${sid}`, o),
  giveBack: (holder?: string, o?: CallOptions) => post<T.LineBack>('line/back', { holder: holder ?? '' }, o),
  nameDevice: (addr: string, name: string, o?: CallOptions) => post<void>('house/device', { addr, name }, o),
  changePassword: (c: T.PasswordChange, o?: CallOptions) => post<T.PasswordChanged>('house/password', c, o),
  saveScreen: (screen: string, edit: T.ScreenEdit, o?: CallOptions) =>
    put<T.Screen[]>(`screens/${id(screen)}`, edit, o),
  removeScreen: (screen: string, o?: CallOptions) => del<T.Screen[]>(`screens/${id(screen)}`, o),
  command: (screen: string, c: T.Command, o?: CallOptions) => post<void>(`screens/${id(screen)}/command`, c, o),
  /** Send what changes; the rest stays as it is. */
  saveHouse: (h: Partial<T.House>, o?: CallOptions) => put<T.House>('house', h, o),
  refreshCatalog: (o?: CallOptions) => post<void>('house/refresh', undefined, o),
  addGuide: (g: T.GuideRequest, o?: CallOptions) => post<T.Guides>('guides', g, o),
  editGuide: (g: string, change: T.GuideRequest, o?: CallOptions) => put<T.Guides>(`guides/${id(g)}`, change, o),
  removeGuide: (g: string, o?: CallOptions) => del<T.Guides>(`guides/${id(g)}`, o),
  checkGuide: (g: string, o?: CallOptions) => post<T.Guides>(`guides/${id(g)}/check`, undefined, o),
  /** What it follows from now on; null is none, undefined lets the server find one again. */
  chooseGuide: (k: string, c: T.GuideChoice | null | undefined, o?: CallOptions) =>
    c === undefined
      ? del<void>(`channels/${key(k)}/guide`, o)
      : put<void>(`channels/${key(k)}/guide`, c ?? { guide: '', id: '' }, o),
  clearLog: (o?: CallOptions) => del<void>('line/log', o),
  health: (o?: CallOptions) => get<T.Health>('health', undefined, o),
  /** Replaces everybody and what they saved. `file` is what `exportUrl` gave. */
  importAll: (file: unknown, o?: CallOptions) => post<void>('import', file, { deadline: 120_000, ...o }),
};

/** A link that downloads what the household saved. */
export const exportUrl = () => `${BASE}api/export`;
