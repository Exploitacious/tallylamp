<script lang="ts">
  import { laterData } from '../../../lib/api/later';
  import { restore } from '../../../lib/channels/edit';
  import { changes } from '../../../lib/channels/words';
  import { Button, EmptyState, Plate } from '../../../lib/ui';
  import ChangeSheet from '../../../channel/ChangeSheet.svelte';

  /** Every channel this house changed, those that are away for now too. */
  const page = laterData.channelEdits();
  const list = $derived(page.data?.channels ?? []);
  let open = $state(false);
  let one = $state<string>();
</script>

{#if page.data && !list.length}
  <EmptyState
    small
    title="Nothing is changed"
    say="Choose a channel to give it another name, number or logo."
    icon="edit"
  />
{/if}
<ul data-nav="list">
  {#each list as c (c.card.key)}
    <li>
      <Plate name={c.card.title} logo={c.card.logo} plate={c.card.plate} hue={c.card.hue} width={3.5} />
      <span class="words">
        <span class="t-label cut">{c.card.title}</span>
        <span class="t-small ink-2 cut">
          {[...changes(c.edit, c.was), ...(c.gone ? ['not in the lists right now'] : [])].join(', ')}
        </span>
      </span>
      {#if !c.gone}<Button size="s" onclick={() => ((one = c.card.key), (open = true))}>Change</Button>{/if}
      <Button size="s" kind="quiet" onclick={() => void restore(c.card.key, c.was.name)}>Original</Button>
    </li>
  {/each}
</ul>
<ChangeSheet bind:open of={one} />

<style>
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    gap: var(--s12);
    min-height: 3.75rem;
  }
  .words {
    display: grid;
    flex: 1;
    min-width: 0;
  }
</style>
