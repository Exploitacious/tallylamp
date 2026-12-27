import { untrack } from 'svelte';
import { look } from '../lib/look.svelte';

/**
 * What is over the picture, and when. The picture is alone until somebody moves, and alone again three seconds after they
 * stopped; nothing goes away under a pointer that rests on it or while something is open.
 */
export type Panel = '' | 'strip' | 'keep' | 'episodes' | 'tracks' | 'quality' | 'screens' | 'second';

const LINGER = 3000;

export class Deck {
  shown = $state(true);
  #holds = $state.raw<ReadonlySet<string>>(new Set());
  #timer: ReturnType<typeof setTimeout> | undefined;

  /** Somebody is there: show the controls, and start counting again. */
  poke(linger = LINGER): void {
    this.shown = true;
    this.#count(linger);
  }
  #count(linger = LINGER): void {
    clearTimeout(this.#timer);
    if (this.#holds.size === 0) this.#timer = setTimeout(() => (this.shown = false), linger);
  }
  /** While anything holds them the controls stay. */
  hold(why: string, on: boolean): void {
    if (this.#holds.has(why) === on) return;
    const next = new Set(this.#holds);
    if (on) next.add(why);
    else next.delete(why);
    this.#holds = next;
    if (on) clearTimeout(this.#timer);
    else if (this.shown) this.#count();
  }
  hide(): void {
    clearTimeout(this.#timer);
    this.shown = false;
  }
  stop(): void {
    clearTimeout(this.#timer);
    this.#holds = new Set();
  }
}

/** One short word about a key or a gesture: the volume, thirty seconds, twice the speed. */
export interface Flash {
  id: number;
  kind: 'play' | 'pause' | 'skip' | 'volume' | 'say';
  /** Seconds skipped, for `skip`. */
  by?: number;
  /** 0 to 1, for `volume`. */
  level?: number;
  say?: string;
}

/** What lies along the bottom of the picture, each with how far up it reaches: subtitles stand above the tallest. */
export class Under {
  #by = $state<Record<string, number>>({});

  /** How far up what can be seen reaches, in px from the lower edge. Controls that have faded cover nothing. */
  reach(controls: boolean): number {
    const { controls: c = 0, ...rest } = this.#by;
    return Math.max(controls ? c : 0, 0, ...Object.values(rest));
  }
  /** `{@attach stage.under.covers(...)}`: measured when it comes, when its size changes, and when what `tall` reads does. */
  covers = (what: string, tall: (el: HTMLElement) => number) => (el: HTMLElement) => {
    const read = () => {
      const to = tall(el);
      untrack(() => (this.#by = { ...this.#by, [what]: to }));
    };
    read();
    const seen = new ResizeObserver(read);
    seen.observe(el);
    return () => {
      seen.disconnect();
      untrack(() => {
        const { [what]: _, ...rest } = this.#by;
        this.#by = rest;
      });
    };
  };
}

class Stage {
  readonly deck = new Deck();
  readonly under = new Under();
  panel = $state<Panel>('');
  /** The nerd panel stays until it is asked to go. */
  nerd = $state(false);
  flash = $state.raw<Flash | undefined>(undefined);
  #flashes = 0;
  #gone: ReturnType<typeof setTimeout> | undefined;
  #tall = matchMedia('(max-aspect-ratio: 4/5)');
  #upright = $state(this.#tall.matches);
  #low = matchMedia('(max-height: 500px)');
  /** A phone on its side: too low for the tuning card to carry a sentence and buttons, or to share the picture with a row of controls. */
  low = $state(this.#low.matches);

  /**
   * A phone or tablet held upright: the picture sits at the top with everything else under it, so the controls never cover it
   * and never have to go away.
   */
  stacked = $derived(look.frame === 'phone' && this.#upright);

  constructor() {
    this.#tall.addEventListener('change', () => (this.#upright = this.#tall.matches));
    this.#low.addEventListener('change', () => (this.low = this.#low.matches));
  }

  say(f: Omit<Flash, 'id'>): void {
    this.flash = { ...f, id: ++this.#flashes };
    clearTimeout(this.#gone);
    this.#gone = setTimeout(() => (this.flash = undefined), f.kind === 'volume' ? 1100 : 750);
  }
  /** Presses that follow each other add up: +30, +60, +90. */
  skipped(by: number): void {
    const f = this.flash;
    const more = f?.kind === 'skip' && Math.sign(f.by ?? 0) === Math.sign(by) ? (f.by ?? 0) : 0;
    this.say({ kind: 'skip', by: more + by });
  }
  toggle(p: Panel): void {
    this.panel = this.panel === p ? '' : p;
  }
}
export const stage = new Stage();
