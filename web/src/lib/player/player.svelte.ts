import { aborted, api, ApiError, ConflictError } from '../api/client';
import { beacon } from './beacon';
import { events } from '../api/events.svelte';
import { able } from '../api/able';
import { invalidate, keepsItself } from '../api/cache.svelte';
import { house, marks, notices, offerClosed, session as person } from '../api/stores.svelte';
import type {
  Beat,
  BeatReply,
  Card,
  Conflict,
  ConflictOption,
  LiveInfo,
  Session,
  Stopped,
  Target,
  TracksChoice,
} from '../api/types';
import type { FilmStatus, Program } from '../api/model';
import { clock } from '../clock.svelte';
import { subOf } from '../format/words';
import { look } from '../look.svelte';
import {
  Awake,
  clearMediaSession,
  followTurns,
  fullscreen,
  mediaPlace,
  mediaSession,
  OtherScreen,
  volumeIsOurs,
} from './device.svelte';
import { nativeEngine, type Choice, type Engine } from './engine';
import { Lineup } from './lineup.svelte';
import { readHouse } from './house';
import { keepLeft, night, shapes, trackKey, tracks, volumeKept, type Left, type Shape } from './memory';
import { Hold } from './scrub';
import { Sleep } from './sleep.svelte';
import { NightSound } from './sound';

/**
 * The player. One video element lives for the whole visit; screens read this state and call these methods, and never touch
 * the element. What plays outlives the page it was started from.
 *
 * Times: `position` is seconds for anything with an end, and unix seconds for live television. The two never mix: ask
 * `isLive`.
 */
export type Status =
  | 'idle' // nothing is on
  | 'tuning' // asked for, no picture yet
  | 'playing'
  | 'paused'
  | 'waiting' // playing, but what comes next has not arrived ("Catching up")
  | 'ended'
  | 'failed' // see `failure`
  | 'conflict'; // someone else has the line; see `conflict`

export type TuneStage = 'line' | 'opening' | 'bytes' | 'picture';
/**
 * How the wait looks. card: the tuning card, for opening something from a page. strip: surfing, the last picture stays with the bars
 * beside the new name. still: the same thing again, somewhere else or in another quality, so the last picture stays.
 */
export type Opening = 'card' | 'strip' | 'still';

export interface Tune {
  /** performance.now() of the press. */
  since: number;
  stage: TuneStage;
  /** The server's words for this step, or ours for a `still`. */
  say: string;
  how: Opening;
  /** Milliseconds the provider usually takes to send the first bytes here. */
  usual?: number | undefined;
}
export interface Failure {
  code: string;
  say: string;
  /** It never got to a picture. Otherwise the last one is still there. */
  opening: boolean;
  /** What plays without the line. */
  free?: Card[] | undefined;
  /** What was stopped, to go on with. */
  resume?: Card | undefined;
  /** What the server offers instead of simply going on: another app has the line now. */
  options?: ConflictOption[] | undefined;
}
export interface Facts {
  width: number;
  height: number;
  fps: number;
  /** Bits per second of the last pieces. */
  speed: number | undefined;
  /** Seconds ready to play. */
  ahead: number;
  dropped: number;
  shown: number;
  /** Milliseconds from the press to the first picture, and to the steps before it. */
  toPicture: number | undefined;
  toBytes: number | undefined;
  toAnswer: number | undefined;
}
const hls = () => import('./hls');
/** Subtitles somebody opened from a file, beside those the title came with. */
const OWN_TEXT = 9000;
const HOUSE = 1_000_000; // as in house.ts
const NO_FACTS: Facts = {
  width: 0,
  height: 0,
  fps: 0,
  speed: undefined,
  ahead: 0,
  dropped: 0,
  shown: 0,
  toPicture: undefined,
  toBytes: undefined,
  toAnswer: undefined,
};

/** What somebody can do about the place on purpose, as Beat.act names it. What the player does by itself is none of these. */
type Act = 'play' | 'pause' | 'seek' | 'next';

export interface PlayOptions {
  /** What is known already, so the tuning card has a name before the server answers. */
  card?: Card | undefined;
  /** The answer to a conflict: a ConflictOption id. */
  choice?: string;
  /** Ours: an engine gave up, the page was loaded again, the next episode began by itself. Nobody pressed anything. */
  again?: boolean;
  /** The house or another screen sent it here (a command). The end of what is on is then no answer to it. */
  sent?: boolean;
  how?: Opening;
  /** The list it was pressed in, when up and down should go through that one. */
  from?: Card[] | undefined;
  /** Words for a `still`: "Switching to 720p". */
  say?: string;
  /** performance.now() of the press, when it was a moment ago. */
  since?: number;
  /** Opens without starting: it was paused when the page was reloaded. */
  paused?: boolean;
}

const caps = async () => (await able()).caps();

const ZAP_WAIT = 350;
const BEAT = 5000;
const ASK = 20_000;
/** A surfed channel that has no picture by then gets the whole card. */
const STRIP_FOR = 3000;
/** The server gives up first and says why, after 25 s, or 43 when something has begun to come in; these are for when it does not. */
const NO_BYTES = 34_000;
/** With bytes here, and with a picture in the house that this screen is slow to fetch: that gets there. */
const UNTIL = { line: 0, opening: 0, bytes: 45_000, picture: 80_000 };
/**
 * A channel or a game without listings answers with no list of programs at all. Here it is an empty one, so that nothing that reads
 * it has to ask: one of them that did not once took the page and the player with it.
 */
const listed = (live: LiveInfo | undefined): LiveInfo | undefined => live && { ...live, programs: live.programs ?? [] };

const LOST = { code: 'lost', say: 'Lost the connection to your server. Your place is saved.' };
const NO_ANSWER = "Can't reach the provider.";
const STAGES: TuneStage[] = ['line', 'opening', 'bytes', 'picture'];
/** Waiting shorter than this is not worth a word. */
const CATCHING_UP = 700;
/** Seconds behind the edge that a tune may start or fall back to and still be live. */
const FOLLOWS = 40;
/** Presses that follow each other this closely are one way somewhere. */
const ONE_WAY = 4000;
/** So far away from where they were that it may have been a slip: a way back is offered for a while. */
const FAR = 150;
const REGRET = 9000;

/** What was on when something else was asked for, as it stood. */
interface Before {
  card: Card | undefined;
  target: Target | undefined;
  session: Session | undefined;
  previous: Card | undefined;
  lineup: Card[];
  status: Status;
  /** Where it was, for opening it again when the new one has taken its place meanwhile. */
  place: Target | undefined;
  paused: boolean;
  failure: Failure | undefined;
  gone: boolean;
  rate: number;
  quality: string;
  /** Its player page was up: asked from elsewhere, closing a question leads back there. */
  full: boolean;
}

class Player {
  status = $state<Status>('idle');
  card = $state.raw<Card | undefined>(undefined);
  target = $state.raw<Target | undefined>(undefined);
  session = $state.raw<Session | undefined>(undefined);
  tune = $state.raw<Tune | undefined>(undefined);
  failure = $state.raw<Failure | undefined>(undefined);
  conflict = $state.raw<Conflict | undefined>(undefined);
  /** Somebody is being asked for the line: performance.now() of the moment they are out of time. */
  asking = $state<number | undefined>(undefined);

  position = $state(0);
  duration = $state(0);
  /** The reel: earliest moment to now, and what was on. */
  live = $state.raw<LiveInfo | undefined>(undefined);
  /** Stretches that play without waiting, in the same units as `position`. */
  buffered = $state.raw<[number, number][]>([]);
  /** How much of a film is in the house. */
  film = $state.raw<FilmStatus | undefined>(undefined);
  seeking = $state(false);
  /** Where they are going, while that is still on its way into the house. */
  reaching = $state<number | undefined>(undefined);
  /** Where they were before they went far away a moment ago. */
  slip = $state<number | undefined>(undefined);
  /** Pieces have stopped arriving. */
  cut = $state(false);
  /** The picture has been standing still for long enough to say why. */
  catching = $state(false);

  audio = $state.raw<Choice[]>([]);
  audioNow = $state(0);
  text = $state.raw<Choice[]>([]);
  /** -1 is off. */
  textNow = $state(-1);
  /** The track whose cues are drawn. */
  textTrack = $state.raw<TextTrack | undefined>(undefined);
  /** Seconds the subtitles are shown later than the file says. */
  textDelay = $state(0);

  volume = $state(1);
  muted = $state(false);
  rate = $state(1);
  /** The browser would only start without sound: one press fixes it. */
  tapForSound = $state(false);
  /** False on phones and tablets that keep the volume to their buttons. */
  volumeSettable = $state(true);
  nightSound = $state(night.on);
  nightPossible = $state(false);
  shape = $state<Shape>('fit');
  pip = $state(false);
  isFull = $state(false);
  quality = $state('auto');
  facts = $state.raw<Facts>(NO_FACTS);
  /** The last picture is held on a canvas while something else takes over the element. */
  still = $state(false);

  /** The channel being surfed to, before it is tuned. */
  zapping = $state.raw<Card | undefined>(undefined);
  /** The channels up and down move through when playing was started from a list of its own. */
  lineup = $state.raw<Card[]>([]);
  /** Otherwise: the scope the channel list is on. */
  readonly channels = new Lineup();
  /** The channel before this one, and when we left it. */
  previous = $state.raw<Card | undefined>(undefined);
  changedAt = $state(-Infinity);

  /** The player page is open. */
  atPlayer = $state(false);
  /** It is about to be: the press was a moment ago. */
  entering = $state(false);
  /** Pixels a finger has pulled the picture down. */
  pull = $state(0);
  /** Boxes on the page the picture sits in when the player page is closed, last one wins. */
  /** Not state: a box that goes in the same moment as another comes would read the list as it was before, and forget the new one. */
  #slots: HTMLElement[] = [];
  #docks = 0;
  /** A page has a place of its own for the picture, so the small one in the corner is not needed. */
  docked = $state(false);
  /**
   * Seconds behind the edge that are live here: it depends on how the channel is cut and on how much came at once when it was
   * opened. Measured for as long as nobody has gone back or paused.
   */
  #lag = $state(6);
  #following = false;

  readonly other = new OtherScreen();
  readonly sleep: Sleep = new Sleep({
    warn: () =>
      notices.say('The sleep timer stops playback in 1 minute.', {
        stay: 55_000,
        about: ['sleep'], // turned off or set anew, it has nothing left to keep from stopping
        action: { label: 'Keep watching', run: () => this.sleep.set(this.sleep.choice === 'end' ? 'off' : 30) },
      }),
    fade: (part) => this.#fade(part),
    stop: () => this.#halt('asleep', 'The sleep timer stopped playback. Your place is saved.'),
  });

  isLive = $derived(!!this.session?.live);
  /** The reel is still growing: there is a now to go to. A stretch from the past has an end instead, and what comes from an archive has no now, however new it is. */
  growing = $derived(!!this.live && !this.live.now && this.live.edge > clock.minute - 150);
  /** Seconds behind live; 0 at the edge. */
  behind = $derived(this.live ? Math.max(0, (this.live.now ?? this.live.edge) - this.position) : 0);
  atEdge = $derived(this.growing && this.behind < this.#lag + 10);
  on = $derived(this.status !== 'idle');
  slot = $state.raw<HTMLElement | undefined>();
  view = $derived<'none' | 'full' | 'slot'>(this.status === 'idle' ? 'none' : this.atPlayer ? 'full' : 'slot');
  /** Something else is asked for than what is loaded: its place and its details are not this one's. */
  elsewhere = $derived(
    (this.status === 'tuning' || this.status === 'conflict') && this.session?.key !== this.target?.key,
  );
  /** A closed question sends the player page back to where it was asked from, also one that is not up yet. */
  back = $state(false);
  next = $derived(this.session?.next);
  prev = $derived(this.session?.prev);
  /** Time to offer the next episode, or the program that followed the one that is replayed. The server says from when. */
  credits = $derived.by(() => {
    const s = this.session;
    return !!s?.next && !!s.credits && !(this.isLive && this.growing) && this.position >= s.credits;
  });
  /** Speed is for what has an end; live cannot be watched faster than it happens. */
  canSpeed = $derived(!!this.session && (!this.isLive || !this.growing));
  /** What is on at the place being watched. */
  program = $derived.by<Program | undefined>(() => {
    // The next channel is on its way: what is known here is still about the last one.
    if (this.elsewhere) return undefined;
    const at = this.isLive ? this.position : clock.minute;
    return this.live?.programs.find((p) => p.s <= at && at < p.e);
  });

  #video: HTMLVideoElement | undefined;
  #canvas: HTMLCanvasElement | undefined;
  #engine: Engine | undefined;
  #run = 0;
  #posting = false; // the next session is asked for and has no id yet: steps that name an unknown one are its
  #sent = false; // what is asked for was sent here by the house or another screen
  #asking: AbortController | undefined;
  #zap: ReturnType<typeof setTimeout> | undefined;
  #deadline: ReturnType<typeof setTimeout> | undefined;
  #strip: ReturnType<typeof setTimeout> | undefined;
  #slowly: ReturnType<typeof setTimeout> | undefined;
  #far: ReturnType<typeof setTimeout> | undefined;
  #beatTimer: ReturnType<typeof setInterval> | undefined;
  #edgeAt = 0; // performance.now() when live.edge was true
  #watched = 0; // seconds since the last beat
  #seq = 0;
  #touched = false;
  #act: { kind: Act; at: number; wall: number } | undefined; // done on purpose, and the server has not answered to it
  #last: { at: number; wall: number } | undefined; // when somebody last did something about a place on this screen
  #way: { from: number; at: number } | undefined; // the last way somewhere: where it began, and when the last press was
  #askedAt = 0; // when they last asked to go somewhere
  #holding = false; // the picture waits for a place that is on its way: nobody paused it
  #soon: ReturnType<typeof setTimeout> | undefined;
  #regret: ReturnType<typeof setTimeout> | undefined;
  #eager: ReturnType<typeof setInterval> | undefined;
  #chose: TracksChoice | undefined; // picked since the last beat
  #lastTick = 0;
  #dropped = 0;
  #revivedAt = -Infinity;
  #safe: string | undefined; // the key this screen could not decode as it is
  #gone = false; // the server ended the session while we were paused
  #wanted = true; // the person wants it to move
  #retired = new Set<string>();
  #awake: Awake | undefined;
  #night = new NightSound();
  #volumeNow = 1; // the sleep timer's share
  #aim: number | undefined; // where the person is going while the element is still on its way somewhere else
  #hold = new Hold();
  #textAsked = false; // somebody chose, or it was chosen for them once
  #before: Before | undefined; // what waits under a question
  #opening: Before | undefined; // and under one that may still come: until the new one has a picture

  // ---- opening and closing ----

  /** Plays something. The tuning card is up before this returns. */
  async play(target: Target, opts: PlayOptions = {}): Promise<void> {
    if (this.#isOn(target, opts)) return this.resume();
    this.back = false;
    // An answer to a question keeps what was under it: the question may be asked again, or end in a PIN.
    const before = this.#before && (this.status === 'conflict' || opts.choice) ? this.#before : this.#stood();
    this.#opening = before;
    if (opts.from) this.lineup = opts.from;
    notices.withdraw(['halt']); // "Resume" would take the place of what is asked for now
    clearTimeout(this.#zap);
    clearTimeout(this.#far);
    const run = ++this.#run;
    this.#asking?.abort();
    const stop = new AbortController();
    this.#asking = stop;
    const old = this.session;
    const since = opts.since ?? performance.now();
    const same = target.key === this.target?.key;
    const surfing = this.zapping !== undefined;
    const how: Opening =
      opts.how ?? (same && this.#hasPicture() ? 'still' : surfing && this.#hasPicture() ? 'strip' : 'card');
    this.zapping = undefined;

    const last = old && !this.#gone ? this.#report() : undefined; // where they were, before anything else
    this.#settle();
    if (old) this.#video?.pause();
    if (old && !this.#hasPicture()) {
      // Left before it had a picture: nothing of it is worth keeping, and its request would end in an error.
      this.#engine?.destroy();
      this.#engine = undefined;
    }
    this.#gone = false;
    this.#act = undefined;
    if (!opts.again) this.#last = { at: since, wall: Date.now() - (performance.now() - since) };
    const card = opts.card ?? (target.key === this.card?.key ? this.card : undefined);
    const question = this.conflict?.id;
    const left = !!this.card && !same && isChannel(this.card) && this.status !== 'conflict';
    if (left) this.previous = this.card;
    // The way back is offered only where one channel was just left for another: not over a movie, and not after Stop.
    if (!same)
      this.changedAt = left && (card ? isChannel(card) : /^[ce]:/.test(target.key)) ? performance.now() : -Infinity;
    this.card = card;
    this.target = target;
    this.failure = undefined;
    this.#posting = true;
    this.#sent = !!opts.sent;
    this.#wanted = !opts.paused;
    if (!opts.again) this.#revivedAt = -Infinity;
    if (!same && !opts.again && !sameShow(before.target?.key, target.key)) this.setRate(1);
    const asks = opts.choice === 'ask';
    if (asks) this.asking = performance.now() + ASK;
    else {
      this.asking = undefined;
      this.conflict = undefined;
      this.tune = { since, stage: 'line', say: opts.say ?? '', how };
      this.status = 'tuning';
      this.#watch(run, since);
      this.#patience(run);
    }

    // Its code comes in while the server finds the picture, not after: that was a second of a cold start.
    void caps().then((c) => (c.nativeHls ? undefined : hls().catch(() => undefined))); // asked for again when it is needed
    try {
      const s = await api.play(
        {
          target,
          caps: await caps(),
          quality: this.quality,
          ...(opts.choice ? { choice: opts.choice } : {}),
          ...(opts.choice && question ? { conflict: question } : {}),
          ...(old ? { replace: old.id } : {}),
          ...(last ? { last } : {}),
          ...(opts.again ? { again: true, ...(this.#last ? { ago: this.#since(this.#last) } : {}) } : {}),
          ...(this.#safe === target.key ? { safe: true } : {}),
          ...(look.still! < 0 ? { stillMinutes: -look.still! } : { still: look.still }),
        },
        { signal: stop.signal, deadline: asks ? ASK + 30_000 : 40_000 },
      );
      if (run !== this.#run) return;
      this.asking = undefined;
      this.conflict = undefined;
      this.tune ??= { since: performance.now(), stage: 'opening', say: '', how: 'card' };
      this.status = 'tuning';
      await this.#open(s, run, since);
    } catch (err) {
      if (run !== this.#run || aborted(err)) return;
      await this.#arrived();
      if (run === this.#run) this.#refused(err, before, opts);
    }
  }
  /**
   * This channel is locked here. Its card may come from a list that was read while it was open, a moment ago: behind the
   * question for the PIN it says the channel's name and not what is on.
   */
  hush(key: string | undefined): void {
    if (!this.#posting || !this.card || this.card.key !== key) return;
    this.card = bare(this.card);
    // Nor what was on before: the card with the name covers its last picture.
    if (this.tune) this.tune = { ...this.tune, how: 'card' };
    this.still = false;
  }
  /** The player page is on its way in. A question that opened before it would be closed with the page it lay on. */
  async #arrived(): Promise<void> {
    for (let i = 0; this.entering && i < 200; i++) await new Promise((done) => setTimeout(done, 16));
  }
  /** Pressed again while it is on: nothing to open, only to come back to. */
  #isOn(t: Target, o: PlayOptions): boolean {
    const asks = o.choice ?? o.how ?? o.again ?? t.source ?? t.at ?? t.start;
    return (
      asks === undefined &&
      t.key === this.target?.key &&
      !!this.session &&
      !this.#gone &&
      (this.status === 'playing' || this.status === 'paused' || this.status === 'waiting') &&
      (!this.isLive || this.growing)
    );
  }
  #stood(): Before {
    return {
      card: this.card,
      target: this.target,
      session: this.session,
      previous: this.previous,
      lineup: this.lineup,
      status: this.status,
      place: this.status === 'tuning' ? this.target : this.session && this.#here(),
      paused: !this.#wanted || this.status === 'paused',
      failure: this.failure,
      gone: this.#gone,
      rate: this.rate,
      quality: this.quality,
      full: this.atPlayer,
    };
  }
  /** What stood in the way, in the server's words. */
  #refused(err: unknown, before: Before, { choice, again }: PlayOptions = {}): void {
    clearTimeout(this.#deadline);
    clearTimeout(this.#strip);
    this.#posting = false;
    this.asking = undefined;
    if (err instanceof ConflictError) {
      const c = err.conflict;
      const real = c.options.some((o) => o.id !== 'again');
      if (!real && c.options.length) {
        // The provider, not a person: one sentence and one button, where the picture would be.
        this.#fail({ code: 'provider', say: sentence(c.title, c.body), free: c.free });
        return;
      }
      // What was on is still ours: it waits under the question.
      this.#before = before;
      this.tune = undefined;
      this.catching = false;
      if (!real && choice) {
        // A promise ("We'll tell you when it's free"), not a question.
        notices.say(sentence(c.title, c.body), { kind: 'good', stay: 9000 });
        offerClosed();
        this.dismissConflict();
        return;
      }
      this.conflict = c;
      this.status = 'conflict';
      return;
    }
    // The PIN pad was closed without one, or a child picked another movie: what there was to go back to goes on.
    const no = err instanceof ApiError && err.code === 'may_be_another';
    if (err instanceof ApiError && (no || err.code === 'locked') && !again && before.status !== 'idle') {
      if (no) notices.say(err.message);
      this.#before = before;
      return this.dismissConflict();
    }
    if (!(err instanceof ApiError)) console.error(err);
    this.#fail(
      err instanceof ApiError
        ? { code: err.offline ? 'lost' : err.code, say: err.message }
        : { code: 'unexpected', say: 'Playback failed. Try again or choose another title.' },
    );
  }

  /** Answers the question of who gets the line. */
  choose(option: Conflict['options'][number]): void {
    const target = option.target ?? this.target;
    if (target)
      void this.play(target, {
        choice: option.id,
        card: target.key === this.card?.key ? this.card : this.conflict?.holder.card,
        how: 'card',
      });
  }

  /** One of the things that can be done after another app took the line. */
  take(option: ConflictOption): void {
    const target = option.target ?? this.#here();
    const same = target.key === this.card?.key;
    void this.play(target, {
      choice: option.id,
      card: same ? this.card : house.line.card,
      how: this.#hasPicture() && same ? 'still' : 'card',
      ...(same ? { say: 'Switching back' } : {}),
    });
  }

  /** Closes the question without an answer: everything is as it was. */
  dismissConflict(): void {
    const was = this.#before;
    this.#posting = false;
    if (this.asking) {
      this.#run++;
      this.#asking?.abort();
    }
    this.asking = undefined;
    this.conflict = undefined;
    this.#before = undefined;
    if (!was || was.status === 'idle' || !(was.session || was.status === 'tuning')) return this.#clear();
    this.quality = was.quality;
    this.lineup = was.lineup;
    this.zapping = undefined;
    // Here still, or its place was taken meanwhile and it is opened again where it stood, taking nothing from anybody.
    const here = was.status !== 'tuning' && was.session === this.session && (this.#engine || was.status === 'failed');
    if (here) this.#restand(was);
    else {
      this.status = 'idle'; // the question is over: it is not what this one is opened from
      void this.play(was.place!, { card: was.card, paused: was.paused, again: true });
    }
    this.previous = was.previous;
    this.changedAt = -Infinity;
    this.setRate(was.rate);
    if (!was.full && this.atPlayer) this.back = true;
  }
  #restand(was: Before): void {
    this.card = was.card;
    this.target = was.target;
    this.tune = undefined;
    this.seeking = false;
    this.failure = was.failure;
    this.#gone = was.gone;
    this.#wanted = !was.paused;
    if (was.status === 'failed') {
      this.status = 'failed';
      return;
    }
    this.status = was.status === 'ended' ? 'ended' : 'paused';
    this.#tick();
    if (was.status === 'ended') this.#awake?.set(false);
    else if (was.paused) this.#moved('paused');
    else this.#goOn();
  }

  /** The same thing again, from the same place. */
  retry = (): void => this.#anew(false);
  #anew(again: boolean): void {
    if (this.target) void this.play(this.#here(), { card: this.card, again });
  }

  /** Stops, saves the place and gives the line back. */
  async stop(): Promise<void> {
    const s = this.session;
    this.#run++;
    this.#asking?.abort();
    if (s && !this.#gone) this.#say(true);
    this.#clear();
    invalidate('home', 'library', 'history', 'title');
  }

  /** Where they are now, as something to play. */
  here(): Target | undefined {
    return this.target && this.#here();
  }
  #here(): Target {
    const t = this.target ?? { key: '' };
    if (this.session?.live)
      return !this.atEdge && this.position > 0
        ? { ...t, start: Math.floor(this.position) }
        : { key: t.key, ...(t.source ? { source: t.source } : {}) };
    return this.position > 0 ? { ...t, at: this.position } : t;
  }

  /** Nobody is on the way anywhere any more. */
  #settle(): void {
    clearTimeout(this.#soon);
    clearInterval(this.#eager);
    this.#aim = undefined;
    this.#holding = false;
    this.reaching = undefined;
    this.#way = undefined;
    this.#forgive();
  }
  /** Takes the way back to where they were away. */
  #forgive(): void {
    clearTimeout(this.#regret);
    this.slip = undefined;
  }

  #clear(): void {
    this.#before = this.#opening = undefined;
    for (const t of [this.#deadline, this.#strip, this.#slowly, this.#far]) clearTimeout(t);
    this.#settle();
    this.#act = undefined;
    clearInterval(this.#beatTimer);
    if (this.session) this.#retire(this.session.id);
    this.#engine?.destroy();
    this.#engine = undefined;
    this.session = undefined;
    this.card = undefined;
    this.target = undefined;
    this.tune = undefined;
    this.failure = undefined;
    this.conflict = undefined;
    this.asking = undefined;
    this.zapping = undefined;
    this.live = undefined;
    this.film = undefined;
    this.position = 0;
    this.duration = 0;
    this.buffered = [];
    this.#noTracks();
    this.setRate(1);
    this.still = false;
    this.cut = false;
    this.catching = false;
    this.pull = 0;
    this.#gone = false;
    this.status = 'idle';
    this.#awake?.set(false);
    clearMediaSession();
    keepLeft(undefined);
    if (document.pictureInPictureElement) void document.exitPictureInPicture().catch(() => undefined); // it closes with the picture
  }
  #noTracks(): void {
    this.audio = [];
    this.text = [];
    this.textNow = -1;
    this.textTrack = undefined;
    this.#textAsked = false;
    this.#house.clear();
    if (this.#own?.of !== this.target?.key) this.#own = undefined;
    else if (this.#own) this.openText(this.#own.name, this.#own.cues); // the same film, opened again at another place
  }

  /** Subtitles from a file on this screen, for as long as this title plays. */
  #own: { of: string | undefined; name: string; cues: VTTCue[] } | undefined;
  openText(name: string, cues: VTTCue[]): void {
    this.#own = { of: this.target?.key, name, cues };
    this.text = [...this.text.filter((t) => t.id !== OWN_TEXT), { id: OWN_TEXT, label: name, lang: '' }];
    this.setText(OWN_TEXT, false);
  }

  /** The house's subtitles as they are now (house.ts). What the session brought of them is replaced. */
  #house = new Map<number, VTTCue[]>();
  setHouse(list: { id: number; label: string; lang: string; cues: VTTCue[] }[], pick?: number): void {
    this.#house = new Map(list.map((t) => [t.id, t.cues]));
    this.text = [...this.text.filter((t) => t.id < HOUSE), ...list.map(({ id, label, lang }) => ({ id, label, lang }))];
    if (pick !== undefined) return this.setText(pick);
    if (this.textNow < HOUSE) return this.#preferText();
    if (this.#house.has(this.textNow)) this.textTrack = this.#houseTrack(this.textNow);
    else this.setText(-1, false);
  }
  #houseTrack(id: number): TextTrack {
    this.#engine?.setText(-1);
    return { cues: this.#house.get(id) ?? [] } as unknown as TextTrack; // only read from (cues.ts)
  }

  #retire(id: string): void {
    this.#retired.add(id);
    if (this.#retired.size > 20) this.#retired.delete(this.#retired.values().next().value!);
  }

  /** Says so, keeps the place, and lets go of the line: a player that does not play should not hold it. */
  #fail(f: Omit<Failure, 'opening'>): void {
    this.#before = undefined;
    for (const t of [this.#deadline, this.#strip, this.#slowly]) clearTimeout(t);
    if (this.session && !this.#gone) this.#say(true);
    this.#settle();
    this.#gone = true;
    const opening = this.tune !== undefined && !(this.tune.how !== 'card' && this.#hasPicture());
    if (opening) this.still = false;
    else if (!this.still) this.#freeze();
    this.#engine?.destroy();
    this.#engine = undefined;
    this.failure = { ...f, opening };
    this.tune = undefined;
    this.catching = false;
    this.seeking = false;
    this.status = 'failed';
    this.#awake?.set(false);
    if (f.code === 'lost') this.#knock();
  }
  /** Asks now and then whether the house is there again, for ten minutes. After that the button is the way. */
  #knock(since = performance.now(), wait = 3000): void {
    setTimeout(() => {
      if (this.failure?.code !== 'lost' || performance.now() - since > 600_000) return;
      api.line({ deadline: 4000 }).then(
        () => this.#back(),
        () => this.#knock(since, Math.min(15_000, wait * 1.5)), // still away
      );
    }, wait);
  }

  /** Something from outside ended it: another person, the TV, the timer. The last picture stays, with what can be done now. */
  #halt(code: string, say: string, resume?: Card, options?: ConflictOption[]): void {
    const card = resume ?? (this.card && { ...this.card, play: this.#here() });
    const gone = code !== 'asleep';
    if (!this.atPlayer) {
      if (!gone && this.session && !this.#gone) this.#say(true);
      this.#gone = gone;
      this.#run++;
      this.#asking?.abort(); // its answer would be thrown away, and the server would hold the line for it
      this.#clear();
      notices.say(say, {
        stay: 14_000,
        about: ['halt'], // gone once something plays here again
        action: card && { label: 'Resume', run: () => void this.play(card.play ?? { key: card.key }, { card }) },
      });
    } else {
      this.#run++;
      this.#asking?.abort();
      if (gone) this.#gone = true;
      this.#fail({ code, say, resume: card, options });
      if (gone) keepLeft(undefined); // stopped by somebody: loading the page again is no reason to start over
    }
    invalidate('home', 'library');
  }

  /** No wait without an end. */
  #watch(run: number, since: number): void {
    clearTimeout(this.#deadline);
    const check = async () => {
      if (run !== this.#run || !this.tune) return;
      const s = this.session;
      // Whose doing it is, is asked, not guessed. The house knows how far it has come, when it can be reached.
      const r: Partial<BeatReply> | undefined = s ? await api.beat(s.id, this.#report()).catch(() => undefined) : {};
      if (run !== this.#run || !this.tune) return;
      if (r?.stopped && this.#stopped(r.stopped)) return; // a stop that is let be leaves the wait with its end
      if (r?.live || r?.fetch) this.tune = { ...this.tune, stage: 'picture' };
      const { stage } = this.tune;
      const left = UNTIL[stage] - (performance.now() - since);
      if (r && left > 0) {
        this.#deadline = setTimeout(check, left);
        return;
      }
      this.#asking?.abort();
      this.#fail(
        !r
          ? LOST
          : UNTIL[stage]
            ? {
                code: 'no_picture',
                say:
                  stage === 'picture'
                    ? "The video is ready, but it didn't reach this device in time."
                    : 'The stream arrived without video.',
              }
            : { code: 'no_answer', say: NO_ANSWER },
      );
    };
    this.#deadline = setTimeout(check, NO_BYTES);
  }
  /** Surfing shows the strip; a channel that takes its time gets the card after all. */
  #patience(run: number): void {
    clearTimeout(this.#strip);
    if (this.tune?.how !== 'strip') return;
    this.#strip = setTimeout(() => {
      if (run !== this.#run || !this.tune) return;
      this.still = false;
      this.tune = { ...this.tune, how: 'card' };
    }, STRIP_FOR);
  }

  /** The element, or a short wait for it: the first press can come before the frame has drawn it. */
  async #screen(): Promise<HTMLVideoElement | undefined> {
    for (let i = 0; !this.#video && i < 60; i++) await new Promise((done) => setTimeout(done, 50));
    return this.#video;
  }

  #hasPicture(): boolean {
    return this.still || (!!this.#engine && (this.#video?.readyState ?? 0) >= 2 && !!this.#video?.videoWidth);
  }
  /** Keeps what is on the glass while the element is given something else. */
  #freeze(): void {
    const v = this.#video;
    const c = this.#canvas;
    if (!v || !c || !v.videoWidth || v.readyState < 2) return;
    try {
      // Enough for a dimmed picture, and quick on a weak screen.
      const scale = Math.min(1, 1280 / v.videoWidth);
      c.width = Math.round(v.videoWidth * scale);
      c.height = Math.round(v.videoHeight * scale);
      c.getContext('2d')?.drawImage(v, 0, 0, c.width, c.height);
      this.still = true;
    } catch (err) {
      console.info('the last picture could not be kept', err); // some TV browsers protect it
    }
  }

  async #open(s: Session, run: number, since: number): Promise<void> {
    const video = this.#video ?? (await this.#screen());
    if (run !== this.#run) return;
    if (!video) {
      this.#fail({ code: 'no_video', say: "The player didn't load. Reload the page." });
      return;
    }
    if (this.session) this.#retire(this.session.id);
    if (this.tune?.how !== 'card') this.#freeze();
    else this.still = false;
    // Already in the house: it is there before a card could be read.
    if (s.joined && this.tune?.how === 'card') this.tune = { ...this.tune, how: 'still', say: '' };
    this.#engine?.destroy();
    this.#engine = undefined;
    this.#before = undefined;
    this.#posting = false;
    this.#gone = false;
    this.#seq = 0;
    this.session = s;
    this.card = s.card;
    this.live = listed(s.live);
    this.#edgeAt = performance.now();
    this.#lag = 6;
    this.duration = s.duration ?? 0;
    const goal = s.live ? s.live.edge - (s.start || 0) : s.start;
    const past = !!s.live && s.start > 20;
    this.position = goal;
    this.seeking = false; // that was in what was on before
    this.film = undefined;
    this.#noTracks();
    this.buffered = [];
    this.cut = false;
    this.#watched = 0;
    this.#lastTick = 0;
    this.#dropped = 0;
    this.shape = shapes.get(shapeKey(s.key)) ?? 'fit';
    this.textDelay = tracks.get(this.#trackKey())?.delay ?? 0;
    this.facts = { ...NO_FACTS, toAnswer: Math.round(performance.now() - since) };
    this.#follow(s);

    const on = {
      audio: (list: Choice[], now: number) => {
        if (run !== this.#run) return;
        this.audio = list;
        this.audioNow = now;
        this.#preferAudio();
      },
      text: (list: Choice[]) => {
        if (run !== this.#run) return;
        const more = this.text.filter(
          (t) => t.id === OWN_TEXT || (this.#house.has(t.id) && !list.some((x) => x.id === t.id)),
        );
        this.text = [...list.filter((t) => t.id < HOUSE || !this.#house.size || this.#house.has(t.id)), ...more];
        this.#preferText();
      },
      textFailed: () => {
        if (run !== this.#run || this.textNow < 0) return;
        this.setText(-1, false);
        notices.say("Couldn't load those subtitles.", { kind: 'warn' });
      },
      flow: (ok: boolean) => {
        if (run === this.#run && this.cut === ok) this.cut = !ok;
      },
      grew: () => run === this.#run && this.#grew(),
      dead: (why: 'network' | 'media' | 'gone') => {
        if (run !== this.#run) return;
        // Over: somebody may have stopped it on purpose, and then it stays stopped. The next word from the house says so.
        if (why === 'gone' && !this.tune) void this.#beat();
        else this.#revive(why);
      },
    };
    const begin = () => {
      if (run !== this.#run) return;
      if (!s.live && s.start > 0 && Math.abs(video.currentTime - s.start) > 1) video.currentTime = s.start;
      if (past) {
        const at = this.#engine?.media(goal);
        if (at !== undefined && Math.abs(video.currentTime - at) > 3) video.currentTime = at;
      }
      video.playbackRate = this.rate;
      if (this.#wanted) void this.#start(video);
    };
    const first = () => {
      if (run !== this.#run || !this.tune) return;
      clearTimeout(this.#deadline);
      clearTimeout(this.#strip);
      this.facts = { ...this.facts, toPicture: Math.round(performance.now() - since) };
      this.tune = undefined;
      this.still = false;
      this.#opening = undefined;
      this.status = video.paused ? 'paused' : 'playing';
      this.#awake?.set(!video.paused);
      this.#following = !!this.live && !past && !video.paused;
      this.#tick();
      if (s.live && s.line === undefined) void this.#beat(); // it was opened before anybody knew what comes in
    };
    video.addEventListener('loadedmetadata', begin, { once: true });
    const attach = (engine: Engine) => {
      if (run !== this.#run) return engine.destroy();
      this.#engine = engine;
    };
    if (s.mode === 'file') attach(nativeEngine(video, s, on));
    else {
      void caps().then(async (c) => {
        if (run !== this.#run) return;
        if (c.nativeHls) return attach(nativeEngine(video, s, on));
        try {
          const { hlsEngine } = await hls();
          if (run === this.#run) attach(hlsEngine(video, s, on));
        } catch (err) {
          console.error(err);
          if (run === this.#run)
            this.#fail({
              code: 'no_player',
              say: "Couldn't load the player. Check your connection and try again.",
            });
        }
      });
    }
    // The moment a frame is really on the glass, where the browser can say so. A hidden page draws no frames, and sound has none.
    const frames = 'requestVideoFrameCallback' in video;
    if (frames) video.requestVideoFrameCallback(first);
    const moving = () => {
      if (run !== this.#run || !this.tune) video.removeEventListener('timeupdate', moving);
      else if (video.currentTime > 0 && !video.seeking && (!frames || document.hidden || !video.videoWidth)) first();
    };
    video.addEventListener('timeupdate', moving);
    if (!this.#wanted) video.addEventListener('loadeddata', first, { once: true }); // paused: one picture is all there will be

    clearInterval(this.#beatTimer);
    this.#beatTimer = setInterval(() => void this.#beat(), BEAT);
    this.describe();
  }

  /** The list up and down go through, unless playing was started from one. */
  #follow(s: Session): void {
    if (s.kind !== 'channel' || this.lineup.some((c) => c.key === s.key)) return;
    this.lineup = [];
    setTimeout(() => {
      if (this.session !== s) return;
      if (!this.channels.scope) this.channels.open(marks.fav(s.card) ? 'fav' : 'mine');
      void this.channels.find(s.key).then(async (at) => {
        // Not in the favorites or in the list somebody was in: the everyday lineup, where it most likely is.
        if (at >= 0 || this.session !== s || this.channels.scope === 'mine') return;
        this.channels.open('mine');
        await this.channels.find(s.key);
      });
    }, 1200);
  }

  async #start(video: HTMLVideoElement): Promise<void> {
    this.#night.wake();
    try {
      await video.play();
      this.tapForSound = false;
    } catch (err) {
      if (!(err instanceof DOMException)) throw err;
      if (err.name === 'AbortError') return; // another source took its place
      if (err.name !== 'NotAllowedError') {
        this.#revive('media');
        return;
      }
      // The browser wants a press before it makes a sound: start without one and say so.
      video.muted = true;
      this.tapForSound = !this.muted;
      try {
        await video.play();
      } catch {
        this.#wanted = false;
        this.tune = undefined;
        this.still = false;
        clearTimeout(this.#deadline);
        this.status = 'paused'; // not even that: the play button is the press
      }
    }
  }

  /**
   * The engine gave up. A fresh session at the same place, with the last picture still there; when it was the picture that would
   * not decode, one that the server has converted. Twice within a minute: say so.
   */
  #revive(why: 'network' | 'media' | 'gone'): void {
    if (this.#gone) return;
    if (why === 'gone' && this.status === 'paused') {
      this.#gone = true; // the server let the session go while nobody was watching; asked for again on play
      return;
    }
    const lately = performance.now() - this.#revivedAt < 60_000;
    const key = this.target?.key;
    if (why === 'media' && key && this.#safe !== key) this.#safe = key;
    else if (lately || !this.target) {
      this.#fail(
        why === 'network'
          ? LOST
          : why === 'gone'
            ? { code: 'gone', say: "This isn't available right now." }
            : {
                code: 'broken',
                // A channel comes in as feeds, a movie as versions: the words for each are the ones its list uses.
                say: this.session?.live
                  ? "This feed won't play on this device. Another feed may."
                  : "This version won't play on this device. Another version may.",
              },
      );
      return;
    }
    this.#revivedAt = performance.now();
    void this.play(this.#here(), {
      card: this.card,
      again: true,
      how: this.#hasPicture() ? 'still' : 'card',
      say: why === 'media' ? 'Trying another method' : 'Reconnecting',
      paused: !this.#wanted,
    });
  }
  /** There is more of it in the list, or on the element. */
  #grew(): void {
    this.#length();
    if (this.#aim !== undefined && !this.#video?.seeking) this.#go();
  }
  /** How long it is: as the server says from the first moment on, and as the picture says once all of it is listed. */
  #length(): void {
    const s = this.session;
    const so = this.#video?.duration;
    if (!s || s.live) return;
    this.duration = this.#engine?.length() ?? s.duration ?? (so !== undefined && Number.isFinite(so) ? so : 0);
  }

  // ---- what somebody did on purpose ----

  #did(kind: Act): void {
    this.#last = { at: performance.now(), wall: Date.now() };
    this.#act = { kind, ...this.#last };
  }
  /** Seconds since then. The one clock stands still while a laptop sleeps, the other can be set: the longer of the two. */
  #since(a: { at: number; wall: number }): number {
    return Math.max(0, performance.now() - a.at, Date.now() - a.wall) / 1000;
  }

  // ---- moving around ----

  toggle(): void {
    if (this.status === 'playing' || this.status === 'waiting') this.pause();
    else this.resume();
  }
  pause(): void {
    this.#did('pause');
    this.#wanted = false;
    if (this.#holding) {
      this.status = 'paused';
      void this.#beat();
    }
    this.#video?.pause();
  }
  resume(): void {
    this.#did('play');
    this.#goOn();
  }
  #goOn(): void {
    this.#wanted = true;
    if (this.status === 'failed' || this.#gone) return this.retry();
    if (this.status === 'tuning') return;
    if (this.#holding) {
      this.status = 'waiting';
      return;
    }
    if (this.status === 'ended') {
      this.seek(this.live ? this.live.windowStart : 0);
      this.#forgive();
      this.status = 'paused';
    }
    // Paused for so long that this part has left the reel.
    if (this.live && this.position < this.live.windowStart) this.seek(this.live.windowStart + 2);
    if (this.#video && this.#engine) void this.#start(this.#video);
  }

  /**
   * Goes to a second of a film, or to a moment of live television (unix seconds). Asked again before it is there, the last one
   * counts. Says which end it ran into, if any: -1 the first moment there is, 1 the last.
   */
  seek(to: number): -1 | 0 | 1 {
    const s = this.session;
    if (!this.#video || !s || !this.#engine || this.tune) return 0;
    if (this.status === 'ended') this.status = 'paused';
    const live = this.live;
    // Without catch-up the reel is all there is.
    const first = !live ? 0 : live.catchup ? -Infinity : live.windowStart + 1;
    const last = !live
      ? Math.max(0, (this.duration || Infinity) - 0.5)
      : this.growing
        ? live.edge - this.#lag
        : (live.ends ?? live.edge) - 1;
    const now = performance.now();
    if (!this.#way || now - this.#way.at > ONE_WAY) this.#way = { from: this.position, at: now };
    this.#way.at = this.#askedAt = now;
    this.#following = false;
    this.#aim = Math.max(first, Math.min(to, last));
    this.position = this.#aim;
    this.seeking = true;
    this.#did('seek');
    this.#forgive();
    const { from } = this.#way;
    if (!live && from >= 30 && Math.abs(this.#aim - from) >= FAR) {
      this.slip = from;
      this.#regret = setTimeout(() => (this.slip = undefined), REGRET);
    }
    clearTimeout(this.#soon);
    if (this.reaching !== undefined) this.reaching = this.#aim;
    else if (!live) this.#soon = setTimeout(() => this.seeking && this.#awaits(this.position), CATCHING_UP);
    if (!this.#video.seeking || this.#holding) this.#go();
    return to < first ? -1 : to > last ? 1 : 0;
  }
  /** Back to where they were before they went far away. */
  regret = (): void => {
    const to = this.slip;
    if (to === undefined) return;
    this.#way = undefined;
    this.seek(to);
    this.#forgive();
  };
  /** It takes a moment: say where they are going, and show how it comes nearer. */
  #awaits(to: number): void {
    if (this.reaching === undefined) {
      clearInterval(this.#eager);
      this.#eager = setInterval(() => {
        if (this.reaching === undefined) clearInterval(this.#eager);
        else void this.#beat();
      }, 1200);
    }
    this.reaching = to;
  }
  /** The place is not in the list yet: the picture holds, and goes there by itself as soon as it is. */
  #reach(to: number): void {
    this.#awaits(to);
    this.#holding = true;
    if (!this.#video?.paused) this.#video?.pause();
    if (this.#wanted) this.status = 'waiting';
    clearTimeout(this.#slowly);
    this.catching = false;
  }
  /** Sends the element where the person is going. Called again when it has arrived somewhere they have left since. */
  #go(): void {
    const video = this.#video;
    const s = this.session;
    const to = this.#aim;
    if (!video || !s || !this.#engine || to === undefined) return;
    if (!s.live) {
      const n = video.seekable.length;
      // A list that is still being written: it goes there when it has grown that far.
      if (n && to > video.seekable.end(n - 1) + (this.#engine.length() === undefined ? -0.5 : 1))
        return this.#reach(to);
      this.#aim = undefined;
      video.currentTime = to;
      if (this.#holding) {
        this.#holding = false;
        if (this.#wanted) void this.#start(video);
      }
      return;
    }
    const at = this.#engine.media(to);
    if (at !== undefined) {
      this.#aim = undefined;
      clearTimeout(this.#far);
      video.currentTime = at;
      return;
    }
    // Not on this reel: the server opens it. That is a trip, so it waits until the pressing stops; and a replay that is
    // still coming in is given a moment to get there by itself.
    const soon = !this.growing && !!this.live && to > this.live.edge && to - this.live.edge < 60;
    clearTimeout(this.#far);
    this.#far = setTimeout(
      () => {
        this.#aim = undefined;
        void this.#goFar(s, to);
      },
      soon ? 8000 : 450,
    );
  }
  async #goFar(s: Session, start: number): Promise<void> {
    if (this.session !== s) return;
    const before = (this.#opening = this.#stood());
    const run = ++this.#run;
    const since = performance.now();
    const last = this.#report();
    this.#video?.pause();
    this.#posting = true;
    this.tune = { since, stage: 'opening', say: start < s.live!.edge ? 'Rewinding' : 'Skipping ahead', how: 'still' };
    this.status = 'tuning';
    this.#watch(run, since);
    try {
      const next = await api.seekLive(s.id, Math.floor(start), last);
      if (run === this.#run) await this.#open(next, run, since);
    } catch (err) {
      if (run !== this.#run || aborted(err)) return;
      clearTimeout(this.#deadline);
      if (err instanceof ConflictError) return this.#refused(err, before);
      // It is not there. What was on still is.
      this.#posting = false;
      this.tune = undefined;
      this.seeking = false;
      this.status = 'paused';
      this.#tick();
      notices.fail(err);
      if (this.#engine && this.#wanted) this.#goOn();
    }
  }

  /** From where they are, or from where they are going when they press faster than the picture follows. */
  skip(by: number): -1 | 0 | 1 {
    const to = (this.#aim ?? this.position) + by;
    // Tired of waiting: a step back goes to what is here, at once.
    if (by < 0 && this.reaching !== undefined && performance.now() - this.#askedAt > 1000)
      return this.seek(this.#nearest(to));
    return this.seek(to);
  }
  /** The last moment up to `to` that plays without waiting; where the picture stands when there is none. */
  #nearest(to: number): number {
    const video = this.#video;
    if (!video) return to;
    const parts = this.film?.complete ? [[0, 1]] : (this.film?.parts ?? []);
    const n = video.seekable.length;
    const listed = this.#engine?.length() !== undefined || !n ? Infinity : video.seekable.end(n - 1);
    let at = video.currentTime;
    for (const [a = 0, b = 0] of [...parts.map((p) => p.map((x) => x * this.duration)), ...this.buffered]) {
      const end = Math.min(b, listed) - 3;
      if (end > a && a <= to) at = Math.max(at > to ? 0 : at, Math.min(to, end));
    }
    return Math.max(0, at);
  }
  skipBack = () => this.skip(-person.prefs.skipBack);
  skipAhead = () => this.skip(person.prefs.skipAhead);
  /** The arrow keys: how far this press goes, a few seconds, and more while one is held. */
  step = (way: -1 | 1, repeat: boolean): number => this.#hold.step(way * 5, repeat, performance.now());
  toLive(): void {
    if (!this.live) return;
    if (!this.growing) {
      if (this.target)
        void this.play({ key: this.target.key }, { card: this.card, how: 'still', say: 'Returning to live' });
      return;
    }
    const edge = this.#engine?.edge();
    if (edge !== undefined && this.#video) {
      this.#aim = undefined;
      this.seeking = true;
      this.position = this.live.edge - this.#lag;
      this.#following = true;
      this.#video.currentTime = edge;
      this.#did('seek');
    }
    this.#goOn();
  }

  /** Up and down through the lineup. The name changes at once; the tune waits until the person stops pressing. */
  zap(by: number): void {
    const from = this.zapping ?? this.card;
    const list = this.lineup;
    let card: Card | undefined;
    if (list.length > 1) {
      const at = list.findIndex((c) => c.key === from?.key);
      card = list[(at + by + list.length * 2) % list.length];
    } else if (from) card = this.channels.near(from.key, by);
    if (!card && !this.zapping) card = by > 0 ? this.session?.next : this.session?.prev;
    if (!card) return;
    this.surf(card);
  }
  /** Shows a card as the one being opened and opens it a moment after the last press. */
  surf(card: Card): void {
    this.zapping = card;
    clearTimeout(this.#zap);
    this.#zap = setTimeout(() => {
      if (card.key === this.card?.key && this.status !== 'failed') {
        this.zapping = undefined; // went all the way round
        return;
      }
      void this.play(card.play ?? { key: card.key }, { card });
    }, ZAP_WAIT);
  }
  /** Tunes what was picked from a list over the picture: no waiting, but the picture stays. */
  tuneTo(card: Card): void {
    if (card.key === this.card?.key && this.status !== 'failed') return;
    this.zapping = card;
    void this.play(card.play ?? { key: card.key }, { card });
  }
  last(): void {
    const c = this.previous;
    if (c) this.tuneTo(c);
  }
  playNext = (): void => this.#beside(this.session?.next);
  playPrev = (): void => this.#beside(this.session?.prev);
  #beside(c: Card | undefined, again = false): void {
    if (c) void this.play(c.play ?? { key: c.key }, { card: c, how: this.#hasPicture() ? 'strip' : 'card', again });
  }
  /** On with what was offered: because somebody took it, or by itself. */
  goOn(taken: boolean): void {
    if (taken) this.#did('next');
    this.#beside(this.session?.next, !taken);
  }
  /** Another copy, or another quality, at the same place. */
  useSource(source: string, say = 'Switching'): void {
    if (!this.target) return;
    this.#safe = undefined;
    void this.play({ ...this.#here(), source }, { card: this.card, say });
  }
  useQuality(q: string, say = 'Switching'): void {
    this.quality = q;
    if (this.target && this.session) void this.play(this.#here(), { card: this.card, say });
  }

  // ---- sound, tracks, speed, windows ----

  setVolume(v: number): void {
    const to = Math.min(1, Math.max(0, v));
    this.volume = Math.round(to * 100) / 100;
    this.tapForSound = false;
    this.muted = to === 0;
    this.#sound();
  }
  toggleMute(): void {
    if (this.justHeard) return; // this very press turned it on
    if (this.tapForSound) this.muted = false;
    else this.muted = !this.muted;
    this.tapForSound = false;
    if (!this.muted && this.volume === 0) this.volume = 0.5;
    this.#sound();
  }
  #sound(): void {
    if (this.#video) {
      this.#video.volume = this.volume * this.#volumeNow;
      this.#video.muted = this.muted || this.tapForSound;
    }
    volumeKept.write({ volume: this.volume, muted: this.muted });
  }
  #fade(part: number): void {
    if (part === this.#volumeNow) return;
    this.#volumeNow = part;
    if (this.#video) this.#video.volume = this.volume * part;
  }
  /** Only from a press: browsers build the sound graph for nobody else. */
  async setNight(on: boolean): Promise<void> {
    if (!this.#video) return;
    const did = await this.#night.set(this.#video, on);
    if (!did) notices.say("Night mode doesn't work in this browser.", { kind: 'warn' });
    this.nightSound = did && on;
    night.on = this.nightSound;
  }

  setRate(r: number): void {
    this.rate = r;
    if (this.#video) this.#video.playbackRate = r;
  }
  setShape(s: Shape): void {
    this.shape = s;
    if (this.session) shapes.set(shapeKey(this.session.key), s === 'fit' ? undefined : s);
  }

  #trackKey = () => trackKey(person.profile?.id, this.session?.key ?? '');
  setAudio(id: number, chosen = true): void {
    this.audioNow = id;
    this.#engine?.setAudio(id);
    const t = this.audio.find((a) => a.id === id);
    if (!chosen || !t) return;
    this.#remember({ audio: { lang: t.lang, label: t.label } });
    this.#chose = { ...this.#chose, ...(t.lang ? { audio: t.lang } : {}) };
  }
  setText(id: number, chosen = true): void {
    this.textNow = id;
    this.#textAsked = true;
    if (id === OWN_TEXT) {
      this.#engine?.setText(-1);
      this.textTrack = { cues: this.#own?.cues ?? [] } as unknown as TextTrack; // only read from (cues.ts)
      return;
    }
    this.textTrack = this.#house.has(id) ? this.#houseTrack(id) : this.#engine?.setText(id);
    const t = this.text.find((x) => x.id === id);
    if (!chosen) return;
    this.#remember({ text: t ? { lang: t.lang, label: t.label } : null });
    this.#chose = { ...this.#chose, ...(t ? (t.lang ? { text: t.lang } : {}) : { text: 'off' }) };
  }
  setDelay(secs: number): void {
    this.textDelay = Math.round(Math.min(30, Math.max(-30, secs)) * 10) / 10;
    this.#remember({ delay: this.textDelay || undefined });
  }
  #remember(change: Parameters<typeof tracks.set>[1]): void {
    const key = this.#trackKey();
    tracks.set(key, { ...tracks.get(key), ...change });
  }
  #preferAudio(): void {
    const want = tracks.get(this.#trackKey())?.audio ?? spoken(this.session?.choice?.audio);
    // Nothing chosen for this one: the first language the person understands that is there.
    const hit = (want ? [want] : person.prefs.languages.map((lang) => ({ lang, label: '' })))
      .map((w) => best(this.audio, w))
      .find(Boolean);
    if (hit && hit.id !== this.audioNow) this.setAudio(hit.id, false);
  }
  /** What was chosen for this show; otherwise what the person prefers everywhere. */
  #preferText(): void {
    if (this.textNow === OWN_TEXT) return;
    if (this.textNow >= 0) {
      // Listed again with more in it. The one that is on may have been filled meanwhile.
      if (!this.#house.has(this.textNow)) this.textTrack = this.#engine?.setText(this.textNow) ?? this.textTrack;
      return;
    }
    if (this.#textAsked) return;
    let had = tracks.get(this.#trackKey())?.text;
    if (had === undefined) {
      // Chosen on another screen: the language is all that carries over.
      const there = this.session?.choice?.text;
      had = there === 'off' ? null : spoken(there);
    }
    if (had === null) return;
    if (had) {
      const hit = best(this.text, had);
      if (hit) return this.setText(hit.id, false);
    }
    const want = person.prefs.subtitles;
    if (want === 'off') return;
    const lang = want === 'auto' ? person.prefs.languages[0] : want;
    // Not one that holds only what is said in another language, when there is a whole one.
    const all = this.text.filter((t) => t.lang.slice(0, 2) === lang);
    const hit = all.find((t) => !/, forced$/.test(t.label)) ?? all[0];
    const spokenHere = (this.audio[this.audioNow]?.lang || this.session?.audio?.[0]?.lang || lang || '').slice(0, 2);
    const always = want !== 'auto' && person.prefs.subtitlesWhen !== 'foreign';
    if (hit && (always || !person.prefs.languages.includes(spokenHere))) this.setText(hit.id, false);
  }

  togglePip = async (): Promise<void> => {
    const v = this.#video as
      | (HTMLVideoElement & { webkitSetPresentationMode?: (m: string) => void; webkitPresentationMode?: string })
      | undefined;
    if (!v) return;
    try {
      if (document.pictureInPictureElement) await document.exitPictureInPicture();
      else if (v.requestPictureInPicture) await v.requestPictureInPicture();
      else
        v.webkitSetPresentationMode?.(
          v.webkitPresentationMode === 'picture-in-picture' ? 'inline' : 'picture-in-picture',
        );
    } catch (err) {
      if (!(err instanceof DOMException)) throw err;
      notices.say("This browser can't open picture in picture right now.", { kind: 'warn' });
    }
  };
  get canPip(): boolean {
    return document.pictureInPictureEnabled || !!(this.#video && 'webkitSetPresentationMode' in this.#video);
  }
  get canFull(): boolean {
    return fullscreen.can;
  }
  toggleFull = async (): Promise<void> => {
    try {
      await fullscreen.set(!fullscreen.on);
    } catch (err) {
      if (!(err instanceof TypeError) && !(err instanceof DOMException)) throw err;
      notices.say("This browser can't go full screen here.", { kind: 'warn' });
    }
  };
  async pickOther(): Promise<void> {
    try {
      await this.other.pick();
    } catch (err) {
      if (!(err instanceof DOMException)) throw err;
      if (err.name !== 'NotAllowedError' && err.name !== 'AbortError')
        notices.say('No device to send this to was found.', { kind: 'warn' });
    }
  }

  /** `<div {@attach player.asSlot}>`: the picture sits in this box while the player page is closed. */
  asSlot = (el: Element) => {
    const set = (list: HTMLElement[]) => {
      this.#slots = list;
      this.slot = list[list.length - 1];
    };
    set([...this.#slots, el as HTMLElement]);
    return () => set(this.#slots.filter((s) => s !== el));
  };

  /** The same for a page that keeps the picture beside what it shows: `{@attach player.asDock}`. */
  asDock = (el: Element) => {
    const drop = this.asSlot(el);
    this.docked = ++this.#docks > 0;
    return () => {
      drop();
      this.docked = --this.#docks > 0;
    };
  };

  // ---- the element ----

  /** Called once by the host with the one element, and the canvas that keeps its last picture. */
  adopt(video: HTMLVideoElement, canvas?: HTMLCanvasElement): () => void {
    this.#video = video;
    this.#canvas = canvas;
    this.#awake ??= new Awake();
    const had = volumeKept.read();
    if (had) {
      this.volume = had.volume;
      this.muted = had.muted;
    }
    this.volumeSettable = volumeIsOurs(video);
    this.#sound();
    void caps().then((c) => (this.nightPossible = NightSound.can(c.nativeHls)));

    const listen: [string, () => void][] = [
      ['timeupdate', () => this.#tick()],
      ['playing', () => this.#moved('playing')],
      ['pause', () => !video.ended && !this.tune && !this.#holding && this.#moved('paused')],
      ['waiting', () => this.status === 'playing' && this.#moved('waiting')],
      ['ended', () => this.#ended()],
      ['seeking', () => (this.seeking = true)],
      ['seeked', () => this.#seeked()],
      ['progress', () => this.#ranges()],
      ['durationchange', () => this.#grew()],
      ['resize', () => (this.facts = { ...this.facts, width: video.videoWidth, height: video.videoHeight })],
      ['enterpictureinpicture', () => this.#small(true)],
      ['leavepictureinpicture', () => this.#small(false)],
      ['volumechange', () => this.#heard()],
    ];
    for (const [name, fn] of listen) video.addEventListener(name, fn);

    const page: [EventTarget, string, (e: Event) => void][] = [
      [document, 'fullscreenchange', () => (this.isFull = fullscreen.on)],
      [document, 'webkitfullscreenchange', () => (this.isFull = fullscreen.on)],
      [document, 'visibilitychange', () => document.visibilityState === 'hidden' && this.#leaving(false)],
      [window, 'pagehide', () => this.#leaving(true)],
      [window, 'online', () => this.#back()],
      // Out of the browser's memory: the session ended when the page was left.
      [
        window,
        'pageshow',
        (e) => (e as PageTransitionEvent).persisted && this.#gone && this.session && this.#anew(true),
      ],
      // Any press is the one the browser was waiting for before it lets us make a sound.
      [window, 'click', () => this.#pressed()],
      [window, 'keydown', () => this.#pressed()],
      [window, 'pointermove', () => (this.#touched = true)],
      [window, 'pointerdown', () => (this.#touched = true)],
    ];
    for (const [on, name, fn] of page) on.addEventListener(name, fn, { passive: true, capture: true });
    const off = [
      events.on('stage', (e) => this.#stage(e.session, e.stage, e.say, e.trouble, e.usual)),
      events.on('stopped', (e) => this.#stopped(e)),
      events.on('back', () => this.#back()),
      // The house's subtitles of what plays changed, or one was fetched by itself.
      events.on('title', (e) => {
        if (this.session?.key.startsWith(e.key)) void readHouse(this).catch((err) => console.warn('subtitles', err));
      }),
      this.other.watch(video),
      followTurns(() => this.atPlayer && this.on),
    ];
    const facts = setInterval(() => this.#second(), 1000);
    return () => {
      for (const [name, fn] of listen) video.removeEventListener(name, fn);
      for (const [on, name, fn] of page) on.removeEventListener(name, fn, { capture: true });
      off.forEach((fn) => fn());
      clearInterval(facts);
      if (this.session && !this.#gone) this.#say(true); // another person signs in: this one's place is kept
      this.#clear();
      this.#video = undefined;
    };
  }

  /** The page is hidden or going away: the place is kept here and there. */
  #leaving(gone: boolean): void {
    if (!this.session || this.#gone) return;
    this.#keepLeft();
    this.#say(gone);
    if (gone) this.#gone = true; // if the page comes back from the browser's memory it asks again
  }
  #keepLeft(): void {
    const t = this.target;
    // While another is asked for, what was kept last is this one's place still.
    if (!t || !this.session || this.elsewhere) return;
    const live = !!this.session.live;
    keepLeft({
      target: { key: t.key, ...(t.source ? { source: t.source } : {}) },
      card: this.card,
      at: live && this.atEdge ? undefined : this.position,
      live,
      paused: !this.#wanted,
      quality: this.quality,
      rate: this.rate,
      when: Date.now(),
      acted: this.#last?.wall,
    });
  }
  /** Goes on where the page was before it was reloaded. */
  restore(left: Left): void {
    this.quality = left.quality;
    if (left.acted) this.#last = { at: performance.now(), wall: left.acted };
    void this.play(
      {
        ...left.target,
        ...(left.at === undefined ? {} : left.live ? { start: Math.floor(left.at) } : { at: left.at }),
      },
      { card: left.card, paused: left.paused, again: true },
    );
    this.setRate(left.rate);
  }

  #heardAt = -Infinity;
  /** The press being handled was spent on turning the sound on. */
  get justHeard(): boolean {
    return performance.now() - this.#heardAt < 80;
  }
  #pressed(): void {
    this.#touched = true;
    if (this.tapForSound) {
      this.tapForSound = false;
      this.#heardAt = performance.now();
      this.#sound();
    }
    // Asked for on an earlier visit; only now may the graph be built.
    if (this.nightSound && !this.#night.on && this.session) void this.setNight(true);
  }
  /** The house can be reached again. */
  #back(): void {
    if (this.status === 'failed' && this.failure?.code === 'lost') this.#anew(true);
  }

  #stage(id: string, stage: string, say: string, trouble?: Conflict, usual?: number): void {
    if (!this.tune || this.#retired.has(id)) return;
    if (this.#posting ? id === this.session?.id || stage === 'failed' : id !== this.session?.id) return;
    if (stage === 'failed') {
      this.#run++;
      this.#gone = true; // it is over there already
      this.#refused(
        trouble ? new ConflictError(trouble) : new ApiError(502, 'provider', say || NO_ANSWER),
        this.#opening ?? this.#stood(),
      );
      return;
    }
    const to = STAGES.indexOf(stage as TuneStage);
    const now = STAGES.indexOf(this.tune.stage);
    // With "picture" the house has it: the rest is between the house and this screen. Going back is another copy being tried.
    if (to < 0 || (to < now && stage !== 'opening')) return;
    if (stage === 'bytes') this.facts = { ...this.facts, toBytes: Math.round(performance.now() - this.tune.since) };
    this.tune = {
      ...this.tune,
      stage: stage as TuneStage,
      say: this.tune.how === 'still' ? this.tune.say : say,
      usual,
    };
  }
  /** Says whether it ended here what is on. */
  #stopped(e: Stopped): boolean {
    if (e.session !== this.session?.id || this.#gone) return false;
    // One thing is asked for through the end of what is on: what was sent here. A screen that agrees to go over to a
    // recording is sent to its channel, and only then hears that its picture was taken; halting there threw the answer
    // away, and the screen stood on a card while the server held the line for it. What somebody here pressed halts like
    // anything else: "A grown-up locked this" or "Sam turned it off" must not be lost to a press that was on its way.
    if (this.#posting && this.#sent && this.target?.key !== this.session.key) return false;
    const say = e.title.replace(/([^.])$/, '$1.');
    // The server leaves that sentence off the title and sends `saved` instead: the words of a title, which can be a
    // program's, say nothing about it.
    this.#halt('stopped', e.saved ? `${say} Your place is saved.` : say, e.resume, e.options);
    return true;
  }

  #moved(to: Status): void {
    if (this.tune || this.status === 'failed' || this.status === 'conflict' || this.status === 'idle') return;
    if (to === 'waiting' && this.#video && this.#video.readyState >= 3) return;
    this.status = to;
    clearTimeout(this.#slowly);
    if (to === 'playing' && this.#act?.kind === 'play') void this.#beat();
    if (to === 'waiting') this.#slowly = setTimeout(() => (this.catching = true), CATCHING_UP);
    else this.catching = false;
    this.#awake?.set(to === 'playing' || to === 'waiting');
    if (navigator.mediaSession) navigator.mediaSession.playbackState = to === 'paused' ? 'paused' : 'playing';
    if (to === 'paused') {
      this.#lastTick = 0;
      this.#following = false;
      void this.#beat();
    }
  }
  #ended(): void {
    if (this.tune) return;
    if (this.session?.live && this.growing) {
      // The reel stopped here. The server says why, or the next beat does.
      this.status = 'waiting';
      this.catching = true;
      return;
    }
    if (!this.session?.live) this.position = this.duration;
    this.status = 'ended';
    this.#awake?.set(false);
    void this.#beat();
    if (this.sleep.choice === 'end') this.sleep.tick(0);
    // In the small picture nobody is asked; the big one has its card.
    else if (!this.atPlayer && this.next && person.prefs.autoNext && !this.session?.nextNote) this.goOn(false);
  }
  #seeked(): void {
    if (this.#aim !== undefined) return this.#go();
    clearTimeout(this.#soon);
    this.reaching = undefined;
    this.seeking = false;
    this.#lastTick = 0;
    this.#tick();
    void this.#beat();
  }
  #heard(): void {
    const v = this.#video;
    if (!v || this.tapForSound || this.#volumeNow !== 1) return;
    this.volume = v.volume; // changed from the lock screen or a headset
    this.muted = v.muted;
  }
  /** The small window belongs to the browser: only it can draw subtitles there. */
  #small(on: boolean): void {
    this.pip = on;
    if (this.textTrack) this.textTrack.mode = on ? 'showing' : 'hidden';
  }

  #tick(): void {
    const v = this.#video;
    const s = this.session;
    if (!v || !s || this.tune) return;
    const now = performance.now();
    if (!v.paused && this.#lastTick) this.#watched += Math.min(1.5, (now - this.#lastTick) / 1000);
    this.#lastTick = v.paused ? 0 : now;
    if (!this.seeking && this.#aim === undefined) {
      if (s.live) {
        const wall = this.#engine?.wall(v.currentTime);
        if (wall !== undefined) this.position = wall;
      } else {
        this.position = v.currentTime;
        mediaPlace(this.duration, this.position, this.rate);
      }
    }
    if (s.live) this.#edge();
    if (this.#following && this.live && !this.seeking) {
      const behind = this.live.edge - this.position;
      if (behind < FOLLOWS) this.#lag = Math.max(0, behind);
      else this.#following = false; // it stalled so often that this is not live any more
    }
    this.#ranges();
  }
  /** Live goes on whether or not anything is playing. */
  #edge(): void {
    if (!this.live || !this.growing) return;
    const now = performance.now();
    const by = (now - this.#edgeAt) / 1000;
    if (by < 1) return;
    this.#edgeAt = now;
    this.live = { ...this.live, edge: this.live.edge + by };
  }
  #ranges(): void {
    const v = this.#video;
    if (!v) return;
    const out: [number, number][] = [];
    const held = v.buffered; // as it is now: asked for again, it may have fewer parts
    for (let i = 0; i < held.length; i++) {
      const a = held.start(i);
      const b = held.end(i);
      if (!this.session?.live) out.push([a, b]);
      else {
        const wa = this.#engine?.wall(a);
        if (wa !== undefined) out.push([wa, wa + (b - a)]);
      }
    }
    this.buffered = out;
  }
  #ahead(): number {
    const v = this.#video;
    if (!v) return 0;
    const held = v.buffered;
    for (let i = 0; i < held.length; i++)
      if (held.start(i) <= v.currentTime + 0.5 && held.end(i) > v.currentTime) return held.end(i) - v.currentTime;
    return 0;
  }

  #frames = 0;
  #framesAt = 0;
  #second(): void {
    const v = this.#video;
    if (!v || !this.session) return;
    if (v.paused) this.#edge();
    if (this.status === 'playing')
      this.sleep.tick(
        this.isLive ? this.program && this.program.e - this.position : (this.duration - v.currentTime) / this.rate,
      );
    const q = v.getVideoPlaybackQuality?.();
    const now = performance.now();
    const shown = q?.totalVideoFrames ?? 0;
    const fps = this.#framesAt && shown > this.#frames ? ((shown - this.#frames) * 1000) / (now - this.#framesAt) : 0;
    this.#frames = shown;
    this.#framesAt = now;
    this.facts = {
      ...this.facts,
      width: v.videoWidth,
      height: v.videoHeight,
      fps: v.paused ? this.facts.fps : Math.round(fps * 10) / 10,
      speed: this.#engine?.speed(),
      ahead: this.#ahead(),
      dropped: q?.droppedVideoFrames ?? 0,
      shown,
    };
  }

  // ---- telling the server ----

  #report(): Beat {
    const dropped = this.#video?.getVideoPlaybackQuality?.().droppedVideoFrames ?? 0;
    const b: Beat = {
      seq: ++this.#seq,
      pos: this.position,
      state:
        this.status === 'waiting' || this.status === 'tuning'
          ? 'buffering'
          : this.status === 'ended'
            ? 'ended'
            : this.status === 'paused' || this.status === 'conflict' // its picture waits under the question
              ? 'paused'
              : 'playing',
      played: Math.round(this.#watched * 10) / 10,
      ahead: Math.round(this.#ahead() * 10) / 10,
      drops: Math.max(0, dropped - this.#dropped),
      ...(this.#touched ? { touch: true } : {}),
      ...(this.#act ? { act: this.#act.kind, ago: Math.round(this.#since(this.#act) * 100) / 100 } : {}),
      key: this.session?.key ?? '',
      ...(this.#chose ? { chose: this.#chose } : {}),
    };
    this.#watched = 0;
    this.#dropped = dropped;
    this.#touched = false;
    this.#chose = undefined;
    return b;
  }
  async #beat(): Promise<void> {
    const s = this.session;
    if (!s || this.#gone || this.tune) return;
    const run = this.#run;
    this.#keepLeft();
    const act = this.#act;
    const b = this.#report();
    try {
      const r = await api.beat(s.id, b);
      if (run !== this.#run) return;
      if (this.#act === act) this.#act = undefined; // heard; until then it is told again, with how long ago it was
      if (!r.ok) {
        if (r.stopped) this.#stopped(r.stopped);
        else this.#revive('gone');
        return;
      }
      if (r.live) {
        this.live = listed(r.live);
        this.#edgeAt = performance.now();
        const c = r.live.comes;
        if (c && this.session && (c.line !== this.session.line || c.here !== this.session.here))
          this.session = { ...this.session, ...c, here: c.here };
      }
      if (r.fetch) this.film = r.fetch;
    } catch (err) {
      if (aborted(err)) return;
      if (!(err instanceof ApiError)) throw err;
      if (run !== this.#run) return; // something else is being opened: that ended it
      this.#watched += b.played; // counted again next time
      if (b.chose) this.#chose = { ...b.chose, ...this.#chose };
      if (err.status === 404 || err.status === 410) this.#revive('gone');
    }
  }
  /** Without waiting for an answer: the page may be gone before one comes. */
  #say(end: boolean): void {
    const s = this.session;
    if (!s) return;
    const b = this.#report();
    if (!beacon(s.id, b, end))
      void (end ? api.stop(s.id, { keepalive: true }) : api.beat(s.id, b, { keepalive: true })).catch(() => undefined); // the server times it out
  }

  /** The lock screen, the keyboard's play key, a headset. Called again when another program begins. */
  describe(): void {
    const s = this.session;
    if (!s) return;
    const many = this.lineup.length > 1 || this.channels.total > 1;
    mediaSession(
      // Of a recording that goes by its channel the second line is its hour, as everywhere.
      { ...s.card, sub: subOf(s.card, clock.minute, person.prefs.clock24) },
      this.program?.t,
      {
        play: () => this.resume(),
        pause: () => this.pause(),
        back: this.skipBack,
        ahead: this.skipAhead,
        seek: (to) => this.seek(to),
        next: () => (s.live ? this.zap(1) : this.playNext()),
        prev: () => (s.live ? this.zap(-1) : this.playPrev()),
        stop: () => void this.stop(),
      },
      {
        next: !!s.next || (!!s.live && many),
        prev: !!s.prev || (!!s.live && many),
        live: !!s.live,
        pip: this.canPip ? () => void this.togglePip() : undefined,
      },
    );
  }
}

const spoken = (lang: string | undefined) => (lang ? { lang, label: '' } : undefined);
const isChannel = (c: Card) => c.kind === 'channel' || c.kind === 'event';
const showOf = (key: string | undefined) => (key?.startsWith('s:') ? key.split('/')[0] : key);
const sameShow = (a: string | undefined, b: string) => a !== undefined && showOf(a) === showOf(b);
/** Without what is on. */
const bare = ({ on: _, ...c }: Card): Card => c;
/** A shape belongs to a channel, or to all of a show. */
const shapeKey = (key: string) => showOf(key) ?? key;
const sentence = (title: string, body?: string) => (body ? `${title.replace(/\.?$/, '.')} ${body}` : title);

/** The track that was chosen before, in a file that numbers and names its tracks in its own way. */
function best(list: Choice[], want: { lang: string; label: string }): Choice | undefined {
  return (
    list.find((t) => t.label === want.label && t.lang === want.lang) ??
    list.find((t) => t.label === want.label) ??
    (want.lang ? list.find((t) => t.lang.slice(0, 2) === want.lang.slice(0, 2)) : undefined)
  );
}

export const player = new Player();

// What zapping and the list over the picture hold of other channels goes with everything else (a lock that shut, another
// person): the names of programs are asked for again.
keepsItself(
  'lineup',
  () => undefined,
  () => {
    player.lineup = player.lineup.map(bare);
    if (player.previous) player.previous = bare(player.previous);
    player.channels.refresh();
  },
);
