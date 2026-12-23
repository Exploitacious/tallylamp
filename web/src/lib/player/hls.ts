import Hls, { ErrorTypes, Events, type ErrorData, type HlsConfig, type LevelDetails } from 'hls.js';
import type { Session } from '../api/types';
import { anchor, captionTracks, sideText, trackName, type Choice, type Engine, type EngineEvents } from './engine';

/**
 * hls.js, tuned for a server that is in the house and reads from its own disk: pieces arrive fast, so start on the first one,
 * keep some behind for rewinding, and do not measure bandwidth, because there is one quality. The first playlist answer may
 * take as long as the provider does; the server holds it until there is something to play. What the server expects of a player
 * is written in internal/live/doc.go.
 *
 * This file is its own chunk: it loads when something plays, and never on Apple devices.
 */
const lean = () => document.documentElement.hasAttribute('data-lean');
/** Further behind than this was asked for on purpose; nearer is where the playlist says live begins. */
const BEHIND = 20;
/** Seconds of a channel that never came in, up to which a rewind stays on the reel. */
const LONG_BREAK = 90;
/** A film whose next part is waiting for the line keeps its picture this long before it gives up. */
const PATIENCE = 10 * 60_000;

function config(session: Session): Partial<HlsConfig> {
  const weak = lean();
  const patient = { maxTimeToFirstByteMs: 46_000, maxLoadTimeMs: 50_000 };
  return {
    startPosition: session.live ? -1 : session.start,
    // The playlist says where live starts, two pieces from its end. Never pushed forward: a person who paused stays where they are.
    ...(session.live ? { liveSyncDurationCount: 2, liveDurationInfinity: true } : {}),
    // It asks for the next piece before it exists and the server answers when it does.
    lowLatencyMode: true,
    startFragPrefetch: true,
    testBandwidth: false,
    abrEwmaDefaultEstimate: 20_000_000,
    maxBufferLength: weak ? 20 : 40,
    maxMaxBufferLength: weak ? 40 : 120,
    maxBufferSize: (weak ? 40 : 120) * 1_000_000,
    backBufferLength: weak ? 30 : 90,
    maxBufferHole: 0.5,
    nudgeMaxRetry: 6,
    enableWorker: true,
    renderTextTracksNatively: true,
    manifestLoadPolicy: {
      default: {
        ...patient,
        timeoutRetry: null,
        errorRetry: { maxNumRetry: 1, retryDelayMs: 500, maxRetryDelayMs: 1000 },
      },
    },
    playlistLoadPolicy: {
      default: {
        maxTimeToFirstByteMs: 25_000,
        maxLoadTimeMs: 30_000,
        timeoutRetry: { maxNumRetry: 2, retryDelayMs: 0, maxRetryDelayMs: 0 },
        errorRetry: { maxNumRetry: 4, retryDelayMs: 500, maxRetryDelayMs: 4000 },
      },
    },
    fragLoadPolicy: {
      default: {
        maxTimeToFirstByteMs: 25_000, // the server waits up to 20 s for a part of a film that is still on its way
        maxLoadTimeMs: 60_000,
        timeoutRetry: { maxNumRetry: 3, retryDelayMs: 0, maxRetryDelayMs: 0 },
        errorRetry: { maxNumRetry: 5, retryDelayMs: 400, maxRetryDelayMs: 4000 },
      },
    },
  };
}

export function hlsEngine(video: HTMLVideoElement, session: Session, on: EngineEvents): Engine {
  const hls = new Hls(config(session));
  const text = sideText(video, session, on.textFailed);
  const guess = anchor(video, session);
  let details: LevelDetails | undefined;
  let mediaTries = 0;
  let mediaAt = 0;
  let netTries = 0;
  let waitingSince = 0;
  let netTimer: ReturnType<typeof setTimeout> | undefined;
  let bps: number | undefined;

  const know = (d: LevelDetails) => {
    details = d;
    on.flow(true);
    on.grew();
  };
  hls.on(Events.LEVEL_UPDATED, (_e, d) => know(d.details));
  hls.on(Events.LEVEL_LOADED, (_e, d) => know(d.details));
  hls.on(Events.FRAG_BUFFERED, (_e, d) => {
    netTries = 0;
    waitingSince = 0;
    on.flow(true);
    const ms = d.stats.loading.end - d.stats.loading.first;
    if (ms > 0 && d.stats.loaded > 0) bps = (d.stats.loaded * 8000) / ms;
  });
  hls.on(Events.AUDIO_TRACKS_UPDATED, (_e, d) => {
    on.audio(
      d.audioTracks.map((t, i) => ({ id: i, label: trackName({ name: t.name, lang: t.lang }, i), lang: t.lang ?? '' })),
      hls.audioTrack,
    );
  });
  const listed = (): Choice[] =>
    hls.subtitleTracks.map((t, i) => ({
      id: 1000 + i,
      label: trackName({ name: t.name, lang: t.lang, forced: t.forced }, i),
      lang: t.lang ?? '',
    }));
  const texts = () => on.text([...text.list, ...listed(), ...captionTracks(video).map((t) => t.choice)]);
  hls.on(Events.SUBTITLE_TRACKS_UPDATED, texts);
  video.textTracks.addEventListener('addtrack', texts);
  hls.on(Events.MANIFEST_PARSED, (_e, d) => {
    hls.subtitleTrack = -1;
    hls.subtitleDisplay = false; // loaded, not drawn: we draw them
    // A moment that was asked for is where loading starts, or the edge would be fetched first for nothing.
    const first = d.levels[0]?.details;
    if (session.live && session.start > BEHIND && first) {
      details = first;
      const at = dated(session.live.edge - session.start);
      if (at !== undefined) hls.config.startPosition = at;
    }
    texts();
  });

  /**
   * The ladder. Network: ask again with growing pauses for about 20 s, then give up; a film whose next part has to wait for the
   * line is given minutes. Media: rebuild the buffers, then once more with the audio codec the other way round, then give up.
   * Giving up means the player asks the server for a fresh session.
   */
  hls.on(Events.ERROR, (_e, d: ErrorData) => {
    if (d.type === ErrorTypes.NETWORK_ERROR) on.flow(false);
    if (!d.fatal) return;
    const status = d.response?.code ?? 0;
    if (d.type === ErrorTypes.NETWORK_ERROR) {
      if (status === 404 || status === 410 || status === 403) return on.dead('gone');
      const now = performance.now();
      if (status === 503 && !session.live) waitingSince ||= now;
      const patient = waitingSince > 0 && now - waitingSince < PATIENCE;
      if (netTries >= 5 && !patient) return on.dead('network');
      const wait = patient ? 4000 : ([500, 1000, 2500, 5000, 8000][netTries++] ?? 8000);
      clearTimeout(netTimer);
      netTimer = setTimeout(() => {
        if (details) hls.startLoad();
        else hls.loadSource(source);
      }, wait);
      return;
    }
    if (d.type === ErrorTypes.MEDIA_ERROR) {
      const now = performance.now();
      if (now - mediaAt > 30_000) mediaTries = 0;
      mediaAt = now;
      mediaTries++;
      if (mediaTries === 1) return hls.recoverMediaError();
      if (mediaTries === 2) {
        hls.swapAudioCodec();
        return hls.recoverMediaError();
      }
    }
    on.dead('media');
  });

  const source = new URL(session.url, document.baseURI).href;
  hls.attachMedia(video);
  hls.loadSource(source);

  /** The piece around a moment, for its date. */
  const piece = (match: (start: number, wall: number, length: number) => boolean) => {
    for (const f of details?.fragments ?? []) {
      if (f?.programDateTime == null) continue;
      if (match(f.start, f.programDateTime / 1000, f.duration))
        return { start: f.start, wall: f.programDateTime / 1000 };
    }
    return undefined;
  };
  /** The moment of the media timeline for a unix time, from the dates in the playlist. */
  function dated(wall: number): number | undefined {
    const f = piece((_s, w, length) => wall >= w && wall < w + length);
    return f && f.start + (wall - f.wall);
  }

  /**
   * A time that fell into a break of the channel: over it, in the direction somebody is going, and as far beyond as they still
   * wanted to go. What never came in counts for nothing, or they would be thrown back to its edge at every press. A long
   * break is worth a trip to the provider's archive.
   */
  function over(wall: number): number | undefined {
    const now = wallOf(video.currentTime) ?? wall;
    let before: { at: number; wall: number } | undefined;
    for (const f of details?.fragments ?? []) {
      if (f?.programDateTime == null) continue;
      const from = f.programDateTime / 1000;
      if (from <= wall) before = { at: f.start + f.duration, wall: from + f.duration };
      else if (!before || (session.live?.catchup && from - before.wall > LONG_BREAK)) return undefined;
      else return wall < now ? Math.max(0, before.at - (from - wall)) : f.start + (wall - before.wall);
    }
    return undefined;
  }
  const wallOf = (at: number): number | undefined => {
    const f = piece((start, _w, length) => at >= start - 0.1 && at < start + length + 0.1);
    return f && f.wall + (at - f.start);
  };

  return {
    wall: (at) => wallOf(at) ?? guess(at),
    media(wall) {
      const at = dated(wall) ?? over(wall);
      if (at !== undefined) return at;
      const zero = guess(0);
      if (details?.hasProgramDateTime || zero === undefined) return undefined;
      const guessed = wall - zero;
      const n = video.seekable.length;
      return n && guessed >= video.seekable.start(0) - 1 && guessed <= video.seekable.end(n - 1) + 1
        ? guessed
        : undefined;
    },
    length: () => (details?.live === false ? details.totalduration : undefined),
    edge: () => {
      const n = video.seekable.length;
      return hls.liveSyncPosition ?? (n ? Math.max(0, video.seekable.end(n - 1) - 6) : undefined);
    },
    setAudio(id) {
      hls.audioTrack = id;
    },
    setText(id) {
      let found = text.pick(id);
      const n = id - 1000;
      const inPlaylist = n >= 0 && n < hls.subtitleTracks.length;
      hls.subtitleTrack = inPlaylist ? n : -1;
      if (inPlaylist) {
        const name = hls.subtitleTracks[n]!.name;
        for (let i = 0; i < video.textTracks.length; i++) {
          const t = video.textTracks[i]!;
          if (t.kind === 'subtitles' && t.label === name && !text.mine.has(t)) found = t;
        }
      }
      for (const t of captionTracks(video)) {
        // Hidden also when they are off: hls.js fills them while it plays, and a disabled track has no cues to give later.
        t.track.mode = 'hidden';
        if (t.choice.id === id) found = t.track;
      }
      return found;
    },
    speed: () => bps,
    destroy() {
      clearTimeout(netTimer);
      video.textTracks.removeEventListener('addtrack', texts);
      text.remove();
      hls.destroy();
    },
  };
}
