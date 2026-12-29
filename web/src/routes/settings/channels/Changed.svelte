<script lang="ts">
  import type { ChannelEdit, ChannelWas } from '../../../lib/api';
  import { tell } from '../../../lib/api/turns';
  import { later, laterData } from '../../../lib/api/later';
  import { change, doing } from '../../../lib/channels/edit';
  import { read, standsWhile } from '../../../lib/holds.svelte';
  import { changes } from '../../../lib/channels/words';
  import { Button, EmptyState, Plate, Skeleton } from '../../../lib/ui';
  import ChangeSheet from '../../../channel/ChangeSheet.svelte';
  import Unread from '../../../lib/ui/Unread.svelte';

  /** Every channel the household edited, those that are unavailable for now too. */
  const page = laterData.channelEdits();
  const list = $derived(page.data?.channels ?? []);
  let open = $state(false);
  let one = $state<string>();

  /** Back to what the provider has. Undo puts the edit back, unless it had a picture of its own, which goes with it. */
  async function back(key: string, edit: ChannelEdit | undefined, was: ChannelWas) {
    if (!(await doing(() => later.restoreChannel(key)))) return;
    const say = `Restored the defaults of ${was.name}.`;
    const undo = edit && edit.logo !== 'own' ? () => void change(key, edit) : undefined;
    const note = tell(say, undo, [`channel/${key}`], undo ? undefined : 'good');
    // Edited again since, by anybody: the Undo would write over that.
    standsWhile(note, () => read(laterData.channelEdits(), (now) => !now.channels.some((c) => c.card.key === key)));
  }
</script>

{#if !page.data && page.error}
  <Unread
    title="Couldn't load the edited channels"
    why={page.error.message}
    busy={page.busy}
    again={() => page.refresh()}
  />
{:else if !page.data}
  <Skeleton w="60%" />
{:else if !list.length}
  <EmptyState
    small
    title="No edited channels"
    say="A channel whose name, number or logo you edit is listed here."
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
          {[...changes(c.edit, c.was), ...(c.gone ? ['not available right now'] : [])].join(', ')}
        </span>
      </span>
      {#if !c.gone}<Button size="s" onclick={() => ((one = c.card.key), (open = true))}>Edit</Button>{/if}
      <Button size="s" kind="quiet" onclick={() => void back(c.card.key, c.edit, c.was)}>Restore defaults</Button>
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
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s8) var(--s12);
    min-height: 3.75rem;
    padding-block: var(--s8);
  }
  .words {
    display: grid;
    flex: 1 1 10rem;
    min-width: 0;
  }
</style>
