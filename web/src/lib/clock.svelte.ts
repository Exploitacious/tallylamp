import { createSubscriber } from 'svelte/reactivity';

/**
 * The house clock: the server's time, not this device's. Read `clock.minute` or `clock.second` in a component and it
 * is drawn again when they change; nothing ticks when nobody looks.
 */
class Clock {
  #offset = 0;
  #seconds = createSubscriber((update) => {
    const t = setInterval(update, 1000);
    return () => clearInterval(t);
  });
  #minutes = createSubscriber((update) => {
    let t: ReturnType<typeof setTimeout>;
    const next = () => {
      t = setTimeout(
        () => {
          update();
          next();
        },
        60_000 - (this.ms() % 60_000) + 20,
      );
    };
    next();
    const seen = () => document.visibilityState === 'visible' && update();
    document.addEventListener('visibilitychange', seen);
    return () => {
      clearTimeout(t);
      document.removeEventListener('visibilitychange', seen);
    };
  });

  /** The server said what time it is. */
  set(now: number): void {
    const off = now * 1000 - Date.now();
    if (Math.abs(off - this.#offset) > 1500) this.#offset = off;
  }
  ms(): number {
    return Date.now() + this.#offset;
  }
  /** Unix seconds, without following. */
  now(): number {
    return Math.floor(this.ms() / 1000);
  }
  /** Unix seconds, drawn again every second. */
  get second(): number {
    this.#seconds();
    return this.now();
  }
  /** Unix seconds, drawn again every minute. */
  get minute(): number {
    this.#minutes();
    return this.now();
  }
}

export const clock = new Clock();
