import type { Scope } from './api';

/**
 * A person's own lists of channels, and the sheets that ask about them. The sheets are drawn by the frame, so any menu can open
 * them. What changes a list is in api/acts.ts.
 */
class Lists {
  /** Channels somebody wants to put on a list. */
  adding = $state.raw<{ keys: string[]; what: string } | undefined>(undefined);
  /** The list being given another name. */
  naming = $state.raw<Scope | undefined>(undefined);

  /** `what`: the channel's name, or "3 channels". */
  add(keys: string[], what: string): void {
    if (keys.length) this.adding = { keys, what };
  }
}
export const lists = new Lists();
