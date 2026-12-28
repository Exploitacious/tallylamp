<script lang="ts" generics="T">
  import { flushSync, tick, type Snippet } from 'svelte';
  import { navHost, focus, recover, scrollMode, type Dir } from '../focus';
  import { look } from '../look.svelte';
  import { afterFrame } from '../quiet';
  import { router } from '../../router';
  import IconButton from './IconButton.svelte';
  import { rem, Span } from './virtual.svelte';

  interface Props {
    title: string;
    /** Where the title leads. */
    href?: string | undefined;
    items: T[];
    /** Width of one item and the space between, in rem. */
    width: number;
    gap?: number;
    /** Stable names for items; also what Back returns to. */
    key: (item: T) => string;
    item: Snippet<[item: T, extra: { tabindex: number; width: number; index: number }]>;
    /** A quiet line beside the title: a count, a date. */
    note?: string | undefined;
    /** Name in this page, to come back to the same place in the row. */
    name?: string;
    /** Height of an item in rem. With it, a shelf far below the screen keeps its space and draws its items when it comes near. */
    height?: number | undefined;
    /** Draw at once wherever it is. Another shelf on screen comes a frame later: first the top of the page, then the rest of it. */
    first?: boolean;
  }
  let {
    title,
    href,
    items,
    width,
    gap = 1,
    key,
    item,
    note,
    name = title,
    height,
    first: now = false,
  }: Props = $props();

  // svelte-ignore state_referenced_locally
  const kept = router.remember(`shelf:${name}`, (): { left: number; at: number } => ({
    left: scroller?.scrollLeft ?? 0,
    at,
  }));
  let scroller = $state<HTMLElement>();
  let at = $state<number>(kept?.at ?? 0);
  let px = $state(rem());
  /** Whether there is more to either side. Not known until the row has been on screen, and its buttons are not needed before. */
  let edges = $state.raw<{ start: boolean; end: boolean }>();
  // svelte-ignore state_referenced_locally
  let near = $state(now || height === undefined);
  /** One screen ahead is near enough. */
  const approach = (el: Element) => {
    if (near) return;
    const watch = new IntersectionObserver(
      ([e]) => {
        if (!e?.isIntersecting) return;
        watch.disconnect();
        // Still below the screen: made between two frames, so it does not hold up the press that brought it closer.
        const idle = window.requestIdleCallback;
        if (idle && e.boundingClientRect.top > innerHeight) idle(() => (near = true), { timeout: 200 });
        else near = true;
      },
      { rootMargin: '100% 0px' },
    );
    watch.observe(el);
    return () => watch.disconnect();
  };
  // A card is no wider than the window, whose edges it keeps: with large text its own width is more than a phone has.
  const fits = () => Math.min(width, innerWidth / px - 2);
  const step = () => (fits() + gap) * px;
  const span = new Span('x', () => ({ count: items.length, size: step(), over: 0.5 }));
  // The item a person was on stays drawn, so focus never falls out of the row.
  const first = $derived(Math.min(span.first, Math.max(0, Math.min(at, items.length - 1))));
  const last = $derived(Math.max(span.last, Math.min(items.length, at + 1)));
  const uid = $props.id();

  // What had the focus may be among what goes: a remote is not left with no ring.
  $effect.pre(() => {
    void items;
    if (scroller?.contains(document.activeElement)) void tick().then(recover);
  });
  $effect(() => {
    void look.frame;
    void tick().then(() => (px = rem()));
  });
  $effect(() => {
    if (near && scroller && kept?.left) scroller.scrollLeft = kept.left;
  });

  function edge() {
    if (!scroller || look.touch || look.tv) return; // there are no buttons
    const start = scroller.scrollLeft < 4;
    const end = scroller.scrollLeft + scroller.clientWidth > scroller.scrollWidth - 4;
    if (start !== edges?.start || end !== edges.end) edges = { start, end };
  }
  // Told once the row is on screen, and again whenever it or its contents change size.
  const watchEdges = (el: Element) => {
    let drop: (() => void) | undefined;
    const watch = new ResizeObserver(() => {
      drop?.();
      drop = afterFrame(edge);
    });
    watch.observe(el);
    if (el.firstElementChild) watch.observe(el.firstElementChild);
    return () => (watch.disconnect(), drop?.());
  };

  /** A page is what fits whole. */
  function page(dir: 1 | -1) {
    if (!scroller) return;
    const fit = Math.max(1, Math.floor((scroller.clientWidth - rem() * 2) / step()));
    scroller.scrollBy({ left: dir * fit * step(), behavior: 'smooth' });
  }

  function go(i: number): boolean {
    if (i < 0 || i >= items.length || !scroller) return false;
    const find = () =>
      scroller!.querySelector<HTMLElement>(
        `[data-index="${i}"] [data-item], [data-index="${i}"] a, [data-index="${i}"] button`,
      );
    let el = find();
    if (!el) {
      flushSync(() => (at = i)); // further than what is drawn
      el = find();
    }
    if (!el) return false;
    // Where to first, then the focus: the other way round lays the page out twice.
    span.show(i, scrollMode(), look.remote ? step() * 0.5 : 0, [gutter(), gutter()]);
    focus(el);
    return true;
  }
  /** Read once for every size of the page: a remote asks for it at every press. */
  let pad = { px: 0, of: 0 };
  const gutter = () => {
    if (pad.of !== px) pad = { px: parseFloat(getComputedStyle(scroller!).paddingLeft) || 0, of: px };
    return pad.px;
  };

  const host = {
    move(dir: Dir, from: HTMLElement) {
      if (dir === 'up' || dir === 'down') return false;
      const i = Number(from.closest<HTMLElement>('[data-index]')?.dataset.index ?? NaN);
      if (Number.isNaN(i)) return false;
      if (go(i + (dir === 'right' ? 1 : -1))) return true;
      return !look.remote || dir === 'right'; // the end of a row is the end; on a TV Left may leave it
    },
    enter() {
      return go(at) || go(0);
    },
  };
</script>

{#if items.length}
  <section class="shelf" aria-labelledby="{uid}-t" data-reveal {@attach approach}>
    <header>
      <h2 id="{uid}-t" class="t-head cut-2">
        {#if href && !look.tv}<a {href}>{title}</a>{:else}{title}{/if}
      </h2>
      {#if note}<span class="t-small ink-2 num">{note}</span>{/if}
      {#if edges && !(edges.start && edges.end)}
        <span class="pages">
          <IconButton
            icon="left"
            label="Back a page"
            size="s"
            tabindex={-1}
            disabled={edges.start}
            onclick={() => page(-1)}
          />
          <IconButton
            icon="right"
            label="Ahead a page"
            size="s"
            tabindex={-1}
            disabled={edges.end}
            onclick={() => page(1)}
          />
        </span>
      {/if}
    </header>
    <div
      bind:this={scroller}
      class="row"
      data-nav="row"
      role="list"
      aria-labelledby="{uid}-t"
      style:--w="min({width}rem, 100vw - 2rem)"
      style:--g="{gap}rem"
      style:--h={height === undefined || fits() < width ? null : `${height}rem`}
      onscroll={edge}
      onfocusin={(e) => {
        const i = Number((e.target as HTMLElement).closest<HTMLElement>('[data-index]')?.dataset.index ?? NaN);
        if (!Number.isNaN(i)) at = i;
      }}
      {@attach navHost(host)}
      {@attach watchEdges}
    >
      <div class="track" style:width="calc({items.length} * (var(--w) + var(--g)) - var(--g))" {@attach span.attach}>
        <div class="lead" style:width="calc({first} * (var(--w) + var(--g)))"></div>
        {#each near ? items.slice(first, last) : [] as it, n (key(it))}
          <div class="item" role="listitem" data-index={first + n}>
            {@render item(it, { tabindex: first + n === at ? 0 : -1, width: width * px, index: first + n })}
          </div>
        {/each}
      </div>
    </div>
  </section>
{/if}

<style>
  .shelf {
    min-width: 0;
  }
  header {
    display: flex;
    align-items: baseline;
    gap: var(--s12);
    min-height: 2rem;
    margin-bottom: 0.5rem;
  }
  h2 a {
    border-radius: var(--cell);
    text-decoration: underline;
    text-decoration-color: transparent;
    text-decoration-thickness: 1px;
    text-underline-offset: 0.3em;
  }
  h2 a:hover {
    text-decoration-color: var(--ink-3);
  }
  h2 {
    flex: none;
    max-width: 100%;
  }
  .pages {
    display: flex;
    align-self: center;
    margin-left: auto;
    margin-right: -0.375rem;
  }
  /* The row runs to the edges of the window, and leaves room for the focus ring. */
  .row {
    margin-inline: calc(-1 * var(--gutter));
    padding: 0.375rem var(--gutter) 0.5rem;
    overflow-x: auto;
    overflow-y: hidden;
    overscroll-behavior-x: contain;
    scrollbar-width: none;
  }
  .row::-webkit-scrollbar {
    display: none;
  }
  .track {
    display: flex;
    min-height: var(--h, 0);
  }
  /* The end of the row keeps its gutter. */
  .track::after {
    content: '';
    flex: none;
    width: var(--gutter);
    margin-right: calc(-1 * var(--gutter));
  }
  .lead {
    flex: none;
  }
  .item {
    flex: none;
    width: var(--w);
    margin-right: var(--g);
  }
  /* Room for the ring around a lifted tile. */
  :global([data-tv]) .row {
    margin-block: -0.625rem;
    padding-block: 1rem;
  }
  /* A phone, or a window as narrow for its text: the note takes a line under the title, and as many as it needs. */
  @media (max-width: 699px), (max-width: 43rem) {
    :global(:root:not([data-tv])) header {
      flex-wrap: wrap;
      row-gap: 0;
    }
  }
  @media (hover: none) {
    :global(:root:not([data-tv])) .row {
      scroll-snap-type: x proximity;
      scroll-padding-inline: var(--gutter);
    }
    .item {
      scroll-snap-align: start;
    }
  }
</style>
