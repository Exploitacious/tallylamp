import { image } from '../api/client';
import { session } from '../api/stores.svelte';
import type { Card } from '../api/types';
import { clock } from '../clock.svelte';
import { subOf } from '../format/words';

/** The parts of the device a player touches: lock screen controls, the screen that must not sleep, full screen. */

export interface Remote {
  play(): void;
  pause(): void;
  back(): void;
  ahead(): void;
  seek(to: number): void;
  next(): void;
  prev(): void;
  stop(): void;
}

/** `now` is what is on a channel at the moment: it changes while the channel stays. */
export function mediaSession(
  card: Card,
  now: string | undefined,
  r: Remote,
  more: { next: boolean; prev: boolean; live: boolean; pip: (() => void) | undefined },
): void {
  const ms = navigator.mediaSession;
  if (!ms) return;
  const art = card.wide ?? card.poster ?? card.logo;
  const channel = card.kind === 'channel';
  ms.metadata = new MediaMetadata({
    title: channel ? (now ?? card.on?.title ?? card.title) : card.title,
    artist: channel ? card.title : (subOf(card, clock.now(), session.prefs.clock24) ?? ''),
    album: 'Tallylamp',
    artwork: art
      ? [360, 780].map((w) => ({
          src: new URL(image(art, w), location.href).href,
          sizes: `${w}x${Math.round(w * 0.5625)}`,
        }))
      : [],
  });
  const set = (name: MediaSessionAction | 'enterpictureinpicture', fn: MediaSessionActionHandler | null) => {
    try {
      ms.setActionHandler(name as MediaSessionAction, fn);
    } catch {
      return; // this browser does not know the action, and does not need it
    }
  };
  set('play', () => r.play());
  set('pause', () => r.pause());
  set('stop', () => r.stop());
  set('seekbackward', () => r.back());
  set('seekforward', () => r.ahead());
  set('seekto', more.live ? null : (d) => d.seekTime !== undefined && r.seek(d.seekTime));
  set('nexttrack', more.next ? () => r.next() : null);
  set('previoustrack', more.prev ? () => r.prev() : null);
  // Chrome opens the small window by itself when the tab is left, where a person allowed that.
  set('enterpictureinpicture', more.pip ? () => more.pip?.() : null);
}

export function mediaPlace(duration: number, position: number, rate: number): void {
  if (!navigator.mediaSession?.setPositionState || !(duration > 0) || !Number.isFinite(duration)) return;
  navigator.mediaSession.setPositionState({
    duration,
    playbackRate: rate || 1,
    position: Math.min(duration, Math.max(0, position)),
  });
}

export function clearMediaSession(): void {
  if (!navigator.mediaSession) return;
  navigator.mediaSession.metadata = null;
  navigator.mediaSession.playbackState = 'none';
}

/** Keeps the screen on while a picture moves. Taken again when the page comes back into view. */
export class Awake {
  #want = false;
  #lock: WakeLockSentinel | undefined;
  #asking = false;

  constructor() {
    document.addEventListener('visibilitychange', () => void this.#sync());
  }
  set(on: boolean): void {
    if (this.#want === on) return;
    this.#want = on;
    void this.#sync();
  }
  async #sync(): Promise<void> {
    if (!navigator.wakeLock || this.#asking) return;
    const should = this.#want && document.visibilityState === 'visible';
    if (!should) {
      const lock = this.#lock;
      this.#lock = undefined;
      await lock?.release().catch(() => undefined); // already let go by the browser
      return;
    }
    if (this.#lock && !this.#lock.released) return;
    this.#asking = true;
    try {
      this.#lock = await navigator.wakeLock.request('screen');
    } catch (err) {
      console.info('the screen may go to sleep: the browser refused to keep it on', err); // low battery, or not https
    } finally {
      this.#asking = false;
    }
    if (!this.#want) void this.#sync();
  }
}

type Fs = { webkitFullscreenElement?: Element; webkitExitFullscreen?: () => void };
type FsEl = { webkitRequestFullscreen?: () => void };

/** The whole page goes full screen, so sheets, menus and notices come along. */
export const fullscreen = {
  get can(): boolean {
    return document.fullscreenEnabled || 'webkitRequestFullscreen' in document.documentElement;
  },
  get on(): boolean {
    return !!(document.fullscreenElement ?? (document as unknown as Fs).webkitFullscreenElement);
  },
  async set(on: boolean): Promise<void> {
    if (on === this.on) return;
    const root = document.documentElement as HTMLElement & FsEl;
    if (on) {
      if (root.requestFullscreen) await root.requestFullscreen({ navigationUI: 'hide' });
      else root.webkitRequestFullscreen?.();
      await (screen.orientation as ScreenOrientation & { lock?: (o: string) => Promise<void> })
        ?.lock?.('landscape')
        .catch(() => undefined); // phones only
    } else if (document.exitFullscreen) await document.exitFullscreen();
    else (document as unknown as Fs).webkitExitFullscreen?.();
  },
};

/**
 * A phone turned on its side while something plays wants the whole screen, and gives it back when it is turned upright again. Phones
 * let a page do that from the turn itself, without a press.
 */
export function followTurns(active: () => boolean): () => void {
  let ours = false;
  const turned = () => {
    if (!active() || !matchMedia('(hover: none)').matches || Math.min(screen.width, screen.height) > 600) return;
    const wide = screen.orientation.type.startsWith('landscape');
    if (wide === fullscreen.on || !fullscreen.can || (!wide && !ours)) return;
    ours = wide;
    const done = wide
      ? document.documentElement.requestFullscreen?.({ navigationUI: 'hide' })
      : document.exitFullscreen?.();
    done?.catch((err: unknown) => {
      ours = false;
      console.info('the phone kept its bars', err);
    });
  };
  const o = screen.orientation as ScreenOrientation | undefined;
  o?.addEventListener('change', turned);
  return () => o?.removeEventListener('change', turned);
}

/** Phones and tablets from Apple keep the volume to their buttons: a slider there would be a lie. */
export function volumeIsOurs(video: HTMLVideoElement): boolean {
  const was = video.volume;
  video.volume = was > 0.5 ? was - 0.1 : was + 0.1;
  const moved = video.volume !== was;
  video.volume = was;
  return moved;
}

type AppleVideo = HTMLVideoElement & {
  webkitShowPlaybackTargetPicker?: () => void;
  webkitCurrentPlaybackTargetIsWireless?: boolean;
};
/** Sending the picture to a TV with what the browser itself offers: AirPlay on Apple, casting elsewhere. */
export class OtherScreen {
  /** Undefined until the browser has found something to send to. */
  kind = $state<'airplay' | 'cast' | undefined>(undefined);
  /** The picture is there now. */
  on = $state(false);
  #video: AppleVideo | undefined;

  watch(video: HTMLVideoElement): () => void {
    const v = (this.#video = video as AppleVideo);
    if (v.webkitShowPlaybackTargetPicker) {
      const found = (e: Event) =>
        (this.kind = (e as Event & { availability?: string }).availability === 'available' ? 'airplay' : undefined);
      const moved = () => (this.on = !!v.webkitCurrentPlaybackTargetIsWireless);
      v.addEventListener('webkitplaybacktargetavailabilitychanged', found);
      v.addEventListener('webkitcurrentplaybacktargetiswirelesschanged', moved);
      return () => {
        v.removeEventListener('webkitplaybacktargetavailabilitychanged', found);
        v.removeEventListener('webkitcurrentplaybacktargetiswirelesschanged', moved);
      };
    }
    const remote = v.remote as RemotePlayback | undefined;
    if (!remote?.watchAvailability) return () => undefined;
    let id: number | undefined;
    remote
      .watchAvailability((yes) => (this.kind = yes ? 'cast' : undefined))
      .then(
        (n) => (id = n),
        () => undefined, // this browser cannot look for screens in the background: then we offer none
      );
    const moved = () => (this.on = remote.state !== 'disconnected');
    for (const name of ['connecting', 'connect', 'disconnect']) remote.addEventListener(name, moved);
    return () => {
      if (id !== undefined) void remote.cancelWatchAvailability(id).catch(() => undefined); // it goes with the element
      for (const name of ['connecting', 'connect', 'disconnect']) remote.removeEventListener(name, moved);
    };
  }
  /** Opens the browser's own list. Only from a press. */
  async pick(): Promise<void> {
    const v = this.#video;
    if (v?.webkitShowPlaybackTargetPicker) v.webkitShowPlaybackTargetPicker();
    else await v?.remote?.prompt();
  }
}
