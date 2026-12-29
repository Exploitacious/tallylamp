import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Beat, Conflict, PlayRequest, Session } from '../api/types';
import type { EngineEvents } from './engine';

/*
 * What must not break (AGENTS.md, T2): a place is never lost, whatever ends the playing. The server, the engine and the video
 * element are stand-ins; the rules under test are the player's own.
 */
const h = vi.hoisted(() => ({
  play: vi.fn(),
  beat: vi.fn(),
  stop: vi.fn(),
  beacons: [] as { id: string; beat: Beat; end: boolean }[],
  engine: undefined as EngineEvents | undefined,
  /** How long the engine knows it to be; undefined while its list grows. */
  long: undefined as number | undefined,
  destroyed: 0,
  told: new Map<string, (data: unknown) => void>(),
}));

vi.mock('../api/client', async (load) => {
  const real = await load<typeof import('../api/client')>();
  return { ...real, api: { ...real.api, play: h.play, beat: h.beat, stop: h.stop } };
});
vi.mock('./beacon', () => ({
  beacon: (id: string, beat: Beat, end: boolean) => {
    h.beacons.push({ id, beat, end });
    return true;
  },
}));
vi.mock('../api/events.svelte', () => ({
  events: {
    on: (name: string, fn: (data: unknown) => void) => {
      h.told.set(name, fn);
      return () => h.told.delete(name);
    },
  },
}));
vi.mock('../api/caps', () => ({ caps: async () => ({ nativeHls: true, mse: true }) }));
vi.mock('./engine', () => ({
  nativeEngine: (_v: unknown, _s: unknown, on: EngineEvents) => {
    h.engine = on;
    return {
      wall: (at: number) => 1_800_000_000 + at,
      media: () => undefined,
      length: () => h.long,
      edge: () => undefined,
      setAudio() {},
      setText() {},
      speed: () => undefined,
      destroy: () => h.destroyed++,
    };
  },
}));

const { player } = await import('./player.svelte');
const { notices } = await import('../api');
const { api, ApiError, ConflictError } = await import('../api/client');

const film = (id: string, more: Partial<Session> = {}): Session => ({
  id,
  key: 'm:dune-2021',
  kind: 'film',
  mode: 'file',
  url: `m/${id}/file`,
  card: { key: 'm:dune-2021', kind: 'film', title: 'Dune' },
  start: 0,
  duration: 6000,
  quality: { measured: true },
  path: 'as is',
  ...more,
});

const sheet = (options: Conflict['options'], title = 'Mila is watching'): Conflict => ({
  id: 'q1',
  title,
  body: '',
  holder: { state: 'busy', say: '' },
  options,
});

/** Enough of a video element: a clock we can set and a frame we can show. */
class Screen extends EventTarget {
  currentTime = 0;
  duration = 6000;
  paused = true;
  ended = false;
  volume = 1;
  muted = false;
  playbackRate = 1;
  readyState = 4;
  seeking = false;
  videoWidth = 640;
  videoHeight = 360;
  buffered = { length: 0, start: () => 0, end: () => 0 };
  seekable = { length: 0, start: () => 0, end: () => 0 };
  frames: (() => void)[] = [];
  play = async () => {
    this.paused = false;
    this.dispatchEvent(new Event('playing'));
  };
  pause = () => {
    if (this.paused) return;
    this.paused = true;
    this.dispatchEvent(new Event('pause'));
  };
  requestVideoFrameCallback = (fn: () => void) => this.frames.push(fn);
  at(seconds: number) {
    this.currentTime = seconds;
    this.dispatchEvent(new Event('timeupdate'));
  }
  show() {
    this.dispatchEvent(new Event('loadedmetadata'));
    this.frames.splice(0).forEach((fn) => fn());
  }
}
let screen: Screen;
let release: () => void;
const settle = () => vi.advanceTimersByTimeAsync(20);

async function watching(id = 's1', at = 1200) {
  h.play.mockResolvedValueOnce(film(id));
  void player.play({ key: 'm:dune-2021' });
  await settle();
  screen.show();
  await settle();
  screen.at(at);
}

beforeEach(() => {
  vi.useFakeTimers();
  h.play.mockReset();
  h.beat.mockReset().mockResolvedValue({ ok: true });
  h.stop.mockReset().mockResolvedValue(undefined);
  h.beacons.length = 0;
  h.destroyed = 0;
  h.long = 6000;
  screen = new Screen();
  release = player.adopt(screen as unknown as HTMLVideoElement);
});
afterEach(() => {
  release();
  vi.useRealTimers();
});

describe('a place is never lost', () => {
  it('goes with the last word when it is stopped', async () => {
    await watching();
    await player.stop();
    expect(h.beacons.at(-1)).toMatchObject({ id: 's1', end: true, beat: { pos: 1200 } });
    expect(player.status).toBe('idle');
  });
  it('is said before something else is opened', async () => {
    await watching();
    h.play.mockResolvedValueOnce(film('s2'));
    void player.play({ key: 'c:us:cnn' });
    await settle();
    expect(last()).toMatchObject({ replace: 's1', last: { pos: 1200, key: 'm:dune-2021' } });
    expect(last().again).toBeUndefined();
  });
  it('is said when the page goes away', async () => {
    await watching();
    dispatchEvent(new Event('pagehide'));
    expect(h.beacons.at(-1)).toMatchObject({ end: true, beat: { pos: 1200 } });
  });
  it('is where a fresh session starts when the engine gives up, once', async () => {
    await watching();
    h.play.mockResolvedValueOnce(film('s2'));
    h.engine!.dead('network');
    await settle();
    expect((h.play.mock.calls[1]![0] as PlayRequest).target).toMatchObject({ key: 'm:dune-2021', at: 1200 });
    screen.show();
    await settle();
    screen.at(1210);
    h.engine!.dead('network');
    await settle();
    expect(h.play).toHaveBeenCalledTimes(2);
    expect(player.failure).toMatchObject({ code: 'lost', opening: false });
    h.play.mockResolvedValueOnce(film('s3'));
    player.retry();
    await settle();
    expect((h.play.mock.calls[2]![0] as PlayRequest).target.at).toBe(1210);
  });
  it('is asked for again when the server let a paused session go', async () => {
    await watching();
    player.pause();
    h.beat.mockRejectedValue(new ApiError(410, 'gone', 'This is no longer playing.'));
    await vi.advanceTimersByTimeAsync(5100);
    expect(h.play).toHaveBeenCalledTimes(1);
    h.play.mockResolvedValueOnce(film('s2'));
    player.resume();
    await settle();
    expect((h.play.mock.calls[1]![0] as PlayRequest).target.at).toBe(1200);
  });
});

describe('the way back to the channel before', () => {
  const channel = (n: string) => ({ key: `c:us:${n}`, kind: 'channel', title: n });
  const on = (c: { key: string; kind: string; title: string }): Session =>
    film('s-' + c.key, { key: c.key, kind: 'channel', card: c });
  async function plays(c: { key: string; kind: string; title: string }) {
    h.play.mockResolvedValueOnce(c.kind === 'channel' ? on(c) : film('s-film'));
    void player.play({ key: c.key }, { card: c });
    await settle();
    screen.show();
    await settle();
  }
  it('is offered from one channel to the next, and not over a movie or after Stop', async () => {
    await plays(channel('news'));
    await plays(channel('food'));
    expect([player.previous?.title, player.changedAt > 0]).toEqual(['news', true]);
    await player.stop();
    await plays({ key: 'm:dune-2021', kind: 'film', title: 'Dune' });
    expect(player.changedAt).toBeLessThan(0);
    await plays(channel('food'));
    expect(player.changedAt, 'a movie was on, and no channel was left').toBeLessThan(0);
    await plays({ key: 'm:dune-2021', kind: 'film', title: 'Dune' });
    expect(player.changedAt, 'from a channel to a movie').toBeLessThan(0);
  });
});

describe('waiting', () => {
  const never = (_r: unknown, o: { signal: AbortSignal }) =>
    new Promise((_ok, no) => o.signal.addEventListener('abort', () => no(new DOMException('', 'AbortError'))));

  it('blames the provider only when the house says so', async () => {
    h.play.mockImplementationOnce(never);
    void player.play({ key: 'c:us:cnn' });
    await vi.advanceTimersByTimeAsync(34_100);
    expect(player.failure).toMatchObject({ code: 'no_answer', opening: true });

    h.play.mockResolvedValueOnce(film('s0'));
    h.beat.mockRejectedValueOnce(new Error('offline'));
    void player.play({ key: 'c:us:abc' });
    await vi.advanceTimersByTimeAsync(34_100);
    expect(player.failure).toMatchObject({ code: 'lost' });
  });
  it('gives a slow screen more time, and its own words', async () => {
    h.play.mockResolvedValueOnce(film('s1'));
    h.beat.mockResolvedValue({ ok: true, fetch: { source: 'movie:1' } }); // the house has the picture
    void player.play({ key: 'm:film-2020' });
    await vi.advanceTimersByTimeAsync(45_000);
    expect(player.failure).toBeUndefined();
    expect(player.tune).toMatchObject({ stage: 'picture' });
    await vi.advanceTimersByTimeAsync(36_000);
    expect(player.failure).toMatchObject({ code: 'no_picture' });
  });
  it('tunes once after a run of presses', async () => {
    await watching();
    const card = (n: number) => ({ key: `c:us:${n}`, kind: 'channel', title: String(n) });
    player.lineup = [1, 2, 3, 4].map(card);
    h.play.mockResolvedValue(film('s2'));
    player.zap(1);
    player.zap(1);
    player.zap(1);
    expect(player.zapping?.key).toBe('c:us:3');
    await vi.advanceTimersByTimeAsync(400);
    expect(h.play).toHaveBeenCalledTimes(2);
    expect((h.play.mock.calls[1]![0] as PlayRequest).target.key).toBe('c:us:3');
    player.lineup = [];
  });
});

describe('someone else has the line', () => {
  it('asks, and goes on with what was playing when the question is closed', async () => {
    await watching();
    h.play.mockRejectedValueOnce(new ConflictError(sheet([{ id: 'join', label: 'Watch it too' }])));
    void player.play({ key: 'c:us:cnn' });
    await settle();
    expect(player.status).toBe('conflict');
    expect(h.destroyed).toBe(0);
    player.dismissConflict();
    await settle();
    expect(player.status).toBe('playing');
    expect(player.card?.key).toBe('m:dune-2021');
  });
});

const last = () => h.play.mock.calls.at(-1)![0] as PlayRequest;

describe('a picture that will not decode', () => {
  it('is asked for again converted, at the same place, and only then given up', async () => {
    await watching();
    h.play.mockResolvedValueOnce(film('s2'));
    h.engine!.dead('media');
    await settle();
    expect(last()).toMatchObject({ safe: true, target: { key: 'm:dune-2021', at: 1200 } });
    expect(player.tune).toMatchObject({ how: 'still' });
    screen.show();
    await settle();
    h.engine!.dead('media');
    await settle();
    expect(player.failure?.code).toBe('broken');
    expect(h.play).toHaveBeenCalledTimes(2);
    // Another copy is a new chance for the picture as it is.
    h.play.mockResolvedValueOnce(film('s3'));
    player.useSource('movie:2');
    await settle();
    expect(last().safe).toBeUndefined();
    expect(last().target).toMatchObject({ source: 'movie:2', at: 1200 });
  });
});

describe('a program that is still on, from the archive', () => {
  it('is not live, however little is missing', async () => {
    const now = Math.floor(Date.now() / 1000);
    const live = { windowStart: now - 1300, edge: now - 60, now, catchup: 3, programs: [] };
    h.play.mockResolvedValueOnce({ ...film('a1'), key: 'c:us:abc', kind: 'catchup', start: 5, live });
    void player.play({ key: 'c:us:abc', start: now - 1300 });
    await settle();
    screen.show();
    await settle();
    expect(player.growing).toBe(false);
    expect(player.atEdge).toBe(false);
    await player.stop();
  });
});

describe('what the server hears', () => {
  it('stays stopped when somebody stopped it, also if this screen did not hear of it', async () => {
    await watching();
    const asked = h.play.mock.calls.length;
    h.beat.mockResolvedValue({
      ok: false,
      stopped: { session: player.session!.id, title: 'Sam turned it off', saved: true },
    });
    await vi.advanceTimersByTimeAsync(6_000);
    expect(player.session).toBeUndefined(); // the small picture goes, and a notice says who it was
    expect(h.play).toHaveBeenCalledTimes(asked);
  });
  it('says the place is saved by the field, whatever words the title has', async () => {
    await watching();
    const said = vi.spyOn(notices, 'say');
    h.told.get('stopped')!({
      session: player.session!.id,
      title: 'Theo switched to a show about money saved',
      saved: true,
    });
    expect(said.mock.calls[0]?.[0]).toBe('Theo switched to a show about money saved. Your place is saved.');
    said.mockRestore();
  });
  // A screen that agreed to go over to a recording is sent there, and then told that what it was playing has ended. The
  // second word arrives while the first is being asked for: it is about what is being left, and must not stop what comes.
  const next = () =>
    film('s2', { key: 'm:arrival-2016', card: { key: 'm:arrival-2016', kind: 'film', title: 'Arrival' } });
  const ended = { session: 's1', title: 'Recording Dune now', saved: true };
  /** Something else is asked for over what is on, and not answered until `answer` is called. */
  async function asking(how: { sent?: boolean }) {
    await watching();
    let answer!: (s: Session) => void;
    h.play.mockReturnValueOnce(new Promise<Session>((done) => (answer = done)));
    void player.play({ key: 'm:arrival-2016' }, how);
    await settle();
    return () => answer(next());
  }
  it('does not stop what was sent here when the old one is said to have ended', async () => {
    const answer = await asking({ sent: true });
    h.told.get('stopped')!(ended);
    answer();
    await settle();
    screen.show();
    await settle();
    expect(player.failure).toBeUndefined();
    expect(player.session?.id).toBe('s2');
  });
  it('stops, also while somebody here has pressed for something else', async () => {
    const answer = await asking({});
    h.told.get('stopped')!({ session: 's1', title: 'A grown-up locked this', saved: true });
    answer();
    await settle();
    expect(player.status).toBe('idle');
    expect(player.session).toBeUndefined();
  });
  // The answer to what was asked for is thrown away then. Given up, the server opens nothing for it, and holds no line
  // for a screen that will never play it (internal/app/playback_givenup_test.go).
  it.each([false, true])('gives up what it has asked for when that stops it, on the player page: %s', async (at) => {
    await asking({});
    player.atPlayer = at;
    const sent = h.play.mock.calls.at(-1)![1] as { signal: AbortSignal };
    expect(sent.signal.aborted).toBe(false);
    h.told.get('stopped')!({ session: 's1', title: 'A grown-up locked this', saved: true });
    expect(sent.signal.aborted).toBe(true);
    player.atPlayer = false;
  });
  // The watchdog asks the house about the old session while the new one is being asked for.
  it('still ends the wait for what was sent here, when the old one is found to have ended', async () => {
    await asking({ sent: true });
    h.beat.mockResolvedValue({ ok: false, stopped: ended });
    await vi.advanceTimersByTimeAsync(35_000);
    expect(player.tune).toBeUndefined();
    expect(player.failure?.code).toBe('no_answer');
  });
  it('is numbered, says when somebody is there, and an ended session is opened again', async () => {
    await watching();
    await vi.advanceTimersByTimeAsync(5100);
    dispatchEvent(new Event('pointermove'));
    await vi.advanceTimersByTimeAsync(5000);
    const beats = h.beat.mock.calls.map((c) => c[1] as Beat);
    expect(beats.map((b) => b.seq)).toEqual(beats.map((_, i) => beats[0]!.seq + i));
    expect(beats.at(-2)!.touch).toBeUndefined();
    expect(beats.at(-1)!.touch).toBe(true);
    h.beat.mockResolvedValue({ ok: false });
    h.play.mockResolvedValueOnce(film('s2'));
    await vi.advanceTimersByTimeAsync(5000);
    expect(last().target).toMatchObject({ at: 1200 });
  });
});

describe('a tune that fails after it was granted', () => {
  let id = 0;
  const failed = (trouble: Conflict) =>
    h.told.get('stage')!({ session: `t${id}`, stage: 'failed', ms: 1, say: trouble.title, trouble });
  const opening = async () => {
    h.play.mockResolvedValueOnce(film(`t${++id}`));
    void player.play({ key: 'c:us:cnn' });
    await settle();
  };
  it('is a sentence when only trying again is left', async () => {
    await opening();
    failed(sheet([{ id: 'again', label: 'Try again' }], "The provider isn't answering."));
    expect(player.failure).toMatchObject({ code: 'provider', say: "The provider isn't answering.", opening: true });
    expect(player.conflict).toBeUndefined();
  });
  it('is the sheet when somebody has the line', async () => {
    await opening();
    failed(sheet([{ id: 'join', label: 'Watch ESPN too' }]));
    expect(player.status).toBe('conflict');
    expect(player.failure).toBeUndefined();
  });
});

describe('asking somebody for the line', () => {
  it('keeps the sheet while they think, and what was on through all of it', async () => {
    await watching();
    h.play.mockRejectedValueOnce(new ConflictError(sheet([{ id: 'ask', label: 'Ask to switch' }])));
    void player.play({ key: 'c:us:cnn' }, { card: { key: 'c:us:cnn', kind: 'channel', title: 'CNN' } });
    await settle();
    let refuse: (err: unknown) => void = () => undefined;
    h.play.mockImplementationOnce(() => new Promise((_ok, no) => (refuse = no)));
    player.choose(player.conflict!.options[0]!);
    await settle();
    expect(last()).toMatchObject({ choice: 'ask', conflict: 'q1' });
    expect([player.status, player.conflict?.title, player.asking !== undefined]).toEqual([
      'conflict',
      'Mila is watching',
      true,
    ]);
    refuse(new ConflictError(sheet([{ id: 'join', label: 'Watch it too' }], 'Mila is still watching.')));
    await settle();
    expect([player.conflict?.title, player.asking]).toEqual(['Mila is still watching.', undefined]);
    player.dismissConflict();
    await settle();
    expect([player.status, player.card?.key, player.session?.id]).toEqual(['playing', 'm:dune-2021', 's1']);
  });
});

describe('whose place it is', () => {
  const heard = () => h.beat.mock.calls.map((c) => c[1] as Beat);
  it('says what somebody did until it was heard, and how long ago that was', async () => {
    await watching();
    await vi.advanceTimersByTimeAsync(5100);
    expect(heard().at(-1)!.act).toBeUndefined();
    h.beat.mockRejectedValue(new ApiError(0, 'offline', 'No house.'));
    player.pause();
    await vi.advanceTimersByTimeAsync(20_000);
    expect(heard().at(-1)).toMatchObject({ act: 'pause', state: 'paused' });
    expect(heard().at(-1)!.ago).toBeGreaterThan(14);
    h.beat.mockResolvedValue({ ok: true });
    await vi.advanceTimersByTimeAsync(10_000);
    expect(heard().at(-2)!.act).toBe('pause');
    expect(heard().at(-1)!.act).toBeUndefined();
  });
  it('does not take what the browser does for somebody', async () => {
    await watching();
    screen.pause(); // a phone call, a headset that came off
    await settle();
    expect(heard().at(-1)).toMatchObject({ state: 'paused' });
    expect(heard().at(-1)!.act).toBeUndefined();
    player.resume();
    await settle();
    expect(heard().at(-1)).toMatchObject({ act: 'play', state: 'playing' });
  });
  it('says when it goes on by itself: a lost session, a reload, the next episode', async () => {
    await watching();
    h.play.mockResolvedValueOnce(film('s2'));
    await vi.advanceTimersByTimeAsync(7000);
    h.engine!.dead('network');
    await settle();
    expect(last().again).toBe(true);
    expect(last().ago).toBeGreaterThan(6.9);
    screen.show();
    await settle();
    h.play.mockResolvedValue(film('s3', { next: { key: 's:x/1/2', kind: 'episode', title: 'X' } }));
    player.retry();
    await settle();
    expect(last().again).toBeUndefined();
    screen.show();
    await settle();
    player.goOn(true);
    await settle();
    expect(last()).toMatchObject({ target: { key: 's:x/1/2' }, last: { act: 'next' } });
    expect(last().again).toBeUndefined();
    screen.show();
    await settle();
    player.goOn(false);
    await settle();
    expect(last().again).toBe(true);
    expect(last().last!.act).toBeUndefined();
  });
});

describe('a film that is still arriving', () => {
  const arriving = async (upTo: number) => {
    h.long = undefined;
    await watching('s1', 4);
    grows(upTo);
  };
  const grows = (upTo: number, whole = false) => {
    screen.seekable = { length: 1, start: () => 0, end: () => upTo };
    screen.duration = upTo;
    if (whole) h.long = upTo;
    screen.dispatchEvent(new Event('durationchange'));
    h.engine!.grew();
  };
  it('keeps its running time, and where somebody wants to go until it is there', async () => {
    await arriving(8);
    expect(player.duration).toBe(6000);
    player.skip(30);
    player.skip(30);
    player.skip(30);
    expect([player.position, player.reaching, player.status]).toEqual([94, 94, 'waiting']);
    expect(screen.currentTime).toBe(4);
    grows(40);
    expect([player.position, screen.currentTime]).toEqual([94, 4]);
    grows(6000, true);
    expect([screen.currentTime, screen.paused]).toEqual([94, false]);
    screen.dispatchEvent(new Event('seeked'));
    expect(player.reaching).toBeUndefined();
  });
  it('goes back to what is here when somebody has had enough of waiting', async () => {
    await arriving(20);
    screen.buffered = { length: 1, start: () => 0, end: () => 18 };
    screen.dispatchEvent(new Event('progress'));
    player.skip(300);
    player.skip(-10); // a correction, right after
    expect(player.position).toBe(294);
    await vi.advanceTimersByTimeAsync(1500);
    player.skip(-10);
    expect([player.position, screen.currentTime]).toEqual([15, 15]);
  });
  it('can be paused on the way', async () => {
    await arriving(8);
    player.skip(300);
    player.pause();
    expect(player.status).toBe('paused');
    grows(6000, true);
    expect([screen.currentTime, screen.paused]).toEqual([304, true]);
  });
});

describe('a slip of the finger', () => {
  it('has a way back for a while, to where they were before all of it', async () => {
    await watching('s1', 1200);
    for (let i = 0; i < 6; i++) {
      player.skip(30);
      screen.dispatchEvent(new Event('seeked'));
    }
    expect(player.slip).toBe(1200);
    player.regret();
    expect([player.position, player.slip]).toEqual([1200, undefined]);
    screen.dispatchEvent(new Event('seeked'));
    await vi.advanceTimersByTimeAsync(5000);
    player.skip(30);
    expect(player.slip).toBeUndefined();
    player.skip(1000);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(player.slip).toBeUndefined();
  });
});

describe('moving around', () => {
  it('adds up presses that come before the picture has arrived', async () => {
    await watching('s1', 1000);
    screen.seeking = true; // it is on its way to the first one
    player.skip(30);
    player.skip(30);
    player.skip(30);
    expect(player.position).toBe(1090);
    screen.seeking = false;
    screen.dispatchEvent(new Event('seeked'));
    expect(screen.currentTime).toBe(1090);
  });
  it('comes back to what is on instead of opening it again', async () => {
    await watching();
    player.pause();
    void player.play({ key: 'm:dune-2021' });
    await settle();
    expect(h.play).toHaveBeenCalledTimes(1);
    expect(player.status).toBe('playing');
  });
});

describe('a channel without listings', () => {
  const channel = (id: string, programs: unknown): Session => ({
    ...film(id),
    key: 'e:harbor-ashford',
    kind: 'event',
    mode: 'live',
    card: { key: 'e:harbor-ashford', kind: 'event', title: 'Harbor City at Ashford' },
    start: 0,
    duration: 0,
    live: {
      windowStart: 1_800_000_000,
      edge: 1_800_000_600,
      ...(programs === 'missing' ? {} : { programs }),
    } as Session['live'],
  });
  const one = { t: 'The game', s: 1_799_999_000, e: 1_800_003_000 };

  it.each([
    ['no list', 'missing', undefined],
    ['null', null, undefined],
    ['an empty list', [], undefined],
    ['a list', [one], 'The game'],
  ])('plays with %s, again and again', async (_, programs, title) => {
    for (const id of ['s1', 's2']) {
      h.play.mockResolvedValueOnce(channel(id, programs));
      void player.play({ key: 'e:harbor-ashford' });
      await settle();
      screen.show();
      await settle();
      expect(player.live?.programs.length).toBe(title ? 1 : 0);
      expect(player.program?.t).toBe(title);
      expect(player.failure).toBeUndefined();
      await player.stop();
    }
  });

  it('keeps an empty list when a beat brings none', async () => {
    h.play.mockResolvedValueOnce(channel('s1', null));
    void player.play({ key: 'e:harbor-ashford' });
    await settle();
    screen.show();
    await settle();
    h.beat.mockResolvedValue({ ok: true, live: { windowStart: 1_800_000_000, edge: 1_800_000_900, programs: null } });
    screen.pause();
    await vi.advanceTimersByTimeAsync(6000);
    expect(player.live?.edge).toBeGreaterThanOrEqual(1_800_000_900);
    expect(player.program).toBeUndefined();
  });
});

describe('a button on a sentence that has grown old', () => {
  const offers = (words: string) => notices.items.some((n) => n.action?.label === words);
  afterEach(() => void (notices.items = []));

  it('"Resume" goes once something else is asked for here', async () => {
    await watching();
    h.told.get('stopped')!({ session: player.session!.id, title: 'Sam turned it off', saved: true });
    await settle();
    expect(offers('Resume')).toBe(true);
    h.play.mockResolvedValueOnce(film('s2'));
    void player.play({ key: 'c:us:cnn' });
    await settle();
    expect(offers('Resume')).toBe(false);
  });

  it('"Keep watching" goes once the sleep timer is set anew', async () => {
    await watching();
    const now = Date.now();
    player.sleep.set(2, now);
    player.sleep.tick(undefined, now + 61_000);
    expect(offers('Keep watching')).toBe(true);
    player.sleep.set('off');
    expect(offers('Keep watching')).toBe(false);
  });
});

describe('the lock screen', () => {
  it('has the hour of a recording that goes by its channel, not the channel twice', async () => {
    const said: { title?: string; artist?: string }[] = [];
    vi.stubGlobal(
      'MediaMetadata',
      class {
        constructor(of: { title: string; artist: string }) {
          said.push(of);
        }
      },
    );
    Object.defineProperty(navigator, 'mediaSession', { configurable: true, value: { setActionHandler: () => {} } });
    const starts = new Date().setHours(0, 5, 0, 0) / 1000;
    const card = { key: 'r:1', kind: 'recording' as const, title: 'Marigold', sub: 'Marigold', starts };
    h.play.mockResolvedValueOnce(film('s9', { key: 'r:1', kind: 'recording', card }));
    void player.play({ key: 'r:1' });
    await settle();
    expect(said.at(-1)).toMatchObject({ title: 'Marigold', artist: '12:05 AM' });
    Reflect.deleteProperty(navigator, 'mediaSession');
    vi.unstubAllGlobals();
  });
});

describe('a question closed without an answer', () => {
  const card = { key: 'm:small-hours', kind: 'film' as const, title: 'Small Hours in Vell' };
  const movie = () => new ConflictError(sheet([{ id: 'play', label: 'Play it anyway' }], 'This may be another movie'));
  async function asked() {
    h.play.mockRejectedValueOnce(movie());
    void player.play({ key: card.key }, { card });
    await settle();
    expect(player.status).toBe('conflict');
  }
  const dismiss = async () => {
    player.dismissConflict();
    await settle();
  };
  const where = () => [player.status, player.card?.title, player.position, screen.paused, player.rate];

  it('leaves what was paused paused, at its speed, and says so to the server meanwhile', async () => {
    await watching();
    player.setRate(1.5);
    player.pause();
    await asked();
    await vi.advanceTimersByTimeAsync(5100);
    expect(h.beat.mock.calls.at(-1)![1]).toMatchObject({ state: 'paused', key: 'm:dune-2021' });
    await dismiss();
    expect(where()).toEqual(['paused', 'Dune', 1200, true, 1.5]);
    expect(h.play).toHaveBeenCalledTimes(2); // the old session goes on: nothing was opened again
  });

  it('leaves what had ended at its end', async () => {
    await watching();
    screen.ended = true;
    screen.paused = true;
    screen.dispatchEvent(new Event('ended'));
    await asked();
    await dismiss();
    expect([player.status, player.card?.title, screen.paused]).toEqual(['ended', 'Dune', true]);
  });

  it('leaves the word of what stopped it, with its way back', async () => {
    await watching();
    player.atPlayer = true;
    h.told.get('stopped')!({ session: 's1', title: 'Sam turned it off', saved: true });
    await settle();
    await asked();
    await dismiss();
    expect([player.status, player.failure?.say]).toEqual(['failed', 'Sam turned it off. Your place is saved.']);
    player.atPlayer = false;
  });

  it('is what closing the PIN pad does, where there was something on', async () => {
    await watching();
    player.pause();
    h.play.mockRejectedValueOnce(new ApiError(403, 'locked', 'This channel is locked.'));
    void player.play({ key: 'c:us:cnn' }, { card: { key: 'c:us:cnn', kind: 'channel', title: 'CNN' } });
    await settle();
    expect(where()).toEqual(['paused', 'Dune', 1200, true, 1]);
    expect(player.failure).toBeUndefined();
  });

  it('is what a child is left with who picked another movie, and is told so', async () => {
    await watching();
    const said = vi.spyOn(notices, 'say');
    h.play.mockRejectedValueOnce(
      new ApiError(422, 'may_be_another', 'This may be another movie. An adult can play it.'),
    );
    player.useSource('movie:other');
    await settle();
    expect(where()).toEqual(['playing', 'Dune', 1200, false, 1]);
    expect([player.failure, said.mock.calls.at(-1)?.[0]]).toEqual([
      undefined,
      'This may be another movie. An adult can play it.',
    ]);
    said.mockRestore();
  });

  it('opens the old one again, paused where it stood, when the new one had already taken its place', async () => {
    await watching();
    player.pause();
    h.play.mockResolvedValueOnce(film('far', { key: card.key, card }));
    void player.play({ key: card.key }, { card });
    await settle();
    h.told.get('stage')!({
      session: 'far',
      stage: 'failed',
      ms: 1,
      say: '',
      trouble: sheet([{ id: 'play', label: 'Play it anyway' }]),
    });
    await settle();
    expect(player.status).toBe('conflict');
    h.play.mockResolvedValueOnce(film('s3'));
    await dismiss();
    expect(last()).toMatchObject({ target: { key: 'm:dune-2021', at: 1200 }, again: true });
    screen.show();
    await settle();
    expect([player.card?.title, player.status, screen.paused]).toEqual(['Dune', 'paused', true]);
  });

  it('sends the player page back where the question was asked from', async () => {
    await watching();
    h.play.mockRejectedValueOnce(movie());
    void player.play({ key: card.key }, { card }); // from a title's page: the player page comes up over it
    player.atPlayer = true;
    await settle();
    await dismiss();
    expect(player.back).toBe(true);
    await asked(); // asked on the player page: it stays
    await dismiss();
    expect(player.back).toBe(false);
    player.atPlayer = false;
  });

  it('leaves a paused picture paused when going far back is refused', async () => {
    h.play.mockResolvedValueOnce({
      ...film('s1'),
      key: 'c:us:cnn',
      kind: 'channel',
      mode: 'live',
      live: { windowStart: 1_799_999_000, edge: 1_800_002_000, catchup: 1, programs: [] },
    } as Session);
    void player.play({ key: 'c:us:cnn' });
    await settle();
    screen.show();
    await settle();
    player.pause();
    const refused = vi.spyOn(api, 'seekLive').mockRejectedValueOnce(new ApiError(502, 'provider', 'Not there.'));
    player.seek(1_799_990_000);
    await vi.advanceTimersByTimeAsync(9000);
    expect(refused).toHaveBeenCalled();
    expect([player.status, screen.paused]).toEqual(['paused', true]);
    notices.items = [];
  });
});
