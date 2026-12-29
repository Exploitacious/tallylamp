import type { IncomingMessage, ServerResponse } from 'node:http';
import type {
  Card,
  GuideWindow,
  PlayRequest,
  ProgramDetail,
  Recording,
  RecordRequest,
  SeriesRule,
  ReminderRequest,
  WatchlistRemove,
  ResultGroup,
  Results,
  Services,
  Session,
  Subtitles,
  Trakt,
} from '../src/lib/api/types';
import type { FilmStatus } from '../src/lib/api/model';
import { logo, poster, wide } from './art.ts';
import {
  allChannels,
  allEvents,
  allFilms,
  allShows,
  channelCard,
  eventCard,
  findChannel,
  findTitle,
  inScope,
  logoOf,
  schedule,
  titleCard,
  titlePage,
} from './catalog.ts';
import { midnight, now, nowMs } from './clock.ts';
import { file, filmPlaylist, livePlaylist, LOOPS, pastPlaylist, piece, subtitles } from './media.ts';
import { hash, slug } from './rand.ts';
import { PEOPLE } from './people.ts';
import { DEFAULTS, formerPlace, id, room, type Playing, type Room, type Settings } from './state.ts';
import { editRoutes, houseScopes, laid, laidDetail, refuseShut } from './edits';
import { factsOf, guideOf, GUIDES } from './guides';
import { follows } from './languages.ts';
import { TASTE, tasteOf } from './taste.ts';
import { choose, find as findShows, tryRule } from './series.ts';
import { TITLES } from './titles.ts';

/** Every route of docs/API.md, answered from memory. Types come from the contract, so a drift is a type error here. */
export class Refuse extends Error {
  readonly status: number;
  readonly code: string;
  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}
export const notHere = (what: string) => new Refuse(404, 'not_found', `${what} isn't here anymore.`);

export interface Call {
  room: Room;
  method: string;
  path: string;
  q: URLSearchParams;
  body: Record<string, unknown>;
  req: IncomingMessage;
  res: ServerResponse;
}
export const NO_CONTENT = Symbol('204');
export const ACCEPTED = Symbol('202');
const TAKEN = Symbol('answered');

const json = (res: ServerResponse, status: number, body: unknown) => {
  const raw = JSON.stringify(body);
  res.writeHead(status, {
    'Content-Type': 'application/json',
    'Content-Length': Buffer.byteLength(raw),
    'Cache-Control': 'no-store',
  });
  res.end(raw);
};
const num = (v: string | null, or: number) => (v === null || v === '' || Number.isNaN(Number(v)) ? or : Number(v));

async function read(req: IncomingMessage): Promise<Record<string, unknown>> {
  let raw = '';
  for await (const chunk of req) raw += String(chunk);
  if (!raw) return {};
  try {
    return JSON.parse(raw) as Record<string, unknown>;
  } catch {
    throw new Refuse(400, 'bad_json', 'That request made no sense.');
  }
}

// ---- playing ----

async function play(c: Call): Promise<unknown> {
  const r = c.room;
  const req = c.body as unknown as PlayRequest;
  const target = req.target;
  const card = r.card(target.key);
  if (!card) throw notHere('That');
  let choice = req.choice;
  if (!choice || choice === 'notify' || choice === 'ask' || choice === 'after') {
    const conflict = r.conflict(target, card);
    if (conflict) {
      if (choice === 'ask') {
        // The request stays open until she has said something.
        await new Promise((done) => setTimeout(done, 5000));
        if (c.res.destroyed) return TAKEN;
        if (r.settings.asked === 'yes') choice = 'switch';
        else {
          const { options, ...rest } = conflict;
          json(c.res, 409, {
            ...rest,
            title: 'Mila is still watching.',
            options: options.filter((o) => o.id !== 'ask'),
          });
          return TAKEN;
        }
      } else if (choice) {
        const what = conflict.holder.where ?? conflict.holder.card?.title ?? 'it';
        json(c.res, 409, {
          ...conflict,
          title:
            choice === 'after'
              ? `${card.title} starts when ${conflict.holder.card?.title} is in, about 3 minutes.`
              : `We'll tell you when ${what} is done.`,
          body: '',
          options: [],
        });
        return TAKEN;
      } else {
        json(c.res, 409, conflict);
        return TAKEN;
      }
    }
  }
  const joined = r.inHouse.has(target.key) || target.key.startsWith('r:') || r.holder?.card?.key === target.key;
  if (choice === 'switch' || choice === 'start-now' || choice === 'stop-recording') {
    r.settings.line = 'free';
    r.applyLine();
  }
  r.stop();
  const token = id('m') + hash(String(nowMs())).toString(36);
  const sid = id('s');
  const chan =
    findChannel(target.key) ??
    (target.key.startsWith('e:')
      ? findChannel(allEvents(r.settings.busy).find((e) => e.key === target.key)?.feeds[0]?.channel ?? '')
      : undefined);
  const live = !!chan;
  const t = now();
  const loop = LOOPS[hash(target.key) % LOOPS.length]!;
  const wait = joined ? 60 : r.settings.media === 'slow' || r.settings.media === 'fail' ? 60_000 : r.settings.tune;
  const [show, s, n] = target.key.split('/');
  const built = findTitle(show!);
  const lineup = live ? inScope(r.favorites.includes(target.key) ? 'fav' : 'mine', r.favorites, new Map()) : [];
  const at = lineup.findIndex((x) => x.model.key === target.key);
  const near = (by: number): Card | undefined => {
    if (live)
      return lineup.length > 1 && at >= 0
        ? r.mark(channelCard(lineup[(at + by + lineup.length) % lineup.length]!))
        : undefined;
    if (!built || !s || !n) return undefined;
    const e = Number(n) + by;
    const count = built.episodes[Number(s) - 1] ?? 0;
    if (e >= 1 && e <= count) return r.card(`${show}/${s}/${e}`);
    if (by > 0 && built.episodes[Number(s)]) return r.card(`${show}/${Number(s) + 1}/1`);
    return undefined;
  };
  const mode = !live && hash(target.key) % 5 === 0 && !card.progress ? 'file' : 'hls';
  const seconds = mode === 'file' ? 24 : (card.progress?.dur ?? (built?.title.runtimeMin ?? 60) * 60);
  const resume = target.at ?? (card.progress && card.progress.pos < seconds * 0.95 ? card.progress.pos : 0);
  const start = target.start;
  // Further back than the reel: the provider's own recording of that program, which has an end.
  const past = live && !!start && start < t - 1700 && !!chan.model.catchup;
  if (live && start && start < t - 1760 && !past) throw new Refuse(404, 'part_gone', "That part isn't here any more.");
  const then = past ? (schedule(chan, start, start + 1)[0] ?? { s: start, e: start + 3600 }) : undefined;
  const pastEnd = then ? Math.min(target.stop ?? then.e, t) : 0;
  const source =
    target.source ?? chan?.model.variants[0]?.source ?? (built ? titlePage(built).copies[0]?.source : undefined);
  const session: Session = {
    id: sid,
    key: target.key,
    kind: live ? (target.key.startsWith('e:') ? 'event' : past ? 'catchup' : 'channel') : card.kind,
    mode,
    url: `m/${token}/${mode === 'file' ? 'file' : 'index.m3u8'}`,
    card,
    start: past ? pastEnd - start : live ? (start ? Math.max(0, t - start) : 0) : resume,
    ...(live ? {} : { duration: seconds }),
    ...(live
      ? {
          live: {
            windowStart: past ? start : t - 1700,
            edge: past ? pastEnd : t,
            programs: schedule(chan, t - 4 * 3600, t + 4 * 3600),
            ...(chan.model.catchup ? { catchup: chan.model.catchup } : {}),
          },
        }
      : {}),
    audio: [{ id: 1, kind: 'audio', codec: 'aac', lang: 'en', default: true }],
    text: live
      ? []
      : [
          { id: 1, kind: 'text', codec: 'webvtt', lang: 'en', url: `m/${token}/text/1.vtt` },
          { id: 2, kind: 'text', codec: 'webvtt', lang: 'fr', url: `m/${token}/text/2.vtt` },
        ],
    quality: { width: 640, height: 360, fps: 24, kbps: 130, video: 'h264', audio: 'aac', channels: 2, measured: true },
    path: mode === 'file' ? 'as is' : live ? 'as is' : 'repackaged',
    ...(chan
      ? {
          variants: chan.model.variants.map((v, i) => ({
            source: v.source,
            label: v.label,
            rawName: v.rawName,
            spec: i === 0 ? '1080p60' : undefined,
            best: i === 0,
          })),
        }
      : built
        ? { variants: titlePage(built).copies }
        : {}),
    prev: near(-1),
    next: near(r.settings.gap && n ? 2 : 1),
    ...(r.settings.gap && n && !live
      ? { nextNote: `Episode ${Number(n) + 1} is not in the library. Episode ${Number(n) + 2} is next.` }
      : {}),
    ...(r.settings.moved && !live ? { before: formerPlace(seconds) } : {}),
    with: r.holder?.card?.key === target.key ? (r.holder.viewers ?? []) : [],
    ...(joined ? { joined: true } : {}),
    ...(live ? {} : { credits: seconds > 300 ? seconds - 60 : seconds * 0.875 }),
    actions: chan
      ? [{ id: 'record', label: 'Record' }, ...(chan.model.catchup ? [{ id: 'start-over', label: 'Start over' }] : [])]
      : [],
    ...(source ? { source } : {}),
    ...(!live && seconds > 300 && target.key.startsWith('s:')
      ? {
          chapters: [
            { start: 0, name: 'Previously' },
            { start: 38, name: 'Intro' },
            { start: 96, name: 'Chapter 1' },
            { start: seconds * 0.31, name: 'Chapter 2' },
            { start: seconds * 0.66, name: 'Chapter 3' },
            { start: seconds - 60, name: 'End credits' },
          ],
        }
      : {}),
  };
  if (req.safe) session.path = 'converted (GPU)';
  const stage = (name: string, ms: number, say: string) =>
    setTimeout(() => r.send('stage', { session: sid, stage: name, ms, say, usual: 1800 }), ms);
  const slowly = () => [
    stage('opening', 4000, 'The provider is slower than usual'),
    stage('opening', 9000, 'Trying the backup feed'),
    stage('opening', 12_000, 'Still nothing from the provider. A few seconds more'),
  ];
  const fail = r.settings.media === 'fail';
  r.playing = {
    session,
    started: t,
    token,
    loop,
    heard: nowMs() + wait,
    ready: nowMs() + wait,
    safe: !!req.safe,
    from: past ? start : 0,
    timers: joined
      ? []
      : [
          stage('opening', 90, 'Waiting for the provider'),
          ...(fail
            ? [
                setTimeout(
                  () =>
                    r.send('stage', {
                      session: sid,
                      stage: 'failed',
                      ms: 6000,
                      say: "The provider isn't answering.",
                      trouble: {
                        id: id('c'),
                        title: "The provider isn't answering.",
                        body: '',
                        holder: r.line(),
                        options: [{ id: 'again', label: 'Try again', primary: true }],
                        free: [...r.inHouse].slice(0, 8).map((k) => r.card(k)!),
                      },
                    }),
                  6000,
                ),
              ]
            : r.settings.media === 'slow'
              ? slowly()
              : [stage('bytes', wait, 'First bytes')]),
        ],
  };
  if (!live) r.progress.set(target.key, { pos: resume, dur: seconds, updated: t, where: r.screen.name });
  setTimeout(() => r.tellLine(), 20);
  return session;
}

async function media(c: Call, token: string, name: string): Promise<unknown> {
  const p = c.room.playing;
  if (!p || p.token !== token) throw new Refuse(410, 'gone', 'This is no longer playing.');
  const { media: mode, film } = c.room.settings;
  if (mode === 'cut') {
    c.req.socket.destroy();
    return TAKEN;
  }
  if (film !== 'ok' && !p.session.live && /[?&]n=(\d+)/.exec(c.req.url ?? '')) {
    // What is here ends 40 s after where it was started.
    const n = Number(/[?&]n=(\d+)/.exec(c.req.url ?? '')![1]);
    if (n * 2 > p.session.start + 40) {
      await new Promise((done) => setTimeout(done, 1500));
      c.res.writeHead(503, { 'Retry-After': '4', 'X-Waiting-For': film }).end();
      return TAKEN;
    }
  }
  if ((mode === 'unplayable' || (mode === 'broken' && !p.safe)) && name.endsWith('.ts')) {
    c.res.writeHead(200, { 'Content-Type': 'video/mp2t' }).end('this is not a picture');
    return TAKEN;
  }
  if (name === 'index.m3u8' || name === 'file') {
    // The first answer waits until there is something to play.
    const wait = p.ready - nowMs();
    if (wait > 0) await new Promise((done) => setTimeout(done, wait));
    if (c.room.playing !== p) throw new Refuse(410, 'gone', 'This is no longer playing.');
  }
  if (name === 'index.m3u8') {
    const body = p.from
      ? pastPlaylist(p.loop, p.from, p.session.live!.edge)
      : p.session.live
        ? livePlaylist(p.loop, p.session.live.windowStart)
        : filmPlaylist(p.loop, p.session.duration ?? 5400);
    c.res.writeHead(200, { 'Content-Type': 'application/vnd.apple.mpegurl', 'Cache-Control': 'no-store' }).end(body);
    return TAKEN;
  }
  if (name === 'file') {
    file(c.req, c.res);
    return TAKEN;
  }
  if (name.startsWith('text/')) {
    c.res
      .writeHead(200, { 'Content-Type': 'text/vtt; charset=utf-8' })
      .end(subtitles(name === 'text/2.vtt' ? 'fr' : 'en'));
    return TAKEN;
  }
  if (piece(name, c.res)) return TAKEN;
  throw notHere('That piece');
}

// ---- lists ----

/** Letters in order, close together, near the start: enough to feel like search. */
function score(name: string, q: string): number {
  const a = name.toLowerCase();
  if (a === q) return 100;
  if (a.startsWith(q)) return 80 - a.length / 10;
  const word = a.split(/[^a-z0-9+]+/).findIndex((w) => w.startsWith(q));
  if (word >= 0) return 60 - word;
  if (a.includes(q)) return 40;
  const parts = q.split(' ').filter(Boolean);
  if (parts.length > 1 && parts.every((p) => a.split(/[^a-z0-9+]+/).some((w) => w.startsWith(p)))) return 50;
  if (q.length >= 4) {
    // one letter wrong
    for (let i = 0; i < q.length; i++)
      if (a.split(' ').some((w) => w.startsWith(q.slice(0, i)) && w.slice(i + 1).startsWith(q.slice(i + 1)))) return 20;
  }
  return 0;
}
/** Letters to change to make one word of the other. */
function apart(a: string, b: string): number {
  let row = Array.from({ length: b.length + 1 }, (_, i) => i);
  for (let i = 1; i <= a.length; i++) {
    const next = [i];
    for (let j = 1; j <= b.length; j++)
      next[j] = Math.min(next[j - 1]! + 1, row[j]! + 1, row[j - 1]! + (a[i - 1] === b[j - 1] ? 0 : 1));
    row = next;
  }
  return row[b.length]!;
}
let dictionary: Set<string> | undefined;
/** The same question with each word nobody uses replaced by the nearest one somebody does. */
function corrected(q: string): string | undefined {
  dictionary ??= new Set(
    [
      ...allChannels.map((x) => x.model.name),
      ...allFilms.map((b) => b.title.name),
      ...allShows.map((b) => b.title.name),
    ]
      .flatMap((n) => n.toLowerCase().split(/[^a-z0-9]+/))
      .filter((w) => w.length > 2),
  );
  const words = [...dictionary];
  const out = q.split(/\s+/).map((w) => {
    if (w.length < 4 || words.some((x) => x.startsWith(w))) return w;
    const near = words.map((x) => ({ x, d: apart(w, x) })).sort((a, b) => a.d - b.d)[0]!;
    return near.d <= (w.length > 6 ? 2 : 1) ? near.x : w;
  });
  const fixed = out.join(' ');
  return fixed === q ? undefined : fixed;
}
function search(c: Call): Results {
  const t0 = process.hrtime.bigint();
  const asked = (c.q.get('q') ?? '').trim().toLowerCase();
  const all = c.q.get('all') === '1';
  let found = find(c, asked, all);
  let fixed: string | undefined;
  if (!found.groups.length && (fixed = corrected(asked))) found = find(c, fixed, all);
  return {
    query: c.q.get('q') ?? '',
    ...found,
    ...(fixed && found.groups.length ? { fixed } : {}),
    tookUs: Number((process.hrtime.bigint() - t0) / 1000n),
  };
}
function find(c: Call, q: string, all: boolean): Pick<Results, 'groups' | 'top' | 'hidden'> {
  let hidden = 0;
  const rank = <T>(list: readonly T[], name: (v: T) => string, held: (v: T) => boolean = () => false) => {
    const hits = list
      .map((v) => ({ v, s: score(name(v), q) }))
      .filter((x) => x.s > 0)
      .sort((a, b) => b.s - a.s);
    if (all) return hits;
    const shown = hits.filter((x) => !held(x.v));
    hidden += hits.length - shown.length;
    return shown;
  };
  const groups: (ResultGroup & { s: number })[] = [];
  const add = (gid: string, title: string, s: number, cards: Card[], total = cards.length) =>
    cards.length && groups.push({ id: gid, title, cards, total, s });
  const chans = rank(
    allChannels,
    (x) => x.model.name,
    (x) => x.model.type === 'slot' || c.room.hidden.has(x.model.key),
  );
  const number = /^\d{1,4}$/.test(q) ? allChannels.find((x) => String(x.guide.number) === q) : undefined;
  if (number) chans.unshift({ v: number, s: 115 });
  add(
    'channels',
    'Channels',
    chans[0]?.s ?? 0,
    chans.slice(0, 8).map((x) => c.room.mark(channelCard(x.v))),
    chans.length,
  );
  const t = now();
  const airing: Card[] = [];
  const later: Card[] = [];
  let best = 0;
  for (const ch of inScope('mine', [], new Map()))
    for (const p of schedule(ch, t, t + 30 * 3600)) {
      const s = score(p.t, q);
      if (!s) continue;
      best = Math.max(best, s);
      const card: Card = {
        key: ch.model.key,
        kind: 'program',
        title: p.t,
        sub: ch.model.name,
        starts: p.s,
        hue: p.h ?? ch.model.hue,
        ...(ch.guide.logo ? { logo: ch.guide.logo, plate: ch.guide.plate } : {}),
      };
      if (p.s <= t) airing.push({ ...card, on: { title: p.t, start: p.s, stop: p.e }, play: { key: ch.model.key } });
      else later.push(card);
    }
  add('on-now', 'On now', best - 2, airing.slice(0, 8), airing.length);
  const events = rank(c.room.events(), (e) => e.title);
  add(
    'events',
    'Events',
    (events[0]?.s ?? 0) - 1,
    events.slice(0, 6).map((x) => eventCard(x.v)),
    events.length,
  );
  later.sort((a, b) => (a.starts ?? 0) - (b.starts ?? 0));
  add('upcoming', 'Coming up', best - 20, later.slice(0, 8), later.length);
  const foreign = (b: (typeof allFilms)[number]) => !follows(b, c.room.prefs.follow, c.room.prefs.languages);
  const f = rank(allFilms, (b) => b.title.name, foreign);
  add(
    'films',
    'Movies',
    f[0]?.s ?? 0,
    f.slice(0, 12).map((x) => c.room.mark(titleCard(x.v))),
    f.length,
  );
  const s = rank(allShows, (b) => b.title.name, foreign);
  add(
    'shows',
    'Shows',
    (s[0]?.s ?? 0) + 1,
    s.slice(0, 12).map((x) => c.room.mark(titleCard(x.v))),
    s.length,
  );
  const cast = [...allFilms, ...allShows].filter((b) => !foreign(b) && b.title.cast?.some((n) => score(n, q) >= 50));
  add(
    'people',
    'With them in it',
    30,
    cast.slice(0, 12).map((b) => c.room.mark(titleCard(b))),
    cast.length,
  );
  groups.sort((a, b) => b.s - a.s);
  const top = groups[0]?.cards[0];
  return { groups: groups.map(({ s: _s, ...g }) => g), ...(top ? { top } : {}), ...(hidden ? { hidden } : {}) };
}

function guide(c: Call): GuideWindow {
  const scope = c.q.get('scope') ?? 'mine';
  const words = (c.q.get('q') ?? '').toLowerCase();
  const lists = new Map([...c.room.lists].map(([k, v]) => [k, v.keys]));
  const list = inScope(scope, c.room.favorites, lists, c.room.prefs.languages).filter(
    (x) => !c.room.hidden.has(x.model.key) && (!words || x.model.name.toLowerCase().includes(words)),
  );
  const from = num(c.q.get('from'), Math.floor(now() / 1800) * 1800);
  const to = from + num(c.q.get('hours'), 4) * 3600;
  const offset = num(c.q.get('offset'), 0);
  const cut = list.slice(offset, offset + Math.min(100, num(c.q.get('limit'), 30)));
  return {
    scope,
    from,
    to,
    offset,
    total: list.length,
    version: 1,
    first: midnight(now()) - 3 * 86_400,
    last: midnight(now()) + 4 * 86_400,
    channels: cut.map((x) => ({ ...x.guide, ...(c.room.favorites.includes(x.model.key) ? { fav: true } : {}) })),
    rows: cut.map((x) => schedule(x, from, to)),
  };
}

function program(c: Call, key: string): ProgramDetail {
  const ch = findChannel(key);
  const start = num(c.q.get('start'), 0);
  const list = ch ? schedule(ch, start - 60, start + 60) : [];
  const p = list.find((x) => x.s === start) ?? list[0];
  if (!ch || !p) throw notHere('That program');
  const t = now();
  const target = { key };
  const past = p.e <= t;
  const on = p.s <= t && !past;
  const film = p.h === 'film' ? allFilms.find((b) => b.title.name === p.t) : allShows.find((b) => b.title.name === p.t);
  const other = inScope('mine', [], new Map())
    .flatMap((x) =>
      x === ch
        ? []
        : schedule(x, t, t + 48 * 3600)
            .filter((y) => y.t === p.t)
            .slice(0, 1)
            .map((y) => ({ x, y })),
    )
    .slice(0, 4);
  return {
    channel: c.room.mark(channelCard(ch)),
    program: p,
    desc:
      film?.title.plot ??
      `${p.sub ? `${p.sub}. ` : ''}A look at what matters, with guests in the studio and reports from the road.`,
    ...factsOf(p),
    actions: [
      ...(on ? [{ id: 'watch', label: `Watch ${ch.model.name}`, target }] : []),
      ...((on || past) && ch.model.catchup
        ? [
            {
              id: past ? 'catchup' : 'start-over',
              label: past ? 'Watch from beginning' : 'Start over',
              target: { key, start: p.s, stop: p.e },
            },
          ]
        : []),
      ...(!past
        ? [
            { id: 'record', label: 'Record' },
            { id: 'record-series', label: 'Record series' },
          ]
        : []),
      ...(p.s > t ? [{ id: 'remind', label: 'Remind me' }] : []),
    ],
    also: other.map(({ x, y }) => ({
      key: x.model.key,
      kind: 'program',
      title: y.t,
      sub: x.model.name,
      starts: y.s,
      hue: y.h ?? x.model.hue,
      ...(x.guide.logo ? { logo: x.guide.logo, plate: x.guide.plate } : {}),
    })),
    ...(film ? { title: c.room.mark(titleCard(film)) } : {}),
  };
}

/** Keeps a rule and puts what it finds on the schedule. */
function saveSeries(c: Call, id: number) {
  const rule = c.body as unknown as SeriesRule;
  const chan = findChannel(rule.channel);
  if (!chan) throw notHere('That channel');
  c.room.series = [...c.room.series.filter((s) => s.id !== id), { id, rule }];
  c.room.recordings = c.room.recordings.filter((r) => r.series !== id || r.state !== 'scheduled');
  for (const p of choose(rule, chan).coming) record({ ...c, body: { ...p, channel: rule.channel } }, id);
  return c.room.seriesRules().find((s) => s.id === id)!;
}

function record(c: Call, series?: number): Recording {
  const b = c.body as unknown as RecordRequest;
  const ch = findChannel(b.channel);
  const rid = Math.floor(nowMs() % 1e9) + c.room.recordings.length;
  const rec: Recording = {
    id: rid,
    card: {
      key: `r:${rid}`,
      kind: 'recording',
      title: b.title,
      sub: ch?.model.name ?? 'Event',
      hue: ch?.model.hue ?? 'sport',
      wide: `w-${b.title}`,
    },
    channel: b.channel,
    channelName: ch?.model.name ?? b.title,
    start: b.start || now() - 20,
    stop: b.stop || now() + 7200,
    state: b.start <= now() ? 'recording' : 'scheduled',
  };
  if (rec.state === 'recording')
    setTimeout(() => {
      rec.since = rec.start; // the first picture is here
      c.room.send('changed', { what: 'recordings' });
    }, 3000);
  if (b.series && ch) {
    const sid = c.room.series.length + 7;
    c.room.series.push({ id: sid, rule: { channel: b.channel, title: b.title } });
    rec.series = sid;
  }
  if (series) rec.series = series;
  // One provider connection: the one that was asked for first has its hour.
  const first = c.room.recordings.find(
    (o) =>
      (o.state === 'scheduled' || o.state === 'recording') &&
      o.channel !== rec.channel &&
      o.start < rec.stop &&
      rec.start < o.stop,
  );
  const clock = (s: number) => new Date(s * 1000).toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' });
  let say =
    rec.state === 'recording'
      ? `${b.title} is being recorded until ${clock(rec.stop)}.`
      : `${b.title} will be recorded.`;
  if (first) {
    rec.clash = `Overlaps ${first.card.title} at ${clock(first.start)}`;
    rec.plan = `Only one can be recorded, and ${first.card.title} has priority.`;
    say = `Recording conflict for ${b.title}. ${rec.clash}. ${rec.plan}`;
  }
  c.room.recordings.unshift(rec);
  c.room.send('changed', { what: 'recordings' });
  return { ...rec, say, ...(first ? { warn: true } : {}) };
}

const flip = (c: Call, set: Set<string>, key: string, what?: string) => {
  if (c.method === 'PUT') set.add(key);
  else set.delete(key);
  if (what) c.room.send('changed', { what, key });
  return NO_CONTENT;
};

/** A film on its way: from where it was started to the end, then the part before that. */
function coming(p: Playing, film: string): FilmStatus {
  const total = 6.4e9;
  const at = p.session.start / (p.session.duration || 1);
  const part = film === 'ok' ? Math.min(1, (now() - p.started) / 240 + 0.05) : 40 / (p.session.duration || 1);
  const tail = Math.min(1, at + part);
  const head = Math.max(0, part - (1 - at));
  const complete = part >= 1;
  return {
    source: 'movie:1',
    have: part * total,
    total,
    complete,
    fetching: !complete && film === 'ok',
    bytesSec: film === 'ok' && !complete ? 2.6e7 : 0,
    eta: new Date((p.started + 240) * 1000).toISOString(),
    ...(complete
      ? {}
      : {
          parts: [...(head > 0 ? [[0, head]] : []), [at, tail]],
        }),
    ...(film !== 'ok' ? { waiting: film } : {}),
  };
}

export type Route = [method: string, path: RegExp, run: (c: Call, a: string, b: string) => unknown];
// The files that answer for a part of the house come first.
const ROUTES: Route[] = [
  [
    'POST',
    /^undo\/(.+)$/,
    (c, press) => {
      const back = c.room.undos.get(press);
      if (!back) throw new Refuse(410, 'gone', "It's too late to undo this.");
      c.room.undos.delete(press);
      back();
      return NO_CONTENT;
    },
  ],
  ...PEOPLE,
  ...TITLES,
  ...editRoutes,
  ...GUIDES,
  ...TASTE,
  ['GET', /^prefs$/, (c) => c.room.prefs],
  ['PUT', /^prefs$/, (c) => (c.room.prefs = { ...c.room.prefs, ...c.body })],
  ['GET', /^stream$/, stream],
  [
    'GET',
    /^home$/,
    (c) => ({
      ...(c.room.lead() ? { lead: c.room.lead() } : {}),
      rows: c.room.homeRows(),
      ask: tasteOf(c.room).from < 5,
    }),
  ],
  ['GET', /^scopes$/, (c) => [...c.room.scopes(), ...houseScopes(c.room)]],
  ['GET', /^guide$/, (c) => laid(c.room, guide(c))],
  ['GET', /^channels\/([^/]+)\/program$/, program],
  [
    '*',
    /^channels\/([^/]+)\/first$/,
    (c, key) => {
      if (c.method === 'PUT') c.room.first.set(key, String(c.body.source));
      else c.room.first.delete(key);
      return NO_CONTENT;
    },
  ],
  ['POST', /^(?:titles|channels)\/regroup$/, () => NO_CONTENT],
  [
    'GET',
    /^channels\/([^/]+)$/,
    (c, key) => {
      const ch = findChannel(key);
      if (!ch) throw notHere('That channel');
      const t = now();
      return laidDetail(c.room, {
        card: c.room.mark(channelCard(ch)),
        channel: ch.model,
        // Labels lie: the one that says 4K is often the worst of them.
        measured: Object.fromEntries(
          ch.model.variants
            .slice(0, 2)
            .map((v, i) => [v.source, i === 0 && hash(key) % 2 ? '720p50' : i === 0 ? '1080p60' : '1080p30']),
        ),
        ...(c.room.first.has(key) ? { first: c.room.first.get(key) } : {}),
        schedule: schedule(ch, t - Math.max(0.25, ch.model.catchup) * 86_400, t + 4 * 86_400),
        guide: guideOf(c.room, key, ch.model.name, allChannels.indexOf(ch)),
        reel: [{ from: new Date((t - 1700) * 1000).toISOString(), to: new Date(t * 1000).toISOString() }],
      });
    },
  ],
  [
    'GET',
    /^tune$/,
    (c) =>
      allChannels
        .filter((x) => String(x.guide.number).startsWith(c.q.get('n') ?? 'x'))
        .sort((a, b) => a.guide.number - b.guide.number)
        .slice(0, 6)
        .map((x) => c.room.mark(channelCard(x))),
  ],
  [
    'GET',
    /^events$/,
    (c) => {
      const t = now();
      const all = c.room.events();
      const dayEnd = new Date(t * 1000).setHours(28, 0, 0, 0) / 1000;
      const kinds = {
        now: (e: (typeof all)[number]) => e.state === 'live',
        today: (e: (typeof all)[number]) => e.begins > 0 && e.ends > t && e.begins < dayEnd,
        week: (e: (typeof all)[number]) => e.begins > 0 && e.ends > t,
        undated: (e: (typeof all)[number]) => e.state === 'undated',
      };
      const when = (c.q.get('when') ?? 'today') as keyof typeof kinds;
      const words = (c.q.get('q') ?? '').toLowerCase();
      const inTime = all
        .filter(kinds[when] ?? kinds.today)
        .filter((e) => !words || e.title.toLowerCase().includes(words));
      const n = new Map<string, number>();
      for (const e of inTime) n.set(e.sport ?? 'Other', (n.get(e.sport ?? 'Other') ?? 0) + 1);
      const sport = c.q.get('sport');
      return {
        sports: [...n].sort((a, b) => b[1] - a[1]).map(([name, count]) => ({ id: slug(name), name, count })),
        counts: {
          now: all.filter(kinds.now).length,
          today: all.filter(kinds.today).length,
          week: all.filter(kinds.week).length,
          undated: all.filter(kinds.undated).length,
        },
        events: inTime
          .filter((e) => !sport || slug(e.sport ?? '') === sport)
          .sort((a, b) => Number(!!b.follow) - Number(!!a.follow) || a.begins - b.begins),
      };
    },
  ],
  ['GET', /^search$/, search],
  ['GET', /^library$/, (c) => c.room.library()],
  [
    'GET',
    /^history$/,
    (c) => {
      const before = num(c.q.get('before'), Infinity);
      const rest = c.room.history.filter((h) => h.at < before);
      return { items: rest.slice(0, 20), more: rest.length > 20 };
    },
  ],
  [
    'DELETE',
    /^history(?:\/(\d+))?$/,
    (c, one) => ((c.room.history = one ? c.room.history.filter((h) => h.id !== Number(one)) : []), NO_CONTENT),
  ],
  ['PUT', /^favorites$/, (c) => ((c.room.favorites = c.body.keys as string[]), NO_CONTENT)],
  [
    'PUT',
    /^favorites\/(.+)$/,
    (c, key) => (
      c.room.favorites.includes(key) || c.room.favorites.push(key),
      c.room.send('changed', { what: 'favorites', key }),
      NO_CONTENT
    ),
  ],
  [
    'DELETE',
    /^favorites\/(.+)$/,
    (c, key) => (
      (c.room.favorites = c.room.favorites.filter((k) => k !== key)),
      c.room.send('changed', { what: 'favorites', key }),
      NO_CONTENT
    ),
  ],
  ['*', /^watchlist\/(.+@\d+)$/, (c, key) => flip(c, c.room.programs, key, 'watchlist')],
  ['*', /^watchlist\/(.+)$/, (c, key) => flip(c, c.room.watchlist, key, 'watchlist')],
  // The mock keeps nothing to put back.
  [
    'DELETE',
    /^watchlist$/,
    (c) => {
      const count = c.room.watchlist.size + c.room.programs.size;
      c.room.watchlist.clear();
      c.room.programs.clear();
      return { count };
    },
  ],
  ['POST', /^watchlist\/restore$/, () => ({ count: 0 })],
  [
    'POST',
    /^watchlist\/remove$/,
    (c) => {
      const back = snapshot(c.room);
      const q = c.body as unknown as WatchlistRemove;
      const off = (from: { delete(k: string): boolean }, keys: string[] = []) =>
        keys.filter((k) => from.delete(k)).length;
      const out = {
        titles: off(c.room.watchlist, q.titles),
        programs: off(c.room.programs, q.programs),
        reminders: off(c.room.reminders, q.reminders),
        undo: id('u'),
      };
      c.room.undos.set(out.undo, back);
      c.room.send('changed', { what: 'watchlist' });
      return out;
    },
  ],
  ['GET', /^logs$/, () => []],
  // The pretend house has neither online service: their pages say so, and no title has subtitles of the house.
  ['GET', /^services$/, () => ({ subtitles: { on: false }, trakt: { on: false, people: [] } }) satisfies Services],
  ['GET', /^trakt$/, () => ({ available: false }) satisfies Trakt],
  ['GET', /^titles\/(.+)\/subtitles$/, () => ({ items: [], languages: ['en'] }) satisfies Subtitles],
  [
    'DELETE',
    /^progress\/(.+)$/,
    (c, key) => (c.room.progress.delete(key), c.room.send('changed', { what: 'progress', key }), NO_CONTENT),
  ],
  ['*', /^follows\/(.+)$/, (c, key) => flip(c, c.room.follows, key)],
  ['GET', /^reminders$/, (c) => [...c.room.reminders.values()].sort((a, b) => a.start - b.start)],
  [
    '*',
    /^reminders\/(.+)$/,
    (c, key) => {
      if (c.method === 'PUT') c.room.reminders.set(key, { key, ...(c.body as unknown as ReminderRequest) });
      else c.room.reminders.delete(key);
      c.room.send('changed', { what: 'reminders', key });
      return NO_CONTENT;
    },
  ],
  // No service worker here, so nothing can be pushed; the switch says so.
  ['GET', /^push$/, () => ({ key: 'BMock', on: false })],
  ['GET', /^tokens$/, (c) => c.room.tokens],
  [
    'POST',
    /^tokens$/,
    (c) => {
      const t = { id: id('t'), ...(c.body as { name: string; scope: string }), created: now() };
      c.room.tokens.unshift(t);
      return { ...t, secret: 'lamp_mock-mock-mock-mock-mock-mock-mock-mock-mock' };
    },
  ],
  [
    'DELETE',
    /^tokens\/(.+)$/,
    (c, key) => {
      c.room.tokens = c.room.tokens.filter((t) => t.id !== key);
      return NO_CONTENT;
    },
  ],
  ['*', /^hidden\/(.+)$/, (c, key) => flip(c, c.room.hidden, key)],
  ['GET', /^lists$/, (c) => c.room.listScopes().map((s) => ({ ...s, keys: c.room.lists.get(s.id)?.keys ?? [] }))],
  [
    'POST',
    /^lists$/,
    (c) => {
      const lid = `list:${c.room.lists.size + 2}`;
      c.room.lists.set(lid, { name: String(c.body.name), keys: (c.body.keys as string[]) ?? [] });
      return c.room.listScopes().find((s) => s.id === lid);
    },
  ],
  [
    'PUT',
    /^lists\/(.+)$/,
    (c, lid) => (
      c.room.lists.set(lid, { name: String(c.body.name), keys: (c.body.keys as string[]) ?? [] }),
      c.room.listScopes().find((s) => s.id === lid)
    ),
  ],
  ['DELETE', /^lists\/(.+)$/, (c, lid) => (c.room.lists.delete(lid), NO_CONTENT)],
  ['GET', /^recordings$/, (c) => c.room.recordings],
  ['GET', /^series$/, (c) => c.room.seriesRules()],
  [
    'DELETE',
    /^series\/(\d+)$/,
    (c, sid) => {
      c.room.series = c.room.series.filter((s) => s.id !== Number(sid));
      c.room.recordings = c.room.recordings.filter((r) => r.series !== Number(sid) || r.state !== 'scheduled');
      c.room.send('changed', { what: 'recordings' });
      return NO_CONTENT;
    },
  ],
  ['GET', /^series\/find$/, (c) => findShows(c.q.get('q') ?? '', c.room.seriesRules())],
  [
    'POST',
    /^series\/try$/,
    (c) => {
      const t = tryRule(c.body as unknown as SeriesRule, c.room.seriesRules());
      if (!t) throw notHere('That channel');
      return t;
    },
  ],
  ['POST', /^series$/, (c) => saveSeries(c, c.room.series.length + 7)],
  ['PUT', /^series\/(\d+)$/, (c, sid) => saveSeries(c, Number(sid))],
  [
    'POST',
    /^series\/(\d+)\/record$/,
    (c, sid) => {
      const s = c.room.seriesRules().find((x) => x.id === Number(sid));
      const p = s?.leftOut.find((x) => x.start === c.body['start']);
      if (!s || !p) throw notHere('That program');
      return record({ ...c, body: { ...p, channel: s.channel } }, s.id);
    },
  ],
  [
    'PUT',
    /^recordings\/(\d+)\/keep$/,
    (c, rid) => {
      const r = c.room.recordings.find((x) => x.id === Number(rid));
      if (!r) throw notHere('That recording');
      r.keep = !!c.body['keep'];
      return r;
    },
  ],
  ['POST', /^recordings$/, (c) => record(c)],
  [
    'PUT',
    /^recordings\/(\d+)$/,
    (c, rid) => {
      const r = c.room.recordings.find((x) => x.id === Number(rid));
      if (!r) throw notHere('That recording');
      Object.assign(r, { start: c.body.start || r.start, stop: c.body.stop || r.stop, must: c.body.must ?? r.must });
      c.room.send('changed', { what: 'recordings' });
      return r;
    },
  ],
  [
    'POST',
    /^recordings\/(\d+)\/stop$/,
    (c, rid) => {
      const r = c.room.recordings.find((x) => x.id === Number(rid));
      if (!r) throw notHere('That recording');
      const secs = r.since ? now() - r.since : 0;
      if (secs > 0) Object.assign(r, { state: 'done', stop: now(), bytes: secs * 780_000, since: undefined });
      else c.room.recordings = c.room.recordings.filter((x) => x !== r);
      r.card = { ...r.card, on: undefined };
      if (c.room.settings.line === 'recording') {
        c.room.settings.line = 'free';
        c.room.applyLine();
        c.room.tellLine();
      }
      c.room.send('changed', { what: 'recordings' });
      return { ...r, secs, ...(secs > 0 ? {} : { state: 'missed' }) };
    },
  ],
  [
    'DELETE',
    /^recordings\/(\d+)$/,
    (c, rid) => (
      (c.room.recordings = c.room.recordings.filter((x) => x.id !== Number(rid))),
      c.room.send('changed', { what: 'recordings' }),
      NO_CONTENT
    ),
  ],
  [
    'POST',
    /^play$/,
    (c) => {
      refuseShut(c.room, (c.body.target as { key?: string } | undefined)?.key ?? '');
      return play(c);
    },
  ],
  // The pretend house has one picture at a time: there is nothing to stand beside it.
  ['GET', /^play\/([^/]+)\/beside$/, () => ({ rows: [] })],
  ['PUT', /^private$/, (c) => ((c.room.screen.private = !!c.body.on), NO_CONTENT)],
  [
    'POST',
    /^play\/([^/]+)\/beat$/,
    (c, sid) => {
      const p = c.room.playing;
      if (!p || p.session.id !== sid) throw new Refuse(410, 'gone', 'This is no longer playing.');
      const pos = Number(c.body.pos);
      p.heard = nowMs();
      if (!p.session.live && pos >= (p.session.credits ?? Infinity)) {
        c.room.progress.delete(p.session.key); // the house says when something counts as watched
        c.room.seen.add(p.session.key);
      } else if (!p.session.live && pos > 0)
        c.room.progress.set(p.session.key, {
          pos,
          dur: p.session.duration ?? 0,
          updated: now(),
          where: c.room.screen.name,
        });
      return {
        ok: true,
        ...(p.session.live
          ? {
              live: p.from
                ? p.session.live
                : { ...p.session.live, windowStart: Math.max(p.session.live.windowStart, now() - 1790), edge: now() },
            }
          : {
              fetch: coming(p, c.room.settings.film),
            }),
      };
    },
  ],
  [
    'POST',
    /^play\/([^/]+)\/seek$/,
    (c, sid) => {
      const p = c.room.playing;
      if (!p || p.session.id !== sid) throw new Refuse(410, 'gone', 'This is no longer playing.');
      // Another moment is another session, as on the server.
      c.body = { target: { key: p.session.key, start: Number(c.body.start) } };
      return play(c);
    },
  ],
  [
    '*',
    /^play\/([^/]+)$/,
    (c, sid) => {
      if (c.room.playing?.session.id === sid) {
        if (typeof c.body.pos === 'number' && !c.room.playing.session.live)
          c.room.progress.set(c.room.playing.session.key, {
            pos: c.body.pos,
            dur: c.room.playing.session.duration ?? 0,
            updated: now(),
            where: c.room.screen.name,
          });
        c.room.stop();
        c.room.tellLine();
      }
      return NO_CONTENT;
    },
  ],
  ['GET', /^line$/, (c) => c.room.line()],
  [
    'POST',
    /^line\/stop$/,
    (c) => {
      if (c.room.playing)
        c.room.send('stopped', {
          session: c.room.playing.session.id,
          title: 'Stopped from the house sheet',
          saved: true,
          resume: c.room.playing.session.card,
        });
      c.room.stop();
      c.room.settings.line = 'free';
      c.room.applyLine();
      c.room.tellLine();
      return NO_CONTENT;
    },
  ],
  [
    'POST',
    /^prompts\/(.+)$/,
    (c, pid) => {
      c.room.prompts = c.room.prompts.filter((p) => p.id !== pid);
      c.room.send('unprompt', { id: pid });
      return NO_CONTENT;
    },
  ],
  [
    'POST',
    /^screens\/([^/]+)\/command$/,
    (c, sid) => {
      if (sid === 'here') c.room.send('command', c.body);
      return NO_CONTENT;
    },
  ],
  ['GET', /^health$/, () => ({ ok: true, version: 'mock' })],
];

function stream(c: Call): unknown {
  const { res, room: r } = c;
  res.writeHead(200, {
    'Content-Type': 'text/event-stream',
    'Cache-Control': 'no-store',
    Connection: 'keep-alive',
    'X-Accel-Buffering': 'no',
  });
  r.streams.add(res);
  res.write(
    `event: hello\ndata: ${JSON.stringify({ build: 'mock-1', now: now() })}\n\nevent: line\ndata: ${JSON.stringify(r.line())}\n\n`,
  );
  for (const p of r.prompts) if (p.deadline > now()) res.write(`event: prompt\ndata: ${JSON.stringify(p)}\n\n`);
  const ping = setInterval(() => res.write('event: ping\ndata: {}\n\n'), 20_000);
  c.req.on('close', () => {
    clearInterval(ping);
    r.streams.delete(res);
  });
  return TAKEN;
}

// ---- pictures ----

function picture(imageId: string, res: ServerResponse): void {
  let body: string | undefined;
  if (imageId.startsWith('l-')) {
    const l = logoOf(imageId);
    if (l) body = logo(l);
  } else if (imageId.startsWith('p-')) {
    const b = findTitle(imageId.slice(2));
    if (b)
      body = poster(
        b.title.key,
        b.title.name,
        `A ${b.title.kind === 'show' ? 'series' : 'film'} by ${b.title.director ?? 'nobody'}`,
      );
  } else if (imageId.startsWith('w-')) body = wide(imageId.slice(2), 1);
  else if (imageId.startsWith('e-')) body = wide(imageId.slice(2), 2);
  if (!body) {
    res.writeHead(404).end();
    return;
  }
  res
    .writeHead(200, { 'Content-Type': 'image/svg+xml', 'Cache-Control': 'public, max-age=31536000, immutable' })
    .end(body);
}

/** `long:1`: what a provider does to names on a bad day. */
function lengthen(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(lengthen);
  if (!v || typeof v !== 'object') return v;
  const out: Record<string, unknown> = {};
  for (const [k, x] of Object.entries(v)) {
    const words = typeof x === 'string' && /^(?:title|name|next|channelName|t)$/.test(k) && x.length > 2;
    out[k] = words
      ? `${x as string} and the Extraordinarily Long Continuation of Llanfairpwllgwyngyllgogerychwyrndrobwll`
      : lengthen(x);
  }
  return out;
}

// ---- the door ----

/** Settings as they are written in an address: `?mock=line:tv,tune:400`. */
export function apply(r: Room, text: string): void {
  for (const pair of text.split(',').filter(Boolean)) {
    const [k, v = ''] = pair.split(':') as [keyof Settings, string | undefined];
    if ((k as string) === 'prompt') {
      setTimeout(() => r.prompt(), Number(v) || 600);
      continue;
    }
    if (!(k in DEFAULTS)) throw new Refuse(400, 'no_such_setting', `The mock has no setting called ${k}.`);
    const was = DEFAULTS[k];
    (r.settings as unknown as Record<string, unknown>)[k] =
      typeof was === 'number' ? Number(v) : typeof was === 'boolean' ? v !== '0' && v !== 'false' : v;
    if (k === 'fresh' || k === 'little') r.reset();
    if (k === 'line') {
      r.applyLine();
      r.tellLine();
    }
  }
}

/** What a press may write over, as it is now; calling it puts that back. */
function snapshot(r: Room): () => void {
  const sets = [r.seen, r.watchlist, r.programs, r.follows, r.hidden].map((s) => [s, [...s]] as const);
  const maps = [r.taste, r.progress, r.reminders].map((m) => [m as Map<string, unknown>, [...m]] as const);
  const favorites = [...r.favorites];
  return () => {
    for (const [set, had] of sets) {
      set.clear();
      for (const k of had) set.add(k);
    }
    for (const [map, had] of maps) {
      map.clear();
      for (const [k, v] of had) map.set(k, v);
    }
    r.favorites = favorites;
    for (const what of ['seen', 'progress', 'favorites', 'watchlist', 'follows', 'taste', 'hidden', 'reminders'])
      r.send('changed', { what });
  };
}

export async function answer(req: IncomingMessage, res: ServerResponse, url: URL, name: string): Promise<boolean> {
  const path = url.pathname.replace(/^\//, '');
  const r = room(name);
  const c: Call = { room: r, method: req.method ?? 'GET', path, q: url.searchParams, body: {}, req, res };
  try {
    const img = /^img\/([^/]+)\/\d+$/.exec(path);
    if (img) {
      picture(decodeURIComponent(img[1]!), res);
      return true;
    }
    const m = /^m\/([^/]+)\/(.+)$/.exec(path);
    if (m) {
      await media(c, m[1]!, m[2]!);
      return true;
    }
    if (!path.startsWith('api/')) return false;
    if (r.settings.away || (r.settings.media === 'cut' && r.playing)) {
      req.socket.destroy();
      return true;
    }
    const rest = path.slice(4);
    r.tidy();
    if (c.method !== 'GET') c.body = await read(req);
    if (c.method === 'POST' && c.q.get('end') === '1') c.method = 'DELETE';
    if (r.settings.lag) await new Promise((done) => setTimeout(done, r.settings.lag));
    for (const [method, re, run] of ROUTES) {
      if (method !== '*' && method !== c.method) continue;
      if (method === '*' && c.method === 'GET') continue;
      const hit = re.exec(rest);
      if (!hit) continue;
      const back = c.q.get('undo') === '1' ? snapshot(r) : undefined;
      let out = await run(c, decodeURIComponent(hit[1] ?? ''), decodeURIComponent(hit[2] ?? ''));
      // As the server does: a press that can be taken back answers with its name instead of nothing.
      if (back && out === NO_CONTENT) {
        const undo = id('u');
        r.undos.set(undo, back);
        out = { undo };
      }
      if (out === TAKEN) return true;
      if (out === NO_CONTENT) res.writeHead(204).end();
      else if (out === ACCEPTED) res.writeHead(202).end();
      else json(res, 200, r.settings.long ? lengthen(out) : out);
      return true;
    }
    throw new Refuse(404, 'no_route', `The mock has no ${c.method} ${path}.`);
  } catch (err) {
    if (!(err instanceof Refuse)) console.error(err);
    if (!res.headersSent)
      json(res, err instanceof Refuse ? err.status : 500, {
        error: {
          code: err instanceof Refuse ? err.code : 'mock',
          message: err instanceof Error ? err.message : String(err),
        },
      });
    return true;
  }
}
