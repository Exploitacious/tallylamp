import type { Session } from '../api/types';

/** A track a person can choose. */
export interface Choice {
  id: number;
  label: string;
  lang: string;
}

/** What an engine tells the player. */
export interface EngineEvents {
  audio(list: Choice[], now: number): void;
  text(list: Choice[]): void;
  /** Subtitles that were chosen did not load. */
  textFailed(): void;
  /** Pieces stopped arriving, or arrive again. */
  flow(ok: boolean): void;
  /** More of it can be reached now: a playlist that was still growing. */
  grew(): void;
  /** It gave up after trying what it can: the player asks the server for a new session or says so. */
  dead(why: 'network' | 'media' | 'gone'): void;
}

/** One way of getting a session onto the video element. */
export interface Engine {
  /** Unix seconds at a moment of the media timeline, for live. */
  wall(at: number): number | undefined;
  /** The moment of the media timeline for a unix time, when it can be reached without asking the server. */
  media(wall: number): number | undefined;
  /** How long a film is, once all of it is listed. While the list still grows its end says nothing about that. */
  length(): number | undefined;
  /** Where live is played from: as near to now as pieces are sure to be there. A moment of the media timeline. */
  edge(): number | undefined;
  setAudio(id: number): void;
  /** -1 is off. The track is loaded but not drawn: the player reads its cues. */
  setText(id: number): TextTrack | undefined;
  /** Bits per second the last pieces arrived at; for the nerd panel. */
  speed(): number | undefined;
  destroy(): void;
}

/** Made when the first track is named: loading it takes longer than opening the player. */
let languages: Intl.DisplayNames | undefined;
/** "English", "French, forced". */
export function trackName(
  t: { name?: string | undefined; lang?: string | undefined; forced?: boolean | undefined },
  n: number,
): string {
  const named = (code: string | undefined) => {
    try {
      languages ??= new Intl.DisplayNames(['en'], { type: 'language', fallback: 'none' });
      return code && code !== 'und' ? (languages.of(code) ?? '') : '';
    } catch {
      return ''; // a made-up language code from the provider
    }
  };
  const lang = named(t.lang);
  const base = lang || t.name || `Track ${n + 1}`;
  // A track named "en" or "eng" says its language a second time: "English, en".
  const again = !t.name || t.name.toLowerCase().includes(lang.toLowerCase()) || named(t.name) === lang;
  const extra = lang && !again ? `, ${t.name}` : '';
  return base + extra + (t.forced ? ', forced' : '');
}

/** Subtitles that come as files of their own, as native tracks on the element: loaded when they are chosen, never drawn by the browser. */
export function sideText(
  video: HTMLVideoElement,
  session: Session,
  failed: () => void,
): { list: Choice[]; mine: Set<TextTrack>; pick(id: number): TextTrack | undefined; remove(): void } {
  const all: { id: number; el: HTMLTrackElement }[] = [];
  const list: Choice[] = [];
  (session.text ?? []).forEach((t, i) => {
    if (!t.url) return;
    const el = document.createElement('track');
    el.kind = 'subtitles';
    el.label = trackName(t, i);
    if (t.lang) el.srclang = t.lang;
    el.src = new URL(t.url, document.baseURI).href;
    el.addEventListener('error', failed);
    video.append(el);
    all.push({ id: t.id, el });
    list.push({ id: t.id, label: el.label, lang: t.lang ?? '' });
  });
  return {
    list,
    mine: new Set(all.map((t) => t.el.track)),
    pick(id) {
      for (const t of all) t.el.track.mode = t.id === id ? 'hidden' : 'disabled';
      return all.find((t) => t.id === id)?.el.track;
    },
    remove() {
      for (const t of all) t.el.remove();
    },
  };
}

/** Captions that travel inside the picture of live television. They are found while it plays, not listed beforehand. */
export const CAPTIONS = 2000;
export function captionTracks(video: HTMLVideoElement): { choice: Choice; track: TextTrack }[] {
  const out: { choice: Choice; track: TextTrack }[] = [];
  for (let i = 0; i < video.textTracks.length; i++) {
    const track = video.textTracks[i]!;
    if (track.kind !== 'captions') continue;
    const n = out.length;
    out.push({
      track,
      choice: { id: CAPTIONS + n, label: n ? `Captions ${n + 1}` : 'Captions', lang: track.language },
    });
  }
  return out;
}

/** Ties the media timeline to the clock when the playlist carries no dates: the edge we were told is the end we see. */
export function anchor(video: HTMLVideoElement, session: Session): (at: number) => number | undefined {
  let offset: number | undefined;
  return (at) => {
    if (!session.live) return undefined;
    if (offset === undefined) {
      const n = video.seekable.length;
      if (n === 0) return undefined;
      offset = session.live.edge - video.seekable.end(n - 1);
    }
    return at + offset;
  };
}

/** The browser's own player: files over range requests, and HLS on Apple devices. */
export function nativeEngine(video: HTMLVideoElement, session: Session, on: EngineEvents): Engine {
  const text = sideText(video, session, on.textFailed);
  const guess = anchor(video, session);
  const started = () => {
    const d = (video as HTMLVideoElement & { getStartDate?: () => Date }).getStartDate?.();
    const t = d?.getTime();
    return t !== undefined && !Number.isNaN(t) ? t / 1000 : undefined;
  };
  const failed = () => {
    const code = video.error?.code;
    on.dead(
      code === MediaError.MEDIA_ERR_NETWORK
        ? 'network'
        : code === MediaError.MEDIA_ERR_SRC_NOT_SUPPORTED && !video.videoWidth
          ? 'gone'
          : 'media',
    );
  };
  type AudioTracks = { length: number; [i: number]: { id: string; label: string; language: string; enabled: boolean } };
  const audioTracks = () => (video as HTMLVideoElement & { audioTracks?: AudioTracks }).audioTracks;
  const inside = () => {
    const out: { choice: Choice; track: TextTrack }[] = [];
    for (let i = 0; i < video.textTracks.length; i++) {
      const track = video.textTracks[i]!;
      if (track.kind !== 'subtitles' || text.mine.has(track)) continue;
      const label = trackName({ name: track.label, lang: track.language }, i);
      out.push({ track, choice: { id: 1000 + i, label, lang: track.language } });
    }
    return [...out, ...captionTracks(video)];
  };
  const texts = () => on.text([...text.list, ...inside().map((t) => t.choice)]);
  const ready = () => {
    const have = audioTracks();
    if (have && have.length > 1) {
      const list: Choice[] = [];
      let now = 0;
      for (let i = 0; i < have.length; i++) {
        const t = have[i]!;
        list.push({ id: i, label: trackName({ name: t.label, lang: t.language }, i), lang: t.language });
        if (t.enabled) now = i;
      }
      on.audio(list, now);
    }
    texts();
  };
  const slow = () => on.flow(false);
  const fast = () => on.flow(true);
  video.addEventListener('error', failed);
  video.addEventListener('loadedmetadata', ready);
  video.addEventListener('durationchange', on.grew);
  video.addEventListener('stalled', slow);
  video.addEventListener('progress', fast);
  video.textTracks.addEventListener('addtrack', texts);
  video.src = new URL(session.url, document.baseURI).href;
  video.load();
  return {
    wall: (at) => {
      const s = started();
      return s === undefined ? guess(at) : s + at;
    },
    media: (wall) => {
      const s = started() ?? guess(0);
      const n = video.seekable.length;
      if (s === undefined || n === 0) return undefined;
      const at = wall - s;
      return at >= video.seekable.start(0) - 1 && at <= video.seekable.end(n - 1) + 1 ? at : undefined;
    },
    length: () => (Number.isFinite(video.duration) ? video.duration : undefined), // a list that still grows is infinite here
    edge: () => (video.seekable.length ? video.seekable.end(video.seekable.length - 1) : undefined),
    setAudio(id) {
      const have = audioTracks();
      if (have) for (let i = 0; i < have.length; i++) have[i]!.enabled = i === id;
    },
    setText(id) {
      let found = text.pick(id);
      for (const t of inside()) {
        t.track.mode = t.choice.id === id ? 'hidden' : 'disabled';
        if (t.choice.id === id) found = t.track;
      }
      return found;
    },
    speed: () => undefined,
    destroy() {
      video.removeEventListener('error', failed);
      video.removeEventListener('loadedmetadata', ready);
      video.removeEventListener('durationchange', on.grew);
      video.removeEventListener('stalled', slow);
      video.removeEventListener('progress', fast);
      video.textTracks.removeEventListener('addtrack', texts);
      text.remove();
      video.removeAttribute('src');
      video.load();
    },
  };
}
