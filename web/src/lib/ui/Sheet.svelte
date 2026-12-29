<script lang="ts">
  import { untrack, type Snippet } from 'svelte';
  import { focusFirst } from '../focus';
  import { look } from '../look.svelte';
  import { router } from '../../router';
  import { noticesClear } from './clear';
  import IconButton from './IconButton.svelte';

  interface Props {
    /** Bindable. Back, Esc, a press outside and a swipe down all close it. */
    open: boolean;
    title: string;
    /** s 26 rem, m 34, l 46. */
    size?: 's' | 'm' | 'l';
    /** Draw no title bar; the content says what this is (the title is still read out). */
    plain?: boolean;
    /** Over a picture that goes on: nothing is dimmed, and on a desktop it stands in the corner by the controls. */
    over?: boolean;
    onclose?: () => void;
    /**
     * Asked before the sheet closes by itself (Back, Esc, a press outside, a swipe, the close button): false keeps it. For one
     * whose last save is on its way, or was refused (`Pending`).
     */
    settle?: () => boolean | Promise<boolean>;
    children: Snippet;
    /** The row of buttons that stays in reach. */
    actions?: Snippet;
  }
  let {
    open = $bindable(),
    title,
    size = 'm',
    plain = false,
    over = false,
    onclose,
    settle,
    children,
    actions,
  }: Props = $props();

  let box = $state<HTMLDialogElement>();
  let shown = $state(false);
  let leaving = $state(false);
  let drop: (() => void) | undefined;
  let back: HTMLElement | null = null;
  const frame = $derived(look.frame);
  const uid = $props.id();

  $effect(() => {
    if (open) untrack(show);
    else untrack(hide);
  });
  // The page under it is gone: so is this.
  $effect(() => () => drop?.());

  function show() {
    if (shown && !leaving) return;
    back = document.activeElement as HTMLElement | null;
    leaving = false;
    shown = true;
    drop = router.pushLayer(left);
    queueMicrotask(() => {
      if (!box) return;
      if (!box.open) box.showModal();
      if (look.remote || box.querySelector('[data-autofocus]')) focusFirst(box);
      else if (!box.querySelector('[autofocus]')) box.focus();
    });
  }

  /**
   * Every way of closing from inside comes through here. A field with the focus is left first, while the sheet is still open:
   * one that saves on leaving (a channel's name) would lose what was typed to Escape, Back or a press that moves no focus.
   */
  function shut(back = false) {
    const at = leaveField();
    const may = settle?.() ?? true;
    if (may === true) return void (open = false);
    // It may stay: a Back press has already taken its step in the history, and Back needs one to close it by.
    if (back) drop = router.pushLayer(left);
    void stay(may, at);
  }
  function leaveField(): Element | null {
    const at = document.activeElement;
    if (at instanceof HTMLInputElement && box?.contains(at)) at.blur();
    return at;
  }
  let asking = false;
  async function stay(may: false | Promise<boolean>, at: Element | null) {
    if (asking) return;
    asking = true;
    const ok = await may;
    asking = false;
    if (ok) open = false;
    // Refused: the focus stays in the sheet, where it was unless whoever refused has put it on a field.
    else if (at instanceof HTMLElement && box?.contains(at) && !box.contains(document.activeElement)) at.focus();
  }
  /** Its step in the history is gone. */
  function left(back?: boolean) {
    drop = undefined;
    if (back) return shut(true);
    leaveField(); // the page under it goes: what was typed is saved, and there is nothing to stay over
    open = false;
  }

  function hide() {
    if (!shown || leaving) return;
    drop?.();
    drop = undefined;
    leaving = true;
    onclose?.();
    const el = box;
    const done = () => {
      if (!leaving) return;
      el?.close();
      shown = false;
      leaving = false;
      if (back?.isConnected) back.focus({ preventScroll: true });
    };
    if (!el) return done();
    el.addEventListener('animationend', done, { once: true });
    setTimeout(done, 260); // the animation may be off
  }

  // Pulling the sheet down on a phone.
  let pull = $state(0);
  let start: { y: number; t: number } | null = null;
  function down(e: PointerEvent) {
    if (frame !== 'phone') return;
    start = { y: e.clientY, t: performance.now() };
    (e.currentTarget as Element).setPointerCapture(e.pointerId);
  }
  function move(e: PointerEvent) {
    if (start) pull = Math.max(0, e.clientY - start.y);
  }
  function up() {
    if (!start) return;
    const fast = pull / (performance.now() - start.t) > 0.6;
    start = null;
    if (pull > 120 || (fast && pull > 24)) shut();
    pull = 0;
  }
</script>

{#if shown}
  <dialog
    bind:this={box}
    {@attach noticesClear}
    class={['sheet', frame, size, { leaving, pulling: pull > 0, over }]}
    data-theme={over ? 'dark' : undefined}
    data-over-picture={over ? '' : undefined}
    data-layer
    tabindex="-1"
    aria-labelledby="{uid}-t"
    style:--pull="{pull}px"
    oncancel={(e) => {
      e.preventDefault();
      shut();
    }}
    onclose={() => {
      // A second Esc without a press in between is not asked for (`cancel`): the browser closes the dialog regardless.
      if (open && !leaving && settle) box?.showModal();
    }}
    onclick={(e) => e.target === box && shut()}
  >
    <div class="body">
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <header
        class={{ vh: plain && frame !== 'phone' }}
        onpointerdown={down}
        onpointermove={move}
        onpointerup={up}
        onpointercancel={up}
      >
        {#if frame === 'phone'}<span class="grip"></span>{/if}
        <h2 id="{uid}-t" class={['t-head', { vh: plain }]}>{title}</h2>
        {#if !plain && frame === 'desktop'}<IconButton
            icon="close"
            label="Close"
            hint="Escape"
            size="s"
            onclick={() => shut()}
          />{/if}
      </header>
      <div class="content">{@render children()}</div>
      {#if actions}<footer>{@render actions()}</footer>{/if}
    </div>
  </dialog>
{/if}

<style>
  .sheet {
    position: fixed;
    margin: auto;
    padding: 0;
    border: 0;
    width: calc(100vw - 2 * var(--s24));
    max-width: 34rem;
    max-height: min(86vh, 52rem);
    border-radius: var(--sheet);
    background: var(--glass-1);
    color: var(--ink-1);
    box-shadow:
      var(--shadow),
      0 0 0 1px var(--line-1);
    outline: none;
    pointer-events: auto; /* the page it was opened from may let presses through */
    animation: settle var(--calm) var(--ease);
  }
  .s {
    max-width: 26rem;
  }
  .l {
    max-width: 46rem;
  }
  .sheet::backdrop {
    background: var(--veil);
    animation: fade var(--calm) linear;
  }
  .body {
    display: flex;
    flex-direction: column;
    max-height: inherit;
  }
  header {
    display: flex;
    align-items: flex-start;
    gap: var(--s16);
    padding: var(--s24) var(--s24) var(--s12);
  }
  h2 {
    flex: 1;
    min-width: 0;
  }
  .content {
    flex: 1;
    min-height: 0;
    padding: var(--s4) var(--s24) var(--s24);
    overflow: auto;
    overscroll-behavior: contain;
  }
  /* With nothing to press in it the browser gives the focus to the part that scrolls: its ring is drawn inside, whole. */
  .content:focus-visible {
    outline-offset: calc(-1 * var(--focus));
  }
  /* A row in it reaches to the sheet's edges (chips, a shelf), and no further: that made the sheet go sideways. */
  .desktop .content {
    --gutter: var(--s24);
  }
  footer {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: var(--s8);
    padding: var(--s16) var(--s24);
    border-top: 1px solid var(--line-1);
  }

  .phone {
    inset: auto 0 0;
    margin: 0;
    width: 100%;
    max-width: none;
    max-height: calc(100vh - 3rem);
    max-height: calc(100dvh - 3rem);
    border-radius: var(--sheet) var(--sheet) 0 0;
    animation-name: rise;
    transform: translateY(var(--pull));
    transition: transform var(--calm) var(--ease);
  }
  .phone.pulling {
    transition: none;
  }
  .phone header {
    position: relative;
    padding: 1.625rem var(--s16) var(--s12);
    touch-action: none;
  }
  .phone .content {
    --gutter: var(--s16);
    padding-inline: var(--s16);
    padding-bottom: calc(var(--s24) + env(safe-area-inset-bottom, 0px));
  }
  .phone footer {
    padding: var(--s12) var(--s16) calc(var(--s12) + env(safe-area-inset-bottom, 0px));
  }
  /*
   * They share the row; the one that does what the sheet is for has the larger share, for its longer words. Each starts from
   * the width of its own words, so that those which do not fit beside each other take a second row and not a third line.
   */
  .phone footer > :global(*) {
    flex: 1 1 auto;
  }
  .phone footer > :global(.primary) {
    flex: 2 1 auto;
  }
  /* Large text on a short phone: the title and the buttons would leave the middle a strip. The sheet scrolls as one. */
  @media (max-width: 18rem) and (max-height: 22rem) {
    .phone .body {
      overflow-y: auto;
    }
    .phone .content {
      flex: none;
      overflow: visible;
    }
  }
  .grip {
    position: absolute;
    top: 0.5rem;
    left: 50%;
    width: 2.25rem;
    height: 0.25rem;
    margin-left: -1.125rem;
    border-radius: 2px;
    background: var(--glass-4);
  }

  .tv {
    inset: 0 0 0 auto;
    margin: 0;
    width: 30rem;
    max-width: none;
    height: 100vh;
    max-height: none;
    border-radius: var(--sheet) 0 0 var(--sheet);
    animation-name: slide;
  }
  .tv .body {
    height: 100%;
  }
  .tv header {
    padding: 2.75rem 2.6667rem var(--s16) var(--s32);
  }
  .tv .content {
    padding: var(--s8) 2.6667rem var(--s24) var(--s32);
  }
  .tv footer {
    padding: var(--s16) 2.6667rem 2.75rem var(--s32);
    justify-content: flex-start;
  }

  .over::backdrop {
    background: none;
  }
  .desktop.over {
    inset: auto var(--s24) 7.5rem auto;
    margin: 0;
    max-width: 23rem;
    max-height: min(calc(100vh - 12rem), 40rem);
  }
  .desktop.over header {
    padding: var(--s16) var(--s16) var(--s8) var(--s24);
  }

  /* A phone on its side: at the edge, so the picture stays in sight. */
  @media (max-height: 500px) {
    .phone.over {
      inset: 0 0 0 auto;
      width: min(24rem, 60vw);
      height: 100vh;
      height: 100dvh;
      max-height: none;
      padding-right: env(safe-area-inset-right, 0px);
      border-radius: var(--sheet) 0 0 var(--sheet);
      animation-name: slide;
    }
    .phone.over .body {
      height: 100%;
    }
    .phone.over header {
      padding-top: var(--s16);
    }
    .phone.over .grip {
      display: none;
    }
  }

  .leaving {
    animation: leave var(--calm) var(--ease) forwards;
  }
  .phone.leaving {
    animation-name: sink;
  }
  .tv.leaving {
    animation-name: slip;
  }
  @media (max-height: 500px) {
    .phone.over.leaving {
      animation-name: slip;
    }
  }
  .leaving::backdrop {
    animation: fade var(--calm) linear reverse forwards;
  }

  @keyframes settle {
    from {
      opacity: 0;
      transform: translateY(0.75rem);
    }
  }
  @keyframes leave {
    to {
      opacity: 0;
      transform: translateY(0.5rem);
    }
  }
  @keyframes rise {
    from {
      transform: translateY(100%);
    }
  }
  @keyframes sink {
    to {
      transform: translateY(100%);
    }
  }
  @keyframes slide {
    from {
      transform: translateX(100%);
    }
  }
  @keyframes slip {
    to {
      transform: translateX(100%);
    }
  }
  @keyframes fade {
    from {
      opacity: 0;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .sheet {
      animation-name: fade;
    }
  }
</style>
