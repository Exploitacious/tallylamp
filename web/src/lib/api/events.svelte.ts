import { streamUrl } from './client';
import type * as T from './types';

/**
 * The server-sent event connection: one per tab, always trying.
 *
 * It backs off when the server is away, notices a connection that died without saying so, and tells its listeners when it
 * is back so they can ask for what they missed, and when the server answers but does not let it in.
 */
export interface EventMap {
  hello: T.Hello;
  line: T.Line;
  screens: T.Screen[];
  stage: T.Stage;
  prompt: T.Prompt;
  unprompt: T.Gone;
  notice: T.Notice;
  stopped: T.Stopped;
  catalog: T.Catalog;
  title: { key: string };
  changed: T.Changed;
  command: T.Command;
}
const NAMES = [
  'hello',
  'line',
  'screens',
  'stage',
  'prompt',
  'unprompt',
  'notice',
  'stopped',
  'catalog',
  'title',
  'changed',
  'command',
] as const;

const SILENCE = 45_000;
const FIRST_RETRY = 500;
const LAST_RETRY = 15_000;

type Listener<K extends keyof EventMap> = (data: EventMap[K]) => void;

class Events {
  /** false after a connection was lost and before it is back. */
  up = $state(true);
  #source: EventSource | undefined;
  #listeners = new Map<string, Set<Listener<never>>>();
  #retry = FIRST_RETRY;
  #timer: ReturnType<typeof setTimeout> | undefined;
  #watchdog: ReturnType<typeof setTimeout> | undefined;
  #lost = false;
  #wanted = false;

  on<K extends keyof EventMap | 'back' | 'refused'>(
    name: K,
    fn: K extends keyof EventMap ? Listener<K> : () => void,
  ): () => void {
    const set = this.#listeners.get(name) ?? new Set();
    this.#listeners.set(name, set);
    set.add(fn as Listener<never>);
    return () => set.delete(fn as Listener<never>);
  }

  /** To the listeners: of what came in, and of what another tab of this browser says (tabs.ts). */
  tell(name: string, data: unknown): void {
    for (const fn of this.#listeners.get(name) ?? []) {
      try {
        (fn as (d: unknown) => void)(data);
      } catch (err) {
        console.error(`a listener for "${name}" failed`, err); // one bad listener must not stop the others
      }
    }
  }

  start(): void {
    if (this.#wanted) return;
    this.#wanted = true;
    this.#open();
    document.addEventListener('visibilitychange', this.#seen);
    addEventListener('online', this.#now);
  }

  stop(): void {
    this.#wanted = false;
    this.#close();
    clearTimeout(this.#timer);
    this.#lost = false;
    this.up = true;
    document.removeEventListener('visibilitychange', this.#seen);
    removeEventListener('online', this.#now);
  }

  #now = () => {
    if (!this.#wanted || this.#source?.readyState === EventSource.OPEN) return;
    clearTimeout(this.#timer);
    this.#retry = FIRST_RETRY;
    this.#open();
  };
  #seen = () => {
    if (document.visibilityState === 'visible') this.#now();
  };

  #close(): void {
    this.#source?.close();
    this.#source = undefined;
    clearTimeout(this.#watchdog);
  }

  #alive(): void {
    clearTimeout(this.#watchdog);
    this.#watchdog = setTimeout(() => this.#fail(), SILENCE);
  }

  #open(): void {
    this.#close();
    const source = new EventSource(streamUrl(), { withCredentials: true });
    this.#source = source;
    this.#alive();
    for (const name of NAMES) {
      source.addEventListener(name, (e) => {
        this.#alive();
        let data: unknown;
        try {
          data = JSON.parse((e as MessageEvent<string>).data);
        } catch (err) {
          console.error(`the "${name}" event could not be read`, err);
          return;
        }
        if (name === 'hello') {
          this.#retry = FIRST_RETRY;
          this.up = true;
        }
        this.tell(name, data);
        if (name === 'hello' && this.#lost) {
          this.#lost = false;
          this.tell('back', undefined);
        }
      });
    }
    source.addEventListener('ping', () => this.#alive());
    source.onerror = () => {
      if (this.#source !== source) return;
      if (source.readyState === EventSource.CLOSED) this.tell('refused', undefined);
      this.#fail();
    };
  }

  #fail(): void {
    this.#close();
    if (!this.#wanted) return;
    this.#lost = true;
    if (this.#retry > FIRST_RETRY * 2) this.up = false; // one quick hiccup is not worth telling anyone
    clearTimeout(this.#timer);
    this.#timer = setTimeout(() => this.#open(), this.#retry * (0.7 + Math.random() * 0.6));
    this.#retry = Math.min(this.#retry * 2, LAST_RETRY);
  }
}

export const events = new Events();
