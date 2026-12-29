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
    if (player.reaching !== undefined && !player.film?.waiting) return `Skipping to ${place(player.reaching)}`;
    if (!player.catching && player.reaching === undefined) return '';
    if (player.film?.waiting === 'line') {
      const on = house.line.mine ? undefined : house.line.card?.title;
      return on
        ? `The rest of ${player.card?.title ?? 'this'} will load when ${on} ends.`
        : 'The rest will load when the provider connection is free.';
    }
    if (player.film?.waiting === 'provider') return "Can't reach the provider. Trying again.";
    if (player.film?.waiting === 'disk')
      return `Server storage is full. The rest of ${player.card?.title ?? 'this'} will save when there is room.`;
    if (!navigator.onLine) return 'This device is offline. Playback resumes when it reconnects.';
    if (player.cut || !events.up) return "Can't reach your server. Trying again.";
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
  /* Large text on a narrow phone: the sentence in the size of the title above does not fit the picture. */
  @media (max-width: 19rem) {
    .full p.t-title {
      font-size: var(--t-label);
      line-height: var(--t-label-l);
      font-stretch: var(--t-label-w);
    }
    .full {
      gap: var(--s12);
      padding: var(--s8);
    }
  }
  @keyframes late {
    from {
      opacity: 0;
    }
  }
</style>
