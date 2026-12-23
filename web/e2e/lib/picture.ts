/**
 * Reading what is really on screen. Every frame fakepanel makes carries a beacon
 * along its bottom edge: 48 black or white cells with what is playing and where
 * it is (layout in cmd/fakepanel/media/beacon.go).
 */
import { expect, type Page } from '@playwright/test';

export interface Beacon {
  /** live: value is unix time; file: position in a film or episode; archive: replayed time. */
  kind: 'live' | 'file' | 'archive';
  /** Live and archive: the stream id modulo 4096. File: the reel. */
  id: number;
  /** Seconds. */
  value: number;
}

const wrap = 2 ** 28;

/** How far behind the wall clock a live or archive frame is, in seconds. */
export function behindLive(b: Beacon, now = Date.now()): number {
  const stamp = Math.floor(now / 100) % wrap;
  return ((stamp - Math.round(b.value * 10) + wrap) % wrap) / 10;
}

export interface Picture {
  width: number;
  height: number;
  time: number;
  paused: boolean;
  duration: number;
}

/** The biggest video on the page with a frame in it. */
export async function picture(page: Page): Promise<Picture | null> {
  return page.evaluate(() => {
    const video = [...document.querySelectorAll('video')]
      .filter((v) => v.videoWidth > 0 && v.readyState >= 2)
      .sort((a, b) => b.clientWidth * b.clientHeight - a.clientWidth * a.clientHeight)[0];
    if (!video) return null;
    return {
      width: video.videoWidth,
      height: video.videoHeight,
      time: video.currentTime,
      paused: video.paused,
      duration: video.duration,
    };
  });
}

/** Wait until a real picture is moving: a frame is there and the clock runs. */
export async function waitForPicture(page: Page, timeout = 15_000): Promise<Picture> {
  let first: number | undefined;
  let latest: Picture | null = null;
  await expect
    .poll(
      async () => {
        latest = await picture(page);
        if (!latest || latest.paused) return false;
        first ??= latest.time;
        return latest.time - first > 0.3;
      },
      { message: 'no moving picture', timeout, intervals: [50, 100, 200] },
    )
    .toBe(true);
  return latest as unknown as Picture;
}

/** The beacon of the frame on screen, or null when there is none to read. */
export async function readBeacon(page: Page): Promise<Beacon | null> {
  const bits = await page.evaluate(() => {
    const video = [...document.querySelectorAll('video')]
      .filter((v) => v.videoWidth > 0 && v.readyState >= 2)
      .sort((a, b) => b.clientWidth * b.clientHeight - a.clientWidth * a.clientHeight)[0];
    if (!video) return null;
    const { videoWidth: w, videoHeight: h } = video;
    const canvas = document.createElement('canvas');
    canvas.width = w;
    canvas.height = h;
    const ctx = canvas.getContext('2d', { willReadFrequently: true });
    if (!ctx) return null;
    ctx.drawImage(video, 0, 0, w, h);
    const y = h - Math.floor(h / 24 / 2) - 1;
    const row = ctx.getImageData(0, y, w, 1).data;
    return Array.from({ length: 48 }, (_, i) => {
      const x = Math.floor(((i + 0.5) * w) / 48) * 4;
      return (row[x]! + row[x + 1]! + row[x + 2]!) / 3 > 128 ? 1 : 0;
    });
  });
  if (!bits || bits[0] !== 1 || bits[1] !== 0 || bits[47] !== 1) return null;
  if (bits.slice(2, 47).reduce((n: number, b) => n + b, 0) % 2 !== 0) return null;
  const read = (from: number, n: number) => bits.slice(from, from + n).reduce((v: number, b) => v * 2 + b, 0);
  const kind = ({ 1: 'live', 2: 'file', 3: 'archive' } as const)[read(2, 4) as 1 | 2 | 3];
  if (!kind) return null;
  return { kind, id: read(6, 12), value: read(18, 28) / 10 };
}

/** The beacon, waiting for a readable frame. */
export async function beacon(page: Page): Promise<Beacon> {
  let got: Beacon | null = null;
  await expect.poll(async () => (got = await readBeacon(page)), { message: 'no beacon on screen' }).not.toBeNull();
  return got as unknown as Beacon;
}
