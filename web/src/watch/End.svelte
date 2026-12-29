<script lang="ts">
  import { titleHref } from '../lib/actions';
  import { session } from '../lib/api';
  import { calledOf } from '../lib/format/words';
  import { focusFirst } from '../lib/focus';
  import { player } from '../lib/player';
  import { Button } from '../lib/ui';
  import { router } from '../router';
  import { stage } from './stage.svelte';
  import { upNext } from './upnext.svelte';

  /**
   * It is over: the last picture stays, dimmed, with what can be done now. Nobody has to move first to see it, and the first of
   * it has the focus, unless what comes next is offered beside it.
   */
  let box = $state<HTMLElement>();
  const card = $derived(player.card);
  const shown = $derived(player.status === 'ended' && !player.tune);
  $effect(() => {
    if (box && !upNext.shown && !stage.panel) focusFirst(box);
  });
  /** Its page has them. Leaving this one closes what has ended. */
  const more = () => card && router.go(titleHref(card.key), { replace: true });
</script>

{#if shown}
  <section bind:this={box} class={['end', { small: stage.stacked }]} aria-label="The end">
    {#if !stage.stacked && card}<p class="t-title">{calledOf(card, session.prefs.clock24)}</p>{/if}
    <div class="do" data-nav="row" data-over-picture>
      <Button kind={upNext.shown ? 'over' : 'primary'} icon="restart" data-autofocus onclick={() => player.resume()}>
        Replay
      </Button>
      {#if card?.kind === 'episode' && !stage.stacked}
        <Button kind="over" icon="shows" onclick={() => (stage.panel = 'episodes')}>Episodes</Button>
      {:else if card?.kind === 'film'}
        <Button kind="over" icon="movies" onclick={more}>More like this</Button>
      {/if}
      <Button kind="over" icon="back" onclick={() => void player.stop()}>Back</Button>
    </div>
  </section>
{/if}

<style>
  .end {
    position: absolute;
    inset: 0;
    display: grid;
    place-content: center;
    justify-items: center;
    gap: var(--s24);
    padding: var(--s24);
    color: var(--over-ink);
    text-align: center;
    animation: come var(--calm) linear;
  }
  .do {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: var(--s8);
    pointer-events: auto;
  }
  p {
    max-width: 40rem;
    text-wrap: balance;
  }
  .small {
    gap: 0;
    padding: var(--s8);
  }
  @keyframes come {
    from {
      opacity: 0;
    }
  }
</style>
