<script lang="ts">
  import { onMount } from 'svelte';
  import { session } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { hourOf } from '../lib/format/words';
  import { look } from '../lib/look.svelte';
  import { player } from '../lib/player';
  import TuningCard from '../lib/ui/TuningCard.svelte';
  import { Button, Sheet } from '../lib/ui';
  import FreeNow from './FreeNow.svelte';
  import { touches } from '../watch/gestures';
  import { stage } from '../watch/stage.svelte';
  import Subtitles from '../watch/Subtitles.svelte';
  import { onPicture } from '../watch/surface';
  import Trouble from '../watch/Trouble.svelte';
  import Ways from '../watch/Ways.svelte';

  /**
   * The one video element. It is never moved in the document: this box is laid over the whole window, over the upper part of a phone
   * held upright, or over whichever slot a page offers (the mini player, a corner of the guide), so the picture goes on without a
   * hitch. The last picture, subtitles, the tuning card and trouble belong to it and go where it goes.
   */
  let host = $state<HTMLElement>();
  let video = $state<HTMLVideoElement>();
  let canvas = $state<HTMLCanvasElement>();
  let box = $state({ x: 0, y: 0, w: 0, h: 0 });
  let free = $state(false);
  const view = $derived(player.view);
  const stacked = $derived(view === 'full' && stage.stacked);
  const bare = $derived(view === 'full' && (stacked || stage.low));
  const card = $derived(player.card);
  const tune = $derived(player.tune);
  let drawn = false;
  /** A question about something else: the last picture is not behind it. */
  const asked = $derived(player.status === 'conflict' && player.elsewhere);
  /** Something else is on its way and the last picture waits under it. */
  const dim = $derived(player.failure || player.zapping || (tune && tune.how !== 'card') || player.status === 'ended');

  onMount(() => (video ? player.adopt(video, canvas) : undefined));

  $effect(() => {
    if (!host) return;
    const el = host;
    const slot = view === 'slot' ? player.slot : undefined;
    void stacked; // another place for the same picture
    // Coming from nowhere there is nothing to glide from, and asking would lay the page out in the middle of a press.
    const from = drawn ? el.getBoundingClientRect() : new DOMRect();
    drawn = view !== 'none';
    if (view === 'full' || !slot) {
      box = { x: 0, y: 0, w: 0, h: 0 };
      if (view === 'full') glide(el, from);
      return;
    }
    let frame = 0;
    const read = () => {
      frame = 0;
      const r = slot.getBoundingClientRect();
      if (r.left !== box.x || r.top !== box.y || r.width !== box.w || r.height !== box.h)
        box = { x: r.left, y: r.top, w: r.width, h: r.height };
    };
    const soon = () => (frame ||= requestAnimationFrame(read));
    read();
    glide(el, from);
    player.pull = 0;
    const sized = new ResizeObserver(soon);
    sized.observe(slot);
    // What stands beside it moves it too: the small player's words, once there is a second line of them.
    if (slot.nextElementSibling) sized.observe(slot.nextElementSibling);
    sized.observe(document.documentElement);
    addEventListener('scroll', soon, { passive: true, capture: true });
    // Dragged somewhere else, or on its way there.
    const moved = new MutationObserver(() => {
      cancelAnimationFrame(frame);
      const until = performance.now() + 320;
      const follow = () => {
        read();
        if (performance.now() < until) frame = requestAnimationFrame(follow);
      };
      follow();
    });
    if (slot.parentElement)
      moved.observe(slot.parentElement, { attributes: true, attributeFilter: ['style', 'class'] });
    return () => {
      cancelAnimationFrame(frame);
      sized.disconnect();
      moved.disconnect();
      removeEventListener('scroll', soon, { capture: true });
    };
  });

  // On a TV the buttons that say what can be done take the focus: there is no pointer to go and find them.
  $effect(() => {
    if (!player.failure || view !== 'full' || !look.remote) return;
    const t = setTimeout(() => {
      const all = [...(host?.querySelectorAll<HTMLElement>('.ways button, .actions button') ?? [])];
      if (!all.includes(document.activeElement as HTMLElement)) all[0]?.focus();
    }, 50);
    return () => clearTimeout(t);
  });

  /** From where it was to where it is, with a transform only. */
  function glide(el: HTMLElement, from: DOMRect) {
    if (!from.width || look.lean || matchMedia('(prefers-reduced-motion: reduce)').matches || !el.animate) return;
    requestAnimationFrame(() => {
      const to = el.getBoundingClientRect();
      if (!to.width || (Math.abs(to.left - from.left) < 2 && Math.abs(to.width - from.width) < 2)) return;
      el.animate(
        [
          {
            transformOrigin: '0 0',
            transform: `translate(${from.left - to.left}px, ${from.top - to.top}px) scale(${from.width / to.width}, ${from.height / to.height})`,
          },
          { transformOrigin: '0 0', transform: 'none' },
        ],
        { duration: 200, easing: 'cubic-bezier(0.2, 0.8, 0.2, 1)' },
      );
    });
  }
  const sub = $derived.by(() => {
    if (!card) return undefined;
    return (
      hourOf(card, clock.minute, session.prefs.clock24) ??
      card.on?.title ??
      (card.kind === 'channel' ? undefined : card.sub)
    );
  });
</script>

{#snippet ways()}<Ways small={view === 'slot'} onfree={() => (free = true)} />{/snippet}

<div
  bind:this={host}
  class={[
    'host',
    view,
    player.shape,
    {
      stacked,
      dim,
      asked,
      entering: player.entering,
      pulled: player.pull > 0,
      capped: player.slot?.hasAttribute('data-mini'),
    },
  ]}
  data-theme="dark"
  style:left={view === 'slot' ? `${box.x}px` : null}
  style:top={view === 'slot' ? `${box.y}px` : null}
  style:width={view === 'slot' ? `${box.w}px` : null}
  style:height={view === 'slot' ? `${box.h}px` : null}
  style:--pull="{player.pull}px"
>
  <video bind:this={video} playsinline preload="auto" disableremoteplayback={false}></video>
  <canvas bind:this={canvas} class={{ show: player.still }} aria-hidden="true"></canvas>
  {#if view === 'full'}<div class="glass" {@attach touches(onPicture)}></div>{/if}
  {#if !asked}<Subtitles {video} />{/if}
  <TuningCard
    name={card?.title ?? ''}
    {sub}
    number={card?.number}
    tune={tune?.how === 'card' ? tune : undefined}
    failure={player.failure?.opening && !bare ? player.failure : undefined}
    quick={tune !== undefined}
    actions={ways}
  />
  <Trouble full={view === 'full'} {bare} {ways} />
  {#if player.tapForSound && !asked}
    <div class="sound" data-over-picture>
      {#if view === 'full'}<Button kind="primary" icon="mute" onclick={() => undefined}>Unmute</Button>
      {:else if look.frame !== 'desktop' || !player.slot?.hasAttribute('data-mini')}<Button
          kind="over"
          size="s"
          icon="mute"
          onclick={() => undefined}
        >
          Unmute
        </Button>{/if}
    </div>
  {/if}
</div>

{#if player.failure?.free?.length}
  <Sheet bind:open={free} title="Available without interrupting anyone" size="l">
    <div class="shelf">
      <FreeNow title="Saved on server" cards={player.failure.free} onplay={() => (free = false)} />
    </div>
  </Sheet>
{/if}

<style>
  .host {
    position: fixed;
    inset: 0;
    z-index: 1;
    background: var(--video);
    overflow: hidden;
    container-type: size;
  }
  .full {
    transform: translateY(var(--pull));
    transition: transform var(--calm) var(--ease);
  }
  .full.pulled {
    border-radius: var(--tube-l);
    corner-shape: squircle;
    transition: none;
  }
  /* The page it came from is still there for a frame: nothing of it shows. */
  .entering {
    z-index: 60;
  }
  /* Upright, the picture sits under the bar and the rest of the player under the picture. */
  .stacked {
    inset: calc(3.25rem + env(safe-area-inset-top, 0px)) 0 auto;
    height: var(--pic-asks, 56.25vw);
  }
  .none {
    display: none;
  }
  /* Presses go through to whatever offered the slot, except on what is here to be pressed. */
  .slot {
    inset: auto;
    z-index: 41;
    pointer-events: none;
    border-radius: var(--tube);
    corner-shape: squircle;
  }
  .slot.capped {
    border-radius: var(--tube) var(--tube) 0 0;
  }

  video,
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: contain;
    transition: opacity var(--calm) linear;
  }
  canvas {
    visibility: hidden;
  }
  canvas.show {
    visibility: visible;
    background: var(--video);
  }
  .fill > :is(video, canvas) {
    object-fit: cover;
  }
  .stretch > :is(video, canvas) {
    object-fit: fill;
  }
  /* Old shows that a channel sends pulled wide: back to the shape they were made in. */
  .old > :is(video, canvas) {
    inset: 0 auto;
    left: 50%;
    width: auto;
    aspect-ratio: 4 / 3;
    object-fit: fill;
    transform: translateX(-50%);
  }
  /* The last picture stays, dimmed, with one sentence and at most two buttons. */
  .dim > :is(video, canvas) {
    opacity: 0.32;
  }
  .asked > :is(video, canvas) {
    visibility: hidden;
  }
  video::cue {
    background: var(--over);
    color: var(--over-ink);
    font-family: Archivo, system-ui, sans-serif;
  }
  /* Fingers belong to the player here: no pull to refresh, no zoom, no selection. */
  .glass {
    position: absolute;
    inset: 0;
    touch-action: none;
    user-select: none;
    -webkit-user-select: none;
    -webkit-touch-callout: none;
  }
  .sound {
    position: absolute;
    inset: auto 0 22%;
    display: grid;
    justify-items: center;
    pointer-events: none;
  }
  .sound > :global(*) {
    pointer-events: auto;
  }
  .slot .sound {
    inset: auto 0 8%;
  }
  .shelf {
    --gutter: var(--s24);
    min-width: 0;
  }
  @media (max-width: 999px) {
    :global(:root:not([data-tv])) .slot {
      border-radius: 6px;
    }
  }
</style>
