import { api, data, type ApiError, type Card, type Results } from '../api';
import { recent } from './recent.svelte';

/**
 * What is being looked for, shared by the search over a page and the search page itself.
 *
 * Every key asks at once: the server answers in a few milliseconds. What was found stays on screen until something newer is here, so
 * nothing blinks between two letters; an answer that comes late, after a newer one, is thrown away.
 */
export interface Asked {
  q: string;
  all: boolean;
}

/** Two questions on their way are enough: on a slow connection the letters in between are skipped, not queued. */
const FLYING = 2;
const SLOW = 400;
/** For this long the last words are still there when search opens again, marked so that typing replaces them. */
const KEEP = 90_000;

const clean = (q: string) => q.trim().replace(/\s+/g, ' ');

export class Finder {
  /** As typed. */
  q = $state('');
  /** Other languages, other countries and empty event channels too. */
  all = $state(false);
  /** The newest answer, and the question it answers. */
  found = $state.raw<Results | undefined>(undefined);
  answers = $state.raw<Asked | undefined>(undefined);
  /** Channels whose number starts with the digits typed. */
  numbers = $state.raw<Card[]>([]);
  error = $state.raw<ApiError | undefined>(undefined);
  /** The answer is taking long enough to say so. */
  slow = $state(false);
  /** The search that lies over the page is open. */
  open = $state(false);

  words = $derived(clean(this.q));
  /** `>` asks for something to be done instead of found. */
  command = $derived(this.words.startsWith('>'));
  current = $derived(this.answers?.q === this.words && this.answers.all === this.all);

  #turn = 0;
  #shown = 0;
  #flying = 0;
  #again = false;
  #late: ReturnType<typeof setTimeout> | undefined;
  #waiting: ((r: Results | undefined) => void)[] = [];
  #left = 0;

  /** The person typed. */
  type(q: string): void {
    if (q === this.q) return;
    if (clean(q) !== this.words) this.all = false;
    this.q = q;
    void this.#ask();
  }
  everything(on: boolean): void {
    this.all = on;
    void this.#ask();
  }
  retry(): void {
    this.error = undefined;
    void this.#ask(true);
  }

  show(): void {
    if (Date.now() - this.#left > KEEP) this.type('');
    this.open = true;
  }
  hide(): void {
    this.#left = Date.now();
    this.open = false;
  }

  /** The answer to what is typed right now, for someone who presses Enter faster than it comes. */
  settled(): Promise<Results | undefined> {
    if (this.current || !this.words || this.command) return Promise.resolve(this.found);
    return new Promise((done) => {
      this.#waiting.push(done);
      if (!this.#flying) void this.#ask(); // else it is on its way, or next
    });
  }
  /** What Enter does with the answer. Set by whoever shows it; one that was pressed before that is done then. */
  #act: ((open: boolean) => void) | undefined;
  #owed: boolean | undefined;
  onenter(act: (open: boolean) => void): () => void {
    this.#act = act;
    if (this.#owed !== undefined) act(this.#owed);
    this.#owed = undefined;
    return () => {
      if (this.#act === act) this.#act = undefined;
    };
  }
  /** Enter plays the best answer to exactly these words, however fast it was pressed. `open` goes to its page instead. */
  async enter(open = false): Promise<void> {
    const words = this.words;
    if (!words) return;
    await this.settled();
    if (words !== this.words) return;
    if (this.#act) this.#act(open);
    else this.#owed = open;
  }
  /** These words led somewhere: worth offering again. */
  used(): void {
    if (this.words && !this.command) recent.add(this.words);
  }

  async #ask(anew = false): Promise<void> {
    const asked: Asked = { q: this.words, all: this.all };
    const turn = ++this.#turn;
    if (!asked.q || this.command) {
      this.#shown = turn;
      this.error = undefined;
      this.numbers = [];
      this.#calm();
      this.#tell(undefined);
      return;
    }
    const kept = data.search(asked.q, asked.all);
    const had = kept.peek();
    if (had && !anew) this.#take(turn, asked, had);
    if (this.#flying >= FLYING) {
      this.#again = true;
      return;
    }
    this.#late ??= setTimeout(() => (this.slow = true), SLOW);
    this.#flying++;
    try {
      const [value, numbers] = await Promise.all([anew ? kept.refresh() : kept.warm(), this.#numbers(asked.q)]);
      if (value && !kept.error) this.#take(turn, asked, value, numbers);
      else if (turn === this.#turn) {
        this.error = kept.error;
        this.#calm();
        this.#tell(undefined);
      }
    } finally {
      this.#flying--;
      if (this.#again) {
        this.#again = false;
        void this.#ask();
      }
    }
  }

  async #numbers(q: string): Promise<Card[]> {
    if (!/^[1-9]\d{0,3}$/.test(q)) return []; // no channel's number begins with 0, and the server refuses to look for one
    try {
      return await api.tune(q);
    } catch {
      return []; // the search itself fails too, and says so
    }
  }

  #take(turn: number, asked: Asked, value: Results, numbers?: Card[]): void {
    if (turn < this.#shown) return; // something newer is on screen
    this.#shown = turn;
    this.found = value;
    this.answers = asked;
    if (numbers) this.numbers = numbers;
    this.error = undefined;
    if (!this.current) return;
    this.#calm();
    this.#tell(value);
  }
  #calm(): void {
    clearTimeout(this.#late);
    this.#late = undefined;
    this.slow = false;
  }
  #tell(value: Results | undefined): void {
    for (const done of this.#waiting.splice(0)) done(value);
  }
}

export const finder = new Finder();
