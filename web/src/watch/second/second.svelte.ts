import type { Card, Target } from '../../lib/api';

/**
 * The second picture, in a corner of the player (docs/LINE.md, "A second picture"). It is here while the player page is: what was
 * picked, which of the two has the sound, and where it stands. The session behind it belongs to Second.svelte.
 */
class Second {
  want = $state.raw<{ card: Card; target: Target } | undefined>(undefined);
  /** The sound is the small picture's. */
  sound = $state(false);
  /** 0 is the top left, then clockwise. */
  corner = $state(1);
  big = $state(false);

  show(card: Card, target: Target): void {
    this.want = { card, target };
  }
  close(): void {
    this.want = undefined;
    this.sound = false;
    this.big = false;
  }
}
export const second = new Second();
