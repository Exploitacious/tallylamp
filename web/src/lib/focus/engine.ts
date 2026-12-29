/**
 * Moving focus with arrows.
 *
 * With a remote (TV mode) arrows reach everything. Elsewhere they work inside anything marked `data-nav` (shelves, grids,
 * lists, tabs), and Tab still walks the page as usual. Geometry decides where to go; a component that draws only a part of its
 * items registers a host (`navHost`) and answers for the rest. Nothing traps focus: when a host has nowhere to go it
 * says so and the search widens to its surroundings.
 *
 * Markup:
 *   data-nav="row|list|grid|free|column"   a group arrows work in; a column stands beside others, so Down ends at its end
 *   data-enter="last|first|current|near"  where focus lands when it comes in from outside (near is the default; last and
 *                                   first go back to where the person was, and differ when there is no such place)
 *   data-item                       focusable by arrows even with tabindex -1
 *   data-reveal                     scroll this whole block into view, not just the item
 *   data-autofocus                  the first thing to focus on a page in TV mode
 *   data-fk="..."                   a stable name, so Back can find the element again
 *   data-offer                      a button that will not be there for long: on a TV the next Down goes to it
 */
export type Dir = 'up' | 'down' | 'left' | 'right';

export interface NavHost {
  /** Move inside; false when there is nowhere to go in that direction. */
  move?(dir: Dir, from: HTMLElement): boolean;
  /** Focus is coming in from outside. */
  enter?(dir: Dir, from: DOMRect): boolean;
}

const hosts = new WeakMap<Element, NavHost>();

/** Svelte attachment: `<div {@attach navHost(host)}>`. */
export function navHost(host: NavHost) {
  return (el: Element) => {
    hosts.set(el, host);
    return () => {
      if (hosts.get(el) === host) hosts.delete(el);
    };
  };
}

const FOCUSABLE =
  'a[href],button:not(:disabled),input:not(:disabled):not([type=hidden]),select:not(:disabled),textarea:not(:disabled),summary,[tabindex]';

/** Moved around with a remote: TV mode at any width (lib/look.svelte.ts). */
export const isRemote = () => document.documentElement.hasAttribute('data-remote');

/** The one of a group that is open or chosen. */
const CURRENT = '[aria-current]:not([aria-current=false]),[aria-selected=true]';

function reachable(el: HTMLElement): boolean {
  if (el.tabIndex < 0 && !el.hasAttribute('data-item')) return false;
  if (el.closest('[inert],[aria-hidden=true]')) return false;
  if (el.getClientRects().length === 0) return false;
  return getComputedStyle(el).visibility !== 'hidden';
}

const candidates = (root: ParentNode) => [...root.querySelectorAll<HTMLElement>(FOCUSABLE)];
export function focusables(root: ParentNode): HTMLElement[] {
  return candidates(root).filter(reachable);
}

/** The layer arrows live in: the open sheet or menu on top, or the page. */
export function topLayer(): HTMLElement {
  const open = document.querySelectorAll<HTMLElement>('[data-layer]');
  return open[open.length - 1] ?? document.body;
}

function center(r: DOMRect) {
  return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
}

/**
 * How far `to` is from `from` in a direction; Infinity when it is not that way. Being in the same row or column
 * matters more than being close.
 */
export function distance(from: DOMRect, to: DOMRect, dir: Dir): number {
  const slack = 2;
  let along: number;
  let gap: number;
  if (dir === 'left' || dir === 'right') {
    along = dir === 'right' ? to.left - from.right : from.left - to.right;
    if (along < -slack - Math.min(from.width, to.width) / 3) return Infinity;
    if (dir === 'right' ? center(to).x <= center(from).x : center(to).x >= center(from).x) return Infinity;
    gap = Math.max(0, to.top - from.bottom, from.top - to.bottom);
    const off = Math.abs(center(to).y - center(from).y);
    return Math.max(0, along) + gap * 4 + off * 0.3 + (gap > 0 ? 200 : 0);
  }
  along = dir === 'down' ? to.top - from.bottom : from.top - to.bottom;
  if (along < -slack - Math.min(from.height, to.height) / 3) return Infinity;
  if (dir === 'down' ? center(to).y <= center(from).y : center(to).y >= center(from).y) return Infinity;
  gap = Math.max(0, to.left - from.right, from.left - to.right);
  // Left edges line up better than centers when a wide thing sits above narrow ones.
  const off = Math.min(Math.abs(center(to).x - center(from).x), Math.abs(to.left - from.left));
  // Being beside the next row costs less than skipping it: a short row under a long one is still the next one down.
  return Math.max(0, along) * 1.2 + gap * 0.5 + off * 0.3;
}

/** Asks whether something can be focused only when it would win: that question costs far more than its place does. */
function best(from: DOMRect, dir: Dir, items: HTMLElement[], not: Element | null): HTMLElement | null {
  let found: HTMLElement | null = null;
  let low = Infinity;
  for (const el of items) {
    if (el === not) continue;
    const d = distance(from, el.getBoundingClientRect(), dir);
    if (d < low && reachable(el)) {
      low = d;
      found = el;
    }
  }
  return found;
}

const reduced = () => matchMedia('(prefers-reduced-motion: reduce)').matches;
const calm = () => reduced() || document.documentElement.hasAttribute('data-lean');

let repeating = false;
/** Set by the key handler while a key is held, so scrolling does not lag behind it. */
export function setRepeating(on: boolean): void {
  repeating = on;
}
let lastScroll = 0;
/** Smooth for one press; at once when presses come faster than a smooth scroll can follow. */
export function scrollMode(): ScrollBehavior {
  const now = performance.now();
  const hurried = now - lastScroll < 260;
  lastScroll = now;
  return repeating || hurried || calm() ? 'instant' : 'smooth';
}

/** Scrolls so the element (or its block) can be seen, clear of the bars. */
export function reveal(el: HTMLElement): void {
  if (el.closest('[data-layer]')) {
    el.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: scrollMode() });
    return;
  }
  const behavior = scrollMode();
  const block = (el.closest('[data-reveal]') as HTMLElement | null) ?? el;
  const own = scrollParent(block);
  if (own && own.contains(el) && own !== document.scrollingElement)
    el.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior });
  const r = block.getBoundingClientRect();
  if (getComputedStyle(block).position === 'fixed' || el.closest('[data-fixed]')) return;
  const css = getComputedStyle(document.documentElement);
  const rem = parseFloat(css.fontSize);
  const edge = (name: string) => {
    const v = css.getPropertyValue(name).trim();
    return v.endsWith('rem') ? parseFloat(v) * rem : parseFloat(v) || 0;
  };
  const top = edge('--bar') + rem;
  const tv = document.documentElement.hasAttribute('data-tv');
  const bottom = innerHeight - rem * (tv ? 2.75 : 1.5) - (innerWidth < 1000 && !tv ? rem * 4 : 0);
  let by = 0;
  if (isRemote() && r.height < bottom - top) {
    by = r.top + r.height / 2 - (top + bottom) / 2; // the row being used sits in the middle of the picture
  } else if (r.top < top) by = r.top - top;
  else if (r.bottom > bottom) by = Math.min(r.bottom - bottom, r.top - top);
  if (Math.abs(by) > 1) scrollBy({ top: by, behavior });
}

export function scrollParent(el: Element): HTMLElement | null {
  for (let p = el.parentElement; p && p !== document.body; p = p.parentElement) {
    const o = getComputedStyle(p).overflowY;
    if (o === 'auto' || o === 'scroll') return p;
  }
  return null;
}

export function focus(el: HTMLElement): void {
  el.focus({ preventScroll: true });
  reveal(el);
}

/** Enters a group from outside, honoring what it prefers. */
function enter(group: Element, picked: HTMLElement, dir: Dir, from: DOMRect): boolean {
  if (hosts.get(group)?.enter?.(dir, from)) return true;
  const how = group.getAttribute('data-enter');
  if (how === 'current') {
    const el = group.querySelector<HTMLElement>(CURRENT);
    if (el && reachable(el)) {
      focus(el);
      return true;
    }
  }
  if (how === 'last' || how === 'first') {
    const had = lastIn.get(group);
    const el = had?.isConnected || how === 'last' ? had : focusables(group)[0];
    if (el?.isConnected && reachable(el)) {
      focus(el);
      return true;
    }
  }
  focus(picked);
  return true;
}

const lastIn = new WeakMap<Element, HTMLElement>();
let lastInMain: string | undefined;
let lastEl: HTMLElement | null = null;
/** Where it was on the page, for when it is gone. */
let lastAt = { x: 0, y: 0 };
/** The page it stood on. On another one nothing was taken away: that page begins where it says. */
let lastOn = '';

/** Where something stands on the page: its middle. */
export function where(el: Element): { x: number; y: number } {
  const r = el.getBoundingClientRect();
  return { x: r.left + r.width / 2, y: r.top + scrollY + r.height / 2 };
}
/** Takes the focus to what stands nearest to where something stood. False when there is nothing. */
export function nearest(root: ParentNode, at: { x: number; y: number }): boolean {
  let near: HTMLElement | undefined;
  let low = Infinity;
  for (const el of focusables(root)) {
    const to = where(el);
    // The same row before the same column: that is where the next one has moved up to.
    const d = Math.abs(to.x - at.x) + 3 * Math.abs(to.y - at.y);
    if (d < low) {
      low = d;
      near = el;
    }
  }
  near?.focus({ preventScroll: true });
  return !!near;
}

/**
 * What had focus was taken off the page: hidden, deleted, watched to the end. The nearest thing to where it stood takes its place,
 * so a person with a remote is not thrown back to the top. False when nothing was lost.
 */
export function recover(): boolean {
  const main = document.querySelector('main');
  if (!main || !lastEl || lastEl.isConnected || lastOn !== location.pathname) return false;
  const active = document.activeElement;
  if (active && active !== document.body && active.tagName !== 'MAIN' && !active.hasAttribute('data-offer'))
    return false;
  return nearest(main, lastAt);
}

export function watchFocus(): () => void {
  const seen = (e: FocusEvent) => {
    const el = e.target as HTMLElement;
    for (let g = el.closest('[data-nav]'); g; g = g.parentElement?.closest('[data-nav]') ?? null) lastIn.set(g, el);
    if (el.closest('main') && el.tagName !== 'MAIN') {
      lastEl = el;
      lastInMain = focusKey(el);
      lastAt = where(el);
      lastOn = location.pathname;
    }
  };
  document.addEventListener('focusin', seen);
  return () => document.removeEventListener('focusin', seen);
}

/**
 * Moves focus one step. Returns false when there is nothing that way, so the caller can do something else with the
 * key (scroll the page, open the scopes).
 */
export function move(dir: Dir): boolean {
  const layer = topLayer();
  const active = document.activeElement as HTMLElement | null;
  const tv = isRemote();
  if (!active || active === document.body || active.tagName === 'MAIN' || !layer.contains(active)) {
    if (layer === document.body && recover()) return true;
    if (!tv && layer === document.body) return false;
    return focusFirst(layer);
  }
  if (!tv && layer === document.body && !active.closest('[data-nav]')) return false;
  if (tv) {
    // A remote cannot point at Undo. The first Down after it appears goes there, once; any arrow goes back.
    if (active.hasAttribute('data-offer') && layer === document.body) {
      if (lastEl?.isConnected) lastEl.focus({ preventScroll: true });
      else recover();
      return true;
    }
    const offer = dir === 'down' && layer.querySelector<HTMLElement>('[data-offer]:not([data-seen])');
    if (offer && reachable(offer)) {
      offer.setAttribute('data-seen', '');
      offer.focus({ preventScroll: true });
      return true;
    }
  }

  for (let el: Element | null = active; el && el !== layer; el = el.parentElement) {
    if (hosts.get(el)?.move?.(dir, active)) return true;
  }
  const from = active.getBoundingClientRect();
  let group = active.closest('[data-nav]');
  // The nearest group first, then wider and wider.
  while (group && layer.contains(group)) {
    const kind = group.getAttribute('data-nav');
    const across = dir === 'left' || dir === 'right';
    if (!(kind === 'row' && !across) && !(kind === 'list' && across)) {
      const to = best(from, dir, candidates(group), active);
      if (to) return enterFrom(to, group, dir, from);
    }
    // A row that ran out sideways stays put: jumping to another row on Right is a surprise.
    if (kind === 'row' && across && !tv) return true;
    if (kind === 'column' && dir === 'down') return true;
    group = group.parentElement?.closest('[data-nav]') ?? null;
  }
  let items = candidates(layer);
  if ((dir === 'left' || dir === 'right') && active.closest('[data-nav=row]')) {
    // Sideways out of a row leads only to what stands beside it, never to the row above or below.
    items = items.filter((el) => {
      const r = el.getBoundingClientRect();
      return r.top < from.bottom && r.bottom > from.top;
    });
  }
  if (!tv && layer === document.body) items = items.filter((el) => el.closest('[data-nav]'));
  if (active.closest('main') && dir !== 'up')
    items = items.filter((el) => el.closest('main') || el.closest('[data-dock]'));
  const to = best(from, dir, items, active);
  const up = dir === 'up';
  const inPage = !!active.closest('main');
  if (!to && tv && (inPage ? up || dir === 'down' : up && active.closest('header'))) {
    // The bar is up from anywhere, even while the page is still scrolling under it. A narrow window has its places at the
    // foot instead: past the last thing of the page, and up from the bar, for a page that keeps Down to itself (the guide).
    const bar = document.querySelector<HTMLElement>(
      up && inPage ? 'header [data-enter="current"]' : 'nav.tabs[data-fixed]',
    );
    const place = bar && (bar.querySelector<HTMLElement>('[aria-current]') ?? focusables(bar)[0]);
    if (place) {
      place.focus({ preventScroll: true });
      if (up && inPage) scrollTo({ top: 0, behavior: scrollMode() });
      return true;
    }
  }
  if (!to) return false;
  if (tv && (dir === 'left' || dir === 'right') && distance(from, to.getBoundingClientRect(), dir) > innerWidth)
    return false;
  return enterFrom(to, null, dir, from);
}

/** The outermost group we were not already in decides where focus lands. */
function enterFrom(to: HTMLElement, within: Element | null, dir: Dir, from: DOMRect): boolean {
  const main = to.closest('main');
  if (
    main &&
    isRemote() &&
    dir === 'down' &&
    !document.activeElement?.closest('main') &&
    !document.activeElement?.closest('[data-layer]')
  ) {
    // Coming back down from the bar: to where the person was.
    if (lastEl?.isConnected && main.contains(lastEl) && reachable(lastEl)) {
      focus(lastEl);
      return true;
    }
  }
  let outer: Element | null = null;
  for (let g = to.closest('[data-nav]'); g && g !== within && !g.contains(document.activeElement);) {
    outer = g;
    g = g.parentElement?.closest('[data-nav]') ?? null;
  }
  if (outer) return enter(outer, to, dir, from);
  focus(to);
  return true;
}

export function focusFirst(root: ParentNode): boolean {
  const named = [...root.querySelectorAll<HTMLElement>('[data-autofocus]')].find(reachable);
  let el = named ?? focusables(root.querySelector('main') ?? root)[0] ?? focusables(root)[0];
  if (!el) return false;
  // Among tabs it is the open one: the first would scroll it out of sight.
  const open = !named && el.closest('[data-enter=current]')?.querySelector<HTMLElement>(CURRENT);
  if (open && reachable(open)) el = open;
  focus(el);
  return true;
}

/** A name for an element that survives the page being built again. */
export function focusKey(el: Element | null = document.activeElement): string | undefined {
  if (!(el instanceof HTMLElement) || !el.closest('main')) return undefined;
  const named = el.closest<HTMLElement>('[data-fk]');
  if (named) return `=${named.dataset.fk}`;
  const main = el.closest('main')!;
  const n = [...main.querySelectorAll(FOCUSABLE)].indexOf(el);
  return n < 0 ? undefined : `#${n}`;
}

export const currentFocusKey = () => focusKey() ?? lastInMain;

export function findByKey(key: string): HTMLElement | null {
  const main = document.querySelector('main');
  if (!main) return null;
  if (key.startsWith('=')) {
    const el = main.querySelector<HTMLElement>(`[data-fk="${CSS.escape(key.slice(1))}"]`);
    if (!el) return null;
    return el.matches(FOCUSABLE) ? el : el.querySelector<HTMLElement>(FOCUSABLE);
  }
  return main.querySelectorAll<HTMLElement>(FOCUSABLE)[Number(key.slice(1))] ?? null;
}

let stopSeeking: (() => void) | undefined;
/** What should have focus is not there yet. Take it when it comes, unless the person has moved on. */
function seek(take: () => boolean, patience: number): void {
  const main = document.querySelector('main');
  if (!main) return;
  const look = new MutationObserver(() => {
    if (take()) stop();
  });
  const stop = () => {
    look.disconnect();
    clearTimeout(late);
    removeEventListener('keydown', stop, true);
    removeEventListener('pointerdown', stop, true);
    stopSeeking = undefined;
  };
  const late = setTimeout(() => stop(), patience);
  addEventListener('keydown', stop, true);
  addEventListener('pointerdown', stop, true);
  look.observe(main, { childList: true, subtree: true });
  stopSeeking = stop;
}

/** After a page has been shown: back to the remembered element, or to the start of the page. */
export function settleFocus(key: string | undefined, returning: boolean): void {
  if (document.querySelector('[data-layer]')) return;
  stopSeeking?.();
  if (returning && key) {
    const el = findByKey(key);
    if (el) {
      el.focus({ preventScroll: true });
      return;
    }
    seek(() => {
      const late = findByKey(key);
      late?.focus({ preventScroll: true });
      return !!late;
    }, 1500);
  }
  const main = document.querySelector('main');
  if (!main) return;
  if (isRemote()) {
    lastEl = null;
    if (focusFirst(main)) return;
    seek(() => focusFirst(main), 15_000); // the page is still asking the server
  }
  if (!main.contains(document.activeElement)) main.focus({ preventScroll: true });
}
