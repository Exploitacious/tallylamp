import { tick } from 'svelte';
import { notices } from '../api';
import { keys, recover } from '../focus';
import { router } from '../../router';
import type { IconName } from './icons';

/**
 * Menus: right click, a long press, the Menu key, the `.` key, or a held OK on a remote. One menu is open at a time; it is
 * drawn by `MenuHost`, as a menu near the pointer or as a sheet from the bottom on a phone.
 *
 * A line does what its words said when the menu opened. So the lines are made then, by a function that is handed what they
 * act on, and a `run` reads nothing that can change meanwhile (run.test.ts). A thing with a stamp goes with that stamp,
 * and the server refuses it once it has another; of anything else the line says with `moved` when its words are not so
 * any more.
 *
 *   <a {@attach contextMenu(() => itemsFor(card), () => card.title)}>
 *   menu.open(items, { at: button, title: 'Sort' })
 */
export interface MenuItem {
  label: string;
  icon?: IconName | undefined;
  /** What else it does, in a few words. */
  note?: string | undefined;
  /** Set on choices: draws a tick when true. */
  checked?: boolean | undefined;
  disabled?: boolean;
  /** The key that does the same. */
  hint?: string;
  /** How many there are of it, at the right. */
  count?: number | undefined;
  /** Left out: the row only says something, such as who else is watching. It is not drawn as something to press. */
  run?: (() => void) | undefined;
  /** A sentence once what the line speaks of is not so any more: the menu closes and says it. */
  moved?: (() => string | undefined) | undefined;
}
/** `null` draws a line between groups. */
export type MenuItems = (MenuItem | null | false | undefined)[];

interface Open {
  items: (MenuItem | null)[];
  title: string;
  /** Where to hang it: an element, or the point that was pressed. */
  at: DOMRect;
  point: boolean;
  /** At least as wide as what opened it. */
  match: boolean;
  back: HTMLElement | null;
}

const HOLD = 450;

class MenuStore {
  now = $state.raw<Open | null>(null);
  /** One was asked for whose items are still on their way: the frame fetches what draws it in the same moment. */
  asked = $state(false);
  #drop: (() => void) | undefined;
  /** Counts the askings: what comes late, after a newer one, is not opened. */
  #turn = 0;

  /**
   * True when a menu opens, now or in a moment. `items` may still be on its way (`laterMenu` in actions.ts). Where it hangs and
   * where the focus goes back to are read at the press, and it does not open over another page than the one it was asked on.
   */
  open(
    items: MenuItems | Promise<MenuItems>,
    opts: { at: Element | { x: number; y: number }; title?: string; match?: boolean },
  ): boolean {
    const turn = ++this.#turn;
    const point = !(opts.at instanceof Element);
    const at = opts.at instanceof Element ? opts.at.getBoundingClientRect() : new DOMRect(opts.at.x, opts.at.y, 0, 0);
    const back = document.activeElement as HTMLElement | null;
    const show = (all: MenuItems): boolean => {
      const list = all.filter((i): i is MenuItem | null => i !== false && i !== undefined);
      if (!list.some(Boolean)) return false;
      // A line stands between two groups: none where the group above or below it has nothing in it for this one.
      while (list[0] === null) list.shift();
      while (list.at(-1) === null) list.pop();
      this.close();
      this.now = { items: list, title: opts.title ?? '', at, point, match: opts.match ?? false, back };
      this.#drop = router.pushLayer(() => this.#closed());
      return true;
    };
    if (!(items instanceof Promise)) return show(items);
    this.asked = true;
    const page = router.entryId;
    void items.then(
      (all) => void (turn === this.#turn && page === router.entryId && show(all)),
      (err: unknown) => notices.fail(err),
    );
    return true;
  }
  close(): void {
    this.#drop?.();
    this.#closed();
  }
  #closed(): void {
    const was = this.now;
    this.now = null;
    this.#drop = undefined;
    // Once the menu is out of the document: what is under an open one cannot take focus.
    void tick().then(() => {
      if (!was || this.now || (document.activeElement && document.activeElement !== document.body)) return;
      if (was.back?.isConnected) was.back.focus({ preventScroll: true });
      else recover(); // it was hidden or deleted from the menu itself
    });
  }
  choose(item: MenuItem): void {
    if (item.disabled || !item.run) return;
    this.close();
    item.run();
  }
}
export const menu = new MenuStore();

type Items = () => MenuItems | Promise<MenuItems>;
const providers = new WeakMap<Element, { items: Items; title: () => string }>();

/** Gives an element a menu. Nothing is listened to here: a wall of posters would pay for it hundreds of times. */
export function contextMenu(items: Items, title: () => string = () => '') {
  return (el: Element) => {
    providers.set(el, { items, title });
    return () => {
      providers.delete(el);
    };
  };
}

function owner(from: EventTarget | null): Element | null {
  for (let el = from instanceof Element ? from : null; el; el = el.parentElement) if (providers.has(el)) return el;
  return null;
}
function openFor(el: Element | null, at?: { x: number; y: number }): boolean {
  const p = el && providers.get(el);
  if (!p) return false;
  return menu.open(p.items(), { at: at ?? el, title: p.title() });
}

/** The ways in, once for the whole page: right click, a long press, and the keys of the key map. */
export function bindMenus(): () => void {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let from = { x: 0, y: 0 };
  let opened = false;
  const down = (e: PointerEvent) => {
    opened = false;
    clearTimeout(timer);
    if (e.pointerType === 'mouse') return;
    const el = owner(e.target);
    if (!el) return;
    from = { x: e.clientX, y: e.clientY };
    timer = setTimeout(() => {
      opened = openFor(el, from);
      if (opened) navigator.vibrate?.(8);
    }, HOLD);
  };
  const move = (e: PointerEvent) => {
    if (Math.hypot(e.clientX - from.x, e.clientY - from.y) > 8) clearTimeout(timer);
  };
  const end = () => clearTimeout(timer);
  const click = (e: Event) => {
    if (!opened) return;
    e.preventDefault(); // the finger that opened the menu is not a press
    e.stopPropagation();
    opened = false;
  };
  const context = (e: MouseEvent) => {
    const el = owner(e.target);
    if (!el) return;
    e.preventDefault();
    if (!opened && !menu.now)
      openFor(el, e.clientX === 0 && e.clientY === 0 ? undefined : { x: e.clientX, y: e.clientY });
  };
  document.addEventListener('pointerdown', down, { passive: true });
  document.addEventListener('pointermove', move, { passive: true });
  document.addEventListener('pointerup', end, { passive: true });
  document.addEventListener('pointercancel', end, { passive: true });
  document.addEventListener('click', click, true);
  document.addEventListener('contextmenu', context);
  const off = keys.bind('global', { menu: () => (openFor(owner(document.activeElement)) ? undefined : false) });
  return () => {
    clearTimeout(timer);
    document.removeEventListener('pointerdown', down);
    document.removeEventListener('pointermove', move);
    document.removeEventListener('pointerup', end);
    document.removeEventListener('pointercancel', end);
    document.removeEventListener('click', click, true);
    document.removeEventListener('contextmenu', context);
    off();
  };
}
