<script lang="ts">
  import { onMount } from 'svelte';
  import { session as person } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { atClock } from '../lib/format/before';
  import { clockTime } from '../lib/format/time';
  import { episodeCode, hourOf } from '../lib/format/words';
  import { focusFirst } from '../lib/focus';
  import { look } from '../lib/look.svelte';
  import { player } from '../lib/player';
  import { Button, IconButton, Wide } from '../lib/ui';
  import { upNext } from './upnext.svelte';

  interface Props {
    /** Above the controls while they are there. */
    raised: boolean;
  }
  let { raised }: Props = $props();
  const next = $derived(player.next);
  const program = $derived(next?.kind === 'program');
  /** Of a recording that goes by its channel: which one comes, as its name does not say. */
  const hour = $derived(next && hourOf(next, clock.minute, person.prefs.clock24));
  const which = $derived(
    !next
      ? ''
      : program
        ? next.starts
          ? `, ${clockTime(next.starts, person.prefs.clock24)}`
          : ''
        : hour
          ? `, ${atClock(hour)}`
          : `: ${episodeCode(next.key)}`,
  );
  let box = $state<HTMLElement>();
  /**
   * At the foot it must not lie on the player's buttons: on an upright screen, where they reach that far down (a small
   * one, or large text), it lies on the picture. Measured, as no width or height says where the buttons end.
   */
  let high = $state(false);
  $effect(() => {
    const el = box;
    const page = el?.parentElement;
    const under = page?.querySelector(':scope > .under');
    if (!el || !page || !under) return void (high = false);
    const rows = [...under.children].filter((c): c is HTMLElement => !c.matches('.list, .strip, .facts'));
    const sized = new ResizeObserver(() => {
      const foot = page.clientHeight - el.offsetHeight - 1.5 * parseFloat(getComputedStyle(el).fontSize);
      high = rows.some((r) => r.offsetTop + r.offsetHeight > foot);
    });
    [page, el, ...rows].forEach((x) => sized.observe(x));
    return () => sized.disconnect();
  });
  onMount(() => {
    const step = 250;
    const t = setInterval(() => upNext.tick(step), step);
    return () => clearInterval(t);
  });
  $effect(() => {
    if (box && (look.remote || player.status === 'ended')) focusFirst(box);
  });
</script>

{#if upNext.shown && next}
  <section
    bind:this={box}
    class={['next', { raised, high }]}
    aria-label={program ? 'Up next' : 'Next episode'}
    data-over-picture
  >
    <button type="button" class="still" tabindex="-1" aria-hidden="true" onclick={() => upNext.now()}>
      <Wide card={{ ...next, progress: undefined }} width={176} eager />
    </button>
    <div class="words">
      {#if upNext.note}<p class="t-small note">{upNext.note}</p>{:else}<p class="t-small two num">Next{which}</p>{/if}
      <p class="t-label cut-2">{program ? next.title : (next.sub ?? next.title)}</p>
      <div class="do" data-nav="row">
        <span class="play">
          <Button kind="primary" size="s" icon="play" data-autofocus onclick={() => upNext.now()}>Play now</Button>
          {#if upNext.counts}<span class="time"><i style:transform="scaleX({upNext.part})"></i></span>{/if}
        </span>
        {#if upNext.counts}<span class="t-small two num" role="timer" aria-live="off">
            in {upNext.left === 1 ? '1 second' : `${upNext.left} seconds`}
          </span>{/if}
      </div>
    </div>
    <span class="no">
      <IconButton icon="close" label="Not now" hint="Escape" size="s" kind="bare" onclick={() => upNext.refuse()} />
    </span>
  </section>
{/if}

<style>
  .next {
    position: absolute;
    right: calc(var(--s24) + env(safe-area-inset-right, 0px));
    bottom: calc(var(--s24) + env(safe-area-inset-bottom, 0px));
    z-index: 3;
    display: flex;
    align-items: center;
    gap: var(--s16);
    width: min(27rem, calc(100vw - 2 * var(--s16)));
    padding: var(--s8);
    border-radius: var(--tube);
    corner-shape: squircle;
    background: var(--over-solid);
    color: var(--over-ink);
    box-shadow: var(--shadow);
    pointer-events: auto;
    transition: transform var(--calm) var(--ease);
    animation: in var(--calm) var(--ease);
  }
  .raised {
    transform: translateY(-6.5rem);
  }
  .still {
    flex: none;
    width: 11rem;
  }
  .words {
    display: grid;
    flex: 1;
    min-width: 0;
    gap: 0.125rem;
    padding-right: var(--s8);
  }
  .two {
    color: var(--over-ink-2);
  }
  /* The count goes below where it would take room from the button's words. */
  .do {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s4) var(--s12);
    margin-top: var(--s8);
  }
  .note {
    padding-right: var(--s24); /* the button that closes it */
    margin-bottom: var(--s4);
    text-wrap: balance;
  }
  .play {
    position: relative;
    flex: none;
  }
  /* The ten seconds, along the foot of the button they end in. */
  .time {
    position: absolute;
    inset: 0;
    overflow: hidden;
    border-radius: var(--round);
    pointer-events: none;
  }
  .time i {
    position: absolute;
    inset: auto 0 0;
    height: 0.1875rem;
    background: var(--on-ink);
    opacity: 0.55;
    transform-origin: left;
    transition: transform 250ms linear;
  }
  .no {
    position: absolute;
    top: 0.25rem;
    right: 0.25rem;
  }
  :global([data-tv]) .next {
    right: 2.6667rem;
    bottom: 1.8334rem;
  }
  :global([data-tv]) .raised {
    transform: translateY(-8.5rem);
  }
  @media (max-width: 480px) {
    .next {
      right: var(--s16);
      bottom: calc(var(--s16) + env(safe-area-inset-bottom, 0px));
      gap: var(--s12);
    }
    .still {
      width: 6rem;
    }
  }
  /* On the narrowest phones the picture makes room: the words say which episode it is, and the button keeps its line. */
  @media (max-width: 22.5rem) {
    .still {
      display: none;
    }
  }
  /* Under the bar, on the picture of an upright screen. */
  .next.high {
    top: calc(3.25rem + env(safe-area-inset-top, 0px) + var(--s8));
    bottom: auto;
  }
  @keyframes in {
    from {
      opacity: 0;
      transform: translateX(1rem);
    }
  }
</style>
