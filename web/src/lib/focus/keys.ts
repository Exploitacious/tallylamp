import { GLOBAL_KEYS, type ActionId, type Binding, type Scope } from './keymap';
import { isRemote, move, setRepeating, topLayer, type Dir } from './engine';
import { afterFrame } from '../quiet';
import { keyboard } from './keyboard.svelte';

/**
 * One listener for the keyboard, remotes and gamepads. It turns what was pressed into an action from the key map,
 * offers it to the handlers bound for the scopes that are active, and falls back to moving focus.
 *
 * A handler returns `false` to say "not mine", and the next one is asked.
 */
export type Handler = (press: Press) => void | false;
export interface Press {
  key: string;
  repeat: boolean;
  /** The number typed, for `digit`. */
  digit: number;
}
export type Handlers = Partial<Record<ActionId, Handler>>;

/** What remotes and odd browsers call things. Codes are for the ones that send no usable name. */
const NAMES: Record<string, string> = {
  ' ': 'Space',
  Spacebar: 'Space',
  GoBack: 'Back',
  BrowserBack: 'Back',
  XF86Back: 'Back',
  Cancel: 'Back',
  BrowserSearch: 'Search',
  LaunchSearch: 'Search',
  XF86Search: 'Search',
  ColorF0Red: 'ColorRed',
  ColorF1Green: 'ColorGreen',
  ColorF2Yellow: 'ColorYellow',
  ColorF3Blue: 'ColorBlue',
  XF86RaiseChannel: 'ChannelUp',
  XF86LowerChannel: 'ChannelDown',
  XF86AudioPlay: 'MediaPlayPause',
  XF86PlayBack: 'MediaPlayPause',
  XF86AudioStop: 'MediaStop',
  XF86AudioRewind: 'MediaRewind',
  XF86AudioNext: 'MediaFastForward',
  XF86Info: 'Info',
  ChannelGuide: 'Guide',
  ChannelList: 'Guide',
  NavigateReturn: 'Last',
  MediaLast: 'Last',
  ClosedCaptionToggle: 'Subtitle',
  Select: 'Enter',
  Accept: 'Enter',
};
const CODES: Record<number, string> = {
  461: 'Back', // LG
  10009: 'Back', // Samsung
  27: 'Escape',
  415: 'MediaPlay',
  19: 'MediaPause',
  413: 'MediaStop',
  412: 'MediaRewind',
  417: 'MediaFastForward',
  416: 'MediaRecord',
  10252: 'MediaPlayPause',
  427: 'ChannelUp',
  428: 'ChannelDown',
  33: 'PageUp',
  34: 'PageDown',
  403: 'ColorRed',
  404: 'ColorGreen',
  405: 'ColorYellow',
  406: 'ColorBlue',
  457: 'Info',
  458: 'Guide',
  460: 'Subtitle',
};
const DIRS: Record<string, Dir> = { ArrowUp: 'up', ArrowDown: 'down', ArrowLeft: 'left', ArrowRight: 'right' };
const HOLD = 500;

/** The name of a pressed key as the key map writes it. */
export function nameOf(
  e: Pick<KeyboardEvent, 'key' | 'keyCode' | 'ctrlKey' | 'metaKey' | 'shiftKey' | 'altKey'>,
): string {
  let key = NAMES[e.key] ?? e.key;
  if (!key || key === 'Unidentified') key = CODES[e.keyCode] ?? '';
  if (key.length === 1) key = key.toLowerCase();
  if (e.altKey) return `Alt+${key}`; // the browser's own
  if (e.ctrlKey || e.metaKey) return `Mod+${key}`;
  // A shifted character ("?") already says so; a shifted named key does not.
  if (e.shiftKey && key.length > 1) return key === 'Enter' ? 'Enter+Shift' : `Shift+${key}`;
  return key;
}

const typing = (el: Element | null) =>
  !!el?.closest(
    'input:not([type=checkbox]):not([type=radio]):not([type=range]):not([type=button]),textarea,[contenteditable=true]',
  );

class Keys {
  /** What each scope answers to. Those of a page come with it (`bind`). */
  #tables: Partial<Record<Scope, readonly Binding[]>> = { global: GLOBAL_KEYS };
  #bound = new Map<Scope, Handlers[]>();
  #hold: ReturnType<typeof setTimeout> | undefined;
  #held = false;
  #down: Element | null = null;

  /** Binds handlers while a component lives: `onMount(() => keys.bind('player', {...}, PLAYER_KEYS))`. */
  bind(scope: 'global', handlers: Handlers): () => void;
  bind(scope: Scope, handlers: Handlers, table: readonly Binding[]): () => void;
  bind(scope: Scope, handlers: Handlers, table?: readonly Binding[]): () => void {
    if (table) this.#tables[scope] = table;
    const list = this.#bound.get(scope) ?? [];
    list.unshift(handlers);
    this.#bound.set(scope, list);
    return () => {
      const at = list.indexOf(handlers);
      if (at >= 0) list.splice(at, 1);
    };
  }

  active(scope: Scope): boolean {
    return scope === 'global' || (this.#bound.get(scope)?.length ?? 0) > 0;
  }

  /** The bindings the help sheet shows: what works right here, nearest first. */
  help(): Binding[] {
    return (['player', 'guide', 'global'] as const).flatMap((s) =>
      this.active(s) ? (this.#tables[s]?.filter((b) => !b.quiet) ?? []) : [],
    );
  }

  /** Runs an action as if its key had been pressed. */
  run(id: ActionId, press: Partial<Press> = {}): boolean {
    const b = Object.values(this.#tables)
      .flat()
      .find((x) => x.id === id);
    return b ? this.#offer(b, { key: '', repeat: false, digit: 0, ...press }) : false;
  }

  /** One press from anywhere. Returns true when something answered. */
  press(name: string, repeat = false): boolean {
    const inLayer = topLayer() !== document.body;
    const scopes: Scope[] = inLayer ? ['global'] : ['player', 'guide', 'global'];
    const press: Press = { key: name, repeat, digit: Number(name) };
    for (const scope of scopes) {
      for (const b of this.#tables[scope] ?? []) {
        if (!b.keys.includes(name)) continue;
        if (inLayer && !['back', 'help', 'menu'].includes(b.id) && !b.id.startsWith('media')) continue;
        if (repeat && !b.repeat) {
          if (this.#bound.get(scope)?.some((h) => h[b.id as ActionId])) return true;
          continue;
        }
        if (this.#offer(b, press)) return true;
      }
    }
    const dir = DIRS[name];
    if (dir) {
      setRepeating(repeat);
      // On a TV an arrow with nowhere to go does nothing; the page never scrolls away from under the focus. In a sheet
      // it goes on to the words past the last thing to press.
      if (move(dir)) return true;
      if (inLayer && isRemote() && (dir === 'up' || dir === 'down'))
        topLayer()
          .querySelector('.content')
          ?.scrollBy(0, dir === 'up' ? -200 : 200);
      return isRemote();
    }
    return false;
  }

  #offer(b: Binding, press: Press): boolean {
    for (const h of [...(this.#bound.get(b.scope) ?? [])]) {
      const fn = h[b.id as ActionId];
      if (fn && fn(press) !== false) return true;
    }
    return false;
  }

  start(): () => void {
    const down = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.isComposing) return;
      const name = nameOf(e);
      if (/^[a-z]$/.test(name) && e.isTrusted) keyboard.note();
      const el = document.activeElement;
      if (typing(el)) {
        const input = el as HTMLInputElement;
        const vertical = name === 'ArrowUp' || name === 'ArrowDown';
        const edge =
          isRemote() &&
          ((name === 'ArrowLeft' && input.selectionStart === 0 && input.selectionEnd === 0) ||
            (name === 'ArrowRight' && input.selectionStart === input.value?.length));
        if (
          name !== 'Escape' &&
          name !== 'Back' &&
          !name.startsWith('Mod+') &&
          !edge &&
          !(vertical && el?.tagName !== 'TEXTAREA')
        )
          return;
      }
      // A held OK opens the menu; a short one presses. Only in TV mode, where there is no right button.
      if (name === 'Enter' && isRemote() && el && el !== document.body && !typing(el)) {
        e.preventDefault();
        if (e.repeat || this.#down) return;
        this.#down = el;
        this.#held = false;
        this.#hold = setTimeout(() => {
          this.#held = true;
          this.run('menu');
        }, HOLD);
        return;
      }
      if (this.press(name, e.repeat)) e.preventDefault();
    };
    const up = (e: KeyboardEvent) => {
      setRepeating(false);
      if (nameOf(e) !== 'Enter' || !this.#down) return;
      e.preventDefault();
      clearTimeout(this.#hold);
      const el = this.#down as HTMLElement;
      this.#down = null;
      if (!this.#held && el === document.activeElement) el.click();
    };
    const gone = () => {
      clearTimeout(this.#hold);
      this.#down = null;
    };
    addEventListener('keydown', down);
    addEventListener('keyup', up);
    addEventListener('blur', gone);
    // Most have none: the code for gamepads comes when the browser says that there is one. Waiting for that wakes a part of the
    // browser, so not before the page is on screen.
    let stopPads: (() => void) | undefined;
    let over = false;
    const pad = () =>
      void import('./pads').then(
        (m) => !over && (stopPads = m.watchPads((name, repeat) => this.press(name, repeat))),
        (err: unknown) => console.warn('gamepads are not listened to', err),
      );
    const later = afterFrame(() => addEventListener('gamepadconnected', pad, { once: true }));
    return () => {
      removeEventListener('keydown', down);
      removeEventListener('keyup', up);
      removeEventListener('blur', gone);
      over = true;
      later();
      removeEventListener('gamepadconnected', pad);
      stopPads?.();
    };
  }
}

export const keys = new Keys();
