<script lang="ts">
  import { session } from '../lib/api';
  import { clock } from '../lib/clock.svelte';
  import { clockTime, place } from '../lib/format/time';
  import { player } from '../lib/player';
  import { Lamp } from '../lib/ui';
  import Scrubber from './Scrubber.svelte';

  /** The bar with its two ends: where you are on the left; on the right what is left, or the way back to live. */
  interface Props {
    /** The times go under the bar: a phone held upright. */
    under?: boolean;
  }
  let { under = false }: Props = $props();
  const h24 = $derived(session.prefs.clock24);
  let whole = $state(false);
  const left = $derived(Math.max(0, player.duration - player.position));
  const start = $derived(player.isLive ? clockTime(player.position, h24) : place(player.position));
  /** How far back this screen can go right now without asking anybody. */
  const back = $derived(player.live && player.growing ? `Back to ${clockTime(player.live.windowStart, h24)}` : '');
</script>

{#snippet end()}
  {#if player.isLive}
    <button
      type="button"
      class={['live t-label num', { on: player.atEdge }]}
      aria-label={player.atEdge ? 'Live' : player.growing ? `Live, ${place(player.behind)} ahead` : 'Watch live'}
      onclick={() => !player.atEdge && player.toLive()}
    >
      <Lamp state={player.atEdge ? 'on' : 'free'} size={0.625} />
      {player.atEdge ? 'Live' : player.growing ? `Live, ${place(player.behind)} ahead` : 'Watch live'}
    </button>
  {:else if player.duration}
    <button
      type="button"
      class="t-label num"
      aria-label={whole ? 'Show what is left' : 'Show when it ends'}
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
