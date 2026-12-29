<script lang="ts">
  import { recordProgram, remindEvent, remindProgram, reminderKey } from '../../lib/actions';
  import { marks, session, type Card } from '../../lib/api';
  import { clock } from '../../lib/clock.svelte';
  import { calledOf } from '../../lib/format/words';
  import { look } from '../../lib/look.svelte';
  import { IconButton, menu } from '../../lib/ui';
  import { answerMenu, canSave, isSaved, saveLabel, toggleSaved } from './saved.svelte';

  /** What can be done with an answer without opening it. A pointer shows them; keys have the menu. */
  let { card }: { card: Card } = $props();
  const coming = $derived(
    (card.kind === 'event' || card.kind === 'program') && (card.starts ?? 0) > clock.minute && !card.on,
  );
  const reminded = $derived(marks.reminded(card.kind === 'event' ? card.key : reminderKey(card.key, card.starts ?? 0)));
  const fav = $derived(marks.fav(card));
  const listed = $derived(marks.listed(card));
</script>

{#if !look.tv}
  <span class={['tools', { touch: look.touch }]}>
    {#if !look.touch}
      {#if card.kind === 'channel'}
        <IconButton
          size="s"
          tabindex={-1}
          icon={fav ? 'starOn' : 'star'}
          label={fav ? 'Remove from favorites' : 'Add to favorites'}
          onclick={() => marks.setFavorite(card.key, !fav, card.title)}
        />
      {:else if card.kind === 'film' || card.kind === 'show'}
        <IconButton
          size="s"
          tabindex={-1}
          icon={listed ? 'check' : 'plus'}
          label={listed ? 'Remove from watchlist' : 'Add to watchlist'}
          onclick={() => marks.setListed(card.key, !listed, card.title)}
        />
      {:else if coming}
        <IconButton
          size="s"
          tabindex={-1}
          icon={reminded ? 'bellOn' : 'bell'}
          label={reminded ? 'Cancel reminder' : 'Remind me'}
          onclick={() =>
            card.kind === 'event'
              ? remindEvent({ key: card.key, title: card.title, begins: card.starts ?? 0 }, !reminded)
              : remindProgram(card, !reminded)}
        />
        {#if card.kind === 'program'}<IconButton
            size="s"
            tabindex={-1}
            icon="record"
            label="Record"
            onclick={() => void recordProgram(card)}
          />{/if}
      {/if}
      {#if canSave(card)}<IconButton
          size="s"
          tabindex={-1}
          icon={isSaved(card) ? 'check' : 'plus'}
          label={saveLabel(card)}
          onclick={() => toggleSaved(card)}
        />{/if}
    {/if}
    <IconButton
      size="s"
      tabindex={-1}
      icon="more"
      label="More for {card.title}"
      onclick={(e) =>
        menu.open(answerMenu(card), { at: e.currentTarget, title: calledOf(card, session.prefs.clock24) })}
    />
  </span>
{/if}

<style>
  .tools {
    display: none;
    flex: none;
  }
  .touch {
    display: flex;
  }
  :global(.row:hover) > .tools,
  .tools:focus-within {
    display: flex;
  }
</style>
