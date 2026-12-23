<script lang="ts" generics="T">
  import { flushSync, tick, untrack, type Snippet } from 'svelte';
  import { focus, navHost, scrollMode, type Dir } from '../focus';
  import { router } from '../../router';
  import { rem, Span } from './virtual.svelte';

  interface Props {
    total: number;
    get: (index: number) => T | undefined;
    row: Snippet<[item: T | undefined, extra: { tabindex: number; index: number }]>;
    /** Height of a row in rem, the space under it included. */
    height: number;
    onrange?: (first: number, last: number) => void;
    /** The row a person is on. Bindable: set it to move there. */
    at?: number;
    label: string;
    name?: string;
    /** Rows drawn beyond the edges, as a share of what can be seen. */
    over?: number;
  }
  let { total, get, row, height, onrange, at = $bindable(0), label, name = 'rows', over = 0.6 }: Props = $props();

  const kept = untrack(() => router.remember(`rows:${name}`, () => ({ at, top: span.scroller?.scrollTop ?? 0 })));
  if (kept) at = untrack(() => kept.at);
  let el = $state<HTMLElement>();
  let px = $state(rem());
  const size = $derived(height * px);
  const span = new Span('y', () => ({ count: total, size, over }));

  const shown = $derived.by(() => {
    const out: number[] = [];
    if (at < span.first && at < total) out.push(at);
    for (let i = span.first; i < Math.min(total, span.last); i++) out.push(i);
    if (at >= span.last && at < total) out.push(at);
    return out;
  });
  $effect(() => {
    const [a, b] = span.seen;
    if (b > a) untrack(() => onrange?.(Math.max(0, a - (b - a)), Math.min(total, b + (b - a))));
  });
  $effect(() => {
    if (!el) return;
    const watch = new ResizeObserver(() => (px = rem()));
    watch.observe(document.documentElement);
    if (kept?.top && span.scroller) span.scroller.scrollTop = kept.top;
    return () => watch.disconnect();
  });

  /** Brings a row into sight; `center` puts it in the middle. */
  export function show(i: number, how: 'near' | 'center' = 'near', behavior: ScrollBehavior = 'instant'): void {
    const { length } = span.view();
    span.show(i, behavior, how === 'center' ? Math.max(0, length / 2 - size) : 0);
    span.measure();
  }
  /** Moves focus to a row. */
  export function go(i: number): boolean {
    if (i < 0 || i >= total || !el) return false;
    flushSync(() => (at = i));
    const cell = el.querySelector<HTMLElement>(`[data-index="${i}"]`);
    const target = cell?.querySelector<HTMLElement>('[data-item], a, button');
    if (!target) {
      span.show(i, scrollMode());
      void tick().then(() => cell?.focus({ preventScroll: true }));
      return true;
    }
    focus(target);
    return true;
  }
  const host = {
    move(dir: Dir, from: HTMLElement) {
      const i = Number(from.closest<HTMLElement>('[data-index]')?.dataset.index ?? NaN);
      if (Number.isNaN(i) || dir === 'left' || dir === 'right') return false;
      return go(i + (dir === 'down' ? 1 : -1));
    },
    enter: () => go(Math.min(at, total - 1)),
  };
</script>

<div
  bind:this={el}
  class="rows"
  role="list"
  aria-label={label}
  data-nav="list"
  style:height="{total * size}px"
  onfocusin={(e) => {
    const i = Number((e.target as HTMLElement).closest<HTMLElement>('[data-index]')?.dataset.index ?? NaN);
    if (!Number.isNaN(i)) at = i;
  }}
  {@attach navHost(host)}
  {@attach span.attach}
>
  {#each shown as i (i)}
    <div
      class="cell"
      role="listitem"
      aria-setsize={total}
      aria-posinset={i + 1}
      data-index={i}
      tabindex="-1"
      style:height="{size}px"
      style:top="{i * size}px"
    >
      {@render row(get(i), { tabindex: i === at ? 0 : -1, index: i })}
    </div>
  {/each}
</div>

<style>
  .rows {
    position: relative;
    min-height: 1px;
  }
  .cell {
    position: absolute;
    inset-inline: 0;
    contain: layout style;
    outline: none;
  }
</style>
