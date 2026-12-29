import { session } from '../api';

/** The last things a person looked for, on this screen. Forgotten with everything else when the screen signs out. */
const MOST = 8;

class Recent {
  #who = '';
  #list = $state.raw<string[]>([]);

  get list(): string[] {
    const who = session.profile?.id ?? '';
    // Read in both cases: whoever draws it must hear of the first change too.
    const kept = this.#list;
    return who === this.#who ? kept : this.#read(who);
  }
  /** Another person may have taken over since the last time. */
  #turn(): void {
    const who = session.profile?.id ?? '';
    if (who === this.#who) return;
    this.#list = this.#read(who);
    this.#who = who;
  }
  #read(who: string): string[] {
    try {
      const had: unknown = JSON.parse(localStorage.getItem(`tl:recent:${who}`) ?? '[]');
      return Array.isArray(had) ? had.filter((x): x is string => typeof x === 'string').slice(0, MOST) : [];
    } catch (err) {
      console.warn('the last searches could not be read back', err);
      return [];
    }
  }
  #keep(list: string[]): void {
    this.#list = list;
    try {
      localStorage.setItem(`tl:recent:${this.#who}`, JSON.stringify(list));
    } catch (err) {
      console.warn('the last searches were not kept', err);
    }
  }
  add(words: string): void {
    this.#turn();
    this.#keep(withRecent(this.#list, words));
  }
  remove(words: string): void {
    this.#turn();
    this.#keep(this.#list.filter((w) => w !== words));
  }
  /**
   * One search back where it was, for an Undo, and nothing else: what was looked for or removed since stays as it is, in
   * another tab too.
   */
  restore(words: string, at: number): void {
    this.#turn();
    const now = this.#read(this.#who);
    if (now.includes(words)) return;
    this.#keep([...now.slice(0, at), words, ...now.slice(at)].slice(0, MOST));
  }
  clear(): void {
    this.#turn();
    this.#keep([]);
  }
}

/** Newest first. Words typed on the way to longer ones ("har" before "harbor") are one search. */
export function withRecent(list: readonly string[], words: string): string[] {
  const now = words.toLowerCase();
  return [words, ...list.filter((w) => !now.startsWith(w.toLowerCase()))].slice(0, MOST);
}

export const recent = new Recent();
