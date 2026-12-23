import type { Caps } from './types';

/**
 * What this screen can do. What it can decode is asked once per browser version and kept: that never changes in between,
 * and a TV browser takes a while to answer. How it shows is asked every time: a window moves to another monitor, and a
 * receiver is turned on.
 */
const STORE = 'tl-caps';
const VERSION = 2;

type Codecs = Omit<Caps, 'hdr' | 'mapsHdr' | 'channels' | 'maxHeight'> & {
  /** The browser takes HDR pictures (PQ), whatever the monitor does with them. */
  pq: boolean;
};

function sourceType(): typeof MediaSource | undefined {
  const w = globalThis as typeof globalThis & { ManagedMediaSource?: typeof MediaSource };
  return w.ManagedMediaSource ?? w.MediaSource;
}

async function probe(): Promise<Codecs> {
  const v = document.createElement('video');
  const MS = sourceType();
  // Only Apple's own player is trusted with HLS; some others say "maybe" and then stall.
  const apple = /apple/i.test(navigator.vendor) && !/crios|fxios/i.test(navigator.userAgent.toLowerCase());
  const nativeHls = v.canPlayType('application/vnd.apple.mpegurl') !== '' && (apple || !MS);
  const can = (codec: string) => {
    const type = `${codec.startsWith('mp4a') || codec.endsWith('-3') ? 'audio' : 'video'}/mp4; codecs="${codec}"`;
    return nativeHls ? v.canPlayType(type) !== '' : !!MS?.isTypeSupported(type);
  };
  const smooth = async (codec: string, width: number, height: number, more = {}): Promise<boolean> => {
    if (!navigator.mediaCapabilities) return !('transferFunction' in more); // it said it can; believe it, but not about HDR
    try {
      const r = await navigator.mediaCapabilities.decodingInfo({
        type: nativeHls ? 'file' : 'media-source',
        video: {
          contentType: `video/mp4; codecs="${codec}"`,
          width,
          height,
          bitrate: 12_000_000,
          framerate: 30,
          ...more,
        },
      });
      return r.supported && r.smooth;
    } catch {
      return false; // an engine that does not know the codec throws instead of saying no
    }
  };
  const TEN = 'hvc1.2.4.L153.B0';
  const hevc = can('hvc1.1.6.L120.90') && (await smooth('hvc1.1.6.L120.90', 1920, 1080));
  const hevc10 = hevc && can(TEN);
  const av1 = can('av01.0.08M.08') && (await smooth('av01.0.08M.08', 1920, 1080));
  const hdr = { transferFunction: 'pq', colorGamut: 'rec2020', hdrMetadataType: 'smpteSt2086' };
  const tall = (await smooth('avc1.640033', 3840, 2160)) || (hevc10 && (await smooth(TEN, 3840, 2160)));
  return {
    nativeHls,
    mse: !!MS,
    hevc,
    hevc10,
    av1,
    ac3: can('ac-3'),
    eac3: can('ec-3'),
    dv: can('dvh1.05.06') && can('dvh1.08.06'),
    tallest: tall ? 2160 : 1080,
    pq: hevc10 ? await smooth(TEN, 3840, 2160, hdr) : av1 && (await smooth('av01.0.08M.10', 1920, 1080, hdr)),
  };
}

let asking: Promise<Codecs> | undefined;
function codecs(): Promise<Codecs> {
  asking ??= (async () => {
    const mine = `${VERSION}|${navigator.userAgent}`;
    try {
      const had = JSON.parse(localStorage.getItem(STORE) ?? 'null') as { of: string; caps: Codecs } | null;
      if (had?.of === mine) return had.caps;
    } catch (err) {
      console.warn('what this screen can play has to be asked again', err);
    }
    const found = await probe();
    try {
      localStorage.setItem(STORE, JSON.stringify({ of: mine, caps: found }));
    } catch (err) {
      console.warn('what this screen can play was not kept', err);
    }
    return found;
  })();
  return asking;
}

let heard = 0;
let heardAt = -Infinity;
/** How many channels of sound leave this device. Asked again after a minute. */
function channels(): number {
  if (performance.now() - heardAt < 60_000) return heard;
  heardAt = performance.now();
  try {
    const a = new AudioContext();
    heard = a.destination.maxChannelCount;
    void a.close();
  } catch (err) {
    console.info('the loudspeakers could not be counted', err);
    heard = 2;
  }
  return heard;
}

export async function caps(): Promise<Caps> {
  const { pq, ...c } = await codecs();
  const bright = matchMedia('(dynamic-range: high)').matches;
  const lines = Math.round(Math.min(screen.width, screen.height) * (devicePixelRatio || 1));
  return {
    ...c,
    hdr: pq && bright,
    mapsHdr: pq && !bright,
    channels: channels(),
    maxHeight: lines > 1200 && (c.tallest ?? 0) > 1080 ? 2160 : 1080,
  };
}

/** The same in a few letters, for an address (internal/api/copies.go reads it). */
export async function capsWords(): Promise<string> {
  const c = await caps();
  const on: [string, unknown][] = [
    ['hls', c.nativeHls],
    ['mse', c.mse],
    ['hevc', c.hevc],
    ['hevc10', c.hevc10],
    ['av1', c.av1],
    ['ac3', c.ac3],
    ['eac3', c.eac3],
    ['hdr', c.hdr],
    ['maps', c.mapsHdr],
    ['dv', c.dv],
  ];
  const yes = on.filter(([, can]) => can).map(([word]) => word);
  return [...yes, `c${c.channels ?? 2}`, `h${c.maxHeight}`, `t${c.tallest ?? 0}`].join('.');
}
