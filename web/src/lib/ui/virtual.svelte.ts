import { untrack } from 'svelte';
import { scrollParent } from '../focus';
import { afterFrame } from '../quiet';

/**
 * The part of a long line of equal steps that is worth drawing: what can be seen plus some on each side. Used by shelves
 * (sideways, inside their own scroller) and by grids and lists (down the page, or inside a scroller).
 */
export interface SpanOptions {
  count: number;
  /** Length of one step in CSS pixels, gap included. */
  size: number;
  /** Extra length to draw on each side, as a share of what can be seen. */
  over?: number;
}

/** Lines whose reserve is to be made after the next frame. All are measured before any is drawn, so the page is laid out once. */
const waiting = new Set<Span>();
function reserve(): void {
  const all = [...waiting].map((s) => [s, s.view()] as const);
  waiting.clear();
  for (const [s, view] of all) s.measure(view);
}

export class Span {
  first = $state(0);
  /** One past the last. */
  last = $state(0);
  /** The first step that can really be seen, and the last. */
  seen = $state.raw<[number, number]>([0, 0]);
  readonly axis: 'x' | 'y';
  #read: () => SpanOptions;
  #el: HTMLElement | undefined;
  #scroller: HTMLElement | null = null;

  constructor(axis: 'x' | 'y', read: () => SpanOptions) {
    this.axis = axis;
    this.#read = read;
    // What fits, for the first paint, before anything can be measured. The reserve comes after it.
    const { count, size } = untrack(read);
    const room = axis === 'x' ? innerWidth : innerHeight;
    this.last = Math.min(count, Math.ceil((room * (axis === 'x' ? 1 : 1.3)) / Math.max(size, 20)));
    let first = true;
    $effect(() => {
      const { count, size } = this.#read();
      void count;
      void size;
      // The first measure comes from the resize observer, after layout: asking here would lay the page out once per shelf.
      if (first) first = false;
      else untrack(() => this.measure());
    });
  }

  /** Attach to the element that is as long as all steps together. */
  attach = (el: HTMLElement) => {
    this.#el = el;
    this.#scroller = this.axis === 'x' ? el.parentElement : scrollParent(el);
    const target: HTMLElement | Window = this.#scroller ?? window;
    const measure = () => this.measure();
    target.addEventListener('scroll', this.scrolled, { passive: true });
    const sized = new ResizeObserver(this.axis === 'x' ? this.scrolled : measure);
    sized.observe(this.#scroller ?? document.documentElement);
    if (!this.#scroller) addEventListener('resize', measure);
    return () => {
      target.removeEventListener('scroll', this.scrolled);
      removeEventListener('resize', measure);
      sized.disconnect();
      this.#el = undefined;
    };
  };

  get scroller(): HTMLElement | null {
    return this.#scroller;
  }

  /** How far the start of the content is behind the start of what can be seen, and how much can be seen. */
  view(): { start: number; length: number } {
    const el = this.#el;
    if (!el) return { start: 0, length: 0 };
    const r = el.getBoundingClientRect();
    if (this.axis === 'x') {
      const s = this.#scroller!.getBoundingClientRect();
      return { start: s.left - r.left, length: s.width };
    }
    const s = this.#scroller?.getBoundingClientRect();
    return { start: (s?.top ?? 0) - r.top, length: s?.height ?? innerHeight };
  }

  /**
   * What can be seen is drawn at once. When it already is, and only the reserve around it would change, that waits until the
   * frame is on screen: a press or a turn of the wheel is answered first and the next rows are made after it.
   */
  scrolled = (): void => {
    if (waiting.has(this)) return;
    const { count, size } = this.#read();
    const { start, length } = this.view();
    const a = Math.max(0, Math.floor(start / size));
    const b = Math.min(count, Math.ceil((start + length) / size));
    if (a < this.first || b > this.last) return this.measure();
    if (!waiting.size) afterFrame(reserve);
    waiting.add(this);
  };

  measure({ start, length } = this.view()): void {
    const { count, size, over = 0.6 } = this.#read();
    if (!this.#el || size <= 0) return;
    const a = Math.floor(start / size);
    const b = Math.ceil((start + length) / size);
    const extra = Math.ceil((length * over) / size);
    const first = Math.max(0, Math.min(count, a - extra));
    const last = Math.max(first, Math.min(count, b + extra));
    if (first !== this.first) this.first = first;
    if (last !== this.last) this.last = last;
    const s0 = Math.max(0, Math.min(count, a));
    const s1 = Math.max(s0, Math.min(count, b));
    if (s0 !== this.seen[0] || s1 !== this.seen[1]) this.seen = [s0, s1];
  }

  /** Scrolls a step into sight. `margin` keeps that much of its neighbors in view. */
  show(i: number, behavior: ScrollBehavior, margin = 0, pad: [number, number] = [0, 0]): void {
    const { size } = this.#read();
    const { start, length } = this.view();
    const from = i * size - margin - pad[0];
    const to = (i + 1) * size + margin + pad[1];
    let by = 0;
    if (from < start) by = from - start;
    else if (to > start + length) by = to - (start + length);
    if (Math.abs(by) < 1) return;
    const target: HTMLElement | Window = this.#scroller ?? window;
    target.scrollBy(this.axis === 'x' ? { left: by, behavior } : { top: by, behavior });
  }
}

const now = () => parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
let px = $state(now());
const again = () => {
  const is = now();
  if (is !== px) px = is;
};
addEventListener('resize', again);
new MutationObserver(again).observe(document.documentElement, { attributes: true, attributeFilter: ['data-tv'] });
// Somebody's own text size may change while a page is open, and nothing says so: a box as wide as a rem does.
const probe = document.body.appendChild(document.createElement('i'));
probe.style.cssText = 'position:absolute;top:0;width:1rem;visibility:hidden';
new ResizeObserver(again).observe(probe);

/** Rem in CSS pixels right now: TV mode and the reader's own font size change it. What is laid out by it follows. */
export const rem = () => px;
