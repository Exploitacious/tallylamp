/**
 * The sleep timer. It says so a minute before, turns the sound down over the last twenty seconds, and stops the way a person
 * would: the place is saved and the line is free.
 */
import { notices } from '../api';

export type SleepChoice = 'off' | 'end' | number;

const WARN = 60;
const FADE = 20;

interface Does {
  /** A minute is left. */
  warn(): void;
  /** How loud it should be now, 0 to 1. */
  fade(part: number): void;
  stop(): void;
}

export class Sleep {
  /** Minutes, the end of what is on, or off. */
  choice = $state<SleepChoice>('off');
  /** Seconds left; undefined while it is off or waits for the end. */
  left = $state<number | undefined>(undefined);
  #until = 0;
  #warned = false;
  #does: Does;

  constructor(does: Does) {
    this.#does = does;
  }

  set(choice: SleepChoice, now = Date.now()): void {
    notices.withdraw(['sleep']); // what was said of the timer before is no longer so
    this.choice = choice;
    this.#warned = false;
    this.#until = typeof choice === 'number' ? now + choice * 60_000 : 0;
    this.left = typeof choice === 'number' ? choice * 60 : undefined;
    this.#does.fade(1);
  }

  /** A way back to the timer as it is now, for an Undo: the one that was running goes on to its own time, not a new one. */
  keep(): () => void {
    const choice = this.choice;
    const until = this.#until;
    return () => {
      this.set(choice);
      if (typeof choice !== 'number') return;
      this.#until = until;
      this.left = Math.max(0, Math.ceil((until - Date.now()) / 1000));
    };
  }

  /** Once a second. `end` is how many seconds what is on still has, when that is known. */
  tick(end: number | undefined, now = Date.now()): void {
    if (this.choice === 'off') return;
    const left = this.choice === 'end' ? end : (this.#until - now) / 1000;
    if (left === undefined) return;
    this.left = Math.max(0, Math.ceil(left));
    if (left <= WARN && !this.#warned) {
      this.#warned = true;
      this.#does.warn();
    }
    // Back in the middle of a film that was nearly over: all of it again.
    if (left > WARN + 5) this.#warned = false;
    this.#does.fade(left >= FADE ? 1 : Math.max(0, left / FADE) ** 1.5);
    if (left <= 0) {
      this.set('off');
      this.#does.stop();
    }
  }
}
