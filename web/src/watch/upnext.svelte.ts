import { session as person } from '../lib/api';
import { player } from '../lib/player';

/**
 * The next episode, offered from the credits on. It starts by itself after ten seconds unless the person said no, or does not want
 * that at all; the count stands still while the picture does.
 */
const WAIT = 10_000;

class UpNext {
  /** The session somebody said no in. Going back and watching the end again does not ask again. */
  #refused = $state('');
  /** Milliseconds counted so far. */
  #gone = $state(0);

  shown = $derived(
    !!player.next &&
      !player.tune &&
      player.status !== 'conflict' &&
      (player.credits || player.status === 'ended') &&
      player.status !== 'failed' &&
      player.session?.id !== this.#refused,
  );
  /** What is missing in between, in the server's words: then nothing starts by itself. */
  note = $derived(player.session?.nextNote);
  counts = $derived(this.shown && !this.note && person.prefs.autoNext && player.sleep.choice !== 'end');
  /** 0 to 1. */
  part = $derived(this.counts ? Math.min(1, this.#gone / WAIT) : 0);
  left = $derived(Math.max(0, Math.ceil((WAIT - this.#gone) / 1000)));

  /** Call it every so often while the player is open, with the milliseconds since the last time. */
  tick(ms: number): void {
    if (!this.counts) {
      if (this.#gone) this.#gone = 0;
      return;
    }
    if (player.status !== 'playing' && player.status !== 'ended') return;
    this.#gone += ms;
    if (this.#gone >= WAIT) this.#go(false);
  }
  now(): void {
    this.#go(true);
  }
  #go(taken: boolean): void {
    this.#gone = 0;
    player.goOn(taken);
  }
  /** False when there was nothing to say no to. */
  refuse(): boolean {
    if (!this.shown || !player.session) return false;
    this.#refused = player.session.id;
    this.#gone = 0;
    return true;
  }
}
export const upNext = new UpNext();
