/**
 * What is true of this person, this screen and this household, for the settings that are not always there (entries.ts). Each is
 * read only when somebody asks, and is the same answer the setting's own page draws from.
 */
import { data, house, marks, session, type Card, type House } from '../../lib/api';
import { laterData } from '../../lib/api/later';
import { clock } from '../../lib/clock.svelte';
import { houseSettings } from '../../lib/house/settings.svelte';
import { look } from '../../lib/look.svelte';
import { push } from '../../lib/push.svelte';
import { tasteData } from '../../lib/taste/say';
import { ENTRIES, there } from './index';
import type { Facts } from './entries';

/** What a fetched answer says: not known while it is on its way. One that can't be had leaves the row, whose page says why. */
const from = <T>(r: { data: T | undefined; error: unknown }, is: (d: T) => boolean): boolean | undefined =>
  r.data !== undefined ? is(r.data) : r.error ? true : undefined;

/** Whether this device asks for an adult PIN before the household's settings, and none is open or its time is up. */
export function locked(): boolean {
  const locks = session.boot?.locks;
  return !!locks?.settings && (!locks.door || (!!locks.doorUntil && locks.doorUntil <= clock.now()));
}

/** The household's settings. A locked device asks for the PIN when they are read: typing in the search is no reason to ask. */
function household(is: (h: House) => boolean): boolean | undefined {
  if (session.kid) return false;
  if (locked()) return true;
  const now = houseSettings.now;
  return now ? is(now) : data.house().error ? true : undefined;
}

/** The ratings somebody gave that still stand: what Recommendations lists. */
export const rated = (list: Card[], as: string): Card[] =>
  list.filter((c) => marks.taste({ key: c.key, taste: c.taste ?? as }) === as);

export const facts: Facts = {
  get adult() {
    return !session.kid;
  },
  get keyboard() {
    return !look.touch || look.remote;
  },
  get ownScreen() {
    return (house.screens.find((s) => s.this) ?? session.screen)?.trust !== 'kid';
  },
  get ownSubtitles() {
    return session.prefs.subtitles !== 'off' && session.prefs.subtitles !== 'auto';
  },
  get hiddenGroups() {
    return from(laterData.hidden(), (h) => h.groups.length > 0);
  },
  get picks() {
    return from(tasteData(), (t) => t.offer.length > 0);
  },
  get genres() {
    return from(tasteData(), (t) => t.allGenres.length > 0);
  },
  get ratings() {
    return from(tasteData(), (t) => rated(t.more, 'more').length + rated(t.less, 'less').length > 0);
  },
  get locks() {
    return !!session.boot?.locks;
  },
  get push() {
    return push.state ? push.state !== 'kid' : push.lost ? false : undefined;
  },
  get trakt() {
    if (session.kid) return false;
    return from(laterData.trakt(), (t) => !!(t.available && t.connected && !t.code));
  },
  get child() {
    return !!session.boot?.profiles?.some((p) => p.kind === 'kid');
  },
  get files() {
    return household((h) => !!h.source.files);
  },
  get learned() {
    return (session.boot?.catalog.details?.of ?? 0) > 0;
  },
};

/** Whether one setting has its row: for the page that draws it. */
export const shows = (id: string): boolean =>
  there(
    ENTRIES.find((e) => e.id === id)!,
    facts,
  );
