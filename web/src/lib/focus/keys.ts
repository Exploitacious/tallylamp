import { KEYMAP, type ActionId, type Binding, type Scope } from './keymap';
import { move, setRepeating, topLayer, type Dir } from './engine';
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

const byScope = (scope: Scope) => (KEYMAP as readonly Binding[]).filter((b) => b.scope === scope);
const TABLE: Record<Scope, Binding[]> = {
  player: byScope('player'),
  guide: byScope('guide'),
  global: byScope('global'),
};

const typing = (el: Element | null) =>
  !!el?.closest(
    'input:not([type=checkbox]):not([type=radio]):not([type=range]):not([type=button]),textarea,[contenteditable=true]',
  );

class Keys {
  #bound = new Map<Scope, Handlers[]>();
  #hold: ReturnType<typeof setTimeout> | undefined;
  #held = false;
  #down: Element | null = null;

  /** Binds handlers while a component lives: `onMount(() => keys.bind('player', {...}))`. */
  bind(scope: Scope, handlers: Handlers): () => void {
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
      this.active(s) ? TABLE[s].filter((b) => !b.quiet) : [],
    );
  }

  /** Runs an action as if its key had been pressed. */
  run(id: ActionId, press: Partial<Press> = {}): boolean {
    const b = (KEYMAP as readonly Binding[]).find((x) => x.id === id);
    return b ? this.#offer(b, { key: '', repeat: false, digit: 0, ...press }) : false;
  }

  /** One press from anywhere. Returns true when something answered. */
  press(name: string, repeat = false): boolean {
    const inLayer = topLayer() !== document.body;
    const scopes: Scope[] = inLayer ? ['global'] : ['player', 'guide', 'global'];
    const press: Press = { key: name, repeat, digit: Number(name) };
    for (const scope of scopes) {
      for (const b of TABLE[scope]) {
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
      // On a TV an arrow with nowhere to go does nothing; the page never scrolls away from under the focus.
      return move(dir) || document.documentElement.hasAttribute('data-tv');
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
    const tv = () => document.documentElement.hasAttribute('data-tv');
    const down = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.isComposing) return;
      const name = nameOf(e);
      if (/^[a-z]$/.test(name) && e.isTrusted) keyboard.note();
      const el = document.activeElement;
      if (typing(el)) {
        const input = el as HTMLInputElement;
        const vertical = name === 'ArrowUp' || name === 'ArrowDown';
        const edge =
          tv() &&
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
      if (name === 'Enter' && tv() && el && el !== document.body && !typing(el)) {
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
    // Asking for gamepads wakes a part of the browser: not before the page is on screen.
    let stopPads: (() => void) | undefined;
    const later = afterFrame(() => (stopPads = this.#gamepads()));
    return () => {
      removeEventListener('keydown', down);
      removeEventListener('keyup', up);
      removeEventListener('blur', gone);
      later();
      stopPads?.();
    };
  }

  /** Gamepads: the pad and left stick are arrows, the rest are the keys a remote would have. */
  #gamepads(): () => void {
    const BUTTONS: Record<number, string> = {
      0: 'Enter',
      1: 'Back',
      2: 'MediaPlayPause',
      3: 'ContextMenu',
      4: 'ChannelDown',
      5: 'ChannelUp',
      6: 'MediaRewind',
      7: 'MediaFastForward',
      8: 'Info',
      9: 'Guide',
      12: 'ArrowUp',
      13: 'ArrowDown',
      14: 'ArrowLeft',
      15: 'ArrowRight',
    };
    const since = new Map<string, { at: number; next: number }>();
    let frame = 0;
    const fire = (name: string, repeat: boolean) => {
      if (name === 'Enter') {
        if (!repeat) (document.activeElement as HTMLElement | null)?.click();
      } else this.press(name, repeat);
    };
    const poll = () => {
      frame = 0;
      const pads = navigator.getGamepads().filter((p): p is Gamepad => !!p);
      if (pads.length === 0) return;
      const now = performance.now();
      const down = new Set<string>();
      for (const p of pads) {
        p.buttons.forEach((b, i) => b.pressed && BUTTONS[i] && down.add(BUTTONS[i]));
        const [x = 0, y = 0] = p.axes;
        if (x < -0.6) down.add('ArrowLeft');
        else if (x > 0.6) down.add('ArrowRight');
        if (y < -0.6) down.add('ArrowUp');
        else if (y > 0.6) down.add('ArrowDown');
      }
      for (const name of since.keys()) if (!down.has(name)) since.delete(name);
      if (!document.hasFocus()) down.clear();
      for (const name of down) {
        const s = since.get(name);
        if (!s) {
          since.set(name, { at: now, next: now + 420 });
          fire(name, false);
        } else if (now >= s.next) {
          s.next = now + 90;
          fire(name, true);
        }
      }
      if (down.size === 0) setRepeating(false);
      frame = requestAnimationFrame(poll);
    };
    const wake = () => {
      if (!frame) frame = requestAnimationFrame(poll);
    };
    if (!('getGamepads' in navigator)) return () => undefined;
    addEventListener('gamepadconnected', wake);
    return () => {
      removeEventListener('gamepadconnected', wake);
      cancelAnimationFrame(frame);
    };
  }
}

export const keys = new Keys();
