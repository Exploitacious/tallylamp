<script lang="ts">
  import type { Snippet } from 'svelte';
  import { events, house } from '../lib/api';
  import { place } from '../lib/format/time';
  import { player } from '../lib/player';

  /*
   * Whatever keeps the picture from moving, over the last one: a sentence, and buttons when there is something to press. A wait that
   * is over in a moment says nothing.
   */
  interface Props {
    full: boolean;
    /** The picture is too small for the card, so what kept something from opening is said here too. */
    bare?: boolean;
    ways: Snippet;
  }
  let { full, bare = false, ways }: Props = $props();

  const failed = $derived(player.failure && (bare || !player.failure.opening) ? player.failure : undefined);
  const say = $derived.by(() => {
    if (failed) return failed.say;
    if (player.tune?.how === 'still') return player.tune.say;
    if (player.reaching !== undefined && !player.film?.waiting) return `Getting to ${place(player.reaching)}`;
    if (!player.catching && player.reaching === undefined) return '';
    if (player.film?.waiting === 'line') {
      const on = house.line.mine ? undefined : house.line.card?.title;
      return on
        ? `The rest of ${player.card?.title ?? 'this'} is waiting for ${on} to finish.`
        : 'The rest is waiting for its turn on the line.';
    }
    if (player.film?.waiting === 'provider') return "The provider isn't answering. Trying again.";
    if (player.film?.waiting === 'disk')
      return `The server's disk is full. The rest of ${player.card?.title ?? 'this'} comes in when there is room.`;
    if (!navigator.onLine) return 'This device is offline. It goes on when the connection is back.';
    if (player.cut || !events.up) return "Can't reach the house. Trying again.";
    return 'Catching up';
  });
</script>

{#if say}
  <div class={['trouble', { full, failed }]} role={failed ? 'alert' : 'status'}>
    <p class={full && failed ? 't-title' : 't-label'}>{say}</p>
    {#if failed}<div class="ways" data-nav="row">{@render ways()}</div>{/if}
  </div>
{/if}

<style>
  .trouble {
    position: absolute;
    inset: 0;
    display: grid;
    place-content: center;
    justify-items: center;
    gap: var(--s16);
    padding: var(--s12);
    color: var(--over-ink);
    text-align: center;
    pointer-events: none;
    animation: late var(--calm) linear;
  }
  /* A wait: shown a moment later, so one that is over at once is never seen. */
  .trouble:not(.failed) {
    animation-delay: 350ms;
    animation-fill-mode: backwards;
  }
  .trouble:not(.failed) p {
    padding: var(--s8) var(--s16);
    border-radius: var(--round);
    background: var(--over);
  }
  .full {
    gap: var(--s24);
    padding: var(--s24);
  }
  p {
    max-width: 32rem;
    text-wrap: balance;
  }
  .ways {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: var(--s8);
    pointer-events: auto;
  }
  @keyframes late {
    from {
      opacity: 0;
    }
  }
</style>
