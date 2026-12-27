import type { ServerResponse } from 'node:http';
import type {
  Boot,
  Card,
  Conflict,
  EventCard,
  HistoryItem,
  House,
  Lead,
  Library,
  Line,
  Prefs,
  Profile,
  Progress,
  Prompt,
  Recording,
  Reminder,
  Row,
  Scope,
  Screen,
  Series,
  SeriesRule,
  Session,
  Target,
} from '../src/lib/api/types';
import type { Viewer } from '../src/lib/api/model';
import {
  allChannels,
  allEvents,
  allFilms,
  allShows,
  channelCard,
  episodeCard,
  eventCard,
  findChannel,
  findTitle,
  inScope,
  schedule,
  scopes,
  titleCard,
  type Chan,
} from './catalog.ts';
import { now, nowMs } from './clock.ts';
import { speech } from './languages.ts';
import { onForYou, onShelves, pickRows } from './taste.ts';
import { Rand } from './rand.ts';
import { view } from './series.ts';

/**
 * One pretend house. Each "room" (a cookie, set with `?room=name`) has its own, so tests running side by side do not touch each
 * other's favorites. Everything lives in memory and starts the same way every time.
 */
export interface Settings {
  /** setup, signed-out, pick-profile, ready */
  boot: string;
  /** free, unknown, or who has the line: tv (another app), kitchen (another screen), film, recording, down (engine unreachable) */
  line: string;
  /** Milliseconds to the first bytes of something that is not in the house. */
  tune: number;
  /**
   * ok, slow (never shows a picture in time), fail (the provider does not answer), broken (media this screen cannot decode until
   * the server converts it), unplayable (media that never plays), cut (pieces stop arriving, and so does everything else)
   */
  media: string;
  /** How a film is coming in: ok, or why the rest is waiting: line, provider. */
  film: string;
  /** What Mila says when she is asked for the line: no, or yes. */
  asked: string;
  /** Milliseconds added to every answer. */
  lag: number;
  /** Every answer fails: the server is away. */
  away: boolean;
  /** An empty household: no favorites, history or recordings. */
  fresh: boolean;
  /** Little to go by for picks, as with somebody new: Home asks what they like. */
  little: boolean;
  /** 100,000 movies instead of 2,000. */
  big: boolean;
  /** Milliseconds until a title's details arrive in their own second answer; 0 has them at once. */
  details: number;
  /** Milliseconds a movie takes to come into the house. */
  fetch: number;
  /** Milliseconds until somebody approves a pairing code; 0 is never. */
  pair: number;
  /** Milliseconds the first load of the lists takes after setup. */
  load: number;
  /** What leads Home: auto, or channel, film, poster, plain, episode, event, soon, none. */
  lead: string;
  /** A hundred games today instead of ten. */
  busy: boolean;
  /** Every title is far too long. */
  long: boolean;
  /** Places were moved a long way: what plays, and its page, know where they were before. */
  moved: boolean;
  /** The episode after the one that plays is not in the library. */
  gap: boolean;
}
export const DEFAULTS: Settings = {
  boot: 'ready',
  line: 'free',
  tune: 2200,
  media: 'ok',
  film: 'ok',
  asked: 'no',
  lag: 0,
  away: false,
  fresh: false,
  little: false,
  big: false,
  details: 0,
  fetch: 60_000,
  pair: 0,
  load: 9000,
  lead: 'auto',
  busy: false,
  long: false,
  moved: false,
  gap: false,
};

/** Where Mila left everything on the living room's screen, for `moved`. */
export const formerPlace = (dur: number) => ({
  pos: Math.round(dur * 0.6),
  dur,
  updated: now() - 9000,
  where: 'Living room',
});

const PROFILES: Profile[] = [
  { id: 'p1', name: 'Sam', kind: 'adult', color: 'sport', hasPin: false },
  { id: 'p2', name: 'Mila', kind: 'adult', color: 'film', hasPin: false },
  { id: 'p3', name: 'Theo', kind: 'kid', color: 'kids', hasPin: false },
  { id: 'p4', name: 'Guest', kind: 'adult', color: 'news', hasPin: true },
];
const PREFS: Prefs = {
  theme: 'auto',
  density: 'auto',
  languages: ['en'],
  follow: 'read',
  subtitles: 'auto',
  subtitlesWhen: 'always',
  picture: 'best',
  sound: 'surround',
  subtitleSize: 100,
  subtitleBack: 'box',
  autoNext: true,
  skipBack: 10,
  skipAhead: 30,
  resumeLive: false,
  stillHours: 4,
  spoilers: false,
  clock24: false,
};

export interface Playing {
  session: Session;
  started: number;
  token: string;
  /** When the first bytes are here. */
  ready: number;
  loop: string;
  /** Converted for a screen that could not decode it. */
  safe: boolean;
  /** Where a stretch from the provider's archive begins; 0 for everything else. */
  from: number;
  /** The last sign of life. A page that is gone gives the line back 30 s later. */
  heard: number;
  timers: ReturnType<typeof setTimeout>[];
}

let nextId = 2;
export const id = (p: string) => `${p}${(nextId++).toString(36)}`;

export class Room {
  settings: Settings = { ...DEFAULTS };
  profile = PROFILES[0]!;
  prefs: Prefs = { ...PREFS };
  favorites: string[] = [];
  watchlist = new Set<string>();
  /** Programs saved for later, by channel@start. */
  programs = new Set<string>();
  seen = new Set<string>();
  hidden = new Set<string>();
  follows = new Set<string>();
  /** What this person said about films and shows, oldest first. */
  taste = new Map<string, 'more' | 'less'>();
  reminders = new Map<string, Reminder>();
  /** Channel to the variant an adult chose to try first. */
  first = new Map<string, string>();
  progress = new Map<string, Progress>();
  /** Presses that can be taken back, by the name they were answered with. */
  undos = new Map<string, () => void>();
  lists = new Map<string, { name: string; keys: string[] }>();
  history: HistoryItem[] = [];
  recordings: Recording[] = [];
  series: { id: number; rule: SeriesRule }[] = [];
  prompts: Prompt[] = [];
  playing: Playing | undefined;
  /** What the pretend others put on the line. */
  holder: Line | undefined;
  readonly streams = new Set<ServerResponse>();
  house: House;
  tokens: { id: string; name: string; scope: string; created: number; lastUsed?: number }[] = [
    { id: 't1', name: 'Home Assistant', scope: 'control', created: now() - 86_400 * 12, lastUsed: now() - 40 },
  ];
  screen: Screen = { id: 'here', name: 'This computer', kind: 'desktop', online: true, this: true };

  readonly name: string;

  constructor(name: string) {
    this.name = name;
    this.house = {
      languages: ['en'],
      countries: ['US', 'UK', 'CA'],
      numbers: '',
      recordDays: 0,
      market: 'Portland OR',
      zone: 'America/Los_Angeles',
      reelHours: 3,
      reelGb: 40,
      filmGb: 200,
      awayKbps: 5000,
      fetchWhen: 'free',
      fetchFrom: 2,
      fetchTo: 6,
      padStart: 1,
      details: true,
      padStop: 5,
      names: [{ addr: '192.0.2.31', name: 'Living room TV', seen: now() - 300 }],
      source: { url: 'http://panel.example:9900', username: 'house', hasAdmin: true, files: 'one' },
      disk: { reelBytes: 18.4e9, filmBytes: 61.2e9, keepBytes: 23.7e9, freeBytes: 412e9 },
    };
    this.reset();
  }

  /** Back to the start, keeping the settings. */
  reset(): void {
    this.stop();
    this.prefs = { ...PREFS };
    this.favorites = [];
    this.watchlist.clear();
    this.programs.clear();
    this.seen.clear();
    this.hidden.clear();
    this.follows.clear();
    this.taste.clear();
    this.reminders.clear();
    this.progress.clear();
    this.lists.clear();
    this.history = [];
    this.recordings = [];
    this.series = [];
    this.prompts = [];
    this.applyLine();
    if (this.settings.fresh) return;
    const r = new Rand('household');
    const t = now();
    const mine = inScope('mine', [], new Map());
    const named = (n: string) => mine.find((c) => c.model.name === n)!.model.key;
    this.favorites = [
      'Fieldhouse',
      'Meridian News',
      'Beacon',
      'Terra',
      'Matinee',
      'Pocket',
      'Grandstand',
      'Crest',
      'Skyline Weather',
      'Deep Field',
      'Noir',
      'Public One',
    ].map(named);
    this.lists.set('list:1', {
      name: 'Kitchen',
      keys: ['Meridian News', 'Skyline Weather', 'Larder', 'Groove'].map(named),
    });
    for (const f of r.some(allFilms.slice(0, 200), 14)) this.watchlist.add(f.title.key);
    for (const f of r.some(allFilms, 160)) this.seen.add(f.title.key);
    this.follows.add('t:nihl:ravens').add('t:abl:pilots');
    if (!this.settings.little) {
      const film = (name: string) => allFilms.find((x) => x.title.name === name)!.title.key;
      const show = (name: string) => allShows.find((x) => x.title.name === name)!.title.key;
      this.taste.set(show('Signal Hill'), 'more').set(film('The Salt Orchard'), 'more').set(film('Copper'), 'less');
    }

    const half: [string, number, number][] = [];
    const show = (name: string, s: number, e: number, part: number) => {
      const b = allShows.find((x) => x.title.name === name)!;
      const season = Math.min(s, b.episodes.length);
      for (let i = 1; i < e; i++) this.seen.add(`${b.title.key}/${season}/${i}`);
      half.push([`${b.title.key}/${season}/${e}`, (b.title.runtimeMin ?? 44) * 60, part]);
    };
    const film = (name: string, part: number) => {
      const b = allFilms.find((x) => x.title.name === name)!;
      half.push([b.title.key, (b.title.runtimeMin ?? 110) * 60, part]);
    };
    show('Cold Harbor', 2, 4, 0.61);
    film('Glass Weather', 0.34);
    show('Ninth Floor', 3, 7, 0.12);
    film('The Last Ferry', 0.72);
    show('Moss and Fern', 1, 3, 0.5);
    show('Signal Hill', 1, 2, 0.28);
    film('Marigold', 0.18);
    half.forEach(([k, dur, part], i) =>
      this.progress.set(k, {
        pos: Math.round(dur * part),
        dur,
        updated: t - 3600 * (2 + i * 17),
        where: ['Living room TV', 'Kitchen iPad', 'This computer'][i % 3],
      }),
    );

    const rec = (
      name: string,
      start: number,
      mins: number,
      state: string,
      on: string,
      more: Partial<Recording> = {},
    ): Recording => {
      const c = findChannel(named(on))!;
      const key = `r:${nextId}`;
      const rid = nextId++;
      return {
        id: rid,
        card: {
          key,
          kind: 'recording',
          title: name,
          sub: on,
          hue: c.model.hue,
          wide: `w-${name}`,
          ...(state === 'done' || state === 'partial' ? { play: { key } } : {}),
          ...(state === 'recording' ? { on: { title: name, start, stop: start + mins * 60 }, play: { key } } : {}),
        },
        channel: c.model.key,
        channelName: on,
        start,
        stop: start + mins * 60,
        state,
        ...(state === 'done' || state === 'partial' ? { bytes: mins * 60 * 780_000 } : {}),
        ...more,
      };
    };
    this.series = [
      { id: 1, rule: { channel: named('Beacon'), title: 'Quiz Night', at: '20:00', keep: 'last', keepN: 10 } },
      { id: 2, rule: { channel: named('Crest'), title: 'Bakers Dozen', must: true } },
      // On a break: nothing on the schedule, a week of repeats, and three episodes nobody has seen yet.
      {
        id: 3,
        rule: {
          channel: named('Beacon'),
          title: 'Late, with Desmond Quill',
          nights: [1],
          at: '23:00',
          names: ['Nora Whitlock'],
          either: true,
          keep: 'last',
          keepN: 5,
        },
      },
    ];
    const on3 = findChannel(this.series[2]!.rule.channel)!.model.name;
    const night = (days: number) => {
      const d = new Date(t * 1000);
      return Math.floor(new Date(d.getFullYear(), d.getMonth(), d.getDate() - days, 23).getTime() / 1000);
    };
    const quill = (days: number, sub: string, about: string, more: Partial<Recording>, card: Partial<Card> = {}) => {
      const r = rec('Late, with Desmond Quill', night(days), 45, 'done', on3, { series: 3, about, ...more });
      return { ...r, card: { ...r.card, sub, ...card } };
    };
    this.recordings = [
      rec('Quiz Night', t + 5400 - ((t + 5400) % 1800), 30, 'scheduled', 'Beacon', { series: 1 }),
      rec('Hockey Night: Ravens at Comets', t - 26 * 3600, 150, 'done', 'Fieldhouse'),
      rec('Deep Field: The Quiet Moons', t - 50 * 3600, 60, 'done', 'Terra'),
      rec('Quiz Night', t - 26.5 * 3600, 30, 'done', 'Beacon', { series: 1 }),
      rec('Bakers Dozen: Semi-final', t - 75 * 3600, 60, 'partial', 'Crest', {
        series: 2,
        note: 'The first 12 minutes are missing. The line was in use.',
      }),
      rec('The Interview', t - 98 * 3600, 60, 'missed', 'Meridian News', { note: 'Living room TV had the line.' }),
      rec('Harrow County General', t + 24 * 3600 - (t % 3600), 60, 'scheduled', 'Beacon', {
        clash: 'Overlaps Quiz Night at 8:00',
        plan: 'Only one of them can be recorded, and Quiz Night comes first.',
      }),
      quill(16, 'Ada Park', 'Nora Whitlock hosts. Ada Park has been living on a lightship and has thoughts about it.', {
        code: 'S5 E61',
      }),
      quill(
        9,
        'Theo Brandt',
        'Nora Whitlock hosts. Theo Brandt brings the machine he built from three broken pianos.',
        { code: 'S5 E65', goes: 'Deleted when the next one is here' },
        { progress: { pos: 1260, dur: 2700, updated: t - 86_400 } },
      ),
      quill(
        23,
        'Sol Ibarra',
        'Nora Whitlock hosts. Sol Ibarra explains the tides.',
        { code: 'S5 E57' },
        { seen: true },
      ),
      quill(
        2,
        'Inez Marlow',
        'Nora Whitlock hosts. The last one before the holidays, with Inez Marlow and a very small orchestra.',
        { code: 'S5 E69' },
      ),
    ];

    let at = t - 3 * 3600;
    const watched: Card[] = [
      ...half.map(([k]) => this.card(k)),
      ...this.favorites.slice(0, 6).map((k) => this.card(k)),
      ...r.some(allFilms.slice(0, 300), 26).map(titleCard),
      ...r.some(allShows.slice(0, 40), 12).map((s) => episodeCard(s, 1, r.int(1, s.episodes[0]!))),
    ].filter((c): c is Card => !!c);
    this.history = r.some(watched, watched.length).map((card, i) => {
      const item: HistoryItem = {
        id: 9000 - i,
        at,
        secs: r.int(4, 118) * 60,
        card: { ...card },
        where: r.pick(['Living room TV', 'Kitchen iPad', "Mila's phone", 'This computer']),
      };
      at -= r.int(1, 22) * 3600;
      return item;
    });
  }

  // ---- answers ----

  boot(): Boot {
    const s = this.settings.boot;
    const c = {
      channels: allChannels.length,
      events: allEvents().length,
      films: allFilms.length,
      shows: allShows.length,
    };
    return {
      name: 'Tallylamp',
      build: 'mock-1',
      state: s,
      ...(s === 'ready' ? { profile: this.profile, prefs: this.prefs, line: this.line() } : {}),
      ...(s === 'ready' || s === 'pick-profile' ? { profiles: PROFILES, screen: this.screen } : {}),
      features: { engine: 'dispatcharr', gpu: true, transcode: true, recording: true, catchup: true },
      catalog: { state: 'ready', updated: now() - 2600, guide: now() - 5200, ...c, rawRows: 9306 },
      away: false,
      now: now(),
      demo: true,
      api: 1,
      oldestApp: 1,
    };
  }
  profiles = () => PROFILES;

  /** A card with this person's marks on it. */
  mark(c: Card): Card {
    const p = this.progress.get(c.key);
    return {
      ...c,
      ...(c.kind === 'channel' && this.favorites.includes(c.key) ? { fav: true } : {}),
      ...(this.watchlist.has(c.key) ? { listed: true } : {}),
      ...(this.seen.has(c.key) ? { seen: true } : {}),
      ...(p ? { progress: p } : {}),
      ...(this.inHouse.has(c.key) ? { inHouse: true } : {}),
      ...this.#tasteOf(c),
    };
  }
  /** What they said about a film or a show, and what is spoken in it when that is not theirs. */
  #tasteOf(c: Card): Pick<Card, 'taste' | 'speech'> {
    if (c.kind !== 'film' && c.kind !== 'show' && c.kind !== 'episode') return {};
    const key = c.key.split('/')[0]!;
    const b = findTitle(key);
    const said = this.taste.get(key);
    const spoken = b && c.kind !== 'episode' ? speech(b, this.prefs.languages) : '';
    return { ...(said ? { taste: said } : {}), ...(spoken ? { speech: spoken } : {}) };
  }
  /** Films whose bytes are here. */
  inHouse = new Set(new Rand('house').some(allFilms.slice(0, 120), 9).map((b) => b.title.key));

  card(key: string): Card | undefined {
    if (key.startsWith('c:')) {
      const c = findChannel(key);
      return c && this.mark(channelCard(c));
    }
    if (key.startsWith('e:')) {
      const e = allEvents(this.settings.busy).find((x) => x.key === key);
      return e && eventCard(e);
    }
    if (key.startsWith('r:')) return this.recordings.find((r) => r.card.key === key)?.card;
    const [show, s, n] = key.split('/');
    const b = findTitle(show ?? '');
    if (!b) return undefined;
    return this.mark(s && n ? episodeCard(b, Number(s), Number(n)) : titleCard(b));
  }

  continuing(): Card[] {
    return [...this.progress]
      .filter(([, p]) => p.pos < p.dur * 0.95)
      .sort((a, b) => b[1].updated - a[1].updated)
      .map(([k]) => this.card(k))
      .filter((c): c is Card => !!c);
  }
  events(): EventCard[] {
    return allEvents(this.settings.busy).map((e) => ({
      ...e,
      follow: [e.home?.key, e.away?.key].some((k) => !!k && this.follows.has(k)),
      reminder: this.reminders.has(e.key),
    }));
  }
  channelCards = (scope: string, n: number) =>
    inScope(scope, this.favorites, new Map([...this.lists].map(([k, v]) => [k, v.keys])))
      .slice(0, n)
      .map((c) => this.mark(channelCard(c)));

  homeRows(): Row[] {
    const row = (rid: string, title: string, shape: string, cards: Card[], more?: string): Row => ({
      id: rid,
      title,
      shape,
      cards,
      ...(more ? { more } : {}),
    });
    const films = (f: (b: (typeof allFilms)[number]) => boolean, n = 24) =>
      allFilms
        .filter((b) => f(b) && onShelves(this, b))
        .slice(0, n)
        .map((b) => this.mark(titleCard(b)));
    const picks = this.settings.fresh || this.settings.little ? [] : pickRows(this);
    const tonight = this.events().filter(
      (e) => e.state === 'live' || (e.begins && e.begins < now() + 10 * 3600 && e.ends > now()),
    );
    tonight.sort(
      (a, b) =>
        Number(b.state === 'live') - Number(a.state === 'live') ||
        Number(!!b.follow) - Number(!!a.follow) ||
        a.begins - b.begins,
    );
    const tv = this.settings.fresh || this.settings.little ? [] : [onForYou(this)];
    const games = tonight.filter((e) => !tv[0]?.cards.some((c) => c.key === e.key));
    return [
      row(
        'favorites',
        'Channels you watch',
        'channel',
        this.favorites.length ? this.channelCards('fav', 14) : this.channelCards('mine', 10),
        '/guide/fav',
      ),
      row(
        'continue',
        'Continue watching',
        'wide',
        this.continuing().filter((c) => this.taste.get(c.key.split('/')[0]!) !== 'less'),
        '/library/continue',
      ),
      ...picks.slice(0, 1),
      ...tv,
      row('tonight', 'Games tonight', 'event', games.map(eventCard), '/events/today'),
      row(
        'in-house',
        'In the house',
        'poster',
        films((b) => this.inHouse.has(b.title.key)),
      ),
      row(
        'new-films',
        'New movies',
        'poster',
        films(() => true),
        '/movies/all?sort=new',
      ),
      row(
        'new-episodes',
        'New episodes of your shows',
        'wide',
        allShows
          .slice(0, 12)
          .map((b) => this.mark(episodeCard(b, b.episodes.length, b.episodes[b.episodes.length - 1]!))),
      ),
      row(
        'watchlist',
        'From your watchlist',
        'poster',
        [...this.watchlist].map((k) => this.card(k)!).filter(Boolean),
        '/library/watchlist',
      ),
      row(
        'genre-crime',
        'Crime',
        'poster',
        films((b) => !!b.title.genres?.includes('Crime')),
        '/movies/all?genre=crime',
      ),
      row(
        'genre-comedy',
        'Comedy',
        'poster',
        films((b) => b.title.genres?.[0] === 'Comedy'),
        '/movies/all?genre=comedy',
      ),
      ...picks.slice(1),
    ].filter((r) => r.cards.length);
  }

  /** One of each kind on request, so every lead can be looked at. */
  #someLead(kind: string): Lead | undefined {
    const b = (name: string) => allFilms.find((x) => x.title.name === name)!;
    const film = this.mark(titleCard(b('The Quiet Harbor')));
    const about = b('The Quiet Harbor').title.plot;
    const event = (live: boolean) => this.events().find((e) => (e.state === 'live') === live && e.begins && e.home)!;
    switch (kind) {
      case 'film':
        return { card: film, reason: 'New in the house', action: 'Play', plot: about };
      case 'poster':
        return { card: { ...film, wide: undefined }, reason: 'New in the house', action: 'Play', plot: about };
      case 'plain':
        return {
          card: { ...film, wide: undefined, poster: undefined, tone: undefined },
          reason: 'New in the house',
          action: 'Play',
          plot: about,
        };
      case 'channel': {
        const c = this.channelCards('fav', 1)[0] ?? this.channelCards('mine', 1)[0]!;
        return {
          card: c,
          reason: 'You usually watch this now',
          action: `Watch ${c.title}`,
          plot: 'The late game from Harrow, with the studio at the half and highlights from the other arenas.',
        };
      }
      case 'episode': {
        const s = allShows.find((x) => x.title.name === 'Ninth Floor')!;
        const e = episodeCard(s, 3, 8);
        return {
          card: { ...e, wide: s.title.backdropId },
          reason: 'Next episode',
          action: 'Play S3 E8',
          plot: s.title.plot,
        };
      }
      case 'event':
        return { card: eventCard(event(true)), reason: 'On now', action: 'Watch' };
      case 'soon': {
        const e = this.events().find((x) => x.state === 'soon' && x.home)!;
        return { card: eventCard(e), reason: 'Your team plays soon', action: 'Remind me' };
      }
      default:
        return undefined;
    }
  }

  lead(): Lead | undefined {
    if (this.settings.lead !== 'auto') return this.#someLead(this.settings.lead);
    const line = this.line();
    if (line.state === 'busy' && line.card && line.join && !line.mine)
      return {
        card: line.card,
        reason: line.where === 'Living room TV' ? 'On in the living room' : `On ${line.where ?? 'in the house'}`,
        action: 'Join',
        plot: line.card.kind === 'film' ? findTitle(line.card.key)?.title.plot : undefined,
      };
    const c = this.continuing()[0];
    if (c) {
      const b = findTitle(c.key.split('/')[0]!)!;
      const left = Math.round(((c.progress?.dur ?? 0) - (c.progress?.pos ?? 0)) / 60);
      return {
        card: { ...c, ...(b.title.backdropId ? { wide: b.title.backdropId } : {}) },
        reason: 'Continue',
        action: 'Resume',
        plot: b.title.plot,
        left: `${left} min left`,
      };
    }
    const f = this.channelCards('mine', 1)[0];
    return f && { card: f, reason: 'On now', action: 'Watch' };
  }

  library(): Library {
    return {
      continue: this.continuing(),
      watchlist: [...this.watchlist].map((k) => this.card(k)).filter((c): c is Card => !!c),
      programs: [...this.programs].flatMap((key) => {
        const [channel = '', at = '0'] = key.split('@');
        const card = this.card(channel);
        const start = Number(at);
        const state = start > now() ? 'coming' : 'archive';
        const play = state === 'archive' ? { key: channel, start, stop: start + 1800 } : undefined;
        return card
          ? [
              {
                key,
                channel,
                start,
                stop: start + 1800,
                state,
                card: { ...card, kind: 'program', starts: start, ...(play ? { play } : {}) },
              },
            ]
          : [];
      }),
      favorites: this.favorites.map((k) => this.card(k)).filter((c): c is Card => !!c),
      shows: this.continuing()
        .filter((c) => c.kind === 'episode')
        .map((c) => this.nextUp(c))
        .filter((c): c is Card => !!c),
      lists: this.listScopes(),
      teams: [...this.follows].map((k) => {
        const e = this.events().find((x) => (x.home?.key === k || x.away?.key === k) && x.ends > now());
        const name =
          e?.home?.key === k
            ? e.home.name
            : e?.away?.key === k
              ? e.away.name
              : (k.split(':').pop() ?? k).replace(/(^|-)(\w)/g, (_m, _d, c: string) => ` ${c.toUpperCase()}`).trim();
        return { key: k, name, ...(e ? { next: eventCard(e) } : {}) };
      }),
      recordings: this.recordings,
      inHouse: [...this.inHouse].map((k) => this.card(k)).filter((c): c is Card => !!c),
    };
  }
  /** A show in progress says which episode comes next, and plays it. */
  nextUp(episode: Card): Card | undefined {
    const [key, s, n] = episode.key.split('/');
    const show = findTitle(key!);
    if (!show) return undefined;
    const next = episodeCard(show, Number(s), Number(n));
    return {
      ...this.mark(titleCard(show)),
      sub: `S${s} E${n}${next.sub ? `, ${next.sub}` : ''}`,
      play: { key: episode.key },
      ...(episode.progress ? { progress: episode.progress } : {}),
    };
  }
  listScopes = (): Scope[] =>
    [...this.lists].map(([k, v]) => ({
      id: k,
      name: v.name,
      kind: 'personal',
      count: v.keys.length,
      keys: [...v.keys],
    }));
  seriesRules = (): Series[] => this.series.map((s) => view(s, this.recordings));
  scopes = () => scopes(this.favorites.length, this.listScopes(), this.prefs.languages);

  // ---- the line ----

  screens(): Screen[] {
    const h = this.holder;
    return [
      { ...this.screen, ...(this.playing ? { playing: this.playing.session.card } : {}) },
      {
        id: 'kitchen',
        name: 'Kitchen iPad',
        kind: 'tablet',
        online: true,
        lastSeen: now() - 20,
        ...(h && (this.settings.line === 'kitchen' || this.settings.line === 'film') ? { playing: h.card! } : {}),
      },
      { id: 'phone', name: "Mila's phone", kind: 'phone', online: false, lastSeen: now() - 7400 },
      { id: 'bedroom', name: 'Bedroom TV', kind: 'tv', online: false, lastSeen: now() - 90_000 },
    ];
  }
  line(): Line {
    const next = this.recordings
      .filter((r) => r.state === 'scheduled' && r.start > now())
      .sort((a, b) => a.start - b.start)[0];
    const more = next ? { next } : {};
    if (this.settings.line === 'unknown')
      return { state: 'unknown', say: "Can't see other apps on the line.", ...more };
    if (this.playing && !this.playing.session.joined && !(this.playing.session.kind === 'recording')) {
      const s = this.playing.session;
      return {
        state: 'busy',
        use: s.live ? 'live' : 'film',
        card: s.card,
        where: this.screen.name,
        viewers: [this.viewer()],
        since: this.playing.started,
        join: { key: s.key },
        mine: true,
        canStop: true,
        say: `You are watching ${s.card.title} here.`,
        ...more,
      };
    }
    return this.holder
      ? { ...this.holder, ...more }
      : { state: 'free', say: 'Nothing is on. The line is free.', ...more };
  }
  viewer = (): Viewer => ({
    profile: this.profile.id,
    name: this.profile.name,
    screen: this.screen.id,
    where: this.screen.name,
    adult: this.profile.kind === 'adult',
  });

  applyLine(): void {
    const t = now();
    const mine = inScope('mine', [], new Map());
    const card = (name: string) => channelCard(mine.find((c) => c.model.name === name)!);
    const base = { state: 'busy', since: t - 41 * 60, canStop: true };
    const mila: Viewer = { profile: 'p2', name: 'Mila', screen: 'kitchen', where: 'Kitchen iPad', adult: true };
    switch (this.settings.line) {
      case 'tv': {
        const c = card('Fieldhouse');
        this.holder = {
          ...base,
          use: 'external',
          card: c,
          where: 'Living room TV',
          viewers: [{ profile: '', name: '', screen: '', where: 'Living room TV', adult: true, external: true }],
          join: { key: c.key },
          say: `Living room TV is watching ${c.title}`,
        };
        break;
      }
      case 'cartoon': {
        const show = allShows.find((b) => b.title.genres?.includes('Kids') && b.title.posterId)!;
        const e = episodeCard(show, 1, 1);
        this.holder = {
          ...base,
          use: 'external',
          since: t - 12 * 60,
          card: { ...e, sub: `S1 E1${e.sub ? `, ${e.sub}` : ''}` },
          where: 'Living room TV',
          viewers: [{ profile: '', name: '', screen: '', where: 'Living room TV', adult: true, external: true }],
          say: `Living room TV: ${e.title} S1 E1`,
        };
        break;
      }
      case 'kitchen': {
        const c = card('Crest');
        this.holder = {
          ...base,
          use: 'live',
          card: c,
          where: 'Kitchen iPad',
          viewers: [mila],
          join: { key: c.key },
          say: `Mila is watching ${c.on?.title ?? c.title} on Kitchen iPad`,
        };
        break;
      }
      case 'film': {
        const f = titleCard(allFilms.find((b) => b.title.name === 'Orbit of Nobody')!);
        this.holder = {
          ...base,
          use: 'film',
          card: f,
          where: 'Kitchen iPad',
          viewers: [mila],
          since: t - 95,
          until: t + 190,
          join: { key: f.key },
          fetch: { card: f, part: 0.34, eta: t + 190 },
          say: `${f.title} is coming in for Mila`,
        };
        break;
      }
      case 'recording': {
        const c = card('Beacon');
        this.recordings = this.recordings.filter((r) => r.id !== 1);
        this.recordings.unshift({
          id: 1,
          card: {
            key: 'r:1',
            kind: 'recording',
            title: 'Quiz Night',
            sub: 'Beacon',
            hue: c.hue,
            wide: 'w-Quiz Night',
            on: { title: 'Quiz Night', start: t - 1080, stop: t + 720 },
            play: { key: 'r:1' },
          },
          channel: c.key,
          channelName: 'Beacon',
          start: t - 1080,
          stop: t + 720,
          state: 'recording',
          since: t - 1080,
          bytes: 1080 * 780_000,
        });
        this.holder = {
          ...base,
          use: 'recording',
          card: { ...c, on: { title: 'Quiz Night', start: t - 1080, stop: t + 720 } },
          since: t - 1080,
          until: t + 720,
          join: { key: c.key },
          say: 'Recording Quiz Night on Beacon',
        };
        break;
      }
      default:
        this.holder = undefined;
    }
  }

  /** What stands in the way of playing something, in the words of docs/LINE.md. */
  conflict(target: Target, card: Card): Conflict | undefined {
    const c = this.sheet(target, card);
    return c && { id: id('c'), ...c };
  }
  private sheet(target: Target, card: Card): Omit<Conflict, 'id'> | undefined {
    if (this.settings.media === 'others' && /^[ms]:/.test(target.key) && !target.source) {
      const copy = (n: number, label: string, source: string) => ({
        id: `copy-${n}`,
        label,
        target: { key: target.key, source },
      });
      return {
        title: `${card.title} isn't coming through in English right now.`,
        body: 'Three more copies, in French and Bulgarian.',
        holder: this.line(),
        options: [
          { id: 'again', label: 'Try again', primary: true },
          copy(1, 'Play it in French', 'movie:900001'),
          copy(2, 'Play it in Bulgarian', 'movie:900002'),
        ],
        free: [],
      };
    }
    const h = this.holder;
    if (!h?.card || h.card.key === target.key || this.inHouse.has(target.key) || target.key.startsWith('r:'))
      return undefined;
    const to = card.title;
    const on = h.card.title;
    const free = [...this.inHouse].slice(0, 8).map((k) => this.card(k)!);
    const join = { id: 'join', label: `Watch ${on} too`, primary: true, target: { key: h.card.key } };
    if (this.settings.line === 'tv')
      return {
        title: h.say,
        body: 'Only one thing can come in at a time.',
        holder: h,
        free,
        options: [
          join,
          { id: 'switch', label: `Switch to ${to}`, note: 'Stops the living room TV', stops: true },
          { id: 'notify', label: "Tell me when it's free" },
        ],
      };
    if (this.settings.line === 'cartoon')
      return {
        title: `${on} S1 E1 is on the living room TV`,
        body: 'A little one may be watching. Only one thing can come in at a time.',
        holder: h,
        free,
        options: [
          { id: 'switch', label: `Switch to ${to}`, note: "Stops the kids' show on the living room TV", stops: true },
          { id: 'notify', label: "Tell me when it's free", primary: true },
        ],
      };
    if (this.settings.line === 'kitchen')
      return {
        title: h.say,
        body: '',
        holder: h,
        free,
        options: [
          { ...join, label: 'Watch it too' },
          { id: 'ask', label: 'Ask to switch' },
          { id: 'switch', label: 'Switch now', note: 'Stops Kitchen iPad; their place is kept', stops: true },
        ],
      };
    if (this.settings.line === 'film')
      return {
        title: `${on} is still coming in for Mila, about 3 minutes left`,
        body: '',
        holder: h,
        free,
        options: [
          { id: 'after', label: "Start when it's in", primary: true },
          { id: 'start-now', label: 'Start now', note: "Mila's movie may pause", stops: true },
        ],
      };
    return {
      title: `${h.say} until ${new Date((h.until ?? 0) * 1000).toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' })}`,
      body: '',
      holder: h,
      free,
      options: [
        {
          id: 'from-start',
          label: 'Watch from beginning',
          primary: true,
          target: { key: h.card.key, start: h.since },
        },
        { id: 'live', label: 'Watch it live', target: { key: h.card.key } },
        { id: 'stop-recording', label: 'Stop recording', stops: true },
        { id: 'notify', label: "Tell me when it's done" },
      ],
    };
  }

  /** Called for every request: ends a session nobody has spoken for. */
  tidy(): void {
    if (!this.playing || nowMs() - this.playing.heard < 30_000) return;
    this.stop();
    this.tellLine();
  }

  stop(): void {
    this.playing?.timers.forEach(clearTimeout);
    this.playing = undefined;
  }

  // ---- events ----

  send(event: string, data: unknown): void {
    for (const res of this.streams) res.write(`event: ${event}\ndata: ${JSON.stringify(data)}\n\n`);
  }
  tellLine(): void {
    this.send('line', this.line());
    this.send('screens', this.screens());
  }
  /** The questions of docs/LINE.md, one of each. */
  prompt(kind = 'ask'): Prompt {
    const on = this.playing?.session.card.title ?? 'Fieldhouse';
    const all: Record<string, Omit<Prompt, 'id' | 'deadline'> & { secs: number }> = {
      ask: {
        title: 'Mila wants to watch Crest',
        options: [
          { id: 'let', label: 'Let them' },
          { id: 'keep', label: 'Keep watching' },
        ],
        default: 'keep',
        secs: 20,
      },
      still: {
        title: `Still there? ${on} stops in 1 minute.`,
        options: [{ id: 'keep', label: 'Keep it' }],
        default: 'stop',
        secs: 60,
      },
      due: {
        title: `Quiz Night records at 7:00 on Beacon. You're watching ${on}.`,
        options: [
          { id: 'switch', label: 'Switch to Beacon at 7:00' },
          { id: 'skip', label: 'Skip the recording' },
        ],
        default: 'skip',
        secs: 90,
      },
      app: {
        title: 'Quiz Night records at 7:00 but Living room TV has the line.',
        options: [
          { id: 'record', label: 'Record it', note: 'Stops the TV' },
          { id: 'skip', label: 'Skip' },
        ],
        default: 'skip',
        secs: 90,
      },
      rest: {
        title: `The rest of ${on} is waiting for Crest to finish.`,
        options: [
          { id: 'ask', label: 'Ask to switch' },
          { id: 'remind', label: 'Remind me' },
        ],
        default: 'remind',
        secs: 60,
      },
      next: {
        title: 'Orbit of Nobody is in the house. The Last Ferry starts in 20 seconds.',
        options: [
          {
            id: 'play',
            label: 'Watch The Last Ferry',
            play: { key: allFilms.find((b) => b.title.name === 'The Last Ferry')!.title.key },
          },
          { id: 'no', label: 'Not now' },
        ],
        default: 'play',
        secs: 20,
      },
    };
    const { secs, ...q } = all[kind] ?? all.ask!;
    const p: Prompt = { id: id('q'), ...q, deadline: now() + secs };
    this.prompts = [p];
    this.send('prompt', p);
    return p;
  }
  scheduleOf = (c: Chan, from: number, to: number) => schedule(c, from, to);
}

const rooms = new Map<string, Room>();
export function room(name: string): Room {
  let r = rooms.get(name);
  if (!r) rooms.set(name, (r = new Room(name)));
  return r;
}
