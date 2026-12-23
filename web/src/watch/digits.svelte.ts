import { aborted, api, ApiError, notices, type Card } from '../lib/api';

/**
 * A channel number typed on a keyboard or a remote, anywhere in the app. The digits show at once, with the channels they could
 * still become; Enter takes the first, and so does waiting.
 */
const WAIT = 1400;
const LONGEST = 5;
type Ask = (n: string, o: { signal: AbortSignal }) => Promise<Card[]>;

export class Digits {
  typed = $state('');
  matches = $state.raw<Card[]>([]);
  /** Nothing has that number. */
  none = $state(false);
  #timer: ReturnType<typeof setTimeout> | undefined;
  #asked: AbortController | undefined;
  #answer: Promise<void> | undefined;
  #tune: (c: Card) => void;
  #ask: Ask;

  constructor(tune: (c: Card) => void, ask: Ask = api.tune) {
    this.#tune = tune;
    this.#ask = ask;
  }
  get active(): boolean {
    return this.typed !== '';
  }

  type(d: string): void {
    if (!this.typed && d === '0') return; // no channel starts with it
    if (this.none) this.typed = '';
    this.typed = (this.typed + d).slice(0, LONGEST);
    this.#look();
  }
  /** Takes the last digit back. */
  erase(): void {
    this.typed = this.typed.slice(0, -1);
    if (this.typed) this.#look();
    else this.clear();
  }
  clear(): void {
    clearTimeout(this.#timer);
    this.#asked?.abort();
    this.typed = '';
    this.matches = [];
    this.none = false;
  }
  /** Enter, or enough time without another digit. */
  async take(): Promise<void> {
    clearTimeout(this.#timer);
    const typed = this.typed;
    await this.#answer;
    if (this.typed !== typed || !typed) return;
    const hit = this.matches[0];
    if (hit) {
      this.clear();
      this.#tune(hit);
      return;
    }
    this.none = true;
    this.#timer = setTimeout(() => this.clear(), WAIT);
  }

  #look(): void {
    clearTimeout(this.#timer);
    this.#asked?.abort();
    this.none = false;
    const stop = new AbortController();
    this.#asked = stop;
    const typed = this.typed;
    this.#answer = (async () => {
      try {
        const cards = await this.#ask(typed, { signal: stop.signal });
        if (!stop.signal.aborted) this.matches = cards;
      } catch (err) {
        if (stop.signal.aborted || aborted(err)) return;
        if (!(err instanceof ApiError)) throw err;
        this.clear();
        notices.fail(err);
      }
    })();
    this.#timer = setTimeout(() => void this.take(), WAIT);
  }
}
