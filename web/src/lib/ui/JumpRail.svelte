<script lang="ts">
  import type { Jump } from '../api';
  import { navHost, type Dir } from '../focus';

  /**
   * The scale beside a long sorted wall: letters, or years with a tick for each. Press it, drag along it, or walk it with
   * the arrows; what stands there comes to the top of the wall.
   */
  interface Props {
    label: string;
    jumps: Jump[];
    /** The first item in sight, to show where we are. */
    at: number;
    onjump: (index: number) => void;
  }
  let { label, jumps, at, onjump }: Props = $props();

  let el = $state<HTMLElement>();
  let held = $state(false);
  let focused = $state(false);
  const years = $derived(/^\d{4}$/.test(jumps[0]?.name ?? ''));
  const seen = $derived.by(() => {
    let lo = 0;
    let hi = jumps.length - 1;
    while (lo < hi) {
      const mid = Math.ceil((lo + hi) / 2);
      if (jumps[mid]!.at <= at) lo = mid;
      else hi = mid - 1;
    }
    return lo;
  });
  /** Where the finger or the arrows are. Letters can share a row, so the wall alone cannot tell which of them was meant. */
  let mine = $state<number>();
  const now = $derived((held || focused) && mine !== undefined ? mine : seen);
  /** Years get their word at the turn of a decade and a tick otherwise, like the scale of a radio. */
  const word = (j: Jump, i: number): string =>
    !years || i === 0 || j.name.endsWith('0') || !/^\d/.test(j.name) ? j.name : '';

  let frame = 0;
  function pointed(e: PointerEvent) {
    if (!el || !held) return;
    const r = el.getBoundingClientRect();
    const i = Math.max(0, Math.min(jumps.length - 1, Math.floor(((e.clientY - r.top) / r.height) * jumps.length)));
    if (i === mine) return;
    mine = i;
    cancelAnimationFrame(frame); // one jump a frame, however fast the finger is
    frame = requestAnimationFrame(() => onjump(jumps[i]!.at));
  }
  function down(e: PointerEvent) {
    if (e.button !== 0) return;
    e.preventDefault();
    el?.setPointerCapture(e.pointerId);
    held = true;
    pointed(e);
  }
  const step = (by: number): boolean => {
    const to = Math.max(0, Math.min(jumps.length - 1, now + by));
    if (to === now) return true;
    mine = to;
    onjump(jumps[to]!.at);
    return true;
  };
  const host = {
    move: (dir: Dir) => (dir === 'up' ? step(-1) : dir === 'down' ? step(1) : false),
  };
  function keyed(e: KeyboardEvent) {
    const by = { PageUp: years ? -10 : -5, PageDown: years ? 10 : 5, Home: -999, End: 999 }[e.key];
    if (by === undefined) return;
    e.preventDefault();
    e.stopPropagation();
    step(by);
  }
</script>

<div
  bind:this={el}
  class={['rail t-small num', { years, held }]}
  role="slider"
  tabindex="0"
  aria-label={label}
  aria-orientation="vertical"
  aria-valuemin={0}
  aria-valuemax={jumps.length - 1}
  aria-valuenow={now}
  aria-valuetext={jumps[now]?.name}
  data-nav="list"
  data-fixed
  onpointerdown={down}
  onpointermove={pointed}
  onpointerup={() => (held = false)}
  onpointercancel={() => (held = false)}
  onfocus={() => ((focused = true), (mine = undefined))}
  onblur={() => (focused = false)}
  onkeydown={keyed}
  {@attach navHost(host)}
>
  {#each jumps as j, i (j.name)}
    <span class={['mark', { on: i === now, tick: !word(j, i) }]} aria-hidden="true">{word(j, i)}</span>
  {/each}
  {#if held || focused}
    <span class="bubble t-title num" aria-hidden="true" style:--at="{((now + 0.5) / jumps.length) * 100}%">
      {jumps[now]?.name}
    </span>
  {/if}
</div>

<style>
  /* Beside the wall in its gutter, always whole on screen: it is as tall as what is left when the page is at its top. */
  .rail {
    position: sticky;
    top: var(--rail-top, var(--bar));
    height: calc(100vh - var(--rail-top, var(--bar)) - var(--rail-rest, 0rem) - var(--tabs) - var(--dock) - var(--s16));
    z-index: 5;
    display: flex;
    flex-direction: column;
    width: max(var(--gutter), 1.75rem);
    color: var(--ink-3);
    cursor: ns-resize;
    touch-action: none;
    user-select: none;
    outline-offset: calc(-1 * var(--focus)) !important;
    border-radius: var(--round);
    pointer-events: auto;
  }
  .mark {
    position: relative;
    display: grid;
    place-items: center;
    flex: 1;
    min-height: 0;
    line-height: 1;
  }
  .tick::before {
    content: '';
    width: 0.4375rem;
    height: 1px;
    background: var(--ink-3);
    opacity: 0.6;
  }
  .years .mark {
    font-stretch: 70%;
  }
  .on {
    color: var(--ink-1);
    font-weight: 680;
  }
  .on.tick::before {
    width: 1rem;
    height: 2px;
    background: var(--ink-1);
    opacity: 1;
  }
  .rail:hover {
    color: var(--ink-2);
  }
  .bubble {
    position: absolute;
    top: clamp(1.75rem, var(--at), calc(100% - 1.75rem));
    right: calc(100% + 0.25rem);
    display: grid;
    place-items: center;
    min-width: 3.5rem;
    height: 3.5rem;
    margin-top: -1.75rem;
    padding: 0 var(--s12);
    border-radius: var(--tube-s);
    corner-shape: squircle;
    background: var(--ink-1);
    color: var(--on-ink);
    pointer-events: none;
  }
</style>
