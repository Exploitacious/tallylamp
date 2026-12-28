<script lang="ts" generics="T">
  import { flushSync, tick, untrack, type Snippet } from 'svelte';
  import { focus, navHost, scrollMode, type Dir } from '../focus';
  import { look } from '../look.svelte';
  import { router } from '../../router';
  import { rem, Span } from './virtual.svelte';

  interface Props {
    /** How many there are in all. */
    total: number;
    /** The item at a place, or undefined while it is on its way. */
    get: (index: number) => T | undefined;
    /** Draws one; draws a placeholder when the item is undefined. */
    item: Snippet<[item: T | undefined, extra: { tabindex: number; width: number; index: number }]>;
    /** What can be seen, plus a screen each way: ask for it. */
    onrange?: (first: number, last: number) => void;
    label: string;
    /** Narrowest column, gaps, and the height under the picture, in rem. */
    min?: number;
    gap?: number;
    rowGap?: number;
    foot?: number;
    /** Picture width over height. */
    ratio?: number;
    /** Name in this page, to come back to the same item. */
    name?: string;
    /** What sticks to the top of the window over the grid, in rem: it covers items, so nothing is brought to rest under it. */
    under?: number;
    /** Right at the end of a row goes to what stands beside the grid instead of nowhere. */
    beside?: boolean;
    /** The first item that can be seen. Bindable, to read. */
    top?: number;
  }
  let {
    total,
    get,
    item,
    onrange,
    label,
    min = look.frame === 'phone' ? 6.25 : 10,
    gap = look.frame === 'phone' ? 0.75 : 1.25,
    rowGap = 1.5,
    foot = 3,
    ratio = 2 / 3,
    name = 'grid',
    under = 0,
    beside = false,
    top = $bindable(0),
  }: Props = $props();

  const kept = untrack(() => router.remember(`grid:${name}`, (): { at: number } => ({ at })));
  let at = $state<number>(kept?.at ?? 0);
  let el = $state<HTMLElement>();
  let wide = $state(0);
  let px = $state(rem());

  // Two at least. A phone has one only where large text leaves no two narrowest columns: half its width cuts the names.
  // With text near twice its size a column is also wider, or a name's first dozen letters do not fit in its line.
  const fewest = $derived(look.frame === 'phone' ? 1 : 2);
  const least = $derived(look.frame === 'phone' && px > 24 ? min * 1.2 : min);
  const cols = $derived(Math.max(fewest, Math.floor((wide + gap * px) / ((least + gap) * px))));
  const colW = $derived((wide - (cols - 1) * gap * px) / cols);
  const rowH = $derived(Math.round(colW / ratio + (foot + rowGap) * px));
  const rows = $derived(Math.ceil(total / cols));
  const span = new Span('y', () => ({ count: wide ? rows : 0, size: rowH, over: 0.6 }));

  const shown = $derived.by(() => {
    const out: number[] = [];
    const from = span.first * cols;
    const to = Math.min(total, span.last * cols);
    if (at < from && at < total) out.push(at); // the focused one stays, wherever the page went
    for (let i = from; i < to; i++) out.push(i);
    if (at >= to && at < total) out.push(at);
    return out;
  });

  $effect(() => {
    const [a, b] = span.seen;
    if (!wide || b <= a) return;
    const screen = b - a;
    const from = Math.max(0, (a - screen) * cols);
    const to = Math.min(total, (b + screen) * cols);
    if (to > from) untrack(() => onrange?.(from, to));
  });

  $effect(() => {
    const first = Math.min(Math.max(0, total - 1), (span.seen[0] + Math.round((under * px) / rowH)) * cols);
    if (first !== untrack(() => top)) top = first;
  });

  /** A window that changes width keeps the item at its top at its top. */
  function measure(next: number) {
    const before = { cols, rowH };
    const { start } = span.view();
    px = rem();
    if (next === wide) return;
    const had = wide > 0;
    flushSync(() => (wide = next));
    if (!had || start <= 0) return;
    const row = start / before.rowH;
    const index = Math.floor(row) * before.cols;
    const target = (Math.floor(index / cols) + (row % 1)) * rowH;
    const by = target - span.view().start;
    if (Math.abs(by) > 1) (span.scroller ?? window).scrollBy(0, by);
  }
  $effect(() => {
    void look.frame;
    if (!el) return;
    const node = el;
    const watch = new ResizeObserver(() => measure(node.clientWidth));
    watch.observe(node);
    return () => watch.disconnect();
  });
  // Known before the first paint, so Back finds a page of the right height.
  const size = (node: HTMLElement) => {
    wide = node.clientWidth;
    px = rem();
  };

  function go(i: number): boolean {
    if (i < 0 || i >= total || !el) return false;
    flushSync(() => (at = i));
    const cell = el.querySelector<HTMLElement>(`[data-index="${i}"]`);
    const target = cell?.querySelector<HTMLElement>('[data-item], a, button') ?? null;
    if (!target) {
      // Its data is on the way: bring the place into sight and land on it when it is here.
      span.show(Math.floor(i / cols), scrollMode());
      void tick().then(() => cell?.focus({ preventScroll: true }));
      return true;
    }
    focus(target);
    return true;
  }
  /** Brings an item to the top of what can be seen, and starts there when focus comes in. Focus itself stays where it is. */
  export function jump(i: number): void {
    if (!el || total === 0) return;
    const to = Math.max(0, Math.min(i, total - 1));
    flushSync(() => (at = to));
    const bars = parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--bar')) * px;
    const edge = span.scroller?.getBoundingClientRect().top ?? bars;
    (span.scroller ?? window).scrollBy({
      top: el.getBoundingClientRect().top + Math.floor(to / cols) * rowH - edge - (under + 0.75) * px,
      behavior: 'instant',
    });
    span.measure();
  }

  const host = {
    /** To where the person was, unless the wall has moved on under them: then to what is in sight. */
    enter(dir: Dir, from: DOMRect) {
      const [a, b] = span.seen;
      const row = Math.floor(at / cols);
      const first = a + Math.round((under * px) / rowH);
      if (row >= first && row < b) return go(at);
      const left = el?.getBoundingClientRect().left ?? 0;
      const col = Math.round((from.left - left) / (colW + gap * px));
      const to = (dir === 'up' ? Math.max(first, b - 2) : first) * cols + Math.max(0, Math.min(cols - 1, col));
      return go(Math.min(to, total - 1));
    },
    move(dir: Dir, from: HTMLElement) {
      const i = Number(from.closest<HTMLElement>('[data-index]')?.dataset.index ?? NaN);
      if (Number.isNaN(i)) return false;
      if (dir === 'left') return i % cols > 0 ? go(i - 1) : !look.remote;
      if (dir === 'right') return i % cols < cols - 1 && i + 1 < total ? go(i + 1) : !beside;
      if (dir === 'up') return i - cols >= 0 ? go(i - cols) : false;
      if (i + cols < total) return go(i + cols);
      return Math.floor(i / cols) < rows - 1 ? go(total - 1) : false;
    },
  };
  function keyed(e: KeyboardEvent) {
    const to = e.key === 'Home' && e.ctrlKey ? 0 : e.key === 'End' && e.ctrlKey ? total - 1 : -1;
    if (to >= 0 && go(to)) e.preventDefault();
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div
  bind:this={el}
  class="grid"
  role="list"
  aria-label={label}
  aria-busy={total === 0 || undefined}
  data-nav="grid"
  data-enter="last"
  style:height="{Math.max(0, rows * rowH - rowGap * px)}px"
  onfocusin={(e) => {
    const i = Number((e.target as HTMLElement).closest<HTMLElement>('[data-index]')?.dataset.index ?? NaN);
    if (!Number.isNaN(i)) at = i;
  }}
  onkeydown={keyed}
  {@attach navHost(host)}
  {@attach size}
  {@attach span.attach}
>
  {#if wide}
    {#each shown as i (i)}
      <div
        class="cell"
        role="listitem"
        aria-setsize={total}
        aria-posinset={i + 1}
        data-index={i}
        tabindex="-1"
        style:width="{colW}px"
        style:left="{(i % cols) * (colW + gap * px)}px"
        style:top="{Math.floor(i / cols) * rowH}px"
      >
        {@render item(get(i), { tabindex: i === at ? 0 : -1, width: colW, index: i })}
      </div>
    {/each}
  {/if}
</div>

<style>
  .grid {
    position: relative;
    min-height: 1px;
  }
  .cell {
    position: absolute;
    contain: layout style;
    outline: none;
  }
</style>
