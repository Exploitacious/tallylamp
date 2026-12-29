<script lang="ts">
  import { flushSync } from 'svelte';
  import { session } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { look } from '../lib/look.svelte';
  import { player } from '../lib/player';
  import { left } from '../lib/format/time';
  import { hourOf } from '../lib/format/words';
  import { IconButton, Progress, rem } from '../lib/ui';
  import { router } from '../router';
  import PictureTools from './PictureTools.svelte';

  /**
   * Where the picture goes when the player page is closed. On a desktop a small set in a corner of the person's choice and as large
   * as they like; on a phone a bar above the tabs that a finger pulls up, or throws away; on a TV the corner the guide leaves free.
   * Closing stops, saves the place and gives the line back.
   */
  const KEPT = 'tl-corner';
  const MIN = 16;
  const MAX = 48;
  interface Place {
    corner: string;
    /** Width in rem at the usual text size: a picture has no reason to grow with the text (`.corner`). */
    wide: number;
  }
  let at = $state<Place>(read());
  let drag = $state<{ x: number; y: number } | null>(null);
  let sizing = $state<number>();
  let from = { x: 0, y: 0, id: -1, t: 0 };

  function read(): Place {
    const usual = { corner: 'br', wide: 22.5 };
    try {
      const had = JSON.parse(localStorage.getItem(KEPT) ?? 'null') as Partial<Place> | null;
      return had && /^[tb][lr]$/.test(had.corner ?? '') ? { ...usual, ...had } : usual;
    } catch (err) {
      console.warn('the corner of the small picture could not be read', err);
      return usual;
    }
  }
  function keep() {
    try {
      localStorage.setItem(KEPT, JSON.stringify(at));
    } catch (err) {
      console.warn('the corner of the small picture was not kept', err);
    }
  }

  /**
   * At large text a picture at the foot covers much of a short window: the page ends that far lower (Frame.svelte), so that
   * what stands last on it can be scrolled clear. Not the guide, which fills the window and keeps a place for it.
   */
  const clear = (set: HTMLElement) => {
    const root = document.documentElement;
    if (look.tv || rem() <= 16 || at.corner[0] !== 'b' || router.match?.name === 'guide') return;
    const watch = new ResizeObserver(() => root.style.setProperty('--corner', `${set.offsetHeight}px`));
    watch.observe(set);
    return () => (watch.disconnect(), root.style.removeProperty('--corner'));
  };

  // ---- a remote: out of the way of the ring ----

  /** Where it stands for now; undefined: where it belongs. */
  let spot = $state<string>();
  const home = $derived(look.tv ? 'br' : at.corner);
  /**
   * What a remote's ring is on is whole and readable: the picture goes to a corner clear of it, and of its words, and back
   * home once that is clear.
   */
  const dodge = (set: HTMLElement) => {
    if (!look.remote) return;
    const [v, h] = home;
    const [other, across] = [v === 't' ? 'b' : 't', h === 'l' ? 'r' : 'l'];
    const corners = [home, other + h, v + across, other + across];
    let frame = 0;
    const place = () => {
      const on = document.activeElement;
      // With the tile or row it is in: its words are there.
      const what =
        on && on !== document.body && !set.contains(on) && !on.closest('[data-layer]')
          ? (on.closest('li') ?? on).getBoundingClientRect()
          : undefined;
      const clear = (corner: string) => {
        spot = corner;
        flushSync();
        const it = set.getBoundingClientRect();
        const ring = 8;
        return (
          !what ||
          what.right + ring <= it.left ||
          what.left - ring >= it.right ||
          what.bottom + ring <= it.top ||
          what.top - ring >= it.bottom
        );
      };
      if (!corners.some(clear)) spot = home;
    };
    const soon = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(place);
    };
    soon();
    addEventListener('focusin', soon);
    addEventListener('scroll', soon, { passive: true, capture: true });
    return () => {
      cancelAnimationFrame(frame);
      removeEventListener('focusin', soon);
      removeEventListener('scroll', soon, { capture: true });
      spot = undefined;
    };
  };

  // ---- a desktop: carried to a corner, or pulled larger by its inner one ----

  function down(e: PointerEvent) {
    if (e.button !== 0) return;
    from = { x: e.clientX, y: e.clientY, id: e.pointerId, t: performance.now() };
  }
  function move(e: PointerEvent) {
    if (from.id !== e.pointerId) return;
    const by = { x: e.clientX - from.x, y: e.clientY - from.y };
    if (!drag && Math.hypot(by.x, by.y) < 6) return;
    (e.currentTarget as Element).setPointerCapture(e.pointerId);
    drag = by;
  }
  function up(e: PointerEvent) {
    if (from.id !== e.pointerId) return;
    from.id = -1;
    if (!drag) return;
    // Where the throw is going, not only where the hand let go.
    const t = Math.max(1, performance.now() - from.t);
    const x = e.clientX + (drag.x / t) * 90;
    const y = e.clientY + (drag.y / t) * 90;
    drag = null;
    at = { ...at, corner: `${y < innerHeight / 2 ? 't' : 'b'}${x < innerWidth / 2 ? 'l' : 'r'}` };
    keep();
    suppress = true; // the click that ends a drag is not a press
    setTimeout(() => (suppress = false), 0);
  }
  let suppress = false;
  const click = (e: MouseEvent) => {
    if (suppress) {
      e.stopPropagation();
      e.preventDefault();
    }
  };
  /** Pixels to one of that width, as it is drawn now. */
  let per = 16;
  const limit = (w: number) => Math.min(MAX, Math.max(MIN, Math.min(w, (innerWidth * 0.6) / per)));
  function grab(e: PointerEvent) {
    e.stopPropagation();
    (e.currentTarget as Element).setPointerCapture(e.pointerId);
    sizing = at.wide;
    per = (e.currentTarget as Element).parentElement!.clientWidth / at.wide;
    from = { x: e.clientX, y: e.clientY, id: -1, t: 0 };
  }
  function size(e: PointerEvent) {
    if (sizing === undefined) return;
    const x = (e.clientX - from.x) * (at.corner[1] === 'r' ? -1 : 1);
    const y = (e.clientY - from.y) * (at.corner[0] === 'b' ? -1 : 1);
    at = { ...at, wide: limit(sizing + Math.max(x, y * (16 / 9)) / per) };
  }
  function sized() {
    if (sizing === undefined) return;
    sizing = undefined;
    keep();
  }

  // ---- a phone: sideways throws it away, up opens it ----

  let slide = $state(0);
  let lift = $state(0);
  let axis: '' | 'x' | 'y' = '';
  function swipe(e: PointerEvent) {
    if (from.id !== e.pointerId) return;
    const x = e.clientX - from.x;
    const y = e.clientY - from.y;
    if (!axis && Math.hypot(x, y) > 8) {
      axis = Math.abs(x) > Math.abs(y) ? 'x' : 'y';
      (e.currentTarget as Element).setPointerCapture(e.pointerId);
    }
    if (axis === 'x') slide = x;
    if (axis === 'y') lift = Math.min(0, y);
  }
  function swiped(e: PointerEvent) {
    if (from.id !== e.pointerId) return;
    const fast = Math.abs(slide) / Math.max(1, performance.now() - from.t) > 0.5;
    from.id = -1;
    if (axis) {
      suppress = true;
      setTimeout(() => (suppress = false), 0);
    }
    if (axis === 'x' && (Math.abs(slide) > innerWidth * 0.36 || (fast && Math.abs(slide) > 40))) void player.stop();
    else if (axis === 'y' && lift < -36) open();
    axis = '';
    slide = 0;
    lift = 0;
  }

  const card = $derived(player.card);
  const live = $derived(player.isLive);
  const sub = $derived(
    // Of a recording that goes by its channel, its hour: the name says nothing more.
    (card && hourOf(card, clock.minute, session.prefs.clock24)) ??
      // Until the server has answered, as after a reload, what was on when the page was left, if it still is.
      (live || (!player.session && (card?.on?.stop ?? 0) > clock.now())
        ? (player.program?.t ?? card?.on?.title)
        : undefined) ??
      card?.sub ??
      (player.duration ? left(player.duration - player.position) : ''),
  );
  const going = $derived(player.status === 'playing' || player.status === 'waiting' || player.status === 'tuning');
  const open = () => player.target && router.go(router.href('watch', { key: player.target.key }));
</script>

{#if card}
  {#if look.frame === 'phone'}
    <section
      aria-label="Mini player"
      class={['dock', { held: slide !== 0 || lift !== 0 }]}
      data-dock
      data-fixed
      style:transform="translate({slide}px, {lift * 0.5}px)"
      style:opacity={1 - Math.min(0.7, Math.abs(slide) / 400)}
      onpointerdown={down}
      onpointermove={swipe}
      onpointerup={swiped}
      onpointercancel={swiped}
      onclickcapture={click}
    >
      <button type="button" class="pic" aria-label="Return to player" onclick={open} {@attach player.asSlot}></button>
      <button type="button" class="words" onclick={open} tabindex="-1">
        <span class="t-label cut">{card.title}</span>
        {#if sub}<span class="t-small ink-2 num cut">{sub}</span>{/if}
      </button>
      {#if player.tapForSound}<IconButton icon="mute" label="Unmute" onclick={() => player.toggleMute()} />{/if}
      <IconButton icon={going ? 'pause' : 'play'} label={going ? 'Pause' : 'Play'} onclick={() => player.toggle()} />
      <IconButton icon="close" label="Stop" onclick={() => void player.stop()} />
      {#if player.duration && !live}<span class="line">
          <Progress value={player.position / player.duration} />
        </span>{/if}
    </section>
  {:else}
    <section
      aria-label="Mini player"
      class={['corner', spot ?? home, look.frame, { drag, sizing: sizing !== undefined }]}
      style:transform={drag ? `translate(${drag.x}px, ${drag.y}px)` : null}
      style:--wide={look.tv ? null : at.wide}
      onpointerdown={down}
      onpointermove={move}
      onpointerup={up}
      onpointercancel={up}
      onclickcapture={click}
      data-dock
      data-fixed
      {@attach clear}
      {@attach dodge}
    >
      <div class={['set', { through: player.failure }]} data-mini {@attach player.asSlot}>
        {#if !look.tv && !player.failure}
          <PictureTools />
        {/if}
      </div>
      <div class="cap">
        <span class="t-label cut">{card.title}</span>
        {#if sub}<span class="t-small ink-2 num cut">{sub}</span>{/if}
      </div>
      {#if !look.tv}
        <span
          class="grip"
          role="presentation"
          title="Drag to resize"
          onpointerdown={grab}
          onpointermove={size}
          onpointerup={sized}
          onpointercancel={sized}
        ></span>
      {/if}
    </section>
  {/if}
{/if}

<style>
  /* It lies over the picture, which shows through the empty part. */
  .corner {
    position: fixed;
    z-index: 42;
    /* At large text its name and buttons get a third of the window and not more: the page under it is there to be read. */
    width: calc(var(--wide) * min(1rem, max(16px, 1.42vw)));
    padding: 0;
    border-radius: var(--tube);
    pointer-events: none;
    box-shadow:
      var(--shadow),
      0 0 0 1px var(--line-1);
    cursor: grab;
    touch-action: none;
    user-select: none;
  }
  .drag {
    cursor: grabbing;
  }
  .br {
    inset: auto var(--s24) calc(min(var(--s24), 24px) + var(--foot)) auto;
  }
  .bl {
    inset: auto auto calc(min(var(--s24), 24px) + var(--foot)) var(--s24);
  }
  /* No taller than what is between a page's tools and its foot: the picture gives way to them. */
  .br,
  .bl {
    max-width: max(240px, calc((100vh - var(--head, var(--bar)) - var(--foot, 0px) - 24px - 2.25rem) * 16 / 9));
  }
  .tr {
    inset: calc(var(--bar) + var(--s16)) var(--s24) auto auto;
  }
  .tl {
    inset: calc(var(--bar) + var(--s16)) auto auto var(--s24);
  }
  .tv {
    width: 18rem;
  }
  .tv:is(.br, .bl) {
    bottom: 1.8334rem;
  }
  .tv:is(.br, .tr) {
    right: var(--gutter);
  }
  .tv:is(.bl, .tl) {
    left: var(--gutter);
  }
  .set,
  .cap,
  .grip {
    pointer-events: auto;
  }
  .set {
    position: relative;
    aspect-ratio: 16 / 9;
    border-radius: var(--tube) var(--tube) 0 0;
    overflow: hidden;
  }
  /* What went wrong has buttons of its own, under this. */
  .through {
    pointer-events: none;
  }
  .cap {
    margin-top: -1px;
    border-radius: 0 0 var(--tube) var(--tube);
    background: var(--glass-1);
    display: flex;
    align-items: baseline;
    gap: var(--s8);
    padding: 0.5rem 0.75rem 0.5625rem;
  }
  .cap > :first-child {
    flex: none;
    max-width: 60%;
  }
  /* The corner that points into the page: that is where a set is pulled larger. It lies above the picture. */
  .grip {
    position: absolute;
    z-index: 42;
    width: 1.25rem;
    height: 1.25rem;
    touch-action: none;
  }
  .br .grip,
  .tr .grip {
    left: -0.375rem;
  }
  .bl .grip,
  .tl .grip {
    right: -0.375rem;
  }
  .br .grip,
  .bl .grip {
    top: -0.375rem;
  }
  .tr .grip,
  .tl .grip {
    bottom: -0.375rem;
  }
  .br .grip,
  .tl .grip {
    cursor: nwse-resize;
  }
  .bl .grip,
  .tr .grip {
    cursor: nesw-resize;
  }

  /* PlayerParts.svelte keeps this much free at the foot. */
  :global(:root) {
    --dock-h: 4rem;
  }
  .dock {
    position: fixed;
    inset: auto 0 var(--tabs);
    z-index: 29;
    display: flex;
    align-items: center;
    gap: var(--s4);
    height: var(--dock-h);
    padding: 0 var(--s4) 0 var(--s8);
    background: var(--glass-1);
    box-shadow: 0 -1px var(--line-1);
    touch-action: none;
    user-select: none;
    -webkit-user-select: none;
    transition: transform var(--calm) var(--ease);
  }
  .held {
    transition: none;
  }
  .pic {
    flex: none;
    width: 5.5rem;
    aspect-ratio: 16 / 9;
  }
  .words {
    display: grid;
    flex: 1;
    min-width: 0;
    padding-left: var(--s8);
  }
  .line {
    position: absolute;
    inset: auto 0 0;
  }
  /* Large text on a narrow phone: the picture and two buttons leave a name nothing, so the name has a line of its own. */
  @media (max-width: 19rem) {
    :global(:root) {
      --dock-h: 6rem;
    }
    .dock {
      flex-wrap: wrap;
      align-content: center;
      justify-content: space-between;
      row-gap: 0;
    }
    .words {
      order: -1;
      flex-basis: 100%;
    }
    /* It takes what the buttons leave: from its full width it sent the last one to a row of its own, under the tabs. */
    .pic {
      flex: 1 1 0;
      max-width: 5.5rem;
      min-width: 0;
    }
  }
</style>
