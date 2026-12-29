import { SvelteSet } from 'svelte/reactivity';
import type { ChannelFilter, ChannelsChange } from '../api/types';

/**
 * Which channels of a long list are meant: some, by their keys, or all of it but a few, also the thousands nobody has scrolled
 * to. All is said by the list and not by its keys, so that a phone does not have to fetch them first.
 */
export class Choice {
  keys = new SvelteSet<string>();
  whole = $state(false);
  /** Of all of them, those taken out. */
  except = new SvelteSet<string>();
  /** How many of those have left the list since, which only the server knows: they take nothing off the number. */
  away = $state(0);
  #total: () => number;
  #where: () => ChannelFilter;

  constructor(where: () => ChannelFilter, total: () => number) {
    this.#where = where;
    this.#total = total;
  }
  get count(): number {
    return this.whole ? Math.max(0, this.#total() - this.except.size + this.away) : this.keys.size;
  }
  has = (key: string): boolean => (this.whole ? !this.except.has(key) : this.keys.has(key));
  /** One more or one less. */
  toggle(key: string): void {
    const set = this.whole ? this.except : this.keys;
    if (!set.delete(key)) set.add(key);
    // Every one taken out is nothing chosen: one that joins the list later was not meant.
    if (this.whole && !this.count) this.clear();
  }
  all(): void {
    this.clear();
    this.whole = true;
  }
  /** Another list is on screen: single ones stay chosen, "all" does not mean this one. */
  leave(): void {
    if (this.whole) this.clear();
  }
  clear(): void {
    this.keys.clear();
    this.except.clear();
    this.away = 0;
    this.whole = false;
  }
  /** The channels as the server takes them. */
  get said(): Pick<ChannelsChange, 'keys' | 'where' | 'except'> {
    if (!this.whole) return { keys: [...this.keys] };
    return { where: this.#where(), ...(this.except.size ? { except: [...this.except] } : {}) };
  }
}
