<script lang="ts">
  import { untrack } from 'svelte';
  import { session } from '../lib/api';
  import { clockTime, place, placeSpoken } from '../lib/format/time';
  import { player } from '../lib/player';
  import {
    chapterPieces,
    Drag,
    joined,
    momentAt,
    partOf,
    programPieces,
    within,
    type Piece,
  } from '../lib/player/scrub';
  import { stage } from './stage.svelte';

  /**
   * One bar for a film and for the reel. What plays without waiting is lighter: the parts of a film that are in the house, the part
   * of a channel that is on the reel. Gaps are chapters, or programs. Pulling a finger away from the bar moves slower.
   */
  interface Props {
    /** How far back it goes, in words. Shown where that is on the bar. */
    back?: string;
  }
  let { back = '' }: Props = $props();
  let bar = $state<HTMLElement>();
  let width = $state(1);
  let hover = $state<number>();
  let drag = $state.raw<Drag>();
  let dragAt = $state(0);
  let dragSay = $state('');
  let asked = 0;

  const live = $derived(player.live);
  const h24 = $derived(session.prefs.clock24);
  /**
   * The reel, and at least ten minutes so that a channel that just came on has a bar and not a dot. Where the provider keeps the
   * past, the program that is on is on the bar from its start.
   */
  const span = $derived.by(() => {
    if (!live) return { from: 0, to: Math.max(1, player.duration) };
    let from = Math.min(live.windowStart, live.edge - 600);
    const on = live.programs.find((p) => p.s <= live.edge && live.edge < p.e);
    if (live.catchup && player.growing && on && live.edge - on.s < 4 * 3600) from = Math.min(from, on.s);
    if (player.growing) return { from: Math.min(from, player.position), to: live.edge };
    // Something from the past: the program, whole, however much of it has come in.
    const past = live.programs.find((p) => p.s <= player.position && player.position < p.e);
    from = live.catchup && past ? Math.min(past.s, live.windowStart) : live.windowStart;
    return { from: Math.min(from, player.position), to: Math.max(live.edge, live.ends ?? 0) };
  });
  const pieces = $derived<Piece[]>(
    live ? programPieces(span, live.programs) : chapterPieces(span.to, player.session?.chapters ?? []),
  );
  const here = $derived.by<[number, number][]>(() => {
    if (live) return [[live.windowStart, live.edge]];
    const f = player.film;
    if (f?.complete) return [[0, span.to]];
    const parts = (f?.parts ?? []).map(([a = 0, b = 0]): [number, number] => [a * span.to, b * span.to]);
    return joined([...parts, ...player.buffered]);
  });

  /** Loaded on this screen: it plays whatever happens to the network. */
  const ready = $derived(joined(player.buffered, 1));
  const at = $derived(drag ? dragAt : player.position);
  const look = $derived(drag ? dragAt : hover === undefined ? undefined : momentAt(span, hover / width));
  const lookPiece = $derived(look === undefined ? undefined : pieces.find((p) => look >= p.from && look < p.to));
  const time = (t: number) => (live ? clockTime(t, h24) : place(t));
  const gone = $derived(
    look !== undefined && live && look < live.windowStart - 2 ? (live.catchup ? '' : 'Not here anymore') : '',
  );

  const x = (e: PointerEvent) => e.clientX - (bar?.getBoundingClientRect().left ?? 0);
  const away = (e: PointerEvent) => {
    const r = bar?.getBoundingClientRect();
    return r ? Math.max(0, r.top - e.clientY, e.clientY - r.bottom) : 0;
  };
  function down(e: PointerEvent) {
    if (e.button !== 0 || !player.session || player.tune) return;
    bar?.setPointerCapture(e.pointerId);
    drag = new Drag(span, width, x(e));
    dragAt = drag.at;
    stage.deck.hold('scrub', true);
  }
  function move(e: PointerEvent) {
    if (e.pointerType === 'mouse' || drag) hover = Math.min(width, Math.max(0, x(e)));
    if (!drag) return;
    dragAt = drag.move(span, x(e), away(e));
    dragSay = drag.say;
    // The picture follows where it can do so at once.
    const now = performance.now();
    const ready = player.buffered.some(([a, b]) => dragAt >= a && dragAt < b - 0.5);
    if (ready && now - asked > 90) {
      asked = now;
      player.seek(dragAt);
    }
  }
  function up(e: PointerEvent) {
    if (!drag) return;
    const to = dragAt;
    const live = player.live && player.growing && to > player.live.edge - 8;
    drag = undefined;
    dragSay = '';
    if (e.pointerType !== 'mouse') hover = undefined;
    stage.deck.hold('scrub', false);
    if (e.type === 'pointercancel') return;
    if (live) player.toLive();
    else player.seek(to);
  }
  // The end of a visit to this page, in the middle of a drag.
  $effect(() => () => untrack(() => stage.deck.hold('scrub', false)));

  const pct = (t: number) => `${partOf(span, t) * 100}%`;
  const inside = (p: Piece, from: number, to: number) =>
    `left: ${partOf(p, from) * 100}%; width: ${(partOf(p, to) - partOf(p, from)) * 100}%`;
  const spoken = $derived(
    live
      ? `${clockTime(at, h24)}${player.program ? `, ${player.program.t}` : ''}${player.atEdge ? ', live' : ''}`
      : `${placeSpoken(at)} of ${placeSpoken(span.to)}`,
  );
  let peek = $state(0);
  /** Over the place it speaks of, and never past an end of the bar. */
  const tip = $derived(
    look === undefined ? 0 : Math.min(width - peek / 2, Math.max(peek / 2, partOf(span, look) * width)),
  );
</script>

<div
  bind:this={bar}
  bind:clientWidth={width}
  class={['scrub', { live, dragging: drag, busy: player.seeking }]}
  role="slider"
  tabindex="0"
  aria-label={live ? 'Place on the reel' : 'Place'}
  aria-valuemin={Math.floor(span.from)}
  aria-valuemax={Math.floor(span.to)}
  aria-valuenow={Math.floor(at)}
  aria-valuetext={spoken}
  data-fk="scrubber"
  onpointerdown={down}
  onpointermove={move}
  onpointerup={up}
  onpointercancel={up}
  onpointerleave={() => !drag && (hover = undefined)}
>
  <div class="line">
    {#each pieces as p (p.from)}
      <div class="piece" style:left={pct(p.from)} style:width="{(partOf(span, p.to) - partOf(span, p.from)) * 100}%">
        <i class={['track', { on: p === lookPiece && pieces.length > 1 }]}>
          {#each within(here, p) as [a, b] (a)}<b class="here" style={inside(p, a, b)}></b>{/each}
          {#each within(ready, p) as [a, b] (a)}<b class="ready" style={inside(p, a, b)}></b>{/each}
          {#if at > p.from}<b class="done" style:transform="scaleX({partOf(p, at)})"></b>{/if}
        </i>
      </div>
    {/each}
    <span class="head" style:transform="translateX({partOf(span, at) * width}px)"><i></i></span>
  </div>
  {#if back && look === undefined && live && !stage.stacked}
    <span class="back t-small num" style:left={pct(live.windowStart)}>{back}</span>
  {/if}
  {#if look !== undefined}
    <div
      bind:clientWidth={peek}
      class={['peek', { drag }]}
      style:transform="translateX({tip - peek / 2}px)"
      aria-hidden="true"
    >
      {#if dragSay || gone || lookPiece?.title}<span class="t-small cut">
          {dragSay || gone || lookPiece?.title}
        </span>{/if}
      <span class="t-label num">{live && player.growing && look > live.edge - 8 ? 'Live' : time(look)}</span>
    </div>
  {/if}
</div>

<style>
  .scrub {
    position: relative;
    flex: 1;
    min-width: 0;
    height: 2rem;
    cursor: pointer;
    touch-action: none;
    border-radius: var(--cell);
    -webkit-user-select: none;
    user-select: none;
  }
  @media (hover: none) {
    .scrub {
      height: 2.75rem;
    }
  }
  .line {
    position: absolute;
    inset: 50% 0 auto;
    height: 0.375rem;
    margin-top: -0.1875rem;
  }
  .piece {
    position: absolute;
    top: 0;
    bottom: 0;
    padding-right: 3px;
  }
  .piece:last-of-type {
    padding-right: 0;
  }
  .track {
    position: relative;
    display: block;
    height: 100%;
    border-radius: 1px;
    background: var(--over-far);
    overflow: hidden;
    transition: transform var(--quick) var(--ease);
  }
  .scrub:hover .track,
  .dragging .track {
    transform: scaleY(1.34);
  }
  .scrub:hover .track.on,
  .dragging .track.on {
    transform: scaleY(2);
  }
  .track b {
    position: absolute;
    top: 0;
    bottom: 0;
  }
  .here {
    background: var(--over-near);
  }
  .ready {
    background: var(--over-track);
  }
  .back {
    position: absolute;
    bottom: calc(50% + 0.75rem);
    padding-left: 0.125rem;
    color: var(--over-ink-2);
    white-space: nowrap;
    pointer-events: none;
  }
  .done {
    inset: 0;
    background: var(--over-ink);
    transform-origin: left;
  }
  .head {
    position: absolute;
    top: 50%;
    left: 0;
    width: 0;
    height: 0;
  }
  .head i {
    position: absolute;
    left: -0.1875rem;
    top: -0.625rem;
    width: 0.375rem;
    height: 1.25rem;
    border-radius: 2px;
    background: var(--over-ink);
    box-shadow: 0 0 0 2px var(--over-soft);
    transition: transform var(--quick) var(--ease);
  }
  .scrub:hover .head i,
  .scrub:focus-visible .head i,
  .dragging .head i {
    transform: scale(1.34, 1.3);
  }
  .busy .head i {
    opacity: 0.7;
  }

  /* The time is under the words: nearest to the bar, and not under the finger. */
  .peek {
    position: absolute;
    bottom: calc(100% + 0.25rem);
    left: 0;
    display: grid;
    justify-items: center;
    max-width: 16rem;
    padding: 0.25rem 0.625rem;
    border-radius: 6px;
    background: var(--over-solid);
    color: var(--over-ink);
    pointer-events: none;
    white-space: nowrap;
  }
  .peek .t-small {
    max-width: 100%;
    color: var(--over-ink-2);
  }
  .peek.drag {
    bottom: calc(100% + 0.75rem);
  }
</style>
