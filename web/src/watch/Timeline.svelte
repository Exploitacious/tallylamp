<script lang="ts">
  import { session } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { clockTime, place } from '../lib/format/time';
  import { player } from '../lib/player';
  import { reelSpan } from '../lib/player/scrub';
  import { Lamp } from '../lib/ui';
  import Scrubber from './Scrubber.svelte';

  /**
   * The bar with its two ends. Of something with a length: where you are on the left, what is left on the right. Of live television,
   * as the bar runs: the time it begins on the left, the way back to live on the right.
   */
  interface Props {
    /** The times go under the bar: a phone held upright. */
    under?: boolean;
  }
  let { under = false }: Props = $props();
  const h24 = $derived(session.prefs.clock24);
  let whole = $state(false);
  const live = $derived(
    player.atEdge ? 'Live' : player.growing ? `Jump to live (${place(player.behind)} behind)` : 'Watch live',
  );
  const left = $derived(Math.max(0, player.duration - player.position));
  const span = $derived(player.live ? reelSpan(player.live, player.position, player.growing) : undefined);
  const start = $derived(span ? clockTime(span.from, h24) : place(player.position));
  /** Where the buffer begins, when the bar goes back further: a channel that just came on, or one with catch-up. */
  const back = $derived(
    player.live && player.growing && span && player.live.windowStart - span.from >= 60
      ? `Buffer starts ${clockTime(player.live.windowStart, h24)}`
      : '',
  );
</script>

{#snippet end()}
  {#if player.isLive}
    <button
      type="button"
      class={['live t-label num', { on: player.atEdge }]}
      aria-label={live}
      onclick={() => !player.atEdge && player.toLive()}
    >
      <Lamp state={player.atEdge ? 'on' : 'free'} size={0.625} />
      {live}
    </button>
  {:else if player.duration}
    <button
      type="button"
      class="t-label num"
      aria-label={whole ? 'Show time left' : 'Show end time'}
      onclick={() => (whole = !whole)}
    >
      {whole ? `Ends ${clockTime(clock.minute + left / player.rate, h24)}` : `${place(left)} left`}
    </button>
  {/if}
{/snippet}

<div class={['timeline', { under }]}>
  {#if !under}<span class="t-label num at">{start}</span>{/if}
  <Scrubber {back} />
  {#if !under}{@render end()}{:else}
    <div class="ends">
      <span class="t-label num at">{start}</span>
      {#if back}<span class="t-small num from">{back}</span>{/if}
      {@render end()}
    </div>
  {/if}
</div>

<style>
  .timeline {
    display: flex;
    align-items: center;
    gap: var(--s16);
    color: var(--over-ink);
  }
  .under {
    display: grid;
    gap: 0;
  }
  .ends {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-top: -0.375rem;
  }
  .from {
    flex: 1;
    padding-left: var(--s12);
    color: var(--over-ink-2);
  }
  /* Large text on a narrow phone: where the buffer starts goes under the two ends. */
  @media (max-width: 19rem) {
    .ends {
      flex-wrap: wrap;
      column-gap: var(--s8);
    }
    .from {
      order: 1;
      flex-basis: 100%;
      padding-left: 0;
    }
  }
  .at {
    flex: none;
    min-width: 3.25rem;
  }
  button {
    display: inline-flex;
    align-items: center;
    flex: none;
    gap: 0.4375rem;
    min-height: 2rem;
    padding: 0 0.5rem;
    margin-right: -0.5rem;
    border-radius: 6px;
    color: var(--over-ink);
    white-space: nowrap;
  }
  .live.on {
    cursor: default;
  }
  @media (hover: hover) {
    button:not(.on):hover {
      background: var(--over-far);
    }
  }
  @media (hover: none) {
    button {
      min-height: 2.75rem;
    }
  }
</style>
