import type { Card, Target } from '../api/types';

/**
 * What this screen remembers about playing: how a channel's picture is shaped here, which voices and subtitles a show was
 * watched with, and what was on when the page was closed or reloaded. Small, bounded, and never needed: when it cannot be read
 * everything starts as usual.
 */
function read<T>(store: Storage, key: string): T | undefined {
  try {
    return (JSON.parse(store.getItem(key) ?? 'null') as T | null) ?? undefined;
  } catch (err) {
    console.warn(`"${key}" could not be read back`, err);
    return undefined;
  }
}
function write(store: Storage, key: string, value: unknown): void {
  try {
    if (value === undefined) store.removeItem(key);
    else store.setItem(key, JSON.stringify(value));
  } catch (err) {
    console.warn(`"${key}" was not kept`, err); // full, or not allowed here
  }
}

/** A few hundred small answers by key; the ones not used for longest go first. */
export class Notes<T> {
  readonly #name: string;
  readonly #most: number;
  #all: Map<string, T> | undefined;

  constructor(name: string, most = 300) {
    this.#name = name;
    this.#most = most;
  }
  #map(): Map<string, T> {
    if (!this.#all) {
      const had = read<[string, T][]>(localStorage, this.#name);
      this.#all = new Map(Array.isArray(had) ? had : []);
    }
    return this.#all;
  }
  get(key: string): T | undefined {
    return this.#map().get(key);
  }
  /** `undefined` forgets it. */
  set(key: string, value: T | undefined): void {
    const m = this.#map();
    m.delete(key);
    if (value !== undefined) m.set(key, value);
    while (m.size > this.#most) m.delete(m.keys().next().value!);
    write(localStorage, this.#name, [...m]);
  }
}

/** How the picture fills the screen. */
export type Shape = 'fit' | 'fill' | 'stretch' | 'old';
export const shapes = new Notes<Shape>('tl-shapes');

/** The voices and subtitles somebody chose for a show, by language and name: track numbers differ from file to file. */
export interface TrackMemory {
  audio?: { lang: string; label: string } | undefined;
  /** null is off, on purpose. */
  text?: { lang: string; label: string } | null | undefined;
  /** Seconds the subtitles are shown later. */
  delay?: number | undefined;
}
export const tracks = new Notes<TrackMemory>('tl-tracks');
/** Every episode of a show shares what was chosen; everything else stands for itself. */
export const trackKey = (profile: string | undefined, key: string): string =>
  `${profile ?? ''} ${key.startsWith('s:') ? key.split('/')[0] : key}`;

/** What was on, for a page that comes back: a reload, a crash, a phone that dropped the tab. */
export interface Left {
  target: Target;
  card: Card | undefined;
  /** Seconds, or unix seconds for live that was behind. Not set at the live edge. */
  at: number | undefined;
  live: boolean;
  paused: boolean;
  quality: string;
  rate: number;
  /** Unix milliseconds. */
  when: number;
  /** When somebody last did something about a place here, in the same. */
  acted?: number | undefined;
}
const LEFT = 'tl-left';
const FRESH = 10 * 60_000;

/** Kept with the tab, so another tab does not start playing the same thing. */
export const keepLeft = (left: Left | undefined): void => write(sessionStorage, LEFT, left);
export function takeLeft(now = Date.now()): Left | undefined {
  const left = read<Left>(sessionStorage, LEFT);
  return left && left.target?.key && now - left.when < FRESH ? left : undefined;
}

const NIGHT = 'tl-night';
export const night = {
  get on(): boolean {
    return read<boolean>(localStorage, NIGHT) === true;
  },
  set on(v: boolean) {
    write(localStorage, NIGHT, v || undefined);
  },
};
const VOLUME = 'tl-volume';
export const volumeKept = {
  read: () => read<{ volume: number; muted: boolean }>(localStorage, VOLUME),
  write: (v: { volume: number; muted: boolean }) => write(localStorage, VOLUME, v),
};
