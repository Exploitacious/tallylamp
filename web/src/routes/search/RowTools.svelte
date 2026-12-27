<script lang="ts">
  import { recordProgram, remindEvent, remindProgram, reminderKey } from '../../lib/actions';
  import { cardMenu } from '../../lib/menus';
  import { marks, type Card } from '../../lib/api';
  import { clock } from '../../lib/clock.svelte';
  import { look } from '../../lib/look.svelte';
  import { saveProgram } from '../../lib/record';
  import { IconButton, menu } from '../../lib/ui';

  /** What can be done with an answer without opening it. A pointer shows them; keys have the menu. */
  let { card }: { card: Card } = $props();
  const coming = $derived(
    (card.kind === 'event' || card.kind === 'program') && (card.starts ?? 0) > clock.minute && !card.on,
  );
  const reminded = $derived(marks.reminded(card.kind === 'event' ? card.key : reminderKey(card.key, card.starts ?? 0)));
  const fav = $derived(marks.fav(card));
  const listed = $derived(marks.listed(card));
  /** A program is saved by its channel and start; what was just pressed stands until the answers are new. */
  let pressed = $state<boolean>();
  const program = $derived(card.kind === 'program' && !!card.starts);
  const saved = $derived(pressed ?? !!card.listed);
  const save = async () => {
    const yes = !saved;
    pressed = yes;
    if (!(await saveProgram(card.key, card.starts ?? 0, card.title, yes))) pressed = undefined;
  };
  const more = () => [
    ...cardMenu(card),
    ...(program
      ? [
          {
            label: saved ? 'Remove from watchlist' : 'Add to watchlist',
            icon: saved ? ('check' as const) : ('plus' as const),
            run: () => void save(),
          },
        ]
      : []),
  ];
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
      {#if program}<IconButton
          size="s"
          tabindex={-1}
          icon={saved ? 'check' : 'plus'}
          label={saved ? 'Remove from watchlist' : 'Add to watchlist'}
          onclick={() => void save()}
        />{/if}
    {/if}
    <IconButton
      size="s"
      tabindex={-1}
      icon="more"
      label="More for {card.title}"
      onclick={(e) => menu.open(more(), { at: e.currentTarget, title: card.title })}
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
