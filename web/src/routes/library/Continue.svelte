<script lang="ts">
  import { marks, session, type Card } from '../../lib/api';
  import { clock } from '../../lib/clock.svelte';
  import { ago, left, midway } from '../../lib/format/time';
  import { episodeCode, hourOf, subOf } from '../../lib/format/words';
  import { Button, CardView, EmptyState, WideCard } from '../../lib/ui';
  import { router } from '../../router';
  import Head from './Head.svelte';

  let { cards }: { cards: Card[] } = $props();
  const shown = $derived(cards.filter((c) => !marks.removed(c.key)));
  /** Where they stopped and how much is left: enough to choose between the living room and the train. */
  function sub(c: Card): string {
    const p = c.progress;
    if (!p) return subOf(c, clock.minute, session.prefs.clock24) ?? '';
    const here = p.where === session.screen?.name;
    return [
      // Two of one channel that nobody named are told apart by their hours.
      c.kind === 'episode' ? episodeCode(c.key) : hourOf(c, clock.minute, session.prefs.clock24),
      left(p.dur - p.pos),
      `${midway(ago(p.updated, clock.minute))}${p.where && !here ? ` on ${p.where}` : ''}`,
    ]
      .filter(Boolean)
      .join(', ');
  }
</script>

<Head title="Continue watching" />
{#if shown.length}
  <div class="grid" data-nav="grid">
    {#each shown as card (card.key)}
      {#if card.kind === 'channel' || card.kind === 'event'}<CardView {card} />{:else}<WideCard
          {card}
          sub={sub(card)}
          width={320}
        />{/if}
    {/each}
  </div>
{:else}
  <EmptyState
    title="Nothing to resume"
    say="Movies and episodes you stop partway appear here, on every device."
    icon="play"
  >
    <Button kind="primary" href={router.href('movies')}>Browse movies</Button>
  </EmptyState>
{/if}

<style>
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 17rem), 1fr));
    gap: var(--s24) var(--s16);
  }
  @media (max-width: 560px) {
    :global(:root:not([data-tv])) .grid {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
