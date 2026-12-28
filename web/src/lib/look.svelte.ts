import type { Prefs } from './api/types';
import { afterFrame } from './quiet';

/**
 * How this screen is drawn: theme, density, TV mode and the lean mode for weak hardware. Theme and density follow the
 * person; TV mode belongs to the screen. All of it ends up as attributes on <html>, which `public/boot.js` sets again before
 * the first paint of the next visit.
 *
 * TV mode has two sides. `remote` (data-remote): moved around with arrows and OK, at any width. `tv` (data-tv): drawn for
 * across the room, which takes the width of a television. Sizes and layouts ask `tv`; what is about the buttons asks `remote`.
 */
const STORE = 'tl-look';

interface Look {
  theme: string;
  density: string;
  /** Unset: decided by what the browser says it is. */
  tv?: boolean;
  lean?: boolean;
  /** When "Still watching?" is asked on this screen: hours, below zero minutes, 0 never. Unset: as the person chose. */
  still?: number;
}

/** Evening, until somebody says otherwise. The same in public/boot.js. */
const UNSET: Look = { theme: 'dark', density: 'auto' };

function read(): Look {
  try {
    return { ...UNSET, ...(JSON.parse(localStorage.getItem(STORE) ?? '{}') as Partial<Look>) };
  } catch (err) {
    console.warn('the look of this screen could not be read back', err);
    return UNSET;
  }
}

export const isTvBrowser = () =>
  /\b(?:smart-?tv|tizen|web0s|webos|netcast|bravia|vidaa|hbbtv|googletv|google tv|android tv|crkey|aft[a-z]{1,2}\b|roku|philipstv)/i.test(
    navigator.userAgent,
  );

class LookStore {
  #look = $state<Look>(read());
  #light = matchMedia('(prefers-color-scheme: light)');
  #systemLight = $state(this.#light.matches);
  /** Wider than a phone held upright, and not across the room: the desktop frame. */
  #roomy = matchMedia('(min-width: 1000px)');
  #isRoomy = $state(this.#roomy.matches);
  #touch = matchMedia('(hover: none)');
  touch = $state(this.#touch.matches);
  /** No television's browser is narrower. The same in public/boot.js. */
  #wide = matchMedia('(min-width: 960px)');
  #isWide = $state(this.#wide.matches);
  /** Seen to stutter during this visit. Not kept: a busy minute should not cost the shadows for good. */
  #weak = $state(false);

  theme = $derived(this.#look.theme === 'auto' ? (this.#systemLight ? 'light' : 'dark') : this.#look.theme);
  /** TV mode as it was chosen, or as the browser says. */
  remote = $derived(this.#look.tv ?? isTvBrowser());
  /** A narrower window keeps its usual layout. */
  tv = $derived(this.remote && this.#isWide);
  lean = $derived(this.#look.lean ?? (isTvBrowser() || this.#weak || (navigator.hardwareConcurrency ?? 8) <= 2));
  /** What was chosen for this screen, undefined while it decides by itself. */
  choice = $derived<{ tv?: boolean | undefined; lean?: boolean | undefined }>({
    tv: this.#look.tv,
    lean: this.#look.lean,
  });
  density = $derived(
    this.#look.density === 'auto'
      ? this.tv || !this.#isRoomy || this.touch
        ? 'comfortable'
        : 'compact'
      : this.#look.density,
  );
  frame = $derived<'tv' | 'desktop' | 'phone'>(this.tv ? 'tv' : this.#isRoomy ? 'desktop' : 'phone');

  start(): () => void {
    const media = [this.#light, this.#roomy, this.#touch, this.#wide];
    const read = () => {
      this.#systemLight = this.#light.matches;
      this.#isRoomy = this.#roomy.matches;
      this.touch = this.#touch.matches;
      this.#isWide = this.#wide.matches;
    };
    media.forEach((m) => m.addEventListener('change', read));
    const stopWatching = this.lean ? () => undefined : this.#watchFrames();
    const stopEffects = $effect.root(() => {
      $effect(() => {
        const root = document.documentElement;
        root.dataset.theme = this.theme;
        root.dataset.density = this.density;
        root.toggleAttribute('data-tv', this.tv);
        root.toggleAttribute('data-remote', this.remote);
        root.toggleAttribute('data-lean', this.lean);
        // The bar of a phone browser takes the color of the page. Read after the frame: asking now would style the page twice.
        afterFrame(() => {
          const page = getComputedStyle(root).backgroundColor;
          document.querySelector('meta[name=theme-color]')?.setAttribute('content', page);
        });
        try {
          localStorage.setItem(STORE, JSON.stringify(this.#look));
        } catch (err) {
          console.warn('the look of this screen could not be kept', err);
        }
      });
    });
    return () => {
      media.forEach((m) => m.removeEventListener('change', read));
      stopWatching();
      stopEffects();
    };
  }

  /** What the person prefers, from the server. */
  follow(p: Pick<Prefs, 'theme' | 'density'>): void {
    if (this.#look.theme !== p.theme) this.#look.theme = p.theme;
    if (this.#look.density !== p.density) this.#look.density = p.density;
  }

  /** What this screen is. `undefined` goes back to guessing. */
  setTv(on: boolean | undefined): void {
    this.#look.tv = on;
  }
  setLean(on: boolean | undefined): void {
    this.#look.lean = on;
  }
  /** Sent with every play (PlayRequest.still). */
  get still(): number | undefined {
    return this.#look.still;
  }
  setStill(hours: number | undefined): void {
    this.#look.still = hours;
  }

  /** Three long frames in a row while scrolling mean this screen is weaker than it says. */
  #watchFrames(): () => void {
    let last = 0;
    let slow = 0;
    let frame = 0;
    let until = 0;
    const tick = (t: number) => {
      if (last && t - last > 50) slow++;
      else slow = 0;
      last = t;
      if (slow >= 3 && document.visibilityState === 'visible') {
        this.#weak = true;
        stop();
        return;
      }
      frame = t < until ? requestAnimationFrame(tick) : 0;
    };
    const scrolled = () => {
      until = performance.now() + 300;
      if (!frame) {
        last = 0;
        slow = 0;
        frame = requestAnimationFrame(tick);
      }
    };
    const stop = () => {
      removeEventListener('scroll', scrolled, true);
      cancelAnimationFrame(frame);
    };
    addEventListener('scroll', scrolled, { capture: true, passive: true });
    return stop;
  }
}

export const look = new LookStore();

/** How a channel becomes a favorite on this screen: a remote has no way to a small star, it holds OK for the menu. */
export const starHint = () =>
  look.remote
    ? 'Long press OK on a channel to add it to Favorites'
    : 'Select the star on a channel to add it to Favorites';
