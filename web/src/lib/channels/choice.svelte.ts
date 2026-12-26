import { SvelteSet } from 'svelte/reactivity';
import type { ChannelFilter, ChannelsChange } from '../api/types';

/**
 * Which channels of a long list are meant: some, by their keys, or all of it, also the thousands nobody has scrolled to. All is said
 * by the list and not by its keys, so that a phone does not have to fetch them first.
 */
export class Choice {
  keys = new SvelteSet<string>();
  whole = $state(false);
  #total: () => number;
  #where: () => ChannelFilter;

  constructor(where: () => ChannelFilter, total: () => number) {
    this.#where = where;
    this.#total = total;
  }
  get count(): number {
    return this.whole ? this.#total() : this.keys.size;
  }
  has = (key: string): boolean => this.whole || this.keys.has(key);
  /** One more or one less. After "all" a press begins anew with that one: which of the others was meant nobody can say. */
  toggle(key: string): void {
    if (this.whole) {
      this.clear();
      this.keys.add(key);
    } else if (!this.keys.delete(key)) this.keys.add(key);
  }
  all(): void {
    this.keys.clear();
    this.whole = true;
  }
  /** Another list is on screen: single ones stay chosen, "all" does not mean this one. */
  leave(): void {
    if (this.whole) this.clear();
  }
  clear(): void {
    this.keys.clear();
    this.whole = false;
  }
  /** The channels as the server takes them. */
  get said(): Pick<ChannelsChange, 'keys' | 'where'> {
    return this.whole ? { where: this.#where() } : { keys: [...this.keys] };
  }
}
